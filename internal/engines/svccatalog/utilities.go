package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "microbin",
			Name:        "MicroBin",
			Summary:     "Tiny pastebin and file-sharing service with expiring pastes and QR codes.",
			Category:    "utilities",
			Subcategory: "pastebin",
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
			Subcategory: "misc",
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
			Subcategory: "comments",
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
			Subcategory: "comments",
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
		Spec{
			ID:          "chhoto-url",
			Name:        "Chhoto URL",
			Summary:     "Tiny, fast self-hosted URL shortener with analytics and SQLite storage (Bitly alternative; container runtime required).",
			Category:    "utilities",
			Subcategory: "url-shorteners",
			Website:     "https://github.com/SinTan1729/chhoto-url",
			Source:      "https://github.com/SinTan1729/chhoto-url",
			Icon:        "clipboard",
			Version:     "7.11.17-alpine",
			Runtime:     "container",
			MinRAMMB:    24,
			DefaultPort: 4567,
			StopTimeout: 15,
			EnvKey:      "CHHOTO_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "chhoto-url",
			},
			Container: &ContainerSpec{
				Image:         "sintan1729/chhoto-url:7.11.17-alpine",
				ContainerPort: 4567,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"CHHOTO_PASSWORD":            p.Password,
						"CHHOTO_DB_URL":              "/data/urls.sqlite",
						"CHHOTO_SQLITE_USE_WAL_MODE": "True",
						"CHHOTO_SITE_URL":            "http://127.0.0.1:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "searxng",
			Name:        "SearXNG",
			Summary:     "Privacy-respecting metasearch engine aggregating 70+ search services without tracking (container runtime required).",
			Category:    "utilities",
			Subcategory: "search",
			Website:     "https://docs.searxng.org",
			Source:      "https://github.com/searxng/searxng",
			Icon:        "clipboard",
			Version:     "2026.12.26-34c191342",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "SEARXNG_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "searxng",
			},
			Container: &ContainerSpec{
				Image:         "searxng/searxng:2026.12.26-34c191342",
				ContainerPort: 8080,
				DataMount:     "/etc/searxng",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SEARXNG_SECRET":   p.Password,
						"SEARXNG_BASE_URL": "http://127.0.0.1:" + strconv.Itoa(port(p)) + "/",
					}
				},
			},
		},
		Spec{
			ID:          "privatebin",
			Name:        "PrivateBin",
			Summary:     "Zero-knowledge encrypted pastebin where the server never sees your plaintext (container runtime required).",
			Category:    "utilities",
			Subcategory: "pastebin",
			Website:     "https://privatebin.info",
			Source:      "https://github.com/PrivateBin/PrivateBin",
			Icon:        "clipboard",
			Version:     "2.1.1",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "PRIVATEBIN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "privatebin",
			},
			Container: &ContainerSpec{
				Image:         "privatebin/nginx-fpm-alpine:2.1.1",
				ContainerPort: 8080,
				DataMount:     "/srv/data",
			},
		},
		Spec{
			ID:          "wastebin",
			Name:        "wastebin",
			Summary:     "Fast, minimalist Rust pastebin with syntax highlighting, burn-after-read and SQLite (container runtime required).",
			Category:    "utilities",
			Subcategory: "pastebin",
			Website:     "https://github.com/matze/wastebin",
			Source:      "https://github.com/matze/wastebin",
			Icon:        "clipboard",
			Version:     "3.9.0",
			Runtime:     "container",
			MinRAMMB:    16,
			DefaultPort: 8088,
			StopTimeout: 15,
			EnvKey:      "WASTEBIN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "wastebin",
			},
			Container: &ContainerSpec{
				Image:         "quxfoo/wastebin:3.9.0",
				ContainerPort: 8088,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"WASTEBIN_DATABASE_PATH": "/data/state.db",
						"WASTEBIN_ADDRESS_PORT":  "127.0.0.1:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "whoogle",
			Name:        "Whoogle Search",
			Summary:     "Self-hosted, ad-free and tracker-free Google search proxy with a clean interface (container runtime required).",
			Category:    "utilities",
			Subcategory: "search",
			Website:     "https://github.com/benbusby/whoogle-search",
			Source:      "https://github.com/benbusby/whoogle-search",
			Icon:        "clipboard",
			Version:     "1.2.4",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 5000,
			StopTimeout: 20,
			EnvKey:      "WHOOGLE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "whoogle",
			},
			Container: &ContainerSpec{
				Image:         "benbusby/whoogle-search:1.2.4",
				ContainerPort: 5000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"EXPOSE_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "kutt",
			Name:        "Kutt",
			Summary:     "Modern self-hosted URL shortener with link stats, custom domains and SQLite support (container runtime required).",
			Category:    "utilities",
			Subcategory: "url-shorteners",
			Website:     "https://kutt.it",
			Source:      "https://github.com/thedevs-network/kutt",
			Icon:        "clipboard",
			Version:     "v3.2.7",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 3000,
			StopTimeout: 25,
			EnvKey:      "KUTT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "kutt",
			},
			Container: &ContainerSpec{
				Image:         "kutt/kutt:v3.2.7",
				ContainerPort: 3000,
				DataMount:     "/var/lib/kutt",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT":        strconv.Itoa(port(p)),
						"JWT_SECRET":  p.Password,
						"DB_CLIENT":   "better-sqlite3",
						"DB_FILENAME": "/var/lib/kutt/data.sqlite",
						"SITE_NAME":   "phleet links",
					}
				},
			},
		},
		Spec{
			ID:          "libretranslate",
			Name:        "LibreTranslate",
			Summary:     "Self-hosted offline machine translation web UI and REST API powered by Argos Translate (container runtime required).",
			Category:    "utilities",
			Subcategory: "misc",
			Website:     "https://libretranslate.com",
			Source:      "https://github.com/LibreTranslate/LibreTranslate",
			Icon:        "clipboard",
			Version:     "v1.11.0",
			Runtime:     "container",
			MinRAMMB:    512,
			DefaultPort: 5000,
			StopTimeout: 30,
			EnvKey:      "LIBRETRANSLATE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "libretranslate",
			},
			Container: &ContainerSpec{
				Image:         "libretranslate/libretranslate:v1.11.0",
				ContainerPort: 5000,
				DataMount:     "/home/libretranslate/.local",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"LT_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "yacy",
			Name:        "YaCy",
			Summary:     "Decentralized peer-to-peer web search engine and personal web crawler (container runtime required).",
			Category:    "utilities",
			Subcategory: "search",
			Website:     "https://yacy.net",
			Source:      "https://github.com/yacy/yacy_search_server",
			Icon:        "clipboard",
			Version:     "1.93",
			Runtime:     "container",
			MinRAMMB:    384,
			DefaultPort: 8090,
			StopTimeout: 30,
			EnvKey:      "YACY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "yacy",
			},
			Container: &ContainerSpec{
				Image:         "yacy/yacy_search_server:1.93",
				ContainerPort: 8090,
				DataMount:     "/opt/yacy_search_server/DATA",
			},
		},
		Spec{
			ID:          "snappymail",
			Name:        "SnappyMail",
			Summary:     "Fast, lightweight, modern webmail client supporting IMAP and SMTP accounts (container runtime required).",
			Category:    "utilities",
			Subcategory: "misc",
			Website:     "https://snappymail.eu",
			Source:      "https://github.com/the-djmaze/snappymail",
			Icon:        "clipboard",
			Version:     "v3.3.3.1",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8888,
			StopTimeout: 20,
			EnvKey:      "SNAPPYMAIL_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "snappymail",
			},
			Container: &ContainerSpec{
				Image:         "djmaze/snappymail:v3.3.3.1",
				ContainerPort: 8888,
				DataMount:     "/var/lib/snappymail",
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
