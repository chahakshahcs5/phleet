package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "gotosocial",
			Name:        "GoToSocial",
			Summary:     "Lightweight ActivityPub / Fediverse social media server on SQLite (Mastodon alternative).",
			Category:    "social",
			Subcategory: "fediverse",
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
				Mode:    InstallTree,
				Name:    "gotosocial",
				Arm64:   "https://codeberg.org/superseriousbusiness/gotosocial/releases/download/v0.22.6/gotosocial_0.22.6_linux_arm64.tar.gz",
				Amd64:   "https://codeberg.org/superseriousbusiness/gotosocial/releases/download/v0.22.6/gotosocial_0.22.6_linux_amd64.tar.gz",
				Pattern: "gotosocial",
			},
			Init: gotosocialInit,
			Run:  gotosocialRun,
		},
		Spec{
			ID:          "writefreely",
			Name:        "WriteFreely",
			Summary:     "Minimalist Markdown blogging and ActivityPub / Fediverse publishing platform backed by SQLite.",
			Category:    "social",
			Subcategory: "fediverse",
			Website:     "https://writefreely.org",
			Source:      "https://github.com/writefreely/writefreely",
			Icon:        "users",
			Version:     "v0.17.3",
			Binaries:    []string{"writefreely"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "WRITEFREELY_URL",
			Artifact: Artifact{
				Mode:    InstallTree,
				Name:    "writefreely",
				Arm64:   "https://github.com/writefreely/writefreely/releases/download/v0.17.3/writefreely_0.17.3_linux_arm64.tar.gz",
				Amd64:   "https://github.com/writefreely/writefreely/releases/download/v0.17.3/writefreely_0.17.3_linux_amd64.tar.gz",
				Pattern: "writefreely",
			},
			Init: writefreelyInit,
			Run:  writefreelyRun,
		},
		Spec{
			ID:          "conduit",
			Name:        "Conduit",
			Summary:     "Lightweight, fast Matrix chat homeserver written in Rust with RocksDB storage (container runtime required).",
			Category:    "social",
			Subcategory: "chat",
			Website:     "https://conduit.rs",
			Source:      "https://gitlab.com/famedly/conduit",
			Icon:        "users",
			Version:     "v0.10.18",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 6167,
			StopTimeout: 25,
			EnvKey:      "CONDUIT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "conduit",
			},
			Container: &ContainerSpec{
				Image:         "matrixconduit/matrix-conduit:v0.10.18",
				ContainerPort: 6167,
				DataMount:     "/var/lib/matrix-conduit",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"CONDUIT_CONFIG":                  "/var/lib/matrix-conduit/conduit.toml",
						"CONDUIT_SERVER_NAME":             "localhost",
						"CONDUIT_DATABASE_BACKEND":        "rocksdb",
						"CONDUIT_DATABASE_PATH":           "/var/lib/matrix-conduit",
						"CONDUIT_ADDRESS":                 "127.0.0.1",
						"CONDUIT_PORT":                    strconv.Itoa(port(p)),
						"CONDUIT_ALLOW_REGISTRATION":      "true",
						"CONDUIT_ALLOW_FEDERATION":        "false",
						"CONDUIT_ALLOW_CHECK_FOR_UPDATES": "false",
					}
				},
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`cat > %[1]s <<EOF
[global]
server_name = "localhost"
database_backend = "rocksdb"
database_path = "/var/lib/matrix-conduit"
address = "127.0.0.1"
port = %[2]d
max_request_size = 20000000
allow_registration = true
allow_federation = false
allow_check_for_updates = false
EOF
`, shq(p.DataDir+"/data/conduit.toml"), port(p))
			},
		},
		Spec{
			ID:          "element-web",
			Name:        "Element Web",
			Summary:     "Official Matrix chat web client running 100% client-side (~0 MB phone RAM; pairs with Conduit or any Matrix homeserver).",
			Category:    "social",
			Subcategory: "chat",
			Website:     "https://element.io",
			Source:      "https://github.com/element-hq/element-web",
			Icon:        "users",
			Version:     "v1.12.38",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "ELEMENT_WEB_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "element-web",
				StaticURL: "https://github.com/element-hq/element-web/releases/download/v1.12.38/element-v1.12.38.tar.gz",
			},
		},
		Spec{
			ID:          "cinny",
			Name:        "Cinny",
			Summary:     "Sleek, Discord-inspired Matrix chat web client running 100% client-side (~0 MB phone RAM; pairs with Conduit).",
			Category:    "social",
			Subcategory: "chat",
			Website:     "https://cinny.in",
			Source:      "https://github.com/cinnyapp/cinny",
			Icon:        "users",
			Version:     "v5.0.3",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "CINNY_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "cinny",
				StaticURL: "https://github.com/cinnyapp/cinny/releases/download/v5.0.3/cinny-v5.0.3.tar.gz",
			},
		},
		Spec{
			ID:          "thelounge",
			Name:        "The Lounge",
			Summary:     "Modern self-hosted IRC web client and always-on bouncer (container runtime required).",
			Category:    "social",
			Subcategory: "chat",
			Website:     "https://thelounge.chat",
			Source:      "https://github.com/thelounge/thelounge",
			Icon:        "users",
			Version:     "4.5.2",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 9000,
			StopTimeout: 20,
			EnvKey:      "THELOUNGE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "thelounge",
			},
			Container: &ContainerSpec{
				Image:         "thelounge/thelounge:4.5.2",
				ContainerPort: 9000,
				DataMount:     "/var/opt/thelounge",
			},
		},
		Spec{
			ID:          "matterbridge",
			Name:        "Matterbridge",
			Summary:     "Simple chat bridge connecting Matrix, IRC, Discord, Telegram, Slack and 20+ messaging protocols via TOML config.",
			Category:    "social",
			Subcategory: "chat",
			Website:     "https://github.com/42wim/matterbridge",
			Source:      "https://github.com/42wim/matterbridge",
			Icon:        "users",
			Version:     "v1.26.0",
			Binaries:    []string{"matterbridge"},
			MinRAMMB:    24,
			DefaultPort: 4242,
			StopTimeout: 20,
			EnvKey:      "MATTERBRIDGE_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "matterbridge",
				Arm64: "https://github.com/42wim/matterbridge/releases/download/v1.26.0/matterbridge-1.26.0-linux-arm64",
				Amd64: "https://github.com/42wim/matterbridge/releases/download/v1.26.0/matterbridge-1.26.0-linux-64bit",
			},
			Init: matterbridgeInit,
			Run:  matterbridgeRun,
		},
	)
}

func matterbridgeInit(p Params) string {
	cfg := p.DataDir + "/matterbridge.toml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
[api.local]
BindAddress="127.0.0.1:%[3]d"
Token=%[4]q

[[gateway]]
name="phleet"
enable=true

  [[gateway.inout]]
  account="api.local"
  channel="api"
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p), p.Password)
}

func matterbridgeRun(p Params) string {
	cfg := p.DataDir + "/matterbridge.toml"
	return fmt.Sprintf("sed -i 's|^BindAddress=.*|BindAddress=\"127.0.0.1:%d\"|' %s 2>/dev/null || true; exec matterbridge -conf %s",
		port(p), shq(cfg), shq(cfg))
}

func writefreelyInit(p Params) string {
	cfg := p.DataDir + "/config.ini"
	return fmt.Sprintf(`mkdir -p %[1]s %[2]s
if [ ! -f %[3]s ]; then
  cat > %[3]s <<EOF
[server]
port = %[4]d
bind = 127.0.0.1
keys_parent_dir = %[2]s

[database]
type = sqlite3
filename = %[5]s

[app]
site_name = phleet blog
host = http://127.0.0.1:%[4]d
single_user = true
EOF
fi
if [ ! -f %[5]s ]; then
  writefreely -c %[3]s db init || true
fi
if [ ! -f %[2]s/email.aes256 ]; then
  writefreely -c %[3]s keys generate || true
fi
`, shq(p.DataDir), shq(p.DataDir+"/keys"), shq(cfg), port(p), p.DataDir+"/writefreely.db")
}

func writefreelyRun(p Params) string {
	cfg := p.DataDir + "/config.ini"
	return fmt.Sprintf("sed -i 's|^port = [0-9]*|port = %d|' %s 2>/dev/null || true; exec writefreely -c %s",
		port(p), shq(cfg), shq(cfg))
}

func gotosocialInit(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  STATE="${PHLEET_STATE_DIR:-$HOME/.phleet}"
  cat > %[2]s <<EOF
host: "127.0.0.1:%[3]d"
protocol: "http"
bind-address: "127.0.0.1"
port: %[3]d
db-type: "sqlite"
db-address: %[4]q
storage-backend: "local"
storage-local-base-path: %[1]q
web-template-dir: "$STATE/services/gotosocial/web/template"
web-asset-base-dir: "$STATE/services/gotosocial/web/assets"
EOF
fi
`, shq(p.DataDir+"/storage"), shq(cfg), port(p), p.DataDir+"/sqlite.db")
}

func gotosocialRun(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf("sed -i 's|^port: [0-9]*|port: %d|' %s 2>/dev/null || true; exec gotosocial --config-path %s server start",
		port(p), shq(cfg), shq(cfg))
}
