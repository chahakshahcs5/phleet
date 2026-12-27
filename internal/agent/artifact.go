//go:build linux

package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"phleet/internal/agentproto"
)

const (
	maxArtifactBytes        = 256 << 20 // 256 MB download cap
	maxArtifactExtractBytes = 512 << 20 // 512 MB extracted cap
	maxArtifactEntries      = 50000
	maxArtifactRedirects    = 10
)

func validateArtifactURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("artifact URL is empty")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return nil, errors.New("artifact URL must not contain whitespace")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid artifact URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, fmt.Errorf("unsupported artifact URL scheme %q (expected https or http)", u.Scheme)
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("artifact URL must include a host")
	}
	if u.User != nil {
		return nil, errors.New("artifact URL must not contain embedded credentials")
	}
	return u, nil
}

// sanitizeLogURL strips user info, query parameters and fragments before
// writing external artifact URLs to deploy logs.
func sanitizeLogURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "<invalid-url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return u.String()
}

func normalizeArtifactSHA256(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	s = strings.TrimPrefix(s, "sha256:")
	if len(s) != sha256.Size*2 {
		return "", errors.New("artifactSha256 must be a 64-character hex SHA-256 digest")
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", errors.New("artifactSha256 must be a 64-character hex SHA-256 digest")
	}
	return s, nil
}

func verifyArtifactSHA256(gotHex, wantRaw string) error {
	wantHex, err := normalizeArtifactSHA256(wantRaw)
	if err != nil {
		return err
	}
	if wantHex == "" {
		return nil
	}
	gotBytes, err := hex.DecodeString(gotHex)
	if err != nil || len(gotBytes) != sha256.Size {
		return errors.New("invalid computed SHA-256 digest")
	}
	wantBytes, err := hex.DecodeString(wantHex)
	if err != nil || len(wantBytes) != sha256.Size {
		return errors.New("invalid expected SHA-256 digest")
	}
	if subtle.ConstantTimeCompare(gotBytes, wantBytes) != 1 {
		return fmt.Errorf("SHA-256 mismatch: got %s…, want %s…", gotHex[:12], wantHex[:12])
	}
	return nil
}

// downloadArtifact fetches an external release archive via a.httpClient (so
// Termux DoH DNS and CA bundle settings apply) without sending the phleet
// agent bearer token.
func (a *Agent) downloadArtifact(ctx context.Context, rawURL, dest, wantSHA256 string) (int64, string, error) {
	u, err := validateArtifactURL(rawURL)
	if err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(wantSHA256) != "" {
		if _, err := normalizeArtifactSHA256(wantSHA256); err != nil {
			return 0, "", err
		}
	}
	baseClient := a.httpClient
	if baseClient == nil {
		baseClient = http.DefaultClient
	}
	client := *baseClient
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxArtifactRedirects {
			return fmt.Errorf("stopped after %d redirects", maxArtifactRedirects)
		}
		scheme := strings.ToLower(req.URL.Scheme)
		if scheme != "https" && scheme != "http" {
			return fmt.Errorf("refusing redirect to unsupported scheme %q", req.URL.Scheme)
		}
		if req.URL.User != nil {
			return errors.New("refusing redirect with embedded credentials")
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return 0, "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		return 0, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(dest)
	if err != nil {
		return 0, "", err
	}
	hasher := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, hasher), io.LimitReader(resp.Body, maxArtifactBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(dest)
		return 0, "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dest)
		return 0, "", closeErr
	}
	if n > maxArtifactBytes {
		_ = os.Remove(dest)
		return 0, "", fmt.Errorf("artifact exceeds %d MB", maxArtifactBytes>>20)
	}
	if n == 0 {
		_ = os.Remove(dest)
		return 0, "", errors.New("artifact is empty")
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	if err := verifyArtifactSHA256(sum, wantSHA256); err != nil {
		_ = os.Remove(dest)
		return 0, "", err
	}
	return n, sum, nil
}

func detectArtifactFormat(rawURL, archivePath string) (string, error) {
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
		p := strings.ToLower(u.Path)
		switch {
		case strings.HasSuffix(p, ".zip"):
			return "zip", nil
		case strings.HasSuffix(p, ".tar.gz"), strings.HasSuffix(p, ".tgz"):
			return "tar.gz", nil
		case strings.HasSuffix(p, ".tar"):
			return "tar", nil
		}
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var head [265]byte
	n, err := io.ReadFull(f, head[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	buf := head[:n]
	if len(buf) >= 2 && buf[0] == 0x1f && buf[1] == 0x8b {
		return "tar.gz", nil
	}
	if len(buf) >= 4 && (bytes.Equal(buf[:4], []byte{'P', 'K', 3, 4}) ||
		bytes.Equal(buf[:4], []byte{'P', 'K', 5, 6}) ||
		bytes.Equal(buf[:4], []byte{'P', 'K', 7, 8})) {
		return "zip", nil
	}
	if len(buf) >= 262 && bytes.Equal(buf[257:262], []byte("ustar")) {
		return "tar", nil
	}
	return "", errors.New("unsupported artifact format (expected .tar.gz, .tgz, .tar or .zip)")
}

func (a *Agent) extractArtifact(rawURL, archivePath, target string, maxBytes int64) (agentproto.FSExtractResponse, string, error) {
	format, err := detectArtifactFormat(rawURL, archivePath)
	if err != nil {
		return agentproto.FSExtractResponse{}, "", err
	}
	switch format {
	case "zip":
		res, err := a.extractZip(agentproto.FSExtractRequest{
			Path:     archivePath,
			Target:   target,
			MaxBytes: maxBytes,
		})
		return res, format, err
	case "tar.gz":
		res, err := a.extractTar(archivePath, target, true, maxBytes)
		return res, format, err
	case "tar":
		res, err := a.extractTar(archivePath, target, false, maxBytes)
		return res, format, err
	default:
		return agentproto.FSExtractResponse{}, "", fmt.Errorf("unsupported artifact format %q", format)
	}
}

func isWithinDir(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasTraversalOrAbs(raw string) bool {
	if strings.ContainsRune(raw, '\x00') {
		return true
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") || filepath.IsAbs(norm) {
		return true
	}
	if len(norm) >= 2 && norm[1] == ':' &&
		((norm[0] >= 'a' && norm[0] <= 'z') || (norm[0] >= 'A' && norm[0] <= 'Z')) {
		return true
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// safeTarFileMode strips setuid/setgid/sticky and group/world write bits,
// ensures the owner can read/write for release pruning, and preserves POSIX
// executable bits.
func safeTarFileMode(mode int64) os.FileMode {
	perm := os.FileMode(mode).Perm()
	if perm == 0 {
		return 0o644
	}
	perm &^= 0o022
	perm |= 0o600
	return perm
}

// extractTar safely unpacks a .tar or .tar.gz archive using pure Go
// (archive/tar + compress/gzip) so no external tar binary is required on
// Termux or Android 10. It rejects path traversal, absolute paths, device
// nodes, FIFOs, and symlinks/hardlinks escaping target, enforces size and
// entry-count limits, and preserves POSIX executable bits.
func (a *Agent) extractTar(archivePath, target string, compressed bool, maxBytes int64) (agentproto.FSExtractResponse, error) {
	res := agentproto.FSExtractResponse{}
	src, err := a.resolve(archivePath)
	if err != nil {
		return res, err
	}
	dstRoot, err := a.resolve(target)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return res, err
	}
	realRoot, err := evalExisting(dstRoot)
	if err != nil {
		return res, err
	}
	res.Target = dstRoot

	if maxBytes <= 0 || maxBytes > maxArtifactExtractBytes {
		maxBytes = maxArtifactExtractBytes
	}

	f, err := os.Open(src)
	if err != nil {
		return res, err
	}
	defer f.Close()

	var reader io.Reader = f
	if compressed {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return res, fmt.Errorf("invalid gzip stream: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	tr := tar.NewReader(reader)
	entries := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return res, err
		}
		switch hdr.Typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		}

		entries++
		if entries > maxArtifactEntries {
			return res, fmt.Errorf("archive exceeds %d entries", maxArtifactEntries)
		}

		if hasTraversalOrAbs(hdr.Name) {
			return res, fmt.Errorf("archive contains an unsafe path: %s", hdr.Name)
		}
		norm := strings.ReplaceAll(hdr.Name, "\\", "/")
		name := filepath.Clean(filepath.FromSlash(norm))
		if name == "." {
			continue
		}
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return res, fmt.Errorf("archive contains an unsafe path: %s", hdr.Name)
		}
		dest := filepath.Join(dstRoot, name)
		if !isWithinDir(dstRoot, dest) {
			return res, fmt.Errorf("archive entry escapes the target: %s", hdr.Name)
		}
		realParent, err := evalExisting(filepath.Dir(dest))
		if err != nil {
			return res, err
		}
		if !isWithinDir(realRoot, realParent) {
			return res, fmt.Errorf("archive entry traverses outside the target: %s", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if st, lerr := os.Lstat(dest); lerr == nil && st.Mode()&os.ModeSymlink != 0 {
				return res, fmt.Errorf("refusing to extract directory over symlink: %s", hdr.Name)
			}
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return res, err
			}

		case tar.TypeReg, tar.TypeRegA:
			if hdr.Size < 0 {
				return res, fmt.Errorf("archive entry has negative size: %s", hdr.Name)
			}
			if hdr.Size > maxBytes || res.Bytes+hdr.Size > maxBytes {
				return res, fmt.Errorf("archive expands beyond %d MB", maxBytes>>20)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return res, err
			}
			realParent, err = evalExisting(filepath.Dir(dest))
			if err != nil {
				return res, err
			}
			if !isWithinDir(realRoot, realParent) {
				return res, fmt.Errorf("archive entry traverses outside the target: %s", hdr.Name)
			}
			if st, lerr := os.Lstat(dest); lerr == nil && st.Mode()&os.ModeSymlink != 0 {
				return res, fmt.Errorf("refusing to extract over existing symlink: %s", hdr.Name)
			}
			perm := safeTarFileMode(hdr.Mode)
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return res, err
			}
			remaining := maxBytes - res.Bytes
			n, copyErr := io.Copy(out, io.LimitReader(tr, remaining+1))
			closeErr := out.Close()
			if copyErr != nil {
				_ = os.Remove(dest)
				return res, copyErr
			}
			if n > remaining {
				_ = os.Remove(dest)
				return res, fmt.Errorf("archive expands beyond %d MB", maxBytes>>20)
			}
			if closeErr != nil {
				return res, closeErr
			}
			if err := os.Chmod(dest, perm); err != nil {
				return res, err
			}
			res.Files++
			res.Bytes += n

		case tar.TypeSymlink:
			link := strings.ReplaceAll(hdr.Linkname, "\\", "/")
			if link == "" || strings.ContainsRune(link, '\x00') {
				return res, fmt.Errorf("archive contains an invalid symlink target: %s", hdr.Name)
			}
			if strings.HasPrefix(link, "/") || filepath.IsAbs(link) {
				return res, fmt.Errorf("archive contains an unsafe absolute symlink: %s -> %s", hdr.Name, hdr.Linkname)
			}
			if len(link) >= 2 && link[1] == ':' &&
				((link[0] >= 'a' && link[0] <= 'z') || (link[0] >= 'A' && link[0] <= 'Z')) {
				return res, fmt.Errorf("archive contains an unsafe symlink: %s -> %s", hdr.Name, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return res, err
			}
			realParent, err = evalExisting(filepath.Dir(dest))
			if err != nil {
				return res, err
			}
			if !isWithinDir(realRoot, realParent) {
				return res, fmt.Errorf("archive symlink parent escapes target: %s", hdr.Name)
			}
			// Check against both the lexical parent and the real parent so
			// chained symlinks cannot escape releaseDir.
			lexicalTarget := filepath.Clean(filepath.Join(filepath.Dir(dest), filepath.FromSlash(link)))
			realTarget := filepath.Clean(filepath.Join(realParent, filepath.FromSlash(link)))
			if !isWithinDir(dstRoot, lexicalTarget) || !isWithinDir(realRoot, realTarget) {
				return res, fmt.Errorf("archive symlink escapes target: %s -> %s", hdr.Name, hdr.Linkname)
			}
			if st, lerr := os.Lstat(dest); lerr == nil {
				if st.IsDir() {
					return res, fmt.Errorf("refusing to replace directory with symlink: %s", hdr.Name)
				}
				_ = os.Remove(dest)
			}
			if err := os.Symlink(filepath.FromSlash(link), dest); err != nil {
				return res, err
			}

		case tar.TypeLink:
			if hasTraversalOrAbs(hdr.Linkname) {
				return res, fmt.Errorf("archive contains an unsafe hardlink: %s -> %s", hdr.Name, hdr.Linkname)
			}
			linkNorm := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(hdr.Linkname, "\\", "/")))
			linkSrc := filepath.Join(dstRoot, linkNorm)
			if !isWithinDir(dstRoot, linkSrc) {
				return res, fmt.Errorf("archive hardlink escapes target: %s -> %s", hdr.Name, hdr.Linkname)
			}
			realLinkSrc, err := evalExisting(linkSrc)
			if err != nil || !isWithinDir(realRoot, realLinkSrc) {
				return res, fmt.Errorf("archive hardlink escapes target: %s -> %s", hdr.Name, hdr.Linkname)
			}
			st, err := os.Lstat(linkSrc)
			if err != nil {
				return res, fmt.Errorf("archive hardlink target missing: %s -> %s", hdr.Name, hdr.Linkname)
			}
			if !st.Mode().IsRegular() {
				return res, fmt.Errorf("archive hardlink target is not a regular file: %s -> %s", hdr.Name, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return res, err
			}
			if existing, lerr := os.Lstat(dest); lerr == nil && existing.Mode()&os.ModeSymlink != 0 {
				return res, fmt.Errorf("refusing to hardlink over existing symlink: %s", hdr.Name)
			}
			_ = os.Remove(dest)
			if err := os.Link(linkSrc, dest); err != nil {
				return res, err
			}
			res.Files++

		default:
			return res, fmt.Errorf("archive contains unsupported entry type %q: %s", string(hdr.Typeflag), hdr.Name)
		}
	}
	return res, nil
}
