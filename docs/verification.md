# Verification & Testing Strategy

phleet verifies workloads at three layers: catalogue validity, installed-instance
health/exposure, and optional runtime smoke testing. The layers are independent
so a broken edge does not mask an invalid engine definition, and a definition
check does not depend on a phone being online.

## 1. Catalogue verification (all engines, every CI run)

`internal/engines/catalog_audit_test.go` validates every service and addon:

- identity/runtime/default port/extra ports
- container/static/embedded consistency
- config schema: unique keys, valid types, envVar names, select defaults,
  min/max, default options must validate
- default config plan renders: start command, health command, env and managed
  files (no leftover `<%` markers, no traversal)
- test manifest (`TestSpec`) validity and required dependencies

`TestCatalogGolden` snapshots the resolved default plan for every engine into
`internal/engines/testdata/catalog_golden.json`. After an intentional change,
regenerate and review the diff:

```bash
UPDATE_CATALOG_GOLDEN=1 go test ./internal/engines -run TestCatalogGolden
git diff internal/engines/testdata/catalog_golden.json
```

### Per-engine test manifest

Every `Engine` carries a `test` object (populated by `internal/engines/testspec.go`):

```json
{
  "tier": "binary",
  "probe": "http",
  "requires": ["postgres"],
  "manual": false,
  "notes": "Requires a PostgreSQL DATABASE_URL."
}
```

- `tier`: `static`, `binary`, `package`, `container`, `embedded`, `manual`
- `probe`: `http`, `tcp`, `udp`, `dns`, `file`, `none`
- `requires`: dependencies a runtime smoke run needs (e.g. `postgres`,
  `container-runtime`, `package-manager`)
- exposed on the existing `/api/addons/engines` and `/api/services/engines`
  responses, and recorded in the golden manifest.

Runtime smoke runners can group engines by tier/requirements without parsing
Go source. Recommended CI split:

- every PR: catalogue audit + golden + unit/integration tests
- nightly: `binary`/`package`/`embedded` smoke on Linux amd64/arm64
- weekly/curated: container + manual services where a runtime is available +
  a small Termux phone subset

## 2. Installed workload verification

`POST /api/addons/{id}/verify` and `POST /api/services/{id}/verify` return:

```json
{
  "result": {
    "ok": true,
    "target": "CoreDNS",
    "checkedAt": 1767200000,
    "checks": [
      {"name": "configuration", "status": "ok", "detail": "stored configuration renders cleanly"},
      {"name": "placement", "status": "ok", "detail": "phone online: realme-gt (online)"},
      {"name": "process", "status": "ok", "detail": "status=running pid=1234"},
      {"name": "health", "status": "ok", "detail": "engine health command passed"},
      {"name": "port :5353 (both)", "status": "ok", "detail": "tcp=true udp=true ..."}
    ]
  }
}
```

Checks performed:

1. **configuration** — stored config/credentials render cleanly.
2. **placement** — primary placement exists and the phone is online.
3. **agent live check** (`workload.verify` message): installed, process state,
   data directory, engine health command, and loopback listeners.
   - TCP uses a loopback connect.
   - UDP reads `/proc/net/udp{,6}` where available, falling back to a bind
     probe on Termux/Android where `/proc/net` is unreadable.
4. **additional exposures** — each exposure gets bridge, target-port,
   tunnel-client, gateway and public-probe checks (see below).
5. **default public exposure** — bridge, tunnel-client route and public probe.
6. **public URL** — for HTTP services with ingress and a configured edge.

The **Verify** card on the Addon/Service overview runs this on demand and lists
every check with status `ok | warn | fail | skip`.

## 2.1 Catalogue runtime smoke runner (`phleet-smoke`)

`cmd/phleet-smoke` consumes the per-engine test manifest and executes the real
install / init / config-file / start / health / post-stop lifecycle on a Linux
host:

```bash
# all engines in the selected tiers
scripts/runtime-smoke.sh -tiers static,embedded,binary -timeout 180s \
  -workdir smoke-work -keep-failed -out runtime-smoke-report.json

# a focused subset
scripts/runtime-smoke.sh -engines caddy,coredns,sqliteviewer -out smoke.json

# inspect the manifest selection
scripts/runtime-smoke.sh -list
```

Behaviour:

- Every engine in the catalogue appears in the JSON report:
  - `pass` — install + health check succeeded and the process was stopped
  - `fail` — with `step` (`install`, `init`, `config`, `start`, `process`,
    `health`, `post-start`) and an output tail; failed work dirs are kept when
    `-keep-failed` is used
  - `skip` — with an explicit reason (`tier ... not selected`, `manual setup
    required`, `requires external dependency: postgres`, `missing binaries`,
    `server has no container runtime`, `catalog runtime smoke requires Linux`)
- `static` services are verified by downloading/extracting and checking
  `www/index.html` exists.
- `embedded` engines run init + engine health + database-file check.
- Process engines run `Install` (if present), `Init`, write managed config
  files, start the rendered command in a process group, poll the engine health
  command (or TCP port), run `PostStart`, then stop with the engine's signal.
- Each engine gets an isolated temp `HOME`, `PHLEET_STATE_DIR`, data dir and
  free port. `-workers` controls concurrency (default 1 because some engines
  use fixed extra ports such as DNS 5353).

`.github/workflows/runtime-smoke.yml` runs the catalog smoke nightly (and on
workflow_dispatch) for `static,embedded,binary` tiers and uploads the JSON
report + failed logs as artifacts.

## 2.2 Device smoke runner

The same binary can drive a real phone through a running control plane:

```bash
# curated non-root Termux smoke (realme-gt)
dist/phleet-smoke.exe -mode device -url http://127.0.0.1:8080 \
  -token-file C:\ProgramData\phleet\admin_token \
  -server realme-gt -engines caddy,coredns,sqliteviewer,postgres \
  -timeout 5m -out device-smoke-realme-gt.json

# curated rooted/chroot smoke (redmi-note-7-pro)
dist/phleet-smoke.exe -mode device -url http://127.0.0.1:8080 \
  -token-file C:\ProgramData\phleet\admin_token \
  -server redmi-note-7-pro -engines caddy,markdownit,redis \
  -timeout 5m -out device-smoke-redmi-note-7-pro.json
```

For each engine it:

1. resolves the phone by name/id (must be online),
2. skips manual engines, missing container runtime, and engines requiring an
   external dependency,
3. creates a uniquely named temporary service/addon on the phone,
4. waits for provisioning to reach `running` (or fails with `lastError`),
5. calls the workload `/verify` endpoint and records all checks,
6. deletes/purges the temporary resource unless `-keep` is passed (cleanup
   failures fail the smoke result).

Use this for a **curated representative subset** per device class (non-root
Termux vs rooted/chroot/container runtime), not the entire catalogue. The
catalogue-wide runtime pass belongs in Linux CI; real devices catch
Termux/Android/root-specific behaviour.

## 3. Exposure verification

`POST /api/{addons|services}/{id}/exposures/{exposureId}/verify` checks one
exposure hop by hop:

1. **enabled** — disabled exposures return `skip` rather than failing.
2. **bridge** — the control-plane loopback bridge listener is active.
3. **phone port** — the agent verifies the target port on the phone.
4. **tunnel-client route** — expected `tcp`/`udp`/`tls` route exists in
   `tunnel-client.json` and targets the bridge port.
5. **gateway** — tunnel-gate `/api/me` reports the tunnel online and the
   port/TLS route is leased/authorized (skipped when tunnel-gate is not used).
6. **public probe**:
   - TCP: real connect to the public hostname/port
   - TLS: real TLS handshake with the configured SNI + ALPN, verifying the
     negotiated ALPN matches
   - DNS: real UDP DNS query when the target/name/engine is DNS-related
   - generic UDP: route/host hops are verified, and payload is reported as
     unverified with a warning because arbitrary UDP protocols need a
     protocol-aware probe
   - if no public hostname/port exists (LAN/Cloudflare mode), reported as `skip`

`ok` means no check returned `fail`; `warn` and `skip` do not fail the result.
Public probing from the control-plane host is used by default; if hairpin NAT
becomes a problem, run the same API from an external probe.
