package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"phleet/internal/secrets"
)

const settingBatteryGuard = "battery_guard"

// BatteryGuardConfig drives an optional smart-plug webhook (Shelly, Tasmota,
// Home Assistant) to keep an always-on phone between LowPct and HighPct.
type BatteryGuardConfig struct {
	Enabled    bool   `json:"enabled"`
	ServerID   string `json:"serverId"`
	LowPct     int    `json:"lowPct"`
	HighPct    int    `json:"highPct"`
	OnURL      string `json:"onUrl,omitempty"`
	OffURL     string `json:"offUrl,omitempty"`
	OnHost     string `json:"onHost,omitempty"`
	OffHost    string `json:"offHost,omitempty"`
	HasOnURL   bool   `json:"hasOnUrl"`
	HasOffURL  bool   `json:"hasOffUrl"`
	LastAction string `json:"lastAction,omitempty"`
	LastAt     int64  `json:"lastAt,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

type storedBatteryGuard struct {
	Enabled    bool   `json:"enabled"`
	ServerID   string `json:"serverId"`
	LowPct     int    `json:"lowPct"`
	HighPct    int    `json:"highPct"`
	OnURLEnc   string `json:"onUrlEnc,omitempty"`
	OffURLEnc  string `json:"offUrlEnc,omitempty"`
	LastAction string `json:"lastAction,omitempty"`
	LastAt     int64  `json:"lastAt,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

func validatePlugURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid webhook URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("webhook URL must use http:// or https://")
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" || host == "localhost" {
		return nil, errors.New("webhook URL cannot target localhost")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast()) {
		return nil, errors.New("webhook URL cannot target loopback or link-local addresses")
	}
	return u, nil
}

func (s *Server) loadStoredBatteryGuard() storedBatteryGuard {
	g := storedBatteryGuard{LowPct: 30, HighPct: 80}
	if raw, err := s.st.GetSetting(settingBatteryGuard); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &g)
	}
	if g.LowPct <= 0 || g.LowPct >= 100 {
		g.LowPct = 30
	}
	if g.HighPct <= g.LowPct || g.HighPct > 100 {
		g.HighPct = 80
	}
	return g
}

func (s *Server) saveStoredBatteryGuard(g storedBatteryGuard) error {
	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return s.st.SetSetting(settingBatteryGuard, string(b))
}

func (s *Server) decryptPlugURL(enc string) string {
	if enc == "" {
		return ""
	}
	b, err := secrets.Decrypt(s.cfg.SessionKey, enc)
	if err != nil {
		return ""
	}
	return string(b)
}

func plugHost(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

func (s *Server) handleGetBatteryGuard(w http.ResponseWriter, r *http.Request) {
	g := s.loadStoredBatteryGuard()
	onURL := s.decryptPlugURL(g.OnURLEnc)
	offURL := s.decryptPlugURL(g.OffURLEnc)
	writeJSON(w, 200, BatteryGuardConfig{
		Enabled:    g.Enabled,
		ServerID:   g.ServerID,
		LowPct:     g.LowPct,
		HighPct:    g.HighPct,
		OnHost:     plugHost(onURL),
		OffHost:    plugHost(offURL),
		HasOnURL:   g.OnURLEnc != "",
		HasOffURL:  g.OffURLEnc != "",
		LastAction: g.LastAction,
		LastAt:     g.LastAt,
		LastError:  g.LastError,
	})
}

func (s *Server) handlePutBatteryGuard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled  bool   `json:"enabled"`
		ServerID string `json:"serverId"`
		LowPct   int    `json:"lowPct"`
		HighPct  int    `json:"highPct"`
		OnURL    string `json:"onUrl"`
		OffURL   string `json:"offUrl"`
		ClearOn  bool   `json:"clearOnUrl"`
		ClearOff bool   `json:"clearOffUrl"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if body.LowPct <= 0 {
		body.LowPct = 30
	}
	if body.HighPct <= 0 {
		body.HighPct = 80
	}
	if body.LowPct < 5 || body.HighPct > 100 || body.LowPct >= body.HighPct {
		apiErr(w, 400, errors.New("lowPct must be 5-99 and strictly less than highPct (<= 100)"))
		return
	}
	g := s.loadStoredBatteryGuard()
	g.Enabled = body.Enabled
	g.ServerID = strings.TrimSpace(body.ServerID)
	g.LowPct = body.LowPct
	g.HighPct = body.HighPct
	if body.ClearOn {
		g.OnURLEnc = ""
	} else if strings.TrimSpace(body.OnURL) != "" {
		if _, err := validatePlugURL(body.OnURL); err != nil {
			apiErr(w, 400, err)
			return
		}
		enc, err := secrets.Encrypt(s.cfg.SessionKey, []byte(strings.TrimSpace(body.OnURL)))
		if err != nil {
			apiErr(w, 500, err)
			return
		}
		g.OnURLEnc = enc
	}
	if body.ClearOff {
		g.OffURLEnc = ""
	} else if strings.TrimSpace(body.OffURL) != "" {
		if _, err := validatePlugURL(body.OffURL); err != nil {
			apiErr(w, 400, err)
			return
		}
		enc, err := secrets.Encrypt(s.cfg.SessionKey, []byte(strings.TrimSpace(body.OffURL)))
		if err != nil {
			apiErr(w, 500, err)
			return
		}
		g.OffURLEnc = enc
	}
	if err := s.saveStoredBatteryGuard(g); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "battery_guard.update", g.ServerID, fmt.Sprintf("enabled=%v %d%%-%d%%", g.Enabled, g.LowPct, g.HighPct))
	s.handleGetBatteryGuard(w, r)
}

func batteryGuardDecision(pct int, g storedBatteryGuard, now int64) string {
	if !g.Enabled || pct < 0 {
		return ""
	}
	// Debounce plug flips to at most once every 2 minutes unless the action changed.
	if pct <= g.LowPct {
		if g.LastAction == "on" && now-g.LastAt < 120 {
			return ""
		}
		return "on"
	}
	if pct >= g.HighPct {
		if g.LastAction == "off" && now-g.LastAt < 120 {
			return ""
		}
		return "off"
	}
	return ""
}

func (s *Server) evaluateBatteryGuard() {
	g := s.loadStoredBatteryGuard()
	if !g.Enabled || g.ServerID == "" {
		return
	}
	if !s.hub.Online(g.ServerID) {
		return
	}
	latest, err := s.st.LatestMetrics(g.ServerID)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	action := batteryGuardDecision(latest.BatteryPct, g, now)
	if action == "" {
		return
	}
	rawURL := s.decryptPlugURL(g.OnURLEnc)
	if action == "off" {
		rawURL = s.decryptPlugURL(g.OffURLEnc)
	}
	if rawURL == "" {
		return
	}
	if _, err := validatePlugURL(rawURL); err != nil {
		g.LastError = err.Error()
		_ = s.saveStoredBatteryGuard(g)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return
	}
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	g.LastAt = now
	g.LastAction = action
	if err != nil {
		g.LastError = err.Error()
	} else {
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			g.LastError = fmt.Sprintf("HTTP %d", resp.StatusCode)
		} else {
			g.LastError = ""
		}
	}
	_ = s.saveStoredBatteryGuard(g)
	_ = s.st.AddEvent("system", "battery_guard."+action, g.ServerID, fmt.Sprintf("battery=%d%% err=%s", latest.BatteryPct, g.LastError))
}
