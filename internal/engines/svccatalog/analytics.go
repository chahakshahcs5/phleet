package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "goatcounter",
			Name:        "GoatCounter",
			Summary:     "Privacy-friendly web analytics without cookie banners (Google Analytics / Plausible alternative).",
			Category:    "analytics",
			Subcategory: "web",
			Website:     "https://www.goatcounter.com",
			Source:      "https://github.com/arp242/goatcounter",
			Icon:        "chart",
			Version:     "v2.7.0",
			Binaries:    []string{"goatcounter"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "GOATCOUNTER_URL",
			Artifact: Artifact{
				Mode:  InstallGz,
				Name:  "goatcounter",
				Arm64: "https://github.com/arp242/goatcounter/releases/download/v2.7.0/goatcounter-v2.7.0-linux-arm64.gz",
				Amd64: "https://github.com/arp242/goatcounter/releases/download/v2.7.0/goatcounter-v2.7.0-linux-amd64.gz",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec goatcounter serve -listen 127.0.0.1:%d -tls none -db %s -automigrate",
					port(p), shq("sqlite+"+p.DataDir+"/goatcounter.sqlite3"))
			},
		},
		Spec{
			ID:          "wakapi",
			Name:        "Wakapi",
			Summary:     "Coding-time tracker compatible with WakaTime editor plugins (WakaTime alternative).",
			Category:    "analytics",
			Subcategory: "coding",
			Website:     "https://wakapi.dev",
			Source:      "https://github.com/muety/wakapi",
			Icon:        "chart",
			Version:     "2.20.0",
			Binaries:    []string{"wakapi"},
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 20,
			HealthPath:  "/api/health",
			EnvKey:      "WAKAPI_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "wakapi",
				Arm64:   "https://github.com/muety/wakapi/releases/download/2.20.0/wakapi_linux_arm64.zip",
				Amd64:   "https://github.com/muety/wakapi/releases/download/2.20.0/wakapi_linux_amd64.zip",
				Pattern: "wakapi",
			},
			Init: wakapiInit,
			Run: func(p Params) string {
				return fmt.Sprintf("WAKAPI_LISTEN_IPV4=127.0.0.1 WAKAPI_LISTEN_IPV6=- WAKAPI_PORT=%d WAKAPI_DB_TYPE=sqlite3 WAKAPI_DB_NAME=%s WAKAPI_PASSWORD_SALT=%s exec wakapi -config %s",
					port(p), shq(p.DataDir+"/wakapi.db"), shq(p.Password), shq(p.DataDir+"/config.yml"))
			},
		},
		Spec{
			ID:          "fathom",
			Name:        "Fathom Lite",
			Summary:     "Simple, cookie-free website analytics on SQLite (minimalist Google Analytics / Plausible alternative).",
			Category:    "analytics",
			Subcategory: "web",
			Website:     "https://github.com/usefathom/fathom",
			Source:      "https://github.com/usefathom/fathom",
			Icon:        "chart",
			Version:     "v1.3.1",
			Binaries:    []string{"fathom"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "FATHOM_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "fathom",
				Arm64:   "https://github.com/usefathom/fathom/releases/download/v1.3.1/fathom_1.3.1_linux_arm64.tar.gz",
				Amd64:   "https://github.com/usefathom/fathom/releases/download/v1.3.1/fathom_1.3.1_linux_amd64.tar.gz",
				Pattern: "fathom",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("FATHOM_SERVER_ADDR=127.0.0.1:%d FATHOM_DATABASE_DRIVER=sqlite3 FATHOM_DATABASE_NAME=%s FATHOM_SECRET=%s exec fathom server",
					port(p), shq(p.DataDir+"/fathom.db"), shq(p.Password))
			},
		},
		Spec{
			ID:          "medama",
			Name:        "Medama",
			Summary:     "Privacy-focused, cookie-free website analytics in a tiny single binary with SQLite storage.",
			Category:    "analytics",
			Subcategory: "web",
			Website:     "https://medama.io",
			Source:      "https://github.com/medama-io/medama",
			Icon:        "chart",
			Version:     "v0.6.3",
			Binaries:    []string{"medama"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "MEDAMA_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "medama",
				Arm64:   "https://github.com/medama-io/medama/releases/download/v0.6.3/medama-v0.6.3-linux-arm64.zip",
				Amd64:   "https://github.com/medama-io/medama/releases/download/v0.6.3/medama-v0.6.3-linux-amd64.zip",
				Pattern: "medama*",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec medama start -port %d -appdb %s -analyticsdb %s",
					port(p), shq(p.DataDir+"/data/me_meta.db"), shq(p.DataDir+"/data/me_analytics.db"))
			},
		},
		Spec{
			ID:          "tianji",
			Name:        "Tianji",
			Summary:     "All-in-one website analytics, uptime monitor and status reporter (container runtime required; defaults to SQLite).",
			Category:    "analytics",
			Subcategory: "web",
			Website:     "https://tianji.msgbyte.com",
			Source:      "https://github.com/msgbyte/tianji",
			Icon:        "chart",
			Version:     "2.2.7",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 12345,
			StopTimeout: 30,
			EnvKey:      "TIANJI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "tianji",
			},
			Container: &ContainerSpec{
				Image:         "moonrailgun/tianji:2.2.7",
				ContainerPort: 12345,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"JWT_SECRET": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "shynet",
			Name:        "Shynet",
			Summary:     "Privacy-friendly, cookie-free web analytics that works even without JavaScript (SQLite mode; container runtime required).",
			Category:    "analytics",
			Subcategory: "web",
			Website:     "https://github.com/milesmcc/shynet",
			Source:      "https://github.com/milesmcc/shynet",
			Icon:        "chart",
			Version:     "v0.13.1",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "SHYNET_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "shynet",
			},
			Container: &ContainerSpec{
				Image:         "milesmcc/shynet:v0.13.1",
				ContainerPort: 8080,
				DataMount:     "/var/local/shynet/db",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SQLITE":               "True",
						"DJANGO_SECRET_KEY":    p.Password,
						"ALLOWED_HOSTS":        "127.0.0.1,localhost",
						"CSRF_TRUSTED_ORIGINS": "http://127.0.0.1:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
	)
}

func wakapiInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
env: production
server:
  listen_ipv4: 127.0.0.1
  listen_ipv6: '-'
  port: 3000
db:
  dialect: sqlite3
  name: wakapi.db
security:
  allow_signup: true
EOF
fi
`, shq(p.DataDir), shq(cfg))
}
