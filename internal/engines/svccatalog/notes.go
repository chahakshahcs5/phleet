package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "memos",
			Name:        "Memos",
			Summary:     "Lightweight, self-hosted note-taking and knowledge base with tags and Markdown.",
			Category:    "notes",
			Website:     "https://usememos.com",
			Source:      "https://github.com/usememos/memos",
			Icon:        "notebook",
			Version:     "26.11.0",
			Binaries:    []string{"memos"},
			MinRAMMB:    32,
			DefaultPort: 5230,
			StopTimeout: 20,
			EnvKey:      "MEMOS_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "memos",
				Arm64:   "https://github.com/usememos/memos/releases/download/26.11.0/memos_26.11.0_linux_arm64.tar.gz",
				Amd64:   "https://github.com/usememos/memos/releases/download/26.11.0/memos_26.11.0_linux_amd64.tar.gz",
				Pattern: "memos",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				// Memos 26 removed --mode; bind explicitly to loopback.
				return fmt.Sprintf("exec memos --addr 127.0.0.1 --port %d --data %s", port(p), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "silverbullet",
			Name:        "SilverBullet",
			Summary:     "Programmable Markdown knowledge base and personal wiki (Notion / Obsidian Sync alternative).",
			Category:    "notes",
			Website:     "https://silverbullet.md",
			Source:      "https://github.com/silverbulletmd/silverbullet",
			Icon:        "notebook",
			Version:     "3.0.1",
			Binaries:    []string{"silverbullet"},
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "SILVERBULLET_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "silverbullet",
				Arm64:   "https://github.com/silverbulletmd/silverbullet/releases/download/3.0.1/silverbullet-server-linux-aarch64.zip",
				Amd64:   "https://github.com/silverbulletmd/silverbullet/releases/download/3.0.1/silverbullet-server-linux-x86_64.zip",
				Pattern: "silverbullet",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/space")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec silverbullet --hostname 127.0.0.1 --port %d %s",
					port(p), shq(p.DataDir+"/space"))
			},
		},
	)
}
