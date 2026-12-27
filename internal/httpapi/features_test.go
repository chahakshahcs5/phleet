package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"phleet/internal/model"
)

func TestTemplatesAndManifestParse(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/templates", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "python-fastapi") {
		t.Fatalf("GET /api/templates = %d %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/projects/parse-manifest", strings.NewReader(`{"format":"yaml","content":"name: demo\nmigrate: alembic upgrade head\nstart: uvicorn main:app\n"}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "alembic upgrade head") {
		t.Fatalf("POST parse-manifest = %d %s", rr.Code, rr.Body.String())
	}
}

func TestProjectPolicyAndEdgeRateLimitAndIPAllowlist(t *testing.T) {
	s := testServer(t)
	p := model.Project{ID: "p-edge", Name: "Edge", Slug: "edge", Kind: "app", Hostname: "edge.example.com", Replicas: 1}
	_ = s.st.CreateProject(p)

	req := httptest.NewRequest(http.MethodPut, "/api/projects/p-edge/policy", strings.NewReader(`{"migrateCmd":"npm run migrate","rateLimitRpm":5,"ipAllowlist":"10.0.0.0/8","previewsEnabled":true}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT policy = %d %s", rr.Code, rr.Body.String())
	}

	blocked := httptest.NewRequest(http.MethodGet, "https://edge.example.com/", nil)
	blocked.RemoteAddr = "203.0.113.5:1234"
	rr = httptest.NewRecorder()
	if s.checkProjectEdgePolicy(rr, blocked, p) || rr.Code != http.StatusForbidden {
		t.Fatalf("expected IP allowlist 403, got %d", rr.Code)
	}

	allowed := httptest.NewRequest(http.MethodGet, "https://edge.example.com/", nil)
	allowed.RemoteAddr = "10.1.2.3:1234"
	for i := 0; i < 5; i++ {
		rr = httptest.NewRecorder()
		if !s.checkProjectEdgePolicy(rr, allowed, p) {
			t.Fatalf("request %d unexpectedly rate limited: %d", i+1, rr.Code)
		}
	}
	rr = httptest.NewRecorder()
	if s.checkProjectEdgePolicy(rr, allowed, p) || rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after burst, got %d", rr.Code)
	}
}

func TestServerSideSessionTrackingAndRevocation(t *testing.T) {
	s := testServer(t)
	login := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"token":"`+s.cfg.AdminToken+`"}`))
	login.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, login)
	if rr.Code != http.StatusOK {
		t.Fatalf("login = %d", rr.Code)
	}
	cookies := rr.Result().Cookies()
	if len(cookies) < 2 {
		t.Fatalf("expected phleet_session and phleet_sid cookies, got %d", len(cookies))
	}
	var sid string
	for _, c := range cookies {
		if c.Name == "phleet_sid" {
			sid = c.Value
		}
	}
	if sid == "" {
		t.Fatal("missing phleet_sid cookie")
	}

	// Revoke that individual session.
	del := httptest.NewRequest(http.MethodDelete, "/api/sessions/"+sid, nil)
	del.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, del)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE session = %d", rr.Code)
	}

	me := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	for _, c := range cookies {
		me.AddCookie(c)
	}
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, me)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session should return 401, got %d", rr.Code)
	}
}

func TestUserProjectScopes(t *testing.T) {
	s := testServer(t)
	_ = s.st.CreateUser(model.User{ID: "u-scoped", Username: "scoped", PasswordHash: "x", Role: "viewer", SessionVersion: 1})
	req := httptest.NewRequest(http.MethodPut, "/api/users/u-scoped/scopes", strings.NewReader(`{"projectIds":["p1","p2"]}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT scopes = %d %s", rr.Code, rr.Body.String())
	}
	got, _ := s.st.ListUserProjectScopes("u-scoped")
	if len(got) != 2 || got[0] != "p1" || got[1] != "p2" {
		t.Fatalf("unexpected scopes: %v", got)
	}
}

func TestUPSBatteryRuntimeEstimate(t *testing.T) {
	now := time.Now().Unix()
	samples := []model.Sample{
		{TS: now - 1800, Metrics: model.Metrics{BatteryPct: 80}},
		{TS: now, Metrics: model.Metrics{BatteryPct: 50}},
	}
	// Dropped 30% in 30m -> 1%/min -> 50 minutes left at 50%.
	if mins := estimateBatteryRuntimeMins(samples, 50); mins != 50 {
		t.Fatalf("estimate = %d, want 50", mins)
	}
}

func TestAddonQuotaReadonlyMode(t *testing.T) {
	s := testServer(t)
	a := model.Addon{ID: "s3-1", Name: "Bucket", Slug: "db-bucket", Engine: "rclone", Kind: "objectstore", SizeLimitMB: 100, DataUsedMB: 120}
	_ = s.st.CreateAddon(a)
	_ = s.st.SetAddonUsage(a.ID, 120, time.Now().Unix())
	if s.addonWriteBlocked(a) {
		t.Fatal("advisory quota must not block writes")
	}
	_ = s.st.SetAddonQuotaMode(a.ID, "readonly")
	if !s.addonWriteBlocked(a) {
		t.Fatal("readonly quota over limit must block writes")
	}
}

func TestSavedQueriesCRUD(t *testing.T) {
	s := testServer(t)
	_ = s.st.CreateAddon(model.Addon{ID: "pg-1", Name: "PG", Slug: "db-pg", Engine: "postgres", Kind: "database"})
	create := httptest.NewRequest(http.MethodPost, "/api/addons/pg-1/queries", strings.NewReader(`{"name":"Users","query":"SELECT count(*) FROM users;"}`))
	create.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	create.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, create)
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST query = %d %s", rr.Code, rr.Body.String())
	}
	var out struct {
		Query model.SavedQuery `json:"query"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	del := httptest.NewRequest(http.MethodDelete, "/api/addons/pg-1/queries/"+out.Query.ID, nil)
	del.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, del)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE query = %d", rr.Code)
	}
}

func TestLogMaskingAndFiltering(t *testing.T) {
	masked := maskSecrets("db=supersecret123 ok\nline2 error happened\nline3 fine", []string{"supersecret123", "short"})
	if strings.Contains(masked, "supersecret123") || !strings.Contains(masked, "[REDACTED]") {
		t.Fatalf("secret not masked: %q", masked)
	}
	filtered := filterLogLines(masked, "error", false)
	if filtered != "line2 error happened" {
		t.Fatalf("unexpected filter output: %q", filtered)
	}
}

func TestVAPIDKeyAndPushSubscription(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/push/vapid-key", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "publicKey") {
		t.Fatalf("GET vapid-key = %d %s", rr.Code, rr.Body.String())
	}
	sub := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(`{"endpoint":"https://push.example.com/abc","keys":{"p256dh":"k1","auth":"a1"}}`))
	sub.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	sub.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, sub)
	if rr.Code != http.StatusCreated {
		t.Fatalf("POST subscribe = %d %s", rr.Code, rr.Body.String())
	}
}

func TestDiagnosticsBundleZip(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/diagnostics/bundle", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET diagnostics = %d", rr.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(rr.Body.Bytes()), int64(rr.Body.Len()))
	if err != nil || len(zr.File) < 5 {
		t.Fatalf("invalid diagnostics zip: %v files=%d", err, len(zr.File))
	}
}

func TestMCPExpandedTools(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()
	for _, tool := range []string{"deploy_project", "tail_logs", "list_deployments", "run_task", "create_backup", "run_drill", "fleet_diagnostics"} {
		if !strings.Contains(body, tool) {
			t.Fatalf("MCP tools/list missing %s", tool)
		}
	}
}

func TestSameLAN24DirectRelay(t *testing.T) {
	if !sameLAN24("192.168.1.10", "192.168.1.25") {
		t.Fatal("expected same /24 LAN match")
	}
	if sameLAN24("192.168.1.10", "192.168.2.10") {
		t.Fatal("different subnets must not match")
	}
	if sameLAN24("8.8.8.8", "8.8.8.9") {
		t.Fatal("public IPs must not match")
	}
}
