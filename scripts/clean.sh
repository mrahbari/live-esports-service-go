#!/usr/bin/env bash
# Tear down the compose stack, remove volumes, and delete the local bin/ directory.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE_CMD=(docker-compose)
fi

if [[ -n "${COMPOSE_CMD[*]:-}" ]]; then
  echo "==> Tearing down compose stack (including volumes)..."
  "${COMPOSE_CMD[@]}" -f deployments/docker-compose.yml down --remove-orphans --volumes 2>/dev/null || true
fi

# Free host ports so the next run.sh starts clean.
"${ROOT_DIR}/scripts/kill-dev-ports.sh"

# Remove local build output.
if [[ -d "${ROOT_DIR}/bin" ]]; then
  echo "==> Removing bin/..."
  rm -rf "${ROOT_DIR}/bin"
fi

echo "==> Clean complete."
