package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "navidrome",
			Name:        "Navidrome",
			Summary:     "Music server and streamer with a Subsonic-compatible API. Put music in the service's music folder.",
			Category:    "media",
			Website:     "https://www.navidrome.org",
			Source:      "https://github.com/navidrome/navidrome",
			Icon:        "music",
			Version:     "v0.64.2",
			Binaries:    []string{"navidrome"},
			MinRAMMB:    64,
			DefaultPort: 4533,
			StopTimeout: 30,
			EnvKey:      "NAVIDROME_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "navidrome",
				Arm64:   "https://github.com/navidrome/navidrome/releases/download/v0.64.2/navidrome_0.64.2_linux_arm64.tar.gz",
				Amd64:   "https://github.com/navidrome/navidrome/releases/download/v0.64.2/navidrome_0.64.2_linux_amd64.tar.gz",
				Pattern: "navidrome",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s\n", shq(p.DataDir+"/data"), shq(p.DataDir+"/music"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec navidrome --address 127.0.0.1 --port %d --datafolder %s --musicfolder %s",
					port(p), shq(p.DataDir+"/data"), shq(p.DataDir+"/music"))
			},
		},
		Spec{
			ID:          "gonic",
			Name:        "Gonic",
			Summary:     "Ultra-lightweight Subsonic-compatible music streaming server (lighter alternative to Navidrome / Spotify).",
			Category:    "media",
			Website:     "https://github.com/sentriz/gonic",
			Source:      "https://github.com/sentriz/gonic",
			Icon:        "music",
			Version:     "v0.23.0",
			Binaries:    []string{"gonic"},
			MinRAMMB:    24,
			DefaultPort: 4747,
			StopTimeout: 20,
			EnvKey:      "GONIC_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "gonic",
				Arm64: "https://github.com/sentriz/gonic/releases/download/v0.23.0/gonic-linux-arm64-v0.23.0",
				Amd64: "https://github.com/sentriz/gonic/releases/download/v0.23.0/gonic-linux-amd64-v0.23.0",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s %s\n", shq(p.DataDir+"/music"), shq(p.DataDir+"/cache"), shq(p.DataDir+"/data"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("exec gonic -listen-addr 127.0.0.1:%d -music-path %s -cache-path %s -db-path %s",
					port(p), shq(p.DataDir+"/music"), shq(p.DataDir+"/cache"), shq(p.DataDir+"/data/gonic.db"))
			},
		},
		Spec{
			ID:          "pigallery2",
			Name:        "PiGallery2",
			Summary:     "Fast, directory-first self-hosted photo gallery designed for low-RAM ARM devices (container runtime required).",
			Category:    "media",
			Website:     "https://bpatrik.github.io/pigallery2/",
			Source:      "https://github.com/bpatrik/pigallery2",
			Icon:        "image",
			Version:     "4.0.0-alpine",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 80,
			StopTimeout: 25,
			EnvKey:      "PIGALLERY2_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pigallery2",
			},
			Container: &ContainerSpec{
				Image:         "bpatrik/pigallery2:4.0.0-alpine",
				ContainerPort: 80,
				DataMount:     "/app/data/db",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "imgproxy",
			Name:        "imgproxy",
			Summary:     "Fast on-the-fly image resizing, conversion and optimization server powered by libvips (container runtime required).",
			Category:    "media",
			Website:     "https://imgproxy.net",
			Source:      "https://github.com/imgproxy/imgproxy",
			Icon:        "image",
			Version:     "v4.0.28",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    96,
			DefaultPort: 8080,
			StopTimeout: 20,
			HealthPath:  "/health",
			EnvKey:      "IMGPROXY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "imgproxy",
			},
			Container: &ContainerSpec{
				Image:         "darthsim/imgproxy:v4.0.28",
				ContainerPort: 8080,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"IMGPROXY_BIND": "127.0.0.1:" + strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "audiobookshelf",
			Name:        "Audiobookshelf",
			Summary:     "Self-hosted audiobook and podcast server with chapter support and mobile apps (container runtime required).",
			Category:    "media",
			Website:     "https://www.audiobookshelf.org",
			Source:      "https://github.com/advplyr/audiobookshelf",
			Icon:        "headphones",
			Version:     "latest",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 13378,
			StopTimeout: 25,
			HealthPath:  "/ping",
			EnvKey:      "AUDIOBOOKSHELF_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "audiobookshelf",
			},
			Container: &ContainerSpec{
				Image:         "ghcr.io/advplyr/audiobookshelf:latest",
				ContainerPort: 13378,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
						"HOST": "127.0.0.1",
					}
				},
			},
		},
		Spec{
			ID:          "owncast",
			Name:        "Owncast",
			Summary:     "Self-hosted live video streaming and chat server (Twitch / YouTube Live alternative; container runtime required).",
			Category:    "media",
			Website:     "https://owncast.online",
			Source:      "https://github.com/owncast/owncast",
			Icon:        "video",
			Version:     "0.3.0",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 8080,
			StopTimeout: 30,
			EnvKey:      "OWNCAST_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "owncast",
			},
			Container: &ContainerSpec{
				Image:         "owncast/owncast:0.3.0",
				ContainerPort: 8080,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"OWNCAST_WEBPORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
	)
}
