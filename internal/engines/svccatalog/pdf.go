package svccatalog

import "strconv"

func init() {
	register(
		Spec{
			ID:          "pdfjs",
			Name:        "PDF.js",
			Summary:     "Mozilla's fast, client-side PDF viewer and inspector served statically (~0 MB phone RAM).",
			Category:    "pdf",
			Website:     "https://mozilla.github.io/pdf.js/",
			Source:      "https://github.com/mozilla/pdf.js",
			Icon:        "file-text",
			Version:     "v6.5.438",
			Runtime:     "static",
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "PDFJS_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "pdfjs",
				StaticURL: "https://github.com/mozilla/pdf.js/releases/download/v6.5.438/pdfjs-6.5.438-dist.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "bentopdf",
			Name:        "BentoPDF",
			Summary:     "Privacy-first PDF toolkit (merge, split, compress, convert, sign) running 100% client-side in your browser via WASM.",
			Category:    "pdf",
			Website:     "https://bentopdf.com",
			Source:      "https://github.com/alam00000/bentopdf",
			Icon:        "file-text",
			Version:     "v2.8.12",
			Runtime:     "static",
			COOPCOEP:    true,
			MinRAMMB:    0,
			DefaultPort: 8080,
			StopTimeout: 10,
			EnvKey:      "BENTOPDF_URL",
			Artifact: Artifact{
				Mode:      InstallStatic,
				Name:      "bentopdf",
				StaticURL: "https://github.com/alam00000/bentopdf/releases/download/v2.8.12/dist-2.8.12.zip",
				StaticZip: true,
			},
		},
		Spec{
			ID:          "stirlingpdf",
			Name:        "Stirling-PDF",
			Summary:     "Full-featured self-hosted PDF web toolkit (container runtime required: ruri/rurima, udocker, docker or podman).",
			Category:    "pdf",
			Website:     "https://stirlingpdf.com",
			Source:      "https://github.com/Stirling-Tools/Stirling-PDF",
			Icon:        "file-text",
			Version:     "3.6.3-ultra-lite",
			Runtime:     "container",
			MinRAMMB:    512,
			DefaultPort: 8080,
			StopTimeout: 30,
			EnvKey:      "STIRLINGPDF_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "stirlingpdf",
			},
			Container: &ContainerSpec{
				Image:         "stirlingtools/stirling-pdf:3.6.3-ultra-lite",
				ContainerPort: 8080,
				DataMount:     "/configs",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SERVER_ADDRESS": "127.0.0.1",
						"SERVER_PORT":    strconv.Itoa(port(p)),
						"SECURITY_ENABLELOGIN": "false",
					}
				},
			},
		},
	)
}
