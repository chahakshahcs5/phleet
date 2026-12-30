package svccatalog

import (
	"fmt"
	"strconv"
)

func init() {
	register(
		Spec{
			ID:          "filebrowser",
			Name:        "Filebrowser",
			Summary:     "Web file manager with uploads, sharing and a built-in editor. Files live under the service data directory.",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://filebrowser.org",
			Source:      "https://github.com/filebrowser/filebrowser",
			Icon:        "folder",
			Version:     "v2.63.23",
			Binaries:    []string{"filebrowser"},
			MinRAMMB:    32,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "FILEBROWSER_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "filebrowser",
				Arm64:   "https://github.com/filebrowser/filebrowser/releases/download/v2.63.23/linux-arm64-filebrowser.tar.gz",
				Amd64:   "https://github.com/filebrowser/filebrowser/releases/download/v2.63.23/linux-amd64-filebrowser.tar.gz",
				Pattern: "filebrowser",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/files")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec filebrowser -a 127.0.0.1 -p %d -d %s -r %s",
					port(p), shq(p.DataDir+"/filebrowser.db"), shq(p.DataDir+"/files"))
			},
		},
		Spec{
			ID:          "syncthing",
			Name:        "Syncthing",
			Summary:     "Continuous file synchronisation between phones and computers, with a web UI.",
			Category:    "files",
			Subcategory: "sync-backup",
			Website:     "https://syncthing.net",
			Source:      "https://github.com/syncthing/syncthing",
			Icon:        "refresh",
			Version:     "v2.1.7",
			Binaries:    []string{"syncthing"},
			MinRAMMB:    64,
			DefaultPort: 8384,
			StopTimeout: 30,
			EnvKey:      "SYNCTHING_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "syncthing",
				Arm64:   "https://github.com/syncthing/syncthing/releases/download/v2.1.7/syncthing-linux-arm64-v2.1.7.tar.gz",
				Amd64:   "https://github.com/syncthing/syncthing/releases/download/v2.1.7/syncthing-linux-amd64-v2.1.7.tar.gz",
				Pattern: "syncthing",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir)) },
			Run: func(p Params) string {
				return fmt.Sprintf("STNOUPGRADE=1 exec syncthing serve --home %s --gui-address 127.0.0.1:%d --no-browser --no-restart",
					shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "dufs",
			Name:        "Dufs",
			Summary:     "Ultra-lightweight file server with search, zip downloads and WebDAV (read-only by default; upload via Server → Files).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://github.com/sigoden/dufs",
			Source:      "https://github.com/sigoden/dufs",
			Icon:        "folder",
			Version:     "v0.49.0",
			Binaries:    []string{"dufs"},
			MinRAMMB:    16,
			DefaultPort: 5000,
			StopTimeout: 15,
			EnvKey:      "DUFS_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "dufs",
				Arm64:   "https://github.com/sigoden/dufs/releases/download/v0.49.0/dufs-v0.49.0-aarch64-unknown-linux-musl.tar.gz",
				Amd64:   "https://github.com/sigoden/dufs/releases/download/v0.49.0/dufs-v0.49.0-x86_64-unknown-linux-musl.tar.gz",
				Pattern: "dufs",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/files")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec dufs -b 127.0.0.1 -p %d --allow-search --allow-archive %s",
					port(p), shq(p.DataDir+"/files"))
			},
		},
		Spec{
			ID:          "cloudreve",
			Name:        "Cloudreve",
			Summary:     "Self-hosted cloud drive with sharing, previews and WebDAV (Google Drive / OneDrive / Nextcloud alternative).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://cloudreve.org",
			Source:      "https://github.com/cloudreve/Cloudreve",
			Icon:        "folder",
			Version:     "4.20.0",
			Binaries:    []string{"cloudreve"},
			MinRAMMB:    64,
			DefaultPort: 5212,
			StopTimeout: 25,
			EnvKey:      "CLOUDREVE_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "cloudreve",
				Arm64:   "https://github.com/cloudreve/Cloudreve/releases/download/4.20.0/cloudreve_4.20.0_linux_arm64.tar.gz",
				Amd64:   "https://github.com/cloudreve/Cloudreve/releases/download/4.20.0/cloudreve_4.20.0_linux_amd64.tar.gz",
				Pattern: "cloudreve",
			},
			Init: cloudreveInit,
			Run:  cloudreveRun,
		},
		Spec{
			ID:          "openlist",
			Name:        "OpenList",
			Summary:     "Unified multi-cloud file browser for local storage, S3, WebDAV, Google Drive and OneDrive (AList fork).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://oplist.org",
			Source:      "https://github.com/OpenListTeam/OpenList",
			Icon:        "folder",
			Version:     "v4.2.10",
			Binaries:    []string{"openlist"},
			MinRAMMB:    48,
			DefaultPort: 5244,
			StopTimeout: 20,
			EnvKey:      "OPENLIST_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "openlist",
				Arm64:   "https://github.com/OpenListTeam/OpenList/releases/download/v4.2.10/openlist-linux-musl-arm64.tar.gz",
				Amd64:   "https://github.com/OpenListTeam/OpenList/releases/download/v4.2.10/openlist-linux-musl-amd64.tar.gz",
				Pattern: "openlist",
			},
			Init: openlistInit,
			Run:  openlistRun,
		},
		Spec{
			ID:          "miniserve",
			Name:        "Miniserve",
			Summary:     "Tiny Rust file browser with tar/zip downloads (read-only by default; upload files via Server → Files).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://github.com/svenstaro/miniserve",
			Source:      "https://github.com/svenstaro/miniserve",
			Icon:        "folder",
			Version:     "v0.35.0",
			Binaries:    []string{"miniserve"},
			MinRAMMB:    16,
			DefaultPort: 8080,
			StopTimeout: 15,
			EnvKey:      "MINISERVE_URL",
			Artifact: Artifact{
				Mode:  InstallRaw,
				Name:  "miniserve",
				Arm64: "https://github.com/svenstaro/miniserve/releases/download/v0.35.0/miniserve-0.35.0-aarch64-unknown-linux-musl",
				Amd64: "https://github.com/svenstaro/miniserve/releases/download/v0.35.0/miniserve-0.35.0-x86_64-unknown-linux-musl",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/files")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec miniserve -i 127.0.0.1 -p %d --enable-tar --enable-zip -- %s",
					port(p), shq(p.DataDir+"/files"))
			},
		},
		Spec{
			ID:          "sftpgo",
			Name:        "SFTPGo",
			Summary:     "Full-featured HTTP/WebDAV/SFTP file server with web admin and client UI on SQLite.",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://sftpgo.com",
			Source:      "https://github.com/drakkan/sftpgo",
			Icon:        "folder",
			Version:     "v2.8.0",
			Binaries:    []string{"sftpgo"},
			MinRAMMB:    48,
			DefaultPort: 8080,
			StopTimeout: 25,
			HealthPath:  "/healthz",
			EnvKey:      "SFTPGO_URL",
			Artifact: Artifact{
				Mode:    InstallTree,
				Name:    "sftpgo",
				Arm64:   "https://github.com/drakkan/sftpgo/releases/download/v2.8.0/sftpgo_v2.8.0_linux_arm64.tar.xz",
				Amd64:   "https://github.com/drakkan/sftpgo/releases/download/v2.8.0/sftpgo_v2.8.0_linux_x86_64.tar.xz",
				Pattern: "sftpgo",
			},
			Init: func(p Params) string {
				return fmt.Sprintf(`mkdir -p %s %s
TREE="${PHLEET_STATE_DIR:-$HOME/.phleet}/services/sftpgo"
for d in templates static; do
  if [ -d "$TREE/$d" ] && [ ! -e %[2]s/$d ]; then
    ln -s "$TREE/$d" %[2]s/$d 2>/dev/null || cp -a "$TREE/$d" %[2]s/$d
  fi
done
`, shq(p.DataDir+"/data"), shq(p.DataDir+"/config"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("SFTPGO_HTTPD__BINDINGS__0__ADDRESS=127.0.0.1 SFTPGO_HTTPD__BINDINGS__0__PORT=%d SFTPGO_SFTPD__BINDINGS__0__PORT=0 SFTPGO_DATA_PROVIDER__DRIVER=sqlite SFTPGO_DATA_PROVIDER__NAME=%s SFTPGO_DATA_PROVIDER__CREATE_DEFAULT_ADMIN=1 SFTPGO_DEFAULT_ADMIN_USERNAME=%s SFTPGO_DEFAULT_ADMIN_PASSWORD=%s exec sftpgo serve -c %s -l %s",
					port(p), shq(p.DataDir+"/data/sftpgo.db"), shq(p.User), shq(p.Password), shq(p.DataDir+"/config"), shq(p.DataDir+"/sftpgo.log"))
			},
		},
		Spec{
			ID:          "pairdrop",
			Name:        "PairDrop",
			Summary:     "Local AirDrop-style peer-to-peer file sharing over WebRTC (container runtime required).",
			Category:    "files",
			Subcategory: "sharing",
			Website:     "https://pairdrop.net",
			Source:      "https://github.com/schlagmichdoch/PairDrop",
			Icon:        "share",
			Version:     "1.11.3",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "PAIRDROP_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pairdrop",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/pairdrop:1.11.3",
				ContainerPort: 3000,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT":        strconv.Itoa(port(p)),
						"WS_FALLBACK": "true",
					}
				},
			},
		},
		Spec{
			ID:          "cyberchef",
			Name:        "CyberChef",
			Summary:     "GCHQ's cyber Swiss Army knife for encryption, encoding, compression and data/file analysis (100% client-side).",
			Category:    "files",
			Subcategory: "converters-tools",
			Website:     "https://gchq.github.io/CyberChef/",
			Source:      "https://github.com/gchq/CyberChef",
			Icon:        "wrench",
			Version:     "v11.7.0",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "CYBERCHEF_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "cyberchef",
				StaticURL: "https://github.com/gchq/CyberChef/releases/download/v11.7.0/CyberChef_2380912b8dc8bff57db7bee5826f03ce1ea9cbba.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "ittools",
			Name:        "IT-Tools",
			Summary:     "Collection of 100+ client-side developer, text, crypto, image and file utilities (zero phone CPU/RAM).",
			Category:    "files",
			Subcategory: "converters-tools",
			Website:     "https://sharevb-it-tools.vercel.app",
			Source:      "https://github.com/sharevb/it-tools",
			Icon:        "wrench",
			Version:     "v2026.11.22",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "ITTOOLS_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "ittools",
				StaticURL: "https://github.com/sharevb/it-tools/releases/download/v2026.11.22/it-tools-2026.11.22.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "convertx",
			Name:        "ConvertX",
			Summary:     "Self-hosted universal file converter supporting 1,000+ image, video, audio, PDF, 3D and document formats (container runtime required).",
			Category:    "files",
			Subcategory: "converters-tools",
			Website:     "https://github.com/C4illin/ConvertX",
			Source:      "https://github.com/C4illin/ConvertX",
			Icon:        "refresh",
			Version:     "main",
			Runtime:     "container",
			MinRAMMB:    256,
			DefaultPort: 3000,
			StopTimeout: 30,
			EnvKey:      "CONVERTX_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "convertx",
			},
			Container: &ContainerSpec{
				Image:         "c4illin/convertx:main",
				ContainerPort: 3000,
				DataMount:     "/app/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT":         strconv.Itoa(port(p)),
						"JWT_SECRET":   p.Password,
						"HTTP_ALLOWED": "true",
					}
				},
			},
		},
		Spec{
			ID:          "pingvinshare",
			Name:        "Pingvin Share",
			Summary:     "Self-hosted file sharing platform with expiring links, passwords and reverse shares (WeTransfer alternative; container runtime required).",
			Category:    "files",
			Subcategory: "sharing",
			Website:     "https://stonith404.github.io/pingvin-share/",
			Source:      "https://github.com/stonith404/pingvin-share",
			Icon:        "share",
			Version:     "v1.13.0",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 3000,
			StopTimeout: 30,
			EnvKey:      "PINGVINSHARE_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pingvinshare",
			},
			Container: &ContainerSpec{
				Image:         "stonith404/pingvin-share:v1.13.0",
				ContainerPort: 3000,
				DataMount:     "/opt/app/backend/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "dumbdrop",
			Name:        "DumbDrop",
			Summary:     "Simple drag-and-drop file upload box with clean web UI (container runtime required).",
			Category:    "files",
			Subcategory: "sharing",
			Website:     "https://github.com/DumbWareio/DumbDrop",
			Source:      "https://github.com/DumbWareio/DumbDrop",
			Icon:        "upload",
			Version:     "latest",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 3000,
			StopTimeout: 20,
			EnvKey:      "DUMBDROP_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "dumbdrop",
			},
			Container: &ContainerSpec{
				Image:         "dumbwareio/dumbdrop:latest",
				ContainerPort: 3000,
				DataMount:     "/app/uploads",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
		Spec{
			ID:          "gokapi",
			Name:        "Gokapi",
			Summary:     "Self-hosted expiring file sharing server with download limits and API (Firefox Send alternative).",
			Category:    "files",
			Subcategory: "sharing",
			Website:     "https://gokapi.readthedocs.io",
			Source:      "https://github.com/Forceu/Gokapi",
			Icon:        "share",
			Version:     "v2.2.4",
			Binaries:    []string{"gokapi"},
			MinRAMMB:    32,
			DefaultPort: 53842,
			StopTimeout: 20,
			EnvKey:      "GOKAPI_URL",
			Artifact: Artifact{
				Mode:    InstallZip,
				Name:    "gokapi",
				Arm64:   "https://github.com/Forceu/Gokapi/releases/download/v2.2.4/gokapi-2.2.4_linux-arm64.zip",
				Amd64:   "https://github.com/Forceu/Gokapi/releases/download/v2.2.4/gokapi-2.2.4_linux-amd64.zip",
				Pattern: "gokapi*",
			},
			Init: func(p Params) string {
				return fmt.Sprintf("mkdir -p %s %s\n", shq(p.DataDir+"/data"), shq(p.DataDir+"/config"))
			},
			Run: func(p Params) string {
				return fmt.Sprintf("GOKAPI_PORT=%d GOKAPI_DATA_DIR=%s GOKAPI_CONFIG_DIR=%s exec gokapi",
					port(p), shq(p.DataDir+"/data"), shq(p.DataDir+"/config"))
			},
		},
		Spec{
			ID:          "rest-server",
			Name:        "Restic REST Server",
			Summary:     "High-performance REST backend for encrypted Restic backups (binds loopback; add htpasswd before exposing publicly).",
			Category:    "files",
			Subcategory: "sync-backup",
			Website:     "https://github.com/restic/rest-server",
			Source:      "https://github.com/restic/rest-server",
			Icon:        "folder",
			Version:     "v0.15.0",
			Binaries:    []string{"rest-server"},
			MinRAMMB:    16,
			DefaultPort: 8000,
			StopTimeout: 20,
			EnvKey:      "RESTIC_REST_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "rest-server",
				Arm64:   "https://github.com/restic/rest-server/releases/download/v0.15.0/rest-server_0.15.0_linux_arm64.tar.gz",
				Amd64:   "https://github.com/restic/rest-server/releases/download/v0.15.0/rest-server_0.15.0_linux_amd64.tar.gz",
				Pattern: "rest-server",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/repos")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec rest-server --listen 127.0.0.1:%d --path %s --no-auth",
					port(p), shq(p.DataDir+"/repos"))
			},
		},
		Spec{
			ID:          "versitygw",
			Name:        "VersityGW",
			Summary:     "Fast, lightweight S3-compatible object storage gateway backed by local POSIX directories (MinIO alternative).",
			Category:    "files",
			Subcategory: "sync-backup",
			Website:     "https://github.com/versity/versitygw",
			Source:      "https://github.com/versity/versitygw",
			Icon:        "folder",
			Version:     "v1.12.0",
			Binaries:    []string{"versitygw"},
			MinRAMMB:    32,
			DefaultPort: 7070,
			StopTimeout: 20,
			EnvKey:      "VERSITYGW_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "versitygw",
				Arm64:   "https://github.com/versity/versitygw/releases/download/v1.12.0/versitygw_v1.12.0_Linux_arm64.tar.gz",
				Amd64:   "https://github.com/versity/versitygw/releases/download/v1.12.0/versitygw_v1.12.0_Linux_x86_64.tar.gz",
				Pattern: "versitygw",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec versitygw --access %s --secret %s --port 127.0.0.1:%d posix %s",
					shq(p.User), shq(p.Password), port(p), shq(p.DataDir+"/data"))
			},
		},
		Spec{
			ID:          "webdav",
			Name:        "WebDAV Server",
			Summary:     "Tiny, fast Go WebDAV server with YAML config for mounting files on phones, macOS, Windows and Linux.",
			Category:    "files",
			Subcategory: "sync-backup",
			Website:     "https://github.com/hacdias/webdav",
			Source:      "https://github.com/hacdias/webdav",
			Icon:        "folder",
			Version:     "v6.0.2",
			Binaries:    []string{"webdav"},
			MinRAMMB:    16,
			DefaultPort: 6065,
			StopTimeout: 15,
			EnvKey:      "WEBDAV_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "webdav",
				Arm64:   "https://github.com/hacdias/webdav/releases/download/v6.0.2/linux-arm64-webdav.tar.gz",
				Amd64:   "https://github.com/hacdias/webdav/releases/download/v6.0.2/linux-amd64-webdav.tar.gz",
				Pattern: "webdav",
			},
			Init: webdavInit,
			Run:  webdavRun,
		},
		Spec{
			ID:          "tusd",
			Name:        "tusd",
			Summary:     "Official reference server for resumable file uploads using the tus HTTP protocol.",
			Category:    "files",
			Subcategory: "sync-backup",
			Website:     "https://tus.io",
			Source:      "https://github.com/tus/tusd",
			Icon:        "folder",
			Version:     "v2.10.4",
			Binaries:    []string{"tusd"},
			MinRAMMB:    24,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "TUSD_URL",
			Artifact: Artifact{
				Mode:    InstallTarGz,
				Name:    "tusd",
				Arm64:   "https://github.com/tus/tusd/releases/download/v2.10.4/tusd_linux_arm64.tar.gz",
				Amd64:   "https://github.com/tus/tusd/releases/download/v2.10.4/tusd_linux_amd64.tar.gz",
				Pattern: "tusd",
			},
			Init: func(p Params) string { return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/uploads")) },
			Run: func(p Params) string {
				return fmt.Sprintf("exec tusd -host 127.0.0.1 -port %d -upload-dir %s",
					port(p), shq(p.DataDir+"/uploads"))
			},
		},
		Spec{
			ID:          "copyparty",
			Name:        "copyparty",
			Summary:     "Swiss-army portable file server with resumable uploads, WebDAV, deduplication and media thumbnails (container runtime required).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://github.com/9001/copyparty",
			Source:      "https://github.com/9001/copyparty",
			Icon:        "folder",
			Version:     "1.20.29",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 3923,
			StopTimeout: 20,
			EnvKey:      "COPYPARTY_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "copyparty",
			},
			Container: &ContainerSpec{
				Image:         "copyparty/ac:1.20.29",
				ContainerPort: 3923,
				DataMount:     "/w",
			},
		},
		Spec{
			ID:          "transmission",
			Name:        "Transmission",
			Summary:     "Fast, lightweight BitTorrent client with a clean built-in web interface (container runtime required).",
			Category:    "files",
			Subcategory: "downloaders",
			Website:     "https://transmissionbt.com",
			Source:      "https://github.com/transmission/transmission",
			Icon:        "folder",
			Version:     "4.1.5",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 9091,
			StopTimeout: 25,
			EnvKey:      "TRANSMISSION_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "transmission",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/transmission:4.1.5",
				ContainerPort: 9091,
				DataMount:     "/config",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"USER": p.User,
						"PASS": p.Password,
					}
				},
			},
		},
		Spec{
			ID:          "qbittorrent",
			Name:        "qBittorrent",
			Summary:     "Feature-rich BitTorrent client with web UI, RSS downloader and sequential downloads (container runtime required).",
			Category:    "files",
			Subcategory: "downloaders",
			Website:     "https://www.qbittorrent.org",
			Source:      "https://github.com/qbittorrent/qBittorrent",
			Icon:        "folder",
			Version:     "5.3.2",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8080,
			StopTimeout: 25,
			EnvKey:      "QBITTORRENT_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "qbittorrent",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/qbittorrent:5.3.2",
				ContainerPort: 8080,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "nzbget",
			Name:        "NZBGet",
			Summary:     "Efficient, low-memory Usenet downloader written in C++ with a web UI (container runtime required).",
			Category:    "files",
			Subcategory: "downloaders",
			Website:     "https://nzbget.com",
			Source:      "https://github.com/nzbgetcom/nzbget",
			Icon:        "folder",
			Version:     "26.3.20261225",
			Runtime:     "container",
			MinRAMMB:    48,
			DefaultPort: 6789,
			StopTimeout: 20,
			EnvKey:      "NZBGET_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "nzbget",
			},
			Container: &ContainerSpec{
				Image:         "linuxserver/nzbget:26.3.20261225",
				ContainerPort: 6789,
				DataMount:     "/config",
			},
		},
		Spec{
			ID:          "filegator",
			Name:        "FileGator",
			Summary:     "Modern multi-user web file manager with zip, previews and permissions (container runtime required).",
			Category:    "files",
			Subcategory: "managers",
			Website:     "https://filegator.io",
			Source:      "https://github.com/filegator/filegator",
			Icon:        "folder",
			Version:     "v8.2.0",
			Runtime:     "container",
			MinRAMMB:    64,
			DefaultPort: 8080,
			StopTimeout: 20,
			EnvKey:      "FILEGATOR_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "filegator",
			},
			Container: &ContainerSpec{
				Image:         "filegator/filegator:v8.2.0",
				ContainerPort: 8080,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"FILEGATOR_ADMIN_PASSWORD": p.Password,
					}
				},
			},
		},
	)
}

func webdavInit(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  HASH="$(printf '%%s\n' %[5]s | webdav bcrypt)"
  cat > %[2]s <<EOF
address: 127.0.0.1
port: %[3]d
directory: %[1]s
users:
  - username: %[4]q
    password: "{bcrypt}$HASH"
    permissions: CRUD
EOF
fi
`, shq(p.DataDir+"/data"), shq(cfg), port(p), p.User, p.Password)
}

func webdavRun(p Params) string {
	cfg := p.DataDir + "/config.yml"
	return fmt.Sprintf("sed -i 's|^port: [0-9]*|port: %d|' %s 2>/dev/null || true; exec webdav --config %s",
		port(p), shq(cfg), shq(cfg))
}

func cloudreveInit(p Params) string {
	cfg := p.DataDir + "/conf.ini"
	return fmt.Sprintf(`mkdir -p %[1]s
if [ ! -f %[2]s ]; then
  cat > %[2]s <<EOF
[System]
Mode = master
Listen = 127.0.0.1:%[3]d
EOF
fi
`, shq(p.DataDir+"/data"), shq(cfg), port(p))
}

func cloudreveRun(p Params) string {
	cfg := p.DataDir + "/conf.ini"
	return fmt.Sprintf("sed -i 's|^Listen = .*|Listen = 127.0.0.1:%d|' %s 2>/dev/null || true; exec cloudreve -c %s",
		port(p), shq(cfg), shq(cfg))
}

func openlistInit(p Params) string {
	cfg := p.DataDir + "/config.json"
	return fmt.Sprintf(`mkdir -p %[1]s %[2]s %[3]s
if [ ! -f %[4]s ]; then
  cat > %[4]s <<EOF
{
  "force": false,
  "site_url": "",
  "cdn": "",
  "jwt_secret": %[5]q,
  "token_expires_in": 48,
  "database": {
    "type": "sqlite3",
    "db_file": %[6]q,
    "table_prefix": "x_"
  },
  "scheme": {
    "address": "127.0.0.1",
    "http_port": %[7]d,
    "https_port": -1,
    "force_https": false
  },
  "temp_dir": %[1]q,
  "bleve_dir": %[3]q,
  "log": {
    "enable": true,
    "name": %[8]q,
    "max_size": 10,
    "max_backups": 3,
    "max_age": 14,
    "compress": false
  }
}
EOF
fi
`, shq(p.DataDir+"/temp"), shq(p.DataDir+"/log"), shq(p.DataDir+"/bleve"), shq(cfg), p.Password, p.DataDir+"/data.db", port(p), p.DataDir+"/log/log.log")
}

func openlistRun(p Params) string {
	return fmt.Sprintf("exec openlist server --data %s --config %s",
		shq(p.DataDir), shq(p.DataDir+"/config.json"))
}
