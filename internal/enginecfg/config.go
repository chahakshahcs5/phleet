// Package enginecfg defines the shared, platform-independent configuration
// model for services, addons and other engine-backed workloads. Both the
// control plane and the agent import it, so it must stay free of I/O and of
// dependencies on higher-level packages.
package enginecfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

// FieldType is the value type of a structured configuration option.
type FieldType string

const (
	TypeString FieldType = "string"
	TypeText   FieldType = "text"
	TypeInt    FieldType = "int"
	TypeBool   FieldType = "bool"
	TypeSelect FieldType = "select"
	TypeSecret FieldType = "secret"
)

// FieldOption is one allowed choice for a select field.
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// ConfigField describes one structured option. Defaults are applied when the
// user has not supplied a value, and the same schema drives validation,
// previews and the generated UI form.
type ConfigField struct {
	Key         string        `json:"key"`
	Label       string        `json:"label"`
	Description string        `json:"description,omitempty"`
	Type        FieldType     `json:"type"`
	Default     any           `json:"default,omitempty"`
	Options     []FieldOption `json:"options,omitempty"`
	Min         *int          `json:"min,omitempty"`
	Max         *int          `json:"max,omitempty"`
	Required    bool          `json:"required,omitempty"`
	Placeholder string        `json:"placeholder,omitempty"`
	// EnvVar exports the resolved value into the process environment when set.
	EnvVar string `json:"envVar,omitempty"`
	// Advanced hides the field behind the advanced section in the UI.
	Advanced bool `json:"advanced,omitempty"`
}

// ConfigFile describes a managed configuration file written into the
// workload's data directory. Template syntax uses <% %> delimiters so common
// configuration languages that already contain {{ }} (Prometheus rules,
// Nginx/Caddy templates) remain untouched.
type ConfigFile struct {
	Path        string `json:"path"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
	Template    string `json:"template"`
	Mode        string `json:"mode,omitempty"`
}

// WorkloadConfig is the user-editable configuration persisted for one
// workload instance. It is stored encrypted at rest by the control plane.
type WorkloadConfig struct {
	Options map[string]any    `json:"options,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Files   map[string]string `json:"files,omitempty"`
	Command string            `json:"command,omitempty"`
}

// RenderedFile is a fully resolved file ready for the agent to write.
type RenderedFile struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	Mode       string `json:"mode,omitempty"`
	Overridden bool   `json:"overridden,omitempty"`
}

const (
	maxTemplateOutput = 1 << 20 // 1 MiB per rendered file
	maxConfigFiles    = 64
	maxEnvEntries     = 512
)

var (
	envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	modeRe   = regexp.MustCompile(`^0?[0-7]{3,4}$`)
)

// DecodeStored decodes the plaintext JSON stored in addons.config_enc. Older
// rows contain a bare environment map (for example {"DATABASE_URL": "..."}),
// so they are transparently upgraded to WorkloadConfig.Env.
func DecodeStored(raw []byte) (WorkloadConfig, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return WorkloadConfig{}, nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return WorkloadConfig{}, fmt.Errorf("decode workload config: %w", err)
	}
	known := map[string]bool{"options": true, "env": true, "files": true, "command": true}
	legacy := false
	for k := range top {
		if !known[k] {
			// Legacy rows store a bare env map (e.g. {"DATABASE_URL":"..."}),
			// so any unknown top-level key identifies the old shape.
			legacy = true
			break
		}
	}
	if legacy {
		var env map[string]string
		if err := json.Unmarshal(raw, &env); err != nil {
			return WorkloadConfig{}, fmt.Errorf("decode legacy env config: %w", err)
		}
		return WorkloadConfig{Env: env}, nil
	}
	var cfg WorkloadConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return WorkloadConfig{}, fmt.Errorf("decode workload config: %w", err)
	}
	return cfg, nil
}

// ResolveOptions validates the supplied option values against the schema,
// applies defaults and returns canonical Go values (strings, ints, bools).
func ResolveOptions(fields []ConfigField, input map[string]any) (map[string]any, error) {
	byKey := make(map[string]ConfigField, len(fields))
	for _, f := range fields {
		if f.Key == "" {
			return nil, errors.New("config schema contains an empty field key")
		}
		if _, dup := byKey[f.Key]; dup {
			return nil, fmt.Errorf("config schema defines duplicate field %q", f.Key)
		}
		byKey[f.Key] = f
	}
	for key := range input {
		if _, ok := byKey[key]; !ok {
			return nil, fmt.Errorf("unknown configuration option %q", key)
		}
	}
	out := make(map[string]any)
	for _, f := range fields {
		raw, present := input[f.Key]
		if !present || raw == nil {
			if f.Default == nil {
				if f.Required {
					return nil, fmt.Errorf("%s is required", displayLabel(f))
				}
				continue
			}
			raw = f.Default
		}
		val, err := normalizeValue(f, raw)
		if err != nil {
			return nil, err
		}
		out[f.Key] = val
	}
	return out, nil
}

func displayLabel(f ConfigField) string {
	if strings.TrimSpace(f.Label) != "" {
		return f.Label
	}
	return f.Key
}

func normalizeValue(f ConfigField, raw any) (any, error) {
	switch f.Type {
	case "", TypeString, TypeText, TypeSecret:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be text", displayLabel(f))
		}
		if f.Required && strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("%s is required", displayLabel(f))
		}
		return s, nil
	case TypeSelect:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be one of the available options", displayLabel(f))
		}
		if len(f.Options) > 0 {
			found := false
			for _, opt := range f.Options {
				if opt.Value == s {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("%s has an invalid value %q", displayLabel(f), s)
			}
		}
		return s, nil
	case TypeInt:
		n, err := toInt(raw)
		if err != nil {
			return nil, fmt.Errorf("%s must be a whole number", displayLabel(f))
		}
		if f.Min != nil && n < *f.Min {
			return nil, fmt.Errorf("%s must be at least %d", displayLabel(f), *f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return nil, fmt.Errorf("%s must be at most %d", displayLabel(f), *f.Max)
		}
		return n, nil
	case TypeBool:
		b, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("%s must be true or false", displayLabel(f))
		}
		return b, nil
	default:
		return nil, fmt.Errorf("configuration field %q has unsupported type %q", f.Key, f.Type)
	}
}

func toInt(raw any) (int, error) {
	switch v := raw.(type) {
	case int:
		return v, nil
	case int64:
		return int(v), nil
	case int32:
		return int(v), nil
	case float64:
		if math.Trunc(v) != v || v > math.MaxInt32 || v < math.MinInt32 {
			return 0, errors.New("not an integer")
		}
		return int(v), nil
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0, err
		}
		return int(n), nil
	default:
		return 0, errors.New("not a number")
	}
}

// String returns a resolved string option or fallback when unset.
func String(options map[string]any, key, fallback string) string {
	if v, ok := options[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return fallback
}

// Int returns a resolved int option or fallback when unset.
func Int(options map[string]any, key string, fallback int) int {
	if v, ok := options[key]; ok {
		if n, err := toInt(v); err == nil {
			return n
		}
	}
	return fallback
}

// Bool returns a resolved bool option or fallback when unset.
func Bool(options map[string]any, key string, fallback bool) bool {
	if v, ok := options[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return fallback
}

// EnvString renders a schema option for environment export.
func valueString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}

// ResolveEnv merges explicit user environment variables with values exported
// from schema fields (EnvVar). Explicit user values win on conflict.
func ResolveEnv(fields []ConfigField, options map[string]any, explicit map[string]string) (map[string]string, error) {
	if len(explicit) > maxEnvEntries {
		return nil, fmt.Errorf("too many environment variables (limit %d)", maxEnvEntries)
	}
	out := make(map[string]string)
	for _, f := range fields {
		if f.EnvVar == "" {
			continue
		}
		v, ok := options[f.Key]
		if !ok {
			continue
		}
		if !envKeyRe.MatchString(f.EnvVar) {
			return nil, fmt.Errorf("config field %q has invalid envVar %q", f.Key, f.EnvVar)
		}
		out[f.EnvVar] = valueString(v)
	}
	for k, v := range explicit {
		if !envKeyRe.MatchString(k) {
			return nil, fmt.Errorf("invalid environment variable name %q", k)
		}
		out[k] = v
	}
	return out, nil
}

// CleanRelPath validates a path that will be resolved inside a workload data
// directory. It rejects absolute paths, traversal, NUL bytes and phleet's own
// bookkeeping files.
func CleanRelPath(raw string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if p == "" {
		return "", errors.New("config file path is empty")
	}
	if strings.ContainsRune(p, '\x00') || strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("invalid config file path %q", raw)
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("config file path %q escapes the data directory", raw)
	}
	if clean == ".phleet-addon" || strings.HasPrefix(clean, ".phleet-") {
		return "", fmt.Errorf("config file path %q is reserved", raw)
	}
	if clean == "backups" || strings.HasPrefix(clean, "backups/") {
		return "", fmt.Errorf("config file path %q is reserved for backups", raw)
	}
	return clean, nil
}

func cleanMode(raw string) (string, error) {
	m := strings.TrimSpace(raw)
	if m == "" {
		return "0644", nil
	}
	if !modeRe.MatchString(m) {
		return "", fmt.Errorf("invalid file mode %q", raw)
	}
	if len(m) == 3 {
		m = "0" + m
	}
	return m, nil
}

// RenderTemplate renders one configuration template using <% %> delimiters and
// the supplied data map. Missing keys are errors so typos surface in preview
// instead of producing broken files on a phone.
func RenderTemplate(name, content string, data map[string]any) (string, error) {
	tpl, err := template.New(name).
		Delims("<%", "%>").
		Option("missingkey=error").
		Parse(content)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}
	var b strings.Builder
	if err := tpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render template %s: %w", name, err)
	}
	if b.Len() > maxTemplateOutput {
		return "", fmt.Errorf("rendered %s exceeds %d bytes", name, maxTemplateOutput)
	}
	return b.String(), nil
}

// RenderFiles resolves schema-managed files plus custom user files. User
// overrides in cfg.Files replace the schema template body verbatim (still
// rendered as a template so variables remain available).
func RenderFiles(defs []ConfigFile, overrides map[string]string, data map[string]any) ([]RenderedFile, error) {
	if len(overrides) > maxConfigFiles || len(defs) > maxConfigFiles {
		return nil, fmt.Errorf("too many config files (limit %d)", maxConfigFiles)
	}
	seen := make(map[string]bool)
	out := make([]RenderedFile, 0, len(defs)+len(overrides))
	for _, def := range defs {
		rel, err := CleanRelPath(def.Path)
		if err != nil {
			return nil, err
		}
		if seen[rel] {
			return nil, fmt.Errorf("duplicate config file %q", rel)
		}
		seen[rel] = true
		mode, err := cleanMode(def.Mode)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		body := def.Template
		overridden := false
		if ov, ok := overrides[def.Path]; ok {
			body = ov
			overridden = true
		} else if ov, ok := overrides[rel]; ok {
			body = ov
			overridden = true
		}
		content, err := RenderTemplate(rel, body, data)
		if err != nil {
			return nil, err
		}
		out = append(out, RenderedFile{Path: rel, Content: content, Mode: mode, Overridden: overridden})
	}
	// Custom files not declared by the schema. Sort keys for deterministic
	// previews and tests.
	var extra []string
	for raw := range overrides {
		rel, err := CleanRelPath(raw)
		if err != nil {
			return nil, err
		}
		if seen[rel] {
			continue
		}
		extra = append(extra, raw)
	}
	sort.Strings(extra)
	for _, raw := range extra {
		rel, err := CleanRelPath(raw)
		if err != nil {
			return nil, err
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		content, err := RenderTemplate(rel, overrides[raw], data)
		if err != nil {
			return nil, err
		}
		out = append(out, RenderedFile{Path: rel, Content: content, Mode: "0644", Overridden: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}
