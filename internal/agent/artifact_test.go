//go:build linux

package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"phleet/internal/agentproto"
)

type tarEntry struct {
	name     string
	typeflag byte
	mode     int64
	body     string
	linkname string
}

func buildTestTar(t *testing.T, entries []tarEntry, gzipped bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	var tw *tar.Writer
	var gw *gzip.Writer
	if gzipped {
		gw = gzip.NewWriter(&buf)
		tw = tar.NewWriter(gw)
	} else {
		tw = tar.NewWriter(&buf)
	}
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			if tf == tar.TypeDir {
				mode = 0o755
			} else {
				mode = 0o644
			}
		}
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: tf,
			Mode:     mode,
			Size:     int64(len(e.body)),
			Linkname: e.linkname,
		}
		if tf != tar.TypeReg && tf != tar.TypeRegA {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg || tf == tar.TypeRegA {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if gw != nil {
		if err := gw.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return buf.Bytes()
}

func newTestArtifactAgent(t *testing.T) (*Agent, string) {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, ".phleet")
	a := &Agent{
		home:       home,
		roots:      []string{home},
		shPath:     "/bin/sh",
		cfg:        Config{StateDir: state, Token: "super-secret-agent-token"},
		token:      "super-secret-agent-token",
		log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		apps:       map[string]*appProcess{},
		appsPath:   filepath.Join(state, "apps.json"),
		appCPU:     map[string]appCPUSample{},
		httpClient: &http.Client{},
	}
	return a, home
}

func TestExtractTarValidAndExecBits(t *testing.T) {
	a, home := newTestArtifactAgent(t)
	data := buildTestTar(t, []tarEntry{
		{name: "bin/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "bin/run.sh", mode: 0o755, body: "#!/bin/sh\necho ok\n"},
		{name: "config.json", mode: 0o644, body: `{"ok":true}`},
		{name: "suid-bin", mode: 0o4777, body: "hi"},
		{name: "bin/run-link", typeflag: tar.TypeSymlink, linkname: "run.sh"},
		{name: "config-hard.json", typeflag: tar.TypeLink, linkname: "config.json"},
	}, true)

	archive := filepath.Join(home, "app.tar.gz")
	if err := os.WriteFile(archive, data, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "release")
	res, err := a.extractTar(archive, target, true, 10<<20)
	if err != nil {
		t.Fatalf("extractTar: %v", err)
	}
	if res.Files != 4 {
		t.Fatalf("files = %d, want 4", res.Files)
	}

	st, err := os.Stat(filepath.Join(target, "bin", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable bit preserved, got %o", st.Mode().Perm())
	}

	stCfg, err := os.Stat(filepath.Join(target, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if stCfg.Mode().Perm()&0o111 != 0 {
		t.Fatalf("expected config.json non-executable, got %o", stCfg.Mode().Perm())
	}

	stSuid, err := os.Stat(filepath.Join(target, "suid-bin"))
	if err != nil {
		t.Fatal(err)
	}
	if stSuid.Mode()&os.ModeSetuid != 0 || stSuid.Mode().Perm()&0o022 != 0 {
		t.Fatalf("expected setuid and group/world write stripped, got %v", stSuid.Mode())
	}
	if stSuid.Mode().Perm() != 0o755 {
		t.Fatalf("expected 0755 after sanitizing 04777, got %o", stSuid.Mode().Perm())
	}
}

func TestExtractTarRejectsUnsafeEntries(t *testing.T) {
	cases := []struct {
		name    string
		entries []tarEntry
	}{
		{
			name:    "parent traversal",
			entries: []tarEntry{{name: "../escape.txt", body: "bad"}},
		},
		{
			name:    "nested traversal",
			entries: []tarEntry{{name: "a/../../escape.txt", body: "bad"}},
		},
		{
			name:    "absolute path",
			entries: []tarEntry{{name: "/etc/passwd", body: "bad"}},
		},
		{
			name:    "char device",
			entries: []tarEntry{{name: "devnull", typeflag: tar.TypeChar}},
		},
		{
			name:    "fifo",
			entries: []tarEntry{{name: "pipe", typeflag: tar.TypeFifo}},
		},
		{
			name:    "escaping symlink",
			entries: []tarEntry{{name: "badlink", typeflag: tar.TypeSymlink, linkname: "../../etc/passwd"}},
		},
		{
			name:    "absolute symlink",
			entries: []tarEntry{{name: "abslink", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}},
		},
		{
			name: "chained symlink escape",
			entries: []tarEntry{
				{name: "sub/", typeflag: tar.TypeDir},
				{name: "sub/up", typeflag: tar.TypeSymlink, linkname: ".."},
				{name: "sub/up/escape", typeflag: tar.TypeSymlink, linkname: "../outside"},
			},
		},
		{
			name:    "escaping hardlink",
			entries: []tarEntry{{name: "hl", typeflag: tar.TypeLink, linkname: "../../etc/passwd"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, home := newTestArtifactAgent(t)
			data := buildTestTar(t, tc.entries, false)
			archive := filepath.Join(home, "bad.tar")
			if err := os.WriteFile(archive, data, 0o644); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(home, "out")
			if _, err := a.extractTar(archive, target, false, 10<<20); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestExtractTarEnforcesByteLimit(t *testing.T) {
	a, home := newTestArtifactAgent(t)
	big := strings.Repeat("A", 2048)
	data := buildTestTar(t, []tarEntry{{name: "big.bin", body: big}}, true)
	archive := filepath.Join(home, "bomb.tar.gz")
	if err := os.WriteFile(archive, data, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "out")
	if _, err := a.extractTar(archive, target, true, 1024); err == nil {
		t.Fatal("expected byte limit error")
	}
}

func TestDownloadArtifactSHA256AndNoBearer(t *testing.T) {
	a, home := newTestArtifactAgent(t)
	payload := buildTestTar(t, []tarEntry{{name: "hello.txt", body: "world"}}, true)
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(home, "ok.tar.gz")
	n, got, err := a.downloadArtifact(context.Background(), srv.URL+"/app.tar.gz?token=secret", dest, "SHA256:"+strings.ToUpper(hexSum))
	if err != nil {
		t.Fatalf("downloadArtifact pass: %v", err)
	}
	if n != int64(len(payload)) || got != hexSum {
		t.Fatalf("got n=%d sum=%s, want n=%d sum=%s", n, got, len(payload), hexSum)
	}
	if sawAuth != "" {
		t.Fatalf("agent leaked Authorization header: %q", sawAuth)
	}

	// Mismatch must fail and remove the temp file.
	badDest := filepath.Join(home, "bad.tar.gz")
	wrong := strings.Repeat("0", 64)
	if _, _, err := a.downloadArtifact(context.Background(), srv.URL+"/app.tar.gz", badDest, wrong); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatalf("expected temp file removed on mismatch, stat err=%v", err)
	}

	// Reject file:// and embedded creds.
	if _, _, err := a.downloadArtifact(context.Background(), "file:///etc/passwd", badDest, ""); err == nil {
		t.Fatal("expected error for file://")
	}
	if _, _, err := a.downloadArtifact(context.Background(), "https://u:p@example.com/a.tar.gz", badDest, ""); err == nil {
		t.Fatal("expected error for embedded credentials")
	}
}

func TestSanitizeLogURL(t *testing.T) {
	got := sanitizeLogURL("https://user:pass@example.com/releases/app.tar.gz?X-Amz-Signature=secret#frag")
	want := "https://example.com/releases/app.tar.gz"
	if got != want {
		t.Fatalf("sanitizeLogURL = %q, want %q", got, want)
	}
}

func TestHandleDeployArtifactTarGz(t *testing.T) {
	a, _ := newTestArtifactAgent(t)
	a.ctx = context.Background()

	payload := buildTestTar(t, []tarEntry{
		{name: "run.sh", mode: 0o755, body: "#!/bin/sh\nsleep 30\n"},
	}, true)
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	var events []agentproto.DeployEvent
	req := agentproto.DeployRequest{
		DeploymentID:   "dep-art-1",
		ProjectID:      "proj-art-1",
		Slug:           "art-worker",
		Name:           "Artifact Worker",
		Kind:           "worker",
		ArtifactURL:    srv.URL + "/release.tar.gz?secret=do-not-log",
		ArtifactSHA256: hexSum,
		StartCmd:       "./run.sh",
		KeepReleases:   3,
	}

	a.handleDeploy(context.Background(), req, func(ev agentproto.DeployEvent) {
		events = append(events, ev)
	})
	defer func() {
		a.appsMu.Lock()
		p := a.apps["art-worker"]
		a.appsMu.Unlock()
		if p != nil {
			a.stopProcess(p)
		}
	}()

	if sawAuth != "" {
		t.Fatalf("handleDeploy leaked Authorization header: %q", sawAuth)
	}

	finalStatus := ""
	var logs strings.Builder
	for _, ev := range events {
		if ev.Phase == "status" {
			finalStatus = ev.Status
		}
		if ev.Phase == "log" {
			logs.WriteString(ev.Line + "\n")
		}
	}
	if finalStatus != "active" {
		t.Fatalf("final status = %q, want active; logs:\n%s", finalStatus, logs.String())
	}
	allLogs := logs.String()
	if strings.Contains(allLogs, "do-not-log") {
		t.Fatalf("query secret leaked into deploy logs:\n%s", allLogs)
	}
	if !strings.Contains(allLogs, "verified sha256 "+hexSum[:12]) {
		t.Fatalf("expected verified sha256 prefix in logs:\n%s", allLogs)
	}
}
