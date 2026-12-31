---
name: Phleet Control Plane & Agent
description: Work on Phleet's Go control plane/agent architecture — HTTP API, agent protocol, workload provisioning/config/rollback, tunnel/exposures/multi-port port forwards, backups, projects, and tests.
---

# Phleet Control Plane & Agent

Use when changing API endpoints, agent messages, provisioning/lifecycle, workload config apply/rollback, exposures/tunnels, port forwards, projects, backups, auth, or store/model behavior.

## Repository map

- `cmd/phleetd` — Windows/Linux control plane (embeds built UI from `internal/webui/dist`), serves panel/API, agent WebSocket hub, scheduler/reconcile loop.
- `cmd/phleet` — operator CLI (`doctor`, `setup-cloudflare`, etc.).
- `cmd/phleet-agent` — phone/Linux agent (Termux/Android/Debian chroot/Windows?), executes `AddonSpec`/`AppSpec` plans.
- `cmd/phleet-smoke` + `internal/smoke` — runtime smoke catalog/device runner.
- `internal/model` — shared structs (`Server`, `Addon`, `AddonPlacement`, `AddonExposure`, `Project`, `Placement`, `Deployment`, etc.).
- `internal/store` — SQLite queries/migrations (`phleet.db`), backups/listeners/settings.
- `internal/httpapi` — HTTP handlers/routes/authz/verification/reconcile/tunnel port forwards/exposures/projects/addons.
- `internal/agent` — agent command handling, process supervisor, addon provisioning/config apply, port allowlist, backups/restore/promote, cleanup, container detection.
- `internal/agentproto` — WebSocket message types/request structs (CP ↔ agent).
- `internal/engines`, `internal/engines/svccatalog`, `internal/enginecfg` — engine definitions/config schema/rendering (see `phleet-engines`).
- `internal/hub`, `internal/tunnel`, `internal/edge`, `internal/placement`, `internal/secrets`, `internal/auth`, `internal/cron`, `internal/cloudflare` — supporting subsystems.
- `web/` — React/TypeScript panel (Vite); `web/src/api.ts`, `web/src/types.ts`, pages/components; build output under `internal/webui/dist`.

## Key lifecycle mechanics

- **Addons/services** live in `addons` table (`engine` ID, `service` bool, encrypted env/config, placements, exposures). `.phleet-addon` marker in data dir enforces one-time init; reprovision is idempotent, reuses data, rewrites managed config files, starts process and health-checks. `addon.config.apply` (`/api/addons/{id}/config/apply` or `/services/...`) re-renders plan, atomically writes managed files with snapshot/backup, restarts, and rolls back files/process on failure. Embedded engines save config without process restart.
- **Projects** use blue-green releases (`~/apps/<slug>/releases/...`, `current` symlink), keep five releases, rollback previous/named release; managed config files rendered per placement before build; `PHLEET_DATA_DIR` persists state. Port forwards live in `project_port_forwards` and sync target ports to the agent allowlist; extra HTTP hostname routing is not modeled for secondary project ports (raw public ports or internal reverse proxy).
- **Exposures**: addons/services default public exposure fields + `AddonExposure` rows (raw TCP/UDP port or TLS SNI+ALPN), bridges/tunnel-client/tunnel-gate leases; verify endpoints in `internal/httpapi/verify.go`, `exposures.go`, `portforwards.go`.
- **Agent addon allowlist**: `AddonPortsRequest` (`addon.ports`) updates allowed tunnel loopback ports live without restart; replay on reconnect.
- **Backups/restore**: addons use engine Backup/Restore commands; backups stored on control plane/storage/off-site rclone; restore stops workload, restores, restarts; jobs tracked in store.
- **Agent updates**: signed Ed25519 manifest served by phleetd (`update.key`), agents pin public key (`update.pub`), verify signature+SHA-256, atomic replace/exec, check every 6h. Bumping `config.Version` publishes new agents from `C:\ProgramData\phleet\bin` after deploy. Manual check: `POST /api/servers/update` (or `/api/servers/{id}/update`). New catalogue engine IDs are compiled into the agent; old agents fail provisioning with `unknown engine <id>` until updated.
- **Stopped workloads across agent restart/update**: `AppSpec.Stopped` (persisted in `~/.phleet/apps.json` or state apps.json) marks explicit control-plane stops; `restoreApps()` skips Stopped specs, `startProcess()` clears Stopped, and `stopApp`/`addonControl stop` set it. Without this, updating/restarting the agent re-adopts/restarts stopped addons until the control plane enforces `desired=stopped` on the next heartbeat. Config apply preserves `next.Stopped = !wasRunning`.
- **Container host-network runtimes**: `ruri` and `udocker` share the host network namespace; agent `loopbackForwarder` (and smoke runner's `smokeLoopbackForwarder`) bridges `127.0.0.1:<allocated Port>` to `127.0.0.1:<ContainerPort>` when the container ignores port env vars. Docker/podman use bridge `-p 127.0.0.1:<Port>:<ContainerPort>` and env rewrite (`PORT` -> ContainerPort, loopback bind -> `0.0.0.0`).

## Conventions / pitfalls

- Add new HTTP routes in `internal/httpapi/server.go` and review `internal/httpapi/authz.go` (method/path regex allowlists are easy to miss; tests often catch unauthorized/forbidden mismatches). Use `readJSON`, `apiErr`, `writeJSON`, `truthy` helpers consistently.
- Update `internal/agentproto/proto.go` when adding/changing CP↔agent messages; keep request structs JSON-compatible and update agent handlers + hub tests.
- Check `internal/store` migrations/columns when adding model fields; use transactions for multi-table deletes and cleanup listeners/leases/bridges/tunnel-client routes on delete.
- Verification endpoints (`internal/httpapi/verify.go`) and device smoke use live agent checks (`workload.verify`) + exposure probes; keep skipped checks explicit with `skip` status/reason.
- Public/loopback binding rules: raw services bind loopback and tunnel/edge handles public; do not bind public interfaces accidentally (except explicitly modeled bind IPs/edge configs).
- Config templates use `<% %>` markers and `.Options.<key>` data; avoid `<%`/`%>` inside invalid places; schema validation shares `internal/enginecfg` between CP and agent.
- Tests: `go test ./internal/httpapi ./internal/agent ./internal/store ./internal/engines -count=1` for targeted; full `go test ./...`; `go vet ./...`; race tests in CI. Windows tests cover path/rclone/cleanup behavior; Linux-only agent tests use build tags (e.g. `//go:build linux`).
- Local API smoke needs running phleetd at `http://127.0.0.1:8080`; admin token at `C:\ProgramData\phleet\admin_token` (never print/commit). Logs: `C:\ProgramData\phleet\phleetd.log`, DB `phleet.db`.
- Do not hard-code secrets or tokens in tests/logs; redact token values.

## Useful docs

`docs/architecture.md`, `docs/verification.md`, `docs/configuration-and-exposures.md`, `docs/direct-edge-and-tunnel-gate.md`, `docs/deploying-stacks.md`, `docs/ci-cd.md`, `README.md`.
