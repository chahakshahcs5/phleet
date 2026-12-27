package svccatalog

import (
	"fmt"
	"strconv"
)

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
		Spec{
			ID:          "donetick",
			Name:        "Donetick",
			Summary:     "Self-hosted tasks, chores and habit tracker with schedules and reminders (container runtime required).",
			Category:    "productivity",
			Website:     "https://donetick.com",
			Source:      "https://github.com/donetick/donetick",
			Icon:        "check",
			Version:     "v0.1.92-beta.7",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 2021,
			StopTimeout: 25,
			EnvKey:      "DONETICK_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "donetick",
			},
			Container: &ContainerSpec{
				Image:         "donetick/donetick:v0.1.92-beta.7",
				ContainerPort: 2021,
				DataMount:     "/donetick-data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"DT_ENV":          "selfhosted",
						"DT_SERVER_PORT":  strconv.Itoa(port(p)),
						"DT_JWT_SECRET":   p.Password,
						"DT_SQLITE_PATH":  "/donetick-data/donetick.db",
					}
				},
			},
		},
	)
}
