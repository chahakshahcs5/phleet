package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"phleet/internal/auth"
	"phleet/internal/model"
	"phleet/internal/store"
	"phleet/internal/tunnel"
)

// handleAgentData accepts the yamux-over-WebSocket data connection. The agent
// dials it after the control connection is up.
func (s *Server) handleAgentData(w http.ResponseWriter, r *http.Request) {
	serverID := strings.TrimSpace(r.Header.Get("X-Phleet-Server"))
	if serverID == "" {
		http.Error(w, "missing X-Phleet-Server", http.StatusBadRequest)
		return
	}
	if !s.agentServerAuthed(bearer(r), serverID) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		return
	}
	ws.SetReadLimit(4 << 20)
	conn := tunnel.NewWSConn(ws)
	sess, err := yamux.Server(conn, tunnel.Config())
	if err != nil {
		_ = ws.Close(websocket.StatusInternalError, "yamux")
		return
	}
	s.hub.SetTunnel(serverID, sess)
	s.log.Info("data tunnel connected", "server", serverID)
	go s.serveRelayStreams(serverID, sess)
	<-sess.CloseChan()
	s.hub.ClearTunnel(serverID, sess)
	s.log.Info("data tunnel closed", "server", serverID)
}

// route intercepts requests addressed to a project hostname before they reach
// the panel mux. Everything else (panel, API, agent endpoints) is unchanged.
func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	if s.proxyStorage(w, r) {
		return
	}
	if s.proxyProject(w, r) {
		return
	}
	// Panel and agent routes get the security headers and the cross-site
	// guard. Proxied user apps deliberately do not inherit the panel's CSP or
	// frame policy.
	s.panel.ServeHTTP(w, r)
}

// storageMaxBody keeps an S3 request under Cloudflare's 100 MB per-request
// cap while still streaming it straight to the phone. -storage-max-mb raises
// it for direct/LAN access.
const defaultStorageMaxBody = 96 << 20

func (s *Server) storageLimit() int64 {
	if s.cfg.StorageMaxBody > 0 {
		return s.cfg.StorageMaxBody
	}
	return defaultStorageMaxBody
}

func writeS3Error(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/xml")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message><RequestId>phleet</RequestId></Error>`, code, message)
}

func (s *Server) stripPanelTokens(r *http.Request) {
	tok := bearer(r)
	if tok == "" {
		return
	}
	strip := secureEq(tok, s.cfg.AdminToken) || secureEq(tok, s.cfg.AgentToken)
	if !strip {
		if _, err := s.st.GetAPITokenByHash(tokenHash(tok)); err == nil {
			strip = true
		}
	}
	if !strip {
		if servers, err := s.st.ListServers(); err == nil {
			h := tokenHash(tok)
			for _, srv := range servers {
				if sh, err := s.st.GetServerDeviceHash(srv.ID); err == nil && sh != "" && secureEq(h, sh) {
					strip = true
					break
				}
			}
		}
	}
	if strip {
		r.Header.Del("Authorization")
		r.Header.Del("X-Phleet-Token")
	}
}

// proxyStorage routes object-storage hostnames to an S3 placement. S3 is
// HTTP, so it uses the same tunnel and wildcard DNS as projects.
func (s *Server) proxyStorage(w http.ResponseWriter, r *http.Request) bool {
	host := normalizeHost(r.Host)
	if host == "" || host == "localhost" || isPrivateHost(host) {
		return false
	}
	addon, err := s.st.GetAddonByHostname(host)
	if err != nil || addon.Hostname == "" {
		return false
	}
	if !addon.Service && addon.Kind != "objectstore" {
		return false
	}
	if addon.Service {
		return s.proxyServiceAddon(w, r, addon)
	}
	if (r.Method == http.MethodPut || r.Method == http.MethodPost || r.Method == http.MethodPatch) && s.addonWriteBlocked(addon) {
		writeS3Error(w, http.StatusInsufficientStorage, "QuotaExceeded", "storage addon exceeded its enforced quota")
		return true
	}
	limit := s.storageLimit()
	if r.ContentLength > limit {
		writeS3Error(w, http.StatusRequestEntityTooLarge, "EntityTooLarge",
			fmt.Sprintf("a single request is limited to %d MB; use a multipart upload", limit>>20))
		return true
	}
	placements, err := s.st.ListAddonPlacements(addon.ID)
	if err != nil {
		writeS3Error(w, http.StatusBadGateway, "ServiceUnavailable", "no placement for this bucket")
		return true
	}
	target := ""
	for _, pl := range placements {
		if pl.Desired == "stopped" {
			continue
		}
		if (pl.Role == "primary" || pl.Role == "") && s.hub.Online(pl.ServerID) {
			if srv, err := s.st.GetServer(pl.ServerID); err == nil && srv.Drain {
				continue
			}
			target = pl.ServerID
			break
		}
	}
	if target == "" {
		writeS3Error(w, http.StatusBadGateway, "ServiceUnavailable", "object storage is not reachable")
		return true
	}
	sess, ok := s.hub.Tunnel(target)
	if !ok {
		writeS3Error(w, http.StatusBadGateway, "ServiceUnavailable", "storage tunnel is not connected")
		return true
	}
	s.stripPanelTokens(r)
	if err := tunnel.ProxyHTTPOpts(w, r, sess, addon.Port, "phleet_session", tunnel.ProxyOptions{
		MaxBody: limit, Stream: true,
	}); err != nil {
		s.log.Warn("storage proxy failed", "addon", addon.Slug, "server", target, "err", err)
	}
	return true
}

// proxyServiceAddon routes a self-hosted service hostname to its pinned phone.
// Services are single-process apps, so unlike projects there is no replica
// selection: use the primary placement and proxy through its data tunnel.
func (s *Server) proxyServiceAddon(w http.ResponseWriter, r *http.Request, addon model.Addon) bool {
	placements, err := s.st.ListAddonPlacements(addon.ID)
	if err != nil || len(placements) == 0 {
		http.Error(w, "service is not provisioned", http.StatusBadGateway)
		return true
	}
	target := ""
	for _, pl := range placements {
		if pl.Desired == "stopped" {
			continue
		}
		if pl.Role != "primary" && pl.Role != "" {
			continue
		}
		if !s.hub.Online(pl.ServerID) {
			continue
		}
		if srv, err := s.st.GetServer(pl.ServerID); err == nil && srv.Drain {
			continue
		}
		target = pl.ServerID
		break
	}
	if target == "" {
		http.Error(w, "service phone is offline", http.StatusBadGateway)
		return true
	}
	sess, ok := s.hub.Tunnel(target)
	if !ok {
		http.Error(w, "service tunnel is not connected", http.StatusBadGateway)
		return true
	}
	s.stripPanelTokens(r)
	if err := tunnel.ProxyHTTP(w, r, sess, addon.Port, "phleet_session"); err != nil {
		s.log.Warn("service proxy failed", "service", addon.Slug, "server", target, "err", err)
	}
	return true
}

func normalizeHost(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	return strings.Trim(h, "[]")
}

func (s *Server) proxyProject(w http.ResponseWriter, r *http.Request) bool {
	host := normalizeHost(r.Host)
	if host == "" || host == "localhost" || isPrivateHost(host) {
		return false
	}
	if s.isPanelHost(host) {
		return false
	}
	project, err := s.st.GetProjectByHostname(host)
	if err != nil {
		if err != store.ErrNotFound {
			s.log.Warn("project lookup", "host", host, "err", err)
		}
		return false
	}
	if !s.checkProjectEdgePolicy(w, r, project) {
		return true
	}
	if project.BasicAuthUser != "" && project.BasicAuthHash != "" {
		user, pass, ok := r.BasicAuth()
		if !ok || !secureEq(user, project.BasicAuthUser) || !auth.VerifyPassword(pass, project.BasicAuthHash) {
			s.recordRequest(project.ID, "", r, http.StatusUnauthorized, 0, time.Now())
			w.Header().Set("WWW-Authenticate", `Basic realm="phleet"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return true
		}
	}
	placements, err := s.st.ListProjectPlacements(project.ID)
	if err != nil || len(placements) == 0 {
		s.recordRequest(project.ID, "", r, http.StatusBadGateway, 0, time.Now())
		http.Error(w, "no placement for this app", http.StatusBadGateway)
		return true
	}
	started := time.Now()

	type candidate struct {
		port int
		srv  string
	}
	healthy := []candidate{}
	fallback := []candidate{}
	for _, pl := range placements {
		if pl.Desired == "stopped" || pl.Port <= 0 {
			continue
		}
		if srv, err := s.st.GetServer(pl.ServerID); err == nil && srv.Drain {
			continue
		}
		c := candidate{port: pl.Port, srv: pl.ServerID}
		if pl.Status == "running" {
			healthy = append(healthy, c)
		} else {
			fallback = append(fallback, c)
		}
	}
	candidates := append(healthy, fallback...)
	if len(candidates) == 0 {
		s.recordRequest(project.ID, "", r, http.StatusBadGateway, 0, started)
		http.Error(w, "no healthy replica is reachable", http.StatusBadGateway)
		return true
	}

	s.stripPanelTokens(r)
	start := s.nextReplica(project.ID, len(candidates))
	for i := 0; i < len(candidates); i++ {
		c := candidates[(start+i)%len(candidates)]
		sess, ok := s.hub.Tunnel(c.srv)
		if !ok {
			continue
		}
		upgrade := websocketUpgrade(r)
		out := w
		var rec *responseRecorder
		if !upgrade {
			rec = &responseRecorder{ResponseWriter: w}
			out = rec
		}
		attemptStarted := time.Now()
		err := tunnel.ProxyHTTP(out, r, sess, c.port, "phleet_session")
		if err != nil {
			s.log.Warn("proxy failed", "project", project.Slug, "server", c.srv, "err", err)
			// Fail over to the next replica if nothing was written yet.
			if !upgrade && (rec == nil || !rec.wroteHeader) && i+1 < len(candidates) {
				continue
			}
		}
		if !upgrade {
			status, n := 0, int64(0)
			if rec != nil {
				status, n = rec.status, rec.bytes
			}
			s.recordRequest(project.ID, c.srv, r, status, n, attemptStarted)
		}
		return true
	}
	s.recordRequest(project.ID, "", r, http.StatusBadGateway, 0, started)
	http.Error(w, "replica tunnels are not connected", http.StatusBadGateway)
	return true
}

func (s *Server) nextReplica(projectID string, n int) int {
	if n <= 0 {
		return 0
	}
	s.rrMu.Lock()
	defer s.rrMu.Unlock()
	i := s.rr[projectID]
	s.rr[projectID] = (i + 1) % n
	return i % n
}
