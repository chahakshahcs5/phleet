package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"phleet/internal/engines"
)

const tunnelClientFile = "tunnel-client.json"

type tunnelPortRoute struct {
	PublicPort int    `json:"publicPort"`
	Target     string `json:"target"`
}

// syncTunnelClient reconciles phleet's managed TCP/UDP port routes into
// <dataDir>/tunnel-client.json when that file exists. Unrelated fields
// (server, appId, secret, http) and manual entries outside phleet's configured
// port ranges are preserved verbatim.
func (s *Server) syncTunnelClient() {
	if s == nil || s.cfg == nil || s.cfg.DataDir == "" || s.st == nil {
		return
	}
	path := filepath.Join(s.cfg.DataDir, tunnelClientFile)
	s.tunnelSyncMu.Lock()
	defer s.tunnelSyncMu.Unlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.log.Warn("read tunnel-client config", "path", path, "err", err)
		}
		return
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		s.log.Warn("parse tunnel-client config", "path", path, "err", err)
		return
	}

	bridgeRng := s.cfg.ResolvedBridgePorts()
	tcpRng := s.cfg.ResolvedPublicTCPPorts()
	udpRng := s.cfg.ResolvedPublicUDPPorts()
	inManagedTCP := func(port int) bool {
		return (port >= bridgeRng.Start && port <= bridgeRng.End) ||
			(port >= tcpRng.Start && port <= tcpRng.End)
	}
	inManagedUDP := func(port int) bool {
		return port >= udpRng.Start && port <= udpRng.End
	}

	tcpMap := map[int]string{}
	for _, rt := range decodePortRoutes(doc["tcp"]) {
		if !inManagedTCP(rt.PublicPort) && rt.PublicPort > 0 {
			tcpMap[rt.PublicPort] = rt.Target
		}
	}
	udpMap := map[int]string{}
	for _, rt := range decodePortRoutes(doc["udp"]) {
		if !inManagedUDP(rt.PublicPort) && rt.PublicPort > 0 {
			udpMap[rt.PublicPort] = rt.Target
		}
	}

	if addons, err := s.st.ListAddons(); err == nil {
		for _, a := range addons {
			eng, ok := engines.Get(a.Engine)
			if !ok || eng.Embedded || a.Service || a.Kind == engines.KindObjectStore || a.BridgePort <= 0 {
				continue
			}
			if a.PublicExposed || s.cfg.BridgeLAN {
				tcpMap[a.BridgePort] = fmt.Sprintf("127.0.0.1:%d", a.BridgePort)
			}
		}
	}
	if forwards, err := s.st.ListAllPortForwards(); err == nil {
		for _, pf := range forwards {
			if !pf.Enabled || pf.PublicPort <= 0 {
				continue
			}
			target := fmt.Sprintf("127.0.0.1:%d", pf.PublicPort)
			switch pf.Protocol {
			case "tcp":
				tcpMap[pf.PublicPort] = target
			case "udp":
				udpMap[pf.PublicPort] = target
			}
		}
	}

	tcpRoutes := sortedTunnelRoutes(tcpMap)
	udpRoutes := sortedTunnelRoutes(udpMap)

	existingTCP := sortedTunnelRoutes(routesToMap(decodePortRoutes(doc["tcp"])))
	existingUDP := sortedTunnelRoutes(routesToMap(decodePortRoutes(doc["udp"])))
	if equalTunnelRoutes(existingTCP, tcpRoutes) && equalTunnelRoutes(existingUDP, udpRoutes) {
		return
	}

	if len(tcpRoutes) > 0 {
		doc["tcp"] = tcpRoutes
	} else {
		delete(doc, "tcp")
	}
	if len(udpRoutes) > 0 {
		doc["udp"] = udpRoutes
	} else {
		delete(doc, "udp")
	}

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		s.log.Warn("encode tunnel-client config", "err", err)
		return
	}
	out = append(out, '\n')
	if bytes.Equal(bytes.TrimSpace(raw), bytes.TrimSpace(out)) {
		return
	}
	if err := writeFileAtomic(path, out); err != nil {
		s.log.Warn("write tunnel-client config", "path", path, "err", err)
		return
	}
	s.log.Info("synced tunnel-client routes", "tcp", len(tcpRoutes), "udp", len(udpRoutes))
}

func decodePortRoutes(v any) []tunnelPortRoute {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []tunnelPortRoute
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func routesToMap(in []tunnelPortRoute) map[int]string {
	out := make(map[int]string, len(in))
	for _, rt := range in {
		if rt.PublicPort > 0 {
			out[rt.PublicPort] = rt.Target
		}
	}
	return out
}

func sortedTunnelRoutes(m map[int]string) []tunnelPortRoute {
	if len(m) == 0 {
		return nil
	}
	ports := make([]int, 0, len(m))
	for p := range m {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	out := make([]tunnelPortRoute, 0, len(ports))
	for _, p := range ports {
		out = append(out, tunnelPortRoute{PublicPort: p, Target: m[p]})
	}
	return out
}

func equalTunnelRoutes(a, b []tunnelPortRoute) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tunnel-client-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpPath, 0o600)
	}
	var renameErr error
	for i := 0; i < 4; i++ {
		if renameErr = os.Rename(tmpPath, path); renameErr == nil {
			cleanup = false
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return renameErr
}
