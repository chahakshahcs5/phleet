package svccatalog

import "fmt"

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
	)
}
