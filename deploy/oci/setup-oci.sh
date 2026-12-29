#!/usr/bin/env bash
# Idempotent setup script for phleetd + Caddy on an OCI Ubuntu Always Free VM
# (VM.Standard.E2.1.Micro, 1 GB RAM) serving your domain.
set -euo pipefail

DOMAIN="${PHLEET_DOMAIN:-example.com}"
PANEL_HOST="${PHLEET_PANEL_HOST:-$DOMAIN}"
DATA_DIR="/var/lib/phleet"
BIN_DIR="/opt/phleet"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "Run as root: sudo bash setup-oci.sh" >&2
  exit 1
fi

echo "==> 0. Ensure base tools (Ubuntu Minimal may omit curl/iptables-persistent)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq curl ca-certificates iptables ufw netfilter-persistent iptables-persistent >/dev/null

echo "==> 1. Swapfile (2 GB safety net for 1 GB RAM VM)"
if [[ ! -f /swapfile ]]; then
  fallocate -l 2G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
  sysctl -w vm.swappiness=10 >/dev/null
  echo 'vm.swappiness=10' > /etc/sysctl.d/99-phleet-swap.conf
fi

echo "==> 2. Firewall rules (OS layer; also open in OCI VCN Security List)"
if command -v ufw >/dev/null 2>&1; then
  ufw allow 22/tcp
  ufw allow 80/tcp
  ufw allow 443/tcp
  ufw allow 443/udp
  ufw allow 15400:16499/tcp
  ufw allow 20000:20499/tcp
  ufw allow 20500:20999/udp
  ufw --force enable
fi

# OCI Ubuntu images often have REJECT rules in iptables before ufw rules.
for rule in \
  "-p tcp --dport 80 -j ACCEPT" \
  "-p tcp --dport 443 -j ACCEPT" \
  "-p udp --dport 443 -j ACCEPT" \
  "-p tcp --dport 15400:16499 -j ACCEPT" \
  "-p tcp --dport 20000:20499 -j ACCEPT" \
  "-p udp --dport 20500:20999 -j ACCEPT"; do
  iptables -C INPUT $rule 2>/dev/null || iptables -I INPUT 5 $rule
done
if command -v netfilter-persistent >/dev/null 2>&1; then
  netfilter-persistent save
fi

echo "==> 3. Service user and directories"
id -u phleet >/dev/null 2>&1 || useradd --system --home "$DATA_DIR" --shell /usr/sbin/nologin phleet
mkdir -p "$DATA_DIR" "$BIN_DIR" /etc/caddy
chown -R phleet:phleet "$DATA_DIR"
chmod 700 "$DATA_DIR"

echo "==> 4. Write edge.json (direct Caddy mode, owner-scoped subdomains, CF header off)"
if [[ ! -f "$DATA_DIR/edge.json" ]]; then
  cat > "$DATA_DIR/edge.json" <<EOF
{
  "mode": "direct",
  "domain": "${DOMAIN}",
  "panelHost": "${PANEL_HOST}",
  "publicUrl": "https://${PANEL_HOST}",
  "localUrl": "http://127.0.0.1:8080",
  "trustCfIp": false,
  "ownerPrefix": true
}
EOF
  chown phleet:phleet "$DATA_DIR/edge.json"
  chmod 600 "$DATA_DIR/edge.json"
fi

echo "==> 5. Install Caddy with Cloudflare DNS-01 module"
ARCH="$(dpkg --print-architecture)"
if ! /usr/local/bin/caddy list-modules 2>/dev/null | grep -q 'dns.providers.cloudflare'; then
  curl -fsSL "https://caddyserver.com/api/download?os=linux&arch=${ARCH}&p=github.com%2Fcaddy-dns%2Fcloudflare" \
    -o /usr/local/bin/caddy.tmp
  chmod 755 /usr/local/bin/caddy.tmp
  mv /usr/local/bin/caddy.tmp /usr/local/bin/caddy
fi

if [[ ! -f /etc/caddy/caddy.env ]]; then
  cat > /etc/caddy/caddy.env <<'EOF'
# Scoped Cloudflare API token with ONLY Zone:DNS:Edit for your zone
CF_DNS_API_TOKEN=REPLACE_WITH_YOUR_TOKEN
EOF
  chmod 600 /etc/caddy/caddy.env
fi

cp "$(dirname "$0")/Caddyfile" /etc/caddy/Caddyfile
cat > /etc/systemd/system/caddy.service <<'EOF'
[Unit]
Description=Caddy reverse proxy (phleet)
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
EnvironmentFile=/etc/caddy/caddy.env
ExecStart=/usr/local/bin/caddy run --environ --config /etc/caddy/Caddyfile
ExecReload=/usr/local/bin/caddy reload --config /etc/caddy/Caddyfile --force
TimeoutStopSec=5s
LimitNOFILE=1048576
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
EOF

echo "==> 6. Install phleetd systemd unit"
cp "$(dirname "$0")/phleetd.service" /etc/systemd/system/phleetd.service
systemctl daemon-reload

echo ""
echo "Done. Next steps:"
echo "  1. Upload phleetd-linux-amd64 -> ${BIN_DIR}/phleetd and phleet-linux-amd64 -> ${BIN_DIR}/phleet (chmod 755)"
echo "  2. Restore DB + keys with: sudo -u phleet ${BIN_DIR}/phleet recovery import -data ${DATA_DIR} -in recovery.kit -passphrase '...'"
echo "  3. Set CF_DNS_API_TOKEN in /etc/caddy/caddy.env"
echo "  4. sudo systemctl enable --now phleetd caddy"
