package engines

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"phleet/internal/enginecfg"
)

// ConfigPlan is the fully resolved result of applying a WorkloadConfig to an
// engine: validated options, managed files, process environment and the final
// start command. The control plane uses it for previews and the agent executes
// exactly the same plan.
type ConfigPlan struct {
	Options map[string]any           `json:"options"`
	Files   []enginecfg.RenderedFile `json:"files,omitempty"`
	Env     map[string]string        `json:"env,omitempty"`
	Command string                   `json:"command"`
	Params  Params                   `json:"-"`
}

// TemplateData builds the data map available to config file and command
// templates. Option values are always under "Options".
func TemplateData(p Params, options map[string]any) map[string]any {
	if options == nil {
		options = map[string]any{}
	}
	return map[string]any{
		"Options":       options,
		"Port":          p.Port,
		"DataDir":       p.DataDir,
		"File":          p.File,
		"User":          p.User,
		"Password":      p.Password,
		"Database":      p.Database,
		"Superuser":     p.Superuser,
		"SuperPassword": p.SuperPassword,
		"ReplicaUser":   p.ReplicaUser,
		"ReplicaPass":   p.ReplicaPass,
		"Slug":          p.Slug,
		"Name":          p.Name,
		"AddonID":       p.AddonID,
	}
}

// BuildConfigPlan validates a workload config against the engine schema and
// renders its files, environment and start command.
func BuildConfigPlan(eng *Engine, p Params, cfg enginecfg.WorkloadConfig) (ConfigPlan, error) {
	if eng == nil {
		return ConfigPlan{}, errors.New("unknown engine")
	}
	options, err := enginecfg.ResolveOptions(eng.ConfigFields, cfg.Options)
	if err != nil {
		return ConfigPlan{}, err
	}
	p.Options = options
	env, err := enginecfg.ResolveEnv(eng.ConfigFields, options, cfg.Env)
	if err != nil {
		return ConfigPlan{}, err
	}
	data := TemplateData(p, options)
	files, err := enginecfg.RenderFiles(eng.ConfigFiles, cfg.Files, data)
	if err != nil {
		return ConfigPlan{}, err
	}
	var command string
	switch {
	case strings.TrimSpace(cfg.Command) != "":
		command, err = enginecfg.RenderTemplate("command", cfg.Command, data)
		if err != nil {
			return ConfigPlan{}, err
		}
	case strings.TrimSpace(eng.RunTemplate) != "":
		command, err = enginecfg.RenderTemplate("command", eng.RunTemplate, data)
		if err != nil {
			return ConfigPlan{}, err
		}
	default:
		if eng.Run != nil {
			command = eng.Run(p)
		}
	}
	return ConfigPlan{
		Options: options,
		Files:   files,
		Env:     env,
		Command: strings.TrimSpace(command),
		Params:  p,
	}, nil
}

// FileBackup is the previous on-device state of one managed config file.
type FileBackup struct {
	Path    string
	Existed bool
	Data    []byte
	Mode    os.FileMode
}

func parseFileMode(raw string) (os.FileMode, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0o644, nil
	}
	n, err := strconv.ParseUint(raw, 8, 32)
	if err != nil || n > 0o7777 {
		return 0, fmt.Errorf("invalid file mode %q", raw)
	}
	return os.FileMode(n), nil
}

func resolveConfigPath(dir, rel string) (string, error) {
	clean, err := enginecfg.CleanRelPath(rel)
	if err != nil {
		return "", err
	}
	base, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(base, filepath.FromSlash(clean))
	relCheck, err := filepath.Rel(base, full)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return "", fmt.Errorf("config file path %q escapes the data directory", rel)
	}
	return full, nil
}

// WriteConfigFiles atomically writes rendered files under dir. Paths are
// validated again here even though the control plane already validated them.
func WriteConfigFiles(dir string, files []enginecfg.RenderedFile) error {
	for _, f := range files {
		full, err := resolveConfigPath(dir, f.Path)
		if err != nil {
			return err
		}
		mode, err := parseFileMode(f.Mode)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Path, err)
		}
		if st, err := os.Lstat(full); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to replace symlink config file %s", f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fmt.Errorf("create config directory for %s: %w", f.Path, err)
		}
		if err := writeFileAtomic(full, []byte(f.Content), mode); err != nil {
			return fmt.Errorf("write %s: %w", f.Path, err)
		}
	}
	return nil
}

// SnapshotConfigFiles captures the current state of every file that
// WriteConfigFiles is about to replace, so a failed apply can roll back.
func SnapshotConfigFiles(dir string, files []enginecfg.RenderedFile) ([]FileBackup, error) {
	backups := make([]FileBackup, 0, len(files))
	for _, f := range files {
		full, err := resolveConfigPath(dir, f.Path)
		if err != nil {
			return nil, err
		}
		b := FileBackup{Path: f.Path}
		st, err := os.Lstat(full)
		if err != nil {
			if os.IsNotExist(err) {
				backups = append(backups, b)
				continue
			}
			return nil, fmt.Errorf("inspect %s: %w", f.Path, err)
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing to replace symlink config file %s", f.Path)
		}
		if st.IsDir() {
			return nil, fmt.Errorf("config path %s is a directory", f.Path)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f.Path, err)
		}
		b.Existed = true
		b.Data = data
		b.Mode = st.Mode().Perm()
		backups = append(backups, b)
	}
	return backups, nil
}

// RestoreConfigFiles puts files back into the state captured by
// SnapshotConfigFiles. Files that did not exist before are removed.
func RestoreConfigFiles(dir string, backups []FileBackup) error {
	var firstErr error
	for _, b := range backups {
		full, err := resolveConfigPath(dir, b.Path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !b.Existed {
			if err := os.Remove(full); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = fmt.Errorf("remove %s: %w", b.Path, err)
			}
			continue
		}
		if err := writeFileAtomic(full, b.Data, b.Mode); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("restore %s: %w", b.Path, err)
		}
	}
	return firstErr
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".phleet-cfg-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	var renameErr error
	for i := 0; i < 4; i++ {
		if renameErr = os.Rename(tmpPath, path); renameErr == nil {
			cleanup = false
			return os.Chmod(path, mode)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return renameErr
}
