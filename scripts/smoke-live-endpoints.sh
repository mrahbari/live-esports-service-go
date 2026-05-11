#!/usr/bin/env bash
# GET /v2/series/live, /v2/teams/live, /v2/players/live, /v2/series/upcoming
# Expect 200 + JSON with items array + count + has_more fields.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=smoke-common.sh
. "${SCRIPT_DIR}/smoke-common.sh"

require_curl

for path in /v2/series/live /v2/teams/live /v2/players/live /v2/series/upcoming; do
  url="${BASE_URL}${path}"
  http_get_expect "$url" 200

  body=$(json_get "$url")
  body_has_items_array "$body"    || die "missing 'items' array on ${path}"
  body_has_count_field "$body"    || die "missing 'count' field on ${path}"
  body_has_has_more_field "$body" || die "missing 'has_more' field on ${path}"

  ok "$path"
done

# Verify cursor pagination: take=1 and follow next_cursor
if command -v jq >/dev/null 2>&1; then
  url="${BASE_URL}/v2/series/live?take=1"
  body=$(json_get "$url")
  count=$(echo "$body" | jq -r '.count')
  has_more=$(echo "$body" | jq -r '.has_more')
  next_cursor=$(echo "$body" | jq -r '.next_cursor // empty')

  if [[ "$count" -gt 0 && "$has_more" == "true" && -n "$next_cursor" ]]; then
    url2="${BASE_URL}/v2/series/live?take=1&cursor=${next_cursor}"
    http_get_expect "$url2" 200
    ok "/v2/series/live cursor pagination (next_cursor=${next_cursor})"
  else
    ok "/v2/series/live cursor pagination (not enough data to paginate)"
  fi
fi
