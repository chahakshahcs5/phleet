package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"phleet/internal/edge"
	"phleet/internal/model"
)

type tunnelGateCreds struct {
	BaseURL string
	AppID   string
	Secret  string
}

func (s *Server) loadTunnelGateCreds() (tunnelGateCreds, bool) {
	if s == nil || s.cfg == nil || s.cfg.DataDir == "" {
		return tunnelGateCreds{}, false
	}
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, tunnelClientFile))
	if err != nil {
		return tunnelGateCreds{}, false
	}
	var cfg struct {
		Server string `json:"server"`
		AppID  string `json:"appId"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return tunnelGateCreds{}, false
	}
	if cfg.Server == "" || cfg.AppID == "" || cfg.Secret == "" {
		return tunnelGateCreds{}, false
	}
	u, err := url.Parse(cfg.Server)
	if err != nil {
		return tunnelGateCreds{}, false
	}
	switch u.Scheme {
	case "wss":
		u.Scheme = "https"
	case "ws":
		u.Scheme = "http"
	}
	u.Path = strings.TrimSuffix(u.Path, "/connect")
	u.RawQuery = ""
	return tunnelGateCreds{
		BaseURL: strings.TrimRight(u.String(), "/"),
		AppID:   cfg.AppID,
		Secret:  cfg.Secret,
	}, true
}

func addonPublicPort(a model.Addon) int {
	if a.PublicPort > 0 {
		return a.PublicPort
	}
	return a.BridgePort
}

func (s *Server) lookupPinnedPort(proto string, keys ...string) int {
	if s == nil || s.cfg == nil || s.cfg.DataDir == "" {
		return 0
	}
	ec, err := edge.LoadConfig(filepath.Join(s.cfg.DataDir, "edge.json"))
	if err != nil || len(ec.PinnedPorts) == 0 {
		return 0
	}
	wantProto := strings.ToLower(strings.TrimSpace(proto))
	for _, k := range keys {
		kk := strings.ToLower(strings.TrimSpace(k))
		if kk == "" {
			continue
		}
		for name, pp := range ec.PinnedPorts {
			if strings.ToLower(strings.TrimSpace(name)) == kk && pp.Port > 0 {
				ppProto := strings.ToLower(strings.TrimSpace(pp.Protocol))
				if ppProto == "" || ppProto == wantProto {
					return pp.Port
				}
			}
		}
	}
	return 0
}

// leaseTunnelPort calls tunnel-gate's app-scoped POST /api/me/ports endpoint
// (never the global admin token). When pinnedPort == 0, tunnel-gate auto-assigns
// a random non-standardized port from the shared firewall pool.
func (s *Server) leaseTunnelPort(proto string, pinnedPort int) (int, error) {
	creds, ok := s.loadTunnelGateCreds()
	if !ok {
		return 0, nil
	}
	payload := map[string]any{"protocol": proto}
	if pinnedPort > 0 {
		payload["port"] = pinnedPort
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, creds.BaseURL+"/api/me/ports", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tunnel-App", creds.AppID)
	req.Header.Set("Authorization", "Bearer "+creds.Secret)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("tunnel-gate port lease failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("tunnel-gate port lease HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Port int `json:"port"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Port <= 0 {
		return 0, fmt.Errorf("tunnel-gate returned invalid port response: %s", strings.TrimSpace(string(raw)))
	}
	return out.Port, nil
}

// releaseTunnelPort returns a leased port back to tunnel-gate's shared pool.
func (s *Server) releaseTunnelPort(proto string, port int) {
	if port <= 0 {
		return
	}
	creds, ok := s.loadTunnelGateCreds()
	if !ok {
		return
	}
	endpoint := fmt.Sprintf("%s/api/me/ports/%s/%d", creds.BaseURL, proto, port)
	req, err := http.NewRequest(http.MethodDelete, endpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("X-Tunnel-App", creds.AppID)
	req.Header.Set("Authorization", "Bearer "+creds.Secret)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		s.log.Warn("tunnel-gate port release failed", "proto", proto, "port", port, "err", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		s.log.Warn("tunnel-gate port release rejected", "proto", proto, "port", port, "status", resp.StatusCode, "body", strings.TrimSpace(string(raw)))
	}
}
