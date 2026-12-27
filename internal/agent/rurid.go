//go:build linux

package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultRuridSocket = "/run/phleet/rurid.sock"
	ociConfigFileName  = ".phleet-oci.json"
)

type ociRuntimeConfig struct {
	Env        map[string]string `json:"env,omitempty"`
	Entrypoint []string          `json:"entrypoint,omitempty"`
	Cmd        []string          `json:"cmd,omitempty"`
	WorkingDir string            `json:"workingDir,omitempty"`
}

var (
	ociImageRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]{0,200}$`)
	envKeyRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

// ruridPullReq describes a restricted OCI pull performed by the root helper.
type ruridPullReq struct {
	Image         string `json:"image"`
	Rootfs        string `json:"rootfs"`
	DataDir       string `json:"dataDir"`
	Mount         string `json:"mount"`
	Arch          string `json:"arch"`
	Port          int    `json:"port"`
	ContainerPort int    `json:"containerPort"`
}

// ruridRunReq describes a restricted ruri container run performed by the root helper.
type ruridRunReq struct {
	Rootfs        string            `json:"rootfs"`
	DataDir       string            `json:"dataDir"`
	Mount         string            `json:"mount"`
	Env           map[string]string `json:"env,omitempty"`
	Cmd           []string          `json:"cmd,omitempty"`
	Port          int               `json:"port"`
	ContainerPort int               `json:"containerPort"`
}

func ruridSocketPath() string {
	if v := strings.TrimSpace(os.Getenv("PHLEET_RURID_SOCK")); v != "" {
		return v
	}
	return DefaultRuridSocket
}

// ruridSocketAvailable returns true when the root ruri helper socket exists and
// answers its /health endpoint.
func ruridSocketAvailable() bool {
	sock := ruridSocketPath()
	st, err := os.Stat(sock)
	if err != nil || st.Mode()&os.ModeSocket == 0 {
		return false
	}
	cl := newUnixHTTPClient(sock, 2*time.Second)
	resp, err := cl.Get("http://unix/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var h struct {
		OK     bool `json:"ok"`
		Ruri   bool `json:"ruri"`
		Rurima bool `json:"rurima"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&h); err != nil {
		return false
	}
	return h.OK && h.Ruri && h.Rurima
}

func newUnixHTTPClient(sock string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			},
		},
	}
}

func validateRuridPath(allowRoot, p string) (string, error) {
	if p == "" || !filepath.IsAbs(p) {
		return "", fmt.Errorf("path %q must be absolute", p)
	}
	clean := filepath.Clean(p)
	rootClean := filepath.Clean(allowRoot)
	if clean == rootClean || !strings.HasPrefix(clean, rootClean+string(os.PathSeparator)) {
		return "", fmt.Errorf("path %q escapes allowed root %q", p, allowRoot)
	}
	if resolved, err := evalExisting(clean); err == nil {
		rootResolved, rerr := evalExisting(rootClean)
		if rerr != nil {
			rootResolved = rootClean
		}
		if resolved == rootResolved || !strings.HasPrefix(resolved, rootResolved+string(os.PathSeparator)) {
			return "", fmt.Errorf("path %q resolves outside allowed root %q", p, allowRoot)
		}
		return resolved, nil
	}
	return clean, nil
}

func validateRuridMount(m string) error {
	if m == "" || m[0] != '/' || strings.Contains(m, "..") || strings.ContainsRune(m, 0) {
		return fmt.Errorf("invalid mount target %q", m)
	}
	return nil
}

func rewriteNginxPort80(rootfs string, hostPort, containerPort int) {
	if containerPort != 80 || hostPort <= 0 || hostPort > 65535 {
		return
	}
	conf := filepath.Join(rootfs, "etc", "nginx", "conf.d", "default.conf")
	b, err := os.ReadFile(conf)
	if err != nil {
		return
	}
	re := regexp.MustCompile(`listen[ \t]+80;`)
	updated := re.ReplaceAll(b, []byte(fmt.Sprintf("listen 127.0.0.1:%d;", hostPort)))
	if !bytes.Equal(b, updated) {
		_ = os.WriteFile(conf, updated, 0o644)
	}
}

// RunRurid starts the root-only Unix-socket helper that executes rurima/ruri
// strictly for container directories under allowRoot.
func RunRurid(args []string) error {
	fs := flag.NewFlagSet("rurid", flag.ContinueOnError)
	sock := fs.String("sock", DefaultRuridSocket, "unix socket path")
	groupName := fs.String("group", "phleet", "group granted 0660 access to the socket")
	allowRoot := fs.String("allow-root", "/home/phleet/phleet/services", "allowed parent directory for container rootfs/data")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("rurid must run as root")
	}
	_ = os.Chdir("/")
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := os.MkdirAll(filepath.Dir(*sock), 0o755); err != nil {
		return err
	}
	_ = os.Remove(*sock)
	ln, err := net.Listen("unix", *sock)
	if err != nil {
		return err
	}
	defer func() {
		_ = ln.Close()
		_ = os.Remove(*sock)
	}()
	if g, err := user.LookupGroup(*groupName); err == nil {
		if gid, err := strconv.Atoi(g.Gid); err == nil {
			_ = os.Chown(*sock, 0, gid)
		}
	}
	if err := os.Chmod(*sock, 0o660); err != nil {
		return err
	}

	ruriBin, hasRuri := lookTool("ruri")
	rurimaBin, hasRurima := lookTool("rurima")
	if !hasRuri {
		ruriBin = "ruri"
	}
	if !hasRurima {
		rurimaBin = "rurima"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, ruriOK := lookTool(ruriBin)
		_, rurimaOK := lookTool(rurimaBin)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"ruri":   ruriOK,
			"rurima": rurimaOK,
		})
	})
	mux.HandleFunc("/pull", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req ruridPullReq
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if !ociImageRe.MatchString(req.Image) {
			http.Error(w, "invalid image reference", http.StatusBadRequest)
			return
		}
		if req.Arch != "arm64" && req.Arch != "amd64" {
			http.Error(w, "invalid arch", http.StatusBadRequest)
			return
		}
		if err := validateRuridMount(req.Mount); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rootfs, err := validateRuridPath(*allowRoot, req.Rootfs)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		dataDir, err := validateRuridPath(*allowRoot, req.DataDir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := umountRuriRootfs(r.Context(), ruriBin, rootfs); err != nil {
			http.Error(w, "refusing to replace mounted rootfs: "+err.Error(), http.StatusConflict)
			return
		}
		_ = os.RemoveAll(rootfs)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		cmd := exec.CommandContext(r.Context(), rurimaBin, "pull", "-d", "-a", req.Arch, req.Image, rootfs)
		cmd.Dir = "/"
		log.Info("rurid pull", "image", req.Image, "rootfs", rootfs, "arch", req.Arch)
		if err := streamCmdToWriter(cmd, w, flusher); err != nil {
			_, _ = fmt.Fprintf(w, "\nPHLEET_RURID_EXIT=1 %s\n", err.Error())
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
		_ = os.MkdirAll(filepath.Join(rootfs, filepath.FromSlash(strings.TrimPrefix(req.Mount, "/"))), 0o755)
		rewriteNginxPort80(rootfs, req.Port, req.ContainerPort)
		if ociCfg, err := fetchOCIConfig(r.Context(), req.Image, req.Arch); err == nil {
			if b, merr := json.MarshalIndent(ociCfg, "", "  "); merr == nil {
				_ = os.WriteFile(filepath.Join(rootfs, ociConfigFileName), b, 0o644)
			}
			log.Info("rurid saved oci config", "image", req.Image, "entrypoint", ociCfg.Entrypoint, "cmd", ociCfg.Cmd, "workdir", ociCfg.WorkingDir)
		} else {
			log.Warn("rurid oci config fetch failed", "image", req.Image, "err", err)
			_, _ = fmt.Fprintf(w, "warning: could not fetch OCI config for %s: %s\n", req.Image, err.Error())
		}
		_, _ = io.WriteString(w, "\nPHLEET_RURID_EXIT=0\n")
		if flusher != nil {
			flusher.Flush()
		}
	})
	mux.HandleFunc("/remove", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Rootfs string `json:"rootfs"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		rootfs, err := validateRuridPath(*allowRoot, req.Rootfs)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if err := umountRuriRootfs(r.Context(), ruriBin, rootfs); err != nil {
			http.Error(w, "refusing to remove mounted rootfs: "+err.Error(), http.StatusConflict)
			return
		}
		log.Info("rurid remove", "rootfs", rootfs)
		if err := os.RemoveAll(rootfs); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	mux.HandleFunc("/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req ruridRunReq
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := validateRuridMount(req.Mount); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rootfs, err := validateRuridPath(*allowRoot, req.Rootfs)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		dataDir, err := validateRuridPath(*allowRoot, req.DataDir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if st, err := os.Stat(rootfs); err != nil || !st.IsDir() {
			http.Error(w, "rootfs missing", http.StatusNotFound)
			return
		}
		_ = os.MkdirAll(dataDir, 0o755)
		_ = os.MkdirAll(filepath.Join(rootfs, filepath.FromSlash(strings.TrimPrefix(req.Mount, "/"))), 0o755)
		rewriteNginxPort80(rootfs, req.Port, req.ContainerPort)

		var ociCfg *ociRuntimeConfig
		if b, err := os.ReadFile(filepath.Join(rootfs, ociConfigFileName)); err == nil {
			var parsed ociRuntimeConfig
			if json.Unmarshal(b, &parsed) == nil {
				ociCfg = &parsed
			}
		}
		ruriArgs := buildRuriArgs(dataDir, req.Mount, rootfs, ociCfg, req.Env, req.Cmd)

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		cmd := exec.CommandContext(r.Context(), ruriBin, ruriArgs...)
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			if cmd.Process != nil {
				return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			}
			return nil
		}
		log.Info("rurid run", "rootfs", rootfs, "port", req.Port)
		if err := streamCmdToWriter(cmd, w, flusher); err != nil {
			_, _ = fmt.Fprintf(w, "\nPHLEET_RURID_EXIT=1 %s\n", err.Error())
		} else {
			_, _ = io.WriteString(w, "\nPHLEET_RURID_EXIT=0\n")
		}
		if flusher != nil {
			flusher.Flush()
		}
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Info("rurid listening", "sock", *sock, "group", *groupName, "allowRoot", *allowRoot)
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func streamCmdToWriter(cmd *exec.Cmd, w io.Writer, flusher http.Flusher) error {
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			_, _ = io.WriteString(w, sc.Text()+"\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}()
	err := cmd.Wait()
	_ = pw.Close()
	<-done
	_ = pr.Close()
	return err
}

func removeRuriRootfsViaHelper(ctx context.Context, rootfs string) error {
	if !ruridSocketAvailable() {
		return nil
	}
	b, err := json.Marshal(map[string]string{"rootfs": rootfs})
	if err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, "http://unix/remove", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	cl := newUnixHTTPClient(ruridSocketPath(), 30*time.Second)
	resp, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("rurid remove HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// RunRuriClient is the unprivileged client side invoked by container scripts.
func RunRuriClient(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: phleet-agent ruri-client <pull|run> [flags]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("ruri-client "+sub, flag.ContinueOnError)
	sock := fs.String("sock", ruridSocketPath(), "rurid unix socket")
	image := fs.String("image", "", "OCI image (pull)")
	rootfs := fs.String("rootfs", "", "container rootfs path")
	dataDir := fs.String("data", "", "persistent data directory")
	mount := fs.String("mount", "/data", "container mount target")
	arch := fs.String("arch", "arm64", "image arch")
	port := fs.Int("port", 0, "allocated loopback port")
	cPort := fs.Int("cport", 0, "container port")
	var envs multiEnvFlag
	fs.Var(&envs, "env", "KEY=VALUE environment variable (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	var endpoint string
	var payload any
	switch sub {
	case "pull":
		endpoint = "http://unix/pull"
		payload = ruridPullReq{
			Image: *image, Rootfs: *rootfs, DataDir: *dataDir,
			Mount: *mount, Arch: *arch, Port: *port, ContainerPort: *cPort,
		}
	case "run":
		endpoint = "http://unix/run"
		envMap := map[string]string{}
		for _, kv := range envs {
			if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
				envMap[k] = v
			}
		}
		payload = ruridRunReq{
			Rootfs: *rootfs, DataDir: *dataDir, Mount: *mount,
			Env: envMap, Cmd: fs.Args(), Port: *port, ContainerPort: *cPort,
		}
	default:
		return fmt.Errorf("unknown ruri-client subcommand %q", sub)
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	cl := newUnixHTTPClient(*sock, 0)
	resp, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("rurid HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	exitCode := 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "PHLEET_RURID_EXIT=") {
			if !strings.HasPrefix(line, "PHLEET_RURID_EXIT=0") {
				exitCode = 1
				fmt.Fprintln(os.Stderr, strings.TrimPrefix(line, "PHLEET_RURID_EXIT="))
			}
			continue
		}
		fmt.Println(line)
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		return err
	}
	if exitCode != 0 {
		return errors.New("container command failed")
	}
	return nil
}

type multiEnvFlag []string

func (m *multiEnvFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiEnvFlag) Set(v string) error { *m = append(*m, v); return nil }

// splitOCIImageRef splits an image reference into registry host, repository
// path, and tag/digest ref using Docker Hub defaults.
func splitOCIImageRef(image string) (registry, repo, ref string) {
	ref = "latest"
	name := image
	if idx := strings.IndexByte(image, '@'); idx >= 0 {
		name = image[:idx]
		ref = image[idx+1:]
	} else {
		lastSlash := strings.LastIndexByte(image, '/')
		lastColon := strings.LastIndexByte(image, ':')
		if lastColon > lastSlash {
			name = image[:lastColon]
			ref = image[lastColon+1:]
		}
	}
	registry = "registry-1.docker.io"
	repo = name
	if first, rest, ok := strings.Cut(name, "/"); ok {
		if strings.ContainsAny(first, ".:") || first == "localhost" {
			registry = first
			repo = rest
			if registry == "docker.io" || registry == "index.docker.io" {
				registry = "registry-1.docker.io"
			}
		}
	}
	if registry == "registry-1.docker.io" && !strings.ContainsRune(repo, '/') {
		repo = "library/" + repo
	}
	return registry, repo, ref
}

func parseWWWAuth(hdr string) (realm, service, scope string) {
	hdr = strings.TrimSpace(hdr)
	if len(hdr) < 7 || !strings.EqualFold(hdr[:7], "Bearer ") {
		return "", "", ""
	}
	rest := hdr[7:]
	re := regexp.MustCompile(`([a-zA-Z]+)="([^"]*)"`)
	for _, m := range re.FindAllStringSubmatch(rest, -1) {
		switch strings.ToLower(m[1]) {
		case "realm":
			realm = m[2]
		case "service":
			service = m[2]
		case "scope":
			scope = m[2]
		}
	}
	return realm, service, scope
}

func ociGet(ctx context.Context, cl *http.Client, target, accept, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return cl.Do(req)
}

func fetchOCIToken(ctx context.Context, cl *http.Client, authHdr string) (string, error) {
	realm, service, scope := parseWWWAuth(authHdr)
	if realm == "" {
		return "", fmt.Errorf("unsupported WWW-Authenticate header: %q", authHdr)
	}
	u, err := url.Parse(realm)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if service != "" {
		q.Set("service", service)
	}
	if scope != "" {
		q.Set("scope", scope)
	}
	u.RawQuery = q.Encode()
	resp, err := ociGet(ctx, cl, u.String(), "application/json", "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint returned HTTP %d", resp.StatusCode)
	}
	var tr struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tr); err != nil {
		return "", err
	}
	if tr.Token != "" {
		return tr.Token, nil
	}
	return tr.AccessToken, nil
}

func ociGetWithAuth(ctx context.Context, cl *http.Client, target, accept string, token *string) ([]byte, error) {
	resp, err := ociGet(ctx, cl, target, accept, *token)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		authHdr := resp.Header.Get("WWW-Authenticate")
		_ = resp.Body.Close()
		tok, terr := fetchOCIToken(ctx, cl, authHdr)
		if terr != nil {
			return nil, terr
		}
		*token = tok
		resp, err = ociGet(ctx, cl, target, accept, *token)
		if err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, target, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// fetchOCIConfig retrieves the OCI image Entrypoint, Cmd, WorkingDir, and Env
// for image+arch straight from the registry so ruri receives exact argv arrays.
func fetchOCIConfig(ctx context.Context, image, arch string) (*ociRuntimeConfig, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	registry, repo, ref := splitOCIImageRef(image)
	cl := &http.Client{Timeout: 25 * time.Second}
	accept := strings.Join([]string{
		"application/vnd.oci.image.index.v1+json",
		"application/vnd.docker.distribution.manifest.list.v2+json",
		"application/vnd.oci.image.manifest.v1+json",
		"application/vnd.docker.distribution.manifest.v2+json",
	}, ", ")
	token := ""
	manifestURL := fmt.Sprintf("https://%s/v2/%s/manifests/%s", registry, repo, ref)
	body, err := ociGetWithAuth(cctx, cl, manifestURL, accept, &token)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform struct {
				OS           string `json:"os"`
				Architecture string `json:"architecture"`
			} `json:"platform"`
		} `json:"manifests"`
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	configDigest := doc.Config.Digest
	if configDigest == "" && len(doc.Manifests) > 0 {
		var chosen string
		for _, m := range doc.Manifests {
			if m.Platform.OS == "linux" && m.Platform.Architecture == arch {
				chosen = m.Digest
				break
			}
		}
		if chosen == "" {
			return nil, fmt.Errorf("no linux/%s manifest found for %s", arch, image)
		}
		subURL := fmt.Sprintf("https://%s/v2/%s/manifests/%s", registry, repo, chosen)
		subBody, err := ociGetWithAuth(cctx, cl, subURL, accept, &token)
		if err != nil {
			return nil, err
		}
		var sub struct {
			Config struct {
				Digest string `json:"digest"`
			} `json:"config"`
		}
		if err := json.Unmarshal(subBody, &sub); err != nil {
			return nil, err
		}
		configDigest = sub.Config.Digest
	}
	if configDigest == "" {
		return nil, fmt.Errorf("missing config digest for %s", image)
	}
	blobURL := fmt.Sprintf("https://%s/v2/%s/blobs/%s", registry, repo, configDigest)
	cfgBody, err := ociGetWithAuth(cctx, cl, blobURL, "application/json", &token)
	if err != nil {
		return nil, err
	}
	var imgCfg struct {
		Config struct {
			Env        []string `json:"Env"`
			Entrypoint []string `json:"Entrypoint"`
			Cmd        []string `json:"Cmd"`
			WorkingDir string   `json:"WorkingDir"`
		} `json:"config"`
	}
	if err := json.Unmarshal(cfgBody, &imgCfg); err != nil {
		return nil, err
	}
	out := &ociRuntimeConfig{
		Entrypoint: imgCfg.Config.Entrypoint,
		Cmd:        imgCfg.Config.Cmd,
		WorkingDir: imgCfg.Config.WorkingDir,
	}
	if len(imgCfg.Config.Env) > 0 {
		out.Env = make(map[string]string, len(imgCfg.Config.Env))
		for _, kv := range imgCfg.Config.Env {
			if k, v, ok := strings.Cut(kv, "="); ok && envKeyRe.MatchString(k) {
				out.Env[k] = v
			}
		}
	}
	return out, nil
}

// umountRuriRootfs unmounts any leftover ruri bind mounts under rootfs before
// removal and refuses to continue if mounts still exist under rootfs.
func umountRuriRootfs(ctx context.Context, ruriBin, rootfs string) error {
	if !hasMountUnder(rootfs) {
		return nil
	}
	uctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_ = exec.CommandContext(uctx, ruriBin, "-U", rootfs).Run()
	if hasMountUnder(rootfs) {
		return fmt.Errorf("mounts still active under %s", rootfs)
	}
	return nil
}

func hasMountUnder(dir string) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	prefix := filepath.Clean(dir)
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mp := fields[1]
		if mp == prefix || strings.HasPrefix(mp, prefix+"/") {
			return true
		}
	}
	return false
}

// buildRuriArgs assembles the exact ruri command line merging OCI image
// defaults with phleet-supplied env overrides and command arguments.
func buildRuriArgs(dataDir, mount, rootfs string, oci *ociRuntimeConfig, reqEnv map[string]string, reqCmd []string) []string {
	wd := "/"
	if oci != nil && oci.WorkingDir != "" && oci.WorkingDir[0] == '/' && !strings.Contains(oci.WorkingDir, "..") {
		wd = oci.WorkingDir
	}
	// Keep CAP_NET_RAW so Android kernels with CONFIG_ANDROID_PARANOID_NETWORK
	// allow AF_INET sockets inside ruri containers while keeping all other
	// privileged capabilities dropped.
	args := []string{"-k", "cap_net_raw", "-w", "-W", wd, "-m", dataDir, mount}

	mergedEnv := map[string]string{}
	if oci != nil {
		for k, v := range oci.Env {
			if envKeyRe.MatchString(k) {
				mergedEnv[k] = v
			}
		}
	}
	for k, v := range reqEnv {
		if envKeyRe.MatchString(k) {
			mergedEnv[k] = v
		}
	}
	if _, ok := mergedEnv["PATH"]; !ok {
		mergedEnv["PATH"] = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	keys := make([]string, 0, len(mergedEnv))
	for k := range mergedEnv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, "-e", k, mergedEnv[k])
	}

	args = append(args, rootfs)
	if len(reqCmd) > 0 {
		args = append(args, reqCmd...)
	} else if oci != nil {
		args = append(args, oci.Entrypoint...)
		args = append(args, oci.Cmd...)
	}
	return args
}
