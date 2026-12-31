// Package svccatalog holds declarative specifications for all prebuilt
// self-hosted catalogue services, split into one file per UI category.
// It intentionally depends only on the standard library so package engines can
// import it without a cycle.
package svccatalog

import (
	"strings"

	"phleet/internal/enginecfg"
)

// Params mirrors engines.Params for rendering shell snippets.
type Params struct {
	DataDir       string
	Port          int
	User          string
	Password      string
	Database      string
	Superuser     string
	SuperPassword string
	// Options carries resolved structured configuration values from the
	// engine schema.
	Options map[string]any
}

// InstallMode selects how a service's release artifact is unpacked.
type InstallMode string

const (
	InstallTarGz     InstallMode = "tar.gz"
	InstallTarXz     InstallMode = "tar.xz"
	InstallZip       InstallMode = "zip"
	InstallGz        InstallMode = "gz"
	InstallRaw       InstallMode = "raw"
	InstallTree      InstallMode = "tree"      // full archive tree + bin/ wrapper
	InstallStatic    InstallMode = "static"    // static/WASM web dist served by agent
	InstallContainer InstallMode = "container" // OCI image via ruri/rurima, udocker, docker or podman
)

// Artifact describes the prebuilt Linux release download for a service.
type Artifact struct {
	Mode    InstallMode
	Name    string
	Arm64   string
	Amd64   string
	Pattern string
	// StaticURL is used by InstallStatic for architecture-independent web bundles.
	StaticURL string
	// StaticZip marks StaticURL as a .zip archive instead of .tar.gz.
	StaticZip bool
}

// ContainerSpec describes an OCI container-backed service.
type ContainerSpec struct {
	// Image is the OCI image reference (e.g. "vaultwarden/server:1.38.0").
	Image string
	// ContainerPort is the TCP port the process inside the container listens on.
	ContainerPort int
	// DataMount is the persistent directory inside the container mapped to p.DataDir/data.
	DataMount string
	// Cmd optionally overrides the image command/entrypoint arguments.
	Cmd []string
	// DockerEntrypoint/DockerCmd override the image entrypoint and command for
	// Docker/podman (which honor image ENTRYPOINT), while Cmd stays usable for
	// ruri/udocker. DockerEntrypoint may contain only the executable.
	DockerEntrypoint []string
	DockerCmd        []string
	// SeedData copies the image's data-mount contents into an empty host data
	// directory (mimicking Docker named-volume seeding) for images that ship a
	// required pre-initialized file such as PowerDNS's SQLite schema.
	SeedData bool
	// CapAdd lists Linux capabilities Docker/podman should add (for engines
	// whose binaries need e.g. NET_RAW/NET_ADMIN).
	CapAdd []string
	// User overrides the container user (uid[:gid] or name) for runtimes that
	// cannot resolve a named USER in the image config (e.g. udocker P2).
	User string
	// Env returns environment variables injected into the container.
	Env func(Params) map[string]string
}

// ExtraPort describes a secondary loopback listener owned by a service
// (for example a DNS port separate from its HTTP health port).
type ExtraPort struct {
	Port  int    `json:"port"`
	Proto string `json:"proto,omitempty"` // "tcp", "udp", or "both"
	Label string `json:"label,omitempty"`
}

// Spec describes one self-hosted catalogue service.
type Spec struct {
	ID          string
	Name        string
	Summary     string
	Category    string
	Subcategory string
	Website     string
	Source      string
	Icon        string
	Version     string
	// Runtime selects how the service executes: ""/"binary" (default), "static", or "container".
	Runtime string
	// COOPCOEP sends Cross-Origin-Opener-Policy/Embedder-Policy headers for WASM SharedArrayBuffer apps.
	COOPCOEP    bool
	Binaries    []string
	MinRAMMB    int
	DefaultPort int
	// ExtraPorts lists secondary loopback ports a service listens on so port
	// forwarding and the UI can reference them dynamically.
	ExtraPorts  []ExtraPort
	StopTimeout int
	NoBackup    bool
	// NoIngress disables public HTTP ingress and URL generation for DNS, raw
	// TCP/UDP, proxy, tunnel and background-daemon services with no web UI.
	NoIngress  bool
	Requires   []string
	EnvKey     string
	HealthPath string
	Artifact   Artifact
	Container  *ContainerSpec
	// ConfigFields/ConfigFiles expose runtime configuration to the UI. The
	// same schema validates values and renders managed config files.
	ConfigFields []enginecfg.ConfigField
	ConfigFiles  []enginecfg.ConfigFile
	Init         func(Params) string
	Run          func(Params) string
}

var registry []Spec

func register(specs ...Spec) {
	registry = append(registry, specs...)
}

// All returns a copy of all registered service specs across every category.
func All() []Spec {
	out := make([]Spec, len(registry))
	copy(out, registry)
	return out
}

func port(p Params) int {
	if p.Port > 0 {
		return p.Port
	}
	return 5432
}

func shq(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
