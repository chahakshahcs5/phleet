package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"phleet/internal/agentproto"
	"phleet/internal/engines"
	"phleet/internal/model"
)

type addonExposureView struct {
	model.AddonExposure
	Endpoint string `json:"endpoint,omitempty"`
	Active   bool   `json:"active"`
}

type exposureBody struct {
	Name        *string `json:"name"`
	Kind        *string `json:"kind"`
	Protocol    *string `json:"protocol"`
	TargetPort  *int    `json:"targetPort"`
	PublicPort  *int    `json:"publicPort"`
	BindIP      *string `json:"bindIp"`
	Domain      *string `json:"domain"`
	ALPN        *string `json:"alpn"`
	TLSMode     *string `json:"tlsMode"`
	IPAllowlist *string `json:"ipAllowlist"`
	Enabled     *bool   `json:"enabled"`
}

var reservedHTTPALPN = map[string]bool{
	"h2": true, "h3": true, "http/1.1": true, "http/1.0": true, "acme-tls/1": true,
}

func normalizeExposureKind(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "port":
		return "port", nil
	case "tls":
		return "tls", nil
	default:
		return "", errors.New("exposure kind must be port or tls")
	}
}

func normalizeExposureProto(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "tcp":
		return "tcp", nil
	case "udp":
		return "udp", nil
	case "both":
		return "both", nil
	default:
		return "", errors.New("protocol must be tcp, udp, or both")
	}
}

func normalizeTLSMode(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "terminate":
		return "terminate", nil
	case "passthrough":
		return "passthrough", nil
	default:
		return "", errors.New("tlsMode must be terminate or passthrough")
	}
}

func normalizeALPN(v string) (string, error) {
	alpn := strings.ToLower(strings.TrimSpace(v))
	if alpn == "" {
		return "", errors.New("alpn is required for a TLS exposure (e.g. postgresql, redis, dot, tg-tcp)")
	}
	if len(alpn) > 32 || reservedHTTPALPN[alpn] {
		return "", fmt.Errorf("alpn %q is reserved for HTTPS/ACME", v)
	}
	for _, r := range alpn {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return "", fmt.Errorf("alpn %q contains unsupported characters", v)
		}
	}
	return alpn, nil
}

func (s *Server) exposureView(e model.AddonExposure, a model.Addon) addonExposureView {
	v := addonExposureView{AddonExposure: e}
	if s.bridges != nil {
		v.Active = s.bridges.activeExposure(e.ID)
	}
	if e.Kind == "tls" {
		v.Endpoint = e.Domain
		return v
	}
	host := a.Hostname
	if host == "" {
		_, host = s.Edge()
	}
	if host == "" {
		host = "127.0.0.1"
	}
	pub := e.PublicPort
	if pub <= 0 {
		pub = e.BridgePort
	}
	v.Endpoint = fmt.Sprintf("%s:%d", host, pub)
	return v
}

func (s *Server) exposureDomainTaken(domain, excludeID string) bool {
	domain = normalizeHost(domain)
	exposures, err := s.st.ListAllAddonExposures()
	if err == nil {
		for _, e := range exposures {
			if e.ID == excludeID || e.Kind != "tls" {
				continue
			}
			if normalizeHost(e.Domain) == domain {
				return true
			}
		}
	}
	if _, err := s.st.GetProjectByHostname(domain); err == nil {
		return true
	}
	if _, err := s.st.GetAddonByHostname(domain); err == nil {
		return true
	}
	return s.isPanelHost(domain)
}

func (s *Server) uniqueTLSExposureDomain(a model.Addon) (string, error) {
	base := s.BaseDomain()
	if base == "" {
		return "", errors.New("TLS exposures require direct edge mode with a configured base domain")
	}
	for i := 1; i <= 50; i++ {
		cand := formatResourceHost("tls-", a.Owner, a.Slug, base, s.OwnerPrefix(), i)
		if !s.isPanelHost(cand) && !s.exposureDomainTaken(cand, "") {
			return cand, nil
		}
	}
	return "", errors.New("could not find a free TLS exposure hostname")
}

func (s *Server) normalizeExposureDomain(a model.Addon, raw, excludeID string) (string, error) {
	domain := normalizeHost(raw)
	if domain == "" {
		return s.uniqueTLSExposureDomain(a)
	}
	base := s.BaseDomain()
	if base == "" {
		return "", errors.New("TLS exposures require direct edge mode with a configured base domain")
	}
	if !hostnamePattern.MatchString(domain) || domain == "localhost" || isPrivateHost(domain) {
		return "", errors.New("domain must be a valid public hostname")
	}
	if domain == base || !strings.HasSuffix(domain, "."+base) {
		return "", fmt.Errorf("domain must be a single-level subdomain of %s (for the wildcard certificate)", base)
	}
	if label := strings.TrimSuffix(domain, "."+base); strings.Contains(label, ".") {
		return "", fmt.Errorf("domain must be a single-level subdomain of %s (for the wildcard certificate)", base)
	}
	if s.exposureDomainTaken(domain, excludeID) {
		return "", errors.New("domain is already used by another workload or exposure")
	}
	return domain, nil
}

// ---- tunnel-gate TLS route reconciliation ----

type tunnelGateTLSRule struct {
	Domain string `json:"domain"`
	ALPN   string `json:"alpn"`
	Mode   string `json:"mode"`
}

func (s *Server) desiredGatewayTLSRules() []tunnelGateTLSRule {
	exposures, err := s.st.ListAllAddonExposures()
	if err != nil {
		return nil
	}
	rules := make([]tunnelGateTLSRule, 0)
	for _, e := range exposures {
		if e.Kind != "tls" || !e.Enabled || e.Domain == "" || e.ALPN == "" {
			continue
		}
		mode := e.TLSMode
		if mode == "" {
			mode = "terminate"
		}
		rules = append(rules, tunnelGateTLSRule{Domain: normalizeHost(e.Domain), ALPN: strings.ToLower(e.ALPN), Mode: mode})
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Domain != rules[j].Domain {
			return rules[i].Domain < rules[j].Domain
		}
		return rules[i].ALPN < rules[j].ALPN
	})
	return rules
}

// syncTunnelGateTLSRoutes pushes the app's authorized TLS SNI/ALPN routes to
// tunnel-gate via the app-scoped PATCH /api/me endpoint.
func (s *Server) syncTunnelGateTLSRoutes() error {
	creds, ok := s.loadTunnelGateCreds()
	if !ok {
		return errors.New("tunnel-gate credentials are not configured")
	}
	rules := s.desiredGatewayTLSRules()
	body, err := json.Marshal(map[string]any{"tlsRoutes": rules})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPatch, creds.BaseURL+"/api/me", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tunnel-App", creds.AppID)
	req.Header.Set("Authorization", "Bearer "+creds.Secret)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("tunnel-gate tls routes: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		var er struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &er)
		if er.Error != "" {
			return fmt.Errorf("tunnel-gate tls routes: %s", er.Error)
		}
		return fmt.Errorf("tunnel-gate tls routes HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	// Verify the gateway actually stored the rules. Older tunnel-gate builds
	// ignored unknown PATCH /api/me fields and returned 200, which would leave
	// tunnel-client advertising unauthorized routes after reconnect.
	var out struct {
		App struct {
			TLSRules []tunnelGateTLSRule `json:"tlsRoutes"`
		} `json:"app"`
	}
	if err := json.Unmarshal(raw, &out); err == nil {
		got := out.App.TLSRules
		sort.Slice(got, func(i, j int) bool {
			if got[i].Domain != got[j].Domain {
				return got[i].Domain < got[j].Domain
			}
			return got[i].ALPN < got[j].ALPN
		})
		if len(got) != len(rules) {
			return errors.New("tunnel-gate did not accept self-service TLS routes; upgrade tunnel-gate")
		}
		for i := range got {
			if got[i].Domain != rules[i].Domain || got[i].ALPN != rules[i].ALPN || got[i].Mode != rules[i].Mode {
				return errors.New("tunnel-gate returned different TLS routes than requested")
			}
		}
	}
	return nil
}

// ---- exposure port leasing helpers ----

func (s *Server) exposurePortStillHeld(excludeExposureID, proto string, port int) bool {
	if port <= 0 {
		return false
	}
	if addons, err := s.st.ListAddons(); err == nil {
		for _, a := range addons {
			if !a.PublicExposed || addonPublicPort(a) != port {
				continue
			}
			for _, pr := range addonProtocols(addonPublicProto(a)) {
				if pr == proto {
					return true
				}
			}
		}
	}
	if exposures, err := s.st.ListAllAddonExposures(); err == nil {
		for _, e := range exposures {
			if e.ID == excludeExposureID || e.Kind != "port" || !e.Enabled || e.PublicPort != port {
				continue
			}
			for _, pr := range addonProtocols(e.Protocol) {
				if pr == proto {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) releaseExposureLease(e model.AddonExposure) {
	if e.Kind != "port" || e.PublicPort <= 0 {
		return
	}
	_, hasTG := s.loadTunnelGateCreds()
	if !hasTG {
		return
	}
	for _, proto := range addonProtocols(e.Protocol) {
		if !s.exposurePortStillHeld(e.ID, proto, e.PublicPort) {
			s.releaseTunnelPort(proto, e.PublicPort)
		}
	}
}

func (s *Server) leaseExposurePort(a model.Addon, proto string, requested int, bindIP string) (int, string, error) {
	if _, hasTG := s.loadTunnelGateCreds(); !hasTG {
		// Without tunnel-gate the bridge port itself is the LAN endpoint.
		return 0, bindIP, nil
	}
	want := requested
	if want == 0 {
		want = s.lookupPinnedPort(proto, a.Slug, a.Name, a.Engine, a.ID)
	}
	if want > 0 && bindIP == "" {
		if inUse, hasOther := s.inUseBindIPsForPort(a.ID, proto, want); hasOther {
			ip, err := s.requestTunnelBindIP(proto, want, inUse)
			if err != nil {
				return 0, "", err
			}
			bindIP = ip
		}
	}
	leased, err := s.leaseTunnelProtocols(proto, want)
	if err != nil {
		return 0, "", err
	}
	return leased, bindIP, nil
}

// ---- agent extra ports sync ----

func (s *Server) addonExtraPortTargets(a model.Addon) []int {
	seen := map[int]bool{}
	out := []int{}
	add := func(p int) {
		if p > 0 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	// A primary exposure may point at a different loopback port via
	// publicTargetPort; that port also needs to be on the agent allowlist.
	if a.PublicTargetPort > 0 {
		add(a.PublicTargetPort)
	}
	if eng, ok := engines.Get(a.Engine); ok {
		for _, ep := range eng.ExtraPorts {
			add(ep.Port)
		}
	}
	if list, err := s.st.ListAddonExposures(a.ID); err == nil {
		for _, e := range list {
			if e.Enabled {
				add(e.TargetPort)
			}
		}
	}
	sort.Ints(out)
	return out
}

func (s *Server) syncAddonExtraPorts(a model.Addon) {
	for _, pl := range s.addonPlacements(a.ID) {
		if s.hub.Online(pl.ServerID) {
			s.syncAddonExtraPortsTo(a, pl.ServerID)
		}
	}
}

func (s *Server) addonPlacements(addonID string) []model.AddonPlacement {
	placements, err := s.st.ListAddonPlacements(addonID)
	if err != nil {
		return nil
	}
	return placements
}

func (s *Server) syncAddonExtraPortsTo(a model.Addon, serverID string) {
	if !s.hub.Online(serverID) {
		return
	}
	extra := s.addonExtraPortTargets(a)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.hub.Call(ctx, serverID, agentproto.TypeAddonPorts, agentproto.AddonPortsRequest{
		AddonID:    a.ID,
		Slug:       a.Slug,
		ExtraPorts: extra,
	})
	if err != nil {
		s.log.Warn("sync addon extra ports", "addon", a.Slug, "server", serverID, "err", err)
	}
}

func (s *Server) startAddonBridges(a model.Addon) {
	if s.bridges == nil {
		return
	}
	_ = s.bridges.start(a)
	if list, err := s.st.ListAddonExposures(a.ID); err == nil {
		for _, e := range list {
			if err := s.bridges.startExposure(a, e); err != nil {
				s.log.Warn("start addon exposure bridge", "exposure", e.ID, "err", err)
			}
		}
	}
}

// ---- HTTP handlers ----

func (s *Server) handleListExposures(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		list, err := s.st.ListAddonExposures(a.ID)
		if err != nil {
			apiErr(w, 500, err)
			return
		}
		out := make([]addonExposureView, 0, len(list))
		for _, e := range list {
			out = append(out, s.exposureView(e, a))
		}
		writeJSON(w, 200, map[string]any{"exposures": out})
	}
}

func validateExposureTargetPort(v int) error {
	if v <= 0 || v > 65535 {
		return errors.New("target port must be between 1 and 65535")
	}
	return nil
}

func validateExposurePublicPort(v int) error {
	if v < 0 || v > 65535 {
		return errors.New("public port must be between 1 and 65535 (or 0 for auto)")
	}
	return nil
}

func (s *Server) handleCreateExposure(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		eng, okEng := engines.Get(a.Engine)
		if !okEng || eng.Embedded {
			apiErr(w, 409, errors.New("embedded engines have no network service to expose"))
			return
		}
		var body exposureBody
		if err := readJSON(r, &body, 1<<16); err != nil {
			apiErr(w, 400, err)
			return
		}
		kind := "port"
		if body.Kind != nil {
			k, err := normalizeExposureKind(*body.Kind)
			if err != nil {
				apiErr(w, 400, err)
				return
			}
			kind = k
		}
		name := ""
		if body.Name != nil {
			name = strings.TrimSpace(*body.Name)
		}
		targetPort := a.Port
		if body.TargetPort != nil && *body.TargetPort > 0 {
			targetPort = *body.TargetPort
		}
		if err := validateExposureTargetPort(targetPort); err != nil {
			apiErr(w, 400, err)
			return
		}
		allow := ""
		if body.IPAllowlist != nil {
			allow = strings.TrimSpace(*body.IPAllowlist)
			if err := validateIPAllowlist(allow); err != nil {
				apiErr(w, 400, err)
				return
			}
		}
		enabled := true
		if body.Enabled != nil {
			enabled = *body.Enabled
		}
		now := time.Now().Unix()
		e := model.AddonExposure{
			ID: uuid.NewString(), AddonID: a.ID, Name: name, Kind: kind,
			TargetPort: targetPort, IPAllowlist: allow, Enabled: enabled,
			CreatedAt: now, UpdatedAt: now,
		}
		bridgePort, err := s.allocateBridgePort()
		if err != nil {
			apiErr(w, 409, err)
			return
		}
		e.BridgePort = bridgePort

		switch kind {
		case "port":
			proto := "tcp"
			if body.Protocol != nil {
				pr, err := normalizeExposureProto(*body.Protocol)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
				proto = pr
			}
			if body.PublicPort != nil {
				if err := validateExposurePublicPort(*body.PublicPort); err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			bindIP := ""
			if body.BindIP != nil {
				ips, err := parseAddonBindIPs(*body.BindIP)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
				if len(ips) > 0 && ips[0] != "" {
					bindIP = strings.Join(ips, ",")
				}
			}
			e.Protocol = proto
			e.BindIP = bindIP
			if enabled {
				want := 0
				if body.PublicPort != nil {
					want = *body.PublicPort
				}
				leased, resolvedBindIP, lerr := s.leaseExposurePort(a, proto, want, bindIP)
				if lerr != nil {
					apiErr(w, http.StatusBadGateway, lerr)
					return
				}
				e.PublicPort = leased
				e.BindIP = resolvedBindIP
			}
		case "tls":
			if _, hasTG := s.loadTunnelGateCreds(); !hasTG {
				apiErr(w, 409, errors.New("TLS exposures require tunnel-gate (direct edge mode) credentials"))
				return
			}
			alpn := ""
			if body.ALPN != nil {
				alpn, err = normalizeALPN(*body.ALPN)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			if alpn == "" {
				apiErr(w, 400, errors.New("alpn is required for a TLS exposure"))
				return
			}
			mode := "terminate"
			if body.TLSMode != nil {
				mode, err = normalizeTLSMode(*body.TLSMode)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			domain := ""
			if body.Domain != nil {
				domain, err = s.normalizeExposureDomain(a, *body.Domain, "")
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			} else {
				domain, err = s.uniqueTLSExposureDomain(a)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			e.Protocol = "tcp"
			e.Domain = domain
			e.ALPN = alpn
			e.TLSMode = mode
		}

		if err := s.st.CreateAddonExposure(e); err != nil {
			s.releaseExposureLease(e)
			apiErr(w, 500, err)
			return
		}
		// For TLS routes the gateway must authorize the route before
		// tunnel-client advertises it.
		if kind == "tls" {
			if enabled {
				if gerr := s.syncTunnelGateTLSRoutes(); gerr != nil {
					_ = s.st.DeleteAddonExposure(e.ID)
					apiErr(w, http.StatusBadGateway, gerr)
					return
				}
			}
		}
		if enabled && s.bridges != nil {
			if berr := s.bridges.startExposure(a, e); berr != nil {
				_ = s.st.DeleteAddonExposure(e.ID)
				s.releaseExposureLease(e)
				if kind == "tls" {
					_ = s.syncTunnelGateTLSRoutes()
				}
				apiErr(w, 500, berr)
				return
			}
		}
		s.syncTunnelClient()
		s.syncAddonExtraPorts(a)
		kindLabel := "addon"
		if a.Service {
			kindLabel = "service"
		}
		_ = s.st.AddEvent("ui", kindLabel+".exposure.create", a.ID, fmt.Sprintf("%s %s:%d", kind, e.Protocol, e.PublicPort))
		writeJSON(w, 201, map[string]any{"exposure": s.exposureView(e, a)})
	}
}

func (s *Server) handleUpdateExposure(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		e, err := s.st.GetAddonExposure(r.PathValue("exposureId"))
		if err != nil || e.AddonID != a.ID {
			apiErr(w, 404, errors.New("exposure not found"))
			return
		}
		var body exposureBody
		if err := readJSON(r, &body, 1<<16); err != nil {
			apiErr(w, 400, err)
			return
		}
		old := e
		if body.Name != nil {
			e.Name = strings.TrimSpace(*body.Name)
		}
		if body.TargetPort != nil {
			if err := validateExposureTargetPort(*body.TargetPort); err != nil {
				apiErr(w, 400, err)
				return
			}
			e.TargetPort = *body.TargetPort
		}
		if body.IPAllowlist != nil {
			allow := strings.TrimSpace(*body.IPAllowlist)
			if err := validateIPAllowlist(allow); err != nil {
				apiErr(w, 400, err)
				return
			}
			e.IPAllowlist = allow
		}
		if body.Enabled != nil {
			e.Enabled = *body.Enabled
		}
		reconcilePort := false
		portWasEnabled := old.Enabled
		switch e.Kind {
		case "port":
			newProto := old.Protocol
			if body.Protocol != nil {
				pr, err := normalizeExposureProto(*body.Protocol)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
				newProto = pr
			}
			bindIP := old.BindIP
			if body.BindIP != nil {
				ips, err := parseAddonBindIPs(*body.BindIP)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
				bindIP = ""
				if len(ips) > 0 && ips[0] != "" {
					bindIP = strings.Join(ips, ",")
				}
			}
			requested := e.PublicPort
			explicitPort := false
			if body.PublicPort != nil {
				if err := validateExposurePublicPort(*body.PublicPort); err != nil {
					apiErr(w, 400, err)
					return
				}
				requested = *body.PublicPort
				explicitPort = true
			}
			protoChanged := newProto != old.Protocol
			portChanged := explicitPort && requested != old.PublicPort
			if (!e.Enabled && portWasEnabled) || (e.Enabled && !portWasEnabled) || protoChanged || portChanged {
				reconcilePort = true
			}
			e.Protocol = newProto
			e.BindIP = bindIP
			if reconcilePort {
				if old.PublicPort > 0 {
					s.releaseExposureLease(old)
				}
				e.PublicPort = 0
				if e.Enabled {
					leased, resolvedBindIP, lerr := s.leaseExposurePort(a, e.Protocol, requested, e.BindIP)
					if lerr != nil {
						// Try to restore the previous lease.
						if old.Enabled {
							if restored, rbind, rerr := s.leaseExposurePort(a, old.Protocol, old.PublicPort, old.BindIP); rerr == nil {
								old.PublicPort = restored
								old.BindIP = rbind
							}
						}
						apiErr(w, http.StatusBadGateway, lerr)
						return
					}
					e.PublicPort = leased
					e.BindIP = resolvedBindIP
				}
			}
		case "tls":
			alpn := old.ALPN
			if body.ALPN != nil {
				alpn, err = normalizeALPN(*body.ALPN)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			mode := old.TLSMode
			if body.TLSMode != nil {
				mode, err = normalizeTLSMode(*body.TLSMode)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			domain := old.Domain
			if body.Domain != nil {
				domain, err = s.normalizeExposureDomain(a, *body.Domain, e.ID)
				if err != nil {
					apiErr(w, 400, err)
					return
				}
			}
			e.ALPN = alpn
			e.TLSMode = mode
			e.Domain = domain
		}
		e.UpdatedAt = time.Now().Unix()
		if err := s.st.UpdateAddonExposure(e); err != nil {
			apiErr(w, 500, err)
			return
		}
		if e.Kind == "tls" {
			if gerr := s.syncTunnelGateTLSRoutes(); gerr != nil {
				_ = s.st.UpdateAddonExposure(old)
				apiErr(w, http.StatusBadGateway, gerr)
				return
			}
		}
		if e.Enabled && s.bridges != nil {
			if berr := s.bridges.startExposure(a, e); berr != nil {
				s.log.Warn("restart exposure bridge", "exposure", e.ID, "err", berr)
			}
		} else if !e.Enabled && s.bridges != nil {
			s.bridges.stopKey(exposureKey(e.ID))
		}
		s.syncTunnelClient()
		s.syncAddonExtraPorts(a)
		writeJSON(w, 200, map[string]any{"exposure": s.exposureView(e, a)})
	}
}

func (s *Server) handleDeleteExposure(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		e, err := s.st.GetAddonExposure(r.PathValue("exposureId"))
		if err != nil || e.AddonID != a.ID {
			apiErr(w, 404, errors.New("exposure not found"))
			return
		}
		if s.bridges != nil {
			s.bridges.stopKey(exposureKey(e.ID))
		}
		if err := s.st.DeleteAddonExposure(e.ID); err != nil {
			apiErr(w, 500, err)
			return
		}
		if e.Kind == "tls" {
			if gerr := s.syncTunnelGateTLSRoutes(); gerr != nil {
				_ = s.st.CreateAddonExposure(e)
				if e.Enabled && s.bridges != nil {
					_ = s.bridges.startExposure(a, e)
				}
				apiErr(w, http.StatusBadGateway, gerr)
				return
			}
		}
		s.releaseExposureLease(e)
		s.syncTunnelClient()
		s.syncAddonExtraPorts(a)
		kindLabel := "addon"
		if a.Service {
			kindLabel = "service"
		}
		_ = s.st.AddEvent("ui", kindLabel+".exposure.delete", a.ID, e.Name)
		writeJSON(w, 200, map[string]any{"ok": true})
	}
}
