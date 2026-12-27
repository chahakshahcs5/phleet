package svccatalog

import "fmt"

func init() {
	register(
		Spec{
			ID:          "filebrowser",
			Name:        "Filebrowser",
			Summary:     "Web file manager with uploads, sharing and a built-in editor. Files live under the service data directory.",
			Category:    "files",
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
				return fmt.Sprintf("exec syncthing serve --home %s --gui-address 127.0.0.1:%d --no-browser --no-restart",
					shq(p.DataDir), port(p))
			},
		},
		Spec{
			ID:          "dufs",
			Name:        "Dufs",
			Summary:     "Ultra-lightweight file server with search, zip downloads and WebDAV (read-only by default; upload via Server → Files).",
			Category:    "files",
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
	)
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
