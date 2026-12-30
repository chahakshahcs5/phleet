package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"phleet/internal/enginecfg"
	"phleet/internal/model"
	"phleet/internal/secrets"
)

func (s *Server) decryptProjectConfig(p model.Project) (enginecfg.WorkloadConfig, error) {
	if p.ConfigEnc == "" {
		return enginecfg.WorkloadConfig{}, nil
	}
	raw, err := secrets.Decrypt(s.cfg.SessionKey, p.ConfigEnc)
	if err != nil {
		return enginecfg.WorkloadConfig{}, err
	}
	return enginecfg.DecodeStored(raw)
}

func (s *Server) encryptProjectConfig(cfg enginecfg.WorkloadConfig) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return secrets.Encrypt(s.cfg.SessionKey, raw)
}

func (s *Server) projectPreviewPlacement(p model.Project) model.Placement {
	placements, err := s.st.ListProjectPlacements(p.ID)
	if err != nil || len(placements) == 0 {
		return model.Placement{ProjectID: p.ID, ServerID: p.PinnedServer}
	}
	for _, pl := range placements {
		if pl.Desired != "stopped" && pl.Port > 0 {
			return pl
		}
	}
	return placements[0]
}

func (s *Server) projectConfigTemplateData(p model.Project, pl model.Placement, env map[string]string) map[string]any {
	serverID := pl.ServerID
	if serverID == "" {
		serverID = p.PinnedServer
	}
	dataDir := path.Join(s.serverHome(serverID), "apps", p.Slug, "shared", "data")
	hostname := p.CustomHostname
	if hostname == "" {
		hostname = p.Hostname
	}
	if env == nil {
		env = map[string]string{}
	}
	return map[string]any{
		"Options":       map[string]any{},
		"Port":          pl.Port,
		"DataDir":       dataDir,
		"File":          "",
		"User":          "",
		"Password":      "",
		"Database":      "",
		"Superuser":     "",
		"SuperPassword": "",
		"ReplicaUser":   "",
		"ReplicaPass":   "",
		"Slug":          p.Slug,
		"Name":          p.Name,
		"AddonID":       "",
		"Hostname":      hostname,
		"Kind":          p.Kind,
		"Env":           env,
	}
}

func (s *Server) renderProjectConfigFiles(p model.Project, pl model.Placement, env map[string]string, cfg enginecfg.WorkloadConfig) ([]enginecfg.RenderedFile, error) {
	if len(cfg.Files) == 0 {
		return nil, nil
	}
	return enginecfg.RenderFiles(nil, cfg.Files, s.projectConfigTemplateData(p, pl, env))
}

func (s *Server) projectConfigView(p model.Project) workloadConfigView {
	v := workloadConfigView{
		ResourceType:     "project",
		ResourceID:       p.ID,
		Engine:           "project",
		EngineName:       "Project (" + projectKindLabel(p.Kind) + ")",
		Schema:           []enginecfg.ConfigField{},
		SchemaFiles:      []enginecfg.ConfigFile{},
		Config:           enginecfg.WorkloadConfig{},
		EffectiveOptions: map[string]any{},
		Preview:          workloadConfigPreview{},
	}
	env, envErr := s.decryptEnv(p)
	if envErr != nil {
		v.PreviewError = "environment could not be decrypted: " + envErr.Error()
		env = map[string]string{}
	}
	cfg, cfgErr := s.decryptProjectConfig(p)
	if cfgErr != nil {
		v.PreviewError = "stored configuration could not be decrypted: " + cfgErr.Error()
		return v
	}
	v.Config = enginecfg.WorkloadConfig{Env: env, Files: cfg.Files}
	pl := s.projectPreviewPlacement(p)
	files, err := s.renderProjectConfigFiles(p, pl, env, cfg)
	if err != nil {
		if v.PreviewError == "" {
			v.PreviewError = err.Error()
		}
	} else {
		v.Preview.Files = files
	}
	v.Preview.Command = p.StartCmd
	v.Preview.Env = env
	if placements, err := s.st.ListProjectPlacements(p.ID); err == nil {
		for _, placement := range placements {
			if s.hub.Online(placement.ServerID) {
				v.Online = true
				break
			}
		}
	}
	if p.Kind == "stack" {
		v.PreviewError = "stacks do not deploy a process of their own; configure each service"
	}
	// Project config files are rendered into each new release during deploy, so
	// there is no separate in-place apply step.
	v.CanApply = false
	v.CanOverrideCommand = false
	return v
}

func projectKindLabel(kind string) string {
	switch kind {
	case "static":
		return "static site"
	case "worker":
		return "worker"
	case "stack":
		return "stack"
	default:
		return "web app"
	}
}

func (s *Server) handleGetProjectConfig(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if p.Kind == "stack" {
		apiErr(w, 400, errors.New("configure each service in the stack; a stack itself has no runtime configuration"))
		return
	}
	writeJSON(w, 200, map[string]any{"config": s.projectConfigView(p)})
}

func (s *Server) handlePutProjectConfig(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if p.Kind == "stack" {
		apiErr(w, 400, errors.New("configure each service in the stack; a stack itself has no runtime configuration"))
		return
	}
	var body workloadConfigBody
	if err := readJSON(r, &body, 4<<20); err != nil {
		apiErr(w, 400, err)
		return
	}
	cfg := body.Config
	if strings.TrimSpace(cfg.Command) != "" {
		apiErr(w, 400, errors.New("use the project start command setting instead of a config command override"))
		return
	}
	if len(cfg.Options) > 0 {
		apiErr(w, 400, errors.New("projects do not define structured options; only files and environment are configurable"))
		return
	}
	env, err := enginecfg.ResolveEnv(nil, nil, cfg.Env)
	if err != nil {
		apiErr(w, 400, err)
		return
	}
	// Validate every file path and template now, before saving or deploying.
	pl := s.projectPreviewPlacement(p)
	cleanCfg := enginecfg.WorkloadConfig{Files: cfg.Files}
	if _, err := s.renderProjectConfigFiles(p, pl, env, cleanCfg); err != nil {
		apiErr(w, 400, err)
		return
	}
	configEnc, err := s.encryptProjectConfig(cleanCfg)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	envEnc := ""
	if len(env) > 0 {
		envEnc, err = s.encryptEnv(env)
		if err != nil {
			apiErr(w, 500, err)
			return
		}
	}
	if err := s.st.SetProjectRuntimeConfig(p.ID, configEnc, envEnc); err != nil {
		apiErr(w, 500, err)
		return
	}
	p.ConfigEnc = configEnc
	p.EnvEnc = envEnc
	_ = s.st.AddEvent("ui", "project.config.save", p.ID, fmt.Sprintf("%d file(s), %d env var(s)", len(cleanCfg.Files), len(env)))
	go s.syncTasksForProject(p.ID)
	writeJSON(w, 200, map[string]any{"config": s.projectConfigView(p)})
}
