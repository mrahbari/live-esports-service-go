#!/usr/bin/env bash
# Shared helpers for Go service smoke scripts. Source from same directory:
#   SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)" && . "${SCRIPT_DIR}/smoke-common.sh"

# Load deployments/.env so BASE_URL and other overrides set there are visible.
_SMOKE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
_SMOKE_ENV="${_SMOKE_ROOT}/deployments/.env"
if [[ -f "${_SMOKE_ENV}" ]]; then
  set -a
  # shellcheck disable=SC1090
  source <(grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "${_SMOKE_ENV}")
  set +a
fi
unset _SMOKE_ROOT _SMOKE_ENV

: "${BASE_URL:=http://127.0.0.1:8080}"

die() {
  echo "SMOKE FAIL: $*" >&2
  exit 1
}

ok() {
  echo "SMOKE OK:   $*"
}

require_curl() {
  command -v curl >/dev/null 2>&1 || die "curl is required"
}

http_get_expect() {
  local url=$1
  local want=$2
  local code
  code=$(curl -sS -o /dev/null -w "%{http_code}" "$url") || die "curl failed: $url"
  [[ "$code" == "$want" ]] || die "HTTP $code expected $want for $url"
}

json_get() {
  local url=$1
  curl -sS -f "$url" || die "GET failed or non-2xx: $url"
}

# Go service response shape: { "items": [...], "count": N, "next_cursor": "...", "has_more": false }
body_has_items_array() {
  local json=$1
  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -e '.items | type == "array"' >/dev/null 2>&1
  else
    echo "$json" | grep -q '"items"'
  fi
}

body_has_count_field() {
  local json=$1
  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -e '.count | type == "number"' >/dev/null 2>&1
  else
    echo "$json" | grep -q '"count"'
  fi
}

body_has_has_more_field() {
  local json=$1
  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -e 'has("has_more")' >/dev/null 2>&1
  else
    echo "$json" | grep -q '"has_more"'
  fi
}

# Wait for the service to become ready (polls /healthz/ready).
# Usage: wait_ready [max_seconds]
wait_ready() {
  local max="${1:-60}"
  local elapsed=0
  echo "==> Waiting for service to be ready at ${BASE_URL}/healthz/ready (max ${max}s)..."
  while true; do
    code=$(curl -sS -o /dev/null -w "%{http_code}" "${BASE_URL}/healthz/ready" 2>/dev/null || echo "000")
    if [[ "$code" == "200" ]]; then
      ok "service is ready (${elapsed}s)"
      return 0
    fi
    if [[ "$elapsed" -ge "$max" ]]; then
      die "service did not become ready within ${max}s (last HTTP code: $code)"
    fi
    sleep 2
    elapsed=$((elapsed + 2))
  done
}
