package enginecfg

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecodeStoredLegacyAndNew(t *testing.T) {
	legacy, err := DecodeStored([]byte(`{"DATABASE_URL":"postgres://x","FOO":"bar"}`))
	if err != nil {
		t.Fatalf("legacy decode: %v", err)
	}
	if legacy.Env["DATABASE_URL"] != "postgres://x" || legacy.Env["FOO"] != "bar" {
		t.Fatalf("legacy env = %#v", legacy.Env)
	}
	raw, _ := json.Marshal(WorkloadConfig{
		Options: map[string]any{"n": 3},
		Env:     map[string]string{"A": "1"},
		Files:   map[string]string{"a.conf": "x"},
		Command: "run",
	})
	got, err := DecodeStored(raw)
	if err != nil {
		t.Fatalf("new decode: %v", err)
	}
	if got.Options["n"].(float64) != 3 || got.Env["A"] != "1" || got.Files["a.conf"] != "x" || got.Command != "run" {
		t.Fatalf("new decode = %#v", got)
	}
	empty, err := DecodeStored(nil)
	if err != nil || len(empty.Options)+len(empty.Env)+len(empty.Files) != 0 {
		t.Fatalf("empty decode = %#v %v", empty, err)
	}
}

func TestResolveOptionsDefaultsValidationAndTypes(t *testing.T) {
	min := 10
	max := 100
	fields := []ConfigField{
		{Key: "buf", Label: "Buffer", Type: TypeString, Default: "64MB"},
		{Key: "conns", Label: "Connections", Type: TypeInt, Default: 20, Min: &min, Max: &max},
		{Key: "tls", Label: "TLS", Type: TypeBool, Default: false},
		{Key: "mode", Label: "Mode", Type: TypeSelect, Default: "a", Options: []FieldOption{{Value: "a"}, {Value: "b"}}},
		{Key: "secret", Label: "Secret", Type: TypeSecret},
	}
	opts, err := ResolveOptions(fields, map[string]any{"conns": float64(42), "tls": true, "mode": "b"})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if opts["buf"] != "64MB" || opts["conns"] != 42 || opts["tls"] != true || opts["mode"] != "b" {
		t.Fatalf("opts = %#v", opts)
	}
	if _, err := ResolveOptions(fields, map[string]any{"unknown": 1}); err == nil {
		t.Fatal("expected unknown option error")
	}
	if _, err := ResolveOptions(fields, map[string]any{"conns": 5}); err == nil {
		t.Fatal("expected min validation error")
	}
	if _, err := ResolveOptions(fields, map[string]any{"conns": 12.5}); err == nil {
		t.Fatal("expected integer validation error")
	}
	if _, err := ResolveOptions(fields, map[string]any{"mode": "c"}); err == nil {
		t.Fatal("expected select validation error")
	}
	if _, err := ResolveOptions(fields, map[string]any{"tls": "yes"}); err == nil {
		t.Fatal("expected bool validation error")
	}
	if _, err := ResolveOptions([]ConfigField{{Key: "req", Type: TypeString, Required: true}}, nil); err == nil {
		t.Fatal("expected required error")
	}
}

func TestRenderTemplateDelimitersAndMissingKey(t *testing.T) {
	data := map[string]any{
		"Port":    4123,
		"DataDir": "/data/app",
		"Options": map[string]any{"upstream": "https://1.1.1.1/dns-query"},
	}
	out, err := RenderTemplate("t", "port=<% .Port %> dir=<% .DataDir %> up=<% .Options.upstream %> keep={{ $labels.instance }}", data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, "port=4123") || !strings.Contains(out, "up=https://1.1.1.1/dns-query") {
		t.Fatalf("output = %q", out)
	}
	// Prometheus-style {{ }} must survive untouched because <% %> are the delimiters.
	if !strings.Contains(out, "{{ $labels.instance }}") {
		t.Fatalf("double-brace content was modified: %q", out)
	}
	if _, err := RenderTemplate("t", "<% .Missing %>", data); err == nil {
		t.Fatal("expected missing key error")
	}
}

func TestRenderFilesOverridesCustomAndTraversal(t *testing.T) {
	data := map[string]any{"Port": 8080, "Options": map[string]any{"x": "y"}}
	defs := []ConfigFile{
		{Path: "app.conf", Template: "port=<% .Port %>"},
		{Path: "sub/other.txt", Template: "x=<% .Options.x %>", Mode: "0600"},
	}
	files, err := RenderFiles(defs, map[string]string{"app.conf": "custom port=<% .Port %>", "extra.conf": "hello"}, data)
	if err != nil {
		t.Fatalf("render files: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("files = %#v", files)
	}
	byPath := map[string]RenderedFile{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	if byPath["app.conf"].Content != "custom port=8080" || !byPath["app.conf"].Overridden {
		t.Fatalf("override = %#v", byPath["app.conf"])
	}
	if byPath["sub/other.txt"].Mode != "0600" || byPath["sub/other.txt"].Overridden {
		t.Fatalf("default file = %#v", byPath["sub/other.txt"])
	}
	if byPath["extra.conf"].Content != "hello" || !byPath["extra.conf"].Overridden {
		t.Fatalf("custom file = %#v", byPath["extra.conf"])
	}
	for _, bad := range []string{"../escape", "/etc/passwd", ".phleet-addon", "backups/x"} {
		if _, err := CleanRelPath(bad); err == nil {
			t.Fatalf("CleanRelPath(%q) should fail", bad)
		}
	}
	if _, err := RenderFiles(defs, map[string]string{"../x": "bad"}, data); err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestResolveEnvExportsFieldsAndValidatesNames(t *testing.T) {
	fields := []ConfigField{
		{Key: "mode", Type: TypeString, EnvVar: "APP_MODE"},
		{Key: "workers", Type: TypeInt, EnvVar: "APP_WORKERS"},
		{Key: "debug", Type: TypeBool, EnvVar: "APP_DEBUG"},
	}
	opts := map[string]any{"mode": "fast", "workers": 4, "debug": true}
	env, err := ResolveEnv(fields, opts, map[string]string{"EXTRA": "x", "APP_MODE": "override"})
	if err != nil {
		t.Fatalf("resolve env: %v", err)
	}
	if env["APP_WORKERS"] != "4" || env["APP_DEBUG"] != "true" || env["EXTRA"] != "x" || env["APP_MODE"] != "override" {
		t.Fatalf("env = %#v", env)
	}
	if _, err := ResolveEnv(nil, nil, map[string]string{"bad-name": "x"}); err == nil {
		t.Fatal("expected invalid env name error")
	}
}
