//go:build linux

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"phleet/internal/agentproto"
	"phleet/internal/engines"
)

// handleConfigureAddon applies a new workload configuration to an existing
// addon or service without re-running init or re-downloading the engine.
// Managed files are written atomically, the process is restarted against the
// rendered command and health-checked; on any failure the previous files and
// spec are restored and the old process is started again.
func (a *Agent) handleConfigureAddon(spec agentproto.AddonSpec, emit func(agentproto.AddonEvent)) error {
	eng, ok := engines.Get(spec.Engine)
	if !ok {
		return fmt.Errorf("unknown engine %q", spec.Engine)
	}
	if !slugRe.MatchString(spec.Slug) {
		return errors.New("invalid slug")
	}
	logf := func(format string, args ...any) {
		if emit != nil {
			emit(agentproto.AddonEvent{AddonID: spec.AddonID, Phase: "log", Line: fmt.Sprintf(format, args...)})
		}
	}
	dir, err := a.addonDir(spec.DataDir)
	if err != nil {
		return err
	}
	if eng.Embedded {
		// Embedded engines (SQLite/DuckDB) have no supervised process. Config
		// files are still written so future versions can use them.
	}
	if st, err := os.Stat(filepath.Join(dir, ".phleet-addon")); err != nil || st.IsDir() {
		return errors.New("addon is not provisioned; apply configuration only after it has been installed")
	}

	params := paramsForSpec(spec)
	plan, err := engines.BuildConfigPlan(eng, params, spec.Config)
	if err != nil {
		return err
	}
	params = plan.Params

	a.addonMu.Lock()
	defer a.addonMu.Unlock()

	a.appsMu.Lock()
	p := a.apps[spec.Slug]
	a.appsMu.Unlock()
	if p == nil {
		return fmt.Errorf("addon %q is not installed on this phone", spec.Slug)
	}
	p.mu.Lock()
	prev := p.spec
	prevStatus := p.status
	p.mu.Unlock()
	wasRunning := prevStatus != "stopped"

	// Snapshot every file we may touch before changing anything.
	backups, err := engines.SnapshotConfigFiles(dir, plan.Files)
	if err != nil {
		return err
	}
	if len(plan.Files) > 0 {
		logf("writing %d configuration file(s)", len(plan.Files))
		if err := engines.WriteConfigFiles(dir, plan.Files); err != nil {
			_ = engines.RestoreConfigFiles(dir, backups)
			return err
		}
	}

	extraPorts := mergeExtraPorts(eng, spec.ExtraPorts)
	next := prev
	next.AddonID = spec.AddonID
	next.Name = spec.Name
	next.Slug = spec.Slug
	next.Kind = enginesKind(eng)
	next.Addon = true
	next.Embedded = eng.Embedded
	next.Role = prev.Role
	next.Port = spec.Port
	next.ContainerPort = eng.ContainerPort
	next.ExtraPorts = extraPorts
	next.StartCmd = plan.Command
	next.HealthCmd = eng.Health(params)
	next.LeaseSeconds = spec.LeaseSeconds
	next.ReleaseDir = dir
	next.DataDir = dir
	next.StopSignal = eng.StopSignal
	next.StopTimeout = eng.StopTimeout
	next.Stopped = !wasRunning
	next.Env = mergeStringMaps(spec.Env, plan.Env)
	next.Config = spec.Config
	next.DeployStatus = "starting"
	next.UpdatedAt = time.Now().Unix()
	if prev.Role != "standby" {
		next.LagCmd = engines.LagCommand(eng.ID, params)
	}
	if eng.Runtime == "static" {
		next.Kind = "static"
		next.StaticDir = "www"
		next.COOPCOEP = eng.COOPCOEP
		next.StartCmd = ""
	}

	if !wasRunning {
		// Preserve the stopped state: apply files and remember the new spec
		// without starting the process.
		p.mu.Lock()
		next.DeployStatus = "active"
		p.spec = next
		p.mu.Unlock()
		a.saveApps()
		logf("configuration saved; %s is stopped", eng.Name)
		return nil
	}

	logf("restarting %s with the new configuration", eng.Name)
	if err := a.startProcess(p, next); err != nil {
		_ = engines.RestoreConfigFiles(dir, backups)
		if rerr := a.startProcess(p, prev); rerr != nil {
			a.log.Warn("restore previous config failed", "slug", spec.Slug, "err", rerr)
		}
		return fmt.Errorf("restart failed: %w", err)
	}

	ctx, cancel := context.WithTimeout(a.ctx, 120*time.Second)
	defer cancel()
	alive := func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.cmd != nil || eng.Embedded || p.static != nil
	}
	if err := a.waitAddonHealthy(ctx, spec.Port, next.HealthCmd, 90*time.Second, alive); err != nil {
		a.stopProcess(p)
		_ = engines.RestoreConfigFiles(dir, backups)
		if rerr := a.startProcess(p, prev); rerr != nil {
			a.log.Warn("rollback to previous config failed", "slug", spec.Slug, "err", rerr)
		} else {
			rctx, rcancel := context.WithTimeout(a.ctx, 45*time.Second)
			_ = a.waitAddonHealthy(rctx, prev.Port, prev.HealthCmd, 30*time.Second, func() bool {
				p.mu.Lock()
				defer p.mu.Unlock()
				return p.cmd != nil || eng.Embedded || p.static != nil
			})
			rcancel()
		}
		return fmt.Errorf("health check failed with the new configuration: %w", err)
	}

	p.mu.Lock()
	p.spec.DeployStatus = "active"
	p.spec.UpdatedAt = time.Now().Unix()
	p.mu.Unlock()
	a.saveApps()
	logf("configuration applied")
	if emit != nil {
		emit(agentproto.AddonEvent{AddonID: spec.AddonID, Phase: "status", Status: "running"})
	}
	return nil
}
