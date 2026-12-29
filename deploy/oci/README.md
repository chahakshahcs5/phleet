# Deploying `phleetd` + Caddy on OCI Always Free (`VM.Standard.E2.1.Micro`)

This replaces Cloudflare Tunnel (`cloudflared`) with Caddy + `phleetd` running directly on a 1 GB RAM OCI Ubuntu VM for `example.com`.

## 1. OCI Console setup
1. Create an Always Free **`VM.Standard.E2.1.Micro`** instance (Ubuntu 22.04/24.04 LTS, x86_64).
2. Attach **1 Reserved Public IPv4** (static, free tier allows 1 per tenancy).
3. In the VCN **Security List** (or NSG), add **Ingress Rules**:
   - `22/tcp` (ideally restrict source CIDR to your IP)
   - `80/tcp`, `443/tcp`, `443/udp` (Caddy HTTP/HTTPS/HTTP3)
   - `15400-16499/tcp` (opt-in addon bridges, e.g. Postgres/Redis)
   - `20000-20499/tcp` (generic project TCP port forwards)
   - `20500-20999/udp` (reserved for Phase 4 UDP forwarding)

## 2. Cloudflare DNS (gray cloud — DNS only)
DigitalPlat NS already points at Cloudflare, so leave DigitalPlat alone.
In Cloudflare DNS for `example.com`:
- Remove the old `<tunnel-id>.cfargotunnel.com` CNAMEs **only when ready to cut over**.
- Add two **DNS only (gray cloud)** `A` records pointing to the OCI Reserved IPv4:
  - `example.com` → `<OCI-IP>`
  - `*.example.com` → `<OCI-IP>`
- Create a scoped API token with **`Zone:DNS:Edit`** for `example.com` only (for Caddy DNS-01 wildcard cert renewal).

## 3. Build on Windows & upload
```powershell
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -o dist\phleetd-linux-amd64 ./cmd/phleetd
go build -o dist\phleet-linux-amd64 ./cmd/phleet
Remove-Item Env:GOOS, Env:GOARCH

# Export encrypted recovery kit (DB + keys) from existing Windows install
.\phleet.exe recovery export -passphrase "YOUR_STRONG_PASSPHRASE" -out dist\recovery.kit
```
Copy `deploy/oci/`, `dist\phleetd-linux-amd64`, `dist\phleet-linux-amd64`, and `dist\recovery.kit` to the OCI VM via `scp`.

## 4. Install & start on OCI
```bash
sudo bash deploy/oci/setup-oci.sh
sudo install -m 755 phleetd-linux-amd64 /opt/phleet/phleetd
sudo install -m 755 phleet-linux-amd64 /opt/phleet/phleet
sudo -u phleet /opt/phleet/phleet recovery import -data /var/lib/phleet -in recovery.kit -passphrase 'YOUR_STRONG_PASSPHRASE'
rm -f recovery.kit
sudo nano /etc/caddy/caddy.env   # set CF_DNS_API_TOKEN
sudo systemctl enable --now phleetd caddy
```

## 5. Point phones & verify
- On each phone, set `PHLEET_URL=https://example.com` in `~/.phleet/agent.env` and restart `phleet-agent`.
- Verify:
  - `https://example.com` loads the panel with a valid Let's Encrypt wildcard cert.
  - Projects get `<owner>-<slug>.example.com`.
  - Services get `svc-<owner>-<slug>.example.com`.
  - S3 gets `s3-<owner>-<slug>.example.com`.
  - DB addons get `db-<owner>-<slug>.example.com` and bind `127.0.0.1:<bridgePort>` until **Public TCP Exposure** is toggled on in the Addon overview.
- Set up scheduled off-site backups (`phleet backup` + `rclone`) to protect against Always Free idle reclamation.
