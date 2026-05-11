#!/usr/bin/env bash
# Tail logs from the running Go service container.
# Usage: ./scripts/logs.sh [--follow]  (default: follow)
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE_CMD=(docker-compose)
else
  echo "Docker Compose is not available." >&2
  exit 1
fi

FOLLOW_FLAG="${1:---follow}"

"${COMPOSE_CMD[@]}" -f deployments/docker-compose.yml logs "${FOLLOW_FLAG}" app
