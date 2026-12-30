package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"phleet/internal/edge"
	"phleet/internal/engines"
)

// Edge state is reloaded by the control plane when edge.json or cloudflare.json
// changes, so switching edge configuration takes effect without restarting
// phleetd.
type edgeState struct {
	mu          sync.RWMutex
	mode        string
	publicURL   string
	fleetHost   string
	baseDomain  string
	trustCFIP   bool
	ownerPrefix bool
}

func (s *Server) SetEdge(publicURL, fleetHost string) {
	baseDomain := ""
	if fleetHost != "" && strings.HasPrefix(strings.ToLower(fleetHost), "fleet.") {
		baseDomain = fleetHost[len("fleet."):]
	}
	s.SetEdgeConfig(publicURL, fleetHost, baseDomain)
}

func (s *Server) SetEdgeConfig(publicURL, fleetHost, baseDomain string) {
	s.SetEdgeFull(edge.ModeCloudflare, publicURL, fleetHost, baseDomain, true, false)
}

func (s *Server) SetEdgeFull(mode, publicURL, fleetHost, baseDomain string, trustCFIP, ownerPrefix bool) {
	s.edge.mu.Lock()
	if m := edge.NormalizeMode(mode); m != "" {
		s.edge.mode = m
	} else {
		s.edge.mode = edge.ModeCloudflare
	}
	s.edge.publicURL = strings.TrimSpace(publicURL)
	s.edge.fleetHost = normalizeHost(fleetHost)
	s.edge.baseDomain = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(baseDomain, ".")))
	s.edge.trustCFIP = trustCFIP
	s.edge.ownerPrefix = ownerPrefix
	s.edge.mu.Unlock()
}

func (s *Server) EdgeMode() string {
	s.edge.mu.RLock()
	defer s.edge.mu.RUnlock()
	if s.edge.mode == "" {
		return edge.ModeCloudflare
	}
	return s.edge.mode
}

func (s *Server) TrustCFIP() bool {
	s.edge.mu.RLock()
	defer s.edge.mu.RUnlock()
	return s.edge.trustCFIP
}

func (s *Server) OwnerPrefix() bool {
	s.edge.mu.RLock()
	defer s.edge.mu.RUnlock()
	return s.edge.ownerPrefix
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
	pubTCP := s.cfg.ResolvedPublicTCPPorts()
	pubUDP := s.cfg.ResolvedPublicUDPPorts()
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":           s.EdgeMode(),
		"publicUrl":      publicURL,
		"panelHost":      panelHost,
		"baseDomain":     s.BaseDomain(),
		"trustCfIp":      s.TrustCFIP(),
		"ownerPrefix":    s.OwnerPrefix(),
		"appPorts":       fmt.Sprintf("%d-%d", appPorts.Start, appPorts.End),
		"bridgePorts":    fmt.Sprintf("%d-%d", bridgePorts.Start, bridgePorts.End),
		"relayPorts":     fmt.Sprintf("%d-%d", relayPorts.Start, relayPorts.End),
		"publicTcpPorts": fmt.Sprintf("%d-%d", pubTCP.Start, pubTCP.End),
		"publicUdpPorts": fmt.Sprintf("%d-%d", pubUDP.Start, pubUDP.End),
		"addr":           s.cfg.Addr,
	})
}

// handleTLSAsk answers Caddy's on-demand TLS `ask` check on loopback. It only
// allows direct loopback callers (no forwarded headers) and approves only the
// panel host or a registered project/custom/addon hostname.
func (s *Server) handleTLSAsk(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRemote(r.RemoteAddr) || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("CF-Connecting-IP") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	host := normalizeHost(r.URL.Query().Get("domain"))
	if host == "" || host == "localhost" || isPrivateHost(host) {
		http.Error(w, "denied", http.StatusNotFound)
		return
	}
	if s.isPanelHost(host) || s.httpHostnameRegistered(host) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		return
	}
	http.Error(w, "denied", http.StatusNotFound)
}

func (s *Server) httpHostnameRegistered(host string) bool {
	if _, err := s.st.GetProjectByHostname(host); err == nil {
		return true
	}
	if a, err := s.st.GetAddonByHostname(host); err == nil && (a.Service || a.Kind == "objectstore") {
		if a.Service {
			if eng, ok := engines.Get(a.Engine); ok && !eng.Ingress {
				return false
			}
		}
		return true
	}
	return false
}

func isLoopbackRemote(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]"))
	return ip != nil && ip.IsLoopback()
}

var reservedHostLabels = map[string]bool{
	"panel": true,
	"fleet": true,
	"edge":  true,
	"relay": true,
	"www":   true,
	"api":   true,
	"mail":  true,
}

// requestOwner returns the DNS-safe owner label for the authenticated caller.
// User accounts use their username; legacy admin_token / unowned API tokens
// resolve to "admin", matching handleMe.
func (s *Server) requestOwner(r *http.Request) string {
	if u, ok := s.currentUser(r); ok && strings.TrimSpace(u.Username) != "" {
		return sanitizeHostLabel(u.Username, "admin")
	}
	return "admin"
}

func sanitizeHostLabel(raw, fallback string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return fallback
	}
	return out
}

// formatResourceHost builds a single-level DNS label (<= 63 chars) suitable
// for wildcard TLS (*.example.com). When useOwner is true it yields
// "<prefix><owner>-<name>.<suffix>" (truncating name first so prefix, owner
// and any collision suffix always fit).
func formatResourceHost(prefix, owner, name, suffix string, useOwner bool, collision int) string {
	pfx := strings.ToLower(strings.TrimSpace(prefix))
	n := sanitizeHostLabel(name, "app")
	head := pfx
	if useOwner {
		o := sanitizeHostLabel(owner, "admin")
		if len(o) > 20 {
			o = strings.Trim(o[:20], "-")
		}
		if o != "" {
			head = pfx + o + "-"
		}
	}
	col := ""
	if collision > 1 {
		col = fmt.Sprintf("-%d", collision)
	}
	maxName := 63 - len(head) - len(col)
	if maxName < 1 {
		maxName = 1
	}
	if len(n) > maxName {
		n = strings.Trim(n[:maxName], "-")
		if n == "" {
			n = "x"
		}
	}
	label := strings.Trim(head+n+col, "-")
	if len(label) > 63 {
		label = strings.Trim(label[:63], "-")
	}
	return label + "." + suffix
}

func (s *Server) uniqueResourceHost(prefix, owner, name string, useOwner bool) (string, error) {
	suffix := s.appSuffix()
	_, panelHost := s.Edge()
	for i := 1; i <= 50; i++ {
		host := formatResourceHost(prefix, owner, name, suffix, useOwner, i)
		label := host
		if dot := strings.IndexByte(host, '.'); dot >= 0 {
			label = host[:dot]
		}
		if reservedHostLabels[label] && !strings.EqualFold(host, panelHost) {
			continue
		}
		if s.isPanelHost(host) || s.hostnameTaken(host) {
			continue
		}
		return host, nil
	}
	return "", fmt.Errorf("could not find a free hostname for %s", name)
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
