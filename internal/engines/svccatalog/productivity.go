package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "vikunja",
			Name:        "Vikunja",
			Summary:     "Self-hosted to-do and project management with lists, kanban, teams and reminders.",
			Category:    "productivity",
			Website:     "https://vikunja.io",
			Source:      "https://github.com/go-vikunja/vikunja",
			Icon:        "check",
			Version:     "v2.7.1",
			Binaries:    []string{"vikunja"},
			MinRAMMB:    64,
			DefaultPort: 3456,
			StopTimeout: 20,
			HealthPath:  "/api/v1/info",
			EnvKey:      "VIKUNJA_URL",
			Artifact: Artifact{
				Mode:    InstallTree,
				Name:    "vikunja",
				Arm64:   "https://github.com/go-vikunja/vikunja/releases/download/v2.7.1/vikunja-v2.7.1-linux-arm64-full.zip",
				Amd64:   "https://github.com/go-vikunja/vikunja/releases/download/v2.7.1/vikunja-v2.7.1-linux-amd64-full.zip",
				Pattern: "vikunja*",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/files")) },
			Run: func(p Params) string {
				return fmt.Sprintf("VIKUNJA_SERVICE_INTERFACE=127.0.0.1:%d VIKUNJA_SERVICE_PUBLICURL=http://127.0.0.1:%d VIKUNJA_SERVICE_SECRET=%s VIKUNJA_DATABASE_TYPE=sqlite VIKUNJA_DATABASE_PATH=%s VIKUNJA_FILES_BASEPATH=%s VIKUNJA_CORS_ENABLE=false exec vikunja web",
					port(p), port(p), shq(p.Password), shq(p.DataDir+"/vikunja.db"), shq(p.DataDir+"/files"))
			},
		},
	)
}
