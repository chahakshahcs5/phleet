//go:build linux

package agent

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultHealthFailLimit = 3

func healthFailLimit() int {
	raw := strings.TrimSpace(os.Getenv("PHLEET_HEALTH_FAIL_LIMIT"))
	if raw == "" {
		return defaultHealthFailLimit
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return defaultHealthFailLimit
	}
	return n
}

// healthProbeLoop periodically probes each running app's local HTTP health
// endpoint to catch wedged/hung processes whose PID is still alive.
func (a *Agent) healthProbeLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	client := &http.Client{Timeout: 5 * time.Second}
	fails := map[string]int{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			limit := healthFailLimit()
			a.appsMu.Lock()
			list := make([]*appProcess, 0, len(a.apps))
			for _, p := range a.apps {
				list = append(list, p)
			}
			a.appsMu.Unlock()

			seen := map[string]bool{}
			for _, p := range list {
				p.mu.Lock()
				spec := p.spec
				running := p.status == "running" && !p.deploying && !p.stopping && p.cmd != nil
				p.mu.Unlock()
				if !running || isAddonSpec(spec) || isWorkerSpec(spec) || isStaticSpec(spec) {
					continue
				}
				port := appPort(spec)
				if port <= 0 {
					continue
				}
				seen[spec.Slug] = true
				hp := spec.HealthPath
				if hp == "" {
					hp = "/"
				}
				if !strings.HasPrefix(hp, "/") {
					hp = "/" + hp
				}
				url := fmt.Sprintf("http://127.0.0.1:%d%s", port, hp)
				pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				req, err := http.NewRequestWithContext(pctx, http.MethodGet, url, nil)
				var resp *http.Response
				if err == nil {
					resp, err = client.Do(req)
				}
				cancel()
				ok := false
				if err == nil && resp != nil {
					_ = resp.Body.Close()
					ok = resp.StatusCode < 500
				}
				if ok {
					delete(fails, spec.Slug)
					continue
				}
				fails[spec.Slug]++
				a.log.Warn("active health probe failed", "slug", spec.Slug, "count", fails[spec.Slug], "limit", limit, "err", err)
				if fails[spec.Slug] >= limit {
					delete(fails, spec.Slug)
					a.appendAppLog(spec.Slug, fmt.Sprintf("active health probe failed %d times; restarting hung process", limit))
					go func(proc *appProcess, s AppSpec) {
						if err := a.startProcess(proc, s); err != nil {
							a.log.Warn("probe restart failed", "slug", s.Slug, "err", err)
						}
					}(p, spec)
				}
			}
			for slug := range fails {
				if !seen[slug] {
					delete(fails, slug)
				}
			}
		}
	}
}
