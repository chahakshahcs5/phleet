package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "gotosocial",
			Name:        "GoToSocial",
			Summary:     "Lightweight ActivityPub / Fediverse social media server on SQLite (Mastodon alternative).",
			Category:    "social",
			Website:     "https://gotosocial.org",
			Source:      "https://codeberg.org/superseriousbusiness/gotosocial",
			Icon:        "users",
			Version:     "v0.22.6",
			Binaries:    []string{"gotosocial"},
			MinRAMMB:    64,
			DefaultPort: 8080,
			StopTimeout: 25,
			HealthPath:  "/livez",
			EnvKey:      "GOTOSOCIAL_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "gotosocial",
				Arm64:   "https://codeberg.org/superseriousbusiness/gotosocial/releases/download/v0.22.6/gotosocial_0.22.6_linux_arm64.tar.gz",
				Amd64:   "https://codeberg.org/superseriousbusiness/gotosocial/releases/download/v0.22.6/gotosocial_0.22.6_linux_amd64.tar.gz",
				Pattern: "gotosocial",
			},
			Init: gotosocialInit,
			Run:  gotosocialRun,
		},
	)
}

func gotosocialInit(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
host: "127.0.0.1:%[3]d"
protocol: "http"
bind-address: "127.0.0.1"
port: %[3]d
db-type: "sqlite"
db-address: %[4]q
storage-backend: "local"
storage-local-base-path: %[1]q
EOF
fi
`, shq(p.DataDir+"/storage"), shq(cfg), port(p), p.DataDir+"/sqlite.db")
}

func gotosocialRun(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf("sed -i 's|^port: [0-9]*|port: %d|' %s 2>/dev/null || true; exec gotosocial --config-path %s server start",
		port(p), shq(cfg), shq(cfg))
}
