package svccatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "glance",
			Name:        "Glance",
			Summary:     "Fast, YAML-configured personal dashboard with RSS, bookmarks, weather and widgets (Start.me / Homepage alternative).",
			Category:    "dashboards",
			Subcategory: "app-hubs",
			Website:     "https://github.com/glanceapp/glance",
			Source:      "https://github.com/glanceapp/glance",
			Icon:        "layout",
			Version:     "v0.8.9",
			Binaries:    []string{"glance"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "GLANCE_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "glance",
				Arm64:   "https://github.com/glanceapp/glance/releases/download/v0.8.9/glance-linux-arm64.tar.gz",
				Amd64:   "https://github.com/glanceapp/glance/releases/download/v0.8.9/glance-linux-amd64.tar.gz",
				Pattern: "glance",
			},
			Init: glanceInit,
			Run: func(p Params) string {
				return fmt.Sprintf("PORT=%d exec glance --config %s", port(p), shq(p.DataDir+"/glance.yml"))
			},
		},
		Spec{
			ID:          "homer",
			Name:        "Homer",
			Summary:     "Minimalist, static YAML-configured startpage dashboard running 100% client-side (~0 MB phone RAM).",
			Category:    "dashboards",
			Subcategory: "startpages",
			Website:     "https://github.com/bastienwirtz/homer",
			Source:      "https://github.com/bastienwirtz/homer",
			Icon:        "layout",
			Version:     "v26.12.3",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "HOMER_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "homer",
				StaticURL: "https://github.com/bastienwirtz/homer/releases/download/v26.12.3/homer.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "homepage",
			Name:        "Homepage",
			Summary:     "Modern, highly customizable application dashboard with 100+ service widgets (container runtime required).",
			Category:    "dashboards",
			Subcategory: "app-hubs",
			Website:     "https://gethomepage.dev",
			Source:      "https://github.com/gethomepage/homepage",
			Icon:        "layout",
			Version:     "v2.11.0",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 3000,
			StopTimeout: 25,
			EnvKey:      "HOMEPAGE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "homepage",
			},
			Container: &ContainerSpec{
				Image:         "ghcr.io/gethomepage/homepage:v2.11.0",
				ContainerPort: 3000,
				DataMount:     "/app/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"HOSTNAME":               "127.0.0.1",
						"PORT":                   strconv.Itoa(port(p)),
						"HOMEPAGE_ALLOWED_HOSTS": "localhost,127.0.0.1,127.0.0.1:" + strconv.Itoa(port(p)) + ",localhost:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "heimdall",
			Name:        "Heimdall",
			Summary:     "Simple, polished application dashboard and launcher with enhanced service widgets (container runtime required).",
			Category:    "dashboards",
			Subcategory: "app-hubs",
			Website:     "https://heimdall.site",
			Source:      "https://github.com/linuxserver/Heimdall",
			Icon:        "layout",
			Version:     "2.8.9",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 80,
			StopTimeout: 20,
			EnvKey:      "HEIMDALL_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "heimdall",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/heimdall:2.8.9",
				ContainerPort: 80,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "dashy",
			Name:        "Dashy",
			Summary:     "Feature-rich self-hosted dashboard with status checks, widgets, themes and YAML editor (container runtime required).",
			Category:    "dashboards",
			Subcategory: "app-hubs",
			Website:     "https://dashy.to",
			Source:      "https://github.com/Lissy93/dashy",
			Icon:        "layout",
			Version:     "4.10.10",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "DASHY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "dashy",
			},
			Container: &ContainerSpec{
				Image:         "lissy93/dashy:4.10.10",
				ContainerPort: 8080,
				DataMount:     "/app/user-data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
						"HOST": "127.0.0.1",
					}
				},
			},
		},
		Spec{
			ID:          "flame",
			Name:        "Flame",
			Summary:     "Clean, minimalist startpage and bookmark dashboard with built-in web editor and SQLite (container runtime required).",
			Category:    "dashboards",
			Subcategory: "startpages",
			Website:     "https://github.com/pawelmalak/flame",
			Source:      "https://github.com/pawelmalak/flame",
			Icon:        "layout",
			Version:     "2.4.0",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 5005,
			StopTimeout: 20,
			EnvKey:      "FLAME_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "flame",
			},
			Container: &ContainerSpec{
				Image:         "pawelmalak/flame:2.4.0",
				ContainerPort: 5005,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PASSWORD": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "homarr",
			Name:        "Homarr",
			Summary:     "Sleek, drag-and-drop self-hosted dashboard with integrations, auth and live widgets (container runtime required).",
			Category:    "dashboards",
			Subcategory: "app-hubs",
			Website:     "https://homarr.dev",
			Source:      "https://github.com/homarr-labs/homarr",
			Icon:        "layout",
			Version:     "v2.17.1",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 7575,
			StopTimeout: 30,
			EnvKey:      "HOMARR_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "homarr",
			},
			Container: &ContainerSpec{
				Image:         "ghcr.io/homarr-labs/homarr:v2.17.1",
				ContainerPort: 7575,
				DataMount:     "/appdata",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SECRET_ENCRYPTION_KEY": hex64(p.Password),
						"PORT":                  strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "mafl",
			Name:        "Mafl",
			Summary:     "Minimalistic, flexible YAML-configured homepage dashboard with built-in icons and status checks (container runtime required).",
			Category:    "dashboards",
			Subcategory: "startpages",
			Website:     "https://mafl.hywax.space",
			Source:      "https://github.com/hywax/mafl",
			Icon:        "layout",
			Version:     "v0.15.4",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "MAFL_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "mafl",
			},
			Container: &ContainerSpec{
				Image:         "hywax/mafl:v0.15.4",
				ContainerPort: 3000,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "fenrus",
			Name:        "Fenrus",
			Summary:     "Personal home page and dashboard with groups, smart apps, search and custom themes (container runtime required).",
			Category:    "dashboards",
			Subcategory: "startpages",
			Website:     "https://github.com/revenz/Fenrus",
			Source:      "https://github.com/revenz/Fenrus",
			Icon:        "layout",
			Version:     "26.10",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "FENRUS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "fenrus",
			},
			Container: &ContainerSpec{
				Image:         "revenz/fenrus:26.10",
				ContainerPort: 3000,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "sun-panel",
			Name:        "Sun-Panel",
			Summary:     "Ultra-lightweight server and NAS navigation dashboard with built-in icons and multi-user support (container runtime required).",
			Category:    "dashboards",
			Subcategory: "startpages",
			Website:     "https://doc.sun-panel.top",
			Source:      "https://github.com/hslr-s/sun-panel",
			Icon:        "layout",
			Version:     "2.0.2",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 3002,
			StopTimeout: 20,
			EnvKey:      "SUN_PANEL_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "sun-panel",
			},
			Container: &ContainerSpec{
				Image:         "hslr/sun-panel:2.0.2",
				ContainerPort: 3002,
				DataMount:     "/app/conf",
			},
		},
	)
}

func hex64(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func glanceInit(p Params) string {
	cfg := p.DataDir + "/glance.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
server:
  host: 127.0.0.1
  port: ${PORT}

pages:
  - name: Home
    columns:
      - size: small
        widgets:
          - type: clock
            hour-format: 24h
          - type: calendar
      - size: full
        widgets:
          - type: rss
            limit: 10
            feeds:
              - url: https://news.ycombinator.com/rss
                title: Hacker News
      - size: small
        widgets:
          - type: bookmarks
            groups:
              - title: Links
                links:
                  - title: phleet
                    url: https://github.com
EOF
fi
`, shq(p.DataDir), shq(cfg))
}
