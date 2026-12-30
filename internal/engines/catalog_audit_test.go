package engines

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"phleet/internal/enginecfg"
)

var validTestTiers = map[string]bool{
	"static": true, "binary": true, "package": true, "container": true, "embedded": true, "manual": true,
}
var validTestProbes = map[string]bool{
	"http": true, "tcp": true, "udp": true, "dns": true, "file": true, "none": true,
}
var validTestRequires = map[string]bool{
	"postgres": true, "redis": true, "sqlite": true, "container-runtime": true, "package-manager": true,
}
var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var validFieldTypes = map[enginecfg.FieldType]bool{
	"": true, enginecfg.TypeString: true, enginecfg.TypeText: true, enginecfg.TypeInt: true,
	enginecfg.TypeBool: true, enginecfg.TypeSelect: true, enginecfg.TypeSecret: true,
}

func sampleAuditParams(eng *Engine) Params {
	return Params{
		DataDir: "/data/" + eng.ID, File: "/data/" + eng.ID + "/data.db",
		Port: 4100, User: "app", Password: "pw", Database: "app",
		Superuser: "admin", SuperPassword: "superpw",
		ReplicaUser: "replicator", ReplicaPass: "replpw",
		Slug: eng.ID, Name: eng.Name, AddonID: "addon-" + eng.ID,
	}
}

// TestCatalogAudit validates every service and addon definition: config
// schema, template rendering, ports, test metadata and default plan.
func TestCatalogAudit(t *testing.T) {
	all := All()
	if len(all) < 200 {
		t.Fatalf("expected the full catalogue (200+), got %d engines", len(all))
	}
	ids := map[string]bool{}
	for _, eng := range all {
		if eng == nil {
			t.Fatal("nil engine in catalogue")
		}
		if eng.ID == "" || eng.Name == "" {
			t.Fatalf("engine missing id/name: %+v", eng)
		}
		if ids[eng.ID] {
			t.Fatalf("duplicate engine id %q", eng.ID)
		}
		ids[eng.ID] = true
		if eng.Kind == "" {
			t.Fatalf("%s: missing kind", eng.ID)
		}
		if eng.DefaultPort < 0 || eng.DefaultPort > 65535 {
			t.Fatalf("%s: invalid default port %d", eng.ID, eng.DefaultPort)
		}
		if eng.Embedded && eng.DefaultPort != 0 {
			t.Fatalf("%s: embedded engine has default port %d", eng.ID, eng.DefaultPort)
		}
		if !eng.Embedded && eng.DefaultPort == 0 && !eng.Service {
			t.Fatalf("%s: non-embedded addon has no default port", eng.ID)
		}
		if eng.Runtime == "container" && (eng.ContainerImage == "" || eng.ContainerPort <= 0) {
			t.Fatalf("%s: container service missing image/port", eng.ID)
		}
		if eng.Runtime == "static" && len(eng.ConfigFields) > 0 {
			// Static apps have no process/options, but allow future extensions.
		}
		seenPorts := map[int]bool{}
		for _, ep := range eng.ExtraPorts {
			if ep.Port <= 0 || ep.Port > 65535 {
				t.Fatalf("%s: invalid extra port %+v", eng.ID, ep)
			}
			if seenPorts[ep.Port] {
				t.Fatalf("%s: duplicate extra port %d", eng.ID, ep.Port)
			}
			seenPorts[ep.Port] = true
			switch strings.ToLower(ep.Proto) {
			case "", "tcp", "udp", "both":
			default:
				t.Fatalf("%s: invalid extra port proto %q", eng.ID, ep.Proto)
			}
		}

		// Test metadata manifest validity.
		if eng.Test == nil {
			t.Fatalf("%s: missing test metadata", eng.ID)
		}
		if !validTestTiers[eng.Test.Tier] {
			t.Fatalf("%s: invalid test tier %q", eng.ID, eng.Test.Tier)
		}
		if eng.Test.Probe != "" && !validTestProbes[eng.Test.Probe] {
			t.Fatalf("%s: invalid test probe %q", eng.ID, eng.Test.Probe)
		}
		for _, req := range eng.Test.Requires {
			if !validTestRequires[req] {
				t.Fatalf("%s: unknown test requirement %q", eng.ID, req)
			}
		}
		if eng.Runtime == "container" && !containsString(eng.Test.Requires, "container-runtime") {
			t.Fatalf("%s: container service must require container-runtime", eng.ID)
		}
		if len(eng.Requires) > 0 {
			for _, req := range eng.Requires {
				if !containsString(eng.Test.Requires, req) {
					t.Fatalf("%s: test metadata lost engine requirement %q", eng.ID, req)
				}
			}
		}

		// Config schema validity.
		fieldKeys := map[string]bool{}
		for _, f := range eng.ConfigFields {
			if f.Key == "" || fieldKeys[f.Key] {
				t.Fatalf("%s: missing or duplicate config field key %q", eng.ID, f.Key)
			}
			fieldKeys[f.Key] = true
			if !validFieldTypes[f.Type] {
				t.Fatalf("%s: config field %q has invalid type %q", eng.ID, f.Key, f.Type)
			}
			if f.EnvVar != "" && !envNameRe.MatchString(f.EnvVar) {
				t.Fatalf("%s: config field %q has invalid envVar %q", eng.ID, f.Key, f.EnvVar)
			}
			if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
				t.Fatalf("%s: config field %q has min > max", eng.ID, f.Key)
			}
			if f.Type == enginecfg.TypeSelect {
				if len(f.Options) == 0 {
					t.Fatalf("%s: select field %q has no options", eng.ID, f.Key)
				}
				seenOpt := map[string]bool{}
				for _, opt := range f.Options {
					if opt.Value == "" || seenOpt[opt.Value] {
						t.Fatalf("%s: select field %q has invalid duplicate/empty option %q", eng.ID, f.Key, opt.Value)
					}
					seenOpt[opt.Value] = true
				}
				if f.Default != nil {
					if s, ok := f.Default.(string); !ok || !seenOpt[s] {
						t.Fatalf("%s: select field %q default %v is not one of its options", eng.ID, f.Key, f.Default)
					}
				}
			}
		}
		if _, err := enginecfg.ResolveOptions(eng.ConfigFields, nil); err != nil {
			t.Fatalf("%s: default options do not validate: %v", eng.ID, err)
		}

		// Default config plan must render cleanly.
		params := sampleAuditParams(eng)
		plan, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{})
		if err != nil {
			t.Fatalf("%s: default config plan failed: %v", eng.ID, err)
		}
		if plan.Command == "" && !eng.Embedded && eng.Runtime != "static" {
			t.Fatalf("%s: default start command is empty", eng.ID)
		}
		if strings.Contains(plan.Command, "\x00") {
			t.Fatalf("%s: command contains NUL", eng.ID)
		}
		seenFiles := map[string]bool{}
		for _, f := range plan.Files {
			if f.Path == "" || seenFiles[f.Path] {
				t.Fatalf("%s: duplicate/empty rendered file %q", eng.ID, f.Path)
			}
			seenFiles[f.Path] = true
			if strings.Contains(f.Content, "<%") || strings.Contains(f.Content, "%>") {
				t.Fatalf("%s: file %s left template markers: %q", eng.ID, f.Path, f.Content)
			}
		}
		if eng.Service && eng.HealthPath != "" && !strings.HasPrefix(eng.HealthPath, "/") {
			t.Fatalf("%s: health path %q must start with /", eng.ID, eng.HealthPath)
		}
		if eng.Env != nil {
			if env := eng.Env(params); env == nil {
				t.Fatalf("%s: Env returned nil map", eng.ID)
			}
		}
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

type catalogGoldenEntry struct {
	ID      string                   `json:"id"`
	Name    string                   `json:"name"`
	Kind    string                   `json:"kind"`
	Service bool                     `json:"service"`
	Runtime string                   `json:"runtime,omitempty"`
	Ingress bool                     `json:"ingress"`
	Test    *TestSpec                `json:"test,omitempty"`
	Command string                   `json:"command,omitempty"`
	Health  string                   `json:"health,omitempty"`
	Env     map[string]string        `json:"env,omitempty"`
	Options map[string]any           `json:"options,omitempty"`
	Files   []enginecfg.RenderedFile `json:"files,omitempty"`
}

// TestCatalogGolden snapshots the default resolved plan for every engine. Run
// with UPDATE_CATALOG_GOLDEN=1 to regenerate after an intentional change.
func TestCatalogGolden(t *testing.T) {
	all := All()
	entries := make([]catalogGoldenEntry, 0, len(all))
	for _, eng := range all {
		params := sampleAuditParams(eng)
		plan, err := BuildConfigPlan(eng, params, enginecfg.WorkloadConfig{})
		if err != nil {
			t.Fatalf("%s: %v", eng.ID, err)
		}
		entry := catalogGoldenEntry{
			ID: eng.ID, Name: eng.Name, Kind: eng.Kind, Service: eng.Service,
			Runtime: eng.Runtime, Ingress: eng.Ingress, Test: eng.Test,
			Command: plan.Command, Health: eng.Health(plan.Params), Env: plan.Env,
			Options: plan.Options, Files: plan.Files,
		}
		if len(entry.Env) == 0 {
			entry.Env = nil
		}
		if len(entry.Options) == 0 {
			entry.Options = nil
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(entries); err != nil {
		t.Fatal(err)
	}
	goldenPath := filepath.Join("testdata", "catalog_golden.json")
	if os.Getenv("UPDATE_CATALOG_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s with %d engines", goldenPath, len(entries))
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden %s (run UPDATE_CATALOG_GOLDEN=1 go test ./internal/engines -run TestCatalogGolden): %v", goldenPath, err)
	}
	if !bytes.Equal(bytes.TrimSpace(want), bytes.TrimSpace(buf.Bytes())) {
		// Show a compact summary of changed engine IDs when possible.
		var wantEntries []catalogGoldenEntry
		_ = json.Unmarshal(want, &wantEntries)
		wantMap := map[string]catalogGoldenEntry{}
		for _, e := range wantEntries {
			wantMap[e.ID] = e
		}
		changed := []string{}
		for _, e := range entries {
			w, ok := wantMap[e.ID]
			if !ok {
				changed = append(changed, fmt.Sprintf("+%s", e.ID))
				continue
			}
			wb, _ := json.Marshal(w)
			eb, _ := json.Marshal(e)
			if !bytes.Equal(wb, eb) {
				changed = append(changed, fmt.Sprintf("~%s", e.ID))
			}
			delete(wantMap, e.ID)
		}
		for id := range wantMap {
			changed = append(changed, fmt.Sprintf("-%s", id))
		}
		sort.Strings(changed)
		if len(changed) > 40 {
			changed = append(changed[:40], fmt.Sprintf("... (%d more)", len(changed)-40))
		}
		t.Fatalf("catalog golden changed for %d engine(s): %s\n"+
			"review the diff and regenerate with UPDATE_CATALOG_GOLDEN=1 go test ./internal/engines -run TestCatalogGolden",
			len(changed), strings.Join(changed, ", "))
	}
}
