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
