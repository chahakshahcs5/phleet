// Command phleet-smoke runs runtime smoke tests against the engine catalogue.
//
// Catalog mode (Linux): runs install/init/start/health/stop for selected
// engines locally. Device mode: creates temporary services/addons on a real
// phone through a running phleet control plane, runs the verify API and cleans
// up.
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"phleet/internal/engines"
	"phleet/internal/smoke"
)

func main() {
	os.Exit(run())
}

func run() int {
	mode := flag.String("mode", "catalog", "catalog | device")
	tiers := flag.String("tiers", "static,embedded,binary", "comma-separated tiers for catalog mode")
	enginesCSV := flag.String("engines", "", "comma-separated engine IDs (overrides -tiers for catalog; explicit list for device)")
	excludeCSV := flag.String("exclude", "", "comma-separated engine IDs to exclude")
	workers := flag.Int("workers", 1, "catalog concurrency (sequential is safest for fixed extra ports)")
	shard := flag.Int("shard", 0, "1-based catalog shard number (requires -shards)")
	shards := flag.Int("shards", 1, "split selected catalog engines into this many shards")
	timeout := flag.Duration("timeout", 180*time.Second, "per-engine timeout (catalog) or provisioning timeout (device)")
	workdir := flag.String("workdir", "", "catalog work directory (default temp dir)")
	keep := flag.Bool("keep", false, "keep work directory / created device resources")
	keepFailed := flag.Bool("keep-failed", false, "keep failed catalog work directories")
	includeManual := flag.Bool("include-manual", false, "include engines marked manual in catalog mode")
	outPath := flag.String("out", "", "write JSON report to file ('-' for stdout)")
	list := flag.Bool("list", false, "list selected engines and exit")
	// Device mode flags.
	url := flag.String("url", "http://127.0.0.1:8080", "control plane URL (device mode)")
	token := flag.String("token", "", "admin token (device mode)")
	tokenFile := flag.String("token-file", "", "file containing admin token (device mode)")
	server := flag.String("server", "", "target phone name or id (device mode)")
	nameBase := flag.String("name-prefix", "smoke", "prefix for temporary device resources")
	flag.Parse()

	if *mode == "device" {
		tok := strings.TrimSpace(*token)
		if tok == "" && strings.TrimSpace(*tokenFile) != "" {
			b, err := os.ReadFile(*tokenFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "read token file: %v\n", err)
				return 2
			}
			tok = strings.TrimSpace(string(b))
		}
		if strings.TrimSpace(*server) == "" {
			fmt.Fprintln(os.Stderr, "-server is required in device mode")
			return 2
		}
		if strings.TrimSpace(*enginesCSV) == "" {
			fmt.Fprintln(os.Stderr, "-engines is required in device mode")
			return 2
		}
		listIDs := splitList(*enginesCSV)
		if *list {
			for _, id := range listIDs {
				fmt.Println(id)
			}
			return 0
		}
		rep, err := smoke.RunDevice(smoke.DeviceOptions{
			URL: *url, Token: tok, Server: *server, Engines: listIDs,
			Timeout: *timeout, Keep: *keep, NameBase: *nameBase,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "device smoke failed: %v\n", err)
			return 2
		}
		printDeviceReport(rep)
		if err := writeOut(rep, *outPath); err != nil {
			fmt.Fprintf(os.Stderr, "write report: %v\n", err)
			return 2
		}
		if rep.Summary.Failed > 0 {
			return 1
		}
		return 0
	}

	include := smoke.ParseSet(*enginesCSV)
	exclude := smoke.ParseSet(*excludeCSV)
	if *shards > 1 {
		if *shard < 1 || *shard > *shards {
			fmt.Fprintln(os.Stderr, "-shard must be between 1 and -shards")
			return 2
		}
		tiersSet := smoke.ParseSet(*tiers)
		var candidates []string
		if len(include) > 0 {
			for id := range include {
				if !exclude[id] {
					candidates = append(candidates, id)
				}
			}
		} else {
			for _, e := range engines.All() {
				if exclude[e.ID] {
					continue
				}
				if e.Test != nil {
					if e.Test.Manual {
						continue
					}
					if len(tiersSet) > 0 && !tiersSet[strings.ToLower(e.Test.Tier)] {
						continue
					}
				}
				candidates = append(candidates, e.ID)
			}
		}
		sort.Strings(candidates)
		start := (*shard - 1) * len(candidates) / *shards
		end := *shard * len(candidates) / *shards
		include = map[string]bool{}
		for _, id := range candidates[start:end] {
			include[id] = true
		}
	}
	if *list {
		all := engines.All()
		sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
		for _, e := range all {
			if len(include) > 0 && !include[e.ID] {
				continue
			}
			tier, probe, reqs, notes := "", "", "", ""
			if e.Test != nil {
				tier, probe, notes = e.Test.Tier, e.Test.Probe, e.Test.Notes
				reqs = strings.Join(e.Test.Requires, ",")
			}
			fmt.Printf("%-28s %-10s %-6s %-28s %s\n", e.ID, tier, probe, reqs, notes)
		}
		return 0
	}
	rep := smoke.RunCatalog(smoke.Options{
		Tiers:         smoke.ParseSet(*tiers),
		Include:       include,
		Exclude:       exclude,
		IncludeManual: *includeManual,
		Workers:       *workers,
		Timeout:       *timeout,
		WorkDir:       *workdir,
		Keep:          *keep,
		KeepFailed:    *keepFailed,
		OnResult: func(r smoke.Result) {
			if r.Status == smoke.StatusSkip {
				return
			}
			fmt.Fprintln(os.Stderr, "  "+smoke.FormatResultLine(r))
		},
	})
	smoke.PrintReport(rep, os.Stdout)
	if err := writeOut(rep, *outPath); err != nil {
		fmt.Fprintf(os.Stderr, "write report: %v\n", err)
		return 2
	}
	if rep.Summary.Failed > 0 {
		return 1
	}
	return 0
}

func splitList(csv string) []string {
	var out []string
	for _, p := range strings.Split(csv, ",") {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func writeOut(rep any, path string) error {
	b, err := smoke.MarshalReport(rep)
	if err != nil {
		return err
	}
	if path == "" {
		return smoke.WriteJSONBytes(b, "-")
	}
	return smoke.WriteJSONBytes(b, path)
}

func printDeviceReport(rep smoke.DeviceReport) {
	fmt.Printf("\nDevice smoke [%s] server=%s: total=%d passed=%d failed=%d skipped=%d\n",
		rep.Mode, rep.Server, rep.Summary.Total, rep.Summary.Passed, rep.Summary.Failed, rep.Summary.Skipped)
	for _, r := range rep.Results {
		line := fmt.Sprintf("  %-4s %-12s %-24s %-8s %6dms", strings.ToUpper(r.Status), r.Kind, r.Engine, r.Server, r.DurationMS)
		if r.Reason != "" {
			reason := strings.SplitN(r.Reason, "\n", 2)[0]
			if len(reason) > 160 {
				reason = reason[:160] + "…"
			}
			line += "  " + reason
		}
		fmt.Println(line)
	}
}
