//go:build linux

package agent

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"phleet/internal/agentproto"
)

func newCleanupTestAgent(t *testing.T) *Agent {
	t.Helper()
	home := t.TempDir()
	return &Agent{
		home:     home,
		log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		ctx:      context.Background(),
		apps:     map[string]*appProcess{},
		appsPath: filepath.Join(home, ".phleet", "apps.json"),
		appCPU:   map[string]appCPUSample{},
		relays:   map[string]*relayListener{},
	}
}

func TestDeleteWorkloadPurgesFailedProvisionDataAndIsIdempotent(t *testing.T) {
	a := newCleanupTestAgent(t)
	slug := "smoke-postgres"
	dataDir := filepath.Join(a.addonRoot(), slug)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, ".phleet-addon"), []byte("id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "PG_VERSION"), []byte("17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	appBase := a.appBase(slug)
	if err := os.MkdirAll(filepath.Join(appBase, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appBase, "logs", "app.log"), []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Simulate a failed provisioning: the supervisor entry exists and has a
	// data directory, but no process was ever started.
	p := a.ensureApp(slug, "Smoke Postgres", 0)
	p.mu.Lock()
	p.spec.Addon = true
	p.spec.AddonID = "addon-1"
	p.spec.DataDir = dataDir
	p.spec.ReleaseDir = dataDir
	p.status = "failed"
	p.mu.Unlock()

	err := a.addonControl(agentproto.AddonControlRequest{
		AddonID: "addon-1", Slug: slug, Action: "delete", PurgeData: true, DataDir: dataDir,
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, ok := a.apps[slug]; ok {
		t.Fatalf("supervisor entry survived delete")
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("data dir survived purge: %v", err)
	}
	if _, err := os.Stat(appBase); !os.IsNotExist(err) {
		t.Fatalf("app base survived delete: %v", err)
	}

	// A retry after the in-memory entry is gone must still clean a stale data
	// directory left behind by an older agent or a failed delete.
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, ".phleet-addon"), []byte("id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = a.addonControl(agentproto.AddonControlRequest{Slug: slug, Action: "delete", PurgeData: true, DataDir: dataDir})
	if err != nil {
		t.Fatalf("idempotent delete failed: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("stale data dir survived idempotent delete: %v", err)
	}
}

func TestDeleteWorkloadClosesProxyAndRemovesProjectAppDir(t *testing.T) {
	a := newCleanupTestAgent(t)
	slug := "site"
	proxy, err := newAppProxy(0)
	if err != nil {
		t.Fatal(err)
	}
	port := proxy.ln.Addr().(*net.TCPAddr).Port
	p := a.ensureApp(slug, "Site", port)
	p.mu.Lock()
	p.spec.Port = port
	p.spec.DataDir = filepath.Join(a.appBase(slug), "shared", "data")
	p.proxy = proxy
	p.mu.Unlock()
	appBase := a.appBase(slug)
	if err := os.MkdirAll(filepath.Join(appBase, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appBase, "logs", "app.log"), []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := a.appControl(agentproto.AppControlRequest{Slug: slug, Action: "delete", PurgeData: true}); err != nil {
		t.Fatalf("delete app failed: %v", err)
	}
	if _, ok := a.apps[slug]; ok {
		t.Fatalf("app survived delete")
	}
	if p.proxy != nil {
		t.Fatalf("proxy was not closed")
	}
	if _, err := os.Stat(appBase); !os.IsNotExist(err) {
		t.Fatalf("app directory survived delete: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("public port %d is still held after delete: %v", port, err)
	}
	_ = ln.Close()
}

func TestDeleteWorkloadDoesNotRemoveUnmarkedDirectories(t *testing.T) {
	a := newCleanupTestAgent(t)
	slug := "not-managed"
	dir := filepath.Join(a.addonRoot(), slug)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("important"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.addonControl(agentproto.AddonControlRequest{Slug: slug, Action: "delete", PurgeData: true}); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatalf("unmarked directory was removed: %v", err)
	}
}

func TestEngineCommandsReceiveStateDirButNormalCommandsDoNot(t *testing.T) {
	a := newCleanupTestAgent(t)
	a.cfg.StateDir = filepath.Join(a.home, ".phleet", "state")
	env := []string{"PATH=/usr/bin:/bin", "PHLEET_STATE_DIR=/secret/should-not-leak"}
	out := filepath.Join(t.TempDir(), "out")

	script := `printf %s "${PHLEET_STATE_DIR:-}" > "$1"`
	if err := a.runEngineCommand(context.Background(), t.TempDir(), "/bin/sh", []string{"-c", script, "sh", out}, env, func(string) {}); err != nil {
		t.Fatalf("engine command: %v", err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != a.cfg.StateDir {
		t.Fatalf("engine PHLEET_STATE_DIR = %q, want %q", got, a.cfg.StateDir)
	}

	if err := a.runCommand(context.Background(), t.TempDir(), "/bin/sh", []string{"-c", script, "sh", out}, env, func(string) {}); err != nil {
		t.Fatalf("normal command: %v", err)
	}
	got, _ = os.ReadFile(out)
	if string(got) != "" {
		t.Fatalf("normal command saw PHLEET_STATE_DIR = %q", got)
	}
}

func TestProjectPortExtraPortsAllowlist(t *testing.T) {
	a := newCleanupTestAgent(t)
	p := a.ensureApp("webapp", "Web App", 4100)
	p.mu.Lock()
	p.spec.Port = 4100
	p.mu.Unlock()
	if a.portAllowed(4101) {
		t.Fatal("secondary port allowed before sync")
	}
	if err := a.handleAddonPorts(agentproto.AddonPortsRequest{Slug: "webapp", ExtraPorts: []int{4101, 4102}}); err != nil {
		t.Fatalf("sync ports: %v", err)
	}
	if !a.portAllowed(4101) || !a.portAllowed(4102) {
		t.Fatal("secondary project ports not allowed after sync")
	}
	if err := a.handleAddonPorts(agentproto.AddonPortsRequest{Slug: "webapp", ExtraPorts: []int{4101}}); err != nil {
		t.Fatalf("resync ports: %v", err)
	}
	if a.portAllowed(4102) {
		t.Fatal("removed secondary port still allowed")
	}
}

func TestCancelProvisionWaitsForRun(t *testing.T) {
	a := newCleanupTestAgent(t)
	ctx, cancel := context.WithCancel(context.Background())
	run := a.beginProvision("slow", cancel)
	go func() {
		<-ctx.Done()
		time.Sleep(30 * time.Millisecond)
		a.endProvision("slow", run)
	}()
	start := time.Now()
	a.cancelProvision("slow", time.Second)
	if time.Since(start) < 25*time.Millisecond {
		t.Fatalf("cancelProvision returned before the provisioning goroutine finished")
	}
}
