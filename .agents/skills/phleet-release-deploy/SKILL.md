---
name: Phleet Release & Local Deploy
description: Build Phleet binaries/agents, bump version, deploy/restart the Windows phleetd scheduled task via a UAC-elevated update, publish GitHub releases/tags, and verify health and agent binaries.
---

# Phleet Release & Local Deploy

Use for version bumps, local Windows deployment/restart of `phleetd`, publishing a GitHub release, or refreshing built agents/bootstrap assets.

## Versioning

- Source default version: `internal/config/config.go` → `var Version = "0.x.y"`.
- Bump `Version` in the same commit as release changes before local builds/tags (local build won't get the linter-injected version unless set).
- GitHub release workflow injects `-X phleet/internal/config.Version=<tag-without-v>`, but the committed default should match the release.
- If a release is already published with a bug, do **not** move/delete the tag; ship a new patch version (e.g. v0.18.13 → v0.18.14).

## Build locally (Windows)

```powershell
.\scripts\build.ps1            # full: npm ci + typecheck/build UI, go vet, go test ./..., build binaries
.\scripts\build.ps1 -SkipWeb   # reuse internal/webui/dist (UI unchanged)
```

Outputs:
- `dist\phleetd.exe` (control plane with embedded UI), `dist\phleet.exe` (CLI)
- `dist\bin\phleet-agent-linux-arm64` / `-linux-arm` (built with Go 1.22 + `go122.mod` for Android 10 seccomp), `-linux-amd64`
- `dist\bin\phleetd-linux-amd64`, plus bootstrap scripts (`bootstrap.sh`, `bootstrap-root.sh`, `bootstrap-debian.sh`)

Notes:
- Web build may dirty CRLF in `internal/webui/dist/.gitkeep`; restore with `git checkout -- internal/webui/dist/.gitkeep` before committing.
- Build script tests take ~1–2 min; it may run in background in this harness — wait for completion notice before deploying.
- `dist\` is untracked/ignored; never commit built binaries or temp scripts.

## Local Windows deployment (UAC)

Deployment scripts:
- `dist\deploy-local-update.ps1` (requires admin) — copies `dist\bin\*` to `C:\ProgramData\phleet\bin`, then runs `dist\apply-update.ps1`.
- `dist\apply-update.ps1` (requires admin) — stops scheduled task `phleetd`, backs up SQLite DB (`C:\ProgramData\phleet\phleet-pre-update-<stamp>.db`), swaps `dist\phleetd.exe` / `dist\phleetd.new.exe` (keeps previous as `phleetd.prev.exe`), starts scheduled task, waits for `http://127.0.0.1:8080/healthz`, logs transcript to `C:\ProgramData\phleet\apply-update.log`.

Before elevated run, ensure `dist\phleetd.new.exe` is the new build:

```powershell
Copy-Item dist\phleetd.exe dist\phleetd.new.exe -Force
$script = 'C:\Users\chaha\Projects\phleet\dist\deploy-local-update.ps1'
Start-Process powershell.exe -Verb RunAs -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File',"`"$script`"") -Wait
```

This triggers a Windows UAC prompt; the user approves it. After completion verify:

```powershell
Invoke-RestMethod http://127.0.0.1:8080/healthz -TimeoutSec 5 | ConvertTo-Json -Compress
Get-Content C:\ProgramData\phleet\apply-update.log -Tail 30
Get-ChildItem C:\ProgramData\phleet\bin | Select-Object Name,LastWriteTime
```

- Local service is a SYSTEM scheduled task named `phleetd`, data dir `C:\ProgramData\phleet`, panel `http://127.0.0.1:8080`.
- Admin/agent tokens live in `C:\ProgramData\phleet\admin_token` / `agent_token` — use them without printing/committing contents.
- Deploy publishes updated agent binaries/bootstrap into `C:\ProgramData\phleet\bin`; agents self-update from the signed manifest (check every 6h, or trigger `POST /api/servers/update` / Server → Settings → Check for update). For new catalog engine IDs, phones must run the new agent version before creating those addons (`unknown engine <id>` is agent skew). Existing service/addon binaries are not auto-upgraded by catalog bumps (see `phleet-engines`).
- Agent self-update/restart does not restart explicitly stopped workloads after `6926c4a` (`AppSpec.Stopped`); see `phleet-control-plane`.
- Container changes require runtime-specific smoke (docker + udocker + ruri) before release; see `phleet-runtime-smoke` and `.github/workflows/runtime-smoke-containers.yml`.
- `dist\restart-phleetd.ps1` only restarts a manual console instance; prefer `deploy-local-update.ps1` for scheduled task.

## GitHub release

Workflow: `.github/workflows/release.yml` triggers on tag `v*` or workflow_dispatch with `tag`. It builds Linux/Windows control plane/CLI, agents (arm64/arm with Go 1.22, amd64), bootstraps, `SHA256SUMS`, and creates the release via `softprops/action-gh-release@v2`.

```powershell
git add -A
git commit -m "chore(release): bump version to X.Y.Z"
git push origin main
git tag vX.Y.Z
git push origin vX.Y.Z
gh run list -R chahakshahcs5/phleet --workflow Release --limit 3 --json databaseId,status,conclusion,url
gh release view vX.Y.Z -R chahakshahcs5/phleet --json tagName,isDraft,url
```

- Prefer tag push after tests/CI and relevant runtime smoke pass (or at least focused smoke for changed engines). Verify workflow success and release is published.
- Also confirm regular CI (`.github/workflows/ci.yml`: windows + go test/vet/race/vuln scan/build) is green on the commit.
- Runtime smoke verification for changed engines: see `phleet-runtime-smoke`.

## Quick pre-release checklist

1. `git status --short` clean except intended changes.
2. `go test ./...` / `go vet ./...` (or build script).
3. Runtime smoke for changed engine IDs; golden updated if catalog changed.
4. Version bump committed; tag pushed; Release workflow succeeded.
5. Local build `dist\phleetd.exe` has expected version after deploy (`/healthz.version`).
