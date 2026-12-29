# Direct Edge Mode & `tunnel-gate` Architecture

Alongside the original Cloudflare Tunnel mode (`cloudflared`), `phleet` supports **direct edge mode** (`edge.json` with `"mode": "direct"`) paired with a standalone, multi-domain reverse tunnel gateway — **[tunnel-gate](https://github.com/chahakshahcs5/tunnel-gate)** + **Caddy** — on a small VPS (such as an OCI Always Free VM).

This removes Cloudflare's HTTP-only proxy limits (100 MB request cap, ~100 s idle timeout, no raw TCP/UDP) and lets the same VPS tunnel **multiple unrelated apps and domains**, with `phleet` registered as just one client.

## 1. Topology

```
  Domain Registrar (e.g. DigitalPlat)
    └─ NS delegated to DNS Host (DNS-only / gray cloud — NO proxy)
         • example.com, *.example.com   ──▶ <VPS_IP>   (phleet)
         • tunnel.example.net           ──▶ <VPS_IP>   (tunnel-gate gateway)
         • other-app.com                ──▶ <VPS_IP>   (any unrelated app)

  ┌────────────────── Public VPS (Caddy + tunnel-gate) ───────────────────┐
  │  Caddy (:80, :443 TCP/UDP)                                            │
  │   • Wildcard cert for example.com + *.example.com (DNS-01)            │
  │   • Dedicated cert for tunnel.example.net (HTTP-01)                   │
  │   • On-Demand TLS for any other registered domain                     │
  │   • Strips CF-Connecting-IP                                           │
  │  tunnel-gate (separate repo: chahakshahcs5/tunnel-gate)               │
  │   • :7501  (loopback) /api/apps, /tls-ask, WSS /connect               │
  │   • :18080 (loopback) Host-routed HTTP/WS proxy                       │
  │   • 0.0.0.0:<port> dynamically bound TCP/UDP listeners                │
  └──────────────────────────▲────────────────────────────────────────────┘
                             │ outbound-only WSS + yamux (:443)
                             │ (zero open home router ports)
  ┌────────────────── Control-Plane Host (Windows / Linux) ───────────────┐
  │  tunnel-client (boot service / SYSTEM scheduled task)                 │
  │   • HTTP/WS: example.com, *.example.com ──▶ 127.0.0.1:8080            │
  │   • TCP:     15400, 15401, ...          ──▶ 127.0.0.1:<bridgePort>    │
  │                                                                       │
  │  phleetd (mode: "direct" via <dataDir>/edge.json)                     │
  │   • Panel served at https://example.com/                              │
  │   • Routes projects, services, and S3 by Host header                  │
  │   • Addon TCP bridges stay on 127.0.0.1 until opted in per addon      │
  └──────────────────────────▲────────────────────────────────────────────┘
                             │ outbound-only WSS /agent & /agent/data
                             │ (zero open ports on phones)
  ┌────────────────── Android Phones (phleet-agent) ──────────────────────┐
  │  Dials https://example.com                                            │
  │  Runs apps, services, S3, PostgreSQL, Redis on 127.0.0.1              │
  └───────────────────────────────────────────────────────────────────────┘
```

## 2. Deployment Options Compared

| Option | Request path | Best for | Trade-off |
|---|---|---|---|
| **Direct edge + `tunnel-gate` (current)** | Internet → VPS (`Caddy` + `tunnel-gate`) → Windows (`tunnel-client` + `phleetd`) → Phones | Sharing one VPS across multiple apps/domains while keeping `phleet.db` and backups on Windows | Windows PC sleeping takes `phleet` offline (other apps stay up) |
| **Direct edge with `phleetd` on VPS** | Internet → VPS (`Caddy` + `phleetd`) → Phones | 24/7 `phleet` even when PC is off (see [deploy/oci/README.md](../deploy/oci/README.md)) | Requires off-site backups of `phleet.db` + enough VPS RAM |
| **Cloudflare Tunnel (legacy)** | Internet → Cloudflare → `cloudflared` → `phleetd` → Phones | Quick HTTP/WS-only setup with Cloudflare Access/WAF | 100 MB body cap, ~100 s idle timeout, no raw TCP/UDP |

## 3. Edge Configuration (`<dataDir>/edge.json`)

`phleetd` reads `edge.json` first (reloaded every 15 s) and falls back to `cloudflare.json` if absent:

```json
{
  "mode": "direct",
  "domain": "example.com",
  "panelHost": "example.com",
  "publicUrl": "https://example.com",
  "localUrl": "http://127.0.0.1:8080",
  "trustCfIp": false,
  "ownerPrefix": true
}
```

- **`mode: "direct"`**: skips starting/managing `cloudflared`; `/api/edge/tunnel` reports direct status.
- **`trustCfIp: false`**: prevents clients from spoofing `CF-Connecting-IP` to bypass login rate limits or IP allowlists (only `X-Forwarded-For` from trusted local/private proxies is honored).
- **`ownerPrefix: true`**: enables owner-scoped single-level subdomains for newly created resources.
- **Zero-downtime panel host migration**: during a transition, setting `panelHost` to the old host while `publicUrl` points to the new host lets `isPanelHost()` accept both until all phone agents switch.
- **Loopback TLS approval**: `GET /internal/tls/ask?domain=<host>` (loopback-only, rejects forwarded headers) returns `200` only for the panel host, projects/custom domains, services, and S3 object stores — enabling Caddy On-Demand TLS if `phleetd` sits directly behind Caddy.

## 4. Owner-Scoped Subdomains & Ports

Because a single wildcard certificate (`*.example.com`) covers **one subdomain level**, all generated hostnames are flat, hyphen-separated DNS labels (`≤ 63` chars, `[a-z0-9-]`, sanitized `.`/`_` → `-`, reserved labels blocked):

| Resource | Format | Example | Public exposure |
|---|---|---|---|
| Panel | `<domain>` | `example.com` | `:443` (Host) |
| Project (`app`/`static`) | `<owner>-<slug>.<domain>` | `admin-api.example.com` | `:443` (Host) |
| Preview deploy | `pr<n>-<owner>-<slug>.<domain>` | `pr42-admin-api.example.com` | `:443` (Host) |
| Self-hosted service | `svc-<owner>-<slug>.<domain>` | `svc-admin-grafana.example.com` | `:443` (Host) |
| Object storage (S3) | `s3-<owner>-<slug>.<domain>` | `s3-admin-media.example.com` | `:443` (Host) |
| Database / Cache addon | `db-<owner>-<slug>.<domain>` | `db-admin-pg.example.com:15400` | Unique TCP port (`15400–16499`, opt-in) |

User accounts use their username; root `admin_token` logins resolve to `admin`.

### Why raw TCP/UDP require unique ports
HTTP/HTTPS carry the hostname (`Host` header / TLS SNI), so unlimited domains share port `443`. Plain PostgreSQL, Redis, SSH, and UDP packets do **not** include a hostname on the wire — DNS resolves the readable subdomain to `<VPS_IP>`, and the gateway routes strictly by destination port.

## 5. Opt-In Public TCP Exposure & Port Forwards

- **Addon TCP bridges (`internal/httpapi/tcp_bridge.go`)**: non-embedded TCP addons stay bound to `127.0.0.1:<bridgePort>` by default. Toggling **Public TCP Exposure** on the Addon overview binds `0.0.0.0:<bridgePort>` with an optional comma-separated IP/CIDR allowlist (`publicIpAllowlist`) and surfaces `publicEndpoint` in connection details. Non-HTTP `db-` hostnames are ignored by the HTTP/S3 proxy router.
- **Project TCP port forwards (`internal/httpapi/portforwards.go`)**: `/api/projects/{id}/ports` allocates ports from `-public-tcp-ports` (default `20000-20499`) and bridges streams over the existing agent `yamux` tunnel (`Kind: "tcp"`). UDP project forwards return `501` until Phase 4.

## 6. Registering `phleet` in `tunnel-gate`

1. Create a DNS-only `A` record for `example.com` and `*.example.com` pointing to `<VPS_IP>`.
2. Register `phleet` on `tunnel-gate` (`POST https://tunnel.example.net/api/apps` with the gateway admin token):
   ```json
   {
     "name": "phleet",
     "domains": ["example.com", "*.example.com"],
     "tcpPorts": ["15400-16499", "20000-20499"],
     "udpPorts": ["20500-20999"]
   }
   ```
3. Save the returned `clientConfig` to `<dataDir>/tunnel-client.json`, add any desired `tcp` entries (e.g. `15400`, `15401` pointing to `127.0.0.1:<port>`), and run `tunnel-client -config tunnel-client.json` as a persistent service (`SYSTEM` scheduled task on Windows or `systemd` on Linux).
4. Stop and disable `cloudflared` once live traffic and phone heartbeats are verified.
