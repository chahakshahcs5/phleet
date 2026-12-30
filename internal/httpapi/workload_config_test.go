package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"phleet/internal/config"
	"phleet/internal/enginecfg"
	"phleet/internal/model"
	"phleet/internal/secrets"
)

func encryptRawForTest(s *Server, raw []byte) (string, error) {
	return secrets.Encrypt(s.cfg.SessionKey, raw)
}

func configRequest(method, target, id string, body any, adminToken string) *http.Request {
	var buf *bytes.Buffer
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewBuffer(b)
	} else {
		buf = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, target, buf)
	req.Header.Set("Content-Type", "application/json")
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	if id != "" {
		req.SetPathValue("id", id)
	}
	return req
}

func seedConfigAddon(t *testing.T, s *Server, id, engine string, service bool) model.Addon {
	t.Helper()
	creds := addonCreds{User: "app", Password: "pw", Database: "app", Superuser: "admin", SuperPassword: "super"}
	enc, err := s.encryptAddonCreds(creds)
	if err != nil {
		t.Fatal(err)
	}
	a := model.Addon{
		ID: id, Name: "Test " + id, Slug: id, Engine: engine, Kind: "service",
		PinnedServer: "phone-1", Port: 4100, BridgePort: 24400, DataDir: "/tmp/" + id,
		Status: "running", EnvEnc: enc, Service: service, AppID: engine, Owner: "admin",
	}
	if !service {
		a.Kind = "database"
	}
	if err := s.st.CreateAddon(a); err != nil {
		t.Fatal(err)
	}
	if err := s.st.UpsertAddonPlacement(model.AddonPlacement{
		AddonID: id, ServerID: "phone-1", Role: "primary", Status: "running", Desired: "running", Port: 4100,
	}); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWorkloadConfigLegacyMigrationAndSave(t *testing.T) {
	s := testServer(t)
	a := seedConfigAddon(t, s, "dns-1", "dnsproxy", true)
	// Legacy config_enc stored a bare env map.
	legacyEnc, err := s.encryptWorkloadConfig(enginecfg.WorkloadConfig{})
	if err != nil {
		t.Fatal(err)
	}
	// Directly store the legacy JSON map shape.
	rawLegacy, _ := json.Marshal(map[string]string{"EXTRA_FLAG": "1"})
	legacyEnc, err = encryptRawForTest(s, rawLegacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.st.SetAddonConfig(a.ID, legacyEnc); err != nil {
		t.Fatal(err)
	}
	a, _ = s.st.GetAddon(a.ID)

	rec := httptest.NewRecorder()
	s.handleGetWorkloadConfig(true)(rec, configRequest(http.MethodGet, "/api/services/dns-1/config", a.ID, nil, s.cfg.AdminToken))
	if rec.Code != 200 {
		t.Fatalf("get config: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Config workloadConfigView `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Config.Config.Env["EXTRA_FLAG"] != "1" {
		t.Fatalf("legacy env not migrated: %+v", got.Config.Config)
	}
	if len(got.Config.Schema) == 0 || !strings.Contains(got.Config.Preview.Command, "dnsproxy") {
		t.Fatalf("view missing schema/preview: %+v", got.Config)
	}

	// Unknown option must be rejected and leave stored config untouched.
	rec = httptest.NewRecorder()
	bad := workloadConfigBody{Config: enginecfg.WorkloadConfig{Options: map[string]any{"nope": "x"}}}
	s.handlePutWorkloadConfig(true)(rec, configRequest(http.MethodPut, "/api/services/dns-1/config", a.ID, bad, s.cfg.AdminToken))
	if rec.Code != 400 {
		t.Fatalf("unknown option status = %d %s", rec.Code, rec.Body.String())
	}

	// Valid save persists encrypted config and updates the preview.
	rec = httptest.NewRecorder()
	good := workloadConfigBody{Config: enginecfg.WorkloadConfig{
		Options: map[string]any{"upstreams": "https://dns.example/dns-query"},
		Env:     map[string]string{"EXTRA_FLAG": "2"},
	}}
	s.handlePutWorkloadConfig(true)(rec, configRequest(http.MethodPut, "/api/services/dns-1/config", a.ID, good, s.cfg.AdminToken))
	if rec.Code != 200 {
		t.Fatalf("save config: %d %s", rec.Code, rec.Body.String())
	}
	stored, _ := s.st.GetAddon(a.ID)
	if stored.ConfigEnc == "" || stored.ConfigEnc == legacyEnc {
		t.Fatal("config_enc was not updated")
	}
	cfg, err := s.addonWorkloadConfig(stored)
	if err != nil || cfg.Options["upstreams"] != "https://dns.example/dns-query" || cfg.Env["EXTRA_FLAG"] != "2" {
		t.Fatalf("stored config = %+v err=%v", cfg, err)
	}

	// Apply while the phone is offline saves first, then fails with 409.
	rec = httptest.NewRecorder()
	s.handleApplyWorkloadConfig(true)(rec, configRequest(http.MethodPost, "/api/services/dns-1/config/apply", a.ID, good, s.cfg.AdminToken))
	if rec.Code != http.StatusConflict {
		t.Fatalf("offline apply status = %d %s", rec.Code, rec.Body.String())
	}

	// Command override is admin-only: a deployer token cannot set it.
	rec = httptest.NewRecorder()
	cmdBody := workloadConfigBody{Config: enginecfg.WorkloadConfig{Command: "echo hi"}}
	req := configRequest(http.MethodPut, "/api/services/dns-1/config", a.ID, cmdBody, "")
	s.handlePutWorkloadConfig(true)(rec, req) // no auth header => panelRole "": rejected
	if rec.Code != 400 {
		t.Fatalf("expected command override denial without admin role, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestExposurePortLifecycleWithoutTunnelGate(t *testing.T) {
	s := testServer(t)
	s.cfg.BridgePorts = config.PortRange{Start: 24600, End: 24620}
	a := seedConfigAddon(t, s, "dns-svc", "coredns", true)
	create := exposureBody{
		Kind:       strPtr("port"),
		Name:       strPtr("dns"),
		Protocol:   strPtr("both"),
		TargetPort: intPtr(5353),
	}
	rec := httptest.NewRecorder()
	s.handleCreateExposure(true)(rec, configRequest(http.MethodPost, "/api/services/dns-svc/exposures", a.ID, create, s.cfg.AdminToken))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create exposure: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Exposure addonExposureView `json:"exposure"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	e := created.Exposure
	if e.ID == "" || e.BridgePort < 24600 || e.TargetPort != 5353 || e.Protocol != "both" || !e.Enabled {
		t.Fatalf("unexpected exposure: %+v", e)
	}
	if e.PublicPort != 0 {
		t.Fatalf("without tunnel-gate publicPort should be 0 (bridge fallback), got %d", e.PublicPort)
	}
	if !s.bridges.activeExposure(e.ID) {
		t.Fatal("exposure bridge should be active")
	}

	// List
	rec = httptest.NewRecorder()
	s.handleListExposures(true)(rec, configRequest(http.MethodGet, "/api/services/dns-svc/exposures", a.ID, nil, s.cfg.AdminToken))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"targetPort":5353`) {
		t.Fatalf("list exposures: %d %s", rec.Code, rec.Body.String())
	}

	// Disable stops the bridge.
	rec = httptest.NewRecorder()
	req := configRequest(http.MethodPatch, "/api/services/dns-svc/exposures/"+e.ID, a.ID, map[string]any{"enabled": false}, s.cfg.AdminToken)
	req.SetPathValue("exposureId", e.ID)
	s.handleUpdateExposure(true)(rec, req)
	if rec.Code != 200 {
		t.Fatalf("disable exposure: %d %s", rec.Code, rec.Body.String())
	}
	if s.bridges.activeExposure(e.ID) {
		t.Fatal("disabled exposure bridge still active")
	}

	// Delete removes the row.
	rec = httptest.NewRecorder()
	req = configRequest(http.MethodDelete, "/api/services/dns-svc/exposures/"+e.ID, a.ID, nil, s.cfg.AdminToken)
	req.SetPathValue("exposureId", e.ID)
	s.handleDeleteExposure(true)(rec, req)
	if rec.Code != 200 {
		t.Fatalf("delete exposure: %d %s", rec.Code, rec.Body.String())
	}
	list, _ := s.st.ListAddonExposures(a.ID)
	if len(list) != 0 {
		t.Fatalf("exposures remain: %+v", list)
	}
}

func TestTLSExposureSyncsGatewayAndTunnelClient(t *testing.T) {
	var (
		mu         sync.Mutex
		lastRoutes []tunnelGateTLSRule
		patches    int
	)
	mockTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch && r.URL.Path == "/api/me" {
			var body struct {
				TLSRoutes []tunnelGateTLSRule `json:"tlsRoutes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			lastRoutes = body.TLSRoutes
			patches++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":  true,
				"app": map[string]any{"id": "app-1", "tlsRoutes": body.TLSRoutes},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockTG.Close()

	s := testServer(t)
	s.cfg.BridgePorts = config.PortRange{Start: 24700, End: 24720}
	s.SetEdgeFull("direct", "https://example.com", "fleet.example.com", "example.com", false, true)
	wsURL := "ws" + strings.TrimPrefix(mockTG.URL, "http") + "/connect"
	doc := map[string]any{
		"server": wsURL, "appId": "app-1", "secret": "sec",
		"tls": []map[string]any{
			{"domains": []string{"manual.example.com"}, "alpn": "tg-tcp", "mode": "terminate", "target": "127.0.0.1:9999"},
		},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	cfgPath := filepath.Join(s.cfg.DataDir, tunnelClientFile)
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	a := seedConfigAddon(t, s, "pg-svc", "postgres", false)

	create := exposureBody{
		Kind:       strPtr("tls"),
		Name:       strPtr("postgres tls"),
		TargetPort: intPtr(4100),
		ALPN:       strPtr("postgresql"),
		TLSMode:    strPtr("terminate"),
		Domain:     strPtr("pg-tls.example.com"),
	}
	rec := httptest.NewRecorder()
	s.handleCreateExposure(false)(rec, configRequest(http.MethodPost, "/api/addons/pg-svc/exposures", a.ID, create, s.cfg.AdminToken))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tls exposure: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Exposure addonExposureView `json:"exposure"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	e := created.Exposure
	if e.Domain != "pg-tls.example.com" || e.ALPN != "postgresql" || e.TLSMode != "terminate" {
		t.Fatalf("tls exposure = %+v", e)
	}
	mu.Lock()
	if patches != 1 || len(lastRoutes) != 1 || lastRoutes[0].Domain != "pg-tls.example.com" || lastRoutes[0].ALPN != "postgresql" {
		t.Fatalf("gateway routes = %+v patches=%d", lastRoutes, patches)
	}
	mu.Unlock()

	raw, _ := os.ReadFile(cfgPath)
	var gotDoc struct {
		TLS []map[string]any `json:"tls"`
	}
	if err := json.Unmarshal(raw, &gotDoc); err != nil {
		t.Fatal(err)
	}
	foundManual, foundManaged := false, false
	for _, rt := range gotDoc.TLS {
		domains, _ := rt["domains"].([]any)
		if len(domains) == 1 && domains[0] == "manual.example.com" {
			foundManual = true
		}
		if len(domains) == 1 && domains[0] == "pg-tls.example.com" && rt["alpn"] == "postgresql" {
			foundManaged = true
			if rt["managedBy"] != "phleet" || rt["target"] != "127.0.0.1:"+itoa(e.BridgePort) {
				t.Fatalf("managed tls route = %+v", rt)
			}
		}
	}
	if !foundManual || !foundManaged {
		t.Fatalf("tls routes = %+v (manual=%v managed=%v)", gotDoc.TLS, foundManual, foundManaged)
	}

	// Delete removes only the managed route and clears the gateway rule.
	rec = httptest.NewRecorder()
	req := configRequest(http.MethodDelete, "/api/addons/pg-svc/exposures/"+e.ID, a.ID, nil, s.cfg.AdminToken)
	req.SetPathValue("exposureId", e.ID)
	s.handleDeleteExposure(false)(rec, req)
	if rec.Code != 200 {
		t.Fatalf("delete tls exposure: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	if len(lastRoutes) != 0 {
		t.Fatalf("gateway routes after delete = %+v", lastRoutes)
	}
	mu.Unlock()
	raw, _ = os.ReadFile(cfgPath)
	gotDoc.TLS = nil
	if err := json.Unmarshal(raw, &gotDoc); err != nil {
		t.Fatal(err)
	}
	if len(gotDoc.TLS) != 1 || gotDoc.TLS[0]["domains"].([]any)[0] != "manual.example.com" {
		t.Fatalf("manual tls route should remain: %+v", gotDoc.TLS)
	}
}

func strPtr(v string) *string { return &v }

func intPtr(v int) *int { return &v }

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
