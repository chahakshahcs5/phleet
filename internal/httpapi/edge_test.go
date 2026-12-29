package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"phleet/internal/edge"
	"phleet/internal/model"
)

func TestNormalizeHost(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Fleet.Example.com.:8080", "fleet.example.com"},
		{"[::1]:8080", "::1"},
		{"[::1]", "::1"},
		{"localhost", "localhost"},
	} {
		if got := normalizeHost(tc.in); got != tc.want {
			t.Fatalf("normalizeHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHostGuardCoversPanelAndPublicURLOnly(t *testing.T) {
	s := testServer(t)
	s.SetEdge("https://panel.example.com", "fleet.example.com")
	h := s.hostGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		host string
		want int
	}{
		{"fleet.example.com", http.StatusNoContent},
		{"panel.example.com", http.StatusNoContent},
		{"localhost:8080", http.StatusNoContent},
		{"127.0.0.1:8080", http.StatusNoContent},
		{"memos.example.com", http.StatusNotFound},
		{"evil.example.net", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
		req.Host = tc.host
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != tc.want {
			t.Fatalf("host %q = %d, want %d", tc.host, rr.Code, tc.want)
		}
	}
}

func TestSetEdgeConfigApexAndCustomHostReservation(t *testing.T) {
	s := testServer(t)
	s.SetEdgeConfig("https://example.com", "example.com", "example.com")
	if got := s.appSuffix(); got != "example.com" {
		t.Fatalf("appSuffix() = %q, want example.com", got)
	}
	if !s.isPanelHost("example.com") {
		t.Fatalf("expected apex example.com to be treated as panel host")
	}
	if _, err := s.normalizeCustomHostname("example.com", ""); err == nil {
		t.Fatalf("expected panel apex host to be rejected as project custom domain")
	}
	if s.isPanelHost("app.example.com") {
		t.Fatalf("did not expect app.example.com to be treated as panel host")
	}
}

func TestDirectModeIgnoresCFConnectingIPAndHandlesTLSAsk(t *testing.T) {
	s := testServer(t)
	s.SetEdgeFull(edge.ModeDirect, "https://example.com", "example.com", "example.com", false, true)

	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("CF-Connecting-IP", "198.51.100.9")
	req.Header.Set("X-Forwarded-For", "203.0.113.55, 10.0.0.1")
	if got := s.requestIP(req); got != "203.0.113.55" {
		t.Fatalf("direct mode requestIP = %q, want 203.0.113.55", got)
	}

	_ = s.st.CreateProject(model.Project{
		ID: "p-custom", Name: "Web", Slug: "admin-web", Kind: "app",
		Hostname: "admin-web.example.com", CustomHostname: "app.customer.test",
	})
	_ = s.st.CreateAddon(model.Addon{
		ID: "db-1", Name: "PG", Slug: "db-pg", Engine: "postgres", Kind: "database",
		Hostname: "db-admin-pg.example.com", Status: "stopped",
	})
	_ = s.st.CreateAddon(model.Addon{
		ID: "s3-1", Name: "Media", Slug: "s3-media", Engine: "s3", Kind: "objectstore",
		Hostname: "s3-admin-media.example.com", Status: "stopped",
	})

	ask := func(remote, xff, domain string) int {
		r := httptest.NewRequest(http.MethodGet, "/internal/tls/ask?domain="+domain, nil)
		r.Host = "127.0.0.1:8080"
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, r)
		return rr.Code
	}
	if code := ask("203.0.113.10:1234", "", "example.com"); code != http.StatusForbidden {
		t.Fatalf("non-loopback ask = %d, want 403", code)
	}
	if code := ask("127.0.0.1:1234", "203.0.113.10", "example.com"); code != http.StatusForbidden {
		t.Fatalf("forwarded ask = %d, want 403", code)
	}
	if code := ask("127.0.0.1:1234", "", "example.com"); code != http.StatusOK {
		t.Fatalf("panel ask = %d, want 200", code)
	}
	if code := ask("127.0.0.1:1234", "", "app.customer.test"); code != http.StatusOK {
		t.Fatalf("custom domain ask = %d, want 200", code)
	}
	if code := ask("127.0.0.1:1234", "", "s3-admin-media.example.com"); code != http.StatusOK {
		t.Fatalf("s3 ask = %d, want 200", code)
	}
	if code := ask("127.0.0.1:1234", "", "db-admin-pg.example.com"); code != http.StatusNotFound {
		t.Fatalf("raw db ask = %d, want 404", code)
	}
	if code := ask("127.0.0.1:1234", "", "unknown.example.net"); code != http.StatusNotFound {
		t.Fatalf("unknown domain ask = %d, want 404", code)
	}
}

func TestFormatResourceHostSanitizesAndBoundsLength(t *testing.T) {
	got := formatResourceHost("db-", "Alice.Smith_01", "My_Production_Postgres_Database_With_A_Very_Long_Name_For_Testing", "example.com", true, 2)
	if !strings.HasSuffix(got, ".example.com") {
		t.Fatalf("unexpected suffix: %q", got)
	}
	label := strings.TrimSuffix(got, ".example.com")
	if len(label) > 63 {
		t.Fatalf("label exceeds 63 chars: %d (%q)", len(label), label)
	}
	if !strings.HasPrefix(label, "db-alice-smith-01-") || !strings.HasSuffix(label, "-2") {
		t.Fatalf("unexpected label format: %q", label)
	}
	if strings.ContainsAny(label, "._A") {
		t.Fatalf("label contains unsafe chars: %q", label)
	}
}

func TestTCPBridgePrivateByDefaultAndPublicOptIn(t *testing.T) {
	s := testServer(t)
	s.SetEdgeFull(edge.ModeDirect, "https://example.com", "example.com", "example.com", false, true)
	a := model.Addon{
		ID: "pg-exp", Name: "Orders", Slug: "db-orders", Engine: "postgres", Kind: "database",
		Hostname: "db-admin-orders.example.com", BridgePort: 15499, PublicExposed: false,
	}
	if s.bridges.wantPublic(a) {
		t.Fatal("expected addon bridge to stay private when PublicExposed is false")
	}
	a.PublicExposed = true
	if !s.bridges.wantPublic(a) {
		t.Fatal("expected addon bridge to bind publicly when PublicExposed is true")
	}
}
