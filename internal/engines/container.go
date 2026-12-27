package engines

import (
	"fmt"
	"sort"
	"strings"

	"phleet/internal/engines/svccatalog"
)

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
curl -fsSL %[2]s -o "$TMP/archive"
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
mkdir -p "$HOST_DATA"
case "$(uname -m)" in
  aarch64|arm64) ARCH=arm64 ;;
  x86_64|amd64) ARCH=amd64 ;;
  *) echo "unsupported architecture for container image"; exit 1 ;;
esac
if [ "$(id -u)" = "0" ] && command -v rurima >/dev/null 2>&1 && command -v ruri >/dev/null 2>&1; then
  rm -rf "$ROOTFS"
  rurima pull -d -a "$ARCH" "$IMAGE" "$ROOTFS"
  mkdir -p "$ROOTFS"%[4]s
elif command -v udocker >/dev/null 2>&1; then
  if command -v proot >/dev/null 2>&1; then
    export UDOCKER_USE_PROOT_EXECUTABLE="$(command -v proot)"
  fi
  udocker pull "$IMAGE"
  NAME="phleet-$(basename %[5]s)"
  udocker rm -f "$NAME" >/dev/null 2>&1 || true
  udocker create --name="$NAME" "$IMAGE"
elif command -v docker >/dev/null 2>&1; then
  docker pull "$IMAGE"
elif command -v podman >/dev/null 2>&1; then
  podman pull "$IMAGE"
else
  echo "no container runtime found."
  echo "  Rooted Android / Linux: install rurima + ruri (https://github.com/RuriOSS/rurima)"
  echo "  Non-root Termux:        install proot + udocker (pkg install proot && pip install udocker)"
  echo "  Standard Linux host:    install docker or podman"
  exit 1
fi
`, shq(c.Image), shq(hostData), shq(rootfs), shq(dataMount), shq(p.DataDir))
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
			DataDir:  p.DataDir,
			Port:     p.Port,
			User:     p.User,
			Password: p.Password,
		}) {
			envMap[k] = v
		}
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var ruriEnv, udockerEnv, dockerEnv strings.Builder
	for _, k := range keys {
		v := envMap[k]
		fmt.Fprintf(&ruriEnv, " -e %s %s", shq(k), shq(v))
		fmt.Fprintf(&udockerEnv, " --env=%s", shq(k+"="+v))
		fmt.Fprintf(&dockerEnv, " -e %s", shq(k+"="+v))
	}

	var cmdArgs strings.Builder
	for _, arg := range c.Cmd {
		fmt.Fprintf(&cmdArgs, " %s", shq(arg))
	}

	cPort := c.ContainerPort
	if cPort <= 0 {
		cPort = port(p)
	}
	// ruri uses host network by default, so loopback bindings match the allocated port.
	return fmt.Sprintf(`set -eu
IMAGE=%[1]s
HOST_DATA=%[2]s
ROOTFS=%[3]s
MOUNT=%[4]s
NAME="phleet-$(basename %[5]s)"
mkdir -p "$HOST_DATA"
if [ "$(id -u)" = "0" ] && command -v ruri >/dev/null 2>&1 && [ -d "$ROOTFS" ]; then
  exec ruri -m "$HOST_DATA" "$MOUNT"%[6]s "$ROOTFS"%[9]s
fi
if command -v udocker >/dev/null 2>&1; then
  if command -v proot >/dev/null 2>&1; then
    export UDOCKER_USE_PROOT_EXECUTABLE="$(command -v proot)"
  fi
  exec udocker run --hostenv -v "$HOST_DATA:$MOUNT"%[7]s "$NAME"%[9]s
fi
if command -v docker >/dev/null 2>&1; then
  exec docker run --rm --name "$NAME" -p "127.0.0.1:%[10]d:%[11]d" -v "$HOST_DATA:$MOUNT"%[8]s "$IMAGE"%[9]s
fi
if command -v podman >/dev/null 2>&1; then
  exec podman run --rm --name "$NAME" -p "127.0.0.1:%[10]d:%[11]d" -v "$HOST_DATA:$MOUNT"%[8]s "$IMAGE"%[9]s
fi
echo "no container runtime found (need ruri/rurima, udocker, docker or podman)"
exit 1
`, shq(c.Image), shq(hostData), shq(rootfs), shq(dataMount), shq(p.DataDir),
		ruriEnv.String(), udockerEnv.String(), dockerEnv.String(), cmdArgs.String(),
		port(p), cPort)
}
