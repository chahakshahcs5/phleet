---
name: Phleet Runtime Smoke & Verification
description: Run, debug and extend Phleet's catalog runtime smoke (CI/local WSL) and live device smoke, including Docker rate-limit sharding, package/container tiers, AppArmor quirks, report parsing and cleanup checks.
---

# Phleet Runtime Smoke & Verification

Use this when running or fixing catalogue runtime smoke, inspecting CI reports from `.github/workflows/runtime-smoke.yml`, reproducing an engine lifecycle failure locally, or running phone/device verification.

## Verification layers

1. **Catalogue audit/golden** — `go test ./internal/engines` validates every engine definition, ConfigFields/ConfigFiles, default plan, test manifest, and `testdata/catalog_golden.json`.
2. **Unit/integration** — `go test ./...`, `go vet ./...`; httpapi integration tests cover API/auth/store/placement/verification behavior.
3. **Catalog runtime smoke** — `cmd/phleet-smoke` (`internal/smoke`): Linux host runs install/init/config/start/health/stop for selected tiers; reports `pass/fail/skip` with reason for all engines.
4. **Device smoke** — same binary `-mode device` against live phleetd: creates temporary addon/service on a phone, waits healthy, calls `/verify`, deletes/purges and checks cleanup. Use curated subsets, not full catalogue.

## CI workflow

Workflow: `.github/workflows/runtime-smoke.yml`

Inputs:
- `tiers` — comma list: `static,embedded,binary,package,container` (default `static,embedded,binary`).
- `engines` — explicit comma list; bypasses tier selection and bypasses Manual skip for listed engines (do not include manual engines unless intentionally testing them).
- `exclude` — comma list to skip.
- `timeout` — per-step/per-engine Go duration (default `180s`; use `240s`–`300s` for container pulls/startup).
- `workers` — parallel engines (default `1`; container shards use `3`–`4`).

The workflow builds `/tmp/phleet-smoke`, installs apt packages for `package` tier (`beanstalkd influxdb mariadb-server memcached mosquitto postgresql redis-server`), stops services/unloads AppArmor profiles on the runner so temp-dir DBs work, then runs the smoke runner. It copies `smoke-work/*/run.log` into `smoke-logs/` before uploading the `runtime-smoke-report` artifact (root-owned container data dirs can break artifact globbing otherwise).

### Run & inspect

```powershell
gh workflow run runtime-smoke.yml -R chahakshahcs5/phleet --ref main `
  -f engines=mysql,mongodb,clickhouse,rabbitmq,valkey,qdrant,couchdb,surrealdb `
  -f timeout=300s -f workers=2

gh run list -R chahakshahcs5/phleet --workflow runtime-smoke.yml --limit 3 --json databaseId,status,conclusion,url
gh run watch <id> -R chahakshahcs5/phleet --exit-status --interval 15

$d = "C:\Users\chaha\AppData\Local\Temp\opencode\runtime-smoke-<id>"
gh run download <id> -R chahakshahcs5/phleet -n runtime-smoke-report -D $d
$rep = Get-Content "$d\runtime-smoke-report.json" -Raw | ConvertFrom-Json
$rep.results | Where-Object { $_.status -eq 'fail' } |
  ForEach-Object { "$($_.tier) $($_.id) $($_.step) $($_.reason)" }
Get-Content "$d\smoke-logs\<id>\run.log" -Tail 60
```

`-keep-failed` is enabled in CI; failed workdirs stay in `smoke-work/<id>` with logs captured under `smoke-logs/<id>/run.log`. If artifact upload has issues, inspect `gh run view <id> --log` for runner live progress lines.

### Tier strategy / Docker Hub rate limits

- **Do not run the whole 135-container tier in one CI job**: Docker Hub unauthenticated pulls are rate-limited (~100/6h per runner IP). Split container engines into shards of **≤45 engines** per workflow run (one fresh runner each). The workflow supports `engines=` for explicit shards.
- Full non-container check: `-f tiers=static,embedded,binary,package -f timeout=240s -f workers=4` (package tier installs apt deps in workflow).
- Container shard example (use IDs from `catalog_golden.json`, excluding `cloudflare-ddns`, `derper` which are `Manual: true`).
- Some engines are manual by design in `internal/engines/testspec.go` (`adguardhome`, `nebula`, `step-ca`, `pushbits`, `online3dviewer`, `cloudflare-ddns`, `derper`). They are skipped unless explicitly included; add accurate `Notes` instead of hiding real failures.
- Transient external download 504s (Codeberg/GitHub) happen; rerun the affected engine before changing code.
- `package` tier requires PostgreSQL server binaries in PATH; workflow appends `/usr/lib/postgresql/*/bin`. Smoke runner also augments PATH with `/usr/sbin` and `/usr/lib/postgresql/*/bin`.

## Local Linux smoke from Windows (WSL)

No Go in WSL; build a Linux runner on Windows (`CGO_ENABLED=0`), then run in WSL:

```powershell
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
go build -trimpath -o dist\bin\phleet-smoke-linux-amd64 .\cmd\phleet-smoke
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
wsl.exe bash -lc "rm -rf /tmp/smoke && /mnt/c/Users/chaha/Projects/phleet/dist/bin/phleet-smoke-linux-amd64 -engines <ids> -timeout 240s -workdir /tmp/smoke -out /tmp/smoke.json -keep-failed"
```

WSL notes: `/tmp` can disappear between invocations; keep persistent temp files under `dist/` on the Windows side if needed. WSL has no root/Docker by default; package tier/installing tools is unreliable there; container tier needs Docker available (use CI for containers). Network to GitHub/Codeberg can be slow; use ≥180–240s timeout. Build artifacts under `dist/bin/` are ignored/untracked; don't commit them.

## Common failure diagnosis

- **`container ... process exited before becoming healthy`**: startup config/env issue. Read `smoke-logs/<id>/run.log` tail.
- **exit 125 / “container name already in use”**: stale container; `ContainerName` is `phleet-<slug>`. Container run script removes existing container before starting; smoke runner also cleans container/image after each engine.
- **health curl 56 / connection reset**: app listening on `127.0.0.1` inside Docker bridge instead of `0.0.0.0` or listening on a different port. Check env rewrite keys (`PORT`/`BIND`/`HOST`/`*ADDR*`) and `ContainerPort`; for a static `Env` value in a `ContainerSpec`, Docker bridge requires container-internal port and all-interface bind.
- **missing binaries on package tier**: workflow apt-install list; add new package manager packages there and ensure `AptPackage` is right.
- **permission denied in `.mariadb`/mosquitto during package smoke**: GitHub runner AppArmor profiles confine DBs to `/var/lib`; workflow unloads `/etc/apparmor.d/*` profiles before running. If adding a new package engine with a confined daemon, extend workflow setup.
- **read-only DB / missing schema for container**: prefer image-provided seed only via `ContainerSpec.SeedData: true` (currently PowerDNS); generic seeding breaks images expecting empty data dir. Seeded files are chmod-clawed writable; do not enable broadly.
- **image needs Linux capabilities**: add `CapAdd` to `ContainerSpec` (NetAlertX needs NET_RAW/NET_ADMIN/NET_BIND_SERVICE).
- **weak secret/JWT failure**: smoke uses long passwords (`smokepass-...`, 32+ chars) so services like Donetick accept them; keep ≥32.
- **container image missing native module/entrypoint mismatch**: e.g. Kutt needs `DB_CLIENT=better-sqlite3`; Mitmweb needs Docker entrypoint override; check upstream Dockerfile/config.
- **WSL smoke timeout**: WSL download/network slowness is often environmental; verify code in CI focused run before assuming regression.
- **artifact upload failed**: no `runtime-smoke-report` artifact; check `Collect smoke logs` step; failed container dirs root-owned are avoided via separate copy step.

## Device smoke

```powershell
dist\phleet-smoke.exe -mode device -url http://127.0.0.1:8080 `
  -token-file C:\ProgramData\phleet\admin_token -server realme-gt `
  -engines caddy,coredns,sqliteviewer,postgres -timeout 5m `
  -out dist\device-smoke-realme-gt.json
```

- Resolves phone name/id, requires online; skips `Manual`, missing container runtime/deps; creates temporary addon/service, waits running, runs `/verify`, deletes/purges, fails if cleanup fails; `-keep` to retain.
- Token file is secret; never paste/commit contents.
- Cleanup expectations: deleting a workload should remove files/data/proxies/listeners; verify clean state after smoke.

## After code changes

Run `gofmt`, `go test ./...`, `go vet ./...`, regenerate golden if engine definitions changed, and keep `.github/workflows/runtime-smoke.yml` sharding/notes consistent. Do not commit `dist/` temp files. See also `docs/verification.md` and `docs/architecture.md`.
