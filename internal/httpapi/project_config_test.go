package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"phleet/internal/enginecfg"
	"phleet/internal/model"
)

func TestProjectConfigSavePreviewAndDeployPlan(t *testing.T) {
	s := testServer(t)
	p := model.Project{
		ID: "proj-cfg", Name: "Config App", Slug: "proj-cfg", Kind: "app",
		SourceType: "git", Repo: "https://example.com/app.git", Branch: "main",
		StartCmd: "node server.js", HealthPath: "/", Hostname: "proj-cfg.example.com",
		Replicas: 1, CreatedAt: 1, Owner: "admin",
	}
	if err := s.st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	if err := s.st.UpsertPlacement(model.Placement{
		ProjectID: p.ID, ServerID: "phone-1", Port: 4100, Status: "running", Desired: "running",
	}); err != nil {
		t.Fatal(err)
	}

	// Invalid path must be rejected and nothing saved.
	bad := workloadConfigBody{Config: enginecfg.WorkloadConfig{
		Files: map[string]string{"../escape.conf": "nope"},
	}}
	rec := httptest.NewRecorder()
	req := configRequest(http.MethodPut, "/api/projects/proj-cfg/config", p.ID, bad, s.cfg.AdminToken)
	s.handlePutProjectConfig(rec, req)
	if rec.Code != 400 {
		t.Fatalf("traversal path: %d %s", rec.Code, rec.Body.String())
	}

	// Command override and structured options are not valid for projects.
	for name, cfg := range map[string]enginecfg.WorkloadConfig{
		"command": {Command: "echo hi"},
		"options": {Options: map[string]any{"x": 1}},
	} {
		rec = httptest.NewRecorder()
		s.handlePutProjectConfig(rec, configRequest(http.MethodPut, "/api/projects/proj-cfg/config", p.ID, workloadConfigBody{Config: cfg}, s.cfg.AdminToken))
		if rec.Code != 400 {
			t.Fatalf("%s should be rejected: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	good := workloadConfigBody{Config: enginecfg.WorkloadConfig{
		Env: map[string]string{"FOO": "bar"},
		Files: map[string]string{
			"app.conf": "port=<% .Port %> env=<% .Env.FOO %> slug=<% .Slug %> host=<% .Hostname %>\ndata=<% .DataDir %>\n",
		},
	}}
	rec = httptest.NewRecorder()
	s.handlePutProjectConfig(rec, configRequest(http.MethodPut, "/api/projects/proj-cfg/config", p.ID, good, s.cfg.AdminToken))
	if rec.Code != 200 {
		t.Fatalf("save project config: %d %s", rec.Code, rec.Body.String())
	}
	var saved struct {
		Config workloadConfigView `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Config.Config.Files["app.conf"] == "" || saved.Config.Config.Env["FOO"] != "bar" {
		t.Fatalf("saved config view = %+v", saved.Config)
	}
	if len(saved.Config.Preview.Files) != 1 || !strings.Contains(saved.Config.Preview.Files[0].Content, "port=4100") ||
		!strings.Contains(saved.Config.Preview.Files[0].Content, "env=bar") || !strings.Contains(saved.Config.Preview.Files[0].Content, "slug=proj-cfg") {
		t.Fatalf("preview files = %+v", saved.Config.Preview.Files)
	}
	if saved.Config.CanApply {
		t.Fatal("project config should not expose an in-place apply")
	}

	stored, err := s.st.GetProject(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.ConfigEnc == "" {
		t.Fatal("config_enc was not persisted")
	}
	env, err := s.decryptEnv(stored)
	if err != nil || env["FOO"] != "bar" {
		t.Fatalf("persisted env = %+v err=%v", env, err)
	}

	// The deploy plan renders files for each placement's port.
	reqPlan, err := s.buildDeployRequest(stored, model.Placement{ProjectID: p.ID, ServerID: "phone-1", Port: 4321}, "", "dep-1")
	if err != nil {
		t.Fatalf("build deploy request: %v", err)
	}
	if len(reqPlan.Files) != 1 || reqPlan.Files[0].Path != "app.conf" {
		t.Fatalf("deploy files = %+v", reqPlan.Files)
	}
	if !strings.Contains(reqPlan.Files[0].Content, "port=4321") || !strings.Contains(reqPlan.Files[0].Content, "env=bar") {
		t.Fatalf("deploy file content = %q", reqPlan.Files[0].Content)
	}
	if reqPlan.Env["FOO"] != "bar" {
		t.Fatalf("deploy env = %+v", reqPlan.Env)
	}

	// Clearing env removes it on the next save.
	clear := workloadConfigBody{Config: enginecfg.WorkloadConfig{Files: map[string]string{"a.txt": "ok"}}}
	rec = httptest.NewRecorder()
	s.handlePutProjectConfig(rec, configRequest(http.MethodPut, "/api/projects/proj-cfg/config", p.ID, clear, s.cfg.AdminToken))
	if rec.Code != 200 {
		t.Fatalf("clear env save: %d %s", rec.Code, rec.Body.String())
	}
	stored, _ = s.st.GetProject(p.ID)
	env, _ = s.decryptEnv(stored)
	if len(env) != 0 {
		t.Fatalf("env should be cleared, got %+v", env)
	}
}

func TestProjectConfigStackRejected(t *testing.T) {
	s := testServer(t)
	p := model.Project{ID: "stack-1", Name: "Stack", Slug: "stack-1", Kind: "stack", CreatedAt: 1}
	if err := s.st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.handleGetProjectConfig(rec, configRequest(http.MethodGet, "/api/projects/stack-1/config", p.ID, nil, s.cfg.AdminToken))
	if rec.Code != 400 {
		t.Fatalf("stack config GET = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	s.handlePutProjectConfig(rec, configRequest(http.MethodPut, "/api/projects/stack-1/config", p.ID, workloadConfigBody{Config: enginecfg.WorkloadConfig{Files: map[string]string{"a": "b"}}}, s.cfg.AdminToken))
	if rec.Code != 400 {
		t.Fatalf("stack config PUT = %d %s", rec.Code, rec.Body.String())
	}
}
