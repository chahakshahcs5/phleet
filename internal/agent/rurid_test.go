//go:build linux

package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRuridPath(t *testing.T) {
	root := t.TempDir()
	okPath := filepath.Join(root, "exc", "rootfs")
	if got, err := validateRuridPath(root, okPath); err != nil || !strings.HasPrefix(got, root) {
		t.Fatalf("valid path rejected: got=%q err=%v", got, err)
	}
	for _, bad := range []string{
		root,
		"relative/path",
		filepath.Join(root, "..", "escape"),
		"/etc/passwd",
	} {
		if _, err := validateRuridPath(root, bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestRewriteNginxPort80(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "nginx", "conf.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "default.conf")
	if err := os.WriteFile(conf, []byte("server {\n    listen       80;\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rewriteNginxPort80(root, 4100, 80)
	b, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "listen 127.0.0.1:4100;") {
		t.Fatalf("unexpected nginx conf: %s", string(b))
	}
}

func TestValidateRuridMount(t *testing.T) {
	if err := validateRuridMount("/data"); err != nil {
		t.Fatalf("expected /data valid: %v", err)
	}
	for _, bad := range []string{"", "data", "/../etc"} {
		if err := validateRuridMount(bad); err == nil {
			t.Fatalf("expected %q invalid", bad)
		}
	}
}
