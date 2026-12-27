package httpapi

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"phleet/internal/agentproto"
	"phleet/internal/config"
	"phleet/internal/model"
)

const (
	settingThermalGuard = "thermal_guard"
	settingUPSGuard     = "ups_guard"
)

// ---- Thermal auto-drain & cool-down ----

func (s *Server) loadThermalGuard() model.ThermalGuardConfig {
	cfg := model.ThermalGuardConfig{DrainTempC: 55, ResumeTempC: 45}
	if raw, err := s.st.GetSetting(settingThermalGuard); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.DrainTempC <= 0 {
		cfg.DrainTempC = 55
	}
	if cfg.ResumeTempC <= 0 || cfg.ResumeTempC >= cfg.DrainTempC {
		cfg.ResumeTempC = cfg.DrainTempC - 10
	}
	return cfg
}

func (s *Server) saveThermalGuard(cfg model.ThermalGuardConfig) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.st.SetSetting(settingThermalGuard, string(b))
}

func (s *Server) handleGetThermalGuard(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, s.loadThermalGuard())
}

func (s *Server) handlePutThermalGuard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled     bool    `json:"enabled"`
		DrainTempC  float64 `json:"drainTempC"`
		ResumeTempC float64 `json:"resumeTempC"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if body.DrainTempC <= 0 {
		body.DrainTempC = 55
	}
	if body.ResumeTempC <= 0 {
		body.ResumeTempC = 45
	}
	if body.ResumeTempC >= body.DrainTempC || body.DrainTempC > 95 {
		apiErr(w, 400, errors.New("resumeTempC must be below drainTempC (<= 95)"))
		return
	}
	cfg := s.loadThermalGuard()
	cfg.Enabled = body.Enabled
	cfg.DrainTempC = body.DrainTempC
	cfg.ResumeTempC = body.ResumeTempC
	if err := s.saveThermalGuard(cfg); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "thermal_guard.update", "", fmt.Sprintf("enabled=%v drain=%.0fC resume=%.0fC", cfg.Enabled, cfg.DrainTempC, cfg.ResumeTempC))
	writeJSON(w, 200, cfg)
}

func (s *Server) evaluateThermalGuard() {
	cfg := s.loadThermalGuard()
	if !cfg.Enabled {
		return
	}
	servers, err := s.st.ListServers()
	if err != nil {
		return
	}
	changed := false
	for _, srv := range servers {
		if !s.hub.Online(srv.ID) {
			continue
		}
		latest, err := s.st.LatestMetrics(srv.ID)
		if err != nil || latest.TempC <= 0 {
			continue
		}
		managed := slices.Contains(cfg.DrainedIDs, srv.ID)
		if latest.TempC >= cfg.DrainTempC && !srv.Drain {
			if err := s.st.SetServerDrain(srv.ID, true); err == nil {
				cfg.DrainedIDs = append(cfg.DrainedIDs, srv.ID)
				cfg.LastAction = fmt.Sprintf("drained %s at %.1f°C", srv.Name, latest.TempC)
				cfg.LastActionAt = time.Now().Unix()
				changed = true
				_ = s.st.AddEvent("system", "thermal.drain", srv.ID, cfg.LastAction)
				s.triggerReconcile()
			}
		} else if managed && latest.TempC <= cfg.ResumeTempC && srv.Drain {
			if err := s.st.SetServerDrain(srv.ID, false); err == nil {
				cfg.DrainedIDs = slices.DeleteFunc(cfg.DrainedIDs, func(x string) bool { return x == srv.ID })
				cfg.LastAction = fmt.Sprintf("resumed %s at %.1f°C", srv.Name, latest.TempC)
				cfg.LastActionAt = time.Now().Unix()
				changed = true
				_ = s.st.AddEvent("system", "thermal.resume", srv.ID, cfg.LastAction)
				s.triggerReconcile()
			}
		}
	}
	if changed {
		_ = s.saveThermalGuard(cfg)
	}
}

// ---- Rooted charge-control mode ----

func (s *Server) handleChargeControl(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.hub.Online(id) {
		apiErr(w, 409, errors.New("phone is offline"))
		return
	}
	var body struct {
		Action string `json:"action"` // status | enable | disable
	}
	if r.ContentLength != 0 && r.Body != nil {
		if err := readJSON(r, &body, 16<<10); err != nil {
			apiErr(w, 400, err)
			return
		}
	}
	if body.Action == "" {
		body.Action = "status"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	env, err := s.hub.Call(ctx, id, agentproto.TypeChargeControl, agentproto.ChargeControlRequest{Action: body.Action})
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	var res agentproto.ChargeControlResponse
	_ = json.Unmarshal(env.Data, &res)
	if body.Action != "status" {
		_ = s.st.AddEvent("ui", "charge."+body.Action, id, res.Message)
	}
	writeJSON(w, 200, res)
}

// ---- UPS / power-outage shedding ----

func (s *Server) loadUPSGuard() model.UPSGuardConfig {
	cfg := model.UPSGuardConfig{MinMinutes: 30}
	if raw, err := s.st.GetSetting(settingUPSGuard); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.MinMinutes <= 0 {
		cfg.MinMinutes = 30
	}
	return cfg
}

func (s *Server) saveUPSGuard(cfg model.UPSGuardConfig) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.st.SetSetting(settingUPSGuard, string(b))
}

func (s *Server) handleGetUPSGuard(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, s.loadUPSGuard())
}

func (s *Server) handlePutUPSGuard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled     bool `json:"enabled"`
		MinMinutes  int  `json:"minMinutes"`
		ShedWorkers bool `json:"shedWorkers"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if body.MinMinutes < 5 || body.MinMinutes > 1440 {
		apiErr(w, 400, errors.New("minMinutes must be between 5 and 1440"))
		return
	}
	cfg := s.loadUPSGuard()
	cfg.Enabled = body.Enabled
	cfg.MinMinutes = body.MinMinutes
	cfg.ShedWorkers = body.ShedWorkers
	if err := s.saveUPSGuard(cfg); err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, cfg)
}

// estimateBatteryRuntimeMins estimates minutes until 0% based on the last hour
// of battery samples while off-charger. Returns -1 if indeterminate.
func estimateBatteryRuntimeMins(samples []model.Sample, currentPct int) int {
	if currentPct < 0 || len(samples) < 2 {
		return -1
	}
	first := samples[0]
	last := samples[len(samples)-1]
	dtMins := float64(last.TS-first.TS) / 60.0
	drop := float64(first.BatteryPct - last.BatteryPct)
	if dtMins < 1 || drop <= 0 {
		return -1
	}
	ratePerMin := drop / dtMins
	return int(float64(currentPct) / ratePerMin)
}

func (s *Server) evaluateUPSGuard() {
	cfg := s.loadUPSGuard()
	if !cfg.Enabled {
		return
	}
	servers, err := s.st.ListServers()
	if err != nil {
		return
	}
	since := time.Now().Add(-60 * time.Minute).Unix()
	changed := false
	for _, srv := range servers {
		if !s.hub.Online(srv.ID) {
			continue
		}
		latest, err := s.st.LatestMetrics(srv.ID)
		if err != nil || latest.BatteryPct < 0 || latest.Charging {
			s.resolveAlert("ups:" + srv.ID)
			continue
		}
		samples, err := s.st.QueryMetrics(srv.ID, since, 60)
		if err != nil {
			continue
		}
		mins := estimateBatteryRuntimeMins(samples, latest.BatteryPct)
		if mins < 0 {
			continue
		}
		cfg.LastRuntimeMins = mins
		changed = true
		if mins <= cfg.MinMinutes {
			s.fireAlert("ups:"+srv.ID, "ups_low_runtime", "critical", srv.ID,
				fmt.Sprintf("%s estimated battery runtime is ~%dm on UPS (%d%%)", srv.Name, mins, latest.BatteryPct))
			if cfg.ShedWorkers {
				if projects, err := s.st.ListProjects(); err == nil {
					for _, p := range projects {
						if p.Kind != "worker" {
							continue
						}
						if slices.Contains(cfg.ShedProjectIDs, p.ID) {
							continue
						}
						pls, _ := s.st.ListProjectPlacements(p.ID)
						for _, pl := range pls {
							if pl.ServerID == srv.ID && pl.Desired == "running" {
								_, _ = s.runProjectAction(context.Background(), p, "stop")
								cfg.ShedProjectIDs = append(cfg.ShedProjectIDs, p.ID)
								cfg.LastActionAt = time.Now().Unix()
								_ = s.st.AddEvent("system", "ups.shed_worker", p.ID, srv.Name)
							}
						}
					}
				}
			}
		} else {
			s.resolveAlert("ups:" + srv.ID)
		}
	}
	if changed {
		_ = s.saveUPSGuard(cfg)
	}
}

// ---- Fleet diagnostics bundle ----

func (s *Server) handleDiagnosticsBundle(w http.ResponseWriter, _ *http.Request) {
	stamp := time.Now().UTC().Format("20060102-150405")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=phleet-diagnostics-"+stamp+".zip")
	w.Header().Set("Cache-Control", "no-store")

	zw := zip.NewWriter(w)
	defer zw.Close()

	addJSON := func(name string, v any) {
		f, err := zw.Create(name)
		if err != nil {
			return
		}
		b, _ := json.MarshalIndent(v, "", "  ")
		_, _ = f.Write(b)
	}

	serverCount, metricRows, _ := s.st.Stats()
	publicURL, panelHost := s.Edge()
	addJSON("health.json", map[string]any{
		"version":      config.Version,
		"uptimeSec":    int64(time.Since(s.started).Seconds()),
		"agentsOnline": s.hub.Count(),
		"servers":      serverCount,
		"metricRows":   metricRows,
		"publicUrl":    publicURL,
		"panelHost":    panelHost,
		"generatedAt":  time.Now().UTC().Format(time.RFC3339),
	})

	if servers, err := s.st.ListServers(); err == nil {
		views := make([]serverView, 0, len(servers))
		for _, srv := range servers {
			views = append(views, s.view(srv))
		}
		addJSON("servers.json", views)
	}
	if projects, err := s.st.ListProjects(); err == nil {
		views := make([]projectView, 0, len(projects))
		for _, p := range projects {
			v := s.buildProjectView(p, false)
			redactProjectRepo(&v)
			views = append(views, v)
		}
		addJSON("projects.json", views)
	}
	if addons, err := s.st.ListAddons(); err == nil {
		views := make([]addonView, 0, len(addons))
		for _, a := range addons {
			views = append(views, s.buildAddonView(a, false))
		}
		addJSON("addons.json", views)
	}
	if alerts, err := s.st.ListAlerts(false, 200); err == nil {
		addJSON("alerts.json", alerts)
	}
	if events, err := s.st.ListEvents(500); err == nil {
		addJSON("events.json", events)
	}
	addJSON("policies.json", map[string]any{
		"alertRules":   s.loadRules(),
		"thermalGuard": s.loadThermalGuard(),
		"upsGuard":     s.loadUPSGuard(),
		"backupRemote": s.loadBackupRemote(),
		"backupDrill":  s.loadBackupDrill(),
	})
	_ = s.st.AddEvent("ui", "diagnostics.export", "", strings.TrimSpace(stamp))
}
