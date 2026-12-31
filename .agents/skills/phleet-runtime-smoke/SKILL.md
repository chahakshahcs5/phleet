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

Workflow: `.github/workflows/runtime-smoke.yml` (manual/focused; also weekly full container matrix in `.github/workflows/runtime-smoke-containers.yml`).

Inputs (manual/focused workflow):
- `tiers` — comma list: `static,embedded,binary,package,container` (default `static,embedded,binary`).
- `engines` — explicit comma list; bypasses tier selection and bypasses Manual skip for listed engines (do not include manual engines unless intentionally testing them).
- `exclude` — comma list to skip.
- `timeout` — per-step/per-engine Go duration (default `180s`; use `240s`–`300s` for container pulls/startup).
- `workers` — parallel engines (default `1`; container shards use `2`–`4`).
- `runtime` — `docker` (default), `udocker`, or `ruri`; selects the container runtime the smoke runner exercises.

The workflow builds `/tmp/phleet-smoke`, installs apt packages for `package` tier (`beanstalkd influxdb mariadb-server memcached mosquitto postgresql redis-server`), stops services/unloads AppArmor profiles on the runner so temp-dir DBs work, then runs the smoke runner. For `runtime=udocker` it installs proot + udocker 1.3.17 under `~/.phleet` (wrapper points to absolute `~/.phleet/udocker`, `HOME` stays per-engine so each smoke engine gets isolated udocker state). For `runtime=ruri` it installs static ruri v3.9.5/rurima v0.9.2 to `/usr/local/bin` and runs smoke **as root** with `sudo env PATH=/usr/local/bin:$PATH`; `ContainerRuntimeInstallScript` checks ruri/rurima first, and root smoke invokes the ruri branch. It copies `smoke-work/*/run.log` into `smoke-logs/` before uploading artifacts (root-owned container data dirs can break artifact globbing otherwise). `ContainerRuntimeInstallScript` runs `udocker install` when udocker is already present so each per-engine temp HOME initializes its `.udocker` state; `smokeLoopbackForwarder` bridges allocated host ports to ContainerPort for host-network runtimes (udocker/ruri), matching the agent's `loopbackForwarder`.

### Full container runtime matrix

`.github/workflows/runtime-smoke-containers.yml` is the automatable all-container sweep: matrix `runtime: [docker, udocker, ruri]` × `shard: [1,2,3]` (9 jobs, weekly schedule and workflow_dispatch). Each job runs `-tiers container -shards 3 -shard N`; `cmd/phleet-smoke` supports `-shards`/`-shard` and excludes `Manual` engines when sharding. Each shard is ~44 engines so Docker Hub anonymous pull rates are not exceeded; `fail-fast: false` keeps all runtime results. Artifacts are named `runtime-smoke-report-<runtime>-shard<N>`.

Important: Docker passing does **not** prove udocker/ruri compatibility. `realme-gt` uses udocker (`caps.containerRuntime=udocker`); rooted phones use ruri (`caps.containerRuntime=ruri` or `ruriHelper`). Use the matrix for changes to `container.go`/container catalog specs, and focused `runtime=udocker`/`runtime=ruri` runs for a single engine before publishing.

### Phone agent version skew

Catalogue entries are compiled into both `phleetd` and `phleet-agent`. If you add a new engine and create it before updating a phone agent, provisioning fails with `unknown engine <id>` even though runner smoke passed on the new commit. Check `GET /api/servers` versions; trigger online updates with `POST /api/servers/update` (or per-phone `POST /api/servers/{id}/update`); wait for `agentVersion` to match the new control-plane version before device smoke or creating new-engine workloads. Old agents also self-check every 6h, so don't wait unless necessary.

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

- **Do not run the whole 135-container tier in one CI job**: Docker Hub unauthenticated pulls are rate-limited (~100/6h per runner IP). Split container engines into shards of **≤45 engines** per workflow run (one fresh runner each). Use `-shards 3 -shard 1|2|3` or explicit `engines=`.
- Full non-container check: `-f tiers=static,embedded,binary,package -f timeout=240s -f workers=4` (package tier installs apt deps in workflow).
- Focused container run on both phone runtimes:
  `gh workflow run runtime-smoke.yml -R chahakshahcs5/phleet --ref main -f engines=mongodb -f runtime=udocker -f timeout=360s -f workers=1`
  and the same with `-f runtime=ruri`.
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
- **ruri `unknown option <arg>`**: ruri CLI syntax is `ruri [options] ROOTFS [ENTRYPOINT CMD...]`; rootfs must come before command args. `containerRunScript` builds an eval command from `.phleet-ruri.opts/.entry/.cmd` parsed out of `rurima pull` output; if rurima output format changes, inspect those files in the failed workdir. `DockerEntrypoint`/`DockerCmd` overrides apply to ruri too; `CapAdd` becomes `-k cap_<name>`.
- **ruri command exits 0 immediately with no output**: image has no explicit `ContainerSpec.Cmd`; verify `.phleet-ruri.entry`/`.phleet-ruri.cmd` were written by the awk parser after `rurima pull` (missing/misparsed config means no command passed to ruri). Seed/config files are in `<dataDir>/.phleet-ruri.*` (base dir), while the bind mount is `<dataDir>/data`.
- **udocker runs but app listening on ContainerPort instead of allocated host port**: host-network runtimes need the smoke runner's `smokeLoopbackForwarder` (mirrors agent `loopbackForwarder`) to bridge `127.0.0.1:<allocated>` → `127.0.0.1:<ContainerPort>`; confirm `smokeHostNetworkContainer()` picks udocker/ruri rather than Docker.
- **udocker slow on phone / device smoke timeout**: `udocker pull` + proot extraction of large images (MongoDB, etc.) can exceed a short device timeout; use longer timeout or test a smaller curated image first; also clean up stale `smoke-*` temp addons.
- **MongoDB under udocker/proot on Termux**: `mongod` can fail with tcmalloc `MmapAligned() failed ... size=1073741824` / sandbox VSS limitations even though the same image passes CI under udocker/ruri/Docker. Inspect phone `~/apps/<slug>/logs/app.log`; this is an Android/udocker address-space limitation, not control-plane config. Prefer `ferretdb` (SQLite-backed MongoDB wire protocol) as fallback or test Mongo on a 48-bit/rooted device.
- **Runtime-specific container failures that pass on Docker**: e.g. `ferretdb` failed under udocker with proot `invalid syntax for user ferretdb:ferretdb` until `ContainerSpec.User = "1000:1000"` was set; under ruri it failed with `ferretdb: unexpected argument NULL` until the rurima config parser skipped `Command: NULL`/`Entrypoint: NULL`. Always run focused `runtime=udocker` and `runtime=ruri` smoke, not just Docker.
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
