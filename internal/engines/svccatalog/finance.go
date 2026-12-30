package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "ezbookkeeping",
			Name:        "ezBookkeeping",
			Summary:     "Personal finance and bookkeeping app with budgets, charts and multi-currency on SQLite (YNAB / Mint alternative).",
			Category:    "finance",
			Subcategory: "budgeting",
			Website:     "https://ezbookkeeping.mayswind.net",
			Source:      "https://github.com/mayswind/ezbookkeeping",
			Icon:        "wallet",
			Version:     "v2.2.0",
			Binaries:    []string{"ezbookkeeping"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "EZBOOKKEEPING_URL",
			Artifact: Artifact{
				Mode:    InstallTree,
				Name:    "ezbookkeeping",
				Arm64:   "https://github.com/mayswind/ezbookkeeping/releases/download/v2.2.0/ezbookkeeping-v2.2.0-linux-arm64.tar.gz",
				Amd64:   "https://github.com/mayswind/ezbookkeeping/releases/download/v2.2.0/ezbookkeeping-v2.2.0-linux-amd64.tar.gz",
				Pattern: "ezbookkeeping",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("EBK_SERVER_HTTP_ADDR=127.0.0.1 EBK_SERVER_HTTP_PORT=%d EBK_DATABASE_TYPE=sqlite3 EBK_DATABASE_DB_PATH=%s EBK_SECURITY_SECRET_KEY=%s exec ezbookkeeping server run",
					port(p), shq(p.DataDir+"/ezbookkeeping.db"), shq(p.Password))
			},
		},
		Spec{
			ID:          "actualbudget",
			Name:        "Actual Budget",
			Summary:     "Local-first personal finance and envelope budgeting app (YNAB alternative; container runtime required).",
			Category:    "finance",
			Subcategory: "budgeting",
			Website:     "https://actualbudget.org",
			Source:      "https://github.com/actualbudget/actual",
			Icon:        "wallet",
			Version:     "edge-alpine",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 5006,
			StopTimeout: 25,
			EnvKey:      "ACTUALBUDGET_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "actualbudget",
			},
			Container: &ContainerSpec{
				Image:         "actualbudget/actual-server:edge-alpine",
				ContainerPort: 5006,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"ACTUAL_HOSTNAME": "127.0.0.1",
						"ACTUAL_PORT":     strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "wallos",
			Name:        "Wallos",
			Summary:     "Personal subscription tracker with recurring cost breakdowns, reminders and SQLite (container runtime required).",
			Category:    "finance",
			Subcategory: "tracking",
			Website:     "https://wallosapp.com",
			Source:      "https://github.com/ellite/Wallos",
			Icon:        "wallet",
			Version:     "6.2.1",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8282,
			StopTimeout: 20,
			EnvKey:      "WALLOS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "wallos",
			},
			Container: &ContainerSpec{
				Image:         "bellamy/wallos:6.2.1",
				ContainerPort: 80,
				DataMount:     "/var/www/html/db",
			},
		},
		Spec{
			ID:          "fava",
			Name:        "Fava",
			Summary:     "Clean web interface for Beancount double-entry plain-text accounting (container runtime required).",
			Category:    "finance",
			Subcategory: "budgeting",
			Website:     "https://beancount.github.io/fava/",
			Source:      "https://github.com/beancount/fava",
			Icon:        "wallet",
			Version:     "v1.30",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 5000,
			StopTimeout: 20,
			EnvKey:      "FAVA_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "fava",
			},
			Container: &ContainerSpec{
				Image:         "yegle/fava:v1.30",
				ContainerPort: 5000,
				DataMount:     "/bean",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"BEANCOUNT_FILE": "/bean/ledger.beancount",
					}
				},
			},
		},
		Spec{
			ID:          "dumbassets",
			Name:        "DumbAssets",
			Summary:     "Simple self-hosted physical asset, receipt and warranty tracker with zero database setup (container runtime required).",
			Category:    "finance",
			Subcategory: "tracking",
			Website:     "https://github.com/DumbWareio/DumbAssets",
			Source:      "https://github.com/DumbWareio/DumbAssets",
			Icon:        "wallet",
			Version:     "1.0.11",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "DUMBASSETS_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "dumbassets",
			},
			Container: &ContainerSpec{
				Image:         "dumbwareio/dumbassets:1.0.11",
				ContainerPort: 3000,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
	)
}
