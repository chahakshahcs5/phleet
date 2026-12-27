package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Edge state is reloaded by the control plane when cloudflare.json changes, so
// `phleet setup-cloudflare` takes effect without restarting phleetd.
type edgeState struct {
	mu         sync.RWMutex
	publicURL  string
	fleetHost  string
	baseDomain string
}

func (s *Server) SetEdge(publicURL, fleetHost string) {
	baseDomain := ""
	if fleetHost != "" && strings.HasPrefix(strings.ToLower(fleetHost), "fleet.") {
		baseDomain = fleetHost[len("fleet."):]
	}
	s.SetEdgeConfig(publicURL, fleetHost, baseDomain)
}

func (s *Server) SetEdgeConfig(publicURL, fleetHost, baseDomain string) {
	s.edge.mu.Lock()
	s.edge.publicURL = strings.TrimSpace(publicURL)
	s.edge.fleetHost = normalizeHost(fleetHost)
	s.edge.baseDomain = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(baseDomain, ".")))
	s.edge.mu.Unlock()
}

func (s *Server) Edge() (publicURL, fleetHost string) {
	s.edge.mu.RLock()
	defer s.edge.mu.RUnlock()
	return s.edge.publicURL, s.edge.fleetHost
}

func (s *Server) BaseDomain() string {
	s.edge.mu.RLock()
	defer s.edge.mu.RUnlock()
	return s.edge.baseDomain
}

func (s *Server) isPanelHost(host string) bool {
	if host == "" {
		return false
	}
	publicURL, fleetHost := s.Edge()
	if fleetHost != "" && strings.EqualFold(host, fleetHost) {
		return true
	}
	return publicURL != "" && hostMatchesURL(publicURL, host)
}

func (s *Server) handleEdgeStatus(w http.ResponseWriter, r *http.Request) {
	publicURL, panelHost := s.Edge()
	appPorts := s.cfg.ResolvedAppPorts()
	bridgePorts := s.cfg.ResolvedBridgePorts()
	relayPorts := s.cfg.ResolvedRelayPorts()
	writeJSON(w, http.StatusOK, map[string]any{
		"publicUrl":   publicURL,
		"panelHost":   panelHost,
		"baseDomain":  s.BaseDomain(),
		"appPorts":    fmt.Sprintf("%d-%d", appPorts.Start, appPorts.End),
		"bridgePorts": fmt.Sprintf("%d-%d", bridgePorts.Start, bridgePorts.End),
		"relayPorts":  fmt.Sprintf("%d-%d", relayPorts.Start, relayPorts.End),
		"addr":        s.cfg.Addr,
	})
}

// hostGuard keeps unknown public subdomains from serving the panel. Loopback
// and private-network addresses are always allowed so LAN access keeps working.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		publicURL, fleetHost := s.Edge()
		if fleetHost == "" && publicURL == "" {
			next.ServeHTTP(w, r)
			return
		}
		host := normalizeHost(r.Host)
		if host == "localhost" || isPrivateHost(host) || s.isPanelHost(host) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, "no app is routed to %s\n", host)
	})
}

func hostMatchesURL(rawURL, host string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil && u.Host != "" && strings.EqualFold(normalizeHost(u.Host), host)
}

func isPrivateHost(host string) bool {
	if host == "" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}
