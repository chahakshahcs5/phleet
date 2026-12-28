package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "markdownit",
			Name:        "markdown-it",
			Summary:     "Fast live Markdown editor, parser and HTML previewer running 100% client-side (~0 MB phone RAM).",
			Category:    "notes",
			Website:     "https://markdown-it.github.io",
			Source:      "https://github.com/markdown-it/markdown-it",
			Icon:        "notebook",
			Version:     "gh-pages",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "MARKDOWNIT_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "markdownit",
				StaticURL: "https://codeload.github.com/markdown-it/markdown-it/tar.gz/refs/heads/gh-pages",
			},
		},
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
		Spec{
			ID:          "flatnotes",
			Name:        "flatnotes",
			Summary:     "Database-free Markdown note-taking app storing notes as plain files with instant search (container runtime required).",
			Category:    "notes",
			Website:     "https://github.com/dullage/flatnotes",
			Source:      "https://github.com/dullage/flatnotes",
			Icon:        "notebook",
			Version:     "v5.5.5",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "FLATNOTES_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "flatnotes",
			},
			Container: &ContainerSpec{
				Image:         "dullage/flatnotes:v5.5.5",
				ContainerPort: 8080,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"FLATNOTES_AUTH_TYPE":  "password",
						"FLATNOTES_USERNAME":   p.User,
						"FLATNOTES_PASSWORD":   p.Password,
						"FLATNOTES_SECRET_KEY": p.Password,
						"FLATNOTES_PORT":       strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "trilium",
			Name:        "TriliumNext Notes",
			Summary:     "Hierarchical personal knowledge base with rich notes, diagrams, scripting and sync on SQLite (container runtime required).",
			Category:    "notes",
			Website:     "https://github.com/TriliumNext/Trilium",
			Source:      "https://github.com/TriliumNext/Trilium",
			Icon:        "notebook",
			Version:     "v0.109.0",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "TRILIUM_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "trilium",
			},
			Container: &ContainerSpec{
				Image:         "triliumnext/trilium:v0.109.0",
				ContainerPort: 8080,
				DataMount:     "/home/node/trilium-data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"TRILIUM_DATA_DIR":     "/home/node/trilium-data",
						"TRILIUM_NETWORK_HOST": "127.0.0.1",
						"TRILIUM_NETWORK_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "siyuan",
			Name:        "SiYuan",
			Summary:     "Privacy-first personal knowledge management system with block-level editing and bi-directional links (container runtime required).",
			Category:    "notes",
			Website:     "https://b3log.org/siyuan/en/",
			Source:      "https://github.com/siyuan-note/siyuan",
			Icon:        "notebook",
			Version:     "v3.9.1",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 6806,
			StopTimeout: 25,
			EnvKey:      "SIYUAN_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "siyuan",
			},
			Container: &ContainerSpec{
				Image:         "b3log/siyuan:v3.9.1",
				ContainerPort: 6806,
				DataMount:     "/siyuan/workspace",
				Cmd:           []string{"serve", "--workspace=/siyuan/workspace"},
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SIYUAN_ACCESS_AUTH_CODE": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "hedgedoc",
			Name:        "HedgeDoc",
			Summary:     "Real-time collaborative Markdown notes and presentations with SQLite (HackMD alternative; container runtime required).",
			Category:    "notes",
			Website:     "https://hedgedoc.org",
			Source:      "https://github.com/hedgedoc/hedgedoc",
			Icon:        "notebook",
			Version:     "1.12.3",
			Runtime:     "container",
			MinRAMMB:    128,
			DefaultPort: 3000,
			StopTimeout: 25,
			EnvKey:      "HEDGEDOC_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "hedgedoc",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/hedgedoc:1.12.3",
				ContainerPort: 3000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"CMD_HOST": "127.0.0.1",
						"CMD_PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "otterwiki",
			Name:        "OtterWiki",
			Summary:     "Minimalist collaborative wiki powered by Python, Markdown and Git with zero external database (container runtime required).",
			Category:    "notes",
			Website:     "https://otterwiki.com",
			Source:      "https://github.com/redimp/otterwiki",
			Icon:        "notebook",
			Version:     "2.28.2",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "OTTERWIKI_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "otterwiki",
			},
			Container: &ContainerSpec{
				Image:         "redimp/otterwiki:2.28.2",
				ContainerPort: 80,
				DataMount:     "/app-data",
			},
		},
		Spec{
			ID:          "gollum",
			Name:        "Gollum",
			Summary:     "Git-powered wiki supporting Markdown, AsciiDoc, Org-mode and reStructuredText (container runtime required).",
			Category:    "notes",
			Website:     "https://github.com/gollum/gollum",
			Source:      "https://github.com/gollum/gollum",
			Icon:        "notebook",
			Version:     "6.1.1",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 4567,
			StopTimeout: 20,
			EnvKey:      "GOLLUM_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "gollum",
			},
			Container: &ContainerSpec{
				Image:         "gollumwiki/gollum:6.1.1",
				ContainerPort: 4567,
				DataMount:     "/wiki",
			},
		},
	)
}
