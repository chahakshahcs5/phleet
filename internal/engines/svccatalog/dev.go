package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "sqliteviewer",
			Name:        "SQLite Viewer",
			Summary:     "Inspect, filter and query SQLite database files (.db/.sqlite) 100% client-side in your browser (~0 MB phone RAM).",
			Category:    "dev",
			Subcategory: "databases",
			Website:     "https://inloop.github.io/sqlite-viewer/",
			Source:      "https://github.com/inloop/sqlite-viewer",
			Icon:        "database",
			Version:     "gh-pages",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "SQLITEVIEWER_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "sqliteviewer",
				StaticURL: "https://codeload.github.com/inloop/sqlite-viewer/tar.gz/refs/heads/gh-pages",
			},
		},
		Spec{
			ID:          "mailpit",
			Name:        "Mailpit",
			Summary:     "SMTP catch-all email testing server with web UI and API (Mailtrap alternative; one per phone, SMTP on 127.0.0.1:1025).",
			Category:    "dev",
			Subcategory: "mail",
			Website:     "https://mailpit.axllent.org",
			Source:      "https://github.com/axllent/mailpit",
			Icon:        "mail",
			Version:     "v1.35.1",
			Binaries:    []string{"mailpit"},
			MinRAMMB:    32,
			DefaultPort: 8025,
			StopTimeout: 20,
			HealthPath:  "/api/v1/info",
			EnvKey:      "MAILPIT_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "mailpit",
				Arm64:   "https://github.com/axllent/mailpit/releases/download/v1.35.1/mailpit-linux-arm64.tar.gz",
				Amd64:   "https://github.com/axllent/mailpit/releases/download/v1.35.1/mailpit-linux-amd64.tar.gz",
				Pattern: "mailpit",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("MP_DATABASE=%s MP_SMTP_BIND_ADDR=127.0.0.1:1025 MP_UI_BIND_ADDR=127.0.0.1:%d exec mailpit",
					shq(p.DataDir+"/mailpit.db"), port(p))
			},
		},
		Spec{
			ID:          "opengist",
			Name:        "Opengist",
			Summary:     "Self-hosted code snippet and gist manager powered by Git and SQLite (GitHub Gist alternative).",
			Category:    "dev",
			Subcategory: "git",
			Website:     "https://opengist.io",
			Source:      "https://github.com/thomiceli/opengist",
			Icon:        "code",
			Version:     "v1.16.0",
			Binaries:    []string{"opengist"},
			MinRAMMB:    48,
			DefaultPort: 6157,
			StopTimeout: 20,
			EnvKey:      "OPENGIST_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "opengist",
				Arm64:   "https://github.com/thomiceli/opengist/releases/download/v1.16.0/opengist1.16.0-linux-arm64.tar.gz",
				Amd64:   "https://github.com/thomiceli/opengist/releases/download/v1.16.0/opengist1.16.0-linux-amd64.tar.gz",
				Pattern: "opengist",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("OG_OPENGIST_HOME=%s OG_HTTP_HOST=127.0.0.1 OG_HTTP_PORT=%d OG_DB_URI=opengist.db OG_SSH_GIT_ENABLED=false exec opengist",
					shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "softserve",
			Name:        "Soft Serve",
			Summary:     "Minimal self-hosted Git server over HTTP (SSH/git-daemon disabled by default to stay on the allocated loopback port).",
			Category:    "dev",
			Subcategory: "git",
			Website:     "https://github.com/charmbracelet/soft-serve",
			Source:      "https://github.com/charmbracelet/soft-serve",
			Icon:        "code",
			Version:     "v0.12.4",
			Binaries:    []string{"soft"},
			MinRAMMB:    32,
			DefaultPort: 23232,
			StopTimeout: 20,
			EnvKey:      "SOFTSERVE_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "soft",
				Arm64:   "https://github.com/charmbracelet/soft-serve/releases/download/v0.12.4/soft-serve_0.12.4_Linux_arm64.tar.gz",
				Amd64:   "https://github.com/charmbracelet/soft-serve/releases/download/v0.12.4/soft-serve_0.12.4_Linux_x86_64.tar.gz",
				Pattern: "soft",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("SOFT_SERVE_DATA_PATH=%s SOFT_SERVE_HTTP_ENABLED=true SOFT_SERVE_HTTP_LISTEN_ADDR=127.0.0.1:%d SOFT_SERVE_SSH_ENABLED=false SOFT_SERVE_GIT_ENABLED=false SOFT_SERVE_STATS_ENABLED=false exec soft serve",
					shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "forgejo",
			Name:        "Forgejo",
			Summary:     "Community-governed Git forge with repos, issues, pull requests and wikis on SQLite (GitHub / GitLab alternative).",
			Category:    "dev",
			Subcategory: "git",
			Website:     "https://forgejo.org",
			Source:      "https://codeberg.org/forgejo/forgejo",
			Icon:        "code",
			Version:     "v17.0.5",
			Binaries:    []string{"forgejo"},
			MinRAMMB:    128,
			DefaultPort: 3000,
			StopTimeout: 30,
			HealthPath:  "/api/healthz",
			EnvKey:      "FORGEJO_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "forgejo",
				Arm64: "https://codeberg.org/forgejo/forgejo/releases/download/v17.0.5/forgejo-17.0.5-linux-arm64",
				Amd64: "https://codeberg.org/forgejo/forgejo/releases/download/v17.0.5/forgejo-17.0.5-linux-amd64",
			},
			Init: forgejoInit,
			Run:  forgejoRun,
		},
		Spec{
			ID:          "zincsearch",
			Name:        "ZincSearch",
			Summary:     "Lightweight full-text search engine with web UI and Elasticsearch-compatible API (Algolia / Elasticsearch alternative).",
			Category:    "dev",
			Subcategory: "search",
			Website:     "https://zincsearch-docs.zinc.dev",
			Source:      "https://github.com/zincsearch/zincsearch",
			Icon:        "search",
			Version:     "v1.0.0-beta3",
			Binaries:    []string{"zincsearch"},
			MinRAMMB:    64,
			DefaultPort: 4080,
			StopTimeout: 25,
			HealthPath:  "/healthz",
			EnvKey:      "ZINCSEARCH_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "zincsearch",
				Arm64:   "https://github.com/zincsearch/zincsearch/releases/download/v1.0.0-beta3/zincsearch_1.0.0-beta3_linux_arm64.tar.gz",
				Amd64:   "https://github.com/zincsearch/zincsearch/releases/download/v1.0.0-beta3/zincsearch_1.0.0-beta3_linux_x86_64.tar.gz",
				Pattern: "zincsearch",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("ZINC_SERVER_ADDRESS=127.0.0.1 ZINC_SERVER_PORT=%d ZINC_DATA_PATH=%s ZINC_FIRST_ADMIN_USER=%s ZINC_FIRST_ADMIN_PASSWORD=%s exec zincsearch",
					port(p), shq(p.DataDir+"/data"), shq(p.User), shq(p.Password))
			},
		},
		Spec{
			ID:          "flipt",
			Name:        "Flipt",
			Summary:     "Self-hosted feature flag platform with a web UI and OpenFeature API on SQLite (LaunchDarkly alternative).",
			Category:    "dev",
			Subcategory: "feature-flags",
			Website:     "https://flipt.io",
			Source:      "https://github.com/flipt-io/flipt",
			Icon:        "code",
			Version:     "v2.14.3",
			Binaries:    []string{"flipt"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			HealthPath:  "/health",
			EnvKey:      "FLIPT_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "flipt",
				Arm64:   "https://github.com/flipt-io/flipt/releases/download/v2.14.3/flipt_linux_arm64.tar.gz",
				Amd64:   "https://github.com/flipt-io/flipt/releases/download/v2.14.3/flipt_linux_x86_64.tar.gz",
				Pattern: "flipt",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("FLIPT_SERVER_HOST=127.0.0.1 FLIPT_SERVER_HTTP_PORT=%d FLIPT_DB_URL=%s exec flipt server",
					port(p), shq("file:"+p.DataDir+"/flipt.db"))
			},
		},
		Spec{
			ID:          "gofeatureflag",
			Name:        "GO Feature Flag",
			Summary:     "Lightweight OpenFeature-compatible feature flag relay proxy backed by an editable YAML file.",
			Category:    "dev",
			Subcategory: "feature-flags",
			Website:     "https://gofeatureflag.org",
			Source:      "https://github.com/thomaspoignant/go-feature-flag",
			Icon:        "code",
			Version:     "v1.60.0",
			Binaries:    []string{"go-feature-flag-relay-proxy"},
			MinRAMMB:    32,
			DefaultPort: 1031,
			StopTimeout: 15,
			HealthPath:  "/health",
			EnvKey:      "GOFEATUREFLAG_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "go-feature-flag-relay-proxy",
				Arm64:   "https://github.com/thomaspoignant/go-feature-flag/releases/download/v1.60.0/go-feature-flag-relay-proxy_1.60.0_Linux_arm64.tar.gz",
				Amd64:   "https://github.com/thomaspoignant/go-feature-flag/releases/download/v1.60.0/go-feature-flag-relay-proxy_1.60.0_Linux_x86_64.tar.gz",
				Pattern: "go-feature-flag-relay-proxy",
			},
			Init: goFeatureFlagInit,
			Run:  goFeatureFlagRun,
		},
		Spec{
			ID:          "httpbin",
			Name:        "go-httpbin",
			Summary:     "Self-hosted HTTP request and response testing service (headers, status codes, cookies, delays).",
			Category:    "dev",
			Subcategory: "testing-mocking",
			Website:     "https://github.com/mccutchen/go-httpbin",
			Source:      "https://github.com/mccutchen/go-httpbin",
			Icon:        "code",
			Version:     "v2.26.0",
			Binaries:    []string{"go-httpbin"},
			MinRAMMB:    16,
			DefaultPort: 8080,
			StopTimeout: 15,
			NoBackup:    true,
			HealthPath:  "/status/200",
			EnvKey:      "HTTPBIN_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "go-httpbin",
				Arm64:   "https://github.com/mccutchen/go-httpbin/releases/download/v2.26.0/go-httpbin-linux-arm64.tar.gz",
				Amd64:   "https://github.com/mccutchen/go-httpbin/releases/download/v2.26.0/go-httpbin-linux-amd64.tar.gz",
				Pattern: "go-httpbin",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec go-httpbin -host 127.0.0.1 -port %d", port(p))
			},
		},
		Spec{
			ID:          "webhook",
			Name:        "Webhook",
			Summary:     "Lightweight incoming webhook server that executes configured commands from an editable hooks.json.",
			Category:    "dev",
			Subcategory: "testing-mocking",
			Website:     "https://github.com/adnanh/webhook",
			Source:      "https://github.com/adnanh/webhook",
			Icon:        "code",
			Version:     "2.8.3",
			Binaries:    []string{"webhook"},
			MinRAMMB:    16,
			DefaultPort: 9000,
			StopTimeout: 15,
			EnvKey:      "WEBHOOK_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "webhook",
				Arm64:   "https://github.com/adnanh/webhook/releases/download/2.8.3/webhook-linux-arm64.tar.gz",
				Amd64:   "https://github.com/adnanh/webhook/releases/download/2.8.3/webhook-linux-amd64.tar.gz",
				Pattern: "webhook",
			},
			Init: webhookInit,
			Run: func(p Params) string {
				return fmt.Sprintf("exec webhook -ip 127.0.0.1 -port %d -hooks %s -hotreload",
					port(p), shq(p.DataDir+"/hooks.json"))
			},
		},
		Spec{
			ID:          "zot",
			Name:        "Zot",
			Summary:     "Lightweight OCI container image registry (Docker Hub / GHCR alternative).",
			Category:    "dev",
			Subcategory: "registries",
			Website:     "https://zotregistry.dev",
			Source:      "https://github.com/project-zot/zot",
			Icon:        "code",
			Version:     "v2.1.24",
			Binaries:    []string{"zot"},
			MinRAMMB:    48,
			DefaultPort: 5000,
			StopTimeout: 20,
			HealthPath:  "/v2/",
			EnvKey:      "ZOT_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "zot",
				Arm64: "https://github.com/project-zot/zot/releases/download/v2.1.24/zot-linux-arm64",
				Amd64: "https://github.com/project-zot/zot/releases/download/v2.1.24/zot-linux-amd64",
			},
			Init: zotInit,
			Run:  zotRun,
		},
		Spec{
			ID:          "registry",
			Name:        "OCI Registry",
			Summary:     "CNCF Distribution Docker Registry v2 for storing and serving container images.",
			Category:    "dev",
			Subcategory: "registries",
			Website:     "https://distribution.github.io/distribution/",
			Source:      "https://github.com/distribution/distribution",
			Icon:        "code",
			Version:     "v3.1.5",
			Binaries:    []string{"registry"},
			MinRAMMB:    32,
			DefaultPort: 5000,
			StopTimeout: 20,
			HealthPath:  "/v2/",
			EnvKey:      "REGISTRY_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "registry",
				Arm64:   "https://github.com/distribution/distribution/releases/download/v3.1.5/registry_3.1.5_linux_arm64.tar.gz",
				Amd64:   "https://github.com/distribution/distribution/releases/download/v3.1.5/registry_3.1.5_linux_amd64.tar.gz",
				Pattern: "registry",
			},
			Init: ociRegistryInit,
			Run:  ociRegistryRun,
		},
		Spec{
			ID:          "toxiproxy",
			Name:        "Toxiproxy",
			Summary:     "TCP proxy for simulating network faults, latency and dropped connections during testing.",
			Category:    "dev",
			Subcategory: "testing-mocking",
			Website:     "https://github.com/Shopify/toxiproxy",
			Source:      "https://github.com/Shopify/toxiproxy",
			Icon:        "code",
			Version:     "v2.13.0",
			Binaries:    []string{"toxiproxy-server"},
			MinRAMMB:    16,
			DefaultPort: 8474,
			StopTimeout: 15,
			NoBackup:    true,
			HealthPath:  "/version",
			EnvKey:      "TOXIPROXY_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "toxiproxy-server",
				Arm64: "https://github.com/Shopify/toxiproxy/releases/download/v2.13.0/toxiproxy-server-linux-arm64",
				Amd64: "https://github.com/Shopify/toxiproxy/releases/download/v2.13.0/toxiproxy-server-linux-amd64",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec toxiproxy-server -host 127.0.0.1 -port %d", port(p))
			},
		},
		Spec{
			ID:          "pgweb",
			Name:        "pgweb",
			Summary:     "Cross-platform web-based PostgreSQL browser in multi-session mode (connect to any Postgres addon).",
			Category:    "dev",
			Subcategory: "databases",
			Website:     "https://sosedoff.github.io/pgweb/",
			Source:      "https://github.com/sosedoff/pgweb",
			Icon:        "code",
			Version:     "v0.17.0",
			Binaries:    []string{"pgweb"},
			MinRAMMB:    24,
			DefaultPort: 8081,
			StopTimeout: 15,
			NoBackup:    true,
			EnvKey:      "PGWEB_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "pgweb",
				Arm64:   "https://github.com/sosedoff/pgweb/releases/download/v0.17.0/pgweb_linux_arm64.zip",
				Amd64:   "https://github.com/sosedoff/pgweb/releases/download/v0.17.0/pgweb_linux_amd64.zip",
				Pattern: "pgweb_linux_*",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec pgweb --bind 127.0.0.1 --listen %d --sessions", port(p))
			},
		},
		Spec{
			ID:          "openbao",
			Name:        "OpenBao",
			Summary:     "Open-source secrets management server with web UI (HashiCorp Vault fork; file storage, mlock disabled).",
			Category:    "dev",
			Subcategory: "secrets",
			Website:     "https://openbao.org",
			Source:      "https://github.com/openbao/openbao",
			Icon:        "shield",
			Version:     "v2.7.4",
			Binaries:    []string{"bao"},
			MinRAMMB:    64,
			DefaultPort: 8200,
			StopTimeout: 25,
			EnvKey:      "OPENBAO_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "bao",
				Arm64:   "https://github.com/openbao/openbao/releases/download/v2.7.4/openbao_2.7.4_linux_arm64.tar.gz",
				Amd64:   "https://github.com/openbao/openbao/releases/download/v2.7.4/openbao_2.7.4_linux_amd64.tar.gz",
				Pattern: "bao",
			},
			Init: openbaoInit,
			Run:  openbaoRun,
		},
		Spec{
			ID:          "hoverfly",
			Name:        "Hoverfly",
			Summary:     "API simulation and HTTP mocking server with admin UI (one per phone; proxy listens on 127.0.0.1:8500).",
			Category:    "dev",
			Subcategory: "testing-mocking",
			Website:     "https://hoverfly.io",
			Source:      "https://github.com/SpectoLabs/hoverfly",
			Icon:        "code",
			Version:     "v1.12.18",
			Binaries:    []string{"hoverfly"},
			MinRAMMB:    32,
			DefaultPort: 8888,
			StopTimeout: 15,
			NoBackup:    true,
			HealthPath:  "/api/health",
			EnvKey:      "HOVERFLY_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "hoverfly",
				Arm64:   "https://github.com/SpectoLabs/hoverfly/releases/download/v1.12.18/hoverfly_bundle_linux_arm64.zip",
				Amd64:   "https://github.com/SpectoLabs/hoverfly/releases/download/v1.12.18/hoverfly_bundle_linux_amd64.zip",
				Pattern: "hoverfly",
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec hoverfly -listen-on-host 127.0.0.1 -ap %d -pp 8500", port(p))
			},
		},
		Spec{
			ID:          "athens",
			Name:        "Athens",
			Summary:     "Self-hosted Go module proxy and cache (GOPROXY server backed by local disk).",
			Category:    "dev",
			Subcategory: "registries",
			Website:     "https://docs.gomods.io",
			Source:      "https://github.com/gomods/athens",
			Icon:        "code",
			Version:     "v0.20.0",
			Binaries:    []string{"athens"},
			MinRAMMB:    32,
			DefaultPort: 3000,
			StopTimeout: 20,
			HealthPath:  "/healthz",
			EnvKey:      "GOPROXY",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "athens",
				Arm64:   "https://github.com/gomods/athens/releases/download/v0.20.0/athens_0.20.0_linux_arm64.tar.gz",
				Amd64:   "https://github.com/gomods/athens/releases/download/v0.20.0/athens_0.20.0_linux_amd64.tar.gz",
				Pattern: "athens",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/storage")) },
			Run: func(p Params) string {
				return fmt.Sprintf("ATHENS_PORT=127.0.0.1:%d ATHENS_STORAGE_TYPE=disk ATHENS_DISK_STORAGE_ROOT=%s exec athens",
					port(p), shq(p.DataDir+"/storage"))
			},
		},
		Spec{
			ID:          "stalwart",
			Name:        "Stalwart Mail",
			Summary:     "All-in-one Rust mail & collaboration server (JMAP, IMAP, SMTP, CalDAV, CardDAV; container runtime required).",
			Category:    "dev",
			Subcategory: "mail",
			Website:     "https://stalw.art",
			Source:      "https://github.com/stalwartlabs/stalwart",
			Icon:        "mail",
			Version:     "v1.3.2-alpine",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8080,
			StopTimeout: 30,
			EnvKey:      "STALWART_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "stalwart",
			},
			Container: &ContainerSpec{
				Image:         "stalwartlabs/stalwart:v1.3.2-alpine",
				ContainerPort: 8080,
				DataMount:     "/opt/stalwart-mail",
			},
		},
		Spec{
			ID:          "code-server",
			Name:        "code-server",
			Summary:     "Run full VS Code in your browser on any device (container runtime required).",
			Category:    "dev",
			Subcategory: "ide",
			Website:     "https://coder.com",
			Source:      "https://github.com/coder/code-server",
			Icon:        "code",
			Version:     "4.151.0",
			Runtime:     "container",
			MinRAMMB:    256,
			DefaultPort: 8443,
			StopTimeout: 30,
			EnvKey:      "CODE_SERVER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "code-server",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/code-server:4.151.0",
				ContainerPort: 8443,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PASSWORD":          p.Password,
						"DEFAULT_WORKSPACE": "/config/workspace",
					}
				},
			},
		},
		Spec{
			ID:          "swagger-ui",
			Name:        "Swagger UI",
			Summary:     "Interactive OpenAPI / Swagger API documentation viewer and tester (container runtime required).",
			Category:    "dev",
			Subcategory: "testing-mocking",
			Website:     "https://swagger.io/tools/swagger-ui/",
			Source:      "https://github.com/swagger-api/swagger-ui",
			Icon:        "code",
			Version:     "v5.36.0",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "SWAGGER_UI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "swagger-ui",
			},
			Container: &ContainerSpec{
				Image:         "swaggerapi/swagger-ui:v5.36.0",
				ContainerPort: 8080,
				DataMount:     "/tmp/swagger",
			},
		},
		Spec{
			ID:          "cloudbeaver",
			Name:        "CloudBeaver",
			Summary:     "Web-based database IDE supporting PostgreSQL, MariaDB, SQLite and DuckDB (container runtime required).",
			Category:    "dev",
			Subcategory: "databases",
			Website:     "https://dbeaver.io",
			Source:      "https://github.com/dbeaver/cloudbeaver",
			Icon:        "code",
			Version:     "26.3.1",
			Runtime:     "container",
			MinRAMMB:    384,
			DefaultPort: 8978,
			StopTimeout: 30,
			EnvKey:      "CLOUDBEAVER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "cloudbeaver",
			},
			Container: &ContainerSpec{
				Image:         "dbeaver/cloudbeaver:26.3.1",
				ContainerPort: 8978,
				DataMount:     "/opt/cloudbeaver/workspace",
			},
		},
		Spec{
			ID:          "redisinsight",
			Name:        "RedisInsight",
			Summary:     "Official visual GUI to browse keys, inspect streams and profile Redis instances (container runtime required).",
			Category:    "dev",
			Subcategory: "databases",
			Website:     "https://redis.io/insight/",
			Source:      "https://github.com/RedisInsight/RedisInsight",
			Icon:        "code",
			Version:     "3.12.0",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 5540,
			StopTimeout: 25,
			EnvKey:      "REDISINSIGHT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "redisinsight",
			},
			Container: &ContainerSpec{
				Image:         "redis/redisinsight:3.12.0",
				ContainerPort: 5540,
				DataMount:     "/data",
			},
		},
		Spec{
			ID:          "pgadmin4",
			Name:        "pgAdmin 4",
			Summary:     "Feature-rich web administration and query tool for PostgreSQL (container runtime required).",
			Category:    "dev",
			Subcategory: "databases",
			Website:     "https://www.pgadmin.org",
			Source:      "https://github.com/pgadmin-org/pgadmin4",
			Icon:        "code",
			Version:     "9.20.0",
			Runtime:     "container",
			MinRAMMB:    256,
			DefaultPort: 80,
			StopTimeout: 30,
			EnvKey:      "PGADMIN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pgadmin4",
			},
			Container: &ContainerSpec{
				Image:         "dpage/pgadmin4:9.20.0",
				ContainerPort: 80,
				DataMount:     "/var/lib/pgadmin",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PGADMIN_DEFAULT_EMAIL":    "admin@phleet.local",
						"PGADMIN_DEFAULT_PASSWORD": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "qdrant",
			Name:        "Qdrant",
			Summary:     "High-performance Rust vector database for AI embeddings with a built-in web dashboard (container runtime required).",
			Category:    "dev",
			Subcategory: "vector-ai",
			Website:     "https://qdrant.tech",
			Source:      "https://github.com/qdrant/qdrant",
			Icon:        "code",
			Version:     "v1.21.0",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 6333,
			StopTimeout: 25,
			HealthPath:  "/healthz",
			EnvKey:      "QDRANT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "qdrant",
			},
			Container: &ContainerSpec{
				Image:         "qdrant/qdrant:v1.21.0",
				ContainerPort: 6333,
				DataMount:     "/qdrant/storage",
			},
		},
		Spec{
			ID:          "chroma",
			Name:        "Chroma",
			Summary:     "Open-source AI embedding and vector database with a simple HTTP API (container runtime required).",
			Category:    "dev",
			Subcategory: "vector-ai",
			Website:     "https://www.trychroma.com",
			Source:      "https://github.com/chroma-core/chroma",
			Icon:        "code",
			Version:     "1.0.20",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8000,
			StopTimeout: 25,
			EnvKey:      "CHROMA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "chroma",
			},
			Container: &ContainerSpec{
				Image:         "chromadb/chroma:1.0.20",
				ContainerPort: 8000,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"IS_PERSISTENT": "TRUE",
					}
				},
			},
		},
		Spec{
			ID:          "ollama",
			Name:        "Ollama",
			Summary:     "Run open-weight local LLMs with a clean OpenAI-compatible HTTP API (container runtime required; model storage heavy).",
			Category:    "dev",
			Subcategory: "vector-ai",
			Website:     "https://ollama.com",
			Source:      "https://github.com/ollama/ollama",
			Icon:        "code",
			Version:     "0.40.26",
			Runtime:     "container",
			MinRAMMB:    1024,
			DefaultPort: 11434,
			StopTimeout: 30,
			EnvKey:      "OLLAMA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "ollama",
			},
			Container: &ContainerSpec{
				Image:         "ollama/ollama:0.40.26",
				ContainerPort: 11434,
				DataMount:     "/root/.ollama",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"OLLAMA_HOST": "127.0.0.1:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "verdaccio",
			Name:        "Verdaccio",
			Summary:     "Lightweight private npm proxy cache and JavaScript package registry (container runtime required).",
			Category:    "dev",
			Subcategory: "registries",
			Website:     "https://verdaccio.org",
			Source:      "https://github.com/verdaccio/verdaccio",
			Icon:        "code",
			Version:     "6.11.6",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 4873,
			StopTimeout: 25,
			EnvKey:      "VERDACCIO_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "verdaccio",
			},
			Container: &ContainerSpec{
				Image:         "verdaccio/verdaccio:6.11.6",
				ContainerPort: 4873,
				DataMount:     "/verdaccio/storage",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"VERDACCIO_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "pypiserver",
			Name:        "pypiserver",
			Summary:     "Minimalist private PyPI server for hosting Python wheels and packages (container runtime required).",
			Category:    "dev",
			Subcategory: "registries",
			Website:     "https://github.com/pypiserver/pypiserver",
			Source:      "https://github.com/pypiserver/pypiserver",
			Icon:        "code",
			Version:     "v2.4.3",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "PYPISERVER_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pypiserver",
			},
			Container: &ContainerSpec{
				Image:         "pypiserver/pypiserver:v2.4.3",
				ContainerPort: 8080,
				DataMount:     "/data/packages",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PYPISERVER_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "maildev",
			Name:        "MailDev",
			Summary:     "SMTP testing server and clean web inbox for inspecting development emails (container runtime required).",
			Category:    "dev",
			Subcategory: "mail",
			Website:     "https://maildev.github.io/maildev/",
			Source:      "https://github.com/maildev/maildev",
			Icon:        "code",
			Version:     "3.0.1",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    64,
			DefaultPort: 1080,
			StopTimeout: 20,
			EnvKey:      "MAILDEV_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "maildev",
			},
			Container: &ContainerSpec{
				Image:         "maildev/maildev:3.0.1",
				ContainerPort: 1080,
				DataMount:     "/tmp/maildev",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"MAILDEV_WEB_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
	)
}

func forgejoInit(p Params) string {
	cfg := p.DataDir + "/app.ini"
	return fmt.Sprintf(`mkdir -p %[1]s %[2]s
if [ ! -f %[3]s ]; then
  cat > %[3]s <<EOF
RUN_MODE = prod

[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = %[4]d
DISABLE_SSH = true

[database]
DB_TYPE = sqlite3
PATH = %[1]s/forgejo.db

[security]
SECRET_KEY = %[5]s
EOF
fi
`, shq(p.DataDir+"/data"), shq(p.DataDir+"/custom"), shq(cfg), port(p), p.Password)
}

func forgejoRun(p Params) string {
	cfg := p.DataDir + "/app.ini"
	return fmt.Sprintf("sed -i 's|^HTTP_PORT = .*|HTTP_PORT = %d|' %s 2>/dev/null || true; exec forgejo --work-path %s -c %s web",
		port(p), shq(cfg), shq(p.DataDir), shq(cfg))
}

func goFeatureFlagInit(p Params) string {
	flags := p.DataDir + "/flags.yaml"
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
example-flag:
  variations:
    on: true
    off: false
  defaultRule:
    variation: "off"
EOF
fi
if [ ! -f %[3]s ]; then
  cat > %[3]s <<EOF
listen: %[4]d
host: 127.0.0.1
pollingInterval: 10000
retriever:
  kind: file
  path: %[2]s
EOF
fi
`, shq(p.DataDir), shq(flags), shq(cfg), port(p))
}

func goFeatureFlagRun(p Params) string {
	cfg := p.DataDir + "/config.yaml"
	return fmt.Sprintf("sed -i 's|^listen: .*|listen: %d|' %s 2>/dev/null || true; exec go-feature-flag-relay-proxy --config %s",
		port(p), shq(cfg), shq(cfg))
}

func webhookInit(p Params) string {
	hooks := p.DataDir + "/hooks.json"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<'EOF'
[
  {
    "id": "phleet-health",
    "execute-command": "/bin/true",
    "command-working-directory": "/tmp",
    "response-message": "ok"
  }
]
EOF
fi
`, shq(p.DataDir), shq(hooks))
}

func zotInit(p Params) string {
	cfg := p.DataDir + "/config.json"
	reg := p.DataDir + "/registry"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
{
  "storage": { "rootDirectory": %[1]q },
  "http": { "address": "127.0.0.1", "port": "%[3]d" }
}
EOF
fi
`, shq(reg), shq(cfg), port(p))
}

func zotRun(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`sed -i 's|"port": "[0-9]*"|"port": "%d"|' %s 2>/dev/null || true; exec zot serve %s`,
		port(p), shq(cfg), shq(cfg))
}

func ociRegistryInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	data := p.DataDir + "/data"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
version: 0.1
storage:
  filesystem:
    rootdirectory: %[1]s
http:
  addr: 127.0.0.1:%[3]d
EOF
fi
`, shq(data), shq(cfg), port(p))
}

func ociRegistryRun(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf("sed -i 's|addr: 127.0.0.1:[0-9]*|addr: 127.0.0.1:%d|' %s 2>/dev/null || true; exec registry serve %s",
		port(p), shq(cfg), shq(cfg))
}

func openbaoInit(p Params) string {
	cfg := p.DataDir + "/config.hcl"
	data := p.DataDir + "/data"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
ui = true
api_addr = "http://127.0.0.1:%[3]d"
cluster_addr = "http://127.0.0.1:%[4]d"
storage "raft" {
  path = %[5]q
  node_id = "phleet"
}
listener "tcp" {
  address     = "127.0.0.1:%[3]d"
  tls_disable = 1
}
EOF
fi
`, shq(data), shq(cfg), port(p), port(p)+1, data)
}

func openbaoRun(p Params) string {
	cfg := p.DataDir + "/config.hcl"
	return fmt.Sprintf(`sed -i -e 's|^api_addr = .*|api_addr = "http://127.0.0.1:%[1]d"|' -e 's|^cluster_addr = .*|cluster_addr = "http://127.0.0.1:%[2]d"|' -e 's|  address     = .*|  address     = "127.0.0.1:%[1]d"|' %[3]s 2>/dev/null || true; exec bao server -config=%[3]s`,
		port(p), port(p)+1, shq(cfg))
}
