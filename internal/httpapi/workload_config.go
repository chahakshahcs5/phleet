package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"phleet/internal/agentproto"
	"phleet/internal/enginecfg"
	"phleet/internal/engines"
	"phleet/internal/model"
)

type workloadConfigView struct {
	ResourceType       string                   `json:"resourceType"`
	ResourceID         string                   `json:"resourceId"`
	Engine             string                   `json:"engine"`
	EngineName         string                   `json:"engineName"`
	Schema             []enginecfg.ConfigField  `json:"schema"`
	SchemaFiles        []enginecfg.ConfigFile   `json:"schemaFiles"`
	Config             enginecfg.WorkloadConfig `json:"config"`
	EffectiveOptions   map[string]any           `json:"effectiveOptions"`
	Preview            workloadConfigPreview    `json:"preview"`
	PreviewError       string                   `json:"previewError,omitempty"`
	CanApply           bool                     `json:"canApply"`
	Online             bool                     `json:"online"`
	CanOverrideCommand bool                     `json:"canOverrideCommand"`
}

type workloadConfigPreview struct {
	Command string                   `json:"command"`
	Env     map[string]string        `json:"env,omitempty"`
	Files   []enginecfg.RenderedFile `json:"files,omitempty"`
}

type workloadConfigBody struct {
	Config enginecfg.WorkloadConfig `json:"config"`
}

func (s *Server) loadConfigAddon(w http.ResponseWriter, r *http.Request, service bool) (model.Addon, bool) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil || a.Service != service {
		if service {
			apiErr(w, 404, errors.New("service not found"))
		} else {
			apiErr(w, 404, errors.New("addon not found"))
		}
		return model.Addon{}, false
	}
	return a, true
}

func (s *Server) primaryAddonPlacement(a model.Addon) (model.AddonPlacement, bool) {
	placements, err := s.st.ListAddonPlacements(a.ID)
	if err != nil {
		return model.AddonPlacement{}, false
	}
	for _, pl := range placements {
		if pl.Role == "primary" || pl.Role == "" {
			return pl, true
		}
	}
	return model.AddonPlacement{}, false
}

func (s *Server) workloadConfigViewFor(r *http.Request, a model.Addon) workloadConfigView {
	eng, _ := engines.Get(a.Engine)
	v := workloadConfigView{
		ResourceType:       "addon",
		ResourceID:         a.ID,
		Engine:             a.Engine,
		Config:             enginecfg.WorkloadConfig{},
		Preview:            workloadConfigPreview{},
		CanOverrideCommand: s.panelRole(r) == "admin",
	}
	if a.Service {
		v.ResourceType = "service"
	}
	if eng == nil {
		v.PreviewError = "engine definition is missing"
		return v
	}
	v.EngineName = eng.Name
	v.Schema = eng.ConfigFields
	if v.Schema == nil {
		v.Schema = []enginecfg.ConfigField{}
	}
	v.SchemaFiles = eng.ConfigFiles
	if v.SchemaFiles == nil {
		v.SchemaFiles = []enginecfg.ConfigFile{}
	}
	cfg, err := s.addonWorkloadConfig(a)
	if err != nil {
		v.PreviewError = "stored configuration could not be decrypted: " + err.Error()
		return v
	}
	v.Config = cfg
	creds, err := s.decryptAddonCreds(a)
	if err != nil {
		v.PreviewError = "credentials could not be decrypted: " + err.Error()
		return v
	}
	plan, err := engines.BuildConfigPlan(eng, addonParams(a, creds), cfg)
	if err != nil {
		v.PreviewError = err.Error()
		return v
	}
	v.EffectiveOptions = plan.Options
	v.Preview = workloadConfigPreview{
		Command: plan.Command,
		Env:     plan.Env,
		Files:   plan.Files,
	}
	pl, hasPlacement := s.primaryAddonPlacement(a)
	if hasPlacement {
		v.Online = s.hub.Online(pl.ServerID)
		v.CanApply = !eng.Embedded && v.Online
	}
	return v
}

func (s *Server) validateWorkloadConfig(r *http.Request, a model.Addon, cfg enginecfg.WorkloadConfig) error {
	if strings.TrimSpace(cfg.Command) != "" && s.panelRole(r) != "admin" {
		return errors.New("only an admin can override the start command")
	}
	eng, ok := engines.Get(a.Engine)
	if !ok {
		return fmt.Errorf("unknown engine %q", a.Engine)
	}
	creds, err := s.decryptAddonCreds(a)
	if err != nil {
		return err
	}
	_, err = engines.BuildConfigPlan(eng, addonParams(a, creds), cfg)
	return err
}

func (s *Server) saveWorkloadConfig(r *http.Request, a *model.Addon, cfg enginecfg.WorkloadConfig) error {
	if err := s.validateWorkloadConfig(r, *a, cfg); err != nil {
		return err
	}
	enc, err := s.encryptWorkloadConfig(cfg)
	if err != nil {
		return err
	}
	if err := s.st.SetAddonConfig(a.ID, enc); err != nil {
		return err
	}
	a.ConfigEnc = enc
	kind := "addon"
	if a.Service {
		kind = "service"
	}
	_ = s.st.AddEvent("ui", kind+".config.save", a.ID, a.Name)
	return nil
}

func (s *Server) handleGetWorkloadConfig(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		writeJSON(w, 200, map[string]any{"config": s.workloadConfigViewFor(r, a)})
	}
}

func (s *Server) handlePutWorkloadConfig(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		var body workloadConfigBody
		if err := readJSON(r, &body, 4<<20); err != nil {
			apiErr(w, 400, err)
			return
		}
		if err := s.saveWorkloadConfig(r, &a, body.Config); err != nil {
			apiErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]any{"config": s.workloadConfigViewFor(r, a)})
	}
}

// handleApplyWorkloadConfig validates+saves the configuration and then sends a
// self-contained configure plan to the phone, waiting for the restart health
// check. The agent rolls back its files and process on failure.
func (s *Server) handleApplyWorkloadConfig(service bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.loadConfigAddon(w, r, service)
		if !ok {
			return
		}
		if r.ContentLength != 0 {
			var body workloadConfigBody
			if err := readJSON(r, &body, 4<<20); err != nil {
				apiErr(w, 400, err)
				return
			}
			if err := s.saveWorkloadConfig(r, &a, body.Config); err != nil {
				apiErr(w, 400, err)
				return
			}
		}
		eng, okEng := engines.Get(a.Engine)
		if !okEng {
			apiErr(w, 400, fmt.Errorf("unknown engine %q", a.Engine))
			return
		}
		cfg, err := s.addonWorkloadConfig(a)
		if err != nil {
			apiErr(w, 400, err)
			return
		}
		// Validate the stored configuration even when the request had no body.
		if err := s.validateWorkloadConfig(r, a, cfg); err != nil {
			apiErr(w, 400, err)
			return
		}
		if eng.Embedded {
			writeJSON(w, 200, map[string]any{
				"ok":      true,
				"applied": false,
				"config":  s.workloadConfigViewFor(r, a),
			})
			return
		}
		pl, hasPlacement := s.primaryAddonPlacement(a)
		if !hasPlacement {
			apiErr(w, 409, errors.New("this addon has no placement"))
			return
		}
		if !s.hub.Online(pl.ServerID) {
			apiErr(w, 409, errors.New("configuration saved, but the phone is offline"))
			return
		}
		spec, err := s.addonConfigSpec(a, pl, cfg)
		if err != nil {
			apiErr(w, 500, err)
			return
		}
		callCtx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
		defer cancel()
		if _, err := s.hub.Call(callCtx, pl.ServerID, agentproto.TypeAddonConfigure, agentproto.AddonConfigureRequest{Spec: spec}); err != nil {
			kind := "addon"
			if a.Service {
				kind = "service"
			}
			_ = s.st.AddAddonLog(a.ID, fmt.Sprintf("configuration apply failed: %v", err))
			_ = s.st.AddEvent("ui", kind+".config.failed", a.ID, err.Error())
			apiErr(w, http.StatusBadGateway, fmt.Errorf("configuration saved, but applying it failed: %w", err))
			return
		}
		kind := "addon"
		if a.Service {
			kind = "service"
		}
		_ = s.st.AddAddonLog(a.ID, "configuration applied from the panel")
		_ = s.st.AddEvent("ui", kind+".config.apply", a.ID, a.Name)
		// Refresh status/state from the store; the agent also sent a running event.
		if fresh, err := s.st.GetAddon(a.ID); err == nil {
			a = fresh
		}
		writeJSON(w, 200, map[string]any{
			"ok":      true,
			"applied": true,
			"config":  s.workloadConfigViewFor(r, a),
		})
	}
}

// addonConfigSpec builds the self-contained plan sent to an agent to reconfigure
// an existing primary placement.
func (s *Server) addonConfigSpec(a model.Addon, pl model.AddonPlacement, cfg enginecfg.WorkloadConfig) (agentproto.AddonSpec, error) {
	creds, err := s.decryptAddonCreds(a)
	if err != nil {
		return agentproto.AddonSpec{}, err
	}
	dataDir := a.DataDir
	return agentproto.AddonSpec{
		AddonID:       a.ID,
		Slug:          a.Slug,
		Name:          a.Name,
		Engine:        a.Engine,
		Kind:          a.Kind,
		Role:          "primary",
		Epoch:         a.Epoch,
		Port:          pl.Port,
		DataDir:       dataDir,
		File:          addonFileAt(a, dataDir, false),
		User:          creds.User,
		Password:      creds.Password,
		Database:      creds.Database,
		Superuser:     creds.Superuser,
		SuperPassword: creds.SuperPassword,
		ReplicaUser:   creds.ReplicaUser,
		ReplicaPass:   creds.ReplicaPass,
		LeaseSeconds:  leaseSecondsFor(a),
		SizeLimitMB:   a.SizeLimitMB,
		ExtraPorts:    s.addonExtraPortTargets(a),
		Env:           cfg.Env,
		Config:        cfg,
	}, nil
}
