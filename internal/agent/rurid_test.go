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

func TestSplitOCIImageRef(t *testing.T) {
	cases := []struct {
		in, reg, repo, ref string
	}{
		{"excalidraw/excalidraw:latest", "registry-1.docker.io", "excalidraw/excalidraw", "latest"},
		{"nginx:alpine", "registry-1.docker.io", "library/nginx", "alpine"},
		{"ghcr.io/advplyr/audiobookshelf:latest", "ghcr.io", "advplyr/audiobookshelf", "latest"},
		{"manyfold3d/manyfold-solo", "registry-1.docker.io", "manyfold3d/manyfold-solo", "latest"},
		{"docker.io/library/alpine@sha256:abc", "registry-1.docker.io", "library/alpine", "sha256:abc"},
	}
	for _, tc := range cases {
		reg, repo, ref := splitOCIImageRef(tc.in)
		if reg != tc.reg || repo != tc.repo || ref != tc.ref {
			t.Fatalf("splitOCIImageRef(%q) = (%q,%q,%q), want (%q,%q,%q)", tc.in, reg, repo, ref, tc.reg, tc.repo, tc.ref)
		}
	}
}

func TestParseWWWAuth(t *testing.T) {
	realm, service, scope := parseWWWAuth(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:excalidraw/excalidraw:pull"`)
	if realm != "https://auth.docker.io/token" || service != "registry.docker.io" || scope != "repository:excalidraw/excalidraw:pull" {
		t.Fatalf("unexpected parseWWWAuth: %q %q %q", realm, service, scope)
	}
}

func TestBuildRuriArgs(t *testing.T) {
	oci := &ociRuntimeConfig{
		Env:        map[string]string{"PATH": "/bin", "NGINX_VERSION": "1.27.5", "FOO": "old"},
		Entrypoint: []string{"/docker-entrypoint.sh"},
		Cmd:        []string{"nginx", "-g", "daemon off;"},
		WorkingDir: "/app",
	}
	got := buildRuriArgs("/host/data", "/data", "/host/rootfs", oci, map[string]string{"FOO": "new"}, nil)
	joined := strings.Join(got, " ")
	for _, want := range []string{
		"-k cap_net_raw -w -W /app -m /host/data /data",
		"-e FOO new",
		"-e NGINX_VERSION 1.27.5",
		"/host/rootfs /docker-entrypoint.sh nginx -g daemon off;",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("buildRuriArgs missing %q in %v", want, got)
		}
	}
	// Verify daemon off; stays a single argv element.
	if got[len(got)-1] != "daemon off;" {
		t.Fatalf("expected quoted arg intact, got %q", got[len(got)-1])
	}
}
