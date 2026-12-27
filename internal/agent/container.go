//go:build linux

package agent

import "os"

// detectContainerRuntime returns the preferred OCI container runtime installed
// on this device:
//   - "ruri" when running as root with both ruri and rurima available
//   - "udocker" for non-root Termux/Linux environments
//   - "docker" or "podman" on standard Linux hosts or VMs
func detectContainerRuntime() string {
	if os.Geteuid() == 0 && lookToolBool("ruri") && lookToolBool("rurima") {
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
