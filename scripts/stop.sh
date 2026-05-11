#!/usr/bin/env bash
# Stop the Go service Docker Compose stack and remove orphan containers.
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

"${COMPOSE_CMD[@]}" -f deployments/docker-compose.yml down --remove-orphans
