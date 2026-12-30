package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "beszel",
			Name:        "Beszel",
			Summary:     "Lightweight server monitoring hub with historical charts and alerts (Datadog / Netdata alternative).",
			Category:    "monitoring",
			Subcategory: "system-infra",
			Website:     "https://beszel.dev",
			Source:      "https://github.com/henrygd/beszel",
			Icon:        "activity",
			Version:     "v0.21.2",
			Binaries:    []string{"beszel"},
			MinRAMMB:    48,
			DefaultPort: 8090,
			StopTimeout: 20,
			HealthPath:  "/api/health",
			EnvKey:      "BESZEL_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "beszel",
				Arm64:   "https://github.com/henrygd/beszel/releases/download/v0.21.2/beszel_linux_arm64.tar.gz",
				Amd64:   "https://github.com/henrygd/beszel/releases/download/v0.21.2/beszel_linux_amd64.tar.gz",
				Pattern: "beszel",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/pb_data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec beszel serve --http 127.0.0.1:%d --dir %s",
					port(p), shq(p.DataDir+"/pb_data"))
			},
		},
		Spec{
			ID:          "statping",
			Name:        "Statping-ng",
			Summary:     "Uptime monitoring and public status page with alerts and latency graphs (UptimeRobot / Statuspage alternative).",
			Category:    "monitoring",
			Subcategory: "uptime-status",
			Website:     "https://github.com/statping-ng/statping-ng",
			Source:      "https://github.com/statping-ng/statping-ng",
			Icon:        "activity",
			Version:     "v0.93.0",
			Binaries:    []string{"statping"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "STATPING_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "statping",
				Arm64:   "https://github.com/statping-ng/statping-ng/releases/download/v0.93.0/statping-linux-arm64.tar.gz",
				Amd64:   "https://github.com/statping-ng/statping-ng/releases/download/v0.93.0/statping-linux-amd64.tar.gz",
				Pattern: "statping",
			},
			Init: statpingInit,
			Run: func(p Params) string {
				return fmt.Sprintf("SAMPLE_DATA=false STATPING_DIR=%s exec statping --ip 127.0.0.1 --port %d", shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "uptime-kuma",
			Name:        "Uptime Kuma",
			Summary:     "Popular self-hosted uptime monitoring tool with status pages, alerts and ping charts (container runtime required).",
			Category:    "monitoring",
			Subcategory: "uptime-status",
			Website:     "https://uptime.kuma.pet",
			Source:      "https://github.com/louislam/uptime-kuma",
			Icon:        "activity",
			Version:     "2.5.13",
			Runtime:     "container",
			MinRAMMB:    160,
			DefaultPort: 3001,
			StopTimeout: 30,
			EnvKey:      "UPTIME_KUMA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "uptime-kuma",
			},
			Container: &ContainerSpec{
				Image:         "louislam/uptime-kuma:2.5.13",
				ContainerPort: 3001,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"UPTIME_KUMA_HOST": "127.0.0.1",
						"UPTIME_KUMA_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "gatus",
			Name:        "Gatus",
			Summary:     "Developer-oriented automated health dashboard with YAML conditions and alerting (container runtime required).",
			Category:    "monitoring",
			Subcategory: "uptime-status",
			Website:     "https://gatus.io",
			Source:      "https://github.com/TwiN/gatus",
			Icon:        "activity",
			Version:     "v5.38.0",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			HealthPath:  "/health",
			EnvKey:      "GATUS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "gatus",
			},
			Container: &ContainerSpec{
				Image:         "twinproduction/gatus:v5.38.0",
				ContainerPort: 8080,
				DataMount:     "/data",
			},
		},
		Spec{
			ID:          "watchyourlan",
			Name:        "WatchYourLAN",
			Summary:     "Lightweight LAN IP and device scanner with history and notifications on SQLite.",
			Category:    "monitoring",
			Subcategory: "system-infra",
			Website:     "https://github.com/aceberg/WatchYourLAN",
			Source:      "https://github.com/aceberg/WatchYourLAN",
			Icon:        "activity",
			Version:     "2.1.4",
			Binaries:    []string{"watchyourlan"},
			MinRAMMB:    24,
			DefaultPort: 8840,
			StopTimeout: 15,
			EnvKey:      "WATCHYOURLAN_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "watchyourlan",
				Arm64:   "https://github.com/aceberg/WatchYourLAN/releases/download/2.1.4/watchyourlan_2.1.4_linux_arm64.tar.gz",
				Amd64:   "https://github.com/aceberg/WatchYourLAN/releases/download/2.1.4/watchyourlan_2.1.4_linux_amd64.tar.gz",
				Pattern: "watchyourlan*",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("HOST=127.0.0.1 PORT=%d exec watchyourlan -d %s",
					port(p), shq(p.DataDir))
			},
		},
		Spec{
			ID:          "healthchecks",
			Name:        "Healthchecks",
			Summary:     "Cron job and background task monitoring with ping URLs, grace times and alerts (container runtime required).",
			Category:    "monitoring",
			Subcategory: "uptime-status",
			Website:     "https://healthchecks.io",
			Source:      "https://github.com/healthchecks/healthchecks",
			Icon:        "activity",
			Version:     "5.1.20261221",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8000,
			StopTimeout: 25,
			EnvKey:      "HEALTHCHECKS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "healthchecks",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/healthchecks:5.1.20261221",
				ContainerPort: 8000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SITE_ROOT":  "http://127.0.0.1:" + strconv.Itoa(port(p)),
						"SECRET_KEY": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "kener",
			Name:        "Kener",
			Summary:     "Sleek modern status page with incident tracking, API and SQLite storage (container runtime required).",
			Category:    "monitoring",
			Subcategory: "uptime-status",
			Website:     "https://kener.ing",
			Source:      "https://github.com/rajnandan1/kener",
			Icon:        "activity",
			Version:     "4.3.10",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 3000,
			StopTimeout: 25,
			EnvKey:      "KENER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "kener",
			},
			Container: &ContainerSpec{
				Image:         "rajnandan1/kener:4.3.10",
				ContainerPort: 3000,
				DataMount:     "/app/database",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"KENER_SECRET_KEY": p.Password,
						"ORIGIN":           "http://127.0.0.1:" + strconv.Itoa(port(p)),
						"PORT":             strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "smokeping",
			Name:        "SmokePing",
			Summary:     "Classic network latency and packet-loss graphing tool with RRD history (container runtime required).",
			Category:    "monitoring",
			Subcategory: "network-speed",
			Website:     "https://oss.oetiker.ch/smokeping/",
			Source:      "https://github.com/oetiker/SmokePing",
			Icon:        "activity",
			Version:     "2.9.0",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 80,
			StopTimeout: 20,
			EnvKey:      "SMOKEPING_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "smokeping",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/smokeping:2.9.0",
				ContainerPort: 80,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "speedtest-tracker",
			Name:        "Speedtest Tracker",
			Summary:     "Self-hosted internet speed test scheduler with history graphs and SQLite storage (container runtime required).",
			Category:    "monitoring",
			Subcategory: "network-speed",
			Website:     "https://docs.speedtest-tracker.dev",
			Source:      "https://github.com/alexjustesen/speedtest-tracker",
			Icon:        "activity",
			Version:     "1.17.0",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 80,
			StopTimeout: 25,
			EnvKey:      "SPEEDTEST_TRACKER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "speedtest-tracker",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/speedtest-tracker:1.17.0",
				ContainerPort: 80,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"APP_KEY":       laravelKey(p.Password),
						"APP_URL":       "http://127.0.0.1:" + strconv.Itoa(port(p)),
						"DB_CONNECTION": "sqlite",
					}
				},
			},
		},
		Spec{
			ID:          "glances",
			Name:        "Glances",
			Summary:     "Cross-platform system resource monitoring web UI and REST API for CPU, RAM, disk and network (container runtime required).",
			Category:    "monitoring",
			Subcategory: "system-infra",
			Website:     "https://nicolargo.github.io/glances/",
			Source:      "https://github.com/nicolargo/glances",
			Icon:        "activity",
			Version:     "5.0.1",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    48,
			DefaultPort: 61208,
			StopTimeout: 15,
			EnvKey:      "GLANCES_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "glances",
			},
			Container: &ContainerSpec{
				Image:         "nicolargo/glances:5.0.1",
				ContainerPort: 61208,
				DataMount:     "/glances/conf",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"GLANCES_OPT": "-w --bind 127.0.0.1 --port " + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "tautulli",
			Name:        "Tautulli",
			Summary:     "Analytics, history and notification manager for Plex media servers with a rich web UI (container runtime required).",
			Category:    "monitoring",
			Subcategory: "system-infra",
			Website:     "https://tautulli.com",
			Source:      "https://github.com/Tautulli/Tautulli",
			Icon:        "activity",
			Version:     "2.19.2",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 8181,
			StopTimeout: 25,
			EnvKey:      "TAUTULLI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "tautulli",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/tautulli:2.19.2",
				ContainerPort: 8181,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "grafana",
			Name:        "Grafana",
			Summary:     "Leading open-source observability and metrics dashboard platform on SQLite (container runtime required).",
			Category:    "monitoring",
			Subcategory: "system-infra",
			Website:     "https://grafana.com",
			Source:      "https://github.com/grafana/grafana",
			Icon:        "activity",
			Version:     "13.0.2",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 3000,
			StopTimeout: 30,
			HealthPath:  "/api/health",
			EnvKey:      "GRAFANA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "grafana",
			},
			Container: &ContainerSpec{
				Image:         "grafana/grafana-oss:13.0.2",
				ContainerPort: 3000,
				DataMount:     "/var/lib/grafana",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"GF_SERVER_HTTP_PORT":        strconv.Itoa(port(p)),
						"GF_SECURITY_ADMIN_PASSWORD": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "loki",
			Name:        "Grafana Loki",
			Summary:     "Horizontally-scalable, label-indexed log aggregation system with LogQL (container runtime required).",
			Category:    "monitoring",
			Subcategory: "logs-tracing",
			Website:     "https://grafana.com/oss/loki/",
			Source:      "https://github.com/grafana/loki",
			Icon:        "activity",
			Version:     "3.6.24",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 3100,
			StopTimeout: 25,
			HealthPath:  "/ready",
			EnvKey:      "LOKI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "loki",
			},
			Container: &ContainerSpec{
				Image:         "grafana/loki:3.6.24",
				ContainerPort: 3100,
				DataMount:     "/loki",
			},
		},
		Spec{
			ID:          "jaeger",
			Name:        "Jaeger",
			Summary:     "Open-source distributed tracing backend and web UI supporting OTLP (container runtime required).",
			Category:    "monitoring",
			Subcategory: "logs-tracing",
			Website:     "https://www.jaegertracing.io",
			Source:      "https://github.com/jaegertracing/jaeger",
			Icon:        "activity",
			Version:     "1.76.0",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    96,
			DefaultPort: 16686,
			StopTimeout: 20,
			EnvKey:      "JAEGER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "jaeger",
			},
			Container: &ContainerSpec{
				Image:         "jaegertracing/all-in-one:1.76.0",
				ContainerPort: 16686,
				DataMount:     "/tmp/jaeger",
			},
		},
		Spec{
			ID:          "zipkin",
			Name:        "Zipkin",
			Summary:     "Distributed tracing collector and web UI for latency troubleshooting (container runtime required).",
			Category:    "monitoring",
			Subcategory: "logs-tracing",
			Website:     "https://zipkin.io",
			Source:      "https://github.com/openzipkin/zipkin",
			Icon:        "activity",
			Version:     "3.6.1",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    192,
			DefaultPort: 9411,
			StopTimeout: 25,
			HealthPath:  "/health",
			EnvKey:      "ZIPKIN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "zipkin",
			},
			Container: &ContainerSpec{
				Image:         "openzipkin/zipkin:3.6.1",
				ContainerPort: 9411,
				DataMount:     "/tmp/zipkin",
			},
		},
	)
}

func statpingInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
cat > %[2]s <<EOF
host: "127.0.0.1"
port: "%[3]d"
db_conn: "sqlite"
statping_dir: %[1]q
sample_data: false
EOF
sed -i 's|^port: .*|port: "%[4]d"|' %[2]s 2>/dev/null || true
`, shq(p.DataDir), shq(cfg), port(p), port(p))
}
