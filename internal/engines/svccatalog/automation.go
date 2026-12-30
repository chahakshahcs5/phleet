package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "dagu",
			Name:        "Dagu",
			Summary:     "YAML-based DAG and cron workflow scheduler with a web UI (Airflow / Cronicle alternative).",
			Category:    "automation",
			Subcategory: "workflows",
			Website:     "https://dagu.sh",
			Source:      "https://github.com/dagu-org/dagu",
			Icon:        "workflow",
			Version:     "v2.32.1",
			Binaries:    []string{"dagu"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "DAGU_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "dagu",
				Arm64:   "https://github.com/dagu-org/dagu/releases/download/v2.32.1/dagu_2.32.1_linux_arm64.tar.gz",
				Amd64:   "https://github.com/dagu-org/dagu/releases/download/v2.32.1/dagu_2.32.1_linux_amd64.tar.gz",
				Pattern: "dagu",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/dags")) },
			Run: func(p Params) string {
				return fmt.Sprintf("DAGU_HOME=%s exec dagu start-all --host 127.0.0.1 --port %d",
					shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "olivetin",
			Name:        "OliveTin",
			Summary:     "Simple web UI buttons for safely running predefined shell commands and scripts from your browser.",
			Category:    "automation",
			Subcategory: "webhooks",
			Website:     "https://www.olivetin.app",
			Source:      "https://github.com/OliveTin/OliveTin",
			Icon:        "workflow",
			Version:     "3000.24.3",
			Binaries:    []string{"olivetin"},
			MinRAMMB:    32,
			DefaultPort: 1337,
			StopTimeout: 20,
			EnvKey:      "OLIVETIN_URL",
			Artifact: Artifact{
				Mode:    InstallTree,
				Name:    "olivetin",
				Arm64:   "https://github.com/OliveTin/OliveTin/releases/download/3000.24.3/OliveTin-linux-arm64.tar.gz",
				Amd64:   "https://github.com/OliveTin/OliveTin/releases/download/3000.24.3/OliveTin-linux-amd64.tar.gz",
				Pattern: "OliveTin",
			},
			Init: olivetinInit,
			Run:  olivetinRun,
		},
		Spec{
			ID:          "webhookd",
			Name:        "webhookd",
			Summary:     "Minimalist webhook server that executes shell scripts on HTTP requests with live output streaming.",
			Category:    "automation",
			Subcategory: "webhooks",
			Website:     "https://github.com/ncarlier/webhookd",
			Source:      "https://github.com/ncarlier/webhookd",
			Icon:        "workflow",
			Version:     "v1.22.2",
			Binaries:    []string{"webhookd"},
			MinRAMMB:    16,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "WEBHOOKD_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "webhookd",
				Arm64:   "https://github.com/ncarlier/webhookd/releases/download/v1.22.2/webhookd-linux-arm64.tgz",
				Amd64:   "https://github.com/ncarlier/webhookd/releases/download/v1.22.2/webhookd-linux-amd64.tgz",
				Pattern: "webhookd",
			},
			Init: webhookdInit,
			Run: func(p Params) string {
				return fmt.Sprintf("WHD_LISTEN_ADDR=127.0.0.1:%d WHD_SCRIPTS=%s exec webhookd",
					port(p), shq(p.DataDir+"/scripts"))
			},
		},
		Spec{
			ID:          "changedetection",
			Name:        "changedetection.io",
			Summary:     "Website change detection, price drop and restock monitoring with diff views and alerts (container runtime required).",
			Category:    "automation",
			Subcategory: "monitoring",
			Website:     "https://changedetection.io",
			Source:      "https://github.com/dgtlmoon/changedetection.io",
			Icon:        "workflow",
			Version:     "0.71.5",
			Runtime:     "container",
			MinRAMMB:    160,
			DefaultPort: 5000,
			StopTimeout: 30,
			EnvKey:      "CHANGEDETECTION_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "changedetection",
			},
			Container: &ContainerSpec{
				Image:         "ghcr.io/dgtlmoon/changedetection.io:0.71.5",
				ContainerPort: 5000,
				DataMount:     "/datastore",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "node-red",
			Name:        "Node-RED",
			Summary:     "Low-code visual flow programming for wiring IoT devices, webhooks and APIs (container runtime required).",
			Category:    "automation",
			Subcategory: "workflows",
			Website:     "https://nodered.org",
			Source:      "https://github.com/node-red/node-red",
			Icon:        "workflow",
			Version:     "4.1.20-20-minimal",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 1880,
			StopTimeout: 25,
			EnvKey:      "NODERED_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "node-red",
			},
			Container: &ContainerSpec{
				Image:         "nodered/node-red:4.1.20-20-minimal",
				ContainerPort: 1880,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "cronicle",
			Name:        "Cronicle",
			Summary:     "Web-based task scheduler and cron runner with live logs, retries and email/webhook alerts (container runtime required).",
			Category:    "automation",
			Subcategory: "workflows",
			Website:     "https://github.com/jhuckaby/Cronicle",
			Source:      "https://github.com/bluet/cronicle-docker",
			Icon:        "workflow",
			Version:     "0.9.99",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 3012,
			StopTimeout: 25,
			EnvKey:      "CRONICLE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "cronicle",
			},
			Container: &ContainerSpec{
				Image:         "bluet/cronicle-docker:0.9.99",
				ContainerPort: 3012,
				DataMount:     "/opt/cronicle/data",
			},
		},
		Spec{
			ID:          "gosmee",
			Name:        "gosmee",
			Summary:     "Webhook forwarder and replayer for delivering public webhooks to local servers (smee.io alternative).",
			Category:    "automation",
			Subcategory: "webhooks",
			Website:     "https://github.com/chmouel/gosmee",
			Source:      "https://github.com/chmouel/gosmee",
			Icon:        "workflow",
			Version:     "v0.32.1",
			Binaries:    []string{"gosmee"},
			NoBackup:    true,
			MinRAMMB:    16,
			DefaultPort: 3333,
			StopTimeout: 15,
			EnvKey:      "GOSMEE_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "gosmee",
				Arm64:   "https://github.com/chmouel/gosmee/releases/download/v0.32.1/gosmee_0.32.1_linux_arm64.tar.gz",
				Amd64:   "https://github.com/chmouel/gosmee/releases/download/v0.32.1/gosmee_0.32.1_linux_x86_64.tar.gz",
				Pattern: "gosmee",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec gosmee server --address 127.0.0.1 --port %d", port(p))
			},
		},
		Spec{
			ID:          "esphome",
			Name:        "ESPHome",
			Summary:     "Smart home dashboard and YAML firmware builder for ESP32 / ESP8266 devices (container runtime required).",
			Category:    "automation",
			Subcategory: "smart-home",
			Website:     "https://esphome.io",
			Source:      "https://github.com/esphome/esphome",
			Icon:        "workflow",
			Version:     "2026.12.2",
			Runtime:     "container",
			MinRAMMB:    256,
			DefaultPort: 6052,
			StopTimeout: 30,
			EnvKey:      "ESPHOME_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "esphome",
			},
			Container: &ContainerSpec{
				Image:         "esphome/esphome:2026.12.2",
				ContainerPort: 6052,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "homeassistant",
			Name:        "Home Assistant",
			Summary:     "Open-source smart home automation hub supporting 2,000+ integrations locally (container runtime required).",
			Category:    "automation",
			Subcategory: "smart-home",
			Website:     "https://www.home-assistant.io",
			Source:      "https://github.com/home-assistant/core",
			Icon:        "workflow",
			Version:     "2026.12.3",
			Runtime:     "container",
			MinRAMMB:    384,
			DefaultPort: 8123,
			StopTimeout: 30,
			EnvKey:      "HOMEASSISTANT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "homeassistant",
			},
			Container: &ContainerSpec{
				Image:         "homeassistant/home-assistant:2026.12.3",
				ContainerPort: 8123,
				DataMount:     "/config",
			},
		},
	)
}

func olivetinInit(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
listenAddressSingleHTTPFrontend: 127.0.0.1:%[3]d
actions:
  - title: Hello phleet
    shell: echo "OliveTin is running on $(hostname)"
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func olivetinRun(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf("sed -i 's|^listenAddressSingleHTTPFrontend:.*|listenAddressSingleHTTPFrontend: 127.0.0.1:%d|' %s 2>/dev/null || true; PORT=%d exec olivetin --configdir %s",
		port(p), shq(cfg), port(p), shq(p.DataDir))
}

func webhookdInit(p Params) string {
	scripts := p.DataDir + "/scripts"
	sample := scripts + "/ping.sh"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
#!/bin/sh
echo "pong $(date -u +%%Y-%%m-%%dT%%H:%%M:%%SZ)"
EOF
  chmod 755 %[2]s
fi
`, shq(scripts), shq(sample))
}
