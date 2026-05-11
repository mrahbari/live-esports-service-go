#!/usr/bin/env bash
# Stronger response contract check: validates field types and non-negative counts via jq.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=smoke-common.sh
. "${SCRIPT_DIR}/smoke-common.sh"

require_curl

url="${BASE_URL}/v2/series/live"
body=$(json_get "$url")

if command -v jq >/dev/null 2>&1; then
  # items must be an array
  echo "$body" | jq -e '.items | type == "array"' >/dev/null 2>&1 \
    || die "items is not an array on /v2/series/live"

  # count must be a non-negative integer
  count=$(echo "$body" | jq -r '.count')
  [[ "$count" =~ ^[0-9]+$ ]] \
    || die "count '${count}' is not a non-negative integer on /v2/series/live"

  # has_more must be a boolean
  has_more=$(echo "$body" | jq -r '.has_more')
  [[ "$has_more" == "true" || "$has_more" == "false" ]] \
    || die "has_more '${has_more}' must be boolean on /v2/series/live"

  # If items are non-empty, validate series_id field exists
  item_count=$(echo "$body" | jq '.items | length')
  if [[ "$item_count" -gt 0 ]]; then
    echo "$body" | jq -e '.items[0] | has("series_id")' >/dev/null 2>&1 \
      || die "items[0] missing series_id on /v2/series/live"
    echo "$body" | jq -e '.items[0] | has("state")' >/dev/null 2>&1 \
      || die "items[0] missing state on /v2/series/live"
  fi

  ok "response contract on /v2/series/live (count=${count}, items=${item_count})"
else
  # Fallback: grep-based checks without jq
  body_has_items_array "$body"    || die "missing items array"
  body_has_count_field "$body"    || die "missing count field"
  body_has_has_more_field "$body" || die "missing has_more field"
  ok "response contract on /v2/series/live (jq not available — basic check only)"
fi
