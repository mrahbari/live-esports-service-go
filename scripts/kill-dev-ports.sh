#!/usr/bin/env bash
# Free TCP port(s) on the host so docker compose can bind without "port already allocated" errors.
# Go service defaults: 8080 (app) and 5432 (postgres). No Redis in the Go stack.
# Usage: ./scripts/kill-dev-ports.sh [PORT ...]
set -euo pipefail

if [[ $# -eq 0 ]]; then
  PORTS=(8080 5432)
else
  PORTS=("$@")
fi

echo "==> Freeing port(s): ${PORTS[*]}"

for p in "${PORTS[@]}"; do
  # Stop any Docker container binding this host port.
  container_ids="$(docker ps --format '{{.ID}} {{.Ports}}' 2>/dev/null \
    | grep -E "0\.0\.0\.0:${p}->|:::${p}->" \
    | awk '{print $1}' || true)"
  if [[ -n "${container_ids}" ]]; then
    echo "    Stopping Docker container(s) on port ${p}: ${container_ids}"
    # shellcheck disable=SC2086
    docker stop ${container_ids} 2>/dev/null || true
  fi

  # Kill OS-level processes holding the port.
  if command -v fuser >/dev/null 2>&1; then
    fuser -k "${p}/tcp" 2>/dev/null || true
  elif command -v lsof >/dev/null 2>&1; then
    pids="$(lsof -ti:"${p}" -sTCP:LISTEN 2>/dev/null || true)"
    if [[ -n "${pids:-}" ]]; then
      # shellcheck disable=SC2086
      kill -9 ${pids} 2>/dev/null || true
    fi
  fi
done
