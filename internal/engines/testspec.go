package engines

import (
	"sort"
	"strings"
	"sync"
)

// TestSpec is the per-engine verification manifest: how the catalogue entry is
// tested, which runtime dependencies it needs and what kind of probe applies.
// The catalogue audit test validates every spec, and CI/smoke runners can read
// it via the API to group work.
type TestSpec struct {
	Tier       string      `json:"tier"`               // static | binary | package | container | embedded | manual
	Probe      string      `json:"probe,omitempty"`    // http | tcp | udp | dns | file | none
	Requires   []string    `json:"requires,omitempty"` // postgres, redis, sqlite, container-runtime, package-manager
	Manual     bool        `json:"manual,omitempty"`
	Notes      string      `json:"notes,omitempty"`
	ExtraPorts []ExtraPort `json:"extraPorts,omitempty"`
}

var (
	testMetaMu sync.Mutex
	// testOverrides annotates entries that need special handling or useful
	// documentation beyond what can be inferred from their runtime shape.
	testOverrides = map[string]TestSpec{
		"adguardhome": {
			Tier: "binary", Probe: "http", Manual: true,
			Notes: "First-run web wizard configures DNS; DNS listens on 5353 (53 needs root).",
		},
		"coredns":         {Tier: "binary", Probe: "dns", Notes: "UDP+TCP DNS on 5353; HTTP health on allocated port."},
		"blocky":          {Tier: "binary", Probe: "dns", Notes: "DNS on 5353; HTTP API on allocated port."},
		"dnsproxy":        {Tier: "binary", Probe: "dns", Notes: "DNS proxy on allocated port; verify upstream DoH config."},
		"miniflux":        {Tier: "binary", Probe: "http", Requires: []string{"postgres"}, Notes: "Requires a PostgreSQL DATABASE_URL."},
		"listmonk":        {Tier: "binary", Probe: "http", Requires: []string{"postgres"}, Notes: "Requires a PostgreSQL DATABASE_URL."},
		"nebula":          {Tier: "binary", Probe: "tcp", Manual: true, Notes: "Needs certs in config.yml; TUN disabled for non-root."},
		"sing-box":        {Tier: "binary", Probe: "tcp", Notes: "Userspace mixed proxy on loopback; edit config.json for rules."},
		"xray":            {Tier: "binary", Probe: "tcp", Notes: "HTTP inbound on loopback; edit config.json for full routing."},
		"postgres":        {Tier: "package", Probe: "tcp", Notes: "Live integration tests with portable PostgreSQL."},
		"redis":           {Tier: "package", Probe: "tcp", Notes: "Live integration tests with portable Redis."},
		"mariadb":         {Tier: "package", Probe: "tcp"},
		"influxdb":        {Tier: "package", Probe: "http"},
		"sqlite":          {Tier: "embedded", Probe: "file"},
		"duckdb":          {Tier: "embedded", Probe: "file"},
		"rclone":          {Tier: "binary", Probe: "http", Notes: "S3 object storage over HTTP."},
		"prometheus":      {Tier: "binary", Probe: "http", Notes: "Metrics server; verify prometheus.yml and /-/healthy."},
		"mosquitto":       {Tier: "package", Probe: "tcp", Notes: "MQTT broker on allocated port."},
		"nats":            {Tier: "binary", Probe: "tcp"},
		"etcd":            {Tier: "binary", Probe: "http", Notes: "Peer port 2380 is fixed; one etcd per phone."},
		"meilisearch":     {Tier: "binary", Probe: "http", Notes: "Large binary (~350 MB)."},
		"gitea":           {Tier: "binary", Probe: "http"},
		"step-ca":         {Tier: "binary", Probe: "http", Manual: true, Notes: "Requires a operator-initialized config/ca.json and key material under the data directory."},
		"pushbits":        {Tier: "binary", Probe: "http", Manual: true, Notes: "Requires an external Matrix homeserver account for login."},
		"online3dviewer":  {Tier: "static", Probe: "http", Manual: true, Notes: "Upstream release only ships the embedding library (o3dv.zip); the website build artifacts are not published as an archive."},
		"cloudflare-ddns": {Tier: "container", Probe: "tcp", Manual: true, Notes: "Requires a Cloudflare API token and domain configuration."},
		"derper":          {Tier: "container", Probe: "tcp", Manual: true, Notes: "Requires TLS certificate/key for the configured DERP domain in the data directory."},
	}
)

func inferTestSpec(e *Engine) TestSpec {
	spec := TestSpec{ExtraPorts: append([]ExtraPort(nil), e.ExtraPorts...)}
	if e.Requires != nil {
		spec.Requires = append(spec.Requires, e.Requires...)
	}
	switch {
	case e.Embedded:
		spec.Tier = "embedded"
		spec.Probe = "file"
	case e.Runtime == "static":
		spec.Tier = "static"
		spec.Probe = "http"
	case e.Runtime == "container":
		spec.Tier = "container"
		spec.Probe = "http"
		if !e.Ingress || e.HealthPath == "" && e.Service && !e.Ingress {
			spec.Probe = "tcp"
		}
		spec.Requires = append(spec.Requires, "container-runtime")
	case e.Service:
		if e.Install != nil {
			spec.Tier = "binary"
		} else {
			spec.Tier = "package"
			spec.Requires = append(spec.Requires, "package-manager")
		}
		if e.Ingress {
			spec.Probe = "http"
		} else {
			spec.Probe = "tcp"
		}
	case e.Kind == KindObjectStore:
		spec.Tier = "binary"
		spec.Probe = "http"
	case e.Install != nil:
		spec.Tier = "binary"
		spec.Probe = "tcp"
	default:
		spec.Tier = "package"
		spec.Requires = append(spec.Requires, "package-manager")
		spec.Probe = "tcp"
	}
	if e.HealthPath != "" && spec.Probe == "tcp" {
		spec.Probe = "http"
	}
	// DNS-style services with an explicit DNS extra port get the protocol-aware
	// probe even when they have no HTTP ingress.
	for _, ep := range e.ExtraPorts {
		if ep.Port == 53 || ep.Port == 5353 || strings.EqualFold(ep.Label, "DNS") {
			if spec.Probe == "tcp" || spec.Probe == "http" {
				// Keep http for web-ingress services; otherwise verify DNS.
				if !e.Ingress {
					spec.Probe = "dns"
				}
			}
		}
	}
	spec.Requires = mergeUnique(nil, spec.Requires)
	return spec
}

func testSpecFor(e *Engine) TestSpec {
	spec := inferTestSpec(e)
	if ov, ok := testOverrides[e.ID]; ok {
		if ov.Tier != "" {
			spec.Tier = ov.Tier
		}
		if ov.Probe != "" {
			spec.Probe = ov.Probe
		}
		if ov.Notes != "" {
			spec.Notes = ov.Notes
		}
		if ov.Manual {
			spec.Manual = true
		}
		spec.Requires = mergeUnique(spec.Requires, ov.Requires)
		if ov.ExtraPorts != nil {
			spec.ExtraPorts = append([]ExtraPort(nil), ov.ExtraPorts...)
		}
	}
	// Drop "package-manager" when an explicit override chose a static/binary
	// tier but inference had guessed package.
	if spec.Tier == "binary" || spec.Tier == "static" || spec.Tier == "container" || spec.Tier == "embedded" {
		filtered := spec.Requires[:0]
		for _, req := range spec.Requires {
			if req != "package-manager" {
				filtered = append(filtered, req)
			}
		}
		spec.Requires = filtered
	}
	sort.Strings(spec.Requires)
	return spec
}

func ensureTestMetadata() {
	testMetaMu.Lock()
	defer testMetaMu.Unlock()
	for id, e := range registry {
		if e.Test == nil {
			spec := testSpecFor(e)
			e.Test = &spec
		}
		_ = id
	}
}

func mergeUnique(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, v := range list {
			v = strings.TrimSpace(v)
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	return out
}
