package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"phleet/internal/model"
	"phleet/internal/secrets"
)

// ---- Edge rate limiting & CIDR IP allowlist ----

type rateBucket struct {
	tokens float64
	last   time.Time
}

var (
	edgeRateMu sync.Mutex
	edgeRates  = map[string]*rateBucket{}
)

func validateIPAllowlist(raw string) error {
	if raw == "" {
		return nil
	}
	for _, entry := range strings.Split(raw, ",") {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if strings.Contains(e, "/") {
			if _, _, err := net.ParseCIDR(e); err != nil {
				return fmt.Errorf("invalid CIDR %q", e)
			}
			continue
		}
		if ip := net.ParseIP(e); ip == nil {
			return fmt.Errorf("invalid IP address %q", e)
		}
	}
	return nil
}

func ipAllowed(ipStr, allowlist string) bool {
	if strings.TrimSpace(allowlist) == "" {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, entry := range strings.Split(allowlist, ",") {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if strings.Contains(e, "/") {
			if _, network, err := net.ParseCIDR(e); err == nil && network.Contains(ip) {
				return true
			}
		} else if allowed := net.ParseIP(e); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

func allowEdgeRate(projectID, ip string, rpm int) bool {
	if rpm <= 0 {
		return true
	}
	now := time.Now()
	key := projectID + "|" + ip
	perSec := float64(rpm) / 60.0
	burst := float64(rpm)
	if burst < 5 {
		burst = 5
	}

	edgeRateMu.Lock()
	defer edgeRateMu.Unlock()
	if len(edgeRates) > 10000 {
		for k, b := range edgeRates {
			if now.Sub(b.last) > 5*time.Minute {
				delete(edgeRates, k)
			}
		}
	}
	b, ok := edgeRates[key]
	if !ok {
		edgeRates[key] = &rateBucket{tokens: burst - 1, last: now}
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * perSec
	if b.tokens > burst {
		b.tokens = burst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens -= 1
	return true
}

func (s *Server) checkProjectEdgePolicy(w http.ResponseWriter, r *http.Request, p model.Project) bool {
	_, rpm, allowlist, _, _, _, err := s.st.GetProjectExtra(p.ID)
	if err != nil {
		return true
	}
	ip := s.requestIP(r)
	if allowlist != "" && !ipAllowed(ip, allowlist) {
		s.recordRequest(p.ID, "", r, http.StatusForbidden, 0, time.Now())
		http.Error(w, "IP address is not allowed", http.StatusForbidden)
		return false
	}
	if rpm > 0 && !allowEdgeRate(p.ID, ip, rpm) {
		w.Header().Set("Retry-After", "60")
		s.recordRequest(p.ID, "", r, http.StatusTooManyRequests, 0, time.Now())
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return false
	}
	return true
}

// ---- Per-project RBAC scopes ----

func (s *Server) userCanAccessProject(r *http.Request, projectID string) bool {
	if s.panelRole(r) == "admin" {
		return true
	}
	u, ok := s.currentUser(r)
	if !ok {
		return true // unscoped API tokens keep role-based access
	}
	scopes, err := s.st.ListUserProjectScopes(u.ID)
	if err != nil || len(scopes) == 0 {
		return true // empty scope list = unrestricted within role
	}
	for _, pid := range scopes {
		if pid == projectID {
			return true
		}
	}
	return false
}

func (s *Server) handleGetUserScopes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetUser(id); err != nil {
		apiErr(w, 404, err)
		return
	}
	scopes, err := s.st.ListUserProjectScopes(id)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"userId": id, "projectIds": scopes})
}

func (s *Server) handlePutUserScopes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetUser(id); err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		ProjectIDs []string `json:"projectIds"`
	}
	if err := readJSON(r, &body, 64<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if err := s.st.SetUserProjectScopes(id, body.ProjectIDs); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "user.scopes", id, fmt.Sprintf("%d project(s)", len(body.ProjectIDs)))
	writeJSON(w, 200, map[string]any{"ok": true, "projectIds": body.ProjectIDs})
}

// ---- Server-side sessions & revocation ----

func (s *Server) issueSessionCookie(w http.ResponseWriter, r *http.Request, userID, username, role, value string, exp int64) {
	sid := uuid.NewString()
	ua := r.UserAgent()
	if len(ua) > 200 {
		ua = ua[:200]
	}
	_ = s.st.CreateSession(model.Session{
		ID:        sid,
		UserID:    userID,
		Username:  username,
		Role:      role,
		IP:        s.requestIP(r),
		UserAgent: ua,
		ExpiresAt: exp,
	})
	s.setSessionCookie(w, r, value, exp)
	c := &http.Cookie{
		Name:     "phleet_sid",
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(exp, 0),
		MaxAge:   30 * 24 * 3600,
	}
	if isHTTPS(r) {
		c.Secure = true
	}
	http.SetCookie(w, c)
}

func (s *Server) isTrackedSessionValid(r *http.Request) bool {
	c, err := r.Cookie("phleet_sid")
	if err != nil || c.Value == "" {
		return true // legacy cookies without phleet_sid still honor session_epoch/version
	}
	return s.st.IsSessionActive(c.Value)
}

func (s *Server) handleListSessions(w http.ResponseWriter, _ *http.Request) {
	list, err := s.st.ListSessions()
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"sessions": list})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.st.RevokeSession(id); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "session.revoke", id, "")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleRevokeAllSessions(w http.ResponseWriter, _ *http.Request) {
	_ = s.st.RevokeAllSessions()
	next := s.sessionEpoch() + 1
	_ = s.st.SetSetting("session_epoch", fmt.Sprintf("%d", next))
	_ = s.st.AddEvent("ui", "session.revoke_all", "", "")
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- Optional OIDC / SSO login ----

const settingOIDC = "oidc_config"

func (s *Server) loadOIDC() model.OIDCConfig {
	var cfg model.OIDCConfig
	raw, err := s.st.GetSetting(settingOIDC)
	if err != nil || raw == "" {
		return cfg
	}
	if strings.HasPrefix(raw, encryptedSettingPfx) {
		if dec, err := secrets.Decrypt(s.cfg.SessionKey, strings.TrimPrefix(raw, encryptedSettingPfx)); err == nil {
			_ = json.Unmarshal(dec, &cfg)
		}
		return cfg
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg
}

func (s *Server) saveOIDC(cfg model.OIDCConfig) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	enc, err := secrets.Encrypt(s.cfg.SessionKey, b)
	if err != nil {
		return err
	}
	return s.st.SetSetting(settingOIDC, encryptedSettingPfx+enc)
}

func (s *Server) handleGetOIDCConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := s.loadOIDC()
	writeJSON(w, 200, map[string]any{
		"enabled":         cfg.Enabled,
		"issuer":          cfg.Issuer,
		"clientId":        cfg.ClientID,
		"redirectUrl":     cfg.RedirectURL,
		"defaultRole":     cfg.DefaultRole,
		"hasClientSecret": cfg.ClientSecret != "",
	})
}

func (s *Server) handlePutOIDCConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		model.OIDCConfig
		ClearSecret bool `json:"clearClientSecret"`
	}
	if err := readJSON(r, &body, 64<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	existing := s.loadOIDC()
	cfg := body.OIDCConfig
	cfg.Issuer = strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/")
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.RedirectURL = strings.TrimSpace(cfg.RedirectURL)
	if body.ClearSecret {
		cfg.ClientSecret = ""
	} else if cfg.ClientSecret == "" {
		cfg.ClientSecret = existing.ClientSecret
	}
	if cfg.DefaultRole != "admin" && cfg.DefaultRole != "deployer" {
		cfg.DefaultRole = "viewer"
	}
	if cfg.Enabled {
		if err := validateNotifyURL("issuer", cfg.Issuer); err != nil || cfg.ClientID == "" {
			apiErr(w, 400, errors.New("enabled OIDC requires a valid https/http issuer URL and clientId"))
			return
		}
	}
	if err := s.saveOIDC(cfg); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "oidc.update", "", fmt.Sprintf("enabled=%v issuer=%s", cfg.Enabled, cfg.Issuer))
	s.handleGetOIDCConfig(w, r)
}

func oidcDiscovery(issuer string) (authURL, tokenURL, userInfoURL string, err error) {
	resp, err := sharedNotifyClient.Get(strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration")
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", "", "", fmt.Errorf("OIDC discovery HTTP %d", resp.StatusCode)
	}
	var doc struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		UserinfoEndpoint      string `json:"userinfo_endpoint"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&doc); err != nil {
		return "", "", "", err
	}
	return doc.AuthorizationEndpoint, doc.TokenEndpoint, doc.UserinfoEndpoint, nil
}

func randomURLSafe(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *Server) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadOIDC()
	if !cfg.Enabled || cfg.Issuer == "" || cfg.ClientID == "" {
		apiErr(w, 404, errors.New("OIDC is not configured"))
		return
	}
	authURL, _, _, err := oidcDiscovery(cfg.Issuer)
	if err != nil || authURL == "" {
		apiErr(w, 502, fmt.Errorf("OIDC discovery failed: %v", err))
		return
	}
	state := randomURLSafe(24)
	verifier := randomURLSafe(32)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	redirect := cfg.RedirectURL
	if redirect == "" {
		redirect = s.webhookBase(r) + "/api/auth/oidc/callback"
	}
	val := state + "." + verifier
	http.SetCookie(w, &http.Cookie{
		Name: "phleet_oidc", Value: val, Path: "/api/auth/oidc/callback",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600, Secure: isHTTPS(r),
	})
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	http.Redirect(w, r, authURL+"?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadOIDC()
	if !cfg.Enabled {
		apiErr(w, 404, errors.New("OIDC is not configured"))
		return
	}
	cookie, err := r.Cookie("phleet_oidc")
	if err != nil {
		apiErr(w, 400, errors.New("missing OIDC state cookie"))
		return
	}
	parts := strings.SplitN(cookie.Value, ".", 2)
	if len(parts) != 2 || !secureEq(parts[0], r.URL.Query().Get("state")) {
		apiErr(w, 400, errors.New("invalid OIDC state"))
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		apiErr(w, 400, errors.New("missing authorization code"))
		return
	}
	_, tokenURL, userInfoURL, err := oidcDiscovery(cfg.Issuer)
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	redirect := cfg.RedirectURL
	if redirect == "" {
		redirect = s.webhookBase(r) + "/api/auth/oidc/callback"
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirect)
	form.Set("client_id", cfg.ClientID)
	form.Set("code_verifier", parts[1])
	if cfg.ClientSecret != "" {
		form.Set("client_secret", cfg.ClientSecret)
	}
	resp, err := sharedNotifyClient.PostForm(tokenURL, form)
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&tok); err != nil || tok.AccessToken == "" {
		apiErr(w, 502, errors.New("OIDC token exchange failed"))
		return
	}
	ireq, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, userInfoURL, nil)
	ireq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	iresp, err := sharedNotifyClient.Do(ireq)
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	defer iresp.Body.Close()
	var info struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := json.NewDecoder(io.LimitReader(iresp.Body, 256<<10)).Decode(&info); err != nil {
		apiErr(w, 502, errors.New("OIDC userinfo failed"))
		return
	}
	username := strings.TrimSpace(info.PreferredUsername)
	if username == "" {
		username = strings.TrimSpace(info.Email)
	}
	if username == "" {
		username = info.Sub
	}
	u, err := s.st.GetUserByUsername(username)
	if err != nil {
		role := cfg.DefaultRole
		if role == "" {
			role = "viewer"
		}
		u = model.User{
			ID: uuid.NewString(), Username: username, PasswordHash: "oidc", Role: role, SessionVersion: 1,
		}
		if err := s.st.CreateUser(u); err != nil {
			apiErr(w, 500, err)
			return
		}
	}
	if u.Disabled {
		apiErr(w, 403, errors.New("account is disabled"))
		return
	}
	exp := time.Now().Add(30 * 24 * time.Hour).Unix()
	s.issueSessionCookie(w, r, u.ID, u.Username, u.Role, s.userSession(u.ID, u.SessionVersion, exp), exp)
	http.SetCookie(w, &http.Cookie{Name: "phleet_oidc", Value: "", Path: "/api/auth/oidc/callback", MaxAge: -1})
	_ = s.st.AddEvent("auth", "login.oidc", u.ID, u.Username)
	http.Redirect(w, r, "/", http.StatusFound)
}
