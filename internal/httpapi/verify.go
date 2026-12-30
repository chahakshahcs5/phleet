package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"phleet/internal/agentproto"
	"phleet/internal/engines"
	"phleet/internal/model"
)

const (
	verifyOK   = "ok"
	verifyWarn = "warn"
	verifyFail = "fail"
	verifySkip = "skip"
)

type VerifyCheck struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Detail     string `json:"detail,omitempty"`
	DurationMS int64  `json:"durationMs,omitempty"`
}

type VerifyResult struct {
	OK        bool          `json:"ok"`
	Target    string        `json:"target,omitempty"`
	CheckedAt int64         `json:"checkedAt"`
	Checks    []VerifyCheck `json:"checks"`
}

func newVerifyResult(target string) VerifyResult {
	return VerifyResult{OK: true, Target: target, CheckedAt: time.Now().Unix(), Checks: []VerifyCheck{}}
}

func (r *VerifyResult) add(name, status, detail string, started time.Time) {
	if status == "" {
		status = verifySkip
	}
	if status == verifyFail {
		r.OK = false
	}
	ms := int64(0)
	if !started.IsZero() {
		ms = time.Since(started).Milliseconds()
	}
	r.Checks = append(r.Checks, VerifyCheck{Name: name, Status: status, Detail: detail, DurationMS: ms})
}

func (r *VerifyResult) appendPrefixed(prefix string, checks []VerifyCheck) {
	for _, c := range checks {
		if c.Status == verifyFail {
			r.OK = false
		}
		c.Name = prefix + c.Name
		r.Checks = append(r.Checks, c)
	}
}

func boolStatus(ok bool) string {
	if ok {
		return verifyOK
	}
	return verifyFail
}

// ---- workload verification ----

func (s *Server) handleVerifyWorkload(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		writeJSON(w, 200, map[string]any{"result": s.verifyWorkload(a)})
	}
}

func (s *Server) verifyWorkload(a model.Addon) VerifyResult {
	res := newVerifyResult(a.Name)
	eng, ok := engines.Get(a.Engine)
	if !ok {
		res.add("engine definition", verifyFail, fmt.Sprintf("unknown engine %q", a.Engine), time.Now())
		return res
	}

	// Config plan validates the stored configuration exactly as apply/deploy would.
	started := time.Now()
	cfg, cfgErr := s.addonWorkloadConfig(a)
	if cfgErr != nil {
		res.add("configuration", verifyFail, "stored config could not be decrypted: "+cfgErr.Error(), started)
	} else if creds, credErr := s.decryptAddonCreds(a); credErr != nil {
		res.add("configuration", verifyFail, "credentials could not be decrypted: "+credErr.Error(), started)
	} else if _, planErr := engines.BuildConfigPlan(eng, addonParams(a, creds), cfg); planErr != nil {
		res.add("configuration", verifyFail, planErr.Error(), started)
	} else {
		res.add("configuration", verifyOK, "stored configuration renders cleanly", started)
	}

	// Placement / phone availability.
	pl, hasPlacement := s.primaryAddonPlacement(a)
	online := false
	if !hasPlacement {
		res.add("placement", verifyFail, "no primary placement on a phone", time.Now())
	} else {
		online = s.hub.Online(pl.ServerID)
		detail := pl.ServerID
		if srv, err := s.st.GetServer(pl.ServerID); err == nil {
			detail = srv.Name + " (" + srv.Status + ")"
		}
		if online {
			res.add("placement", verifyOK, "phone online: "+detail, time.Now())
		} else {
			res.add("placement", verifyFail, "phone offline: "+detail, time.Now())
		}
		if a.Status != "" && a.Status != "running" {
			res.add("status", verifyWarn, "panel status is "+a.Status, time.Now())
		}
	}

	ports := s.workloadVerifyPorts(a, eng)
	if online && hasPlacement {
		started := time.Now()
		vres, err := s.callWorkloadVerify(a, pl, ports)
		if err != nil {
			res.add("phone check", verifyFail, "agent verification request failed: "+err.Error(), started)
		} else {
			res.add("phone check", verifyOK, "agent responded", started)
			if !vres.Installed {
				detail := vres.Error
				if detail == "" {
					detail = "workload is not installed on the phone"
				}
				res.add("installed", verifyFail, detail, started)
			} else {
				if vres.ProcessRunning {
					res.add("process", verifyOK, fmt.Sprintf("status=%s pid=%d", vres.Status, vres.PID), started)
				} else if eng.Embedded {
					res.add("process", verifySkip, "embedded engine has no process", started)
				} else {
					res.add("process", verifyFail, fmt.Sprintf("not running (status=%s pid=%d)", vres.Status, vres.PID), started)
				}
				if vres.DataDirExists {
					res.add("data directory", verifyOK, vres.DataDir, started)
				} else {
					res.add("data directory", verifyFail, "missing or unreadable: "+vres.DataDir, started)
				}
				if vres.HealthChecked {
					detail := "engine health command passed"
					if !vres.HealthOK {
						detail = "engine health command failed"
						if vres.HealthOutput != "" {
							detail += ": " + vres.HealthOutput
						}
					}
					res.add("health", boolStatus(vres.HealthOK), detail, started)
				} else {
					res.add("health", verifySkip, "no engine health command; relying on port check", started)
				}
				for _, ps := range vres.Ports {
					label := fmt.Sprintf("port :%d", ps.Port)
					if ps.Proto != "" {
						label += " (" + ps.Proto + ")"
					}
					if ps.Label != "" {
						label += " [" + ps.Label + "]"
					}
					res.add(label, boolStatus(ps.Listening), ps.Detail, started)
				}
			}
		}
	}

	// Additional exposures.
	if exposures, err := s.st.ListAddonExposures(a.ID); err == nil {
		for _, e := range exposures {
			res.appendPrefixed("exposure "+exposureLabel(e)+": ", s.verifyExposureChecks(a, e))
		}
	}

	// Default public port exposure.
	if a.PublicExposed && !eng.Embedded {
		res.appendPrefixed("default exposure: ", s.verifyDefaultExposureChecks(a))
	}

	// Ingress URL check for HTTP services.
	if a.Service && eng.Ingress && a.Hostname != "" {
		if publicURL, fleetHost := s.Edge(); publicURL != "" || fleetHost != "" {
			started := time.Now()
			scheme := "http"
			if fleetHost != "" {
				scheme = "https"
			}
			url := scheme + "://" + a.Hostname
			if ok, detail := probeHTTPURL(url, 8*time.Second); ok {
				res.add("public URL", verifyOK, detail+" "+url, started)
			} else {
				res.add("public URL", verifyFail, detail+" "+url, started)
			}
		}
	}
	return res
}

func (s *Server) workloadVerifyPorts(a model.Addon, eng *engines.Engine) []agentproto.VerifyPort {
	seen := map[string]bool{}
	out := []agentproto.VerifyPort{}
	add := func(port int, proto, label string) {
		if port <= 0 || port > 65535 {
			return
		}
		proto = normalizeVerifyProto(proto)
		key := fmt.Sprintf("%d|%s", port, proto)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, agentproto.VerifyPort{Port: port, Proto: proto, Label: label})
	}
	if !eng.Embedded {
		mainProto := "tcp"
		if eng.Kind == engines.KindObjectStore {
			mainProto = "tcp"
		}
		add(a.Port, mainProto, "main")
	}
	for _, ep := range eng.ExtraPorts {
		proto := ep.Proto
		if proto == "" {
			proto = "tcp"
		}
		add(ep.Port, proto, ep.Label)
	}
	if a.PublicTargetPort > 0 {
		add(a.PublicTargetPort, addonPublicProto(a), "public target")
	}
	if exposures, err := s.st.ListAddonExposures(a.ID); err == nil {
		for _, e := range exposures {
			if !e.Enabled {
				continue
			}
			proto := "tcp"
			if e.Kind == "port" {
				proto = e.Protocol
			}
			add(e.TargetPort, proto, exposureLabel(e))
		}
	}
	return out
}

func normalizeVerifyProto(proto string) string {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "udp":
		return "udp"
	case "both":
		return "both"
	default:
		return "tcp"
	}
}

func (s *Server) callWorkloadVerify(a model.Addon, pl model.AddonPlacement, ports []agentproto.VerifyPort) (agentproto.WorkloadVerifyResponse, error) {
	return s.callWorkloadVerifyOn(a.ID, a.Slug, pl.ServerID, ports)
}

func (s *Server) callWorkloadVerifyOn(addonID, slug, serverID string, ports []agentproto.VerifyPort) (agentproto.WorkloadVerifyResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	env, err := s.hub.Call(ctx, serverID, agentproto.TypeWorkloadVerify, agentproto.WorkloadVerifyRequest{
		AddonID: addonID, Slug: slug, CheckPorts: ports,
	})
	if err != nil {
		return agentproto.WorkloadVerifyResponse{}, err
	}
	var res agentproto.WorkloadVerifyResponse
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

// ---- project port-forward verification ----

func (s *Server) handleVerifyPortForward(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, 200, map[string]any{"result": s.verifyPortForward(p, pf)})
}

func (s *Server) verifyPortForward(p model.Project, pf model.PortForward) VerifyResult {
	target := portForwardTargetPort(pf, model.Placement{Port: 0})
	res := newVerifyResult(fmt.Sprintf("%s :%d -> :%d", pf.Protocol, pf.PublicPort, target))
	if !pf.Enabled {
		res.add("enabled", verifySkip, "port forward is disabled", time.Now())
		return res
	}
	res.add("enabled", verifyOK, "port forward is enabled", time.Now())

	started := time.Now()
	if s.portForwards != nil && s.portForwards.active(pf.ID) {
		res.add("listener", verifyOK, fmt.Sprintf("control-plane listener :%d active", pf.PublicPort), started)
	} else {
		res.add("listener", verifyFail, fmt.Sprintf("control-plane listener :%d is not active", pf.PublicPort), started)
	}
	status, detail := s.checkPortForwardRoute(pf)
	res.add("tunnel-client route", status, detail, time.Now())

	pl, ok := s.selectPortForwardPlacement(pf)
	if !ok {
		res.add("placement", verifyFail, "no online project placement to forward to", time.Now())
		return res
	}
	target = portForwardTargetPort(pf, pl)
	res.add("placement", verifyOK, fmt.Sprintf("phone %s -> :%d", pl.ServerID, target), time.Now())

	started = time.Now()
	vres, err := s.callWorkloadVerifyOn("", p.Slug, pl.ServerID, []agentproto.VerifyPort{{Port: target, Proto: pf.Protocol, Label: "port forward target"}})
	if err != nil {
		res.add("phone port", verifyFail, "agent verification failed: "+err.Error(), started)
		return res
	}
	if !vres.Installed {
		detail := vres.Error
		if detail == "" {
			detail = "project workload is not installed on the phone"
		}
		res.add("phone port", verifyFail, detail, started)
		return res
	}
	if len(vres.Ports) == 0 {
		res.add("phone port", verifyFail, "agent returned no port status", started)
		return res
	}
	ps := vres.Ports[0]
	res.add("phone port", boolStatus(ps.Listening), fmt.Sprintf(":%d (%s) %s", ps.Port, pf.Protocol, ps.Detail), started)
	return res
}

func (s *Server) checkPortForwardRoute(pf model.PortForward) (string, string) {
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, tunnelClientFile))
	if err != nil {
		if os.IsNotExist(err) {
			if _, hasTG := s.loadTunnelGateCreds(); hasTG {
				return verifyFail, tunnelClientFile + " is missing while tunnel-gate is configured"
			}
			return verifySkip, tunnelClientFile + " not present (LAN/Cloudflare mode)"
		}
		return verifyFail, "read tunnel-client.json: " + err.Error()
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return verifyFail, "parse tunnel-client.json: " + err.Error()
	}
	want := fmt.Sprintf("127.0.0.1:%d", pf.PublicPort)
	var routes []tunnelPortRoute
	switch pf.Protocol {
	case "udp":
		routes = decodePortRoutes(doc["udp"])
	default:
		routes = decodePortRoutes(doc["tcp"])
	}
	for _, rt := range routes {
		if rt.PublicPort == pf.PublicPort && rt.Target == want {
			return verifyOK, fmt.Sprintf("%s :%d -> %s", pf.Protocol, pf.PublicPort, want)
		}
	}
	return verifyFail, fmt.Sprintf("missing %s route for public :%d -> %s", pf.Protocol, pf.PublicPort, want)
}

// ---- exposure verification ----

func exposureLabel(e model.AddonExposure) string {
	if strings.TrimSpace(e.Name) != "" {
		return e.Name
	}
	if e.Kind == "tls" {
		return strings.ToLower(e.ALPN) + " " + e.Domain
	}
	return strings.ToLower(e.Protocol) + " :" + strconv.Itoa(e.TargetPort)
}

func (s *Server) handleVerifyExposure(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		e, err := s.st.GetAddonExposure(r.PathValue("exposureId"))
		if err != nil || e.AddonID != a.ID {
			apiErr(w, 404, fmt.Errorf("exposure not found"))
			return
		}
		writeJSON(w, 200, map[string]any{"result": s.verifyExposure(a, e)})
	}
}

func (s *Server) verifyExposure(a model.Addon, e model.AddonExposure) VerifyResult {
	res := newVerifyResult(exposureLabel(e))
	res.appendPrefixed("", s.verifyExposureChecks(a, e))
	return res
}

func (s *Server) verifyExposureChecks(a model.Addon, e model.AddonExposure) []VerifyCheck {
	var checks []VerifyCheck
	add := func(name, status, detail string, started time.Time) {
		if status == "" {
			status = verifySkip
		}
		ms := int64(0)
		if !started.IsZero() {
			ms = time.Since(started).Milliseconds()
		}
		checks = append(checks, VerifyCheck{Name: name, Status: status, Detail: detail, DurationMS: ms})
	}
	started := time.Now()
	if !e.Enabled {
		add("enabled", verifySkip, "exposure is disabled", started)
		return checks
	}

	// 1. Control-plane bridge listener.
	started = time.Now()
	active := s.bridges != nil && s.bridges.activeExposure(e.ID)
	bridgeDetail := fmt.Sprintf("127.0.0.1:%d -> phone :%d", e.BridgePort, e.TargetPort)
	if active {
		add("bridge", verifyOK, bridgeDetail, started)
	} else {
		add("bridge", verifyFail, "bridge listener is not active ("+bridgeDetail+")", started)
	}

	// 2. Phone should still have the target port listening.
	pl, hasPlacement := s.primaryAddonPlacement(a)
	if !hasPlacement || !s.hub.Online(pl.ServerID) {
		add("phone port", verifyFail, "phone is offline; cannot probe target port", time.Now())
	} else {
		proto := "tcp"
		if e.Kind == "port" {
			proto = e.Protocol
		}
		started = time.Now()
		vres, err := s.callWorkloadVerify(a, pl, []agentproto.VerifyPort{{Port: e.TargetPort, Proto: proto, Label: "exposure target"}})
		if err != nil {
			add("phone port", verifyFail, "agent verification failed: "+err.Error(), started)
		} else if len(vres.Ports) == 0 {
			add("phone port", verifyFail, "agent returned no port status", started)
		} else {
			ps := vres.Ports[0]
			if ps.Listening {
				add("phone port", verifyOK, fmt.Sprintf(":%d (%s) listening — %s", ps.Port, proto, ps.Detail), started)
			} else {
				add("phone port", verifyFail, fmt.Sprintf(":%d (%s) not listening — %s", ps.Port, proto, ps.Detail), started)
			}
		}
	}

	// 3. tunnel-client route.
	status, detail := s.checkExposureTunnelRoute(a, e)
	add("tunnel-client route", status, detail, time.Now())

	// 4. Gateway authorization / lease / session.
	gwStatus, gwDetail := s.verifyExposureGateway(a, e)
	add("gateway", gwStatus, gwDetail, time.Now())

	// 5. Public probe.
	probeStatus, probeDetail := s.probeExposurePublic(a, e)
	add("public probe", probeStatus, probeDetail, time.Now())
	return checks
}

func (s *Server) checkExposureTunnelRoute(a model.Addon, e model.AddonExposure) (string, string) {
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, tunnelClientFile))
	if err != nil {
		if os.IsNotExist(err) {
			if _, hasTG := s.loadTunnelGateCreds(); hasTG {
				return verifyFail, tunnelClientFile + " is missing while tunnel-gate is configured"
			}
			return verifySkip, tunnelClientFile + " not present (LAN/Cloudflare mode)"
		}
		return verifyFail, "read tunnel-client.json: " + err.Error()
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return verifyFail, "parse tunnel-client.json: " + err.Error()
	}
	if e.Kind == "tls" {
		rawRoutes, _ := json.Marshal(doc["tls"])
		var routes []tunnelTLSRoute
		if err := json.Unmarshal(rawRoutes, &routes); err != nil {
			return verifyFail, "parse tunnel-client tls routes: " + err.Error()
		}
		for _, rt := range routes {
			if strings.EqualFold(rt.ALPN, e.ALPN) && strings.EqualFold(strings.Join(rt.Domains, ","), e.Domain) {
				if rt.Target == fmt.Sprintf("127.0.0.1:%d", e.BridgePort) {
					return verifyOK, fmt.Sprintf("tls %s alpn=%s -> %s", e.Domain, e.ALPN, rt.Target)
				}
				return verifyFail, fmt.Sprintf("tls route exists but target is %s (want 127.0.0.1:%d)", rt.Target, e.BridgePort)
			}
		}
		return verifyFail, fmt.Sprintf("no tls route for %s alpn=%s in tunnel-client.json", e.Domain, e.ALPN)
	}
	if e.PublicPort <= 0 {
		if _, hasTG := s.loadTunnelGateCreds(); hasTG {
			return verifyFail, "no public port leased for this exposure"
		}
		return verifySkip, "no public port leased; bridge is the LAN endpoint"
	}
	wantTarget := fmt.Sprintf("127.0.0.1:%d", e.BridgePort)
	var missing []string
	for _, proto := range addonProtocols(e.Protocol) {
		var routes []tunnelPortRoute
		switch proto {
		case "udp":
			routes = decodePortRoutes(doc["udp"])
		default:
			routes = decodePortRoutes(doc["tcp"])
		}
		found := false
		for _, rt := range routes {
			if rt.PublicPort == e.PublicPort && rt.Target == wantTarget {
				if e.BindIP == "" || rt.BindIP == e.BindIP || strings.Split(e.BindIP, ",")[0] == rt.BindIP {
					found = true
					break
				}
			}
		}
		if !found {
			missing = append(missing, proto)
		}
	}
	if len(missing) > 0 {
		return verifyFail, fmt.Sprintf("missing %s route for public :%d -> %s", strings.Join(missing, "/"), e.PublicPort, wantTarget)
	}
	return verifyOK, fmt.Sprintf("public :%d -> %s (%s)", e.PublicPort, wantTarget, e.Protocol)
}

type gatewayVerifyState struct {
	Online bool `json:"online"`
	App    struct {
		Domains  []string `json:"domains"`
		TCPPorts []struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"tcpPorts"`
		UDPPorts []struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"udpPorts"`
		TLSRoutes []struct {
			Domain string `json:"domain"`
			ALPN   string `json:"alpn"`
			Mode   string `json:"mode"`
		} `json:"tlsRoutes"`
	} `json:"app"`
}

func (s *Server) verifyExposureGateway(a model.Addon, e model.AddonExposure) (string, string) {
	creds, hasTG := s.loadTunnelGateCreds()
	if !hasTG {
		if e.Kind == "tls" {
			return verifyFail, "TLS exposure requires tunnel-gate credentials"
		}
		return verifySkip, "tunnel-gate not configured (LAN/Cloudflare mode)"
	}
	req, err := http.NewRequest(http.MethodGet, creds.BaseURL+"/api/me", nil)
	if err != nil {
		return verifyFail, err.Error()
	}
	req.Header.Set("X-Tunnel-App", creds.AppID)
	req.Header.Set("Authorization", "Bearer "+creds.Secret)
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return verifyFail, "gateway unreachable: " + err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return verifyFail, fmt.Sprintf("gateway /api/me HTTP %d", resp.StatusCode)
	}
	var st gatewayVerifyState
	if err := json.Unmarshal(raw, &st); err != nil {
		return verifyFail, "decode gateway response: " + err.Error()
	}
	if !st.Online {
		return verifyFail, "tunnel-client tunnel is offline at gateway"
	}
	if e.Kind == "tls" {
		for _, rt := range st.App.TLSRoutes {
			if strings.EqualFold(rt.Domain, e.Domain) && strings.EqualFold(rt.ALPN, e.ALPN) {
				mode := rt.Mode
				if mode == "" {
					mode = "terminate"
				}
				if strings.EqualFold(mode, e.TLSMode) || e.TLSMode == "" {
					return verifyOK, fmt.Sprintf("route authorized: %s alpn=%s mode=%s", rt.Domain, rt.ALPN, mode)
				}
			}
		}
		return verifyFail, fmt.Sprintf("tls route %s alpn=%s not authorized in gateway", e.Domain, e.ALPN)
	}
	if e.PublicPort <= 0 {
		return verifyFail, "no public port leased"
	}
	rangeHas := func(ranges []struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}, port int) bool {
		for _, r := range ranges {
			if port >= r.Start && port <= r.End {
				return true
			}
		}
		return false
	}
	var missing []string
	for _, proto := range addonProtocols(e.Protocol) {
		switch proto {
		case "udp":
			if !rangeHas(st.App.UDPPorts, e.PublicPort) {
				missing = append(missing, "udp")
			}
		default:
			if !rangeHas(st.App.TCPPorts, e.PublicPort) {
				missing = append(missing, "tcp")
			}
		}
	}
	if len(missing) > 0 {
		return verifyFail, fmt.Sprintf("gateway has not leased %s :%d", strings.Join(missing, "/"), e.PublicPort)
	}
	return verifyOK, fmt.Sprintf("lease present: %s :%d; tunnel online", e.Protocol, e.PublicPort)
}

func (s *Server) probeExposurePublic(a model.Addon, e model.AddonExposure) (string, string) {
	if e.Kind == "tls" {
		if strings.TrimSpace(e.Domain) == "" {
			return verifySkip, "no TLS domain configured"
		}
		started := time.Now()
		ok, detail := probeTLSExposure(e.Domain, e.ALPN, 6*time.Second)
		_ = started
		return boolStatus(ok), detail
	}
	if e.PublicPort <= 0 {
		return verifySkip, "no public port leased; skipping public probe"
	}
	host := publicHostForAddon(s, a)
	if host == "" {
		return verifySkip, "no public hostname configured"
	}
	return probePortExposure(host, e.PublicPort, e.Protocol, a, &e)
}

func publicHostForAddon(s *Server, a model.Addon) string {
	if strings.TrimSpace(a.Hostname) != "" {
		return a.Hostname
	}
	if s != nil {
		if _, fleetHost := s.Edge(); fleetHost != "" {
			return fleetHost
		}
	}
	return ""
}

func probePortExposure(host string, port int, proto string, a model.Addon, e *model.AddonExposure) (string, string) {
	protos := addonProtocols(proto)
	var tcpOK, udpOK *bool
	genericUDP := false
	var details []string
	for _, pr := range protos {
		switch pr {
		case "tcp":
			ok, detail := probeTCP(host, port, 6*time.Second)
			tcpOK = &ok
			details = append(details, "tcp: "+detail)
		case "udp":
			if dnsExpected(a, e) {
				ok, detail := probeDNS(host, port, 4*time.Second)
				udpOK = &ok
				details = append(details, "udp: "+detail)
			} else {
				genericUDP = true
				details = append(details, "udp: routed, generic UDP payload probe not possible")
			}
		}
	}
	detail := strings.Join(details, "; ")
	if tcpOK != nil && !*tcpOK {
		return verifyFail, detail
	}
	if udpOK != nil && !*udpOK {
		return verifyFail, detail
	}
	if tcpOK == nil && udpOK == nil {
		return verifyWarn, detail
	}
	if genericUDP {
		return verifyWarn, detail
	}
	if tcpOK != nil && *tcpOK {
		return verifyOK, detail
	}
	if udpOK != nil && *udpOK {
		return verifyOK, detail
	}
	return verifyWarn, detail
}

func dnsExpected(a model.Addon, e *model.AddonExposure) bool {
	if e != nil {
		if e.TargetPort == 53 || e.TargetPort == 5353 {
			return true
		}
		if strings.Contains(strings.ToLower(e.Name), "dns") {
			return true
		}
	}
	switch strings.ToLower(a.Engine) {
	case "coredns", "blocky", "adguardhome", "dnsproxy":
		return true
	}
	return false
}

func probeTCP(host string, port int, timeout time.Duration) (bool, string) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false, "connect " + addr + " failed: " + err.Error()
	}
	_ = conn.Close()
	return true, "TCP connect to " + addr + " ok"
}

func probeHTTPURL(rawURL string, timeout time.Duration) (bool, string) {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(rawURL)
	if err != nil {
		return false, "request failed: " + err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	if resp.StatusCode >= 500 {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return true, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

func probeTLSExposure(domain, alpn string, timeout time.Duration) (bool, string) {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: timeout}, "tcp", net.JoinHostPort(domain, "443"), &tls.Config{
		ServerName: domain,
		NextProtos: []string{alpn},
		MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		return false, fmt.Sprintf("TLS handshake to %s:443 failed: %v", domain, err)
	}
	defer conn.Close()
	if got := conn.ConnectionState().NegotiatedProtocol; got != alpn {
		return false, fmt.Sprintf("TLS connected but ALPN negotiated %q (wanted %q)", got, alpn)
	}
	return true, fmt.Sprintf("TLS handshake ok: SNI=%s ALPN=%s", domain, alpn)
}

func probeDNS(host string, port int, timeout time.Duration) (bool, string) {
	query := []byte{
		0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0,
		0x00, 0x01, 0x00, 0x01,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("udp", addr, timeout)
	if err != nil {
		return false, "UDP dial " + addr + " failed: " + err.Error()
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(query); err != nil {
		return false, "DNS query write failed: " + err.Error()
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		return false, "DNS query to " + addr + " failed: " + err.Error()
	}
	if n < 12 || buf[0] != 0x12 || buf[1] != 0x34 {
		return false, "invalid DNS response from " + addr
	}
	rcode := buf[3] & 0x0f
	return true, fmt.Sprintf("DNS response from %s (rcode=%d)", addr, rcode)
}

// ---- default (legacy single-port) exposure verification ----

func (s *Server) verifyDefaultExposureChecks(a model.Addon) []VerifyCheck {
	var checks []VerifyCheck
	add := func(name, status, detail string) {
		checks = append(checks, VerifyCheck{Name: name, Status: status, Detail: detail})
	}
	active := s.bridges != nil && s.bridges.active(a.ID)
	if active {
		add("bridge", verifyOK, fmt.Sprintf("127.0.0.1:%d -> phone :%d", a.BridgePort, addonTargetPort(a)))
	} else {
		add("bridge", verifyFail, "bridge listener is not active")
	}
	// Route in tunnel-client.json.
	status, detail := s.checkDefaultExposureRoute(a)
	add("tunnel-client route", status, detail)

	if a.PublicExposed && a.BridgePort > 0 {
		pub := addonPublicPort(a)
		host := publicHostForAddon(s, a)
		if host == "" {
			add("public probe", verifySkip, "no public hostname configured")
		} else {
			pstatus, pdetail := probePortExposure(host, pub, addonPublicProto(a), a, nil)
			add("public probe", pstatus, pdetail)
		}
	}
	return checks
}

func (s *Server) checkDefaultExposureRoute(a model.Addon) (string, string) {
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, tunnelClientFile))
	if err != nil {
		if os.IsNotExist(err) {
			if _, hasTG := s.loadTunnelGateCreds(); hasTG {
				return verifyFail, tunnelClientFile + " is missing while tunnel-gate is configured"
			}
			return verifySkip, tunnelClientFile + " not present (LAN/Cloudflare mode)"
		}
		return verifyFail, "read tunnel-client.json: " + err.Error()
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return verifyFail, "parse tunnel-client.json: " + err.Error()
	}
	pub := addonPublicPort(a)
	wantTarget := fmt.Sprintf("127.0.0.1:%d", a.BridgePort)
	var missing []string
	for _, proto := range addonProtocols(addonPublicProto(a)) {
		var routes []tunnelPortRoute
		if proto == "udp" {
			routes = decodePortRoutes(doc["udp"])
		} else {
			routes = decodePortRoutes(doc["tcp"])
		}
		found := false
		for _, rt := range routes {
			if rt.PublicPort == pub && rt.Target == wantTarget {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, proto)
		}
	}
	if len(missing) > 0 {
		return verifyFail, fmt.Sprintf("missing %s route for public :%d -> %s", strings.Join(missing, "/"), pub, wantTarget)
	}
	return verifyOK, fmt.Sprintf("public :%d -> %s (%s)", pub, wantTarget, addonPublicProto(a))
}
