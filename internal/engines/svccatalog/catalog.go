// Package svccatalog holds declarative specifications for all prebuilt
// self-hosted catalogue services, split into one file per UI category.
// It intentionally depends only on the standard library so package engines can
// import it without a cycle.
package svccatalog

import "strings"

// Params mirrors engines.Params for rendering shell snippets.
type Params struct {
	DataDir  string
	Port     int
	User     string
	Password string
}

// InstallMode selects how a service's release artifact is unpacked.
type InstallMode string

const (
	InstallTarGz InstallMode = "tar.gz"
	InstallZip   InstallMode = "zip"
	InstallGz    InstallMode = "gz"
	InstallRaw   InstallMode = "raw"
	InstallTree  InstallMode = "tree" // full archive tree + bin/ wrapper
)

// Artifact describes the prebuilt Linux release download for a service.
type Artifact struct {
	Mode    InstallMode
	Name    string
	Arm64   string
	Amd64   string
	Pattern string
}

// Spec describes one self-hosted catalogue service.
type Spec struct {
	ID          string
	Name        string
	Summary     string
	Category    string
	Website     string
	Source      string
	Icon        string
	Version     string
	Binaries    []string
	MinRAMMB    int
	DefaultPort int
	StopTimeout int
	NoBackup    bool
	Requires    []string
	EnvKey      string
	HealthPath  string
	Artifact    Artifact
	Init        func(Params) string
	Run         func(Params) string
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
