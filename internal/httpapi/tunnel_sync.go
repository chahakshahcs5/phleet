package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"phleet/internal/engines"
)

const tunnelClientFile = "tunnel-client.json"

type tunnelPortRoute struct {
	PublicPort int    `json:"publicPort"`
	BindIP     string `json:"bindIP,omitempty"`
	Target     string `json:"target"`
}

type tunnelRouteKey struct {
	port   int
	bindIP string
}

func parseAddonBindIPs(raw string) ([]string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []string{""}, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		p = strings.TrimPrefix(strings.TrimSuffix(p, "]"), "[")
		addr, err := netip.ParseAddr(p)
		if err != nil {
			return nil, fmt.Errorf("invalid publicBindIp %q", part)
		}
		canon := addr.Unmap().String()
		if !seen[canon] {
			seen[canon] = true
			out = append(out, canon)
		}
	}
	if len(out) == 0 {
		return []string{""}, nil
	}
	return out, nil
}

// syncTunnelClient reconciles phleet's active TCP/UDP port routes into
// <dataDir>/tunnel-client.json when that file exists. Unrelated fields
// (server, appId, secret, http, tls) are preserved verbatim, and the tcp/udp
// lists mirror phleet's currently exposed addons (publicPort [+ optional bindIP]
// -> 127.0.0.1:bridgePort) and enabled project port forwards.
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

	tcpMap := map[tunnelRouteKey]string{}
	udpMap := map[tunnelRouteKey]string{}

	if addons, err := s.st.ListAddons(); err == nil {
		for _, a := range addons {
			eng, ok := engines.Get(a.Engine)
			if !ok || eng.Embedded || a.Kind == engines.KindObjectStore || a.BridgePort <= 0 {
				continue
			}
			if a.PublicExposed || s.cfg.BridgeLAN {
				pub := addonPublicPort(a)
				tgt := fmt.Sprintf("127.0.0.1:%d", a.BridgePort)
				bindIPs, berr := parseAddonBindIPs(a.PublicBindIP)
				if berr != nil {
					bindIPs = []string{""}
				}
				for _, bip := range bindIPs {
					key := tunnelRouteKey{port: pub, bindIP: bip}
					for _, pr := range addonProtocols(addonPublicProto(a)) {
						switch pr {
						case "tcp":
							tcpMap[key] = tgt
						case "udp":
							udpMap[key] = tgt
						}
					}
				}
			}
		}
	}
	if forwards, err := s.st.ListAllPortForwards(); err == nil {
		for _, pf := range forwards {
			if !pf.Enabled || pf.PublicPort <= 0 {
				continue
			}
			key := tunnelRouteKey{port: pf.PublicPort}
			target := fmt.Sprintf("127.0.0.1:%d", pf.PublicPort)
			switch pf.Protocol {
			case "tcp":
				tcpMap[key] = target
			case "udp":
				udpMap[key] = target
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

func routesToMap(in []tunnelPortRoute) map[tunnelRouteKey]string {
	out := make(map[tunnelRouteKey]string, len(in))
	for _, rt := range in {
		if rt.PublicPort > 0 {
			out[tunnelRouteKey{port: rt.PublicPort, bindIP: rt.BindIP}] = rt.Target
		}
	}
	return out
}

func sortedTunnelRoutes(m map[tunnelRouteKey]string) []tunnelPortRoute {
	if len(m) == 0 {
		return nil
	}
	keys := make([]tunnelRouteKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].port != keys[j].port {
			return keys[i].port < keys[j].port
		}
		return keys[i].bindIP < keys[j].bindIP
	})
	out := make([]tunnelPortRoute, 0, len(keys))
	for _, k := range keys {
		out = append(out, tunnelPortRoute{PublicPort: k.port, BindIP: k.bindIP, Target: m[k]})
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
