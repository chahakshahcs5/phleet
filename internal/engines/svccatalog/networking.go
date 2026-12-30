package svccatalog

import "fmt"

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
			StopTimeout: 15,
			HealthPath:  "/health",
			EnvKey:      "COREDNS_HEALTH_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "coredns",
				Arm64:   "https://github.com/coredns/coredns/releases/download/v1.15.0/coredns_1.15.0_linux_arm64.tgz",
				Amd64:   "https://github.com/coredns/coredns/releases/download/v1.15.0/coredns_1.15.0_linux_amd64.tgz",
				Pattern: "coredns",
			},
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
			StopTimeout: 15,
			EnvKey:      "BLOCKY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "blocky",
				Arm64:   "https://github.com/0xERR0R/blocky/releases/download/v0.39.0/blocky_v0.39.0_Linux_arm64.tar.gz",
				Amd64:   "https://github.com/0xERR0R/blocky/releases/download/v0.39.0/blocky_v0.39.0_Linux_x86_64.tar.gz",
				Pattern: "blocky",
			},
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
			EnvKey:      "DNSPROXY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "dnsproxy",
				Arm64:   "https://github.com/AdguardTeam/dnsproxy/releases/download/v0.87.1/dnsproxy-linux-arm64-v0.87.1.tar.gz",
				Amd64:   "https://github.com/AdguardTeam/dnsproxy/releases/download/v0.87.1/dnsproxy-linux-amd64-v0.87.1.tar.gz",
				Pattern: "dnsproxy",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec dnsproxy -l 127.0.0.1 -p %d -u https://1.1.1.1/dns-query", port(p))
			},
		},
		Spec{
			ID:          "headscale",
			Name:        "Headscale",
			Summary:     "Self-hosted Tailscale control server on SQLite (Tailscale coordination plane alternative).",
			Category:    "networking",
			Subcategory: "tunnels-mesh",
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
			Subcategory: "tunnels-mesh",
			Website:     "https://nebula.defined.net",
			Source:      "https://github.com/slackhq/nebula",
			Icon:        "shield",
			Version:     "v1.12.0",
			Binaries:    []string{"nebula"},
			MinRAMMB:    24,
			DefaultPort: 4242,
			StopTimeout: 20,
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
			Subcategory: "dns",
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
			Subcategory: "dns",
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
			Subcategory: "tunnels-mesh",
			Website:     "https://github.com/jpillora/chisel",
			Source:      "https://github.com/jpillora/chisel",
			Icon:        "shield",
			Version:     "v1.13.1",
			Binaries:    []string{"chisel"},
			NoBackup:    true,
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
			Subcategory: "tunnels-mesh",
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
			Subcategory: "tunnels-mesh",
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
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/keys")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec sish --ssh-address=127.0.0.1:2222 --http-address=127.0.0.1:%d --domain=localhost --admin-console --admin-console-token=%s --private-keys-directory=%s",
					port(p), shq(p.Password), shq(p.DataDir+"/keys"))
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
private_key_path: %[1]s/noise_private.key
database:
  type: sqlite
  sqlite:
    path: %[1]s/db.sqlite
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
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
