package httpapi

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"phleet/internal/config"
	"phleet/internal/model"
)

func TestProbeHelpers(t *testing.T) {
	// HTTP probe passes for 2xx and fails for 5xx.
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okSrv.Close()
	if ok, detail := probeHTTPURL(okSrv.URL, 2*time.Second); !ok {
		t.Fatalf("HTTP 200 should pass: %s", detail)
	}
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer badSrv.Close()
	if ok, _ := probeHTTPURL(badSrv.URL, 2*time.Second); ok {
		t.Fatal("HTTP 500 should fail")
	}

	// TCP probe.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if ok, detail := probeTCP("127.0.0.1", port, time.Second); !ok {
		t.Fatalf("open TCP port should pass: %s", detail)
	}
	_ = ln.Close()
	if ok, _ := probeTCP("127.0.0.1", port, 300*time.Millisecond); ok {
		t.Fatal("closed TCP port should fail")
	}

	// DNS probe against a tiny UDP responder.
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		n, addr, err := pc.ReadFrom(buf)
		if err != nil || n < 12 {
			return
		}
		resp := make([]byte, 12)
		copy(resp, buf[:2])
		resp[2] = 0x81
		resp[3] = 0x80
		_, _ = pc.WriteTo(resp, addr)
	}()
	dnsPort := pc.LocalAddr().(*net.UDPAddr).Port
	if ok, detail := probeDNS("127.0.0.1", dnsPort, 2*time.Second); !ok {
		t.Fatalf("DNS responder should pass: %s", detail)
	}
}

func TestVerifyExposureTunnelClientRoutes(t *testing.T) {
	s := testServer(t)
	a := seedConfigAddon(t, s, "dns-a", "coredns", true)
	cfgPath := filepath.Join(s.cfg.DataDir, tunnelClientFile)
	doc := map[string]any{
		"server": "wss://example/connect", "appId": "a", "secret": "s",
		"tcp": []map[string]any{{"publicPort": 18888, "target": "127.0.0.1:24750"}},
		"udp": []map[string]any{{"publicPort": 18888, "target": "127.0.0.1:24750"}},
		"tls": []map[string]any{
			{"domains": []string{"pg.example.com"}, "alpn": "postgresql", "mode": "terminate", "target": "127.0.0.1:24751", "managedBy": "phleet"},
		},
	}
	b, _ := json.Marshal(doc)
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	portExp := model.AddonExposure{
		ID: "exp-port", AddonID: a.ID, Kind: "port", Protocol: "both",
		TargetPort: 5353, PublicPort: 18888, BridgePort: 24750, Enabled: true,
	}
	if status, detail := s.checkExposureTunnelRoute(a, portExp); status != verifyOK {
		t.Fatalf("port route check = %s %s", status, detail)
	}
	// Remove the udp route: `both` must fail.
	doc["udp"] = []map[string]any{}
	b, _ = json.Marshal(doc)
	_ = os.WriteFile(cfgPath, b, 0o600)
	if status, _ := s.checkExposureTunnelRoute(a, portExp); status != verifyFail {
		t.Fatalf("missing udp route should fail, got %s", status)
	}
	// Restore and check TLS route.
	doc["udp"] = []map[string]any{{"publicPort": 18888, "target": "127.0.0.1:24750"}}
	b, _ = json.Marshal(doc)
	_ = os.WriteFile(cfgPath, b, 0o600)
	tlsExp := model.AddonExposure{
		ID: "exp-tls", AddonID: a.ID, Kind: "tls", Protocol: "tcp",
		TargetPort: 4100, BridgePort: 24751, Domain: "pg.example.com", ALPN: "postgresql", TLSMode: "terminate", Enabled: true,
	}
	if status, detail := s.checkExposureTunnelRoute(a, tlsExp); status != verifyOK {
		t.Fatalf("tls route check = %s %s", status, detail)
	}
	tlsExp.ALPN = "redis"
	if status, _ := s.checkExposureTunnelRoute(a, tlsExp); status != verifyFail {
		t.Fatal("wrong ALPN should fail")
	}
}

func TestVerifyWorkloadOfflineAndDisabledExposure(t *testing.T) {
	s := testServer(t)
	a := seedConfigAddon(t, s, "offline-svc", "coredns", true)
	res := s.verifyWorkload(a)
	if res.OK {
		t.Fatalf("offline workload should not verify: %+v", res.Checks)
	}
	names := map[string]string{}
	for _, c := range res.Checks {
		names[c.Name] = c.Status
	}
	if names["configuration"] != verifyOK {
		t.Fatalf("configuration check = %q checks=%+v", names["configuration"], res.Checks)
	}
	if names["placement"] != verifyFail {
		t.Fatalf("placement check = %q checks=%+v", names["placement"], res.Checks)
	}

	// Disabled exposure verification is a skip, not a failure.
	e := model.AddonExposure{
		ID: "exp-disabled", AddonID: a.ID, Kind: "port", Protocol: "tcp",
		TargetPort: 4100, BridgePort: 24800, Enabled: false,
	}
	if err := s.st.CreateAddonExposure(e); err != nil {
		t.Fatal(err)
	}
	eres := s.verifyExposure(a, e)
	if !eres.OK || len(eres.Checks) != 1 || eres.Checks[0].Status != verifySkip {
		t.Fatalf("disabled exposure result = %+v", eres)
	}
}

func TestVerifyHTTPHandlers(t *testing.T) {
	s := testServer(t)
	a := seedConfigAddon(t, s, "handler-svc", "coredns", true)
	rec := httptest.NewRecorder()
	req := configRequest(http.MethodPost, "/api/services/handler-svc/verify", a.ID, nil, s.cfg.AdminToken)
	s.handleVerifyWorkload(true)(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"checks"`) {
		t.Fatalf("verify handler: %d %s", rec.Code, rec.Body.String())
	}
	e := model.AddonExposure{
		ID: "exp-handler", AddonID: a.ID, Kind: "port", Protocol: "tcp",
		TargetPort: 4100, BridgePort: 24810, Enabled: false,
	}
	if err := s.st.CreateAddonExposure(e); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = configRequest(http.MethodPost, "/api/services/handler-svc/exposures/exp-handler/verify", a.ID, nil, s.cfg.AdminToken)
	req.SetPathValue("exposureId", e.ID)
	s.handleVerifyExposure(true)(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "exposure is disabled") {
		t.Fatalf("exposure verify handler: %d %s", rec.Code, rec.Body.String())
	}
}

func TestVerifyExposureWithBridgeNoGateway(t *testing.T) {
	s := testServer(t)
	s.cfg.BridgePorts = config.PortRange{Start: 24900, End: 24910}
	a := seedConfigAddon(t, s, "coredns-x", "coredns", true)
	create := exposureBody{
		Kind: strPtr("port"), Name: strPtr("dns"), Protocol: strPtr("both"), TargetPort: intPtr(5353),
	}
	rec := httptest.NewRecorder()
	s.handleCreateExposure(true)(rec, configRequest(http.MethodPost, "/api/services/coredns-x/exposures", a.ID, create, s.cfg.AdminToken))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create exposure: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Exposure addonExposureView `json:"exposure"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	res := s.verifyExposure(a, model.AddonExposure{
		ID: created.Exposure.ID, AddonID: a.ID, Kind: "port", Protocol: "both",
		TargetPort: 5353, BridgePort: created.Exposure.BridgePort, Enabled: true,
	})
	statuses := map[string]string{}
	for _, c := range res.Checks {
		statuses[c.Name] = c.Status
	}
	if statuses["bridge"] != verifyOK {
		t.Fatalf("bridge check = %q checks=%+v", statuses["bridge"], res.Checks)
	}
	if statuses["tunnel-client route"] != verifySkip {
		t.Fatalf("expected tunnel-client skip, got %q", statuses["tunnel-client route"])
	}
	if statuses["gateway"] != verifySkip {
		t.Fatalf("expected gateway skip, got %q", statuses["gateway"])
	}
	// Phone is offline in this test, so the overall result is not OK.
	phoneCheck := ""
	for _, c := range res.Checks {
		if c.Name == "phone port" {
			phoneCheck = c.Status + "|" + c.Detail
		}
	}
	if res.OK || !strings.Contains(phoneCheck, "fail|") || !strings.Contains(phoneCheck, "offline") {
		t.Fatalf("expected phone offline failure, got %q checks=%+v", phoneCheck, res.Checks)
	}
}
