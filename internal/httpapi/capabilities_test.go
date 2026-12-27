package httpapi

import (
	"testing"

	"phleet/internal/model"
)

func TestServerCanInstallRuntimeModes(t *testing.T) {
	noPkgDebian := model.Server{
		ID:   "s1",
		Name: "redmi-note-7-pro",
		Caps: map[string]any{
			"userland":   true,
			"pkgManager": "apt",
			"pkgInstall": false,
		},
	}

	// Static/WASM services work even without a package manager or container runtime.
	if !serverCanInstallEngine(noPkgDebian, "bentopdf") {
		t.Fatal("static service bentopdf should be installable without pkgInstall")
	}

	// Container services must require a detected container runtime.
	if serverCanInstallEngine(noPkgDebian, "excalidraw") {
		t.Fatal("container service excalidraw must be rejected when containerRuntime is absent")
	}

	withUdocker := model.Server{
		ID:   "s2",
		Name: "realme3",
		Caps: map[string]any{
			"userland":         true,
			"containerRuntime": "udocker",
		},
	}
	if !serverCanInstallEngine(withUdocker, "excalidraw") {
		t.Fatal("container service excalidraw should be allowed when udocker is available")
	}
}
