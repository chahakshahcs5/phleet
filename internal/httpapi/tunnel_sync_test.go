package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"phleet/internal/config"
	"phleet/internal/model"
)

func TestSyncTunnelClientAndDynamicPortLeasing(t *testing.T) {
	var (
		mu       sync.Mutex
		nextPort = 18000
		leased   = map[int]string{}
		released = map[int]bool{}
	)
	mockTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tunnel-App") != "app-1" || r.Header.Get("Authorization") != "Bearer keep-this-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/me/ports" {
			var body struct {
				Protocol string `json:"protocol"`
				Port     int    `json:"port"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			p := body.Port
			if p == 0 {
				p = nextPort
				nextPort++
			}
			leased[p] = body.Protocol
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"protocol": body.Protocol, "port": p})
			return
		}
		if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/me/ports/") {
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/me/ports/"), "/")
			if len(parts) == 2 {
				if p, err := strconv.Atoi(parts[1]); err == nil {
					mu.Lock()
					released[p] = true
					mu.Unlock()
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockTG.Close()

	s := testServer(t)
	s.cfg.PublicTCPPorts = config.PortRange{Start: 24100, End: 24109}
	s.cfg.PublicUDPPorts = config.PortRange{Start: 24200, End: 24209}
	s.portForwards = newPortForwardManager(s)
	defer s.portForwards.stopAll()

	wsURL := "ws" + strings.TrimPrefix(mockTG.URL, "http") + "/connect"
	cfgPath := filepath.Join(s.cfg.DataDir, tunnelClientFile)
	initial := map[string]any{
		"server": wsURL,
		"appId":  "app-1",
		"secret": "keep-this-secret",
		"http":   []map[string]any{{"domains": []string{"example.com", "*.example.com"}, "target": "127.0.0.1:8080"}},
		"tcp":    []map[string]any{{"publicPort": 15499, "target": "127.0.0.1:15499"}},
	}
	b, _ := json.MarshalIndent(initial, "", "  ")
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Private addon must NOT appear; public addon with existing PublicPort MUST map publicPort -> bridgePort.
	if err := s.st.CreateAddon(model.Addon{
		ID: "pg-priv", Name: "Priv", Slug: "db-priv", Engine: "postgres", Kind: "database",
		BridgePort: 15402, PublicExposed: false,
	}); err != nil {
		t.Fatal(err)
	}
	pub := model.Addon{
		ID: "pg-pub", Name: "Pub", Slug: "db-pub", Engine: "postgres", Kind: "database",
		BridgePort: 15403, PublicPort: 18555, PublicExposed: true,
	}
	if err := s.st.CreateAddon(pub); err != nil {
		t.Fatal(err)
	}
	svc := model.Addon{
		ID: "svc-dns", Name: "CoreDNS", Slug: "coredns", Engine: "coredns", Kind: "service",
		Service: true, BridgePort: 15404, PublicPort: 18556, PublicExposed: true,
	}
	if err := s.st.CreateAddon(svc); err != nil {
		t.Fatal(err)
	}
	if err := s.st.CreateProject(model.Project{
		ID: "proj-1", Name: "Game", Slug: "game", Kind: "app", Hostname: "game.example.com",
	}); err != nil {
		t.Fatal(err)
	}

	// Add pinnedPort for DNS project in edge.json.
	edgePath := filepath.Join(s.cfg.DataDir, "edge.json")
	if err := os.WriteFile(edgePath, []byte(`{"mode":"direct","domain":"example.com","pinnedPorts":{"dns-svc":{"protocol":"udp","port":53}}}`), 0o600); err != nil {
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
	findPortTarget := func(doc map[string]any, key string, port int) (string, bool) {
		for _, rt := range decodePortRoutes(doc[key]) {
			if rt.PublicPort == port {
				return rt.Target, true
			}
		}
		return "", false
	}

	doc := readDoc()
	if doc["secret"] != "keep-this-secret" {
		t.Fatalf("secret was lost: %v", doc["secret"])
	}
	if _, ok := findPortTarget(doc, "tcp", 15499); ok {
		t.Fatalf("stale TCP port 15499 was not pruned: %+v", doc["tcp"])
	}
	if _, ok := findPortTarget(doc, "tcp", 15402); ok {
		t.Fatalf("private addon port 15402 leaked: %+v", doc["tcp"])
	}
	if tgt, ok := findPortTarget(doc, "tcp", 18555); !ok || tgt != "127.0.0.1:15403" {
		t.Fatalf("expected publicPort 18555 -> 127.0.0.1:15403, got %q (ok=%v)", tgt, ok)
	}
	if tgt, ok := findPortTarget(doc, "tcp", 18556); !ok || tgt != "127.0.0.1:15404" {
		t.Fatalf("expected service publicPort 18556 -> 127.0.0.1:15404, got %q (ok=%v)", tgt, ok)
	}

	// Switch service to TCP+UDP on port 18999 targeting phone port 5353 -> leases tcp+udp, releases old tcp:18556.
	svcPort := httptest.NewRequest(http.MethodPatch, "/api/addons/svc-dns",
		bytes.NewBufferString(`{"publicPort":18999,"publicProto":"both","publicTargetPort":5353}`))
	svcPort.Header.Set("Content-Type", "application/json")
	svcPort.SetPathValue("id", "svc-dns")
	recPort := httptest.NewRecorder()
	s.handleUpdateAddon(recPort, svcPort)
	if recPort.Code != http.StatusOK {
		t.Fatalf("service port change failed: %d %s", recPort.Code, recPort.Body.String())
	}
	doc = readDoc()
	if tgt, ok := findPortTarget(doc, "tcp", 18999); !ok || tgt != "127.0.0.1:15404" {
		t.Fatalf("expected service tcp publicPort 18999 -> 127.0.0.1:15404, got %q (ok=%v)", tgt, ok)
	}
	if tgt, ok := findPortTarget(doc, "udp", 18999); !ok || tgt != "127.0.0.1:15404" {
		t.Fatalf("expected service udp publicPort 18999 -> 127.0.0.1:15404, got %q (ok=%v)", tgt, ok)
	}
	if _, ok := findPortTarget(doc, "tcp", 18556); ok {
		t.Fatalf("old service port 18556 still present after rebind: %+v", doc["tcp"])
	}
	mu.Lock()
	oldReleased := released[18556]
	mu.Unlock()
	if !oldReleased {
		t.Fatal("expected old service port 18556 to be released back to tunnel-gate")
	}
	updatedSvc, _ := s.st.GetAddon("svc-dns")
	if updatedSvc.PublicProto != "both" || updatedSvc.PublicTargetPort != 5353 {
		t.Fatalf("expected proto=both target=5353, got %+v", updatedSvc)
	}

	// Toggle service exposure OFF -> removes both tcp+udp routes & releases port 18999.
	svcOff := httptest.NewRequest(http.MethodPatch, "/api/addons/svc-dns",
		bytes.NewBufferString(`{"publicExposed":false}`))
	svcOff.Header.Set("Content-Type", "application/json")
	svcOff.SetPathValue("id", "svc-dns")
	recSvc := httptest.NewRecorder()
	s.handleUpdateAddon(recSvc, svcOff)
	if recSvc.Code != http.StatusOK {
		t.Fatalf("service exposure off failed: %d %s", recSvc.Code, recSvc.Body.String())
	}
	doc = readDoc()
	if _, ok := findPortTarget(doc, "tcp", 18999); ok {
		t.Fatalf("unexposed service tcp port 18999 still present: %+v", doc["tcp"])
	}
	if _, ok := findPortTarget(doc, "udp", 18999); ok {
		t.Fatalf("unexposed service udp port 18999 still present: %+v", doc["udp"])
	}
	mu.Lock()
	svcReleased := released[18999]
	mu.Unlock()
	if !svcReleased {
		t.Fatal("expected unexposed service port 18999 to be released back to tunnel-gate")
	}

	// Create UDP project forward -> auto-leased from mock tunnel-gate (18000).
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
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Forward.Protocol != "udp" || created.Forward.PublicPort != 18000 {
		t.Fatalf("expected leased UDP port 18000, got %+v", created.Forward)
	}
	doc = readDoc()
	if _, ok := findPortTarget(doc, "udp", 18000); !ok {
		t.Fatalf("UDP forward 18000 missing from tunnel-client.json: %+v", doc["udp"])
	}

	// Pinned service forward asks tunnel-gate for exact port 53.
	if got := s.lookupPinnedPort("udp", "dns-svc"); got != 53 {
		t.Fatalf("lookupPinnedPort(dns-svc) = %d, want 53", got)
	}

	// Disabling removes from tunnel-client.json; deleting releases back to tunnel-gate.
	upd := httptest.NewRequest(http.MethodPatch, "/api/projects/proj-1/ports/"+created.Forward.ID,
		bytes.NewBufferString(`{"enabled":false}`))
	upd.Header.Set("Content-Type", "application/json")
	upd.SetPathValue("id", "proj-1")
	upd.SetPathValue("forwardId", created.Forward.ID)
	rec = httptest.NewRecorder()
	s.handleUpdatePortForward(rec, upd)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable failed: %d %s", rec.Code, rec.Body.String())
	}
	doc = readDoc()
	if _, ok := findPortTarget(doc, "udp", 18000); ok {
		t.Fatalf("disabled UDP 18000 still present: %+v", doc["udp"])
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/projects/proj-1/ports/"+created.Forward.ID, nil)
	del.SetPathValue("id", "proj-1")
	del.SetPathValue("forwardId", created.Forward.ID)
	rec = httptest.NewRecorder()
	s.handleDeletePortForward(rec, del)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	wasReleased := released[18000]
	mu.Unlock()
	if !wasReleased {
		t.Fatal("expected deleted port 18000 to be released back to tunnel-gate")
	}
}
