// Package manifest parses repository-driven phleet.json, phleet.yaml, and
// phleet.toml manifests without external dependencies.
package manifest

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Manifest struct {
	Name           string            `json:"name"`
	Kind           string            `json:"kind,omitempty"`
	Branch         string            `json:"branch,omitempty"`
	ArtifactURL    string            `json:"artifactUrl,omitempty"`
	ArtifactSHA256 string            `json:"artifactSha256,omitempty"`
	BuildCmd       string            `json:"buildCmd,omitempty"`
	MigrateCmd     string            `json:"migrateCmd,omitempty"`
	StartCmd       string            `json:"startCmd,omitempty"`
	StaticDir      string            `json:"staticDir,omitempty"`
	HealthPath     string            `json:"healthPath,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Addons         []string          `json:"addons,omitempty"`
	Services       []Service         `json:"services,omitempty"`
	Tasks          []Task            `json:"tasks,omitempty"`
}

type Service struct {
	Name           string            `json:"name"`
	Kind           string            `json:"kind,omitempty"`
	ArtifactURL    string            `json:"artifactUrl,omitempty"`
	ArtifactSHA256 string            `json:"artifactSha256,omitempty"`
	BuildCmd       string            `json:"buildCmd,omitempty"`
	MigrateCmd     string            `json:"migrateCmd,omitempty"`
	StartCmd       string            `json:"startCmd,omitempty"`
	StaticDir      string            `json:"staticDir,omitempty"`
	HealthPath     string            `json:"healthPath,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
}

type Task struct {
	Name    string `json:"name"`
	Cron    string `json:"cron"`
	Command string `json:"command"`
}

// Parse accepts JSON, YAML-subset, or TOML-subset manifests.
func Parse(format, raw string) (Manifest, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Manifest{}, fmt.Errorf("manifest is empty")
	}
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		if strings.HasPrefix(raw, "{") {
			f = "json"
		} else if strings.Contains(raw, "\n[") || strings.HasPrefix(raw, "[") {
			f = "toml"
		} else {
			f = "yaml"
		}
	}
	var m Manifest
	var err error
	switch f {
	case "json":
		err = json.Unmarshal([]byte(raw), &m)
	case "yaml", "yml":
		m, err = parseKVSubset(raw, false)
	case "toml":
		m, err = parseKVSubset(raw, true)
	default:
		return Manifest{}, fmt.Errorf("unsupported manifest format %q (expected json, yaml or toml)", format)
	}
	if err != nil {
		return Manifest{}, err
	}
	if m.Kind == "" {
		if len(m.Services) > 0 {
			m.Kind = "stack"
		} else {
			m.Kind = "app"
		}
	}
	if m.HealthPath == "" && m.Kind != "worker" {
		m.HealthPath = "/"
	}
	return m, nil
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		return v[1 : len(v)-1]
	}
	return v
}

func parseKVSubset(raw string, isTOML bool) (Manifest, error) {
	m := Manifest{Env: map[string]string{}}
	section := ""
	sep := ":"
	if isTOML {
		sep = "="
	}
	for _, orig := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(orig)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if isTOML && strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.Trim(line, "[] "))
			if section == "services" || section == "[services]" {
				m.Services = append(m.Services, Service{Env: map[string]string{}})
			}
			continue
		}
		if !isTOML && !strings.HasPrefix(orig, " ") && !strings.HasPrefix(orig, "\t") && strings.HasSuffix(line, ":") {
			section = strings.ToLower(strings.TrimSuffix(line, ":"))
			continue
		}
		if !isTOML && strings.HasPrefix(line, "- ") && section == "addons" {
			m.Addons = append(m.Addons, unquote(strings.TrimPrefix(line, "- ")))
			continue
		}
		idx := strings.Index(line, sep)
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := unquote(line[idx+1:])
		if section == "env" {
			m.Env[strings.TrimSpace(line[:idx])] = val
			continue
		}
		switch key {
		case "name":
			m.Name = val
		case "kind":
			m.Kind = strings.ToLower(val)
		case "branch":
			m.Branch = val
		case "artifacturl", "artifact_url":
			m.ArtifactURL = val
		case "artifactsha256", "artifact_sha256":
			m.ArtifactSHA256 = val
		case "build", "buildcmd", "build_cmd":
			m.BuildCmd = val
		case "migrate", "migratecmd", "migrate_cmd":
			m.MigrateCmd = val
		case "start", "startcmd", "start_cmd":
			m.StartCmd = val
		case "staticdir", "static_dir":
			m.StaticDir = val
		case "healthpath", "health_path":
			m.HealthPath = val
		case "addons":
			if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
				for _, part := range strings.Split(strings.Trim(val, "[]"), ",") {
					if p := unquote(part); p != "" {
						m.Addons = append(m.Addons, p)
					}
				}
			}
		}
	}
	if len(m.Env) == 0 {
		m.Env = nil
	}
	return m, nil
}
