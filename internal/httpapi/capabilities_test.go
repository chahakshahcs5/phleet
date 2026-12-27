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

	// Container services require a runtime OR the ability to auto-bootstrap one.
	if serverCanInstallEngine(noPkgDebian, "excalidraw") {
		t.Fatal("container service excalidraw must be rejected when neither runtime nor bootstrap prerequisites exist")
	}

	termuxAuto := model.Server{
		ID:   "s1b",
		Name: "realme3",
		Caps: map[string]any{
			"userland":   true,
			"pkgManager": "pkg",
			"pkgInstall": true,
		},
	}
	if !serverCanInstallEngine(termuxAuto, "excalidraw") {
		t.Fatal("container service excalidraw should be allowed on Termux where proot+udocker can auto-install")
	}

	debianWithProot := model.Server{
		ID:   "s1c",
		Name: "redmi-note-7-pro",
		Caps: map[string]any{
			"userland":   true,
			"pkgManager": "apt",
			"pkgInstall": false,
			"tools":      map[string]any{"proot": true, "python3": true},
		},
	}
	if !serverCanInstallEngine(debianWithProot, "excalidraw") {
		t.Fatal("container service excalidraw should be allowed when proot+python3 can auto-install udocker")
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
