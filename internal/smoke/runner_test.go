package smoke

import (
	"os"
	"runtime"
	"testing"
	"time"

	"phleet/internal/engines"
)

func TestSkipReasonSelection(t *testing.T) {
	eng := &engines.Engine{ID: "x", Name: "X", Test: &engines.TestSpec{Tier: "binary", Probe: "tcp"}}
	if r := skipReason(eng, Options{Tiers: map[string]bool{"static": true}}); r == "" {
		t.Fatal("unselected tier should skip")
	}
	if r := skipReason(eng, Options{Tiers: map[string]bool{"binary": true}}); r != "" && runtime.GOOS != "windows" {
		t.Fatalf("selected binary tier should run on Linux, got %q", r)
	}
	if r := skipReason(eng, Options{Tiers: map[string]bool{"binary": true}, Include: map[string]bool{"x": true}, Exclude: map[string]bool{"x": true}}); r == "" {
		t.Fatal("excluded engine should skip even when included")
	}
	manual := &engines.Engine{ID: "m", Name: "M", Test: &engines.TestSpec{Tier: "binary", Manual: true}}
	if r := skipReason(manual, Options{Tiers: map[string]bool{"binary": true}}); r == "" {
		t.Fatal("manual engine should skip by default")
	}
}

func TestRunEngineSynthetic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("catalog runtime smoke uses POSIX shell")
	}
	eng := &engines.Engine{
		ID: "synthetic-ok", Name: "Synthetic OK", Kind: engines.KindService, Service: true,
		Test:   &engines.TestSpec{Tier: "binary", Probe: "tcp"},
		Init:   func(engines.Params) string { return "echo init-ok > init.txt" },
		Run:    func(engines.Params) string { return "exec sleep 60" },
		Health: func(engines.Params) string { return "test -f init.txt" },
	}
	work := t.TempDir()
	res := runEngine(eng, Options{WorkDir: work, Timeout: 10 * time.Second})
	if res.Status != StatusPass {
		t.Fatalf("synthetic engine should pass: %+v", res)
	}

	bad := &engines.Engine{
		ID: "synthetic-bad", Name: "Synthetic Bad", Kind: engines.KindService, Service: true,
		Test:   &engines.TestSpec{Tier: "binary", Probe: "tcp"},
		Run:    func(engines.Params) string { return "exit 7" },
		Health: func(engines.Params) string { return "true" },
	}
	res = runEngine(bad, Options{WorkDir: work, Timeout: 3 * time.Second, Keep: true})
	if res.Status != StatusFail || res.LogPath == "" {
		t.Fatalf("synthetic failing engine should fail and keep log: %+v", res)
	}
}

func TestRunEngineRelativeWorkDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("catalog runtime smoke uses POSIX shell")
	}
	dir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	eng := &engines.Engine{
		ID: "relative-work", Name: "Relative Work", Kind: engines.KindService, Service: true,
		Test:   &engines.TestSpec{Tier: "binary", Probe: "tcp"},
		Run:    func(engines.Params) string { return "exec sleep 60" },
		Health: func(engines.Params) string { return "test -d \"$TMPDIR\" && test -d \"$HOME\"" },
	}
	res := runEngine(eng, Options{WorkDir: "smoke-work", Timeout: 10 * time.Second})
	if res.Status != StatusPass {
		t.Fatalf("relative workdir engine should pass: %+v", res)
	}
}

func TestReportSummary(t *testing.T) {
	s := summarize([]Result{
		{ID: "a", Tier: "binary", Status: StatusPass},
		{ID: "b", Tier: "binary", Status: StatusFail},
		{ID: "c", Tier: "static", Status: StatusSkip},
	})
	if s.Total != 3 || s.Passed != 1 || s.Failed != 1 || s.Skipped != 1 {
		t.Fatalf("summary = %+v", s)
	}
	if s.ByTier["binary"] != 2 || s.ByTier["static"] != 1 {
		t.Fatalf("byTier = %+v", s.ByTier)
	}
}
