package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "gotify",
			Name:        "Gotify",
			Summary:     "Self-hosted push notification server with a web UI and a simple HTTP API.",
			Category:    "notifications",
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
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec gotify server --listen-addr 127.0.0.1 --port %d --data-dir %s", port(p), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "listmonk",
			Name:        "Listmonk",
			Summary:     "Self-hosted newsletter and mailing list manager (Mailchimp alternative). Needs a PostgreSQL addon; paste its DATABASE_URL when installing.",
			Category:    "notifications",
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
	)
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
