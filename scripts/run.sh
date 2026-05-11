#!/usr/bin/env bash
# Start the Go service Docker Compose stack.
# Mock mode (no Abios API key needed): ABIOS_MOCK_ENABLED=true (default when ABIOS_API_KEY is unset).
# Real Atlas API: set ABIOS_API_KEY in deployments/.env  or use ./scripts/run-atlas.sh
#
# Override ports freed before startup: KILL_DEV_PORTS="8080 5432"
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

# Load deployments/.env so keys set there are visible to this shell.
_ENV_FILE="${ROOT_DIR}/deployments/.env"
if [[ -f "${_ENV_FILE}" ]]; then
  set -a
  # shellcheck disable=SC1090
  source <(grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "${_ENV_FILE}")
  set +a
fi

if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE_CMD=(docker-compose)
else
  echo "Docker Compose is not available. Install docker compose v2 or docker-compose." >&2
  exit 1
fi

COMPOSE_FILE="deployments/docker-compose.yml"

"${COMPOSE_CMD[@]}" -f "${COMPOSE_FILE}" down --remove-orphans >/dev/null 2>&1 || true

# Free host ports before starting (avoids "port already allocated" errors).
# shellcheck disable=SC2086
"${ROOT_DIR}/scripts/kill-dev-ports.sh" ${KILL_DEV_PORTS:-}

# Default to mock mode when no real key is supplied.
if [[ -z "${ABIOS_API_KEY:-}" ]]; then
  export ABIOS_MOCK_ENABLED="${ABIOS_MOCK_ENABLED:-true}"
  echo "==> No ABIOS_API_KEY set — starting in mock mode (ABIOS_MOCK_ENABLED=${ABIOS_MOCK_ENABLED})"
else
  export ABIOS_MOCK_ENABLED="${ABIOS_MOCK_ENABLED:-false}"
  echo "==> ABIOS_API_KEY detected — starting with real Atlas API"
fi

"${COMPOSE_CMD[@]}" -f "${COMPOSE_FILE}" up --build --force-recreate
