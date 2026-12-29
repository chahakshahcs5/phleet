// Command phleetd is the control plane: API, UI, agent hub and router.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"phleet/internal/cloudflare"
	"phleet/internal/config"
	"phleet/internal/edge"
	"phleet/internal/httpapi"
	"phleet/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address (keep it on loopback when using a tunnel)")
	dataDir := flag.String("data", config.DefaultDataDir(), "data directory")
	publicURL := flag.String("public-url", "", "public base URL, e.g. https://fleet.example.com")
	printTokens := flag.Bool("print-tokens", false, "print secrets to stdout on startup")
	debug := flag.Bool("debug", false, "debug logging")
	bridgeLAN := flag.Bool("bridge-lan", false, "bind addon TCP bridges to 0.0.0.0 instead of loopback")
	storageMaxMB := flag.Int("storage-max-mb", 96, "max S3 request body in MB (96 matches Cloudflare; raise it for direct/LAN use)")
	appPortsSpec := flag.String("app-ports", fmt.Sprintf("%d-%d", config.DefaultAppPortRange.Start, config.DefaultAppPortRange.End), "inclusive TCP port range allocated to project apps on each phone")
	bridgePortsSpec := flag.String("bridge-ports", fmt.Sprintf("%d-%d", config.DefaultBridgePortRange.Start, config.DefaultBridgePortRange.End), "inclusive loopback/public TCP port range for addon bridges")
	relayPortsSpec := flag.String("relay-ports", fmt.Sprintf("%d-%d", config.DefaultRelayPortRange.Start, config.DefaultRelayPortRange.End), "inclusive loopback TCP port range for cross-phone addon relays")
	publicTCPPortsSpec := flag.String("public-tcp-ports", fmt.Sprintf("%d-%d", config.DefaultPublicTCPPortRange.Start, config.DefaultPublicTCPPortRange.End), "inclusive public TCP port range for project port forwards")
	publicUDPPortsSpec := flag.String("public-udp-ports", fmt.Sprintf("%d-%d", config.DefaultPublicUDPPortRange.Start, config.DefaultPublicUDPPortRange.End), "inclusive public UDP port range reserved for project UDP forwards")
	edgeModeFlag := flag.String("edge-mode", "", "edge mode override: direct or cloudflare (defaults to edge.json or cloudflare.json)")
	domainFlag := flag.String("domain", "", "base domain override for direct edge mode (e.g. example.com)")
	panelHostFlag := flag.String("panel-host", "", "panel hostname override (defaults to domain in direct mode)")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	appPorts, err := config.ParsePortRange(*appPortsSpec, config.DefaultAppPortRange)
	if err != nil {
		log.Error("invalid -app-ports", "err", err)
		os.Exit(2)
	}
	bridgePorts, err := config.ParsePortRange(*bridgePortsSpec, config.DefaultBridgePortRange)
	if err != nil {
		log.Error("invalid -bridge-ports", "err", err)
		os.Exit(2)
	}
	relayPorts, err := config.ParsePortRange(*relayPortsSpec, config.DefaultRelayPortRange)
	if err != nil {
		log.Error("invalid -relay-ports", "err", err)
		os.Exit(2)
	}
	publicTCPPorts, err := config.ParsePortRange(*publicTCPPortsSpec, config.DefaultPublicTCPPortRange)
	if err != nil {
		log.Error("invalid -public-tcp-ports", "err", err)
		os.Exit(2)
	}
	publicUDPPorts, err := config.ParsePortRange(*publicUDPPortsSpec, config.DefaultPublicUDPPortRange)
	if err != nil {
		log.Error("invalid -public-udp-ports", "err", err)
		os.Exit(2)
	}

	cfg, err := config.Load(*dataDir)
	if err != nil {
		log.Error("cannot initialise data directory", "err", err)
		os.Exit(1)
	}
	flagPublicURL := *publicURL
	overrides := edgeOverrides{
		publicURL: flagPublicURL,
		mode:      strings.TrimSpace(*edgeModeFlag),
		domain:    strings.TrimSpace(*domainFlag),
		panelHost: strings.TrimSpace(*panelHostFlag),
	}
	cfg.Addr = *addr
	cfg.PublicURL = flagPublicURL
	cfg.BridgeLAN = *bridgeLAN
	cfg.StorageMaxBody = int64(*storageMaxMB) << 20
	cfg.AppPorts = appPorts
	cfg.BridgePorts = bridgePorts
	cfg.RelayPorts = relayPorts
	cfg.PublicTCPPorts = publicTCPPorts
	cfg.PublicUDPPorts = publicUDPPorts

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		log.Error("cannot open database", "err", err, "path", cfg.DBPath())
		os.Exit(1)
	}
	defer st.Close()
	if err := st.ResetServersOffline(); err != nil {
		log.Warn("reset server status", "err", err)
	}
	if err := st.ResetAddonsOffline(); err != nil {
		log.Warn("reset addon status", "err", err)
	}
	publishAssets(cfg, log)

	api := httpapi.New(cfg, st, log)
	ec := edgeFromConfig(cfg, overrides)
	if ec.publicURL != "" || ec.fleetHost != "" || ec.baseDomain != "" || ec.mode != "" {
		cfg.PublicURL = ec.publicURL
		api.SetEdgeFull(ec.mode, ec.publicURL, ec.fleetHost, ec.baseDomain, ec.trustCFIP, ec.ownerPrefix)
	}
	handler := api.Handler()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go janitor(ctx, st, log)
	go watchEdge(ctx, cfg, overrides, api, log)
	api.StartBackground(ctx)

	go func() {
		log.Info("phleet control plane listening", "addr", cfg.Addr, "version", config.Version, "data", cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen failed", "err", err)
			stop()
		}
	}()

	printBanner(cfg, *printTokens)

	<-ctx.Done()
	log.Info("shutting down")
	api.Hub().CloseAll()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func printBanner(cfg *config.Config, tokens bool) {
	fmt.Println()
	fmt.Println("  phleet " + config.Version)
	fmt.Println("  ─────────────────────────────────────────────")
	fmt.Printf("  UI        http://%s/\n", cfg.Addr)
	fmt.Printf("  data      %s\n", cfg.DataDir)
	fmt.Printf("  admin     %s\n", filepath.Join(cfg.DataDir, config.AdminFile))
	fmt.Printf("  agent     %s\n", filepath.Join(cfg.DataDir, config.AgentFile))
	if cfg.PublicURL != "" {
		fmt.Printf("  public    %s\n", strings.TrimRight(cfg.PublicURL, "/"))
	}
	if tokens {
		fmt.Println()
		fmt.Printf("  admin token: %s\n", cfg.AdminToken)
		fmt.Printf("  agent token: %s\n", cfg.AgentToken)
	}
	fmt.Println()
}

func janitor(ctx context.Context, st *store.Store, log *slog.Logger) {
	status := time.NewTicker(15 * time.Second)
	defer status.Stop()
	prune := time.NewTicker(time.Hour)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-status.C:
			n, err := st.MarkStaleOffline(time.Now().Add(-45 * time.Second).Unix())
			if err != nil {
				log.Warn("mark stale offline", "err", err)
			} else if n > 0 {
				log.Info("marked servers offline", "count", n)
			}
		case <-prune.C:
			cutoff := time.Now().Add(-14 * 24 * time.Hour).Unix()
			if err := st.PruneMetrics(cutoff); err != nil {
				log.Warn("prune metrics", "err", err)
			}
			if err := st.PruneAppMetrics(cutoff); err != nil {
				log.Warn("prune app metrics", "err", err)
			}
			if err := st.PruneRequestLogs(time.Now().Add(-7 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune request logs", "err", err)
			}
			if err := st.PruneProjectHistory(time.Now().Add(-30 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune deployment history", "err", err)
			}
			if err := st.PruneAlerts(time.Now().Add(-90 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune alerts", "err", err)
			}
			if err := st.PruneDrills(time.Now().Add(-90 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune restore drills", "err", err)
			}
			if err := st.PruneAddonLogs(time.Now().Add(-30 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune addon logs", "err", err)
			}
			if err := st.PruneEvents(time.Now().Add(-90 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune events", "err", err)
			}
			if err := st.PruneJobs(time.Now().Add(-7 * 24 * time.Hour).Unix()); err != nil {
				log.Warn("prune jobs", "err", err)
			}
		}
	}
}

type edgeOverrides struct {
	publicURL string
	mode      string
	domain    string
	panelHost string
}

type resolvedEdge struct {
	mode        string
	publicURL   string
	fleetHost   string
	baseDomain  string
	trustCFIP   bool
	ownerPrefix bool
}

// edgeFromConfig reads edge.json (provider-agnostic direct/Caddy mode) first,
// falling back to legacy cloudflare.json written by `phleet setup-cloudflare`.
func edgeFromConfig(cfg *config.Config, ov edgeOverrides) resolvedEdge {
	if ec, err := edge.LoadConfig(cfg.EdgeConfig()); err == nil && (ec.Domain != "" || ec.PanelHost != "" || ec.Mode != "") {
		if m := edge.NormalizeMode(ov.mode); m != "" {
			ec.Mode = m
		}
		if ov.domain != "" {
			ec.Domain = ov.domain
		}
		if ov.panelHost != "" {
			ec.PanelHost = ov.panelHost
		}
		publicURL := ec.ResolvedPublicURL()
		if ov.publicURL != "" {
			publicURL = ov.publicURL
		}
		return resolvedEdge{
			mode:        ec.ResolvedMode(),
			publicURL:   publicURL,
			fleetHost:   ec.ResolvedPanelHost(),
			baseDomain:  edge.NormalizeDomain(ec.Domain),
			trustCFIP:   ec.ShouldTrustCFIP(),
			ownerPrefix: ec.ShouldPrefixOwner(),
		}
	}
	if m := edge.NormalizeMode(ov.mode); m == edge.ModeDirect || (ov.domain != "" && m != edge.ModeCloudflare) {
		ec := edge.Config{Mode: edge.ModeDirect, Domain: ov.domain, PanelHost: ov.panelHost, PublicURL: ov.publicURL}
		return resolvedEdge{
			mode:        edge.ModeDirect,
			publicURL:   ec.ResolvedPublicURL(),
			fleetHost:   ec.ResolvedPanelHost(),
			baseDomain:  edge.NormalizeDomain(ec.Domain),
			trustCFIP:   false,
			ownerPrefix: true,
		}
	}
	conf, err := cloudflare.LoadConfig(cfg.CloudflaredConfig())
	if err != nil || conf.Domain == "" {
		return resolvedEdge{
			mode:        edge.ModeCloudflare,
			publicURL:   ov.publicURL,
			trustCFIP:   true,
			ownerPrefix: false,
		}
	}
	baseDomain := edge.NormalizeDomain(conf.Domain)
	fleetHost := conf.ResolvedPanelHost()
	publicURL := "https://" + fleetHost
	if ov.publicURL != "" {
		publicURL = ov.publicURL
	}
	return resolvedEdge{
		mode:        edge.ModeCloudflare,
		publicURL:   publicURL,
		fleetHost:   fleetHost,
		baseDomain:  baseDomain,
		trustCFIP:   true,
		ownerPrefix: false,
	}
}

func watchEdge(ctx context.Context, cfg *config.Config, ov edgeOverrides, api *httpapi.Server, log *slog.Logger) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	last := ""
	apply := func() {
		ec := edgeFromConfig(cfg, ov)
		key := fmt.Sprintf("%s|%s|%s|%s|%t|%t", ec.mode, ec.publicURL, ec.fleetHost, ec.baseDomain, ec.trustCFIP, ec.ownerPrefix)
		if key == last {
			return
		}
		last = key
		api.SetEdgeFull(ec.mode, ec.publicURL, ec.fleetHost, ec.baseDomain, ec.trustCFIP, ec.ownerPrefix)
		if ec.fleetHost != "" || ec.publicURL != "" {
			log.Info("edge configured", "mode", ec.mode, "public", ec.publicURL, "panelHost", ec.fleetHost, "baseDomain", ec.baseDomain, "trustCfIp", ec.trustCFIP, "ownerPrefix", ec.ownerPrefix)
		}
	}
	apply()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			apply()
		}
	}
}

// publishAssets copies the freshly built agent and bootstrap script next to
// the executable into the data dir so /download/* can serve them.
func publishAssets(cfg *config.Config, log *slog.Logger) {
	if err := os.MkdirAll(cfg.BinDir(), 0o700); err != nil {
		log.Warn("create bin dir", "err", err)
		return
	}
	exe, _ := os.Executable()
	exeDir := ""
	if exe != "" {
		exeDir = filepath.Dir(exe)
	}

	for _, agentName := range []string{
		"phleet-agent-linux-arm64",
		"phleet-agent-linux-arm",
		"phleet-agent-linux-amd64",
	} {
		agentTarget := filepath.Join(cfg.BinDir(), agentName)
		candidates := []string{
			filepath.Join(exeDir, "bin", agentName),
			filepath.Join(exeDir, "dist", "bin", agentName),
			filepath.Join("dist", "bin", agentName),
		}
		if copyIfChanged(agentTarget, candidates) {
			log.Info("published agent binary", "path", agentTarget)
		}
	}

	for _, sc := range []struct{ name, source string }{
		{"bootstrap.sh", "bootstrap-termux.sh"},
		{"bootstrap-root.sh", "bootstrap-android-root.sh"},
		{"bootstrap-debian.sh", "bootstrap-debian-chroot.sh"},
	} {
		scriptTarget := filepath.Join(cfg.BinDir(), sc.name)
		scriptCandidates := []string{
			filepath.Join(exeDir, "scripts", sc.source),
			filepath.Join(exeDir, "share", sc.name),
			filepath.Join(exeDir, "bin", sc.name),
			filepath.Join("scripts", sc.source),
		}
		if copyIfChanged(scriptTarget, scriptCandidates) {
			_ = os.Chmod(scriptTarget, 0o755)
			log.Info("published bootstrap script", "path", scriptTarget)
		}
	}
}

// copyIfChanged refreshes the published asset when the build changed. The old
// behaviour only copied when the target was missing, so upgrading phleetd left
// phones downloading the previous agent and bootstrap forever.
func copyIfChanged(target string, candidates []string) bool {
	for _, src := range candidates {
		if sameFile(target, src) {
			return false
		}
		in, err := os.Open(src)
		if err != nil {
			continue
		}
		tmp := target + ".tmp"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
		if err != nil {
			in.Close()
			continue
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		in.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(tmp)
			continue
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			continue
		}
		return true
	}
	return false
}

func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil || sa.IsDir() || sb.IsDir() || sa.Size() != sb.Size() {
		return false
	}
	ba, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	bb, err := os.ReadFile(b)
	if err != nil {
		return false
	}
	return bytes.Equal(ba, bb)
}
