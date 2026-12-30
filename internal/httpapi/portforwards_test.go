package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"phleet/internal/model"
)

func TestAddonExtraPortTargetsIncludesPrimaryTarget(t *testing.T) {
	s := testServer(t)
	a := seedConfigAddon(t, s, "svc-ports", "caddy", true)
	a.PublicTargetPort = 4105
	if err := s.st.UpdateAddon(a); err != nil {
		t.Fatal(err)
	}
	enabled := true
	for _, e := range []model.AddonExposure{
		{ID: "e1", AddonID: a.ID, Kind: "port", Protocol: "tcp", TargetPort: 4106, Enabled: enabled, BridgePort: 24701},
		{ID: "e2", AddonID: a.ID, Kind: "port", Protocol: "udp", TargetPort: 4107, Enabled: false, BridgePort: 24702},
	} {
		if err := s.st.CreateAddonExposure(e); err != nil {
			t.Fatal(err)
		}
	}
	got := s.addonExtraPortTargets(a)
	want := []int{4105, 4106}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("extra targets = %v, want %v", got, want)
	}
}

func TestProjectExtraPortTargetsFollowEnabledForwards(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateProject(model.Project{ID: "p-pf", Name: "App", Slug: "app-pf", Kind: "app", Replicas: 1}); err != nil {
		t.Fatal(err)
	}
	for _, pf := range []model.PortForward{
		{ID: "pf1", ProjectID: "p-pf", Protocol: "tcp", PublicPort: 18001, TargetPort: 4101, Enabled: true},
		{ID: "pf2", ProjectID: "p-pf", Protocol: "tcp", PublicPort: 18002, TargetPort: 4102, Enabled: false},
		{ID: "pf3", ProjectID: "p-pf", Protocol: "tcp", PublicPort: 18003, TargetPort: 0, Enabled: true},
	} {
		if err := s.st.CreatePortForward(pf); err != nil {
			t.Fatal(err)
		}
	}
	got := s.projectExtraPortTargets("p-pf")
	want := []int{4101}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("project extra ports = %v, want %v", got, want)
	}
}

func TestPortForwardTargetPortUsesExplicitTarget(t *testing.T) {
	pl := model.Placement{Port: 4100}
	if got := portForwardTargetPort(model.PortForward{}, pl); got != 4100 {
		t.Fatalf("default target = %d, want placement port 4100", got)
	}
	if got := portForwardTargetPort(model.PortForward{TargetPort: 4101}, pl); got != 4101 {
		t.Fatalf("explicit target = %d, want 4101", got)
	}
}

func TestCreatePortForwardRejectsInvalidTargetPort(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateProject(model.Project{ID: "p-bad", Name: "App", Slug: "app-bad", Kind: "app", Replicas: 1}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/p-bad/ports",
		bytes.NewBufferString(`{"name":"api","protocol":"tcp","targetPort":70000}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "p-bad")
	rec := httptest.NewRecorder()
	s.handleCreatePortForward(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid target port status = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCheckPortForwardRoute(t *testing.T) {
	s := testServer(t)
	pf := model.PortForward{ID: "pf", ProjectID: "p", Protocol: "tcp", PublicPort: 18010, TargetPort: 4101, Enabled: true}
	doc := map[string]any{
		"tcp": []map[string]any{{"publicPort": 18010, "target": "127.0.0.1:18010"}},
	}
	raw, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(s.cfg.DataDir, tunnelClientFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, detail := s.checkPortForwardRoute(pf); status != verifyOK {
		t.Fatalf("route check = %s %q, want ok", status, detail)
	}
	doc["tcp"] = []map[string]any{}
	raw, _ = json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(s.cfg.DataDir, tunnelClientFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, _ := s.checkPortForwardRoute(pf); status != verifyFail {
		t.Fatalf("missing route check = %s, want fail", status)
	}
}
