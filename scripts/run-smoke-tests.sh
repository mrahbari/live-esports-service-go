#!/usr/bin/env bash
# Run all HTTP smoke checks against a running Go service.
# Prereq: service is listening — start it first with ./scripts/run.sh (in another terminal).
#
# Optional env overrides:
#   BASE_URL=http://host:port          (default: http://127.0.0.1:8080)
#   SMOKE_WAIT=1                       (wait for readiness probe before running checks)
#   SMOKE_SKIP_RATE_LIMIT=1            (skip the chatty rate-limit burst test)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=smoke-common.sh
. "${SCRIPT_DIR}/smoke-common.sh"

require_curl

echo "==> Smoke base URL: ${BASE_URL}"

# Optionally wait until the service is ready (useful in CI after docker-compose up -d).
if [[ "${SMOKE_WAIT:-0}" == "1" ]]; then
  wait_ready "${SMOKE_WAIT_TIMEOUT:-60}"
fi

echo "==> Health probes (/healthz/live, /healthz/ready, /metrics)"
"${SCRIPT_DIR}/smoke-health.sh"

echo "==> V2 live endpoints + JSON shape"
"${SCRIPT_DIR}/smoke-live-endpoints.sh"

echo "==> Response contract (field types, pagination)"
"${SCRIPT_DIR}/smoke-response-contract.sh"

if [[ "${SMOKE_SKIP_RATE_LIMIT:-}" == "1" ]]; then
  echo "==> Skipping rate-limit burst (SMOKE_SKIP_RATE_LIMIT=1)"
else
  echo "==> Per-IP rate limit (sends many requests with a fake X-Forwarded-For IP)"
  "${SCRIPT_DIR}/smoke-rate-limit.sh"
fi

echo ""
echo "==> All smoke tests passed."
