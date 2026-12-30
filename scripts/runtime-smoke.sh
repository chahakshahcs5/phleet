#!/usr/bin/env bash
# Builds and runs the runtime smoke runner (catalog or device mode).
#   scripts/runtime-smoke.sh -engines caddy,coredns -out smoke.json
#   scripts/runtime-smoke.sh -mode device -server realme-gt -engines caddy,coredns \
#     -token-file /path/admin_token -url http://127.0.0.1:8080
set -euo pipefail
cd "$(dirname "$0")/.."
BIN="${PHLEET_SMOKE_BIN:-/tmp/phleet-smoke}"
go build -trimpath -o "$BIN" ./cmd/phleet-smoke
exec "$BIN" "$@"
