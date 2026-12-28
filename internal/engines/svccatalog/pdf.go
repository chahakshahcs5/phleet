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
		Spec{
			ID:          "pdfding",
			Name:        "PdfDing",
			Summary:     "Clean self-hosted PDF manager, viewer, tagger and organizer with SQLite storage (container runtime required).",
			Category:    "pdf",
			Website:     "https://pdfding.com",
			Source:      "https://github.com/mrmn2/PdfDing",
			Icon:        "file-text",
			Version:     "v1.15.1",
			Runtime:     "container",
			MinRAMMB:    96,
			DefaultPort: 8000,
			StopTimeout: 25,
			EnvKey:      "PDFDING_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "pdfding",
			},
			Container: &ContainerSpec{
				Image:         "mrmn/pdfding:v1.15.1",
				ContainerPort: 8000,
				DataMount:     "/home/nonroot/pdfding/db",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"SECRET_KEY": p.Password,
						"HOST_NAME":  "127.0.0.1",
					}
				},
			},
		},
		Spec{
			ID:          "gotenberg",
			Name:        "Gotenberg",
			Summary:     "Stateless developer API for PDF manipulation, merging, splitting and document conversion (container runtime required).",
			Category:    "pdf",
			Website:     "https://gotenberg.dev",
			Source:      "https://github.com/gotenberg/gotenberg",
			Icon:        "file-text",
			Version:     "9-slim",
			Runtime:     "container",
			NoBackup:    true,
			MinRAMMB:    128,
			DefaultPort: 3000,
			StopTimeout: 25,
			HealthPath:  "/health",
			EnvKey:      "GOTENBERG_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "gotenberg",
			},
			Container: &ContainerSpec{
				Image:         "gotenberg/gotenberg:9-slim",
				ContainerPort: 3000,
				DataMount:     "/tmp/gotenberg",
			},
		},
		Spec{
			ID:          "docuseal",
			Name:        "DocuSeal",
			Summary:     "Open-source PDF document signing and form builder with SQLite storage (DocuSign alternative; container runtime required).",
			Category:    "pdf",
			Website:     "https://www.docuseal.com",
			Source:      "https://github.com/docusealco/docuseal",
			Icon:        "file-text",
			Version:     "3.4.4",
			Runtime:     "container",
			MinRAMMB:    192,
			DefaultPort: 3000,
			StopTimeout: 30,
			EnvKey:      "DOCUSEAL_URL",
			Artifact: Artifact{
				Mode: InstallContainer,
				Name: "docuseal",
			},
			Container: &ContainerSpec{
				Image:         "docuseal/docuseal:3.4.4",
				ContainerPort: 3000,
				DataMount:     "/data",
				Env: func(p Params) map[string]string {
					return map[string]string{
						"PORT": strconv.Itoa(port(p)),
					}
				},
			},
		},
	)
}
