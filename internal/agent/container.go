//go:build linux

package agent

import "os"

// detectContainerRuntime returns the preferred OCI container runtime installed
// on this device:
//   - "ruri" when running as root with ruri+rurima OR when the root rurid helper socket is active
//   - "udocker" for non-root Termux/Linux environments
//   - "docker" or "podman" on standard Linux hosts or VMs
func detectContainerRuntime() string {
	if (os.Geteuid() == 0 && lookToolBool("ruri") && lookToolBool("rurima")) || ruridSocketAvailable() {
		return "ruri"
	}
	if lookToolBool("udocker") {
		return "udocker"
	}
	if lookToolBool("docker") {
		return "docker"
	}
	if lookToolBool("podman") {
		return "podman"
	}
	return ""
}

// detectDeviceRoot reports whether the underlying device appears rooted, even
// when phleet-agent itself runs unprivileged (for example as user phleet in a
// Debian chroot so PostgreSQL can run).
func detectDeviceRoot() bool {
	if os.Geteuid() == 0 || ruridSocketAvailable() {
		return true
	}
	for _, p := range []string{
		"/system/xbin/su",
		"/system/bin/su",
		"/sbin/su",
		"/debug_ramdisk/su",
		"/data/adb/magisk",
		"/data/adb/ksu",
		"/data/adb/ap",
	} {
		if fileExists(p) {
			return true
		}
	}
	return false
}
