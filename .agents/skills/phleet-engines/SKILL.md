---
name: Phleet Engines & Catalog
description: Add or update Phleet addons (databases/caches/queues/search) and service catalog entries, including container, binary, package, static and embedded runtimes, config schemas, golden snapshots and runtime-smoke requirements.
---

# Phleet Engines & Catalog

Use this when adding a new addon/service, changing an existing engine definition, updating artifact URLs/image tags/versions, or changing engine config fields/files.

## Where things live

- `internal/engines/svccatalog/*.go` — declarative **services** (`Spec` registered via `register`). `buildService` sets `Service: true`. Categories: databases, files, media, security, social, networking, automation, etc.
- `internal/engines/engines.go` — classic **addon** registry entries (`postgres`, `redis`, `mariadb`, `influxdb`, `sqlite`, `rclone`, ...).
- `internal/engines/services.go` — extra addon engines (`memcached`, `mosquitto`, `nats`, `victoriametrics`, `victorialogs`, `ntfy`, `etcd`, `meilisearch`, `prometheus`, `gitea`, `beanstalkd`, `pocketbase`, `duckdb`).
- `internal/engines/containeraddons.go` — container-backed addons via `containerAddon(...)` (`mysql`, `mongodb`, `ferretdb`, `clickhouse`, `rabbitmq`, `valkey`, `qdrant`, `couchdb`, plus static binary `surrealdb`).
- `internal/engines/apps.go` — `buildService`, `staticInstall`, `treeInstall`, container wiring for svccatalog specs.
- `internal/engines/container.go` — `containerAddon` runtime scripts, `ContainerSpec` handling, `ContainerName`, env rewrite for Docker/podman, seed/caps behavior.
- `internal/engines/config.go` + `internal/enginecfg` — schema validation, managed config files, templates (`<% %>`), atomic writes/rollback.
- `internal/engines/testspec.go` — inferred test tiers, `testOverrides`, manual engines/notes.
- `internal/engines/testdata/catalog_golden.json` — generated snapshot of every engine’s default plan.
- `internal/engines/catalog_audit_test.go`, `engines_test.go` — contract tests for definitions, schema, defaults, plan rendering, manifest consistency.

## Addon vs service

- **Addons** (`Service: false`): data engines shown in the Addons catalogue with connection/env injection and backups (databases, caches, queues, object stores, search, monitoring).
- **Services** (`Service: true`): ready-made self-hosted web apps in the Services catalogue with ingress/URLs.
- Do not put a new database/cache in `svccatalog` unless it is genuinely a web service; use `registry[...]` in `engines.go`/`services.go`/`containeraddons.go`.

## Runtime modes

1. **embedded** — no process (SQLite, DuckDB). `Init` creates/validates file, `Run` empty, `Health` file check.
2. **static** — client-side web bundle (`InstallStatic`), downloaded into `www/index.html`.
3. **binary** — release archive downloaded by `staticInstall`/`treeInstall` into `$PHLEET_STATE_DIR/bin`; prefer pinned arm64 + amd64 URLs and exact `Pattern`. `Install` is a shell script; must be idempotent.
4. **package** — Postgres/Redis/MariaDB/InfluxDB/Memcached/Mosquitto/Beanstalkd via `pkg`/`apt`; set `Package`, `AptPackage`, `Binaries`. `Binaries` are checked for installation/health manifests.
5. **container** — OCI image via `docker`/`podman` (Linux), `ruri+rurima` (rooted Android), or `udocker` (non-root Termux). Pin an existing image tag; `Version` is metadata only, the tag is the real version.

## ContainerSpec rules and quirks

`svccatalog.ContainerSpec` fields: `Image`, `ContainerPort`, `DataMount`, `Cmd`, `DockerEntrypoint`, `DockerCmd`, `SeedData`, `CapAdd`, `User`, `Env`.

- `ContainerPort` is the port the process listens on **inside** the container. Set `DefaultPort` to that port; projects connect through the allocated host port.
- For Docker/podman bridge networking `containerRunScript` automatically rewrites env values equal to the allocated host port to `ContainerPort` (for keys containing `PORT`) and rewrites loopback bind values (`BIND`/`HOST`/*ADDR*) to `0.0.0.0`; `ruri`/`udocker` keep host-network semantics (allocated host port + `127.0.0.1`). Apps must bind `0.0.0.0` (or the rewritten equivalent) inside Docker to be reachable via `-p 127.0.0.1:host:containerPort`.
- `Cmd` is Docker-style args appended to the image ENTRYPOINT; `DockerEntrypoint`/`DockerCmd` override entrypoint+args and are now used for Docker/podman **and** ruri (ruri also parses image Workdir/Env/Entrypoint/Cmd from `rurima pull` output into `<dataDir>/.phleet-ruri.*`; udocker uses image config). Examples: `mitmweb` (`DockerEntrypoint: ["mitmweb"]` to bypass the UID-entrypoint), `inadyn` (explicit config path), `valkey` (`sh -c` with env-expanded password), `bark-server` (entrypoint script expects the binary name in Cmd). Avoid putting both an image entrypoint and the same binary in `Cmd` unless the image's Cmd truly includes it; verify on all three runtimes (docker, udocker, ruri).
- Most images should start with an **empty** host data directory (we `chmod 0777` the mounted data dir first). Do **not** enable `SeedData` unless the image requires pre-seeded files (currently only `powerdns-auth`, which needs its SQLite schema); seeding can break apps that expect an empty writable data dir. Seeded files are made writable recursively.
- `CapAdd` adds Docker/podman capabilities and is translated to ruri `-k cap_<name>` (e.g. `netalertx` needs `NET_RAW`, `NET_ADMIN`, `NET_BIND_SERVICE`).
- `User` overrides the image user for runtimes that cannot resolve named `USER user:group` (e.g. `ferretdb` uses `User: "1000:1000"` because udocker P2's proot rejects `ferretdb:ferretdb`); Docker/podman get `--user`, udocker `--user=`, ruri `-E <uid>`.
- `mongodb` official `mongod` uses TCMalloc requiring a 48-bit VA/1GB aligned mmap, which crashes on Android/Termux `udocker` (39-bit VA). `ferretdb` v1.24.2 with SQLite backend is the MongoDB-wire-compatible fallback; it sets `FERRETDB_HANDLER=sqlite`, `FERRETDB_SQLITE_URL=file:/state/`, debug addr `-`, loopback listen, and maps to local port 27017. When parsing `rurima pull` config, skip `Command: NULL`/`Entrypoint: NULL` (do not pass literal `NULL` to ruri).
- `ContainerName(p)` = `phleet-<slug>`; smoke runner cleans up containers/images after each engine. Keep engine IDs/slugs unique and sanitized.
- For non-HTTP addons, leave `Health` as `func(Params) string { return "" }` so the supervisor/smoke runner checks TCP on the mapped host port. For HTTP health use `httpHealth("/path")` (e.g. Qdrant `/readyz`, CouchDB `/_up`, ClickHouse `/ping`, SurrealDB `/health`).

## Adding a container addon

In `internal/engines/containeraddons.go`:

```go
registry["example"] = containerAddon(&Engine{
    ID: "example", Name: "Example", Kind: KindDatabase, // or KindCache/KindQueue/KindSearch/KindTimeseries
    Summary: "...", Website: "...", Source: "...", Icon: "database",
    Version: "1.2.3", MinRAMMB: 128, DefaultPort: 5432, StopTimeout: 45,
}, &svccatalog.ContainerSpec{
    Image: "vendor/example:1.2.3", ContainerPort: 5432, DataMount: "/var/lib/example",
    Env: func(p svccatalog.Params) map[string]string {
        return map[string]string{"EXAMPLE_PASSWORD": p.Password}
    },
})
registry["example"].Env = func(p Params) map[string]string {
    return map[string]string{
        "EXAMPLE_URL": fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/%s",
            url.QueryEscape(p.User), url.QueryEscape(p.Password), port(p), p.Database),
    }
}
```

- `containerAddon` wires `Runtime: "container"`, `Install` (runtime bootstrap), `Init` (image pull), `Run`, TCP health, tar backup/restore and stop settings.
- Verify the image tag exists before committing (Docker Hub API/registry), pin exact versions, and check it supports both amd64 and arm64 if phones are targeted.
- `svccatalog.Params` now carries `DataDir, Port, User, Password, Database, Superuser, SuperPassword, Options`; use these in `ContainerSpec.Env`.

## Adding a binary/package/static/service engine

- Binary addon: copy the pattern from `surrealdb`/`rclone`: `Binaries`, `Install: staticInstall(staticBinary{name, arm64, amd64, pattern, ...})`, `Init` (mkdir/data), `Run` (foreground, loopback, `port(p)`), `Health`, `PostStart`, `Backup`, `Restore`, `Env`, `Client` if console supported.
- Services: add a `Spec` in the right `svccatalog/*.go` file. Use `Artifact` (`InstallStatic`, `InstallTarGz`, `InstallTree`, `InstallContainer`), `ConfigFields`, `ConfigFiles` (templates), `Init`/`Run`/`HealthPath`. `Spec.Container` requires `Runtime: "container"` or `Artifact.Mode: InstallContainer`; `NoIngress: true` for non-HTTP/daemon services (DNS, DDNS, tunnels, discovery).
- Always bind loopback on the allocated `port(p)` for host/process engines; don't hard-code fixed ports unless the engine has a fixed-port extra port and is documented as one-per-phone.
- Environment injection for bound projects goes in `Engine.Env(p)` (e.g. `DATABASE_URL`, service-specific `*_URL`/`*_HOST`/`*_PORT`).

## Catalog version updates

- Updating a version = change artifact URL and/or container image tag, align `Version`, and update any config/command/health behavior; `catalog_golden.json` captures the rendered default plan.
- There is **no remote catalog update and no automatic upgrade of already-running addons/services on phones**. `model.Addon.Version` is copied at creation and not refreshed; `engineInstalled`/install scripts generally skip when binaries/runtime already exist, and `Init`/image pull is skipped on existing `.phleet-addon` data dirs. Do not claim existing instances auto-upgrade; an explicit reinstall/update flow would be required.

## Required checks after engine changes

1. Regenerate golden and run engine tests:

```powershell
$env:UPDATE_CATALOG_GOLDEN='1'
go test ./internal/engines -run TestCatalogGolden -count=1
Remove-Item Env:UPDATE_CATALOG_GOLDEN
go test ./internal/engines ./internal/smoke ./internal/agent -count=1
```

2. Run focused runtime smoke in CI for any new/changed engine (`phleet-runtime-smoke` skill), and for container changes run both `-f runtime=udocker` and `-f runtime=ruri` (or the full container matrix `.github/workflows/runtime-smoke-containers.yml`). Docker passing alone is not sufficient for phones. Keep each container shard ≤ ~45 engines to avoid Docker Hub unauthenticated rate limits.
3. Remember new engine IDs only exist in agents built from the same/newer commit; update phone agents (`POST /api/servers/update`) before creating new-engine addons on real devices (`unknown engine <id>` means agent version skew, not necessarily image failure).
4. Update contract tests in `internal/engines/engines_test.go` only if they enumerate the changed behavior; keep `testspec.go` overrides accurate (manual engines need a concrete reason; add `Notes` and use `Manual: true` only when truly operator/external-service dependent). Golden snapshots include the full rendered scripts, so regenerate after any container script change.
5. Known recent engine fixes to preserve: InfluxDB CLI removed (HTTP ping/query via curl); MariaDB `--defaults-file=/dev/null`/`--no-defaults` for non-root temp dirs; Kutt `DB_CLIENT=better-sqlite3`; smoke secrets ≥32 chars (Donetick JWT); NetAlertX caps; PowerDNS `SeedData`; Mitmweb/Inadyn/Valkey command overrides; ruri rootfs-before-command syntax.
6. Do not commit `dist/` or temporary diagnostic files; check `git status`.
