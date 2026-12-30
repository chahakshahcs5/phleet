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

func addonPublicProto(a model.Addon) string {
	switch strings.ToLower(strings.TrimSpace(a.PublicProto)) {
	case "udp":
		return "udp"
	case "both":
		return "both"
	default:
		return "tcp"
	}
}

func addonTargetPort(a model.Addon) int {
	if a.PublicTargetPort > 0 {
		return a.PublicTargetPort
	}
	return a.Port
}

func addonProtocols(proto string) []string {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "udp":
		return []string{"udp"}
	case "both":
		return []string{"tcp", "udp"}
	default:
		return []string{"tcp"}
	}
}

// leaseTunnelProtocols leases tcp, udp, or both on the same public port from
// tunnel-gate. If leasing the second protocol fails, the first is rolled back.
func (s *Server) leaseTunnelProtocols(proto string, wantPort int) (int, error) {
	protos := addonProtocols(proto)
	leased := 0
	var done []string
	for i, pr := range protos {
		reqPort := wantPort
		if i > 0 && reqPort == 0 {
			reqPort = leased
		}
		p, err := s.leaseTunnelPort(pr, reqPort)
		if err != nil {
			for _, prev := range done {
				s.releaseTunnelPort(prev, leased)
			}
			return 0, err
		}
		leased = p
		done = append(done, pr)
	}
	return leased, nil
}

func (s *Server) releaseTunnelProtocols(proto string, port int) {
	if port <= 0 {
		return
	}
	for _, pr := range addonProtocols(proto) {
		s.releaseTunnelPort(pr, port)
	}
}

func (s *Server) otherAddonHoldsPort(excludeID, proto string, port int, wantBindIP string) bool {
	if port <= 0 {
		return false
	}
	addons, err := s.st.ListAddons()
	if err != nil {
		return false
	}
	wantIPs, _ := parseAddonBindIPs(wantBindIP)
	for _, other := range addons {
		if other.ID == excludeID || !other.PublicExposed || addonPublicPort(other) != port {
			continue
		}
		hasProto := false
		for _, p := range addonProtocols(addonPublicProto(other)) {
			if p == proto {
				hasProto = true
				break
			}
		}
		if !hasProto {
			continue
		}
		if wantBindIP == "" {
			return true
		}
		otherIPs, _ := parseAddonBindIPs(other.PublicBindIP)
		// Only allow sharing if BOTH sides explicitly specify non-overlapping bind IPs.
		if len(otherIPs) > 0 && otherIPs[0] != "" && len(wantIPs) > 0 && wantIPs[0] != "" {
			conflict := false
			for _, a := range wantIPs {
				for _, b := range otherIPs {
					if a == b {
						conflict = true
						break
					}
				}
			}
			if !conflict {
				return true
			}
		}
	}
	if exposures, err := s.st.ListAllAddonExposures(); err == nil {
		for _, e := range exposures {
			if e.Kind != "port" || !e.Enabled || e.AddonID == excludeID || e.PublicPort != port {
				continue
			}
			hasProto := false
			for _, p := range addonProtocols(e.Protocol) {
				if p == proto {
					hasProto = true
					break
				}
			}
			if !hasProto {
				continue
			}
			if wantBindIP == "" {
				return true
			}
			otherIPs, _ := parseAddonBindIPs(e.BindIP)
			if len(otherIPs) > 0 && otherIPs[0] != "" && len(wantIPs) > 0 && wantIPs[0] != "" {
				conflict := false
				for _, a := range wantIPs {
					for _, b := range otherIPs {
						if a == b {
							conflict = true
							break
						}
					}
				}
				if !conflict {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) ensureAddonTunnelProtocols(addonID, proto string, wantPort int, bindIP string) (int, error) {
	if wantPort > 0 {
		protos := addonProtocols(proto)
		var newlyLeased []string
		for _, pr := range protos {
			if s.otherAddonHoldsPort(addonID, pr, wantPort, bindIP) {
				continue
			}
			if _, err := s.leaseTunnelPort(pr, wantPort); err != nil {
				for _, prev := range newlyLeased {
					s.releaseTunnelPort(prev, wantPort)
				}
				return 0, err
			}
			newlyLeased = append(newlyLeased, pr)
		}
		return wantPort, nil
	}
	return s.leaseTunnelProtocols(proto, wantPort)
}

func (s *Server) releaseUnusedAddonPort(addonID, proto string, port int) {
	if port <= 0 {
		return
	}
	for _, pr := range addonProtocols(proto) {
		if !s.otherAddonHoldsPort(addonID, pr, port, "") {
			s.releaseTunnelPort(pr, port)
		}
	}
}

func (s *Server) inUseBindIPsForPort(excludeID, proto string, port int) ([]string, bool) {
	addons, err := s.st.ListAddons()
	if err != nil {
		return nil, false
	}
	wantProtos := map[string]bool{}
	for _, p := range addonProtocols(proto) {
		wantProtos[p] = true
	}
	var used []string
	seen := map[string]bool{}
	anyOther := false
	for _, other := range addons {
		if other.ID == excludeID || !other.PublicExposed || addonPublicPort(other) != port {
			continue
		}
		overlap := false
		for _, p := range addonProtocols(addonPublicProto(other)) {
			if wantProtos[p] {
				overlap = true
				break
			}
		}
		if !overlap {
			continue
		}
		anyOther = true
		ips, _ := parseAddonBindIPs(other.PublicBindIP)
		for _, ip := range ips {
			if ip != "" && !seen[ip] {
				seen[ip] = true
				used = append(used, ip)
			}
		}
	}
	if exposures, err := s.st.ListAllAddonExposures(); err == nil {
		for _, e := range exposures {
			if e.Kind != "port" || !e.Enabled || e.AddonID == excludeID || e.PublicPort != port {
				continue
			}
			overlap := false
			for _, p := range addonProtocols(e.Protocol) {
				if wantProtos[p] {
					overlap = true
					break
				}
			}
			if !overlap {
				continue
			}
			anyOther = true
			ips, _ := parseAddonBindIPs(e.BindIP)
			for _, ip := range ips {
				if ip != "" && !seen[ip] {
					seen[ip] = true
					used = append(used, ip)
				}
			}
		}
	}
	return used, anyOther
}

// requestTunnelBindIP asks tunnel-gate for a free global IPv6 address to bind
// a shared port automatically (provisioning a new secondary IPv6 if configured).
func (s *Server) requestTunnelBindIP(proto string, port int, inUse []string) (string, error) {
	creds, ok := s.loadTunnelGateCreds()
	if !ok {
		return "", fmt.Errorf("tunnel-gate credentials not configured")
	}
	body, _ := json.Marshal(map[string]any{
		"protocol":     proto,
		"port":         port,
		"inUseBindIps": inUse,
	})
	req, err := http.NewRequest(http.MethodPost, creds.BaseURL+"/api/me/bind-ip", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tunnel-App", creds.AppID)
	req.Header.Set("Authorization", "Bearer "+creds.Secret)

	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("tunnel-gate bind-ip: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		var er struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &er)
		if er.Error != "" {
			return "", fmt.Errorf("tunnel-gate bind-ip: %s", er.Error)
		}
		return "", fmt.Errorf("tunnel-gate bind-ip HTTP %d", resp.StatusCode)
	}
	var out struct {
		BindIP string `json:"bindIP"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.BindIP == "" {
		return "", fmt.Errorf("tunnel-gate returned empty bindIP")
	}
	return out.BindIP, nil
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
