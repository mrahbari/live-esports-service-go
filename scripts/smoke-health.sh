#!/usr/bin/env bash
# Smoke test the Go service health probes: /healthz/live and /healthz/ready.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=smoke-common.sh
. "${SCRIPT_DIR}/smoke-common.sh"

require_curl

for path in /healthz/live /healthz/ready; do
  url="${BASE_URL}${path}"
  http_get_expect "$url" 200
  ok "$path"
done

# /metrics must expose Prometheus text format (look for a known metric name).
url="${BASE_URL}/metrics"
http_get_expect "$url" 200
body=$(curl -sS "$url")
echo "$body" | grep -q "go_goroutines" || die "/metrics missing go_goroutines (Prometheus not wired)"
ok "/metrics (Prometheus)"
