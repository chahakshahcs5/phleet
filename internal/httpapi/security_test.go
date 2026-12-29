package httpapi

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"phleet/internal/auth"
	"phleet/internal/config"
	"phleet/internal/model"
	"phleet/internal/secrets"
	"phleet/internal/store"
	"phleet/internal/totp"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	cfg, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(s.Close)
	return s
}

func TestAgentTokenCannotAuthenticatePanelAPI(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AgentToken)
	if s.panelAuthed(req) {
		t.Fatal("agent token must not authenticate the panel API")
	}
	if !s.agentTokenAuthed(req) {
		t.Fatal("agent token must authenticate agent-only endpoints")
	}

	admin := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	admin.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	if !s.panelAuthed(admin) {
		t.Fatal("admin token must authenticate the panel API")
	}
}

func TestGuardRejectsCrossSiteMutations(t *testing.T) {
	s := testServer(t)
	called := false
	h := s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	cases := []struct {
		name   string
		host   string
		origin string
		site   string
		want   int
	}{
		{"same origin", "fleet.example.com", "https://fleet.example.com", "same-origin", http.StatusNoContent},
		{"sibling app", "fleet.example.com", "https://memos.example.com", "same-site", http.StatusForbidden},
		{"external", "fleet.example.com", "https://evil.example", "cross-site", http.StatusForbidden},
		{"cross-site fetch", "fleet.example.com", "", "cross-site", http.StatusForbidden},
		{"non-browser client", "fleet.example.com", "", "", http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/api/projects", strings.NewReader("{}"))
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				req.Header.Set("Sec-Fetch-Site", tc.site)
			}
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d", rr.Code, tc.want)
			}
			if tc.want == http.StatusNoContent && !called {
				t.Fatal("handler was not called for an allowed request")
			}
		})
	}
}

func TestReadJSONRequiresJSONContentType(t *testing.T) {
	var out map[string]any
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"ok":true}`))
	req.Header.Set("Content-Type", "text/plain")
	if err := readJSON(req, &out, 1024); err == nil {
		t.Fatal("text/plain JSON must be rejected")
	}

	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"ok":true}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if err := readJSON(req, &out, 1024); err != nil {
		t.Fatalf("valid JSON rejected: %v", err)
	}
	if out["ok"] != true {
		t.Fatalf("decoded value = %#v", out)
	}
}

func TestAgentTokenRouteScope(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateProject(model.Project{
		ID: "p-src", Name: "Source", Slug: "source", Kind: "app", Replicas: 1,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	if err := s.st.UpsertServer(model.Server{ID: "phone-src", Name: "Source Phone"}); err != nil {
		t.Fatalf("create server: %v", err)
	}
	if err := s.st.UpsertPlacement(model.Placement{
		ProjectID: "p-src", ServerID: "phone-src", Port: 4100, Status: "running",
	}); err != nil {
		t.Fatalf("create placement: %v", err)
	}
	bundle := s.sourceBundlePath("p-src")
	if err := os.MkdirAll(filepath.Dir(bundle), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundle, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)

	get := func(path, token string) int {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Phleet-Server", "phone-src")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if code := get("/api/projects", s.cfg.AgentToken); code != http.StatusUnauthorized {
		t.Fatalf("agent token on panel API = %d, want 401", code)
	}
	if code := get("/api/projects/p-src/source", s.cfg.AgentToken); code != http.StatusOK {
		t.Fatalf("agent token on source download = %d, want 200", code)
	}
	if code := get("/api/projects", s.cfg.AdminToken); code != http.StatusOK {
		t.Fatalf("admin token on panel API = %d, want 200", code)
	}
}

func TestPerDeviceAgentEnrollment(t *testing.T) {
	s := testServer(t)
	if err := s.st.UpsertServer(model.Server{ID: "device-1", Name: "Device"}); err != nil {
		t.Fatal(err)
	}
	ok, device := s.agentHelloAuth(s.cfg.AgentToken, "device-1", true)
	if !ok || device == "" {
		t.Fatalf("first enrollment: ok=%v token=%q", ok, device)
	}
	s.setPendingDeviceToken("device-1", device)
	s.adoptPendingDeviceToken("device-1")

	if ok, _ := s.agentHelloAuth(s.cfg.AgentToken, "device-1", true); ok {
		t.Fatal("shared token must not re-enroll an enrolled device")
	}
	if ok, _ := s.agentHelloAuth(device, "device-1", true); !ok {
		t.Fatal("device token must be accepted for its own server")
	}
	if s.agentServerAuthed(device, "device-2") {
		t.Fatal("device token must not authorize another server")
	}
	if !s.agentServerAuthed(device, "device-1") {
		t.Fatal("device token must authorize its own server")
	}
	if ok, tok := s.agentHelloAuth(s.cfg.AgentToken, "legacy-1", false); !ok || tok != "" {
		t.Fatalf("legacy agent should connect without enrollment: ok=%v token=%q", ok, tok)
	}
}

func TestUserPasswordLoginAndRole(t *testing.T) {
	s := testServer(t)
	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []model.User{
		{ID: "u-viewer", Username: "viewer", PasswordHash: hash, Role: "viewer"},
		{ID: "u-admin", Username: "admin", PasswordHash: hash, Role: "admin"},
	} {
		if err := s.st.CreateUser(u); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	login := func(username string) *http.Client {
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Jar: jar}
		body := `{"username":"` + username + `","password":"password123"}`
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login %s = %d", username, resp.StatusCode)
		}
		return client
	}
	viewer := login("viewer")
	resp, err := viewer.Get(srv.URL + "/api/projects")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("viewer GET projects = %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/projects", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = viewer.Do(req)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer POST projects = %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()

	admin := login("admin")
	resp, err = admin.Get(srv.URL + "/api/users")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("admin GET users = %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()
}

func TestViewerAPITokenIsReadOnly(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateAPIToken(model.APIToken{
		ID: "viewer-token", Name: "watcher", Role: "viewer",
	}, tokenHash("viewer-secret")); err != nil {
		t.Fatal(err)
	}
	if err := s.st.CreateAPIToken(model.APIToken{
		ID: "admin-token", Name: "automation", Role: "admin",
	}, tokenHash("admin-secret")); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, token string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr.Code
	}
	if code := call(http.MethodGet, "/api/projects", "viewer-secret"); code != http.StatusOK {
		t.Fatalf("viewer read = %d", code)
	}
	if code := call(http.MethodPost, "/api/projects", "viewer-secret"); code != http.StatusForbidden {
		t.Fatalf("viewer mutation = %d", code)
	}
	if code := call(http.MethodGet, "/api/setup", "viewer-secret"); code != http.StatusForbidden {
		t.Fatalf("viewer secret endpoint = %d", code)
	}
	if code := call(http.MethodGet, "/api/api-tokens", "viewer-secret"); code != http.StatusForbidden {
		t.Fatalf("viewer token list = %d", code)
	}
	if code := call(http.MethodGet, "/api/projects", "admin-secret"); code != http.StatusOK {
		t.Fatalf("admin API token read = %d", code)
	}
}

func TestAdminSessionEpochRevocation(t *testing.T) {
	s := testServer(t)
	exp := time.Now().Add(time.Hour).Unix()
	cookie := s.sign(exp)
	if !s.validSession(cookie) {
		t.Fatal("admin session should be valid")
	}
	if err := s.st.SetSetting(config.SessionEpochSetting, "1"); err != nil {
		t.Fatal(err)
	}
	if s.validSession(cookie) {
		t.Fatal("admin session must be invalid after the epoch is bumped")
	}
}

func TestPasswordResetInvalidatesSessions(t *testing.T) {
	s := testServer(t)
	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	u := model.User{ID: "u-session", Username: "session", PasswordHash: hash, Role: "viewer", SessionVersion: 1}
	if err := s.st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	exp := time.Now().Add(time.Hour).Unix()
	req.AddCookie(&http.Cookie{Name: "phleet_session", Value: s.userSession(u.ID, u.SessionVersion, exp)})
	if _, ok := s.currentUser(req); !ok {
		t.Fatal("session should be valid before reset")
	}

	u.PasswordHash = hash
	u.SessionVersion++
	if err := s.st.UpdateUser(u); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.currentUser(req); ok {
		t.Fatal("session must be invalid after password reset")
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	s := testServer(t)
	attempt := func(token string) int {
		body := `{"token":"` + token + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr.Code
	}
	for i := 0; i < authMaxFails; i++ {
		if code := attempt("wrong"); code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, code)
		}
	}
	if code := attempt("wrong"); code != http.StatusTooManyRequests {
		t.Fatalf("after lockout = %d, want 429", code)
	}
	if code := attempt(s.cfg.AdminToken); code != http.StatusTooManyRequests {
		t.Fatalf("correct token during lockout = %d, want 429", code)
	}
}

func TestAdminTOTPIsRequired(t *testing.T) {
	s := testServer(t)
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := secrets.Encrypt(s.cfg.SessionKey, []byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.st.SetSetting(settingTOTPSecret, enc); err != nil {
		t.Fatal(err)
	}
	login := func(code string) int {
		body := `{"token":"` + s.cfg.AdminToken + `","code":"` + code + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr.Code
	}
	if code := login("abcdef"); code != http.StatusUnauthorized {
		t.Fatalf("wrong TOTP = %d", code)
	}
	code, err := totp.Code(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status := login(code); status != http.StatusOK {
		t.Fatalf("correct TOTP = %d", status)
	}
	if status := login(code); status != http.StatusUnauthorized {
		t.Fatalf("replayed TOTP = %d, want 401", status)
	}
}

func TestAgentUpdateManifestIsSigned(t *testing.T) {
	s := testServer(t)
	if err := os.MkdirAll(s.cfg.BinDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.cfg.BinDir(), "phleet-agent-linux-arm64"), []byte("agent"), 0o755); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/agent/update?arch=arm64", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("manifest status = %d %s", rr.Code, rr.Body.String())
	}
	var m struct {
		Version   string `json:"version"`
		Arch      string `json:"arch"`
		SHA256    string `json:"sha256"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(rr.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	pub, _ := base64.StdEncoding.DecodeString(s.cfg.UpdatePublicKey())
	sig, _ := base64.StdEncoding.DecodeString(m.Signature)
	if !ed25519.Verify(ed25519.PublicKey(pub), []byte(m.Version+"\n"+m.SHA256+"\n"+m.Arch), sig) {
		t.Fatal("manifest signature did not verify")
	}
}

func TestDeployerAPITokenCanDeployButNotAdminister(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateAPIToken(model.APIToken{
		ID: "deployer-token", Name: "ci", Role: "deployer",
	}, tokenHash("deployer-secret")); err != nil {
		t.Fatal(err)
	}
	if err := s.st.CreateProject(model.Project{
		ID: "p-ci", Name: "CI", Slug: "ci", Kind: "app", Replicas: 1,
	}); err != nil {
		t.Fatal(err)
	}
	call := func(method, path string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer deployer-secret")
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr.Code
	}
	if code := call(http.MethodGet, "/api/projects"); code != http.StatusOK {
		t.Fatalf("deployer read = %d", code)
	}
	if code := call(http.MethodPost, "/api/projects/p-ci/deploy"); code == http.StatusForbidden || code == http.StatusUnauthorized {
		t.Fatalf("deployer deploy was refused: %d", code)
	}
	if code := call(http.MethodPost, "/api/projects/p-ci/source"); code == http.StatusForbidden || code == http.StatusUnauthorized {
		t.Fatalf("deployer source upload was refused: %d", code)
	}
	if code := call(http.MethodGet, "/api/projects/p-ci/source"); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("deployer read source = %d", code)
	}
	if code := call(http.MethodGet, "/api/users"); code != http.StatusForbidden {
		t.Fatalf("deployer read users = %d", code)
	}
}

func TestMetricsRequiresPanelAuth(t *testing.T) {
	s := testServer(t)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AgentToken)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("agent token on /metrics = %d, want 401", rr.Code)
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "phleet_agents_online") {
		t.Fatalf("admin metrics = %d %q", rr.Code, rr.Body.String())
	}
}

func TestSlugUniquenessSpansWorkloads(t *testing.T) {
	s := testServer(t)
	if err := s.st.CreateProject(model.Project{
		ID: "p1", Name: "Memos", Slug: "memos", Kind: "app", Replicas: 1,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	if got, err := s.uniqueServiceSlug("Memos"); err != nil || got == "memos" {
		t.Fatalf("service slug = %q, err = %v; want a non-colliding slug", got, err)
	}
	if got, err := s.uniqueSlug("memos"); err != nil || got == "memos" {
		t.Fatalf("project slug = %q, err = %v; want a non-colliding slug", got, err)
	}
	if err := s.st.CreateProject(model.Project{
		ID: "p2", Name: "DB", Slug: "db-postgres", Kind: "app", Replicas: 1,
	}); err != nil {
		t.Fatalf("create second project: %v", err)
	}
	if got, err := s.uniqueAddonSlug("postgres"); err != nil || got == "db-postgres" {
		t.Fatalf("addon slug = %q, err = %v; want a non-colliding slug", got, err)
	}
}

func TestEnrolledDeviceTokenDownloadsAgentBinary(t *testing.T) {
	s := testServer(t)
	if err := s.st.UpsertServer(model.Server{ID: "dev-upd", Name: "Phone"}); err != nil {
		t.Fatal(err)
	}
	ok, devTok := s.agentHelloAuth(s.cfg.AgentToken, "dev-upd", true)
	if !ok || devTok == "" {
		t.Fatalf("enroll failed: ok=%v", ok)
	}
	s.setPendingDeviceToken("dev-upd", devTok)
	s.adoptPendingDeviceToken("dev-upd")

	if err := os.MkdirAll(s.cfg.BinDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.cfg.BinDir(), "phleet-agent-linux-arm64"), []byte("bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/download/agent?arch=arm64", nil)
	req.Header.Set("Authorization", "Bearer "+devTok)
	req.Header.Set("X-Phleet-Server", "dev-upd")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("enrolled device /download/agent = %d, want 200", rr.Code)
	}
}

func TestRetireServerStandbyPreservesPrimaryAddon(t *testing.T) {
	s := testServer(t)
	_ = s.st.UpsertServer(model.Server{ID: "p1", Name: "Primary"})
	_ = s.st.UpsertServer(model.Server{ID: "p2", Name: "Standby"})
	_ = s.st.CreateAddon(model.Addon{
		ID: "a1", Name: "DB", Slug: "db-1", Engine: "postgres", Kind: "database",
		PinnedServer: "p1", Port: 5432, Status: "running",
	})
	_ = s.st.UpsertAddonPlacement(model.AddonPlacement{AddonID: "a1", ServerID: "p1", Role: "primary", Status: "running", Desired: "running"})
	_ = s.st.UpsertAddonPlacement(model.AddonPlacement{AddonID: "a1", ServerID: "p2", Role: "standby", Status: "running", Desired: "running"})

	req := httptest.NewRequest(http.MethodPost, "/api/servers/p2/retire", strings.NewReader(`{"purgeAddons":true}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("retire standby = %d %s", rr.Code, rr.Body.String())
	}
	if _, err := s.st.GetAddon("a1"); err != nil {
		t.Fatalf("primary addon was destroyed when retiring standby: %v", err)
	}
	pls, _ := s.st.ListAddonPlacements("a1")
	if len(pls) != 1 || pls[0].ServerID != "p1" {
		t.Fatalf("expected only primary placement to remain, got %+v", pls)
	}
}

func TestDeleteStackAcceptsAddonsDelete(t *testing.T) {
	s := testServer(t)
	_ = s.st.CreateProject(model.Project{ID: "stk", Name: "Stack", Slug: "stk-stack", Kind: "stack", Replicas: 1})
	_ = s.st.CreateAddon(model.Addon{
		ID: "stk-db", Name: "StackDB", Slug: "db-stk", Engine: "postgres", Kind: "database",
		OwnerProjectID: "stk", Status: "stopped",
	})

	req := httptest.NewRequest(http.MethodDelete, "/api/projects/stk?addons=delete", nil)
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("delete stack with addons=delete = %d %s", rr.Code, rr.Body.String())
	}
}

func TestRequestIPIgnoresUntrustedForwardedHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.RemoteAddr = "203.0.113.10:54321"
	req.Header.Set("CF-Connecting-IP", "198.51.100.9")
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	if got := requestIP(req); got != "203.0.113.10" {
		t.Fatalf("untrusted remote spoofed IP to %q", got)
	}

	req.RemoteAddr = "127.0.0.1:54321"
	if got := requestIP(req); got != "198.51.100.9" {
		t.Fatalf("trusted proxy CF-Connecting-IP = %q, want 198.51.100.9", got)
	}
}

func TestNotifyConfigEncryptedAndRedacted(t *testing.T) {
	s := testServer(t)
	body := `{"telegramToken":"123:secret-tok","telegramChat":"-100","smtpPass":"hunter2","webhookUrl":"https://example.com/hook"}`
	req := httptest.NewRequest(http.MethodPut, "/api/notify", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT /api/notify = %d %s", rr.Code, rr.Body.String())
	}
	raw, _ := s.st.GetSetting(settingNotify)
	if strings.Contains(raw, "secret-tok") || strings.Contains(raw, "hunter2") || !strings.HasPrefix(raw, encryptedSettingPfx) {
		t.Fatalf("notify setting not encrypted at rest: %q", raw)
	}
	get := httptest.NewRequest(http.MethodGet, "/api/notify", nil)
	get.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, get)
	respStr := rr.Body.String()
	if strings.Contains(respStr, "secret-tok") || strings.Contains(respStr, "hunter2") || strings.Contains(respStr, "example.com/hook") {
		t.Fatalf("GET /api/notify leaked secret: %s", respStr)
	}
	if !strings.Contains(respStr, `"hasTelegramToken":true`) || !strings.Contains(respStr, `"hasSmtpPass":true`) {
		t.Fatalf("GET /api/notify missing has* flags: %s", respStr)
	}
	// Updating a non-secret field with blank secret fields preserves existing secrets.
	update := httptest.NewRequest(http.MethodPut, "/api/notify", strings.NewReader(`{"telegramChat":"-200"}`))
	update.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	update.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, update)
	if rr.Code != http.StatusOK {
		t.Fatalf("second PUT /api/notify = %d %s", rr.Code, rr.Body.String())
	}
	loaded := s.loadNotify()
	if loaded.TelegramToken != "123:secret-tok" || loaded.SMTPPass != "hunter2" || loaded.TelegramChat != "-200" {
		t.Fatalf("secret merge failed: %+v", loaded)
	}
}

func TestTOTPDisableRequiresCurrentCode(t *testing.T) {
	s := testServer(t)
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := secrets.Encrypt(s.cfg.SessionKey, []byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.st.SetSetting(settingTOTPSecret, enc)

	// Disabling without a code must fail.
	req := httptest.NewRequest(http.MethodPost, "/api/totp/disable", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("disable without code = %d, want 401", rr.Code)
	}

	code, err := totp.Code(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/totp/disable", strings.NewReader(`{"code":"`+code+`"}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("disable with valid code = %d %s", rr.Code, rr.Body.String())
	}
}

func TestProxyStripsAPIToken(t *testing.T) {
	s := testServer(t)
	_ = s.st.CreateAPIToken(model.APIToken{ID: "t1", Name: "ci", Role: "viewer"}, tokenHash("api-secret-xyz"))
	req := httptest.NewRequest(http.MethodGet, "https://app.example.com/", nil)
	req.Header.Set("Authorization", "Bearer api-secret-xyz")
	req.Header.Set("X-Phleet-Token", "api-secret-xyz")
	s.stripPanelTokens(req)
	if req.Header.Get("Authorization") != "" || req.Header.Get("X-Phleet-Token") != "" {
		t.Fatal("scoped API token was not stripped before proxying")
	}
}

func TestCSVFormulaInjectionNeutralized(t *testing.T) {
	if got := csvSafeCell("=cmd|' /C calc'!A0"); got[0] != '\'' {
		t.Fatalf("csvSafeCell failed: %q", got)
	}
	if got := csvSafeCell("normal text"); got != "normal text" {
		t.Fatalf("csvSafeCell altered normal value: %q", got)
	}
}

func TestProvisionRejectsLeadingDashTarget(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/servers/provision", strings.NewReader(`{"target":"-Jevil.host"}`))
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("leading-dash SSH target = %d, want 400", rr.Code)
	}
}
