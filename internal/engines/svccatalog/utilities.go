package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "microbin",
			Name:        "MicroBin",
			Summary:     "Tiny pastebin and file-sharing service with expiring pastes and QR codes.",
			Category:    "utilities",
			Website:     "https://microbin.eu",
			Source:      "https://github.com/szabodanika/microbin",
			Icon:        "clipboard",
			Version:     "v2.1.0",
			Binaries:    []string{"microbin"},
			MinRAMMB:    16,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "MICROBIN_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "microbin",
				Arm64:   "https://github.com/szabodanika/microbin/releases/download/v2.1.0/microbin-v2.1.0-aarch64-unknown-linux-musl.tar.gz",
				Amd64:   "https://github.com/szabodanika/microbin/releases/download/v2.1.0/microbin-v2.1.0-x86_64-unknown-linux-musl.tar.gz",
				Pattern: "microbin",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec microbin --port %d --data-dir %s", port(p), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "librespeed",
			Name:        "LibreSpeed",
			Summary:     "Self-hosted HTML5 internet and LAN speed test (Ookla Speedtest alternative).",
			Category:    "utilities",
			Website:     "https://librespeed.org",
			Source:      "https://github.com/librespeed/speedtest-go",
			Icon:        "gauge",
			Version:     "v1.1.6",
			Binaries:    []string{"speedtest-backend"},
			MinRAMMB:    24,
			DefaultPort: 8989,
			StopTimeout: 15,
			EnvKey:      "LIBRESPEED_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "speedtest-backend",
				Arm64:   "https://github.com/librespeed/speedtest-go/releases/download/v1.1.6/speedtest-go_1.1.6_linux_arm64.tar.gz",
				Amd64:   "https://github.com/librespeed/speedtest-go/releases/download/v1.1.6/speedtest-go_1.1.6_linux_amd64.tar.gz",
				Pattern: "speedtest-backend",
			},
			Init: librespeedInit,
			Run:  librespeedRun,
		},
		Spec{
			ID:          "artalk",
			Name:        "Artalk",
			Summary:     "Self-hosted comment system for blogs and static sites with moderation and alerts (Disqus / Commento alternative).",
			Category:    "utilities",
			Website:     "https://artalk.js.org",
			Source:      "https://github.com/ArtalkJS/Artalk",
			Icon:        "message",
			Version:     "v2.11.0",
			Binaries:    []string{"artalk"},
			MinRAMMB:    32,
			DefaultPort: 23366,
			StopTimeout: 20,
			EnvKey:      "ARTALK_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "artalk",
				Arm64:   "https://github.com/ArtalkJS/Artalk/releases/download/v2.11.0/artalk_v2.11.0_linux_arm64.tar.gz",
				Amd64:   "https://github.com/ArtalkJS/Artalk/releases/download/v2.11.0/artalk_v2.11.0_linux_amd64.tar.gz",
				Pattern: "artalk",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("ATK_HOST=127.0.0.1 ATK_PORT=%d ATK_DB_TYPE=sqlite ATK_DB_FILE=%s exec artalk server",
					port(p), shq(p.DataDir+"/artalk.db"))
			},
		},
		Spec{
			ID:          "remark42",
			Name:        "Remark42",
			Summary:     "Privacy-focused self-hosted comment engine backed by BoltDB (Disqus / Commento alternative).",
			Category:    "utilities",
			Website:     "https://remark42.com",
			Source:      "https://github.com/umputun/remark42",
			Icon:        "clipboard",
			Version:     "v1.19.0",
			Binaries:    []string{"remark42"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			HealthPath:  "/ping",
			EnvKey:      "REMARK42_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "remark42",
				Arm64:   "https://github.com/umputun/remark42/releases/download/v1.19.0/remark42.linux-arm64.tar.gz",
				Amd64:   "https://github.com/umputun/remark42/releases/download/v1.19.0/remark42.linux-amd64.tar.gz",
				Pattern: "remark42.linux-*",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/db")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec remark42 server --address 127.0.0.1 --port %d --url http://127.0.0.1:%d --secret %s --store.bolt.path %s --site default",
					port(p), port(p), shq(p.Password), shq(p.DataDir+"/db"))
			},
		},
	)
}

func librespeedInit(p Params) string {
	cfg := p.DataDir + "/settings.toml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
bind_address = "127.0.0.1"
listen_port = %[3]d
enable_cors = false
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p))
}

func librespeedRun(p Params) string {
	cfg := p.DataDir + "/settings.toml"
	return fmt.Sprintf("sed -i 's|^listen_port = .*|listen_port = %d|' %s 2>/dev/null || true; exec speedtest-backend -c %s",
		port(p), shq(cfg), shq(cfg))
}
