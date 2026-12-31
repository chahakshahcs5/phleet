package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "gotify",
			Name:        "Gotify",
			Summary:     "Self-hosted push notification server with a web UI and a simple HTTP API.",
			Category:    "notifications",
			Subcategory: "push",
			Website:     "https://gotify.net",
			Source:      "https://github.com/gotify/server",
			Icon:        "bell",
			Version:     "v3.1.1",
			Binaries:    []string{"gotify"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "GOTIFY_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "gotify",
				Arm64:   "https://github.com/gotify/server/releases/download/v3.1.1/gotify-linux-arm64.zip",
				Amd64:   "https://github.com/gotify/server/releases/download/v3.1.1/gotify-linux-amd64.zip",
				Pattern: "gotify*",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s %s\n", shq(p.DataDir+"/data"), shq(p.DataDir+"/data/images"), shq(p.DataDir+"/data/plugins"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("GOTIFY_SERVER_LISTENADDR=127.0.0.1 GOTIFY_SERVER_PORT=%d GOTIFY_DATABASE_DIALECT=sqlite3 GOTIFY_DATABASE_CONNECTION=%s GOTIFY_UPLOADEDIMAGESDIR=%s GOTIFY_PLUGINSDIR=%s exec gotify serve",
					port(p), shq(p.DataDir+"/data/gotify.db"), shq(p.DataDir+"/data/images"), shq(p.DataDir+"/data/plugins"))
			},
		},
		Spec{
			ID:          "listmonk",
			Name:        "Listmonk",
			Summary:     "Self-hosted newsletter and mailing list manager (Mailchimp alternative). Needs a PostgreSQL addon; paste its DATABASE_URL when installing.",
			Category:    "notifications",
			Subcategory: "newsletters",
			Website:     "https://listmonk.app",
			Source:      "https://github.com/knadh/listmonk",
			Icon:        "bell",
			Version:     "v7.0.0-beta.3",
			Binaries:    []string{"listmonk"},
			MinRAMMB:    48,
			DefaultPort: 9000,
			StopTimeout: 20,
			NoBackup:    true,
			Requires:    []string{"postgres"},
			HealthPath:  "/health",
			EnvKey:      "LISTMONK_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "listmonk",
				Arm64:   "https://github.com/knadh/listmonk/releases/download/v7.0.0-beta.3/listmonk_7.0.0-beta.3_linux_arm64.tar.gz",
				Amd64:   "https://github.com/knadh/listmonk/releases/download/v7.0.0-beta.3/listmonk_7.0.0-beta.3_linux_amd64.tar.gz",
				Pattern: "listmonk",
			},
			Run: listmonkRun,
		},
		Spec{
			ID:          "apprise-api",
			Name:        "Apprise API",
			Summary:     "Single HTTP API to send notifications to 90+ services including Discord, Telegram, Slack and ntfy (container runtime required).",
			Category:    "notifications",
			Subcategory: "push",
			Website:     "https://github.com/caronc/apprise-api",
			Source:      "https://github.com/caronc/apprise-api",
			Icon:        "bell",
			Version:     "2.4.0",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8000,
			StopTimeout: 20,
			EnvKey:      "APPRISE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "apprise-api",
			},
			Container: &ContainerSpec{
				Image:         "caronc/apprise:2.4.0",
				ContainerPort: 8000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"APPRISE_STATEFUL_MODE": "simple",
						"APPRISE_WORKER_COUNT":  "1",
						"PORT":                  strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "pushbits",
			Name:        "PushBits",
			Summary:     "Lightweight push notification relay compatible with the Gotify API, forwarding alerts into Matrix rooms.",
			Category:    "notifications",
			Subcategory: "push",
			Website:     "https://github.com/pushbits/server",
			Source:      "https://github.com/pushbits/server",
			Icon:        "bell",
			Version:     "v0.10.7",
			Binaries:    []string{"pushbits"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "PUSHBITS_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "pushbits",
				Arm64:   "https://github.com/pushbits/pushbits/releases/download/v0.10.7/server_0.10.7_linux_arm64.tar.gz",
				Amd64:   "https://github.com/pushbits/pushbits/releases/download/v0.10.7/server_0.10.7_linux_amd64.tar.gz",
				Pattern: "server*",
			},
			Init: pushbitsInit,
			Run:  pushbitsRun,
		},
		Spec{
			ID:          "bark-server",
			Name:        "Bark Server",
			Summary:     "Lightweight self-hosted push notification backend for the iOS Bark app (container runtime required).",
			Category:    "notifications",
			Subcategory: "push",
			Website:     "https://github.com/Finb/bark-server",
			Source:      "https://github.com/Finb/bark-server",
			Icon:        "bell",
			Version:     "v2.4.1",
			Runtime:     "container",
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 15,
			HealthPath:  "/ping",
			EnvKey:      "BARK_SERVER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "bark-server",
			},
			Container: &ContainerSpec{
				Image:         "finab/bark-server:v2.4.1",
				ContainerPort: 8080,
				DataMount:     "/data",
				Cmd:           []string{"bark-server", "-addr", "0.0.0.0:8080", "-data", "/data"},
			},
		},
	)
}

func pushbitsInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
http:
  listenaddress: '127.0.0.1'
  port: %[3]d
database:
  dialect: 'sqlite3'
  connection: %[4]q
admin:
  name: %[5]q
  password: %[6]q
  matrixid: '@admin:example.com'
matrix:
  homeserver: 'https://matrix.example.com'
  username: 'pushbits'
  password: %[6]q
EOF
fi
`, shq(p.DataDir), shq(cfg), port(p), p.DataDir+"/pushbits.db", p.User, p.Password)
}

func pushbitsRun(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf("sed -i 's|^  port: [0-9]*|  port: %d|' %s 2>/dev/null || true; exec pushbits -config %s",
		port(p), shq(cfg), shq(cfg))
}

func listmonkRun(p Params) string {
	// Parse DATABASE_URL (postgres://user:pass@host:port/db) into LISTMONK_db__* env vars.
	return fmt.Sprintf(`set -eu
URL="${DATABASE_URL:?DATABASE_URL is required}"
REST="${URL#*://}"
CREDS="${REST%%@*}"
HOSTDB="${REST#*@}"
DB_USER="${CREDS%%:*}"
DB_PASS="${CREDS#*:}"
HOSTPORT="${HOSTDB%%/*}"
DB_NAME="${HOSTDB#*/}"
DB_NAME="${DB_NAME%%\?*}"
DB_HOST="${HOSTPORT%%:*}"
DB_PORT="${HOSTPORT#*:}"
[ "$DB_PORT" = "$HOSTPORT" ] && DB_PORT=5432
export LISTMONK_app__address=127.0.0.1:%[1]d
export LISTMONK_db__host="$DB_HOST"
export LISTMONK_db__port="$DB_PORT"
export LISTMONK_db__user="$DB_USER"
export LISTMONK_db__password="$DB_PASS"
export LISTMONK_db__database="$DB_NAME"
export LISTMONK_db__ssl_mode=disable
listmonk --install --idempotent --yes || true
exec listmonk`, port(p))
}
