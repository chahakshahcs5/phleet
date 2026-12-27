package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"phleet/internal/model"
)

func TestNormalizeDeployRef(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"empty", "", "", false},
		{"branch", "main", "main", false},
		{"tag", "v1.2.3", "v1.2.3", false},
		{"branch with slash", "release/2026.11", "release/2026.11", false},
		{"full sha", "0123456789abcdef0123456789abcdef01234567", "0123456789abcdef0123456789abcdef01234567", false},
		{"short sha", "0123456", "", true},
		{"short hex branch name", "deadbeef", "", true},
		{"parent escape", "../main", "", true},
		{"trailing slash", "main/", "", true},
		{"lock file", "main.lock", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeDeployRef(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("normalizeDeployRef(%q) = %q, want error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeDeployRef(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeDeployRef(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeArtifactURL(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"empty", "", "", false},
		{"https", "https://github.com/acme/app/releases/download/v1.0.0/app.tar.gz", "https://github.com/acme/app/releases/download/v1.0.0/app.tar.gz", false},
		{"http", "http://127.0.0.1:8080/app.zip", "http://127.0.0.1:8080/app.zip", false},
		{"file rejected", "file:///etc/passwd", "", true},
		{"ftp rejected", "ftp://example.com/app.tar.gz", "", true},
		{"creds rejected", "https://user:pass@example.com/app.tar.gz", "", true},
		{"no host", "https:///app.tar.gz", "", true},
		{"whitespace", "https://example.com/my app.tar.gz", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeArtifactURL(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("normalizeArtifactURL(%q) = %q, want error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeArtifactURL(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeArtifactURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeArtifactSHA256(t *testing.T) {
	const hex64 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	got, err := normalizeArtifactSHA256("SHA256:" + strings.ToUpper(hex64))
	if err != nil || got != hex64 {
		t.Fatalf("got %q err %v, want %q", got, err, hex64)
	}
	if got, err := normalizeArtifactSHA256(""); err != nil || got != "" {
		t.Fatalf("empty sha: %q %v", got, err)
	}
	for _, bad := range []string{"abc", hex64 + "00", strings.Repeat("z", 64)} {
		if _, err := normalizeArtifactSHA256(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestBuildDeployRequestArtifact(t *testing.T) {
	s := testServer(t)
	const url = "https://github.com/acme/app/releases/download/v1.0.0/app-arm64.tar.gz"
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	p := model.Project{
		ID:             "p-art",
		Name:           "Art",
		Slug:           "art",
		Kind:           "app",
		SourceType:     "artifact",
		ArtifactURL:    url,
		ArtifactSHA256: sha,
		StartCmd:       "./server",
		HealthPath:     "/health",
	}
	if err := s.st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	pl := model.Placement{ProjectID: p.ID, ServerID: "phone-1", Port: 4100}
	req, err := s.buildDeployRequest(p, pl, "", "dep-1")
	if err != nil {
		t.Fatalf("buildDeployRequest: %v", err)
	}
	if req.ArtifactURL != url || req.ArtifactSHA256 != sha {
		t.Fatalf("artifact fields missing: %+v", req)
	}
	if req.Repo != "" || req.SourcePath != "" || req.GitAuth.Secret != "" {
		t.Fatalf("unexpected git/source fields: %+v", req)
	}

	// Reject bad artifact URLs when calling the create API.
	body, _ := json.Marshal(map[string]any{
		"name":        "Bad",
		"sourceType":  "artifact",
		"artifactUrl": "file:///tmp/evil.tar.gz",
		"startCmd":    "./server",
	})
	rr := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	s.handleCreateProject(rr, httpReq)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for file:// artifactUrl, got %d: %s", rr.Code, rr.Body.String())
	}

	bodyCreds, _ := json.Marshal(map[string]any{
		"name":        "Creds",
		"sourceType":  "artifact",
		"artifactUrl": "https://user:secret@example.com/app.tar.gz",
		"startCmd":    "./server",
	})
	rr = httptest.NewRecorder()
	httpReq = httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(bodyCreds))
	httpReq.Header.Set("Content-Type", "application/json")
	s.handleCreateProject(rr, httpReq)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for embedded creds artifactUrl, got %d: %s", rr.Code, rr.Body.String())
	}
}
