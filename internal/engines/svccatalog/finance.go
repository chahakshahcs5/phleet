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
	)
}
