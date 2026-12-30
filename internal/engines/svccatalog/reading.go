package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "miniflux",
			Name:        "Miniflux",
			Summary:     "Minimalist RSS reader. Needs a PostgreSQL addon; paste its DATABASE_URL when installing.",
			Category:    "reading",
			Subcategory: "rss",
			Website:     "https://miniflux.app",
			Source:      "https://github.com/miniflux/v2",
			Icon:        "rss",
			Version:     "2.3.5",
			Binaries:    []string{"miniflux"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			NoBackup:    true,
			Requires:    []string{"postgres"},
			HealthPath:  "/healthz",
			EnvKey:      "MINIFLUX_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "miniflux",
				Arm64: "https://github.com/miniflux/v2/releases/download/2.3.5/miniflux-linux-arm64",
				Amd64: "https://github.com/miniflux/v2/releases/download/2.3.5/miniflux-linux-amd64",
			},
			Run: func(p Params) string {
				// DATABASE_URL comes from the service environment supplied at install time.
				return fmt.Sprintf("LISTEN_ADDR=127.0.0.1:%d BASE_URL=http://127.0.0.1:%d RUN_MIGRATIONS=1 CREATE_ADMIN=1 ADMIN_USERNAME=%s ADMIN_PASSWORD=%s exec miniflux",
					port(p), port(p), shq(p.User), shq(p.Password))
			},
		},
		Spec{
			ID:          "readeck",
			Name:        "Readeck",
			Summary:     "Read-it-later and bookmark manager (Pocket / Instapaper alternative) with clean article archives and EPUB export.",
			Category:    "reading",
			Subcategory: "bookmarks",
			Website:     "https://readeck.org",
			Source:      "https://codeberg.org/readeck/readeck",
			Icon:        "bookmark",
			Version:     "0.23.6",
			Binaries:    []string{"readeck"},
			MinRAMMB:    32,
			DefaultPort: 8000,
			StopTimeout: 20,
			EnvKey:      "READECK_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "readeck",
				Arm64: "https://codeberg.org/readeck/readeck/releases/download/0.23.6/readeck-0.23.6-linux-arm64",
				Amd64: "https://codeberg.org/readeck/readeck/releases/download/0.23.6/readeck-0.23.6-linux-amd64",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("READECK_SERVER_HOST=127.0.0.1 READECK_SERVER_PORT=%d READECK_DATA_DIRECTORY=%s exec readeck serve",
					port(p), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "shiori",
			Name:        "Shiori",
			Summary:     "Simple bookmark manager with offline page archival and tagging (Raindrop.io / Pinboard alternative).",
			Category:    "reading",
			Subcategory: "bookmarks",
			Website:     "https://github.com/go-shiori/shiori",
			Source:      "https://github.com/go-shiori/shiori",
			Icon:        "bookmark",
			Version:     "v1.8.0",
			Binaries:    []string{"shiori"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "SHIORI_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "shiori",
				Arm64:   "https://github.com/go-shiori/shiori/releases/download/v1.8.0/shiori_Linux_aarch64_1.8.0.tar.gz",
				Amd64:   "https://github.com/go-shiori/shiori/releases/download/v1.8.0/shiori_Linux_x86_64_1.8.0.tar.gz",
				Pattern: "shiori",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("SHIORI_DIR=%s exec shiori server --address 127.0.0.1 --port %d",
					shq(p.DataDir+"/data"), port(p))
			},
		},
		Spec{
			ID:          "yarr",
			Name:        "Yarr",
			Summary:     "Minimal web-based RSS reader on SQLite with no external database required (Feedly alternative).",
			Category:    "reading",
			Subcategory: "rss",
			Website:     "https://github.com/nkanaev/yarr",
			Source:      "https://github.com/nkanaev/yarr",
			Icon:        "rss",
			Version:     "v3.0",
			Binaries:    []string{"yarr"},
			MinRAMMB:    24,
			DefaultPort: 7070,
			StopTimeout: 15,
			EnvKey:      "YARR_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "yarr",
				Arm64:   "https://github.com/nkanaev/yarr/releases/download/v3.0/yarr_linux_arm64.zip",
				Amd64:   "https://github.com/nkanaev/yarr/releases/download/v3.0/yarr_linux_amd64.zip",
				Pattern: "yarr",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec yarr -addr 127.0.0.1:%d -db %s",
					port(p), shq(p.DataDir+"/yarr.db"))
			},
		},
		Spec{
			ID:          "kavita",
			Name:        "Kavita",
			Summary:     "Fast self-hosted manga, comic, PDF and ebook reader server (container runtime required).",
			Category:    "reading",
			Subcategory: "books-comics",
			Website:     "https://www.kavitareader.com",
			Source:      "https://github.com/Kareadita/Kavita",
			Icon:        "book",
			Version:     "0.9.2",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 5000,
			StopTimeout: 30,
			EnvKey:      "KAVITA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "kavita",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/kavita:0.9.2",
				ContainerPort: 5000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"TZ": "UTC",
					}
				},
			},
		},
		Spec{
			ID:          "calibreweb",
			Name:        "Calibre-Web",
			Summary:     "Clean web interface for browsing, reading and downloading ebooks (container runtime required).",
			Category:    "reading",
			Subcategory: "books-comics",
			Website:     "https://github.com/janeczku/calibre-web",
			Source:      "https://github.com/janeczku/calibre-web",
			Icon:        "book",
			Version:     "0.6.28",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8083,
			StopTimeout: 25,
			EnvKey:      "CALIBREWEB_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "calibreweb",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/calibre-web:0.6.28",
				ContainerPort: 8083,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"TZ": "UTC",
					}
				},
			},
		},
		Spec{
			ID:          "freshrss",
			Name:        "FreshRSS",
			Summary:     "Feature-rich self-hosted RSS and Atom feed aggregator (container runtime required).",
			Category:    "reading",
			Subcategory: "rss",
			Website:     "https://freshrss.org",
			Source:      "https://github.com/FreshRSS/FreshRSS",
			Icon:        "rss",
			Version:     "1.31.1",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 80,
			StopTimeout: 25,
			EnvKey:      "FRESHRSS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "freshrss",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/freshrss:1.31.1",
				ContainerPort: 80,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"TZ": "UTC",
					}
				},
			},
		},
		Spec{
			ID:          "linkding",
			Name:        "Linkding",
			Summary:     "Minimal, fast bookmark manager with tags, full-text search and page snapshots (container runtime required).",
			Category:    "reading",
			Subcategory: "bookmarks",
			Website:     "https://linkding.link",
			Source:      "https://github.com/sissbruecker/linkding",
			Icon:        "bookmark",
			Version:     "1.47.0-plus-alpine",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 9090,
			StopTimeout: 20,
			EnvKey:      "LINKDING_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "linkding",
			},
			Container: &ContainerSpec{
				Image:         "sissbruecker/linkding:1.47.0-plus-alpine",
				ContainerPort: 9090,
				DataMount:     "/etc/linkding/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"LD_SERVER_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "komga",
			Name:        "Komga",
			Summary:     "Comics, manga, magazines and eBooks media server with web reader and OPDS support (container runtime required).",
			Category:    "reading",
			Subcategory: "books-comics",
			Website:     "https://komga.org",
			Source:      "https://github.com/gotson/komga",
			Icon:        "bookmark",
			Version:     "1.30.3",
			Runtime:     "container",
			MinRAMMB:    256,
			DefaultPort: 25600,
			StopTimeout: 30,
			EnvKey:      "KOMGA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "komga",
			},
			Container: &ContainerSpec{
				Image:         "gotson/komga:1.30.3",
				ContainerPort: 25600,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SERVER_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "wallabag",
			Name:        "Wallabag",
			Summary:     "Self-hosted read-it-later app that saves and cleans web articles for offline reading (Pocket alternative; container runtime required).",
			Category:    "reading",
			Subcategory: "bookmarks",
			Website:     "https://wallabag.org",
			Source:      "https://github.com/wallabag/wallabag",
			Icon:        "bookmark",
			Version:     "2.6.19",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 80,
			StopTimeout: 25,
			EnvKey:      "WALLABAG_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "wallabag",
			},
			Container: &ContainerSpec{
				Image:         "wallabag/wallabag:2.6.19",
				ContainerPort: 80,
				DataMount:     "/var/www/wallabag/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SYMFONY__ENV__DOMAIN_NAME": "http://127.0.0.1:" + strconv.Itoa(port(p)),
						"SYMFONY__ENV__SECRET":      p.Password,
					}
				},
			},
		},
	)
}
