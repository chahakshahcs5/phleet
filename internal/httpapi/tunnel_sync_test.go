package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"phleet/internal/config"
	"phleet/internal/model"
)

func TestSyncTunnelClientAndUDPPortForwardLifecycle(t *testing.T) {
	s := testServer(t)
	s.cfg.PublicTCPPorts = config.PortRange{Start: 24100, End: 24109}
	s.cfg.PublicUDPPorts = config.PortRange{Start: 24200, End: 24209}
	s.portForwards = newPortForwardManager(s)
	defer s.portForwards.stopAll()

	cfgPath := filepath.Join(s.cfg.DataDir, tunnelClientFile)
	initial := map[string]any{
		"server": "wss://tunnel.example.com/connect",
		"appId":  "app-1",
		"secret": "keep-this-secret",
		"http":   []map[string]any{{"domains": []string{"example.com", "*.example.com"}, "target": "127.0.0.1:8080"}},
		// Out-of-range manual entry must be preserved; stale managed entry must be pruned.
		"tcp": []map[string]any{
			{"publicPort": 9090, "target": "127.0.0.1:9090"},
			{"publicPort": 15499, "target": "127.0.0.1:15499"},
		},
	}
	b, _ := json.MarshalIndent(initial, "", "  ")
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Private addon must NOT appear; public addon MUST appear.
	if err := s.st.CreateAddon(model.Addon{
		ID: "pg-priv", Name: "Priv", Slug: "db-priv", Engine: "postgres", Kind: "database",
		BridgePort: 15402, PublicExposed: false,
	}); err != nil {
		t.Fatal(err)
	}
	pub := model.Addon{
		ID: "pg-pub", Name: "Pub", Slug: "db-pub", Engine: "postgres", Kind: "database",
		BridgePort: 15403, PublicExposed: true,
	}
	if err := s.st.CreateAddon(pub); err != nil {
		t.Fatal(err)
	}
	if err := s.st.CreateProject(model.Project{
		ID: "proj-1", Name: "Game", Slug: "game", Kind: "app", Hostname: "game.example.com",
	}); err != nil {
		t.Fatal(err)
	}

	s.syncTunnelClient()
	readDoc := func() map[string]any {
		t.Helper()
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	hasPort := func(doc map[string]any, key string, port int) bool {
		for _, rt := range decodePortRoutes(doc[key]) {
			if rt.PublicPort == port {
				return true
			}
		}
		return false
	}

	doc := readDoc()
	if doc["secret"] != "keep-this-secret" {
		t.Fatalf("secret was lost: %v", doc["secret"])
	}
	if !hasPort(doc, "tcp", 9090) {
		t.Fatalf("manual out-of-range TCP port 9090 was removed: %+v", doc["tcp"])
	}
	if hasPort(doc, "tcp", 15499) {
		t.Fatalf("stale managed TCP port 15499 was not pruned: %+v", doc["tcp"])
	}
	if hasPort(doc, "tcp", 15402) {
		t.Fatalf("private addon port 15402 leaked into tunnel-client.json: %+v", doc["tcp"])
	}
	if !hasPort(doc, "tcp", 15403) {
		t.Fatalf("public addon port 15403 missing from tunnel-client.json: %+v", doc["tcp"])
	}

	// Create UDP project forward via HTTP handler (previously returned 501).
	req := httptest.NewRequest(http.MethodPost, "/api/projects/proj-1/ports",
		bytes.NewBufferString(`{"name":"game-udp","protocol":"udp"}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "proj-1")
	rec := httptest.NewRecorder()
	s.handleCreatePortForward(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for UDP forward, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Forward model.PortForward `json:"forward"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Forward.Protocol != "udp" || created.Forward.PublicPort != 24200 {
		t.Fatalf("unexpected created UDP forward: %+v", created.Forward)
	}
	doc = readDoc()
	if !hasPort(doc, "udp", 24200) {
		t.Fatalf("UDP forward 24200 missing from tunnel-client.json: %+v", doc["udp"])
	}

	// Disabling UDP forward removes it from tunnel-client.json.
	upd := httptest.NewRequest(http.MethodPatch, "/api/projects/proj-1/ports/"+created.Forward.ID,
		bytes.NewBufferString(`{"enabled":false}`))
	upd.Header.Set("Content-Type", "application/json")
	upd.SetPathValue("id", "proj-1")
	upd.SetPathValue("forwardId", created.Forward.ID)
	rec = httptest.NewRecorder()
	s.handleUpdatePortForward(rec, upd)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling UDP forward, got %d: %s", rec.Code, rec.Body.String())
	}
	doc = readDoc()
	if hasPort(doc, "udp", 24200) {
		t.Fatalf("disabled UDP forward 24200 still present: %+v", doc["udp"])
	}

	// Toggling addon private removes it from tunnel-client.json.
	pub.PublicExposed = false
	if err := s.st.UpdateAddon(pub); err != nil {
		t.Fatal(err)
	}
	s.syncTunnelClient()
	doc = readDoc()
	if hasPort(doc, "tcp", 15403) {
		t.Fatalf("private addon 15403 still present after toggle: %+v", doc["tcp"])
	}
	if !hasPort(doc, "tcp", 9090) {
		t.Fatalf("manual out-of-range TCP port 9090 lost: %+v", doc["tcp"])
	}
}
