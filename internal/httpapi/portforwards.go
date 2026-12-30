package httpapi

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/yamux"

	"phleet/internal/model"
	"phleet/internal/tunnel"
)

const udpPeerIdleTimeout = 60 * time.Second

// portForwardManager binds public TCP and UDP ports on the control-plane host
// (from -public-tcp-ports / -public-udp-ports) and streams traffic over the
// outbound agent tunnel to a project's allocated app port.
type portForwardManager struct {
	s *Server

	mu        sync.Mutex
	listeners map[string]*forwardListener
}

type forwardListener struct {
	forwardID  string
	protocol   string
	publicPort int
	targetPort int
	allowlist  string
	ln         net.Listener
	pc         *net.UDPConn
	done       chan struct{}
}

type udpForwardPeer struct {
	stream   *yamux.Stream
	lastSeen time.Time
}

func newPortForwardManager(s *Server) *portForwardManager {
	return &portForwardManager{s: s, listeners: map[string]*forwardListener{}}
}

func (m *portForwardManager) syncAll() {
	list, err := m.s.st.ListAllPortForwards()
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, pf := range list {
		if !pf.Enabled || (pf.Protocol != "tcp" && pf.Protocol != "udp") || pf.PublicPort <= 0 {
			continue
		}
		seen[pf.ID] = true
		if err := m.start(pf); err != nil {
			m.s.log.Warn("port forward listen failed", "forward", pf.ID, "proto", pf.Protocol, "port", pf.PublicPort, "err", err)
		}
	}
	m.mu.Lock()
	stale := make([]string, 0)
	for id := range m.listeners {
		if !seen[id] {
			stale = append(stale, id)
		}
	}
	m.mu.Unlock()
	for _, id := range stale {
		m.stop(id)
	}
	m.s.syncTunnelClient()
}

func (m *portForwardManager) start(pf model.PortForward) error {
	if !pf.Enabled || (pf.Protocol != "tcp" && pf.Protocol != "udp") || pf.PublicPort <= 0 {
		m.stop(pf.ID)
		return nil
	}
	m.mu.Lock()
	if cur, ok := m.listeners[pf.ID]; ok {
		if cur.protocol == pf.Protocol && cur.publicPort == pf.PublicPort && cur.targetPort == pf.TargetPort && cur.allowlist == pf.IPAllowlist {
			m.mu.Unlock()
			return nil
		}
		delete(m.listeners, pf.ID)
		m.mu.Unlock()
		closeForwardListener(cur)
		m.mu.Lock()
	}
	if pf.Protocol == "udp" {
		pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: pf.PublicPort})
		if err != nil {
			m.mu.Unlock()
			return fmt.Errorf("forward udp listen :%d: %w", pf.PublicPort, err)
		}
		l := &forwardListener{
			forwardID:  pf.ID,
			protocol:   "udp",
			publicPort: pf.PublicPort,
			targetPort: pf.TargetPort,
			allowlist:  pf.IPAllowlist,
			pc:         pc,
			done:       make(chan struct{}),
		}
		m.listeners[pf.ID] = l
		m.mu.Unlock()
		m.s.log.Info("project udp forward listening", "forward", pf.ID, "project", pf.ProjectID, "port", pf.PublicPort)
		go m.serveUDP(l)
		return nil
	}
	addr := fmt.Sprintf("0.0.0.0:%d", pf.PublicPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("forward listen %s: %w", addr, err)
	}
	l := &forwardListener{
		forwardID:  pf.ID,
		protocol:   "tcp",
		publicPort: pf.PublicPort,
		targetPort: pf.TargetPort,
		allowlist:  pf.IPAllowlist,
		ln:         ln,
		done:       make(chan struct{}),
	}
	m.listeners[pf.ID] = l
	m.mu.Unlock()
	m.s.log.Info("project tcp forward listening", "forward", pf.ID, "project", pf.ProjectID, "port", pf.PublicPort)
	go m.accept(l)
	return nil
}

func closeForwardListener(l *forwardListener) {
	if l == nil {
		return
	}
	if l.ln != nil {
		_ = l.ln.Close()
	}
	if l.pc != nil {
		_ = l.pc.Close()
	}
	select {
	case <-l.done:
	default:
		close(l.done)
	}
}

func (m *portForwardManager) stop(id string) {
	m.mu.Lock()
	l := m.listeners[id]
	delete(m.listeners, id)
	m.mu.Unlock()
	closeForwardListener(l)
}

func (m *portForwardManager) stopAll() {
	m.mu.Lock()
	all := make([]*forwardListener, 0, len(m.listeners))
	for id, l := range m.listeners {
		all = append(all, l)
		delete(m.listeners, id)
	}
	m.mu.Unlock()
	for _, l := range all {
		closeForwardListener(l)
	}
}

func (m *portForwardManager) accept(l *forwardListener) {
	for {
		conn, err := l.ln.Accept()
		if err != nil {
			select {
			case <-l.done:
				return
			default:
			}
			m.s.log.Warn("port forward accept", "forward", l.forwardID, "err", err)
			return
		}
		go m.s.servePortForwardConn(l.forwardID, conn)
	}
}

func (m *portForwardManager) serveUDP(l *forwardListener) {
	var (
		mu    sync.Mutex
		peers = map[string]*udpForwardPeer{}
	)
	defer func() {
		mu.Lock()
		for k, p := range peers {
			_ = p.stream.Close()
			delete(peers, k)
		}
		mu.Unlock()
	}()

	stopSweep := make(chan struct{})
	defer close(stopSweep)
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stopSweep:
				return
			case <-l.done:
				return
			case <-t.C:
				cutoff := time.Now().Add(-udpPeerIdleTimeout)
				mu.Lock()
				for k, p := range peers {
					if p.lastSeen.Before(cutoff) {
						_ = p.stream.Close()
						delete(peers, k)
					}
				}
				mu.Unlock()
			}
		}
	}()

	buf := make([]byte, 65535)
	for {
		n, peerAddr, err := l.pc.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-l.done:
				return
			default:
			}
			m.s.log.Warn("port forward udp read", "forward", l.forwardID, "err", err)
			return
		}
		pf, err := m.s.st.GetPortForward(l.forwardID)
		if err != nil || !pf.Enabled {
			continue
		}
		if pf.IPAllowlist != "" && !ipAllowed(peerAddr.IP.String(), pf.IPAllowlist) {
			continue
		}
		key := peerAddr.String()
		mu.Lock()
		peer := peers[key]
		if peer != nil {
			peer.lastSeen = time.Now()
		}
		mu.Unlock()

		if peer == nil {
			sess, port, ok := m.s.resolvePortForwardTarget(pf)
			if !ok {
				continue
			}
			stream, err := tunnel.ProxyUDP(sess, port)
			if err != nil {
				m.s.log.Debug("udp forward dial failed", "forward", pf.ID, "err", err)
				continue
			}
			peer = &udpForwardPeer{stream: stream, lastSeen: time.Now()}
			mu.Lock()
			if existing := peers[key]; existing != nil {
				_ = stream.Close()
				peer = existing
				peer.lastSeen = time.Now()
				mu.Unlock()
			} else {
				peers[key] = peer
				mu.Unlock()
				go func(k string, addr *net.UDPAddr, p *udpForwardPeer) {
					defer func() {
						_ = p.stream.Close()
						mu.Lock()
						if peers[k] == p {
							delete(peers, k)
						}
						mu.Unlock()
					}()
					rbuf := make([]byte, 65535)
					for {
						_ = p.stream.SetReadDeadline(time.Now().Add(udpPeerIdleTimeout))
						rn, rerr := tunnel.ReadPacket(p.stream, rbuf)
						if rerr != nil {
							return
						}
						mu.Lock()
						p.lastSeen = time.Now()
						mu.Unlock()
						if _, werr := l.pc.WriteToUDP(rbuf[:rn], addr); werr != nil {
							return
						}
					}
				}(key, peerAddr, peer)
			}
		}
		_ = peer.stream.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := tunnel.WritePacket(peer.stream, buf[:n]); err != nil {
			_ = peer.stream.Close()
			mu.Lock()
			if peers[key] == peer {
				delete(peers, key)
			}
			mu.Unlock()
		}
	}
}

func (s *Server) resolvePortForwardTarget(pf model.PortForward) (*yamux.Session, int, bool) {
	placements, err := s.st.ListProjectPlacements(pf.ProjectID)
	if err != nil || len(placements) == 0 {
		return nil, 0, false
	}
	target := model.Placement{}
	for _, pl := range placements {
		if pl.Desired == "stopped" || pl.Port <= 0 {
			continue
		}
		if srv, err := s.st.GetServer(pl.ServerID); err == nil && srv.Drain {
			continue
		}
		if pl.Status == "running" && s.hub.Online(pl.ServerID) {
			target = pl
			break
		}
		if target.ServerID == "" && s.hub.Online(pl.ServerID) {
			target = pl
		}
	}
	if target.ServerID == "" {
		return nil, 0, false
	}
	sess, ok := s.hub.Tunnel(target.ServerID)
	if !ok {
		return nil, 0, false
	}
	// Only allow forwarding to the project's managed placement port to match
	// the agent's portAllowed boundary.
	port := target.Port
	if pf.TargetPort > 0 && pf.TargetPort == target.Port {
		port = pf.TargetPort
	}
	return sess, port, true
}

func (s *Server) servePortForwardConn(forwardID string, conn net.Conn) {
	defer conn.Close()
	pf, err := s.st.GetPortForward(forwardID)
	if err != nil || !pf.Enabled {
		return
	}
	if pf.IPAllowlist != "" {
		callerIP := remoteIPOnly(conn.RemoteAddr().String())
		if !ipAllowed(callerIP, pf.IPAllowlist) {
			s.log.Debug("port forward denied by allowlist", "forward", pf.ID, "from", callerIP)
			return
		}
	}
	sess, port, ok := s.resolvePortForwardTarget(pf)
	if !ok {
		return
	}
	up, err := tunnel.ProxyTCP(sess, port, "", "tcp")
	if err != nil {
		s.log.Warn("port forward connect failed", "forward", pf.ID, "err", err)
		return
	}
	tunnel.Bridge(conn, up)
}

func (s *Server) allocatePublicPort(proto string, requested int) (int, error) {
	rng := s.cfg.ResolvedPublicTCPPorts()
	if proto == "udp" {
		rng = s.cfg.ResolvedPublicUDPPorts()
	}
	used, err := s.st.UsedPublicPorts(proto)
	if err != nil {
		return 0, err
	}
	if requested > 0 {
		if requested < rng.Start || requested > rng.End {
			return 0, fmt.Errorf("public %s port must be within %d-%d", strings.ToUpper(proto), rng.Start, rng.End)
		}
		if used[requested] {
			return 0, fmt.Errorf("public %s port %d is already in use", strings.ToUpper(proto), requested)
		}
		return requested, nil
	}
	for p := rng.Start; p <= rng.End; p++ {
		if !used[p] {
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free public %s ports in %d-%d", strings.ToUpper(proto), rng.Start, rng.End)
}

func (s *Server) handleListPortForwards(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	list, err := s.st.ListPortForwards(p.ID)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"forwards": list})
}

func (s *Server) handleCreatePortForward(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if p.Kind == "stack" || p.Kind == "worker" {
		apiErr(w, 409, errors.New("port forwards apply to individual app projects, not stacks or workers"))
		return
	}
	var body struct {
		Name        string `json:"name"`
		Protocol    string `json:"protocol"`
		PublicPort  int    `json:"publicPort"`
		TargetPort  int    `json:"targetPort"`
		IPAllowlist string `json:"ipAllowlist"`
		Enabled     *bool  `json:"enabled"`
	}
	if err := readJSON(r, &body, 1<<16); err != nil {
		apiErr(w, 400, err)
		return
	}
	proto := strings.ToLower(strings.TrimSpace(body.Protocol))
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" {
		apiErr(w, 400, errors.New("protocol must be tcp or udp"))
		return
	}
	allow := strings.TrimSpace(body.IPAllowlist)
	if err := validateIPAllowlist(allow); err != nil {
		apiErr(w, 400, err)
		return
	}
	s.portMu.Lock()
	var pubPort int
	leasedFromTG := false
	if _, hasTG := s.loadTunnelGateCreds(); hasTG {
		pinned := s.lookupPinnedPort(proto, body.Name, p.Slug, p.Name, p.ID)
		leased, lerr := s.leaseTunnelPort(proto, pinned)
		if lerr != nil {
			s.portMu.Unlock()
			apiErr(w, http.StatusBadGateway, lerr)
			return
		}
		pubPort = leased
		leasedFromTG = true
	} else {
		pubPort, err = s.allocatePublicPort(proto, body.PublicPort)
		if err != nil {
			s.portMu.Unlock()
			apiErr(w, 409, err)
			return
		}
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	pf := model.PortForward{
		ID:          uuid.NewString(),
		ProjectID:   p.ID,
		Name:        strings.TrimSpace(body.Name),
		Protocol:    proto,
		PublicPort:  pubPort,
		TargetPort:  body.TargetPort,
		Enabled:     enabled,
		IPAllowlist: allow,
		CreatedAt:   time.Now().Unix(),
	}
	if err := s.st.CreatePortForward(pf); err != nil {
		s.portMu.Unlock()
		if leasedFromTG {
			s.releaseTunnelPort(proto, pubPort)
		}
		apiErr(w, 500, err)
		return
	}
	s.portMu.Unlock()
	if enabled && s.portForwards != nil {
		if err := s.portForwards.start(pf); err != nil {
			s.log.Warn("port forward start failed", "forward", pf.ID, "err", err)
		}
	}
	s.syncTunnelClient()
	_ = s.st.AddEvent("ui", "project.port.create", p.ID, fmt.Sprintf("%s:%d", proto, pubPort))
	writeJSON(w, http.StatusCreated, map[string]any{"forward": pf})
}

func (s *Server) handleUpdatePortForward(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	pf, err := s.st.GetPortForward(r.PathValue("forwardId"))
	if err != nil || pf.ProjectID != p.ID {
		apiErr(w, 404, errors.New("port forward not found"))
		return
	}
	var body struct {
		Name        *string `json:"name"`
		TargetPort  *int    `json:"targetPort"`
		Enabled     *bool   `json:"enabled"`
		IPAllowlist *string `json:"ipAllowlist"`
	}
	if err := readJSON(r, &body, 1<<16); err != nil {
		apiErr(w, 400, err)
		return
	}
	if body.Name != nil {
		pf.Name = strings.TrimSpace(*body.Name)
	}
	if body.TargetPort != nil {
		pf.TargetPort = *body.TargetPort
	}
	if body.Enabled != nil {
		pf.Enabled = *body.Enabled
	}
	if body.IPAllowlist != nil {
		allow := strings.TrimSpace(*body.IPAllowlist)
		if err := validateIPAllowlist(allow); err != nil {
			apiErr(w, 400, err)
			return
		}
		pf.IPAllowlist = allow
	}
	if err := s.st.UpdatePortForward(pf); err != nil {
		apiErr(w, 500, err)
		return
	}
	if s.portForwards != nil {
		if pf.Enabled {
			_ = s.portForwards.start(pf)
		} else {
			s.portForwards.stop(pf.ID)
		}
	}
	s.syncTunnelClient()
	_ = s.st.AddEvent("ui", "project.port.update", p.ID, fmt.Sprintf("%s:%d enabled=%t", pf.Protocol, pf.PublicPort, pf.Enabled))
	writeJSON(w, 200, map[string]any{"forward": pf})
}

func (s *Server) handleDeletePortForward(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	pf, err := s.st.GetPortForward(r.PathValue("forwardId"))
	if err != nil || pf.ProjectID != p.ID {
		apiErr(w, 404, errors.New("port forward not found"))
		return
	}
	if s.portForwards != nil {
		s.portForwards.stop(pf.ID)
	}
	s.releaseTunnelPort(pf.Protocol, pf.PublicPort)
	if err := s.st.DeletePortForward(pf.ID); err != nil {
		apiErr(w, 500, err)
		return
	}
	s.syncTunnelClient()
	_ = s.st.AddEvent("ui", "project.port.delete", p.ID, fmt.Sprintf("%s:%d", pf.Protocol, pf.PublicPort))
	writeJSON(w, 200, map[string]any{"ok": true})
}
