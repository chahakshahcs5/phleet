package svccatalog

import "strconv"

func init() {
	register(
		Spec{
			ID:          "keeweb",
			Name:        "KeeWeb",
			Summary:     "KeePass-compatible password manager running 100% client-side in your browser (~0 MB phone RAM; opens .kdbx vaults locally).",
			Category:    "security",
			Website:     "https://keeweb.info",
			Source:      "https://github.com/keeweb/keeweb",
			Icon:        "lock",
			Version:     "v1.18.7",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "KEEWEB_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "keeweb",
				StaticURL: "https://github.com/keeweb/keeweb/releases/download/v1.18.7/KeeWeb-1.18.7.html.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "vaultwarden",
			Name:        "Vaultwarden",
			Summary:     "Bitwarden-compatible password manager written in Rust (~30 MB RAM; container runtime required: ruri/rurima, udocker, docker or podman).",
			Category:    "security",
			Website:     "https://github.com/dani-garcia/vaultwarden",
			Source:      "https://github.com/dani-garcia/vaultwarden",
			Icon:        "lock",
			Version:     "1.38.0",
			Runtime:     "container",
			MinRAMMB:    32,
			DefaultPort: 8000,
			StopTimeout: 25,
			HealthPath:  "/alive",
			EnvKey:      "VAULTWARDEN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "vaultwarden",
			},
			Container: &ContainerSpec{
				Image:         "vaultwarden/server:1.38.0",
				ContainerPort: 8000,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"ROCKET_ADDRESS": "127.0.0.1",
						"ROCKET_PORT":    strconv.Itoa(port(p)),
						"DATA_FOLDER":    "/data",
						"ADMIN_TOKEN":    p.Password,
					}
				},
			},
		},
	)
}
