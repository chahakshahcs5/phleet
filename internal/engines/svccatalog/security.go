package svccatalog

import (
	"encoding/base64"
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "keeweb",
			Name:        "KeeWeb",
			Summary:     "KeePass-compatible password manager running 100% client-side in your browser (~0 MB phone RAM; opens .kdbx vaults locally).",
			Category:    "security",
			Subcategory: "passwords-2fa",
			Website:     "https://keeweb.info",
			Source:      "https://github.com/keeweb/keeweb",
			Icon:        "lock",
			Version:     "v1.18.7",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "KEEWEB_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "keeweb",
				StaticURL: "https://github.com/keeweb/keeweb/releases/download/v1.18.7/KeeWeb-1.18.7.html.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "vaultwarden",
			Name:        "Vaultwarden",
			Summary:     "Bitwarden-compatible password manager written in Rust (~30 MB RAM; container runtime required: ruri/rurima, udocker, docker or podman).",
			Category:    "security",
			Subcategory: "passwords-2fa",
			Website:     "https://github.com/dani-garcia/vaultwarden",
			Source:      "https://github.com/dani-garcia/vaultwarden",
			Icon:        "lock",
			Version:     "1.38.0",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 8000,
			StopTimeout: 25,
			HealthPath:  "/alive",
			EnvKey:      "VAULTWARDEN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "vaultwarden",
			},
			Container: &ContainerSpec{
				Image:         "vaultwarden/server:1.38.0",
				ContainerPort: 8000,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"ROCKET_ADDRESS": "127.0.0.1",
						"ROCKET_PORT":    strconv.Itoa(port(p)),
						"DATA_FOLDER":    "/data",
						"ADMIN_TOKEN":    p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "pocket-id",
			Name:        "Pocket ID",
			Summary:     "Simple, passkey-only OpenID Connect (OIDC) provider for single sign-on across self-hosted apps.",
			Category:    "security",
			Subcategory: "sso-auth",
			Website:     "https://pocket-id.org",
			Source:      "https://github.com/pocket-id/pocket-id",
			Icon:        "lock",
			Version:     "v3.5.0",
			Binaries:    []string{"pocket-id"},
			MinRAMMB:    32,
			DefaultPort: 1411,
			StopTimeout: 20,
			HealthPath:  "/healthz",
			EnvKey:      "POCKET_ID_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "pocket-id",
				Arm64: "https://github.com/pocket-id/pocket-id/releases/download/v3.5.0/pocket-id_linux_arm64",
				Amd64: "https://github.com/pocket-id/pocket-id/releases/download/v3.5.0/pocket-id_linux_amd64",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("HOST=127.0.0.1 PORT=%d APP_URL=http://localhost:%d TRUST_PROXY=true DB_CONNECTION_STRING=%s ENCRYPTION_KEY=%s exec pocket-id",
					port(p), port(p), shq(p.DataDir+"/data"), shq(p.Password))
			},
		},
		Spec{
			ID:          "tinyauth",
			Name:        "Tinyauth",
			Summary:     "Lightweight login and forward-auth proxy for protecting self-hosted apps with users or OAuth.",
			Category:    "security",
			Subcategory: "sso-auth",
			Website:     "https://tinyauth.app",
			Source:      "https://github.com/steveiliop56/tinyauth",
			Icon:        "lock",
			Version:     "v5.2.0",
			Binaries:    []string{"tinyauth"},
			MinRAMMB:    24,
			DefaultPort: 3000,
			StopTimeout: 15,
			EnvKey:      "TINYAUTH_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "tinyauth",
				Arm64: "https://github.com/steveiliop56/tinyauth/releases/download/v5.2.0/tinyauth-arm64",
				Amd64: "https://github.com/steveiliop56/tinyauth/releases/download/v5.2.0/tinyauth-amd64",
			},
			Init: tinyauthInit,
			Run: func(p Params) string {
				return fmt.Sprintf("TINYAUTH_SERVER_ADDRESS=127.0.0.1 TINYAUTH_SERVER_PORT=%d TINYAUTH_APPURL=http://auth.example.com:%d TINYAUTH_DATABASE_PATH=%s TINYAUTH_AUTH_USERSFILE=%s exec tinyauth",
					port(p), port(p), shq(p.DataDir+"/tinyauth.db"), shq(p.DataDir+"/users.txt"))
			},
		},
		Spec{
			ID:          "2fauth",
			Name:        "2FAuth",
			Summary:     "Web app to manage and generate TOTP/HOTP two-factor authentication codes (Authy alternative; container runtime required).",
			Category:    "security",
			Subcategory: "passwords-2fa",
			Website:     "https://docs.2fauth.app",
			Source:      "https://github.com/Bubka/2FAuth",
			Icon:        "lock",
			Version:     "10.0.0",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 8000,
			StopTimeout: 25,
			EnvKey:      "TWOFAUTH_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "2fauth",
			},
			Container: &ContainerSpec{
				Image:         "2fauth/2fauth:10.0.0",
				ContainerPort: 8000,
				DataMount:     "/2fauth",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"APP_URL": "http://127.0.0.1:" + strconv.Itoa(port(p)),
						"APP_KEY": laravelKey(p.Password),
					}
				},
			},
		},
		Spec{
			ID:          "authelia",
			Name:        "Authelia",
			Summary:     "Full-featured single sign-on (SSO) and two-factor authentication portal for reverse proxies on SQLite.",
			Category:    "security",
			Subcategory: "sso-auth",
			Website:     "https://www.authelia.com",
			Source:      "https://github.com/authelia/authelia",
			Icon:        "lock",
			Version:     "v4.39.28",
			Binaries:    []string{"authelia"},
			MinRAMMB:    48,
			DefaultPort: 9091,
			StopTimeout: 20,
			HealthPath:  "/api/health",
			EnvKey:      "AUTHELIA_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "authelia",
				Arm64:   "https://github.com/authelia/authelia/releases/download/v4.39.28/authelia-v4.39.28-linux-arm64.tar.gz",
				Amd64:   "https://github.com/authelia/authelia/releases/download/v4.39.28/authelia-v4.39.28-linux-amd64.tar.gz",
				Pattern: "authelia",
			},
			Init: autheliaInit,
			Run:  autheliaRun,
		},
		Spec{
			ID:          "lldap",
			Name:        "LLDAP",
			Summary:     "Lightweight LDAP directory server with a clean web UI and SQLite storage (container runtime required).",
			Category:    "security",
			Subcategory: "sso-auth",
			Website:     "https://github.com/lldap/lldap",
			Source:      "https://github.com/lldap/lldap",
			Icon:        "lock",
			Version:     "v0.6.4",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 17170,
			StopTimeout: 20,
			EnvKey:      "LLDAP_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "lldap",
			},
			Container: &ContainerSpec{
				Image:         "lldap/lldap:v0.6.4",
				ContainerPort: 17170,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"LLDAP_JWT_SECRET":     p.Password + "-lldap-jwt-0123456789",
						"LLDAP_LDAP_USER_PASS": p.Password,
						"LLDAP_LDAP_BASE_DN":   "dc=example,dc=com",
						"LLDAP_HTTP_PORT":      strconv.Itoa(port(p)),
						"LLDAP_HTTP_HOST":      "127.0.0.1",
					}
				},
			},
		},
		Spec{
			ID:          "pwpush",
			Name:        "Password Pusher",
			Summary:     "Open-source app to securely share passwords, text and files via expiring one-time links (container runtime required).",
			Category:    "security",
			Subcategory: "passwords-2fa",
			Website:     "https://pwpush.com",
			Source:      "https://github.com/pglombardo/PasswordPusher",
			Icon:        "lock",
			Version:     "2.20.5",
			Runtime:     "container",
			MinRAMMB:    160,
			DefaultPort: 5100,
			StopTimeout: 30,
			EnvKey:      "PWPUSH_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pwpush",
			},
			Container: &ContainerSpec{
				Image:         "pglombardo/pwpush:2.20.5",
				ContainerPort: 5100,
				DataMount:     "/opt/PasswordPusher/storage",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "cerbos",
			Name:        "Cerbos",
			Summary:     "Stateless fine-grained authorization policy decision point (PDP) with YAML policies (container runtime required).",
			Category:    "security",
			Subcategory: "sso-auth",
			Website:     "https://cerbos.dev",
			Source:      "https://github.com/cerbos/cerbos",
			Icon:        "lock",
			Version:     "0.58.0",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 3592,
			StopTimeout: 20,
			EnvKey:      "CERBOS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "cerbos",
			},
			Container: &ContainerSpec{
				Image:         "cerbos/cerbos:0.58.0",
				ContainerPort: 3592,
				DataMount:     "/policies",
				Cmd:           []string{"server", "--set=storage.disk.directory=/policies"},
			},
		},
	)
}

func autheliaInit(p Params) string {
	cfg := p.DataDir + "/configuration.yml"
	users := p.DataDir + "/users_database.yml"
	secret := p.Password + "-authelia-secret-0123456789abcdef"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -s %[2]s ]; then
  HASH="$(authelia crypto hash generate argon2 --password %[8]s --no-confirm 2>/dev/null | sed -n 's/^Digest: //p' | head -n 1)"
  cat > %[2]s <<EOF
users:
  %[9]s:
    displayname: %[9]s
    password: "$HASH"
    email: %[9]s@example.com
    groups:
      - admins
EOF
fi
if [ ! -f %[3]s ]; then
  cat > %[3]s <<EOF
server:
  address: 'tcp://127.0.0.1:%[4]d/'
log:
  level: info
identity_validation:
  reset_password:
    jwt_secret: %[5]q
authentication_backend:
  file:
    path: %[2]s
access_control:
  default_policy: one_factor
session:
  secret: %[5]q
  cookies:
    - name: authelia_session
      domain: example.com
      authelia_url: https://auth.example.com
storage:
  encryption_key: %[5]q
  local:
    path: %[6]q
notifier:
  filesystem:
    filename: %[7]q
EOF
fi
`, shq(p.DataDir), shq(users), shq(cfg), port(p), secret, p.DataDir+"/db.sqlite3", p.DataDir+"/notification.txt", shq(p.Password), p.User)
}

func autheliaRun(p Params) string {
	cfg := p.DataDir + "/configuration.yml"
	return fmt.Sprintf("sed -i 's|tcp://127.0.0.1:[0-9]*/|tcp://127.0.0.1:%d/|' %s 2>/dev/null || true; exec authelia --config %s",
		port(p), shq(cfg), shq(cfg))
}

func tinyauthInit(p Params) string {
	users := p.DataDir + "/users.txt"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -s %[2]s ]; then
  HASH="$(tinyauth user create --username %[3]s --password %[4]s 2>&1 | sed -E 's/\x1B\[[0-9;]*[mK]//g' | sed -n 's/.*--auth.users=//p' | head -n 1)"
  if [ -n "$HASH" ]; then printf '%%s\n' "$HASH" > %[2]s; fi
fi
`, shq(p.DataDir), shq(users), shq(p.User), shq(p.Password))
}

func laravelKey(secret string) string {
	raw := make([]byte, 32)
	copy(raw, secret)
	return "base64:" + base64.StdEncoding.EncodeToString(raw)
}
