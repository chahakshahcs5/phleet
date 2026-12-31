// Package smoke implements runtime smoke testing for phleet's engine
// catalogue. It runs engine install/init/start/health/stop sequences directly
// on a Linux host (CI) and can also drive the live control-plane API against a
// real phone.
package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"phleet/internal/enginecfg"
	"phleet/internal/engines"
)

const (
	StatusPass = "pass"
	StatusFail = "fail"
	StatusSkip = "skip"
)

type Result struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Tier       string `json:"tier"`
	Probe      string `json:"probe,omitempty"`
	Status     string `json:"status"`
	Step       string `json:"step,omitempty"`
	Reason     string `json:"reason,omitempty"`
	DurationMS int64  `json:"durationMs"`
	Output     string `json:"output,omitempty"`
	LogPath    string `json:"logPath,omitempty"`
}

type Summary struct {
	Total   int            `json:"total"`
	Passed  int            `json:"passed"`
	Failed  int            `json:"failed"`
	Skipped int            `json:"skipped"`
	ByTier  map[string]int `json:"byTier,omitempty"`
}

type Report struct {
	Mode       string   `json:"mode"`
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	StartedAt  int64    `json:"startedAt"`
	FinishedAt int64    `json:"finishedAt"`
	Results    []Result `json:"results"`
	Summary    Summary  `json:"summary"`
}

type Options struct {
	Tiers         map[string]bool
	Include       map[string]bool
	Exclude       map[string]bool
	IncludeManual bool
	Workers       int
	Timeout       time.Duration
	WorkDir       string
	Keep          bool
	KeepFailed    bool
	// OnResult, if set, is called as each non-skipped engine finishes. Callers
	// that run multiple workers must synchronize it; the CLI uses workers=1
	// or writes a single line per callback.
	OnResult func(Result)
}

func ParseSet(csv string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(csv, ",") {
		v := strings.ToLower(strings.TrimSpace(part))
		if v != "" {
			out[v] = true
		}
	}
	return out
}

func tailFile(path string, max int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if len(s) <= max {
		return s
	}
	return "…" + s[len(s)-max:]
}

func normalizeSignalName(s string) string {
	s = strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "SIG")))
	switch s {
	case "INT", "HUP", "QUIT", "KILL":
		return s
	default:
		return "TERM"
	}
}

func shellPath() string {
	if runtime.GOOS != "windows" {
		if _, err := os.Stat("/bin/sh"); err == nil {
			return "/bin/sh"
		}
	}
	return "sh"
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func safeDirName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "engine"
	}
	var b strings.Builder
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

type runningProc struct {
	cmd     *exec.Cmd
	pid     int
	done    chan struct{}
	waitErr error
}

func startShellProc(dir string, env []string, script string, log io.Writer) (*runningProc, error) {
	cmd := exec.Command(shellPath(), "-c", script)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = log
	cmd.Stderr = log
	configureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &runningProc{cmd: cmd, pid: cmd.Process.Pid, done: make(chan struct{})}
	go func() {
		p.waitErr = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *runningProc) stop(signalName string, timeout time.Duration) {
	if p == nil || p.pid <= 0 {
		return
	}
	_ = signalProcessTree(p.pid, signalName)
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	select {
	case <-p.done:
		return
	case <-time.After(timeout):
	}
	killProcessTree(p.pid)
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
	}
}

func runShellWithTimeout(dir string, env []string, script string, timeout time.Duration, log io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.Command(shellPath(), "-c", script)
	cmd.Dir = dir
	cmd.Env = env
	var out bytes.Buffer
	if log != nil {
		cmd.Stdout = io.MultiWriter(log, &out)
		cmd.Stderr = io.MultiWriter(log, &out)
	} else {
		cmd.Stdout = &out
		cmd.Stderr = &out
	}
	configureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			msg := strings.TrimSpace(out.String())
			if len(msg) > 400 {
				msg = msg[len(msg)-400:]
			}
			if msg != "" {
				return fmt.Errorf("%w: %s", err, msg)
			}
			return err
		}
		return nil
	case <-ctx.Done():
		killProcessTree(cmd.Process.Pid)
		<-done
		return fmt.Errorf("timed out after %s", timeout)
	}
}

// skipReason decides whether an engine is selected and runnable in this
// environment. An empty string means "run it".
func skipReason(eng *engines.Engine, opts Options) string {
	if eng == nil || eng.Test == nil {
		return "missing test metadata"
	}
	if opts.Exclude[eng.ID] {
		return "excluded by request"
	}
	if len(opts.Include) > 0 {
		if !opts.Include[eng.ID] {
			return "not included by request"
		}
		// Explicit includes bypass tier selection, but still must be runnable.
	} else if len(opts.Tiers) > 0 && !opts.Tiers[strings.ToLower(eng.Test.Tier)] {
		return "tier " + eng.Test.Tier + " not selected"
	}

	if eng.Test.Manual && !opts.IncludeManual && !opts.Include[eng.ID] {
		return "manual setup required"
	}
	for _, req := range eng.Test.Requires {
		switch req {
		case "postgres", "redis", "sqlite":
			return "requires external dependency: " + req
		case "container-runtime":
			if !containerRuntimeAvailable() {
				return "requires container runtime"
			}
		case "package-manager":
			// Not needed if binaries are already available (checked below).
		}
	}
	if eng.Test.Tier == "container" || eng.Runtime == "container" {
		if !containerRuntimeAvailable() {
			return "requires container runtime"
		}
	}
	if eng.Test.Tier == "package" || eng.Install == nil {
		missing := []string{}
		for _, bin := range eng.Binaries {
			if !binaryAvailable(bin) {
				missing = append(missing, bin)
			}
		}
		if len(missing) > 0 {
			return "missing binaries: " + strings.Join(missing, ", ")
		}
	}
	if runtime.GOOS == "windows" {
		return "catalog runtime smoke requires Linux"
	}
	return ""
}

// extraBinDirs returns host directories that package-based engines commonly
// install into but that are not always present on PATH (Debian/Ubuntu keeps
// PostgreSQL server binaries versioned under /usr/lib/postgresql).
func extraBinDirs() []string {
	postgresDirs, _ := filepath.Glob("/usr/lib/postgresql/*/bin")
	sort.Strings(postgresDirs)
	return append(postgresDirs, "/usr/sbin")
}

func binaryAvailable(bin string) bool {
	if strings.ContainsRune(bin, filepath.Separator) {
		_, err := exec.LookPath(bin)
		return err == nil
	}
	if _, err := exec.LookPath(bin); err == nil {
		return true
	}
	for _, dir := range extraBinDirs() {
		if st, err := os.Stat(filepath.Join(dir, bin)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func cleanupSmokeContainer(p engines.Params, image string) {
	name := engines.ContainerName(p)
	for _, rt := range []string{"docker", "podman", "udocker"} {
		if _, err := exec.LookPath(rt); err != nil {
			continue
		}
		// docker/podman use `rm`, udocker also accepts `rm -f`.
		_ = exec.Command(rt, "rm", "-f", name).Run()
		if image != "" && rt != "udocker" {
			_ = exec.Command(rt, "rmi", "-f", image).Run()
		}
	}
}

func containerRuntimeAvailable() bool {
	for _, bin := range []string{"docker", "podman", "udocker"} {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	if os.Geteuid() == 0 {
		_, errRuri := exec.LookPath("ruri")
		_, errRurima := exec.LookPath("rurima")
		if errRuri == nil && errRurima == nil {
			return true
		}
	}
	return false
}

// smokeHostNetworkContainer picks the same host-network branch as
// engines/container.go: root ruri/rurima first, then udocker, then Docker/podman.
func smokeHostNetworkContainer() bool {
	if os.Geteuid() == 0 {
		if _, errRuri := exec.LookPath("ruri"); errRuri == nil {
			if _, errRurima := exec.LookPath("rurima"); errRurima == nil {
				return true
			}
		}
	}
	_, errUdocker := exec.LookPath("udocker")
	return errUdocker == nil
}

// smokeLoopbackForwarder mirrors the agent's loopbackForwarder for host-network
// container runtimes (udocker P2 / ruri): if the container listens on
// ContainerPort rather than the allocated host port, bridge 127.0.0.1:hostPort
// to 127.0.0.1:containerPort. Docker/podman already publish hostPort via -p.
type smokeLoopbackForwarder struct {
	cancel context.CancelFunc
	done   chan struct{}
	mu     sync.Mutex
	ln     net.Listener
	conns  map[net.Conn]struct{}
}

func startSmokeLoopbackForwarder(hostPort, containerPort int, logf func(string, ...any)) *smokeLoopbackForwarder {
	ctx, cancel := context.WithCancel(context.Background())
	f := &smokeLoopbackForwarder{cancel: cancel, done: make(chan struct{}), conns: map[net.Conn]struct{}{}}
	go func() {
		defer close(f.done)
		listenAddr := fmt.Sprintf("127.0.0.1:%d", hostPort)
		targetAddr := fmt.Sprintf("127.0.0.1:%d", containerPort)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			if conn, err := net.DialTimeout("tcp", listenAddr, 100*time.Millisecond); err == nil {
				_ = conn.Close()
				return // container or publish already owns hostPort
			}
			if conn, err := net.DialTimeout("tcp", targetAddr, 100*time.Millisecond); err == nil {
				_ = conn.Close()
				ln, err := net.Listen("tcp", listenAddr)
				if err == nil {
					f.mu.Lock()
					if ctx.Err() != nil {
						f.mu.Unlock()
						_ = ln.Close()
						return
					}
					f.ln = ln
					f.mu.Unlock()
					if logf != nil {
						logf("forwarding 127.0.0.1:%d -> 127.0.0.1:%d", hostPort, containerPort)
					}
					f.serve(ctx, ln, targetAddr)
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return f
}

func (f *smokeLoopbackForwarder) serve(ctx context.Context, ln net.Listener, target string) {
	for {
		in, err := ln.Accept()
		if err != nil {
			return
		}
		f.track(in, true)
		go func(src net.Conn) {
			defer f.track(src, false)
			defer src.Close()
			dst, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", target)
			if err != nil {
				return
			}
			f.track(dst, true)
			defer f.track(dst, false)
			defer dst.Close()
			var wg sync.WaitGroup
			wg.Add(2)
			pipe := func(d, s net.Conn) {
				defer wg.Done()
				_, _ = io.Copy(d, s)
				if cw, ok := d.(interface{ CloseWrite() error }); ok {
					_ = cw.CloseWrite()
				}
			}
			go pipe(src, dst)
			go pipe(dst, src)
			wg.Wait()
		}(in)
	}
}

func (f *smokeLoopbackForwarder) track(c net.Conn, add bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if add {
		f.conns[c] = struct{}{}
	} else {
		delete(f.conns, c)
	}
}

func (f *smokeLoopbackForwarder) close() {
	if f == nil {
		return
	}
	f.cancel()
	f.mu.Lock()
	ln := f.ln
	f.ln = nil
	conns := make([]net.Conn, 0, len(f.conns))
	for c := range f.conns {
		conns = append(conns, c)
	}
	f.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	<-f.done
}

// RunCatalog runs selected engines and reports every engine in the manifest
// (unselected engines appear as skipped with a reason).
func RunCatalog(opts Options) Report {
	started := time.Now().Unix()
	rep := Report{
		Mode:      "catalog",
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		StartedAt: started,
		Results:   []Result{},
	}
	all := engines.All()
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if opts.Workers <= 0 {
		opts.Workers = 1
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 180 * time.Second
	}
	results := make([]Result, len(all))
	var wg sync.WaitGroup
	sem := make(chan struct{}, opts.Workers)

	for i, eng := range all {
		if reason := skipReason(eng, opts); reason != "" {
			tier := ""
			if eng.Test != nil {
				tier = eng.Test.Tier
			}
			results[i] = Result{ID: eng.ID, Name: eng.Name, Tier: tier, Status: StatusSkip, Reason: reason}
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, e *engines.Engine) {
			defer wg.Done()
			defer func() { <-sem }()
			res := runEngine(e, opts)
			results[idx] = res
			if opts.OnResult != nil {
				opts.OnResult(res)
			}
		}(i, eng)
	}
	wg.Wait()
	rep.Results = results
	rep.FinishedAt = time.Now().Unix()
	rep.Summary = summarize(results)
	return rep
}

func summarize(results []Result) Summary {
	s := Summary{Total: len(results), ByTier: map[string]int{}}
	for _, r := range results {
		switch r.Status {
		case StatusPass:
			s.Passed++
		case StatusFail:
			s.Failed++
		default:
			s.Skipped++
		}
		if r.Tier != "" {
			s.ByTier[r.Tier]++
		}
	}
	return s
}

func runEngine(eng *engines.Engine, opts Options) (res Result) {
	started := time.Now()
	res = Result{ID: eng.ID, Name: eng.Name, Tier: eng.Test.Tier, Probe: eng.Test.Probe}
	root := opts.WorkDir
	cleanupRoot := false
	if root == "" {
		var err error
		root, err = os.MkdirTemp("", "phleet-smoke-")
		if err != nil {
			res.Status = StatusFail
			res.Step = "setup"
			res.Reason = err.Error()
			res.DurationMS = time.Since(started).Milliseconds()
			return res
		}
		cleanupRoot = true
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if cleanupRoot {
		defer func() {
			if !opts.Keep && !(opts.KeepFailed && res.Status == StatusFail) {
				_ = os.RemoveAll(root)
			}
		}()
	}
	work := filepath.Join(root, safeDirName(eng.ID))
	_ = os.RemoveAll(work)
	home := filepath.Join(work, "home")
	state := filepath.Join(work, "state")
	dataDir := filepath.Join(work, "data")
	tmpDir := filepath.Join(work, "tmp")
	for _, d := range []string{home, state, dataDir, tmpDir, filepath.Join(state, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			res.Status = StatusFail
			res.Step = "setup"
			res.Reason = err.Error()
			res.DurationMS = time.Since(started).Milliseconds()
			return res
		}
	}
	logPath := filepath.Join(work, "run.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		res.Status = StatusFail
		res.Step = "setup"
		res.Reason = err.Error()
		res.DurationMS = time.Since(started).Milliseconds()
		return res
	}
	defer func() {
		_ = logFile.Close()
		res.DurationMS = time.Since(started).Milliseconds()
		if res.Status == StatusFail {
			res.Output = tailFile(logPath, 1800)
		}
		keep := opts.Keep || (opts.KeepFailed && res.Status == StatusFail)
		if keep {
			res.LogPath = logPath
		} else {
			_ = os.RemoveAll(work)
		}
	}()
	logf := func(format string, args ...any) {
		_, _ = fmt.Fprintf(logFile, format+"\n", args...)
	}
	fail := func(step, msg string) Result {
		res.Status = StatusFail
		res.Step = step
		res.Reason = msg
		return res
	}

	port, err := freePort()
	if err != nil {
		return fail("setup", "cannot allocate port: "+err.Error())
	}
	params := engines.Params{
		DataDir: dataDir, Port: port, User: "smoke", Password: "smokepass-0123456789-abcdefghijklmnop", Database: "smoke",
		Superuser: "smokeadmin", SuperPassword: "smokesuper-0123456789-abcdefghijklmnop", ReplicaUser: "smokerepl", ReplicaPass: "smokereplpass-0123456789-abcdefghijklmnop",
		Slug: eng.ID, Name: eng.Name, AddonID: "smoke-" + eng.ID,
	}
	if eng.Kind == engines.KindFile || eng.Kind == engines.KindAnalytics {
		ext := ".sqlite"
		if eng.ID == "duckdb" {
			ext = ".duckdb"
		}
		params.File = filepath.Join(dataDir, "smoke"+ext)
	}
	plan, err := engines.BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{})
	if err != nil {
		return fail("config", err.Error())
	}
	params = plan.Params
	env := append([]string{}, os.Environ()...)
	env = append(env,
		"HOME="+home,
		"TMPDIR="+tmpDir,
		"PHLEET_STATE_DIR="+state,
		"DEBIAN_FRONTEND=noninteractive",
	)
	pathParts := append([]string{filepath.Join(state, "bin")}, extraBinDirs()...)
	pathParts = append(pathParts, os.Getenv("PATH"))
	pathVal := strings.Join(pathParts, string(os.PathListSeparator))
	env = append(env, "PATH="+pathVal)
	processEnv := append(append([]string{}, env...), mapToEnv(plan.Env)...)

	stepTimeout := opts.Timeout
	if stepTimeout < 30*time.Second {
		stepTimeout = 30 * time.Second
	}

	// 1. Install (static binaries or embedded binaries with a custom installer).
	if eng.Install != nil {
		script := engines.InstallScriptFor(eng, params, "pkg")
		if strings.TrimSpace(script) != "" {
			logf("== install ==")
			if err := runShellWithTimeout(home, env, script, stepTimeout, logFile); err != nil {
				return fail("install", err.Error())
			}
		}
	}

	// 2. Init (downloads static bundles, initialises databases).
	if eng.Init != nil {
		if script := strings.TrimSpace(eng.Init(params)); script != "" {
			logf("== init ==")
			if err := runShellWithTimeout(dataDir, env, script, stepTimeout, logFile); err != nil {
				return fail("init", err.Error())
			}
		}
	}

	// 3. Managed config files.
	if len(plan.Files) > 0 {
		logf("== config files ==")
		if err := engines.WriteConfigFiles(dataDir, plan.Files); err != nil {
			return fail("config files", err.Error())
		}
	}

	// Static bundles only need to extract and contain an entry page.
	if eng.Runtime == "static" {
		index := filepath.Join(dataDir, "www", "index.html")
		if st, err := os.Stat(index); err != nil || st.IsDir() {
			return fail("static bundle", "www/index.html was not extracted")
		}
		res.Status = StatusPass
		res.Step = "static"
		return res
	}

	// Embedded engines have no process.
	if eng.Embedded {
		if eng.Health != nil {
			if h := strings.TrimSpace(eng.Health(params)); h != "" {
				logf("== health ==")
				if err := runShellWithTimeout(dataDir, env, h, 30*time.Second, logFile); err != nil {
					return fail("health", err.Error())
				}
			}
		}
		if params.File != "" {
			if st, err := os.Stat(params.File); err != nil || st.IsDir() {
				return fail("health", "database file was not created: "+params.File)
			}
		}
		res.Status = StatusPass
		res.Step = "embedded"
		return res
	}

	// 4. Start process and wait for health.
	if strings.TrimSpace(plan.Command) == "" {
		return fail("start", "rendered start command is empty")
	}
	logf("== start ==")
	proc, err := startShellProc(dataDir, processEnv, plan.Command, logFile)
	if err != nil {
		return fail("start", err.Error())
	}
	var forwarder *smokeLoopbackForwarder
	if eng.Runtime == "container" && smokeHostNetworkContainer() && eng.ContainerPort > 0 && eng.ContainerPort != params.Port {
		forwarder = startSmokeLoopbackForwarder(params.Port, eng.ContainerPort, func(format string, args ...any) {
			logf(format, args...)
		})
	}
	defer func() {
		stopTimeout := time.Duration(eng.StopTimeout) * time.Second
		if stopTimeout <= 0 {
			stopTimeout = 10 * time.Second
		}
		proc.stop(eng.StopSignal, stopTimeout)
		forwarder.close()
		if eng.Runtime == "container" {
			cleanupSmokeContainer(params, eng.ContainerImage)
		}
	}()

	healthCmd := ""
	if eng.Health != nil {
		healthCmd = strings.TrimSpace(eng.Health(params))
	}
	deadline := time.Now().Add(opts.Timeout)
	var lastHealthErr error
	healthy := false
	for time.Now().Before(deadline) {
		select {
		case <-proc.done:
			return fail("process", fmt.Sprintf("exited before becoming healthy: %v", proc.waitErr))
		default:
		}
		if healthCmd != "" {
			if err := runShellWithTimeout(dataDir, processEnv, healthCmd, 15*time.Second, nil); err == nil {
				healthy = true
				break
			} else {
				lastHealthErr = err
			}
		} else if eng.DefaultPort == 0 && time.Since(started) > 2*time.Second {
			healthy = true
			break
		} else if params.Port > 0 {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", params.Port), 600*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				healthy = true
				break
			}
			lastHealthErr = err
		} else if time.Since(started) > 2*time.Second {
			healthy = true
			break
		}
		select {
		case <-proc.done:
			return fail("process", fmt.Sprintf("exited before becoming healthy: %v", proc.waitErr))
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !healthy {
		if lastHealthErr != nil {
			return fail("health", "not healthy before timeout: "+lastHealthErr.Error())
		}
		return fail("health", "not healthy before timeout")
	}
	// A command can pass its health check and exit immediately afterwards.
	// Give the process a brief settle window so a crash-on-start is reported
	// as a failure instead of a false pass.
	select {
	case <-proc.done:
		return fail("process", fmt.Sprintf("exited after health check: %v", proc.waitErr))
	case <-time.After(50 * time.Millisecond):
	}

	if eng.PostStart != nil {
		if script := strings.TrimSpace(eng.PostStart(params)); script != "" {
			logf("== post-start ==")
			if err := runShellWithTimeout(dataDir, env, script, 60*time.Second, logFile); err != nil {
				return fail("post-start", err.Error())
			}
		}
	}
	res.Status = StatusPass
	res.Step = "running"
	return res
}

func mapToEnv(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}

// MarshalReport returns an indented JSON report ending in a newline.
func MarshalReport(rep any) ([]byte, error) {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// WriteJSONBytes writes report bytes to path (or stdout when path is "-").
func WriteJSONBytes(b []byte, path string) error {
	if path == "" || path == "-" {
		_, err := os.Stdout.Write(b)
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, b, 0o644)
}

// WriteReport writes a pretty JSON report to path (or stdout when path is "-").
func WriteReport(rep Report, path string) error {
	b, err := MarshalReport(rep)
	if err != nil {
		return err
	}
	return WriteJSONBytes(b, path)
}

// PrintReport prints a compact human summary.
func FormatResultLine(r Result) string {
	line := fmt.Sprintf("%-4s %-28s %-9s %-6s %6dms", strings.ToUpper(r.Status), r.ID, r.Tier, r.Step, r.DurationMS)
	if r.Reason != "" {
		line += "  " + firstLine(r.Reason)
	}
	return line
}

func PrintReport(rep Report, out io.Writer) {
	if out == nil {
		out = os.Stdout
	}
	fmt.Fprintf(out, "\nRuntime smoke [%s] %s/%s: total=%d passed=%d failed=%d skipped=%d\n",
		rep.Mode, rep.OS, rep.Arch, rep.Summary.Total, rep.Summary.Passed, rep.Summary.Failed, rep.Summary.Skipped)
	for _, r := range rep.Results {
		if r.Status == StatusSkip {
			continue
		}
		fmt.Fprintln(out, "  "+FormatResultLine(r))
	}
	if rep.Summary.Skipped > 0 {
		fmt.Fprintf(out, "  ... %d skipped (use JSON report for reasons)\n", rep.Summary.Skipped)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 140 {
		s = s[:140] + "…"
	}
	return s
}

var ErrNotSupported = errors.New("runtime smoke requires Linux")
