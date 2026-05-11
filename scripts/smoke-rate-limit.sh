#!/usr/bin/env bash
# Prove per-IP token bucket returns 429 + Retry-After after exhausting burst.
# Uses X-Forwarded-For with a TEST-NET IP so the real client IP bucket stays clean.
#
# Default limits (config): burst=120/min → SMOKE_RATE_BURST defaults to 135 requests.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=smoke-common.sh
. "${SCRIPT_DIR}/smoke-common.sh"

require_curl

: "${SMOKE_FAKE_CLIENT_IP:=198.51.100.88}"
: "${SMOKE_RATE_BURST:=135}"

url="${BASE_URL}/v2/series/live"
hdrf="${TMPDIR:-/tmp}/go-smoke-hdr.$$"
rm -f "$hdrf"
trap 'rm -f "$hdrf"' EXIT

# First request must succeed.
first=$(curl -sS -o /dev/null -w "%{http_code}" \
  -H "X-Forwarded-For: ${SMOKE_FAKE_CLIENT_IP}" "$url")
[[ "$first" == "200" ]] || die "expected first request 200, got $first"

got429=0
for ((i = 2; i <= SMOKE_RATE_BURST; i++)); do
  code=$(curl -sS -o /dev/null -w "%{http_code}" -D "$hdrf" \
    -H "X-Forwarded-For: ${SMOKE_FAKE_CLIENT_IP}" "$url")
  if [[ "$code" == "429" ]]; then
    got429=1
    ra=$(grep -i '^Retry-After:' "$hdrf" | head -1 | cut -d' ' -f2- | tr -d '\r' | sed 's/^[[:space:]]*//')
    [[ -n "${ra:-}" ]] || die "429 without Retry-After header"
    ok "per-IP rate limit returns 429 + Retry-After (after $i requests, Retry-After: ${ra})"
    break
  fi
done

[[ "$got429" -eq 1 ]] || die \
  "never received 429 after ${SMOKE_RATE_BURST} requests — raise SMOKE_RATE_BURST or lower RATE_LIMIT_PER_IP_REQUESTS_PER_MINUTE"
