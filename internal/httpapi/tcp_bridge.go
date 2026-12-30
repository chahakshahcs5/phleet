package httpapi

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"phleet/internal/engines"
	"phleet/internal/model"
	"phleet/internal/tunnel"
)

// tcpBridge exposes an addon or service on the control plane's loopback (and
// optionally publicly with TCP, UDP, or both) so ordinary clients can use a
// phone-hosted service without an inbound port on the phone.
type tcpBridge struct {
	s *Server

	mu        sync.Mutex
	listeners map[string]*bridgeListener
}

type bridgeListener struct {
	addonID    string
	port       int
	targetPort int
	proto      string
	public     bool
	allowlist  string
	ln         net.Listener
	pc         *net.UDPConn
	done       chan struct{}
}

func newTCPBridge(s *Server) *tcpBridge {
	return &tcpBridge{s: s, listeners: map[string]*bridgeListener{}}
}

func (b *tcpBridge) active(addonID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.listeners[addonID]
	return ok
}

func (b *tcpBridge) syncAll() {
	addons, err := b.s.st.ListAddons()
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, a := range addons {
		if eng, ok := engines.Get(a.Engine); !ok || eng.Embedded || a.BridgePort <= 0 {
			continue
		}
		seen[a.ID] = true
		if a.BridgePort > 0 {
			_ = b.start(a)
		}
	}
	b.mu.Lock()
	stale := make([]string, 0)
	for id := range b.listeners {
		if !seen[id] {
			stale = append(stale, id)
		}
	}
	b.mu.Unlock()
	for _, id := range stale {
		b.stop(id)
	}
	b.s.syncTunnelClient()
}

func (b *tcpBridge) wantPublic(a model.Addon) bool {
	return a.PublicExposed || b.s.cfg.BridgeLAN
}

func (b *tcpBridge) restart(a model.Addon) error {
	b.stop(a.ID)
	return b.start(a)
}

func (b *tcpBridge) start(a model.Addon) error {
	if a.BridgePort <= 0 {
		return nil
	}
	wantPub := b.wantPublic(a)
	wantProto := addonPublicProto(a)
	wantTarget := addonTargetPort(a)
	wantTCP := wantProto == "tcp" || wantProto == "both"
	wantUDP := wantProto == "udp" || wantProto == "both"

	b.mu.Lock()
	if cur, ok := b.listeners[a.ID]; ok {
		if cur.public == wantPub && cur.port == a.BridgePort && cur.targetPort == wantTarget && cur.proto == wantProto && cur.allowlist == a.PublicIPAllowlist {
			b.mu.Unlock()
			return nil
		}
		delete(b.listeners, a.ID)
		b.mu.Unlock()
		closeBridgeListener(cur)
		b.mu.Lock()
	}
	host := "127.0.0.1"
	if wantPub {
		host = "0.0.0.0"
	}
	var ln net.Listener
	var pc *net.UDPConn
	var err error
	if wantTCP {
		addr := fmt.Sprintf("%s:%d", host, a.BridgePort)
		ln, err = net.Listen("tcp", addr)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("bridge tcp listen %s: %w", addr, err)
		}
	}
	if wantUDP {
		ip := net.IPv4(127, 0, 0, 1)
		if wantPub {
			ip = net.IPv4zero
		}
		pc, err = net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: a.BridgePort})
		if err != nil {
			if ln != nil {
				_ = ln.Close()
			}
			b.mu.Unlock()
			return fmt.Errorf("bridge udp listen %s:%d: %w", host, a.BridgePort, err)
		}
	}
	l := &bridgeListener{
		addonID:    a.ID,
		port:       a.BridgePort,
		targetPort: wantTarget,
		proto:      wantProto,
		public:     wantPub,
		allowlist:  a.PublicIPAllowlist,
		ln:         ln,
		pc:         pc,
		done:       make(chan struct{}),
	}
	b.listeners[a.ID] = l
	b.mu.Unlock()
	b.s.log.Info("addon bridge listening", "addon", a.Slug, "port", a.BridgePort, "targetPort", wantTarget, "proto", wantProto, "public", wantPub)
	if ln != nil {
		go b.accept(l)
	}
	if pc != nil {
		go b.serveUDP(l)
	}
	b.s.syncTunnelClient()
	return nil
}

func closeBridgeListener(l *bridgeListener) {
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

func (b *tcpBridge) stop(addonID string) {
	b.mu.Lock()
	l := b.listeners[addonID]
	delete(b.listeners, addonID)
	b.mu.Unlock()
	closeBridgeListener(l)
	b.s.syncTunnelClient()
}

func (b *tcpBridge) stopAll() {
	b.mu.Lock()
	all := make([]*bridgeListener, 0, len(b.listeners))
	for id, l := range b.listeners {
		all = append(all, l)
		delete(b.listeners, id)
	}
	b.mu.Unlock()
	for _, l := range all {
		closeBridgeListener(l)
	}
}

func (b *tcpBridge) serveUDP(l *bridgeListener) {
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
			b.s.log.Warn("bridge udp read", "addon", l.addonID, "err", err)
			return
		}
		a, err := b.s.st.GetAddon(l.addonID)
		if err != nil {
			continue
		}
		if a.PublicExposed && a.PublicIPAllowlist != "" && !ipAllowed(peerAddr.IP.String(), a.PublicIPAllowlist) {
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
			sess, targetPort, ok := b.s.resolveAddonTunnelTarget(a)
			if !ok {
				continue
			}
			stream, err := tunnel.ProxyUDP(sess, targetPort)
			if err != nil {
				b.s.log.Debug("bridge udp dial failed", "addon", a.Slug, "targetPort", targetPort, "err", err)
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

func (b *tcpBridge) accept(l *bridgeListener) {
	for {
		conn, err := l.ln.Accept()
		if err != nil {
			select {
			case <-l.done:
				return
			default:
			}
			b.s.log.Warn("bridge accept", "addon", l.addonID, "err", err)
			return
		}
		go b.s.serveBridgeConn(l.addonID, conn)
	}
}

func (s *Server) resolveAddonTunnelTarget(a model.Addon) (*yamux.Session, int, bool) {
	placements, err := s.st.ListAddonPlacements(a.ID)
	if err != nil {
		return nil, 0, false
	}
	target := model.AddonPlacement{}
	for _, pl := range placements {
		if (pl.Role == "primary" || pl.Role == "") && pl.Desired != "stopped" {
			target = pl
			break
		}
	}
	if target.ServerID == "" {
		return nil, 0, false
	}
	sess, ok := s.hub.Tunnel(target.ServerID)
	if !ok {
		return nil, 0, false
	}
	return sess, addonTargetPort(a), true
}

func (s *Server) serveBridgeConn(addonID string, conn net.Conn) {
	defer conn.Close()
	a, err := s.st.GetAddon(addonID)
	if err != nil {
		return
	}
	if a.PublicExposed && a.PublicIPAllowlist != "" {
		callerIP := remoteIPOnly(conn.RemoteAddr().String())
		if !ipAllowed(callerIP, a.PublicIPAllowlist) {
			s.log.Debug("bridge connection denied by allowlist", "addon", a.Slug, "from", callerIP)
			return
		}
	}
	sess, targetPort, ok := s.resolveAddonTunnelTarget(a)
	if !ok {
		return
	}
	up, err := tunnel.ProxyTCP(sess, targetPort, "", "tcp")
	if err != nil {
		s.log.Warn("bridge connect failed", "addon", a.Slug, "targetPort", targetPort, "err", err)
		return
	}
	s.log.Debug("bridge connection", "addon", a.Slug, "from", conn.RemoteAddr())
	tunnel.Bridge(conn, up)
}

func remoteIPOnly(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

func (s *Server) bridgeSyncSoon(a model.Addon) {
	go func() {
		time.Sleep(250 * time.Millisecond)
		if s.bridges != nil {
			_ = s.bridges.start(a)
		}
	}()
}
