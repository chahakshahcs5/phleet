package engines

import (
	"fmt"
	"strings"

	"phleet/internal/engines/svccatalog"
)

// Self-hosted applications are defined declaratively by category under
// internal/engines/svccatalog/ and wired into the engine registry here.
func init() {
	for _, spec := range svccatalog.All() {
		registry[spec.ID] = buildService(spec)
	}
}

func buildService(spec svccatalog.Spec) *Engine {
	runtime := spec.Runtime
	if runtime == "" {
		switch spec.Artifact.Mode {
		case svccatalog.InstallStatic:
			runtime = "static"
		case svccatalog.InstallContainer:
			runtime = "container"
		}
	}
	var extraPorts []ExtraPort
	if len(spec.ExtraPorts) > 0 {
		extraPorts = make([]ExtraPort, len(spec.ExtraPorts))
		for i, ep := range spec.ExtraPorts {
			extraPorts[i] = ExtraPort{Port: ep.Port, Proto: ep.Proto, Label: ep.Label}
		}
	}
	e := &Engine{
		ID:            spec.ID,
		Name:          spec.Name,
		Kind:          KindService,
		Summary:       spec.Summary,
		Service:       true,
		Category:      spec.Category,
		Subcategory:   spec.Subcategory,
		Website:       spec.Website,
		Source:        spec.Source,
		Icon:          spec.Icon,
		Version:       spec.Version,
		Runtime:       runtime,
		COOPCOEP:      spec.COOPCOEP,
		ExtraPorts:    extraPorts,
		ConfigFields:  spec.ConfigFields,
		ConfigFiles:   spec.ConfigFiles,
		HealthPath:    spec.HealthPath,
		Ingress:       !spec.NoIngress,
		Requires:      spec.Requires,
		Binaries:      spec.Binaries,
		MinRAMMB:      spec.MinRAMMB,
		CustomInstall: true,
		NoBackup:      spec.NoBackup,
		RestoreStop:   !spec.NoBackup,
		Replication:   "none",
		DefaultPort:   spec.DefaultPort,
		StopSignal:    "TERM",
		StopTimeout:   spec.StopTimeout,
		Init:          adaptParams(spec.Init),
		Run:           adaptParams(spec.Run),
		Health:        func(Params) string { return "" },
		PostStart:     func(Params) string { return "" },
		Env:           serviceEnv(spec.EnvKey),
		Install:       buildInstall(spec.Artifact),
	}
	if runtime == "static" {
		art := spec.Artifact
		e.Binaries = nil
		e.MinRAMMB = 0
		e.Install = nil
		e.Init = func(p Params) string { return staticBundleInit(art, p) }
		e.Run = func(Params) string { return "" }
	} else if runtime == "container" && spec.Container != nil {
		cs := spec.Container
		e.ContainerImage = cs.Image
		e.ContainerPort = cs.ContainerPort
		e.Binaries = nil
		e.Install = func(Params) string { return ContainerRuntimeInstallScript() }
		customInit := adaptParams(spec.Init)
		e.Init = func(p Params) string {
			script := containerPullScript(cs, p)
			if customInit != nil {
				if extra := strings.TrimSpace(customInit(p)); extra != "" {
					script += "\n" + extra
				}
			}
			return script
		}
		e.Run = func(p Params) string { return containerRunScript(cs, p) }
	}
	if spec.HealthPath != "" {
		e.Health = httpHealth(spec.HealthPath)
	}
	if !spec.NoBackup {
		e.Backup = tarBackup
		e.Restore = tarRestore
	}
	return e
}

func adaptParams(fn func(svccatalog.Params) string) func(Params) string {
	if fn == nil {
		return func(Params) string { return "" }
	}
	return func(p Params) string {
		return fn(svccatalog.Params{
			DataDir:       p.DataDir,
			Port:          p.Port,
			User:          p.User,
			Password:      p.Password,
			Database:      p.Database,
			Superuser:     p.Superuser,
			SuperPassword: p.SuperPassword,
			Options:       p.Options,
		})
	}
}

func buildInstall(a svccatalog.Artifact) func(Params) string {
	if a.Mode == svccatalog.InstallTree {
		return treeInstall(treeBinary{
			name:    a.Name,
			arm64:   a.Arm64,
			amd64:   a.Amd64,
			pattern: a.Pattern,
			zip:     a.Pattern == "vikunja*" || len(a.Arm64) > 4 && a.Arm64[len(a.Arm64)-4:] == ".zip",
			xz:      strings.HasSuffix(a.Amd64, ".tar.xz"),
		})
	}
	return staticInstall(staticBinary{
		name:    a.Name,
		arm64:   a.Arm64,
		amd64:   a.Amd64,
		pattern: a.Pattern,
		zip:     a.Mode == svccatalog.InstallZip,
		gz:      a.Mode == svccatalog.InstallGz,
		xz:      a.Mode == svccatalog.InstallTarXz,
		raw:     a.Mode == svccatalog.InstallRaw,
	})
}

// treeBinary installs a whole release tree (binary + frontend assets) under
// $PHLEET_STATE_DIR/services/<name> and leaves a small wrapper in bin/. This is
// for apps like Vikunja or ezBookkeeping whose web UI is not embedded.
type treeBinary struct {
	name    string
	arm64   string
	amd64   string
	pattern string
	zip     bool
	xz      bool
}

func treeInstall(t treeBinary) func(Params) string {
	extract := "tar -xzf archive\ncp -a ./* \"$TREE\"/ 2>/dev/null || true"
	if t.xz {
		extract = "tar -xJf archive\ncp -a ./* \"$TREE\"/ 2>/dev/null || true"
	}
	if t.zip {
		extract = fmt.Sprintf(`if ! command -v unzip >/dev/null 2>&1 && command -v pkg >/dev/null 2>&1; then
  pkg install -y unzip >/dev/null 2>&1 || true
fi
command -v unzip >/dev/null 2>&1 || { echo "unzip is required to install %s"; exit 1; }
unzip -q archive
cp -a ./* "$TREE"/ 2>/dev/null || true`, t.name)
	}
	return func(Params) string {
		return fmt.Sprintf(`set -eu
BIN="${PHLEET_STATE_DIR:-$HOME/.phleet}/bin"
TREE="${PHLEET_STATE_DIR:-$HOME/.phleet}/services/%[1]s"
find_src() {
  SRC="$(find "$TREE" -type f -name %[5]s ! -name '*.sha256' ! -name '*.asc' ! -name '*.sigstore.json' -perm -111 | awk '{ print length($0) "\t" $0 }' | sort -n | head -n 1 | cut -f2-)"
  if [ -z "$SRC" ]; then
    SRC="$(find "$TREE" -type f -name %[5]s ! -name '*.sha256' ! -name '*.asc' ! -name '*.sigstore.json' | awk '{ print length($0) "\t" $0 }' | sort -n | head -n 1 | cut -f2-)"
  fi
  printf '%%s\n' "$SRC"
}
write_wrapper() {
  chmod 755 "$1"
  cat > "$BIN/%[1]s" <<EOF
#!/bin/sh
cd "$(dirname "$1")" || exit 1
exec "$1" "\$@"
EOF
  chmod 755 "$BIN/%[1]s"
}
if [ -x "$BIN/%[1]s" ] && [ -d "$TREE" ]; then exit 0; fi
mkdir -p "$BIN" "$TREE"
SRC="$(find_src)"
if [ -n "$SRC" ]; then write_wrapper "$SRC"; exit 0; fi
case "$(uname -m)" in
  aarch64|arm64) URL=%[2]s ;;
  x86_64|amd64) URL=%[3]s ;;
  *) echo "unsupported architecture for %[1]s"; exit 1 ;;
esac
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM
cd "$TMP"
curl -fsSL --connect-timeout 15 --max-time 150 --retry 3 --retry-delay 2 --retry-all-errors --http1.1 "$URL" -o archive
%[4]s
SRC="$(find_src)"
[ -n "$SRC" ] || { echo "%[1]s binary not found in archive"; exit 1; }
write_wrapper "$SRC"
`, t.name, shq(t.arm64), shq(t.amd64), extract, shq(t.pattern))
	}
}

func serviceEnv(key string) func(Params) map[string]string {
	return func(p Params) map[string]string {
		return map[string]string{key: fmt.Sprintf("http://127.0.0.1:%d", port(p))}
	}
}
