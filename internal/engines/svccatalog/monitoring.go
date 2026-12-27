package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "beszel",
			Name:        "Beszel",
			Summary:     "Lightweight server monitoring hub with historical charts and alerts (Datadog / Netdata alternative).",
			Category:    "monitoring",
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
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("HOST=127.0.0.1 PORT=%d DB_CONN=sqlite STATPING_DIR=%s exec statping",
					port(p), shq(p.DataDir))
			},
		},
	)
}
