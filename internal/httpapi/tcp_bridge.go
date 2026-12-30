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

// tcpBridge exposes addons/services on the control plane's loopback (and
// optionally publicly through tunnel-gate) so ordinary clients can reach a
// phone-hosted workload without an inbound port. The addon's original single
// public exposure is keyed by addon ID; additional configured exposures are
// keyed by "x:<exposureID>".
type tcpBridge struct {
	s *Server

	mu        sync.Mutex
	listeners map[string]*bridgeListener
}

type bridgeListener struct {
	key        string
	addonID    string
	exposureID string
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

func exposureKey(id string) string { return "x:" + id }

func (b *tcpBridge) active(addonID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.listeners[addonID]
	return ok
}

func (b *tcpBridge) activeExposure(exposureID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.listeners[exposureKey(exposureID)]
	return ok
}

func (b *tcpBridge) syncAll() {
	addons, err := b.s.st.ListAddons()
	if err != nil {
		return
	}
	byID := make(map[string]model.Addon, len(addons))
	seen := map[string]bool{}
	for _, a := range addons {
		byID[a.ID] = a
		if eng, ok := engines.Get(a.Engine); !ok || eng.Embedded || a.BridgePort <= 0 {
			continue
		}
		seen[a.ID] = true
		_ = b.start(a)
	}
	if exposures, err := b.s.st.ListAllAddonExposures(); err == nil {
		for _, e := range exposures {
			a, ok := byID[e.AddonID]
			if !ok {
				continue
			}
			if eng, ok := engines.Get(a.Engine); !ok || eng.Embedded || e.BridgePort <= 0 {
				continue
			}
			key := exposureKey(e.ID)
			seen[key] = true
			_ = b.startExposure(a, e)
		}
	}
	b.mu.Lock()
	stale := make([]string, 0)
	for key := range b.listeners {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	b.mu.Unlock()
	for _, key := range stale {
		b.stopKey(key)
	}
	b.s.syncTunnelClient()
}

func (b *tcpBridge) wantPublic(a model.Addon) bool {
	return a.PublicExposed || b.s.cfg.BridgeLAN
}

func (b *tcpBridge) restart(a model.Addon) error {
	b.stopKey(a.ID)
	return b.start(a)
}

func (b *tcpBridge) start(a model.Addon) error {
	if a.BridgePort <= 0 {
		return nil
	}
	wantPub := b.wantPublic(a)
	return b.ensureListener(a.ID, a.ID, "", a.BridgePort, addonTargetPort(a), addonPublicProto(a), wantPub, a.PublicIPAllowlist)
}

// startExposure reconciles one additional exposure listener. TLS exposures
// listen on loopback only because tunnel-client dials the target locally;
// raw port exposures bind 0.0.0.0 like the default exposure.
func (b *tcpBridge) startExposure(a model.Addon, e model.AddonExposure) error {
	key := exposureKey(e.ID)
	if !e.Enabled || e.BridgePort <= 0 {
		b.stopKey(key)
		return nil
	}
	proto := addonPublicProto(model.Addon{PublicProto: e.Protocol})
	public := true
	if e.Kind == "tls" {
		proto = "tcp"
		public = false
	}
	return b.ensureListener(key, a.ID, e.ID, e.BridgePort, e.TargetPort, proto, public, e.IPAllowlist)
}

func (b *tcpBridge) ensureListener(key, addonID, exposureID string, bridgePort, targetPort int, proto string, public bool, allowlist string) error {
	wantTCP := proto == "tcp" || proto == "both"
	wantUDP := proto == "udp" || proto == "both"

	b.mu.Lock()
	if cur, ok := b.listeners[key]; ok {
		if cur.addonID == addonID && cur.exposureID == exposureID && cur.port == bridgePort &&
			cur.targetPort == targetPort && cur.proto == proto && cur.public == public && cur.allowlist == allowlist {
			b.mu.Unlock()
			return nil
		}
		delete(b.listeners, key)
		b.mu.Unlock()
		closeBridgeListener(cur)
		b.mu.Lock()
	}
	host := "127.0.0.1"
	if public {
		host = "0.0.0.0"
	}
	var ln net.Listener
	var pc *net.UDPConn
	var err error
	if wantTCP {
		addr := fmt.Sprintf("%s:%d", host, bridgePort)
		ln, err = net.Listen("tcp", addr)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("bridge tcp listen %s: %w", addr, err)
		}
	}
	if wantUDP {
		ip := net.IPv4(127, 0, 0, 1)
		if public {
			ip = net.IPv4zero
		}
		pc, err = net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: bridgePort})
		if err != nil {
			if ln != nil {
				_ = ln.Close()
			}
			b.mu.Unlock()
			return fmt.Errorf("bridge udp listen %s:%d: %w", host, bridgePort, err)
		}
	}
	l := &bridgeListener{
		key:        key,
		addonID:    addonID,
		exposureID: exposureID,
		port:       bridgePort,
		targetPort: targetPort,
		proto:      proto,
		public:     public,
		allowlist:  allowlist,
		ln:         ln,
		pc:         pc,
		done:       make(chan struct{}),
	}
	b.listeners[key] = l
	b.mu.Unlock()
	b.s.log.Info("addon bridge listening", "addon", addonID, "exposure", exposureID, "port", bridgePort, "targetPort", targetPort, "proto", proto, "public", public)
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

// stop removes every listener belonging to one addon, including its additional
// exposures.
func (b *tcpBridge) stop(addonID string) {
	b.mu.Lock()
	var keys []string
	for key, l := range b.listeners {
		if l.addonID == addonID {
			keys = append(keys, key)
		}
	}
	b.mu.Unlock()
	for _, key := range keys {
		b.stopKey(key)
	}
}

func (b *tcpBridge) stopKey(key string) {
	b.mu.Lock()
	l := b.listeners[key]
	delete(b.listeners, key)
	b.mu.Unlock()
	if l != nil {
		closeBridgeListener(l)
		b.s.syncTunnelClient()
	}
}

func (b *tcpBridge) stopAll() {
	b.mu.Lock()
	all := make([]*bridgeListener, 0, len(b.listeners))
	for key, l := range b.listeners {
		all = append(all, l)
		delete(b.listeners, key)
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
		if l.allowlist != "" && !ipAllowed(peerAddr.IP.String(), l.allowlist) {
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
			a, err := b.s.st.GetAddon(l.addonID)
			if err != nil {
				continue
			}
			sess, targetPort, ok := b.s.resolveAddonTunnelTargetFor(a, l.targetPort)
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
		go b.s.serveBridgeConn(l, conn)
	}
}

func (s *Server) resolveAddonTunnelTarget(a model.Addon) (*yamux.Session, int, bool) {
	return s.resolveAddonTunnelTargetFor(a, 0)
}

func (s *Server) resolveAddonTunnelTargetFor(a model.Addon, targetPort int) (*yamux.Session, int, bool) {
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
	if targetPort <= 0 {
		targetPort = addonTargetPort(a)
	}
	return sess, targetPort, true
}

func (s *Server) serveBridgeConn(l *bridgeListener, conn net.Conn) {
	defer conn.Close()
	a, err := s.st.GetAddon(l.addonID)
	if err != nil {
		return
	}
	if l.allowlist != "" {
		callerIP := remoteIPOnly(conn.RemoteAddr().String())
		if !ipAllowed(callerIP, l.allowlist) {
			s.log.Debug("bridge connection denied by allowlist", "addon", a.Slug, "from", callerIP)
			return
		}
	}
	sess, targetPort, ok := s.resolveAddonTunnelTargetFor(a, l.targetPort)
	if !ok {
		return
	}
	up, err := tunnel.ProxyTCP(sess, targetPort, "", "tcp")
	if err != nil {
		s.log.Warn("bridge connect failed", "addon", a.Slug, "targetPort", targetPort, "err", err)
		return
	}
	s.log.Debug("bridge connection", "addon", a.Slug, "targetPort", targetPort, "from", conn.RemoteAddr())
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
