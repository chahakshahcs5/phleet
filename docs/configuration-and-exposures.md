# Workload Configuration & Exposures

phleet's services, addons and projects no longer require SSH access to a phone to
change how they run or how they are exposed. Configuration is schema-driven,
validated on the control plane, encrypted at rest, rendered into a
self-contained plan and applied atomically by the agent with rollback.

## Architecture

```
control plane                                  phone (agent)
─────────────────────────────────────────────  ─────────────────────────────────────────
WorkloadConfig (encrypted config_enc)          AddonSpec / AddonConfigureRequest
        │                                              │
        ▼                                              ▼
engines.BuildConfigPlan  ── shared package ──▶  engines.BuildConfigPlan (defensive re-render)
  • validate options (schema)                     • snapshot managed files
  • render managed files (<% %> templates)        • atomic write + backup
  • render process env                            • restart / reload process
  • render start command                          • health check
  • preview for UI                                • rollback files + process on failure
```

The platform-independent pieces live in:

- `internal/enginecfg` — schema types, option validation, template rendering,
  file resolution and path safety. No I/O, shared by control plane and agent.
- `internal/engines/config.go` — `BuildConfigPlan`, config file atomic write,
  snapshot/restore. Engines and catalogue services declare `ConfigFields` and
  `ConfigFiles` next to their `Run` function.
- `internal/agent/addonconfig.go` — `addon.configure` execution with full
  rollback; `addon.ports` updates the agent's tunnel port allowlist without a
  restart.
- `internal/httpapi/workload_config.go` — config API and encrypted persistence.
- `internal/httpapi/exposures.go` — additional TCP/UDP/TLS exposures, dynamic
  port leases and tunnel-gate reconciliation.

## Workload config model

Stored encrypted in `addons.config_enc` (services/addons) and
`projects.config_enc` (projects) as JSON. Older addon rows containing a bare
service env map are upgraded transparently:

```json
{
  "options": { "upstreams": "https://dns.example/dns-query" },
  "env": { "EXTRA_FLAG": "1" },
  "files": { "Caddyfile": "..." },
  "command": "optional full command override (admin only)"
}
```

- **`options`** are validated against the engine schema: defaults, types
  (string, text, int, bool, select, secret), required fields, min/max and select
  choices. Unknown keys are rejected instead of silently ignored.
- **`env`** is merged into the process environment. Schema fields can also
  export themselves with `envVar`.
- **`files`** are explicit overrides for managed configuration files. Files not
  declared by the schema are allowed as custom files.
- **`command`** is an admin-only escape hatch for engines that need a custom
  start command.

### Managed files and templates

Engine schemas declare files relative to the workload data directory:

```go
ConfigFiles: []enginecfg.ConfigFile{{
    Path:        "Corefile",
    Label:       "Corefile",
    Description: "CoreDNS server configuration.",
    Template: `.:5353 {
    forward . <% .Options.upstreams %>
    health 127.0.0.1:<% .Port %>
}
`,
}}
```

Templates use `<% %>` delimiters so real-world configuration syntax that already
contains `{{ }}` (Prometheus rules, Nginx/Caddy templates, etc.) is never
corrupted. Available data: `.Options.<key>`, `.Port`, `.DataDir`, `.File`,
`.User`, `.Password`, `.Database`, `.Superuser`, `.SuperPassword`,
`.ReplicaUser`, `.ReplicaPass`, `.Slug`, `.Name`, `.AddonID`.

Missing template keys are errors, so broken templates fail in preview instead
of on the phone. Paths are validated on both sides: absolute paths, `..`
traversal, `.phleet-*` bookkeeping files and the `backups/` directory are
rejected.

### Apply and rollback

1. `PUT /api/addons/{id}/config` (or `/api/services/{id}/config`) validates and
   saves the config, returning a preview of the resolved command, environment
   and files.
2. `POST .../config/apply` saves (if a body is supplied) and sends
   `addon.configure` to the phone synchronously.
3. The agent snapshots every file it will replace and the current `AppSpec`,
   writes files atomically (`tmp` + rename, preserving modes), restarts the
   process, waits for the engine health check, and on any failure restores the
   previous files and process.
4. If the phone is offline, the config is still saved and apply returns `409`
   so it can be applied later. Stopped workloads apply files/spec updates
   without starting the process.

Embedded engines (SQLite/DuckDB) save configuration without a process restart.

### Projects

Projects use the same configuration view and template engine, with release-
oriented semantics:

- The project **Environment** and **managed config files** are editable from
  the project's **Configuration** tab (`GET/PUT /api/projects/{id}/config`).
  Saving writes env into `projects.env_enc` and files into
  `projects.config_enc`, so the existing project Settings env editor and the
  Configuration tab stay in sync.
- Files are rendered for **each placement** (with that replica's `.Port` and
  data directory) at deploy time and written into the new release directory
  before the build command runs. Failed or rolled-back releases keep the
  previous release tree untouched.
- Available template data includes `.Port`, `.DataDir`, `.Slug`, `.Name`,
  `.Hostname`, `.Kind`, and `.Env.<KEY>` (the fully merged project/stack/addon
  environment for that placement).
- Project options and command overrides are intentionally not exposed:
  start/build/health/static commands remain in the dedicated project settings,
  and stacks configure each child service individually.
- There is no in-place apply for projects: save the Configuration tab and
  deploy the project to publish a new release.

## Curated schemas

Curated fields/files ship for the most commonly tuned workloads; every other
service/addon still gets the generic env, managed-file editor and admin command
override. Current curated set:

| Workload | Options / files |
|---|---|
| **DNSProxy** | `upstreams` (multiple DoH/DoT/plain resolvers, comma/space/newline separated) rendered as `-u` args |
| **CoreDNS** | `upstreams` + editable `Corefile` |
| **Caddy** | editable `Caddyfile` with port/data-dir variables |
| **Traefik** | editable `traefik.yml` |
| **Blocky** | editable `config.yml` |
| **PostgreSQL** | `shared_buffers`, `max_connections`, `work_mem`, `maintenance_work_mem`, `effective_cache_size`, `fsync` |
| **Redis** | `appendonly`, `appendfsync`, `save`, `maxmemory` + editable `redis.conf` |
| **Mosquitto** | `allow_anonymous`, `persistence`, `autosave_interval` + editable `mosquitto.conf` |
| **Prometheus** | `scrape_interval` + editable `prometheus.yml` |

Adding a schema is local to the engine definition: add `ConfigFields` /
`ConfigFiles` to the `Engine` (or `svccatalog.Spec` for catalogue services).

## Exposures

`POST/GET/PATCH/DELETE /api/{addons|services}/{id}/exposures` manage additional
endpoints beyond the workload's primary port:

```json
{
  "name": "dns",
  "kind": "port",
  "protocol": "both",
  "targetPort": 5353,
  "publicPort": 0,
  "ipAllowlist": "203.0.113.0/24",
  "enabled": true
}
```

```json
{
  "name": "postgres tls",
  "kind": "tls",
  "targetPort": 4100,
  "domain": "pg-tls.example.com",
  "alpn": "postgresql",
  "tlsMode": "terminate",
  "enabled": true
}
```

- **Port exposures (`tcp`/`udp`/`both`)** allocate a control-plane bridge port,
  a public port leased from tunnel-gate when configured (or the bridge port on
  the LAN otherwise), and publish `publicPort -> 127.0.0.1:bridgePort` in
  `tunnel-client.json`. Deleting/disabling releases the lease.
- **TLS exposures** use the zero-port `:443` SNI+ALPN mux:
  - desired routes are pushed to tunnel-gate via app-scoped
    `PATCH /api/me {"tlsRoutes":[...]}` (no gateway admin token needed),
  - `tunnel-client.json` gets a managed `tls` entry tagged
    `"managedBy":"phleet"`; manual `tls` routes are preserved,
  - the local bridge dials the phone target port over the existing agent data
    tunnel,
  - the domain must be a single-level subdomain of the wildcard base domain
    (so the existing wildcard certificate covers it).
- The agent's tunnel port allowlist is updated live with `addon.ports` so new
  target ports such as DNS `5353` work without reinstalling the workload.
- The original single **Public port exposure** card remains the default
  exposure and keeps backward compatibility with existing addons/services.
- Exposures work for both services and addons; the UI card is shown on their
  Overview tab.

### tunnel-gate compatibility

The corresponding tunnel-gate change adds `tlsRoutes` support to the
app-scoped `PATCH /api/me` endpoint, with the same validation, ALPN checks and
cross-app conflict detection as the admin `PATCH /api/apps/{id}` endpoint.
Without that change, port exposures still work; TLS exposure creation returns a
clear gateway error.

### Examples

- **DNS**: expose CoreDNS/Blocky/AdGuard DNS on a leased UDP+TCP port targeting
  `5353` (or `53` with a pinned port); use a TLS exposure with ALPN `dot` if you
  need DoT on 443.
- **DoH**: DoH is ordinary HTTPS; change the service's config (for example
  DNSProxy `upstreams`) and expose the HTTP port through the normal hostname.
- **PostgreSQL TLS**: create a TLS exposure targeting the addon port with ALPN
  `postgresql` and mode `terminate`.
- **Prometheus scraping**: edit `prometheus.yml` in the Configuration tab and
  Apply & restart.
- **Redis tuning**: set `maxmemory`/`appendfsync` options and apply; the agent
  snapshots `redis.conf`, restarts Redis, checks `PING`, and restores the old
  file and process if Redis fails to become healthy.
