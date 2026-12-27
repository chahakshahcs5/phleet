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

const DefaultRuridSocket = "/run/phleet/rurid.sock"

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
		_ = os.RemoveAll(rootfs)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		cmd := exec.CommandContext(r.Context(), rurimaBin, "pull", "-d", "-a", req.Arch, req.Image, rootfs)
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
		_, _ = io.WriteString(w, "\nPHLEET_RURID_EXIT=0\n")
		if flusher != nil {
			flusher.Flush()
		}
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

		ruriArgs := []string{"-m", dataDir, req.Mount}
		keys := make([]string, 0, len(req.Env))
		for k := range req.Env {
			if envKeyRe.MatchString(k) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			ruriArgs = append(ruriArgs, "-e", k, req.Env[k])
		}
		ruriArgs = append(ruriArgs, rootfs)
		ruriArgs = append(ruriArgs, req.Cmd...)

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		cmd := exec.CommandContext(r.Context(), ruriBin, ruriArgs...)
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
