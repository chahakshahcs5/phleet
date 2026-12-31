package svccatalog

import (
	"fmt"
	"strconv"
	"strings"

	"phleet/internal/enginecfg"
)

func init() {
	register(
		Spec{
			ID:          "adguardhome",
			Name:        "AdGuard Home",
			Summary:     "Network-wide DNS ad and tracker blocker (NextDNS / Pi-hole alternative; use DNS port 5353 on non-root phones).",
			Category:    "networking",
			Subcategory: "dns",
			Website:     "https://adguard.com/en/adguard-home/overview.html",
			Source:      "https://github.com/AdguardTeam/AdGuardHome",
			Icon:        "shield",
			Version:     "v1.0.3",
			Binaries:    []string{"AdGuardHome"},
			MinRAMMB:    48,
			DefaultPort: 3000,
			ExtraPorts:  []ExtraPort{{Port: 5353, Proto: "both", Label: "DNS"}},
			StopTimeout: 20,
			EnvKey:      "ADGUARDHOME_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "AdGuardHome",
				Arm64:   "https://github.com/AdguardTeam/AdGuardHome/releases/download/v1.0.3/AdGuardHome_linux_arm64.tar.gz",
				Amd64:   "https://github.com/AdguardTeam/AdGuardHome/releases/download/v1.0.3/AdGuardHome_linux_amd64.tar.gz",
				Pattern: "AdGuardHome",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/work")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec AdGuardHome --no-check-update -w %s -c %s --web-addr 127.0.0.1:%d",
					shq(p.DataDir+"/work"), shq(p.DataDir+"/AdGuardHome.yaml"), port(p))
			},
		},
		Spec{
			ID:          "caddy",
			Name:        "Caddy",
			Summary:     "Fast HTTP file server and reverse proxy configured with an editable Caddyfile inside the service data directory.",
			Category:    "networking",
			Subcategory: "reverse-proxy",
			Website:     "https://caddyserver.com",
			Source:      "https://github.com/caddyserver/caddy",
			Icon:        "shield",
			Version:     "v2.11.9",
			Binaries:    []string{"caddy"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "CADDY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "caddy",
				Arm64:   "https://github.com/caddyserver/caddy/releases/download/v2.11.9/caddy_2.11.9_linux_arm64.tar.gz",
				Amd64:   "https://github.com/caddyserver/caddy/releases/download/v2.11.9/caddy_2.11.9_linux_amd64.tar.gz",
				Pattern: "caddy",
			},
			ConfigFiles: []enginecfg.ConfigFile{{
				Path:        "Caddyfile",
				Label:       "Caddyfile",
				Description: "Caddy site configuration. The listener port and data directory are filled in automatically.",
				Template: `{
  admin off
}
http://127.0.0.1:<% .Port %> {
  root * <% .DataDir %>/www
  file_server browse
}
`,
			}},
			Init: caddyInit,
			Run:  caddyRun,
		},
		Spec{
			ID:          "traefik",
			Name:        "Traefik",
			Summary:     "Cloud-native reverse proxy and router with web dashboard and watched dynamic YAML directory.",
			Category:    "networking",
			Subcategory: "reverse-proxy",
			Website:     "https://traefik.io",
			Source:      "https://github.com/traefik/traefik",
			Icon:        "shield",
			Version:     "v3.8.3",
			Binaries:    []string{"traefik"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "TRAEFIK_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "traefik",
				Arm64:   "https://github.com/traefik/traefik/releases/download/v3.8.3/traefik_v3.8.3_linux_arm64.tar.gz",
				Amd64:   "https://github.com/traefik/traefik/releases/download/v3.8.3/traefik_v3.8.3_linux_amd64.tar.gz",
				Pattern: "traefik",
			},
			ConfigFiles: []enginecfg.ConfigFile{{
				Path:        "traefik.yml",
				Label:       "traefik.yml",
				Description: "Static Traefik configuration. Dynamic routers can be placed in the dynamic/ folder.",
				Template: `api:
  dashboard: true
  insecure: true
entryPoints:
  web:
    address: "127.0.0.1:<% .Port %>"
providers:
  file:
    directory: <% .DataDir %>/dynamic
    watch: true
`,
			}},
			Init: traefikInit,
			Run:  traefikRun,
		},
		Spec{
			ID:          "coredns",
			Name:        "CoreDNS",
			Summary:     "Pluggable DNS server configured with an editable Corefile (DNS on 127.0.0.1:5353, health on allocated port).",
			Category:    "networking",
			Subcategory: "dns",
			Website:     "https://coredns.io",
			Source:      "https://github.com/coredns/coredns",
			Icon:        "shield",
			Version:     "v1.15.0",
			Binaries:    []string{"coredns"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			ExtraPorts:  []ExtraPort{{Port: 5353, Proto: "both", Label: "DNS"}},
			StopTimeout: 15,
			NoIngress:   true,
			HealthPath:  "/health",
			EnvKey:      "COREDNS_HEALTH_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "coredns",
				Arm64:   "https://github.com/coredns/coredns/releases/download/v1.15.0/coredns_1.15.0_linux_arm64.tgz",
				Amd64:   "https://github.com/coredns/coredns/releases/download/v1.15.0/coredns_1.15.0_linux_amd64.tgz",
				Pattern: "coredns",
			},
			ConfigFields: []enginecfg.ConfigField{
				{Key: "upstreams", Label: "Forward upstreams", Type: enginecfg.TypeString, Default: "1.1.1.1 8.8.8.8", Placeholder: "1.1.1.1 8.8.8.8", Description: "Space-separated DNS upstream resolvers."},
			},
			ConfigFiles: []enginecfg.ConfigFile{{
				Path:        "Corefile",
				Label:       "Corefile",
				Description: "CoreDNS server configuration. Edit to add zones and plugins.",
				Template: `.:5353 {
    forward . <% .Options.upstreams %>
    log
    errors
    health 127.0.0.1:<% .Port %>
}
`,
			}},
			Init: corednsInit,
			Run:  corednsRun,
		},
		Spec{
			ID:          "blocky",
			Name:        "Blocky",
			Summary:     "Fast DNS proxy and ad-blocker with editable YAML config (DNS on 127.0.0.1:5353, HTTP API on allocated port).",
			Category:    "networking",
			Subcategory: "dns",
			Website:     "https://0xerr0r.github.io/blocky/",
			Source:      "https://github.com/0xERR0R/blocky",
			Icon:        "shield",
			Version:     "v0.39.0",
			Binaries:    []string{"blocky"},
			MinRAMMB:    32,
			DefaultPort: 4000,
			ExtraPorts:  []ExtraPort{{Port: 5353, Proto: "both", Label: "DNS"}},
			StopTimeout: 15,
			EnvKey:      "BLOCKY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "blocky",
				Arm64:   "https://github.com/0xERR0R/blocky/releases/download/v0.39.0/blocky_v0.39.0_Linux_arm64.tar.gz",
				Amd64:   "https://github.com/0xERR0R/blocky/releases/download/v0.39.0/blocky_v0.39.0_Linux_x86_64.tar.gz",
				Pattern: "blocky",
			},
			ConfigFiles: []enginecfg.ConfigFile{{
				Path:        "config.yml",
				Label:       "config.yml",
				Description: "Blocky YAML configuration. DNS listens on 5353 and the HTTP API on the allocated port.",
				Template: `upstreams:
  groups:
    default:
      - 1.1.1.1
      - 8.8.8.8
ports:
  dns: 127.0.0.1:5353
  http: 127.0.0.1:<% .Port %>
`,
			}},
			Init: blockyInit,
			Run:  blockyRun,
		},
		Spec{
			ID:          "dnsproxy",
			Name:        "DNSProxy",
			Summary:     "AdGuard DNS proxy supporting DoH, DoT, DoQ and DNSCrypt (listens on 127.0.0.1:<port>).",
			Category:    "networking",
			Subcategory: "dns",
			Website:     "https://github.com/AdguardTeam/dnsproxy",
			Source:      "https://github.com/AdguardTeam/dnsproxy",
			Icon:        "shield",
			Version:     "v0.87.1",
			Binaries:    []string{"dnsproxy"},
			MinRAMMB:    16,
			DefaultPort: 5353,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "DNSPROXY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "dnsproxy",
				Arm64:   "https://github.com/AdguardTeam/dnsproxy/releases/download/v0.87.1/dnsproxy-linux-arm64-v0.87.1.tar.gz",
				Amd64:   "https://github.com/AdguardTeam/dnsproxy/releases/download/v0.87.1/dnsproxy-linux-amd64-v0.87.1.tar.gz",
				Pattern: "dnsproxy",
			},
			ConfigFields: []enginecfg.ConfigField{
				{Key: "upstreams", Label: "Upstream resolvers", Type: enginecfg.TypeText, Default: "https://1.1.1.1/dns-query", Required: true, Placeholder: "https://1.1.1.1/dns-query", Description: "One upstream per line: DoH URL, DoT host:port or plain IP. Add multiple upstreams for failover."},
			},
			Run: func(p Params) string {
				raw := enginecfg.String(p.Options, "upstreams", "https://1.1.1.1/dns-query")
				upstreams := strings.FieldsFunc(raw, func(r rune) bool {
					return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
				})
				if len(upstreams) == 0 {
					upstreams = []string{"https://1.1.1.1/dns-query"}
				}
				var b strings.Builder
				fmt.Fprintf(&b, "exec dnsproxy -l 127.0.0.1 -p %d", port(p))
				for _, upstream := range upstreams {
					b.WriteString(" -u ")
					b.WriteString(shq(upstream))
				}
				return b.String()
			},
		},
		Spec{
			ID:          "headscale",
			Name:        "Headscale",
			Summary:     "Self-hosted Tailscale control server on SQLite (Tailscale coordination plane alternative).",
			Category:    "networking",
			Subcategory: "vpn-mesh",
			Website:     "https://headscale.net",
			Source:      "https://github.com/juanfont/headscale",
			Icon:        "shield",
			Version:     "v0.29.9",
			Binaries:    []string{"headscale"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			HealthPath:  "/health",
			EnvKey:      "HEADSCALE_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "headscale",
				Arm64: "https://github.com/juanfont/headscale/releases/download/v0.29.9/headscale_0.29.9_linux_arm64",
				Amd64: "https://github.com/juanfont/headscale/releases/download/v0.29.9/headscale_0.29.9_linux_amd64",
			},
			Init: headscaleInit,
			Run:  headscaleRun,
		},
		Spec{
			ID:          "gost",
			Name:        "GOST",
			Summary:     "GO Simple Tunnel — multi-protocol HTTP/SOCKS5/tunnel proxy server bound to loopback.",
			Category:    "networking",
			Subcategory: "forward-proxy",
			Website:     "https://gost.run",
			Source:      "https://github.com/go-gost/gost",
			Icon:        "shield",
			Version:     "v3.3.3",
			Binaries:    []string{"gost"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "GOST_PROXY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "gost",
				Arm64:   "https://github.com/go-gost/gost/releases/download/v3.3.3/gost_3.3.3_linux_arm64.tar.gz",
				Amd64:   "https://github.com/go-gost/gost/releases/download/v3.3.3/gost_3.3.3_linux_amd64.tar.gz",
				Pattern: "gost",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec gost -L http://127.0.0.1:%d", port(p))
			},
		},
		Spec{
			ID:          "glider",
			Name:        "Glider",
			Summary:     "Lightweight multi-protocol forward proxy and DNS forwarding server bound to loopback.",
			Category:    "networking",
			Subcategory: "forward-proxy",
			Website:     "https://github.com/nadoo/glider",
			Source:      "https://github.com/nadoo/glider",
			Icon:        "shield",
			Version:     "v0.16.4",
			Binaries:    []string{"glider"},
			MinRAMMB:    16,
			DefaultPort: 8443,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "GLIDER_PROXY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "glider",
				Arm64:   "https://github.com/nadoo/glider/releases/download/v0.16.4/glider_0.16.4_linux_arm64.tar.gz",
				Amd64:   "https://github.com/nadoo/glider/releases/download/v0.16.4/glider_0.16.4_linux_amd64.tar.gz",
				Pattern: "glider",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec glider -listen 127.0.0.1:%d", port(p))
			},
		},
		Spec{
			ID:          "blackbox_exporter",
			Name:        "Blackbox Exporter",
			Summary:     "Prometheus network prober for HTTP, HTTPS, DNS, TCP and ICMP endpoints.",
			Category:    "networking",
			Subcategory: "prometheus",
			Website:     "https://github.com/prometheus/blackbox_exporter",
			Source:      "https://github.com/prometheus/blackbox_exporter",
			Icon:        "shield",
			Version:     "v0.30.0",
			Binaries:    []string{"blackbox_exporter"},
			MinRAMMB:    24,
			DefaultPort: 9115,
			StopTimeout: 15,
			HealthPath:  "/-/healthy",
			EnvKey:      "BLACKBOX_EXPORTER_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "blackbox_exporter",
				Arm64:   "https://github.com/prometheus/blackbox_exporter/releases/download/v0.30.0/blackbox_exporter-0.30.0.linux-arm64.tar.gz",
				Amd64:   "https://github.com/prometheus/blackbox_exporter/releases/download/v0.30.0/blackbox_exporter-0.30.0.linux-amd64.tar.gz",
				Pattern: "blackbox_exporter",
			},
			Init: blackboxInit,
			Run: func(p Params) string {
				return fmt.Sprintf("exec blackbox_exporter --web.listen-address=127.0.0.1:%d --config.file=%s",
					port(p), shq(p.DataDir+"/blackbox.yml"))
			},
		},
		Spec{
			ID:          "alertmanager",
			Name:        "Alertmanager",
			Summary:     "Prometheus alert routing, deduplication, grouping and silencing server.",
			Category:    "networking",
			Subcategory: "prometheus",
			Website:     "https://prometheus.io/docs/alerting/latest/alertmanager/",
			Source:      "https://github.com/prometheus/alertmanager",
			Icon:        "shield",
			Version:     "v0.35.1",
			Binaries:    []string{"alertmanager"},
			MinRAMMB:    32,
			DefaultPort: 9093,
			StopTimeout: 20,
			HealthPath:  "/-/healthy",
			EnvKey:      "ALERTMANAGER_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "alertmanager",
				Arm64:   "https://github.com/prometheus/alertmanager/releases/download/v0.35.1/alertmanager-0.35.1.linux-arm64.tar.gz",
				Amd64:   "https://github.com/prometheus/alertmanager/releases/download/v0.35.1/alertmanager-0.35.1.linux-amd64.tar.gz",
				Pattern: "alertmanager",
			},
			Init: alertmanagerInit,
			Run: func(p Params) string {
				return fmt.Sprintf("exec alertmanager --web.listen-address=127.0.0.1:%d --cluster.listen-address='' --config.file=%s --storage.path=%s",
					port(p), shq(p.DataDir+"/alertmanager.yml"), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "pushgateway",
			Name:        "Pushgateway",
			Summary:     "Prometheus metrics push endpoint for short-lived batch jobs and cron scripts.",
			Category:    "networking",
			Subcategory: "prometheus",
			Website:     "https://github.com/prometheus/pushgateway",
			Source:      "https://github.com/prometheus/pushgateway",
			Icon:        "shield",
			Version:     "v1.11.4",
			Binaries:    []string{"pushgateway"},
			MinRAMMB:    16,
			DefaultPort: 9091,
			StopTimeout: 15,
			HealthPath:  "/-/healthy",
			EnvKey:      "PUSHGATEWAY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "pushgateway",
				Arm64:   "https://github.com/prometheus/pushgateway/releases/download/v1.11.4/pushgateway-1.11.4.linux-arm64.tar.gz",
				Amd64:   "https://github.com/prometheus/pushgateway/releases/download/v1.11.4/pushgateway-1.11.4.linux-amd64.tar.gz",
				Pattern: "pushgateway",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec pushgateway --web.listen-address=127.0.0.1:%d --persistence.file=%s",
					port(p), shq(p.DataDir+"/metrics.store"))
			},
		},
		Spec{
			ID:          "node_exporter",
			Name:        "Node Exporter",
			Summary:     "Prometheus exporter exposing hardware and OS metrics from the phone on /metrics.",
			Category:    "networking",
			Subcategory: "prometheus",
			Website:     "https://github.com/prometheus/node_exporter",
			Source:      "https://github.com/prometheus/node_exporter",
			Icon:        "shield",
			Version:     "v1.13.1",
			Binaries:    []string{"node_exporter"},
			MinRAMMB:    16,
			DefaultPort: 9100,
			StopTimeout: 15,
			NoBackup:    true,
			HealthPath:  "/metrics",
			EnvKey:      "NODE_EXPORTER_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "node_exporter",
				Arm64:   "https://github.com/prometheus/node_exporter/releases/download/v1.13.1/node_exporter-1.13.1.linux-arm64.tar.gz",
				Amd64:   "https://github.com/prometheus/node_exporter/releases/download/v1.13.1/node_exporter-1.13.1.linux-amd64.tar.gz",
				Pattern: "node_exporter",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec node_exporter --web.listen-address=127.0.0.1:%d", port(p))
			},
		},
		Spec{
			ID:          "nebula",
			Name:        "Nebula",
			Summary:     "Scalable overlay networking tool (Slack/WireGuard-style mesh; TUN disabled by default for non-root phones — edit config.yml with your certs).",
			Category:    "networking",
			Subcategory: "vpn-mesh",
			Website:     "https://nebula.defined.net",
			Source:      "https://github.com/slackhq/nebula",
			Icon:        "shield",
			Version:     "v1.12.0",
			Binaries:    []string{"nebula"},
			MinRAMMB:    24,
			DefaultPort: 4242,
			StopTimeout: 20,
			NoIngress:   true,
			EnvKey:      "NEBULA_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "nebula",
				Arm64:   "https://github.com/slackhq/nebula/releases/download/v1.12.0/nebula-linux-arm64.tar.gz",
				Amd64:   "https://github.com/slackhq/nebula/releases/download/v1.12.0/nebula-linux-amd64.tar.gz",
				Pattern: "nebula",
			},
			Init: nebulaInit,
			Run:  nebulaRun,
		},
		Spec{
			ID:          "singbox",
			Name:        "sing-box",
			Summary:     "Universal proxy platform (userspace HTTP/SOCKS5 mixed proxy on 127.0.0.1:<port>; edit config.json for custom outbounds/rules).",
			Category:    "networking",
			Subcategory: "forward-proxy",
			Website:     "https://sing-box.sagernet.org",
			Source:      "https://github.com/SagerNet/sing-box",
			Icon:        "shield",
			Version:     "v1.14.11",
			Binaries:    []string{"sing-box"},
			MinRAMMB:    32,
			DefaultPort: 2080,
			StopTimeout: 20,
			NoIngress:   true,
			EnvKey:      "SINGBOX_PROXY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "sing-box",
				Arm64:   "https://github.com/SagerNet/sing-box/releases/download/v1.14.11/sing-box-1.14.11-linux-arm64-musl.tar.gz",
				Amd64:   "https://github.com/SagerNet/sing-box/releases/download/v1.14.11/sing-box-1.14.11-linux-amd64-musl.tar.gz",
				Pattern: "sing-box",
			},
			Init: singboxInit,
			Run:  singboxRun,
		},
		Spec{
			ID:          "xray",
			Name:        "Xray-core",
			Summary:     "Extensible userspace proxy core (HTTP inbound on 127.0.0.1:<port>; edit config.json for VLESS/VMess/Shadowsocks/routing).",
			Category:    "networking",
			Subcategory: "forward-proxy",
			Website:     "https://xtls.github.io",
			Source:      "https://github.com/XTLS/Xray-core",
			Icon:        "shield",
			Version:     "v26.12.22",
			Binaries:    []string{"xray"},
			MinRAMMB:    32,
			DefaultPort: 10809,
			StopTimeout: 20,
			NoIngress:   true,
			EnvKey:      "XRAY_PROXY_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "xray",
				Arm64:   "https://github.com/XTLS/Xray-core/releases/download/v26.12.22/Xray-linux-arm64-v8a.zip",
				Amd64:   "https://github.com/XTLS/Xray-core/releases/download/v26.12.22/Xray-linux-64.zip",
				Pattern: "xray",
			},
			Init: xrayInit,
			Run:  xrayRun,
		},
		Spec{
			ID:          "ddns-go",
			Name:        "ddns-go",
			Summary:     "Automatic Dynamic DNS updater with a simple web UI supporting Cloudflare, Porkbun, DuckDNS and 20+ providers.",
			Category:    "networking",
			Subcategory: "ddns",
			Website:     "https://github.com/jeessy2/ddns-go",
			Source:      "https://github.com/jeessy2/ddns-go",
			Icon:        "shield",
			Version:     "v6.18.5",
			Binaries:    []string{"ddns-go"},
			MinRAMMB:    16,
			DefaultPort: 9876,
			StopTimeout: 15,
			EnvKey:      "DDNS_GO_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "ddns-go",
				Arm64:   "https://github.com/jeessy2/ddns-go/releases/download/v6.18.5/ddns-go_6.18.5_linux_arm64.tar.gz",
				Amd64:   "https://github.com/jeessy2/ddns-go/releases/download/v6.18.5/ddns-go_6.18.5_linux_x86_64.tar.gz",
				Pattern: "ddns-go",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec ddns-go -l 127.0.0.1:%d -c %s",
					port(p), shq(p.DataDir+"/ddns_go_config.yaml"))
			},
		},
		Spec{
			ID:          "ddns-updater",
			Name:        "DDNS Updater",
			Summary:     "Tiny universal dynamic DNS record updater with a built-in status web UI and health endpoint.",
			Category:    "networking",
			Subcategory: "ddns",
			Website:     "https://github.com/qdm12/ddns-updater",
			Source:      "https://github.com/qdm12/ddns-updater",
			Icon:        "shield",
			Version:     "v2.10.0",
			Binaries:    []string{"ddns-updater"},
			MinRAMMB:    16,
			DefaultPort: 8000,
			StopTimeout: 15,
			EnvKey:      "DDNS_UPDATER_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "ddns-updater",
				Arm64: "https://github.com/qdm12/ddns-updater/releases/download/v2.10.0/ddns-updater_2.10.0_linux_arm64",
				Amd64: "https://github.com/qdm12/ddns-updater/releases/download/v2.10.0/ddns-updater_2.10.0_linux_amd64",
			},
			Init: ddnsUpdaterInit,
			Run: func(p Params) string {
				return fmt.Sprintf("LISTENING_ADDRESS=127.0.0.1:%d DATADIR=%s CONFIG_FILEPATH=%s exec ddns-updater",
					port(p), shq(p.DataDir+"/data"), shq(p.DataDir+"/data/config.json"))
			},
		},
		Spec{
			ID:          "chisel",
			Name:        "Chisel",
			Summary:     "Fast TCP/UDP reverse tunnel over HTTP/WebSocket secured by SSH with basic auth.",
			Category:    "networking",
			Subcategory: "tunnels",
			Website:     "https://github.com/jpillora/chisel",
			Source:      "https://github.com/jpillora/chisel",
			Icon:        "shield",
			Version:     "v1.13.1",
			Binaries:    []string{"chisel"},
			NoBackup:    true,
			NoIngress:   true,
			MinRAMMB:    16,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "CHISEL_URL",
			Artifact: Artifact{
				Mode:  InstallGz,
				Name:  "chisel",
				Arm64: "https://github.com/jpillora/chisel/releases/download/v1.13.1/chisel_1.13.1_linux_arm64.gz",
				Amd64: "https://github.com/jpillora/chisel/releases/download/v1.13.1/chisel_1.13.1_linux_amd64.gz",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec chisel server --host 127.0.0.1 --port %d --auth %s --reverse",
					port(p), shq(p.User+":"+p.Password))
			},
		},
		Spec{
			ID:          "frps",
			Name:        "frp Server (frps)",
			Summary:     "Fast reverse proxy server for exposing local services over TCP/UDP/HTTP/WS with a built-in web dashboard.",
			Category:    "networking",
			Subcategory: "tunnels",
			Website:     "https://gofrp.org",
			Source:      "https://github.com/fatedier/frp",
			Icon:        "shield",
			Version:     "v0.72.1",
			Binaries:    []string{"frps"},
			MinRAMMB:    16,
			DefaultPort: 7500,
			StopTimeout: 15,
			EnvKey:      "FRPS_DASHBOARD_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "frps",
				Arm64:   "https://github.com/fatedier/frp/releases/download/v0.72.1/frp_0.72.1_linux_arm64.tar.gz",
				Amd64:   "https://github.com/fatedier/frp/releases/download/v0.72.1/frp_0.72.1_linux_amd64.tar.gz",
				Pattern: "frps",
			},
			Init: frpsInit,
			Run:  frpsRun,
		},
		Spec{
			ID:          "sish",
			Name:        "sish",
			Summary:     "Open-source serveo/ngrok alternative for HTTP, WebSocket and TCP tunnels over SSH with a web admin console.",
			Category:    "networking",
			Subcategory: "tunnels",
			Website:     "https://ssi.sh",
			Source:      "https://github.com/antoniomika/sish",
			Icon:        "shield",
			Version:     "v4.2.1",
			Binaries:    []string{"sish"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "SISH_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "sish",
				Arm64:   "https://github.com/antoniomika/sish/releases/download/v4.2.1/sish-4.2.1.linux-arm64.tar.gz",
				Amd64:   "https://github.com/antoniomika/sish/releases/download/v4.2.1/sish-4.2.1.linux-amd64.tar.gz",
				Pattern: "sish",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s\n", shq(p.DataDir+"/keys"), shq(p.DataDir+"/ssl"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec sish --ssh-address=127.0.0.1:2222 --http-address=127.0.0.1:%d --domain=localhost --admin-console --admin-console-token=%s --private-keys-directory=%s --authentication-keys-directory=%s --https-certificate-directory=%s",
					port(p), shq(p.Password), shq(p.DataDir+"/keys"), shq(p.DataDir+"/keys"), shq(p.DataDir+"/ssl"))
			},
		},
		// --- Authoritative DNS servers (4 multi-arch official images) ---
		Spec{
			ID:          "powerdns-auth",
			Name:        "PowerDNS Authoritative",
			Summary:     "Official PowerDNS authoritative DNS server with SQLite3 backend and REST API (DNS on port 5353, API/web on allocated port; container runtime required).",
			Category:    "networking",
			Subcategory: "authoritative-dns",
			Website:     "https://www.powerdns.com/auth.html",
			Source:      "https://github.com/PowerDNS/pdns",
			Icon:        "shield",
			Version:     "5.0.11",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8081,
			ExtraPorts:  []ExtraPort{{Port: 5353, Proto: "both", Label: "DNS"}},
			StopTimeout: 25,
			EnvKey:      "POWERDNS_AUTH_API_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "powerdns-auth",
			},
			Container: &ContainerSpec{
				Image:         "powerdns/pdns-auth-50:5.0.11",
				ContainerPort: 8081,
				DataMount:     "/var/lib/powerdns",
				SeedData:      true,
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PDNS_AUTH_API_KEY":         p.Password,
						"PDNS_API":                  "yes",
						"PDNS_WEBSERVER":            "yes",
						"PDNS_WEBSERVER_ADDRESS":    "0.0.0.0",
						"PDNS_WEBSERVER_PORT":       "8081",
						"PDNS_WEBSERVER_ALLOW_FROM": "0.0.0.0/0",
						"PDNS_LOCAL_PORT":           "5353",
						"PDNS_LAUNCH":               "gsqlite3",
						"PDNS_GSQLITE3_DATABASE":    "/var/lib/powerdns/pdns.sqlite3",
					}
				},
			},
		},
		Spec{
			ID:          "knot",
			Name:        "Knot DNS",
			Summary:     "High-performance authoritative-only DNS server by CZ.NIC with DNSSEC automation (edit knot.conf under data dir; container runtime required).",
			Category:    "networking",
			Subcategory: "authoritative-dns",
			Website:     "https://www.knot-dns.cz",
			Source:      "https://gitlab.nic.cz/knot/knot-dns",
			Icon:        "shield",
			Version:     "v3.6.3",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 5353,
			StopTimeout: 20,
			NoIngress:   true,
			EnvKey:      "KNOT_DNS_ADDR",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "knot",
			},
			Container: &ContainerSpec{
				Image:         "cznic/knot:v3.6.3",
				ContainerPort: 5353,
				DataMount:     "/config",
				Cmd:           []string{"knotd", "-c", "/config/knot.conf"},
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`cat > %[1]s <<'EOF'
server:
  rundir: /tmp
  listen: [ "0.0.0.0@5353" ]
log:
  - target: stdout
    any: info
zone:
  - domain: example.com
    storage: /config
    file: example.com.zone
EOF
cat > %[2]s <<'EOF'
$ORIGIN example.com.
$TTL 3600
@ IN SOA ns.example.com. admin.example.com. (1 3600 600 86400 3600)
@ IN NS ns.example.com.
ns IN A 127.0.0.1
EOF
`, shq(p.DataDir+"/data/knot.conf"), shq(p.DataDir+"/data/example.com.zone"))
			},
		},
		Spec{
			ID:          "bind9",
			Name:        "BIND 9",
			Summary:     "Classic authoritative and recursive DNS server maintained by Canonical/ISC (place named.conf in data dir; container runtime required).",
			Category:    "networking",
			Subcategory: "authoritative-dns",
			Website:     "https://www.isc.org/bind/",
			Source:      "https://gitlab.isc.org/isc-projects/bind9",
			Icon:        "shield",
			Version:     "9.20",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 5353,
			StopTimeout: 25,
			NoIngress:   true,
			EnvKey:      "BIND9_ADDR",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "bind9",
			},
			Container: &ContainerSpec{
				Image:         "ubuntu/bind9:9.20-26.04_stable",
				ContainerPort: 53,
				DataMount:     "/etc/bind",
			},
		},
		Spec{
			ID:          "technitium",
			Name:        "Technitium DNS Server",
			Summary:     "Authoritative & recursive DNS server with DNSSEC, zone editor, ad blocking and a full web console (container runtime required).",
			Category:    "networking",
			Subcategory: "authoritative-dns",
			Website:     "https://technitium.com/dns/",
			Source:      "https://github.com/TechnitiumSoftware/DnsServer",
			Icon:        "shield",
			Version:     "15.6.2",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 5380,
			StopTimeout: 30,
			EnvKey:      "TECHNITIUM_DNS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "technitium",
			},
			Container: &ContainerSpec{
				Image:         "technitium/dns-server:15.6.2",
				ContainerPort: 5380,
				DataMount:     "/etc/dns",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"DNS_SERVER_DOMAIN":                "phleet.local",
						"DNS_SERVER_ADMIN_PASSWORD":        p.Password,
						"DNS_SERVER_WEB_SERVICE_HTTP_PORT": "5380",
					}
				},
			},
		},
		// --- Dynamic DNS ---
		Spec{
			ID:          "cloudflare-ddns",
			Name:        "Cloudflare DDNS",
			Summary:     "Minimal, fast Cloudflare dynamic DNS updater (set CLOUDFLARE_API_TOKEN and DOMAINS in env; container runtime required).",
			Category:    "networking",
			Subcategory: "ddns",
			Website:     "https://github.com/favonia/cloudflare-ddns",
			Source:      "https://github.com/favonia/cloudflare-ddns",
			Icon:        "shield",
			Version:     "1.18.0",
			Runtime:     "container",
			MinRAMMB:    16,
			DefaultPort: 0,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "CLOUDFLARE_DDNS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "cloudflare-ddns",
			},
			Container: &ContainerSpec{
				Image:         "favonia/cloudflare-ddns:1.18.0",
				ContainerPort: 8080,
				DataMount:     "/data",
				Env: func(Params) map[string]string {
					return map[string]string{
						"PROXIED": "false",
					}
				},
			},
		},
		Spec{
			ID:          "inadyn",
			Name:        "Inadyn",
			Summary:     "Lightweight multi-provider dynamic DNS client supporting 40+ DDNS services (edit inadyn.conf under data dir; container runtime required).",
			Category:    "networking",
			Subcategory: "ddns",
			Website:     "https://github.com/troglobit/inadyn",
			Source:      "https://github.com/troglobit/inadyn",
			Icon:        "shield",
			Version:     "v2.13.0",
			Runtime:     "container",
			MinRAMMB:    16,
			DefaultPort: 0,
			StopTimeout: 15,
			NoIngress:   true,
			EnvKey:      "INADYN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "inadyn",
			},
			Container: &ContainerSpec{
				Image:            "troglobit/inadyn:v2.13.0",
				ContainerPort:    8080,
				DataMount:        "/etc/inadyn",
				Cmd:              []string{"/usr/sbin/inadyn", "--foreground", "--config", "/etc/inadyn/inadyn.conf"},
				DockerEntrypoint: []string{"/usr/sbin/inadyn"},
				DockerCmd:        []string{"--foreground", "--config", "/etc/inadyn/inadyn.conf"},
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`cat > %s <<'EOF'
period = 300
custom local {
    username = user
    password = pass
    checkip-server = 127.0.0.1
    checkip-path = /
    checkip-ssl = false
    ddns-server = 127.0.0.1
    ddns-path = "/update?hostname=%%h"
    ssl = false
    hostname = example.com
}
EOF
`, shq(p.DataDir+"/data/inadyn.conf"))
			},
		},
		// --- Tunnels ---
		Spec{
			ID:          "rathole",
			Name:        "Rathole",
			Summary:     "Lightweight, high-performance reverse proxy tunnel written in Rust (frp alternative; edit server.toml with your services).",
			Category:    "networking",
			Subcategory: "tunnels",
			Website:     "https://github.com/rapiz1/rathole",
			Source:      "https://github.com/rapiz1/rathole",
			Icon:        "shield",
			Version:     "v0.5.0",
			Binaries:    []string{"rathole"},
			MinRAMMB:    16,
			DefaultPort: 2333,
			StopTimeout: 15,
			NoIngress:   true,
			EnvKey:      "RATHOLE_ADDR",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "rathole",
				Arm64:   "https://github.com/rapiz1/rathole/releases/download/v0.5.0/rathole-aarch64-unknown-linux-musl.zip",
				Amd64:   "https://github.com/rapiz1/rathole/releases/download/v0.5.0/rathole-x86_64-unknown-linux-gnu.zip",
				Pattern: "rathole",
			},
			Init: ratholeInit,
			Run:  ratholeRun,
		},
		// --- VPN & Mesh ---
		Spec{
			ID:          "wg-easy",
			Name:        "wg-easy",
			Summary:     "WireGuard VPN server with a clean web admin UI and QR codes (requires root/NET_ADMIN on Linux or rooted phone; container runtime required).",
			Category:    "networking",
			Subcategory: "vpn-mesh",
			Website:     "https://github.com/wg-easy/wg-easy",
			Source:      "https://github.com/wg-easy/wg-easy",
			Icon:        "shield",
			Version:     "15.5.0",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 51821,
			StopTimeout: 25,
			EnvKey:      "WG_EASY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "wg-easy",
			},
			Container: &ContainerSpec{
				Image:         "ghcr.io/wg-easy/wg-easy:15.5.0",
				ContainerPort: 51821,
				DataMount:     "/etc/wireguard",
				Env: func(Params) map[string]string {
					return map[string]string{
						"PORT": "51821",
					}
				},
			},
		},
		Spec{
			ID:          "wireguard-ui",
			Name:        "WireGuard UI",
			Summary:     "Single-binary web interface to manage WireGuard peer configs and QR codes without touching kernel interfaces directly.",
			Category:    "networking",
			Subcategory: "vpn-mesh",
			Website:     "https://github.com/ngoduykhanh/wireguard-ui",
			Source:      "https://github.com/ngoduykhanh/wireguard-ui",
			Icon:        "shield",
			Version:     "v0.6.2",
			Binaries:    []string{"wireguard-ui"},
			MinRAMMB:    24,
			DefaultPort: 5000,
			StopTimeout: 15,
			EnvKey:      "WIREGUARD_UI_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "wireguard-ui",
				Arm64:   "https://github.com/ngoduykhanh/wireguard-ui/releases/download/v0.6.2/wireguard-ui-v0.6.2-linux-arm64.tar.gz",
				Amd64:   "https://github.com/ngoduykhanh/wireguard-ui/releases/download/v0.6.2/wireguard-ui-v0.6.2-linux-amd64.tar.gz",
				Pattern: "wireguard-ui",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/db")) },
			Run: func(p Params) string {
				return fmt.Sprintf("cd %s && BIND_ADDRESS=127.0.0.1:%d SESSION_SECRET=%s WGUI_SERVER_INTERFACE_ADDRESSES=10.252.1.0/24 WGUI_CONFIG_FILE_PATH=%s exec wireguard-ui",
					shq(p.DataDir), port(p), shq(p.Password), shq(p.DataDir+"/wg0.conf"))
			},
		},
		// --- TLS & PKI ---
		Spec{
			ID:          "step-ca",
			Name:        "step-ca",
			Summary:     "Private online X.509 & SSH certificate authority with built-in ACME server (initialize config/ca.json under data dir before first run).",
			Category:    "networking",
			Subcategory: "tls-certs",
			Website:     "https://smallstep.com/docs/step-ca/",
			Source:      "https://github.com/smallstep/certificates",
			Icon:        "shield",
			Version:     "v0.31.0",
			Binaries:    []string{"step-ca"},
			MinRAMMB:    48,
			DefaultPort: 9000,
			StopTimeout: 20,
			HealthPath:  "/health",
			EnvKey:      "STEP_CA_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "step-ca",
				Arm64:   "https://github.com/smallstep/certificates/releases/download/v0.31.0/step-ca_linux_0.31.0_arm64.tar.gz",
				Amd64:   "https://github.com/smallstep/certificates/releases/download/v0.31.0/step-ca_linux_0.31.0_amd64.tar.gz",
				Pattern: "step-ca",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s\n", shq(p.DataDir+"/config"), shq(p.DataDir+"/secrets"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec step-ca %s --password-file %s",
					shq(p.DataDir+"/config/ca.json"), shq(p.DataDir+"/secrets/password"))
			},
		},
		Spec{
			ID:          "cfssl",
			Name:        "CFSSL",
			Summary:     "Cloudflare's PKI and TLS signing API server (place ca.pem and ca-key.pem in data dir).",
			Category:    "networking",
			Subcategory: "tls-certs",
			Website:     "https://github.com/cloudflare/cfssl",
			Source:      "https://github.com/cloudflare/cfssl",
			Icon:        "shield",
			Version:     "v1.7.2",
			Binaries:    []string{"cfssl"},
			MinRAMMB:    24,
			DefaultPort: 8888,
			StopTimeout: 15,
			EnvKey:      "CFSSL_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "cfssl",
				Arm64: "https://github.com/cloudflare/cfssl/releases/download/v1.7.2/cfssl_1.7.2_linux_arm64",
				Amd64: "https://github.com/cloudflare/cfssl/releases/download/v1.7.2/cfssl_1.7.2_linux_amd64",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("cd %s && exec cfssl serve -address 127.0.0.1 -port %d",
					shq(p.DataDir), port(p))
			},
		},
		// --- Load balancers & gateways ---
		Spec{
			ID:          "zoraxy",
			Name:        "Zoraxy",
			Summary:     "Modern single-binary reverse proxy, load balancer and router with built-in web UI and ACME SSL.",
			Category:    "networking",
			Subcategory: "load-balancers",
			Website:     "https://zoraxy.aroz.org",
			Source:      "https://github.com/tobychui/zoraxy",
			Icon:        "shield",
			Version:     "v3.3.5",
			Binaries:    []string{"zoraxy"},
			MinRAMMB:    48,
			DefaultPort: 8000,
			StopTimeout: 20,
			EnvKey:      "ZORAXY_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "zoraxy",
				Arm64: "https://github.com/tobychui/zoraxy/releases/download/v3.3.5/zoraxy_linux_arm64",
				Amd64: "https://github.com/tobychui/zoraxy/releases/download/v3.3.5/zoraxy_linux_amd64",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s %s\n", shq(p.DataDir+"/conf"), shq(p.DataDir+"/log"), shq(p.DataDir+"/tmp"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec zoraxy -port=127.0.0.1:%d -mdns=false -conf=%s -dbpath=%s -log=%s -tmp=%s",
					port(p), shq(p.DataDir+"/conf"), shq(p.DataDir+"/sys.db"), shq(p.DataDir+"/log"), shq(p.DataDir+"/tmp"))
			},
		},
		Spec{
			ID:          "haproxy",
			Name:        "HAProxy",
			Summary:     "High-performance TCP/HTTP load balancer and proxy (edit haproxy.cfg under data dir; container runtime required).",
			Category:    "networking",
			Subcategory: "load-balancers",
			Website:     "https://www.haproxy.org",
			Source:      "https://github.com/haproxy/haproxy",
			Icon:        "shield",
			Version:     "2.8.35",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "HAPROXY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "haproxy",
			},
			Container: &ContainerSpec{
				Image:         "haproxy:2.8.35-alpine",
				ContainerPort: 8080,
				DataMount:     "/usr/local/etc/haproxy",
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`cat > %s <<'EOF'
global
    log stdout format raw local0
defaults
    mode http
    timeout connect 5s
    timeout client 30s
    timeout server 30s
frontend health
    bind *:8080
    http-request return status 200 content-type text/plain string ok
EOF
`, shq(p.DataDir+"/data/haproxy.cfg"))
			},
		},
		Spec{
			ID:          "nginx",
			Name:        "NGINX",
			Summary:     "High-performance web server, reverse proxy and HTTP load balancer (container runtime required).",
			Category:    "networking",
			Subcategory: "load-balancers",
			Website:     "https://nginx.org",
			Source:      "https://github.com/nginx/nginx",
			Icon:        "shield",
			Version:     "1.30.9",
			Runtime:     "container",
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "NGINX_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "nginx",
			},
			Container: &ContainerSpec{
				Image:         "nginx:1.30.9",
				ContainerPort: 80,
				DataMount:     "/usr/share/nginx/html",
			},
		},
		Spec{
			ID:          "nginx-proxy-manager",
			Name:        "Nginx Proxy Manager",
			Summary:     "Easy web UI for managing NGINX proxy hosts, redirections and Let's Encrypt certificates (container runtime required).",
			Category:    "networking",
			Subcategory: "load-balancers",
			Website:     "https://nginxproxymanager.com",
			Source:      "https://github.com/NginxProxyManager/nginx-proxy-manager",
			Icon:        "shield",
			Version:     "2.17.1",
			Runtime:     "container",
			MinRAMMB:    160,
			DefaultPort: 81,
			StopTimeout: 30,
			EnvKey:      "NPM_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "nginx-proxy-manager",
			},
			Container: &ContainerSpec{
				Image:         "jc21/nginx-proxy-manager:2.17.1",
				ContainerPort: 81,
				DataMount:     "/data",
			},
		},
		Spec{
			ID:          "envoy",
			Name:        "Envoy",
			Summary:     "Cloud-native L4/L7 edge and service proxy with dynamic xDS API and admin dashboard (container runtime required).",
			Category:    "networking",
			Subcategory: "load-balancers",
			Website:     "https://www.envoyproxy.io",
			Source:      "https://github.com/envoyproxy/envoy",
			Icon:        "shield",
			Version:     "v1.40.2",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 9901,
			StopTimeout: 20,
			EnvKey:      "ENVOY_ADMIN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "envoy",
			},
			Container: &ContainerSpec{
				Image:         "envoyproxy/envoy:distroless-v1.40.2",
				ContainerPort: 9901,
				DataMount:     "/etc/envoy",
				Cmd:           []string{"-c", "/etc/envoy/envoy.yaml"},
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`cat > %s <<'EOF'
admin:
  address:
    socket_address:
      address: 0.0.0.0
      port_value: %d
static_resources:
  listeners: []
  clusters: []
EOF
`, shq(p.DataDir+"/data/envoy.yaml"), port(p))
			},
		},
		// --- LAN discovery & Wake-on-LAN ---
		Spec{
			ID:          "upsnap",
			Name:        "UpSnap",
			Summary:     "Lightweight Wake-on-LAN web app with ping status, schedules and device groups (single PocketBase binary).",
			Category:    "networking",
			Subcategory: "lan-discovery",
			Website:     "https://github.com/seriousm4x/UpSnap",
			Source:      "https://github.com/seriousm4x/UpSnap",
			Icon:        "shield",
			Version:     "5.7.7",
			Binaries:    []string{"upsnap"},
			MinRAMMB:    32,
			DefaultPort: 8090,
			StopTimeout: 20,
			HealthPath:  "/api/health",
			EnvKey:      "UPSNAP_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "upsnap",
				Arm64:   "https://github.com/seriousm4x/UpSnap/releases/download/5.7.7/UpSnap_5.7.7_linux_arm64.zip",
				Amd64:   "https://github.com/seriousm4x/UpSnap/releases/download/5.7.7/UpSnap_5.7.7_linux_amd64.zip",
				Pattern: "upsnap",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/pb_data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec upsnap serve --http=127.0.0.1:%d --dir=%s",
					port(p), shq(p.DataDir+"/pb_data"))
			},
		},
		Spec{
			ID:          "netalertx",
			Name:        "NetAlertX",
			Summary:     "Network intruder detector, LAN scanner and device inventory dashboard with alerts (container runtime required).",
			Category:    "networking",
			Subcategory: "lan-discovery",
			Website:     "https://netalertx.com",
			Source:      "https://github.com/jokob-sk/NetAlertX",
			Icon:        "shield",
			Version:     "26.12.0",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 20211,
			StopTimeout: 30,
			EnvKey:      "NETALERTX_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "netalertx",
			},
			Container: &ContainerSpec{
				Image:         "jokobsk/netalertx:26.12.0",
				ContainerPort: 20211,
				DataMount:     "/data",
				CapAdd:        []string{"NET_RAW", "NET_ADMIN", "NET_BIND_SERVICE"},
				Env: func(Params) map[string]string {
					return map[string]string{
						"PORT": "20211",
					}
				},
			},
		},
		// --- Firewalls & WAF ---
		Spec{
			ID:          "crowdsec",
			Name:        "CrowdSec",
			Summary:     "Collaborative intrusion prevention engine and local API (LAPI) for blocking abusive IPs (container runtime required).",
			Category:    "networking",
			Subcategory: "firewall-waf",
			Website:     "https://www.crowdsec.net",
			Source:      "https://github.com/crowdsecurity/crowdsec",
			Icon:        "shield",
			Version:     "v1.8.3",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 8080,
			StopTimeout: 30,
			EnvKey:      "CROWDSEC_LAPI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "crowdsec",
			},
			Container: &ContainerSpec{
				Image:         "crowdsecurity/crowdsec:v1.8.3-slim",
				ContainerPort: 8080,
				DataMount:     "/var/lib/crowdsec/data",
			},
		},
		Spec{
			ID:          "bunkerweb",
			Name:        "BunkerWeb",
			Summary:     "Open-source next-gen Web Application Firewall (WAF) built on NGINX with ModSecurity/Coraza rules (container runtime required).",
			Category:    "networking",
			Subcategory: "firewall-waf",
			Website:     "https://www.bunkerweb.io",
			Source:      "https://github.com/bunkerity/bunkerweb",
			Icon:        "shield",
			Version:     "1.6.20",
			Runtime:     "container",
			MinRAMMB:    160,
			DefaultPort: 8080,
			StopTimeout: 30,
			EnvKey:      "BUNKERWEB_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "bunkerweb",
			},
			Container: &ContainerSpec{
				Image:         "bunkerity/bunkerweb:1.6.20",
				ContainerPort: 8080,
				DataMount:     "/data",
				Env: func(Params) map[string]string {
					return map[string]string{
						"SERVER_NAME": "localhost",
					}
				},
			},
		},
		// --- Speed & network diagnostics ---
		Spec{
			ID:          "openspeedtest",
			Name:        "OpenSpeedTest",
			Summary:     "HTML5 internet and LAN bandwidth speed test server with zero client plugins (container runtime required).",
			Category:    "networking",
			Subcategory: "speed-diagnostics",
			Website:     "https://openspeedtest.com",
			Source:      "https://github.com/openspeedtest/Speed-Test",
			Icon:        "shield",
			Version:     "v2.0.9",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 3000,
			StopTimeout: 15,
			NoBackup:    true,
			EnvKey:      "OPENSPEEDTEST_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "openspeedtest",
			},
			Container: &ContainerSpec{
				Image:         "openspeedtest/latest:v2.0.9",
				ContainerPort: 3000,
				DataMount:     "/tmp/ost",
			},
		},
		Spec{
			ID:          "iperf3",
			Name:        "iperf3",
			Summary:     "TCP/UDP bandwidth measurement server for testing phone Wi-Fi and LAN throughput (container runtime required).",
			Category:    "networking",
			Subcategory: "speed-diagnostics",
			Website:     "https://iperf.fr",
			Source:      "https://github.com/esnet/iperf",
			Icon:        "shield",
			Version:     "3.22.1",
			Runtime:     "container",
			MinRAMMB:    16,
			DefaultPort: 5201,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "IPERF3_ADDR",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "iperf3",
			},
			Container: &ContainerSpec{
				Image:         "networkstatic/iperf3:3.22.1",
				ContainerPort: 5201,
				DataMount:     "/tmp/iperf3",
				Cmd:           []string{"-s"},
			},
		},
		Spec{
			ID:          "netbootxyz",
			Name:        "netboot.xyz",
			Summary:     "Network-boot (iPXE) image menu and web UI for installing OSes and recovery tools over LAN (container runtime required).",
			Category:    "networking",
			Subcategory: "speed-diagnostics",
			Website:     "https://netboot.xyz",
			Source:      "https://github.com/netbootxyz/netboot.xyz",
			Icon:        "shield",
			Version:     "0.7.6",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 25,
			EnvKey:      "NETBOOTXYZ_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "netbootxyz",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/netbootxyz:0.7.6",
				ContainerPort: 3000,
				DataMount:     "/config",
			},
		},
		// --- Relays & STUN/TURN ---
		Spec{
			ID:          "coturn",
			Name:        "coturn",
			Summary:     "Production-grade STUN and TURN relay server for WebRTC, Matrix voice/video and NAT traversal (container runtime required).",
			Category:    "networking",
			Subcategory: "relay-turn",
			Website:     "https://github.com/coturn/coturn",
			Source:      "https://github.com/coturn/coturn",
			Icon:        "shield",
			Version:     "4.19.2",
			Runtime:     "container",
			MinRAMMB:    24,
			DefaultPort: 3478,
			StopTimeout: 20,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "COTURN_ADDR",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "coturn",
			},
			Container: &ContainerSpec{
				Image:         "coturn/coturn:4.19.2",
				ContainerPort: 3478,
				DataMount:     "/var/lib/coturn",
			},
		},
		Spec{
			ID:          "derper",
			Name:        "Tailscale DERP",
			Summary:     "Self-hosted Tailscale DERP relay server for encrypted peer-to-peer NAT traversal (place certs in data dir; container runtime required).",
			Category:    "networking",
			Subcategory: "relay-turn",
			Website:     "https://tailscale.com/kb/1118/custom-derp-servers",
			Source:      "https://github.com/fredliang44/derper-docker",
			Icon:        "shield",
			Version:     "v1.106.7",
			Runtime:     "container",
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 20,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "DERPER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "derper",
			},
			Container: &ContainerSpec{
				Image:         "fredliang/derper:v1.106.7",
				ContainerPort: 8080,
				DataMount:     "/app/certs",
				Env: func(Params) map[string]string {
					return map[string]string{
						"DERP_DOMAIN":    "localhost",
						"DERP_ADDR":      ":8443",
						"DERP_HTTP_PORT": "8080",
						"DERP_CERT_MODE": "manual",
						"DERP_CERT_DIR":  "/app/certs",
					}
				},
			},
		},
		// --- Traffic inspection ---
		Spec{
			ID:          "mitmweb",
			Name:        "mitmproxy (mitmweb)",
			Summary:     "Interactive HTTPS intercepting debugging proxy with live browser UI (proxy on 8080, web UI on 8081; container runtime required).",
			Category:    "networking",
			Subcategory: "traffic-inspection",
			Website:     "https://mitmproxy.org",
			Source:      "https://github.com/mitmproxy/mitmproxy",
			Icon:        "shield",
			Version:     "12.3.2",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8081,
			StopTimeout: 20,
			EnvKey:      "MITMWEB_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "mitmweb",
			},
			Container: &ContainerSpec{
				Image:            "mitmproxy/mitmproxy:12.3.2",
				ContainerPort:    8081,
				DataMount:        "/home/mitmproxy/.mitmproxy",
				Cmd:              []string{"mitmweb", "--web-host", "0.0.0.0", "--web-port", "8081"},
				DockerEntrypoint: []string{"mitmweb"},
				DockerCmd:        []string{"--web-host", "0.0.0.0", "--web-port", "8081"},
			},
		},
		// --- SSH bastions & web terminals ---
		Spec{
			ID:          "ttyd",
			Name:        "ttyd",
			Summary:     "Tiny single-binary web terminal sharing a shell over HTTP/WebSocket with basic auth enabled by default.",
			Category:    "networking",
			Subcategory: "ssh-bastion",
			Website:     "https://tsl0922.github.io/ttyd/",
			Source:      "https://github.com/tsl0922/ttyd",
			Icon:        "shield",
			Version:     "1.7.7",
			Binaries:    []string{"ttyd"},
			MinRAMMB:    16,
			DefaultPort: 7681,
			StopTimeout: 15,
			NoBackup:    true,
			EnvKey:      "TTYD_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "ttyd",
				Arm64: "https://github.com/tsl0922/ttyd/releases/download/1.7.7/ttyd.aarch64",
				Amd64: "https://github.com/tsl0922/ttyd/releases/download/1.7.7/ttyd.x86_64",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec ttyd -W -i 127.0.0.1 -p %d -c %s sh",
					port(p), shq(p.User+":"+p.Password))
			},
		},
		Spec{
			ID:          "sshwifty",
			Name:        "Sshwifty",
			Summary:     "Self-hosted web SSH & Telnet client with connection presets and shared key auth (single Go binary).",
			Category:    "networking",
			Subcategory: "ssh-bastion",
			Website:     "https://github.com/nirui/sshwifty",
			Source:      "https://github.com/nirui/sshwifty",
			Icon:        "shield",
			Version:     "0.4.15-beta-release",
			Binaries:    []string{"sshwifty"},
			MinRAMMB:    24,
			DefaultPort: 8182,
			StopTimeout: 15,
			NoBackup:    true,
			EnvKey:      "SSHWIFTY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "sshwifty",
				Arm64:   "https://github.com/nirui/sshwifty/releases/download/0.4.15-beta-release-prebuild/sshwifty_0.4.15-beta-release_linux_arm64.tar.gz",
				Amd64:   "https://github.com/nirui/sshwifty/releases/download/0.4.15-beta-release-prebuild/sshwifty_0.4.15-beta-release_linux_amd64.tar.gz",
				Pattern: "sshwifty_linux_*",
			},
			Init: sshwiftyInit,
			Run:  sshwiftyRun,
		},
		Spec{
			ID:          "endlessh",
			Name:        "Endlessh",
			Summary:     "SSH tarpit that traps automated SSH scanners in a slow endless banner loop (container runtime required).",
			Category:    "networking",
			Subcategory: "ssh-bastion",
			Website:     "https://github.com/skeeto/endlessh",
			Source:      "https://github.com/skeeto/endlessh",
			Icon:        "shield",
			Version:     "latest",
			Runtime:     "container",
			MinRAMMB:    16,
			DefaultPort: 2222,
			StopTimeout: 15,
			NoBackup:    true,
			NoIngress:   true,
			EnvKey:      "ENDLESSH_ADDR",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "endlessh",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/endlessh:latest",
				ContainerPort: 2222,
				DataMount:     "/config",
				Env: func(Params) map[string]string {
					return map[string]string{
						"MSGDELAY": "10000",
						"MAXLINES": "32",
					}
				},
			},
		},
	)
}

func frpsInit(p Params) string {
	cfg := p.DataDir + "/frps.toml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
bindAddr = "127.0.0.1"
bindPort = 7000
auth.method = "token"
auth.token = %[3]q
webServer.addr = "127.0.0.1"
webServer.port = %[4]d
webServer.user = %[5]q
webServer.password = %[3]q
EOF
fi
`, shq(p.DataDir), shq(cfg), p.Password, port(p), p.User)
}

func frpsRun(p Params) string {
	cfg := p.DataDir + "/frps.toml"
	return fmt.Sprintf("sed -i 's|^webServer.port = .*|webServer.port = %d|' %s 2>/dev/null || true; exec frps -c %s",
		port(p), shq(cfg), shq(cfg))
}

func ddnsUpdaterInit(p Params) string {
	cfg := p.DataDir + "/data/config.json"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  printf '{"settings":[]}\n' > %[2]s
fi
`, shq(p.DataDir+"/data"), shq(cfg))
}

func caddyInit(p Params) string {
	cfg := p.DataDir + "/Caddyfile"
	www := p.DataDir + "/www"
	return fmt.Sprintf(`mkdir -p %[1]s %[2]s
if [ ! -f %[2]s/index.html ]; then
  echo '<h1>Caddy is running on phleet</h1>' > %[2]s/index.html
fi
if [ ! -f %[3]s ]; then
  cat > %[3]s <<EOF
{
  admin off
}
http://127.0.0.1:%[4]d {
  root * %[2]s
  file_server browse
}
EOF
fi
`, shq(p.DataDir), shq(www), shq(cfg), port(p))
}

func caddyRun(p Params) string {
	cfg := p.DataDir + "/Caddyfile"
	return fmt.Sprintf("sed -i 's|^http://127.0.0.1:[0-9]*|http://127.0.0.1:%d|' %s 2>/dev/null || true; exec caddy run --config %s --adapter caddyfile",
		port(p), shq(cfg), shq(cfg))
}

func traefikInit(p Params) string {
	cfg := p.DataDir + "/traefik.yml"
	dyn := p.DataDir + "/dynamic"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
api:
  dashboard: true
  insecure: true
entryPoints:
  web:
    address: "127.0.0.1:%[3]d"
providers:
  file:
    directory: %[1]s
    watch: true
EOF
fi
`, shq(dyn), shq(cfg), port(p))
}

func traefikRun(p Params) string {
	cfg := p.DataDir + "/traefik.yml"
	return fmt.Sprintf(`sed -i 's|127.0.0.1:[0-9]*|127.0.0.1:%d|' %s 2>/dev/null || true; exec traefik --configFile=%s`,
		port(p), shq(cfg), shq(cfg))
}

func corednsInit(p Params) string {
	cfg := p.DataDir + "/Corefile"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
.:5353 {
    forward . 1.1.1.1 8.8.8.8
    log
    errors
    health 127.0.0.1:%[3]d
}
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func corednsRun(p Params) string {
	cfg := p.DataDir + "/Corefile"
	return fmt.Sprintf("sed -i 's|health 127.0.0.1:[0-9]*|health 127.0.0.1:%d|' %s 2>/dev/null || true; exec coredns -conf %s",
		port(p), shq(cfg), shq(cfg))
}

func blockyInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
upstreams:
  groups:
    default:
      - 1.1.1.1
      - 8.8.8.8
ports:
  dns: 127.0.0.1:5353
  http: 127.0.0.1:%[3]d
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func blockyRun(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf("sed -i 's|http: 127.0.0.1:[0-9]*|http: 127.0.0.1:%d|' %s 2>/dev/null || true; exec blocky --config %s",
		port(p), shq(cfg), shq(cfg))
}

func headscaleInit(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
server_url: http://127.0.0.1:%[3]d
listen_addr: 127.0.0.1:%[3]d
metrics_listen_addr: 127.0.0.1:9090
grpc_listen_addr: 127.0.0.1:50443
private_key_path: %[4]s
noise:
  private_key_path: %[6]s
prefixes:
  v4: 100.64.0.0/10
  v6: fd7a:115c:a1e0::/48
database:
  type: sqlite
  sqlite:
    path: %[5]s
dns:
  magic_dns: true
  base_domain: example.com
  override_local_dns: false
  nameservers:
    global:
      - 1.1.1.1
derp:
  server:
    enabled: false
  urls:
    - https://controlplane.tailscale.com/derpmap/default
  paths: []
  auto_update_enabled: false
disable_check_updates: true
unix_socket: %[7]s
unix_socket_permission: "0770"
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p), shq(p.DataDir+"/noise_private.key"), shq(p.DataDir+"/db.sqlite"), shq(p.DataDir+"/noise_private.key"), shq(p.DataDir+"/headscale.sock"))
}

func headscaleRun(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf("sed -i 's|^listen_addr: 127.0.0.1:[0-9]*|listen_addr: 127.0.0.1:%d|' %s 2>/dev/null || true; exec headscale serve --config %s",
		port(p), shq(cfg), shq(cfg))
}

func blackboxInit(p Params) string {
	cfg := p.DataDir + "/blackbox.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
modules:
  http_2xx:
    prober: http
    timeout: 5s
EOF
fi
`, shq(p.DataDir), shq(cfg))
}

func alertmanagerInit(p Params) string {
	cfg := p.DataDir + "/alertmanager.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
route:
  receiver: noop
receivers:
  - name: noop
EOF
fi
`, shq(p.DataDir+"/data"), shq(cfg))
}

func nebulaInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
pki:
  ca: %[1]s/ca.crt
  cert: %[1]s/host.crt
  key: %[1]s/host.key
listen:
  host: 127.0.0.1
  port: %[3]d
tun:
  disabled: true
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func nebulaRun(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf("sed -i 's|^  port: [0-9]*|  port: %d|' %s 2>/dev/null || true; exec nebula -config %s",
		port(p), shq(cfg), shq(cfg))
}

func singboxInit(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
{
  "inbounds": [
    {
      "type": "mixed",
      "listen": "127.0.0.1",
      "listen_port": %[3]d
    }
  ],
  "outbounds": [
    { "type": "direct" }
  ]
}
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func singboxRun(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`sed -i 's|"listen_port": [0-9]*|"listen_port": %d|' %s 2>/dev/null || true; exec sing-box run -c %s`,
		port(p), shq(cfg), shq(cfg))
}

func xrayInit(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
{
  "inbounds": [
    {
      "listen": "127.0.0.1",
      "port": %[3]d,
      "protocol": "http"
    }
  ],
  "outbounds": [
    { "protocol": "freedom" }
  ]
}
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func xrayRun(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`sed -i 's|"port": [0-9]*|"port": %d|' %s 2>/dev/null || true; exec xray run -config %s`,
		port(p), shq(cfg), shq(cfg))
}

func ratholeInit(p Params) string {
	cfg := p.DataDir + "/server.toml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
[server]
bind_addr = "127.0.0.1:%[3]d"
default_token = %[4]q

[server.services.phleet-health]
type = "tcp"
bind_addr = "127.0.0.1:0"
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p), p.Password)
}

func ratholeRun(p Params) string {
	cfg := p.DataDir + "/server.toml"
	return fmt.Sprintf("sed -i 's|^bind_addr = .*|bind_addr = \"127.0.0.1:%d\"|' %s 2>/dev/null || true; exec rathole %s",
		port(p), shq(cfg), shq(cfg))
}

func sshwiftyInit(p Params) string {
	cfg := p.DataDir + "/sshwifty.conf.json"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
{
  "SharedKey": %[3]s,
  "DialTimeout": 10,
  "Servers": [
    {
      "ListenInterface": "127.0.0.1",
      "ListenPort": %[4]d,
      "InitialTimeout": 3,
      "ReadTimeout": 60,
      "WriteTimeout": 60,
      "HeartbeatTimeout": 20,
      "ReadDelay": 10,
      "WriteDelay": 10
    }
  ],
  "Presets": [],
  "OnlyAllowPresetRemotes": false
}
EOF
fi
`, shq(p.DataDir), shq(cfg), strconv.Quote(p.Password), port(p))
}

func sshwiftyRun(p Params) string {
	cfg := p.DataDir + "/sshwifty.conf.json"
	return fmt.Sprintf("sed -i 's|\"ListenPort\": [0-9]*|\"ListenPort\": %d|' %s 2>/dev/null || true; SSHWIFTY_CONFIG=%s exec sshwifty",
		port(p), shq(cfg), shq(cfg))
}
