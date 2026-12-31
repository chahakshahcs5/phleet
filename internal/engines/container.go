package engines

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"

	"phleet/internal/engines/svccatalog"
)

// ContainerName returns the deterministic container name used for a workload.
func ContainerName(p Params) string { return containerName(p) }

func containerName(p Params) string {
	base := strings.TrimSpace(p.Slug)
	if base == "" {
		base = strings.TrimSpace(p.AddonID)
	}
	if base == "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(p.DataDir))
		base = fmt.Sprintf("dir-%x", h.Sum32())
	}
	var b strings.Builder
	for _, r := range base {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-.")
	if name == "" {
		name = "container"
	}
	return "phleet-" + name
}

// staticBundleInit downloads and extracts a static/WASM web distribution into
// p.DataDir/www. If the archive wraps everything inside a single top-level
// directory (such as dist/ or CyberChef_*/), that directory is flattened so
// index.html lands at www/index.html.
func staticBundleInit(a svccatalog.Artifact, p Params) string {
	url := a.StaticURL
	if url == "" {
		url = a.Amd64
	}
	extract := "tar -xzf archive -C \"$EXTRACT\""
	if a.StaticZip {
		extract = `if ! command -v unzip >/dev/null 2>&1 && command -v pkg >/dev/null 2>&1; then
  pkg install -y unzip >/dev/null 2>&1 || true
fi
command -v unzip >/dev/null 2>&1 || { echo "unzip is required to extract static bundle"; exit 1; }
unzip -q archive -d "$EXTRACT"`
	}
	return fmt.Sprintf(`set -eu
WWW=%[1]s
TMP="$(mktemp -d)"
EXTRACT="$TMP/ext"
trap 'rm -rf "$TMP"' EXIT INT TERM
mkdir -p "$EXTRACT" "$WWW"
curl -fsSL --connect-timeout 15 --max-time 150 --retry 3 --retry-delay 2 --retry-all-errors --http1.1 %[2]s -o "$TMP/archive"
cd "$TMP"
%[3]s
if [ -f "$EXTRACT/index.html" ]; then
  SRC="$EXTRACT"
else
  # Flatten a single wrapper directory when present (e.g. dist/ or repo-ver/).
  TOP="$(find "$EXTRACT" -mindepth 1 -maxdepth 1 -type d | head -n 1)"
  COUNT="$(find "$EXTRACT" -mindepth 1 -maxdepth 1 | wc -l)"
  if [ "$COUNT" -eq 1 ] && [ -n "$TOP" ] && [ -d "$TOP" ]; then
    SRC="$TOP"
  else
    SRC="$EXTRACT"
  fi
fi
# Some bundles nest the web root (e.g. o3dv/index.html) beside README/LICENSE.
if [ ! -f "$SRC/index.html" ]; then
  NESTED="$(find "$EXTRACT" -type f -name index.html | head -n 1)"
  if [ -n "$NESTED" ]; then
    SRC="$(dirname "$NESTED")"
  fi
fi
cp -a "$SRC"/. "$WWW"/
# Ensure there is an index.html when an app ships e.g. CyberChef_vX.Y.Z.html or web/viewer.html (PDF.js).
if [ ! -f "$WWW/index.html" ]; then
  if [ -f "$WWW/web/viewer.html" ]; then
    printf '<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=web/viewer.html"><title>Viewer</title>\n' > "$WWW/index.html"
  else
    ALT="$(find "$WWW" -maxdepth 1 -type f -name '*.html' | head -n 1)"
    if [ -n "$ALT" ]; then
      cp "$ALT" "$WWW/index.html"
    fi
  fi
fi
`, shq(p.DataDir+"/www"), shq(url), extract)
}

// ContainerRuntimeInstallScript installs the best OCI container runtime for
// the device on demand when none is present yet:
//   - Rooted Android / Linux: static ruri (v3.9.5) + rurima (v0.9.2)
//   - Non-root Termux / Linux: proot + udocker (1.3.17 pure-Python tarball)
func ContainerRuntimeInstallScript() string {
	return `set -eu
BIN="${PHLEET_STATE_DIR:-$HOME/.phleet}/bin"
mkdir -p "$BIN"
if [ "$(id -u)" = "0" ] && command -v ruri >/dev/null 2>&1 && command -v rurima >/dev/null 2>&1 && command -v file >/dev/null 2>&1 && command -v jq >/dev/null 2>&1; then
  exit 0
fi
if command -v udocker >/dev/null 2>&1; then
  udocker install >/dev/null 2>&1 || true
  exit 0
fi
if command -v docker >/dev/null 2>&1 || command -v podman >/dev/null 2>&1; then
  exit 0
fi
if [ "$(id -u)" = "0" ]; then
  if command -v apt-get >/dev/null 2>&1 && { ! command -v file >/dev/null 2>&1 || ! command -v jq >/dev/null 2>&1; }; then
    echo "installing rurima dependencies (file, jq)..."
    DEBIAN_FRONTEND=noninteractive apt-get update -qq || true
    DEBIAN_FRONTEND=noninteractive apt-get install -y file jq curl tar || true
  fi
  if command -v ruri >/dev/null 2>&1 && command -v rurima >/dev/null 2>&1; then
    exit 0
  fi
  case "$(uname -m)" in
    aarch64|arm64)
      RURI_URL='https://github.com/RuriOSS/ruri/releases/download/v3.9.5/aarch64.tar'
      RURIMA_URL='https://github.com/RuriOSS/rurima/releases/download/v0.9.2/aarch64.tar'
      ;;
    x86_64|amd64)
      RURI_URL='https://github.com/RuriOSS/ruri/releases/download/v3.9.5/x86_64.tar'
      RURIMA_URL='https://github.com/RuriOSS/rurima/releases/download/v0.9.2/x86_64.tar'
      ;;
    *) echo "unsupported architecture for ruri/rurima"; exit 1 ;;
  esac
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT INT TERM
  cd "$TMP"
  echo "installing ruri v3.9.5..."
  curl -fsSL --connect-timeout 15 --max-time 120 --retry 3 "$RURI_URL" -o ruri.tar
  mkdir -p ruri_ext && tar -xf ruri.tar -C ruri_ext
  RURI_SRC="$(find ruri_ext -type f -name ruri | head -n 1)"
  [ -n "$RURI_SRC" ] || { echo "ruri binary not found in archive"; exit 1; }
  cp "$RURI_SRC" "$BIN/ruri.tmp" && chmod 755 "$BIN/ruri.tmp" && mv -f "$BIN/ruri.tmp" "$BIN/ruri"
  echo "installing rurima v0.9.2..."
  curl -fsSL --connect-timeout 15 --max-time 120 --retry 3 "$RURIMA_URL" -o rurima.tar
  mkdir -p rurima_ext && tar -xf rurima.tar -C rurima_ext
  RURIMA_SRC="$(find rurima_ext -type f -name rurima | head -n 1)"
  [ -n "$RURIMA_SRC" ] || { echo "rurima binary not found in archive"; exit 1; }
  cp "$RURIMA_SRC" "$BIN/rurima.tmp" && chmod 755 "$BIN/rurima.tmp" && mv -f "$BIN/rurima.tmp" "$BIN/rurima"
  exit 0
fi
if command -v pkg >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  dpkg --force-confdef --force-confold --configure -a >/dev/null 2>&1 || true
  apt-get -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install -y proot python curl tar \
    || { apt-get update -qq || true; apt-get -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install -y proot python curl tar || pkg install -y proot python curl tar; }
  # Termux ships a patched udocker package (optional fallback to tarball below).
  apt-get -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install -y udocker || true
  if command -v udocker >/dev/null 2>&1; then
    udocker install || true
    exit 0
  fi
fi
command -v python3 >/dev/null 2>&1 || { echo "python3 is required for udocker"; exit 1; }
command -v proot >/dev/null 2>&1 || { echo "proot is required for udocker on non-root phones (install once as root: apt-get install -y proot)"; exit 1; }
UDOCKER_DIR="${PHLEET_STATE_DIR:-$HOME/.phleet}/udocker"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM
echo "installing udocker 1.3.17..."
curl -fsSL --connect-timeout 15 --max-time 120 --retry 3 'https://github.com/indigo-dc/udocker/releases/download/1.3.17/udocker-1.3.17.tar.gz' -o "$TMP/udocker.tar.gz"
rm -rf "$UDOCKER_DIR" && mkdir -p "$UDOCKER_DIR"
tar -xzf "$TMP/udocker.tar.gz" -C "$UDOCKER_DIR" --strip-components=1
cat > "$BIN/udocker" <<EOF
#!/bin/sh
export PYTHONPATH="$UDOCKER_DIR\${PYTHONPATH:+:\$PYTHONPATH}"
export UDOCKER_USE_PROOT_EXECUTABLE="\$(command -v proot 2>/dev/null || true)"
exec python3 -m udocker.maincmd "\$@"
EOF
chmod 755 "$BIN/udocker"
"$BIN/udocker" install || true
`
}

// containerPullScript installs/pulls an OCI image using the best available
// container runtime on the device:
//   - rurima + ruri when running as root (near-native kernel namespaces, no PRoot)
//   - udocker (with Termux proot) when running non-root
//   - docker / podman on standard Linux hosts or VMs
func containerPullScript(c *svccatalog.ContainerSpec, p Params) string {
	dataMount := c.DataMount
	if dataMount == "" {
		dataMount = "/data"
	}
	hostData := p.DataDir + "/data"
	rootfs := p.DataDir + "/rootfs"
	return fmt.Sprintf(`set -eu
IMAGE=%[1]s
HOST_DATA=%[2]s
ROOTFS=%[3]s
MOUNT=%[4]s
mkdir -p "$HOST_DATA"
chmod 0777 "$HOST_DATA" 2>/dev/null || true
case "$(uname -m)" in
  aarch64|arm64) ARCH=arm64 ;;
  x86_64|amd64) ARCH=amd64 ;;
  *) echo "unsupported architecture for container image"; exit 1 ;;
esac
if [ "$(id -u)" = "0" ] && command -v rurima >/dev/null 2>&1 && command -v ruri >/dev/null 2>&1; then
  rm -rf "$ROOTFS"
  RURI_CFG=%[9]s
  PULL_LOG="$RURI_CFG.pull.log"
  rurima pull -d -a "$ARCH" "$IMAGE" "$ROOTFS" > "$PULL_LOG" 2>&1 || { cat "$PULL_LOG"; exit 1; }
  cat "$PULL_LOG"
  awk -v opts="$RURI_CFG.opts" -v ent="$RURI_CFG.entry" -v cmd="$RURI_CFG.cmd" '
  function shq(s){ gsub(/\047/, "\047\\\047\047", s); return "\047" s "\047" }
  function trim(s){ sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s); return s }
  function tokens(s, f,   n,i,p){ n=split(trim(s), p, /[ \t]+/); for(i=1;i<=n;i++) if(p[i]!="") printf "%%s ", shq(p[i]) > f }
  BEGIN { printf "" > opts; printf "" > ent; printf "" > cmd; incfg=0; state="" }
  {
    line=$0
    sub(/\015$/, "", line)
    gsub(/\033\[[0-9;]*[A-Za-z]/, "", line)
  }
  /^Config:/ { incfg=1; next }
  incfg && /^Run with ruri:/ { incfg=0; next }
  incfg && /^  Workdir:/ { state="wd"; next }
  incfg && /^  Env:/ { state="env"; next }
  incfg && /^  Command:/ { state="cmd"; next }
  incfg && /^  Entrypoint:/ { state="ent"; next }
  incfg && /^    / {
    val = substr(line, 5)
    if (state == "cmd" || state == "ent") {
      if (trim(val) == "NULL") next
    }
    if (state == "wd") {
      val = trim(val)
      if (val != "NULL" && val != "") printf " -W %%s", shq(val) > opts
    } else if (state == "env") {
      pos = index(val, " = ")
      if (pos > 0) {
        k = trim(substr(val, 1, pos - 1))
        v = trim(substr(val, pos + 3))
        printf " -e %%s %%s", shq(k), shq(v) > opts
      }
    } else if (state == "cmd") {
      tokens(val, cmd)
    } else if (state == "ent") {
      tokens(val, ent)
    }
  }
  END { close(opts); close(ent); close(cmd) }
  ' "$PULL_LOG" || true
  mkdir -p "$ROOTFS$MOUNT"
  if %[8]t && [ -z "$(ls -A "$HOST_DATA" 2>/dev/null)" ] && [ -n "$(ls -A "$ROOTFS$MOUNT" 2>/dev/null)" ]; then
    cp -a "$ROOTFS$MOUNT/." "$HOST_DATA/" 2>/dev/null || true
    chmod -R a+rwX "$HOST_DATA" 2>/dev/null || true
  fi
  if [ "%[7]d" = "80" ] && [ -f "$ROOTFS/etc/nginx/conf.d/default.conf" ]; then
    sed -i 's/listen[[:space:]]\+80;/listen 127.0.0.1:%[6]d;/g' "$ROOTFS/etc/nginx/conf.d/default.conf"
  fi
elif [ -S "${PHLEET_RURID_SOCK:-/run/phleet/rurid.sock}" ] && command -v phleet-agent >/dev/null 2>&1; then
  phleet-agent ruri-client pull --image "$IMAGE" --rootfs "$ROOTFS" --data "$HOST_DATA" --mount %[4]s --arch "$ARCH" --port %[6]d --cport %[7]d
elif command -v udocker >/dev/null 2>&1; then
  if command -v proot >/dev/null 2>&1; then
    export UDOCKER_USE_PROOT_EXECUTABLE="$(command -v proot)"
  fi
  udocker pull "$IMAGE"
  NAME=%[5]s
  udocker rm -f "$NAME" >/dev/null 2>&1 || true
  udocker create --name="$NAME" "$IMAGE"
elif command -v docker >/dev/null 2>&1; then
  docker pull "$IMAGE"
  if %[8]t && [ -z "$(ls -A "$HOST_DATA" 2>/dev/null)" ]; then
    CID="$(docker create "$IMAGE" 2>/dev/null || true)"
    if [ -n "$CID" ]; then
      if docker cp "$CID:$MOUNT/." "$HOST_DATA/" >/dev/null 2>&1; then
        chmod -R a+rwX "$HOST_DATA" 2>/dev/null || true
      fi
      docker rm "$CID" >/dev/null 2>&1 || true
    fi
  fi
elif command -v podman >/dev/null 2>&1; then
  podman pull "$IMAGE"
  if %[8]t && [ -z "$(ls -A "$HOST_DATA" 2>/dev/null)" ]; then
    CID="$(podman create "$IMAGE" 2>/dev/null || true)"
    if [ -n "$CID" ]; then
      if podman cp "$CID:$MOUNT/." "$HOST_DATA/" >/dev/null 2>&1; then
        chmod -R a+rwX "$HOST_DATA" 2>/dev/null || true
      fi
      podman rm "$CID" >/dev/null 2>&1 || true
    fi
  fi
else
  echo "no container runtime found."
  echo "  Rooted Android / Linux: install rurima + ruri (https://github.com/RuriOSS/rurima)"
  echo "  Non-root Termux:        install proot + udocker (pkg install proot && pip install udocker)"
  echo "  Standard Linux host:    install docker or podman"
  exit 1
fi
`, shq(c.Image), shq(hostData), shq(rootfs), shq(dataMount), shq(containerName(p)), port(p), c.ContainerPort, c.SeedData, shq(p.DataDir+"/.phleet-ruri"))
}

// containerRunScript runs a previously pulled OCI container in the foreground
// so phleet's process supervisor owns its lifecycle.
func containerRunScript(c *svccatalog.ContainerSpec, p Params) string {
	dataMount := c.DataMount
	if dataMount == "" {
		dataMount = "/data"
	}
	hostData := p.DataDir + "/data"
	rootfs := p.DataDir + "/rootfs"
	envMap := map[string]string{}
	if c.Env != nil {
		for k, v := range c.Env(svccatalog.Params{
			DataDir:       p.DataDir,
			Port:          p.Port,
			User:          p.User,
			Password:      p.Password,
			Database:      p.Database,
			Superuser:     p.Superuser,
			SuperPassword: p.SuperPassword,
			Options:       p.Options,
		}) {
			envMap[k] = v
		}
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	cPort := c.ContainerPort
	if cPort <= 0 {
		cPort = port(p)
	}

	var ruriEnv, ruriClientEnv, udockerEnv, dockerEnv strings.Builder
	for _, k := range keys {
		v := envMap[k]
		fmt.Fprintf(&ruriEnv, " -e %s %s", shq(k), shq(v))
		fmt.Fprintf(&ruriClientEnv, " --env %s", shq(k+"="+v))
		fmt.Fprintf(&udockerEnv, " --env=%s", shq(k+"="+v))
		// ruri/udocker share the host network namespace, so app envs use the
		// allocated host port and loopback bind address. Docker/podman use a
		// bridge network: the app must listen on the container port and all
		// interfaces for the published loopback port to reach it.
		dv := v
		upperKey := strings.ToUpper(k)
		if dv == strconv.Itoa(port(p)) && strings.Contains(upperKey, "PORT") {
			dv = strconv.Itoa(cPort)
		}
		if dv == "127.0.0.1" && (upperKey == "BIND" || upperKey == "HOST" || strings.Contains(upperKey, "ADDR")) {
			dv = "0.0.0.0"
		}
		if (dv == "127.0.0.1:"+strconv.Itoa(port(p)) || dv == "127.0.0.1:"+strconv.Itoa(cPort)) &&
			(strings.Contains(upperKey, "BIND") || strings.Contains(upperKey, "ADDR") || strings.Contains(upperKey, "LISTEN")) {
			dv = "0.0.0.0:" + strconv.Itoa(cPort)
		}
		fmt.Fprintf(&dockerEnv, " -e %s", shq(k+"="+dv))
	}

	var cmdArgs strings.Builder
	for _, arg := range c.Cmd {
		fmt.Fprintf(&cmdArgs, " %s", shq(arg))
	}
	var dockerEntrypoint, dockerArgs strings.Builder
	if len(c.DockerEntrypoint) > 0 {
		fmt.Fprintf(&dockerEntrypoint, " --entrypoint %s", shq(c.DockerEntrypoint[0]))
	}
	if c.DockerCmd != nil {
		for _, arg := range c.DockerCmd {
			fmt.Fprintf(&dockerArgs, " %s", shq(arg))
		}
	} else {
		dockerArgs.WriteString(cmdArgs.String())
	}
	var capArgs, ruriCapArgs strings.Builder
	for _, capName := range c.CapAdd {
		fmt.Fprintf(&capArgs, " --cap-add %s", shq(capName))
		fmt.Fprintf(&ruriCapArgs, " -k %s", shq("cap_"+strings.ToLower(capName)))
	}
	var dockerUserArgs, udockerUserArgs, ruriUserArgs string
	if u := strings.TrimSpace(c.User); u != "" {
		dockerUserArgs = " --user " + shq(u)
		udockerUserArgs = " --user=" + shq(u)
		ruriUser := u
		if i := strings.IndexByte(ruriUser, ':'); i >= 0 {
			ruriUser = ruriUser[:i]
		}
		ruriUserArgs = " -E " + shq(ruriUser)
	}
	var specEntryExpr, specCmdExpr strings.Builder
	specOverride := len(c.DockerEntrypoint) > 0 || c.DockerCmd != nil
	specCmdSet := len(c.Cmd) > 0 || c.DockerCmd != nil
	if specOverride {
		for _, arg := range c.DockerEntrypoint {
			fmt.Fprintf(&specEntryExpr, " %s", shq(arg))
		}
		args := c.DockerCmd
		if args == nil {
			args = c.Cmd
		}
		for _, arg := range args {
			fmt.Fprintf(&specCmdExpr, " %s", shq(arg))
		}
	} else if len(c.Cmd) > 0 {
		specCmdExpr.WriteString(cmdArgs.String())
	}
	// ruri uses host network by default, so loopback bindings match the allocated port.
	return fmt.Sprintf(`set -eu
IMAGE=%[1]s
HOST_DATA=%[2]s
ROOTFS=%[3]s
MOUNT=%[4]s
NAME=%[5]s
mkdir -p "$HOST_DATA"
chmod 0777 "$HOST_DATA" 2>/dev/null || true
if [ "$(id -u)" = "0" ] && command -v ruri >/dev/null 2>&1 && [ -d "$ROOTFS" ]; then
  if [ "%[11]d" = "80" ] && [ -f "$ROOTFS/etc/nginx/conf.d/default.conf" ]; then
    sed -i 's/listen[[:space:]]\+80;/listen 127.0.0.1:%[10]d;/g' "$ROOTFS/etc/nginx/conf.d/default.conf"
  fi
  RURI_CFG=%[16]s
  IMG_OPTS=""
  IMG_ENTRY=""
  IMG_CMD=""
  if [ -f "$RURI_CFG.opts" ]; then IMG_OPTS="$(cat "$RURI_CFG.opts")"; fi
  if [ "%[17]t" = "true" ]; then ENTRY=%[18]s; else
    if [ -f "$RURI_CFG.entry" ]; then ENTRY="$(cat "$RURI_CFG.entry")"; else ENTRY=""; fi
  fi
  if [ "%[19]t" = "true" ]; then CMD=%[20]s; else
    if [ -f "$RURI_CFG.cmd" ]; then CMD="$(cat "$RURI_CFG.cmd")"; else CMD=""; fi
  fi
  EVAL_CMD="exec ruri -m \"\$HOST_DATA\" \"\$MOUNT\"%[6]s%[21]s%[23]s $IMG_OPTS \"\$ROOTFS\" $ENTRY $CMD"
  eval "$EVAL_CMD"
fi
if [ -S "${PHLEET_RURID_SOCK:-/run/phleet/rurid.sock}" ] && command -v phleet-agent >/dev/null 2>&1; then
  exec phleet-agent ruri-client run --rootfs "$ROOTFS" --data "$HOST_DATA" --mount "$MOUNT" --port %[10]d --cport %[11]d%[12]s%[9]s
fi
if command -v udocker >/dev/null 2>&1; then
  # Unset Termux's LD_PRELOAD so libtermux-exec doesn't break Alpine/glibc binaries inside PRoot.
  unset LD_PRELOAD
  if command -v proot >/dev/null 2>&1; then
    export UDOCKER_USE_PROOT_EXECUTABLE="$(command -v proot)"
  fi
  udocker setup --execmode=P2 "$NAME" >/dev/null 2>&1 || true
  # Non-root udocker cannot bind privileged port 80; rewrite nginx's default listen port when present.
  if [ "%[11]d" = "80" ]; then
    CID="$(udocker ps | awk -v n="'$NAME'" '$0 ~ n {print $1; exit}')"
    if [ -n "$CID" ] && [ -f "$HOME/.udocker/containers/$CID/ROOT/etc/nginx/conf.d/default.conf" ]; then
      sed -i 's/listen[[:space:]]\+80;/listen 127.0.0.1:%[10]d;/g' "$HOME/.udocker/containers/$CID/ROOT/etc/nginx/conf.d/default.conf"
    fi
  fi
  exec udocker run --publish="%[10]d:%[11]d" -v "$HOST_DATA:$MOUNT"%[7]s%[22]s "$NAME"%[9]s
fi
if command -v docker >/dev/null 2>&1; then
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  exec docker run --rm --name "$NAME"%[13]s%[15]s%[24]s -p "127.0.0.1:%[10]d:%[11]d" -v "$HOST_DATA:$MOUNT"%[8]s "$IMAGE"%[14]s
fi
if command -v podman >/dev/null 2>&1; then
  podman rm -f "$NAME" >/dev/null 2>&1 || true
  exec podman run --rm --name "$NAME"%[13]s%[15]s%[24]s -p "127.0.0.1:%[10]d:%[11]d" -v "$HOST_DATA:$MOUNT"%[8]s "$IMAGE"%[14]s
fi
echo "no container runtime found (need ruri/rurima, udocker, docker or podman)"
exit 1
`, shq(c.Image), shq(hostData), shq(rootfs), shq(dataMount), shq(containerName(p)),
		ruriEnv.String(), udockerEnv.String(), dockerEnv.String(), cmdArgs.String(),
		port(p), cPort, ruriClientEnv.String(), dockerEntrypoint.String(), dockerArgs.String(), capArgs.String(),
		shq(p.DataDir+"/.phleet-ruri"), specOverride, specEntryExpr.String(), specCmdSet, specCmdExpr.String(), ruriCapArgs.String(),
		udockerUserArgs, ruriUserArgs, dockerUserArgs)
}
