package engines

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"phleet/internal/enginecfg"
)

func TestDNSProxyConfigUpstreams(t *testing.T) {
	eng, ok := Get("dnsproxy")
	if !ok {
		t.Fatal("dnsproxy missing")
	}
	if len(eng.ConfigFields) == 0 {
		t.Fatal("dnsproxy schema is empty")
	}
	params := Params{DataDir: "/data/dns", Port: 4100}
	plan, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{})
	if err != nil {
		t.Fatalf("default plan: %v", err)
	}
	if !strings.Contains(plan.Command, "-u 'https://1.1.1.1/dns-query'") {
		t.Fatalf("default command = %q", plan.Command)
	}
	plan, err = BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{
		Options: map[string]any{"upstreams": "https://dns.example/dns-query, 9.9.9.9"},
	})
	if err != nil {
		t.Fatalf("custom plan: %v", err)
	}
	if !strings.Contains(plan.Command, "-u 'https://dns.example/dns-query'") || !strings.Contains(plan.Command, "-u '9.9.9.9'") {
		t.Fatalf("custom command = %q", plan.Command)
	}
	if _, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{Options: map[string]any{"bogus": "x"}}); err == nil {
		t.Fatal("expected unknown option error")
	}
}

func TestRedisConfigFileRenderingAndOverride(t *testing.T) {
	eng, ok := Get("redis")
	if !ok {
		t.Fatal("redis missing")
	}
	params := Params{DataDir: "/data/redis", Port: 4101, Password: "s3cret"}
	plan, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{
		Options: map[string]any{"appendonly": "no", "appendfsync": "always", "maxmemory": "64mb", "save": ""},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Files) != 1 || plan.Files[0].Path != "redis.conf" {
		t.Fatalf("files = %#v", plan.Files)
	}
	conf := plan.Files[0].Content
	for _, want := range []string{"port 4101", `dir "/data/redis"`, "appendonly no", "appendfsync always", "maxmemory 64mb", `requirepass "s3cret"`} {
		if !strings.Contains(conf, want) {
			t.Fatalf("redis.conf missing %q:\n%s", want, conf)
		}
	}
	if strings.Contains(conf, "\nsave ") {
		t.Fatalf("blank save should omit save directive:\n%s", conf)
	}
	// A user override still renders template variables.
	plan, err = BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{
		Files: map[string]string{"redis.conf": "port <% .Port %>\nuser <% .User %>\n"},
	})
	if err != nil {
		t.Fatalf("override plan: %v", err)
	}
	if !strings.Contains(plan.Files[0].Content, "port 4101") || !plan.Files[0].Overridden {
		t.Fatalf("override = %#v", plan.Files[0])
	}
}

func TestCuratedConfigSchemasRender(t *testing.T) {
	cases := []struct {
		id      string
		options map[string]any
		want    string
		file    string
	}{
		{"postgres", map[string]any{"shared_buffers": "128MB", "max_connections": 55}, "shared_buffers=128MB", ""},
		{"mosquitto", map[string]any{"allow_anonymous": false, "persistence": true, "autosave_interval": 15}, "", "mosquitto.conf"},
		{"prometheus", map[string]any{"scrape_interval": "10s"}, "", "prometheus.yml"},
		{"caddy", nil, "caddy run", "Caddyfile"},
		{"coredns", map[string]any{"upstreams": "9.9.9.9"}, "coredns -conf", "Corefile"},
		{"blocky", nil, "blocky --config", "config.yml"},
		{"traefik", nil, "traefik --configFile", "traefik.yml"},
	}
	for _, tc := range cases {
		eng, ok := Get(tc.id)
		if !ok {
			t.Fatalf("%s missing", tc.id)
		}
		params := Params{DataDir: "/data/" + tc.id, Port: 4100, Password: "pw", User: "app", Database: "app"}
		plan, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{Options: tc.options})
		if err != nil {
			t.Fatalf("%s plan: %v", tc.id, err)
		}
		if tc.want != "" && !strings.Contains(plan.Command, tc.want) {
			t.Fatalf("%s command %q missing %q", tc.id, plan.Command, tc.want)
		}
		if tc.file != "" {
			found := false
			for _, f := range plan.Files {
				if f.Path == tc.file {
					found = true
					if strings.TrimSpace(f.Content) == "" {
						t.Fatalf("%s file %s rendered empty", tc.id, tc.file)
					}
					if strings.Contains(f.Content, "<%") {
						t.Fatalf("%s file %s left template markers: %q", tc.id, tc.file, f.Content)
					}
					// Service templates that embed the listener port must render
					// the actual allocated port.
					if tc.id != "prometheus" && !strings.Contains(f.Content, "4100") {
						t.Fatalf("%s file %s did not render port: %q", tc.id, tc.file, f.Content)
					}
				}
			}
			if !found {
				t.Fatalf("%s missing managed file %s: %#v", tc.id, tc.file, plan.Files)
			}
		}
	}
}

func TestWriteSnapshotRestoreConfigFiles(t *testing.T) {
	dir := t.TempDir()
	files := []enginecfg.RenderedFile{
		{Path: "a.conf", Content: "new-a", Mode: "0640"},
		{Path: "sub/b.conf", Content: "new-b", Mode: "0644"},
	}
	// Seed a.conf with old content.
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.conf"), []byte("old-a"), 0o600); err != nil {
		t.Fatal(err)
	}
	backups, err := SnapshotConfigFiles(dir, files)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := WriteConfigFiles(dir, files); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.conf"))
	if string(got) != "new-a" {
		t.Fatalf("a.conf = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub/b.conf")); err != nil {
		t.Fatalf("b.conf missing: %v", err)
	}
	if err := RestoreConfigFiles(dir, backups); err != nil {
		t.Fatalf("restore: %v", err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "a.conf"))
	if string(got) != "old-a" {
		t.Fatalf("restored a.conf = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub/b.conf")); !os.IsNotExist(err) {
		t.Fatalf("newly created b.conf should be removed, err=%v", err)
	}
	if _, err := SnapshotConfigFiles(dir, []enginecfg.RenderedFile{{Path: "../x"}}); err == nil {
		t.Fatal("expected traversal rejection in snapshot")
	}
	if err := WriteConfigFiles(dir, []enginecfg.RenderedFile{{Path: "../x", Content: "bad"}}); err == nil {
		t.Fatal("expected traversal rejection in write")
	}
}
