package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "glance",
			Name:        "Glance",
			Summary:     "Fast, YAML-configured personal dashboard with RSS, bookmarks, weather and widgets (Start.me / Homepage alternative).",
			Category:    "dashboards",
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
	)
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
