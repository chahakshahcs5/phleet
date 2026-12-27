package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "dagu",
			Name:        "Dagu",
			Summary:     "YAML-based DAG and cron workflow scheduler with a web UI (Airflow / Cronicle alternative).",
			Category:    "automation",
			Website:     "https://dagu.sh",
			Source:      "https://github.com/dagu-org/dagu",
			Icon:        "workflow",
			Version:     "v2.32.1",
			Binaries:    []string{"dagu"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "DAGU_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "dagu",
				Arm64:   "https://github.com/dagu-org/dagu/releases/download/v2.32.1/dagu_2.32.1_linux_arm64.tar.gz",
				Amd64:   "https://github.com/dagu-org/dagu/releases/download/v2.32.1/dagu_2.32.1_linux_amd64.tar.gz",
				Pattern: "dagu",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/dags")) },
			Run: func(p Params) string {
				return fmt.Sprintf("DAGU_HOME=%s exec dagu start-all --host 127.0.0.1 --port %d",
					shq(p.DataDir), port(p))
			},
		},
	)
}
