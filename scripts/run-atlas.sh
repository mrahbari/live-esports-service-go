#!/usr/bin/env bash
# Start the Go service against the real Abios Atlas API.
# Reads ABIOS_API_KEY from the environment, or from deployments/.env if not set.
# Equivalent: ABIOS_API_KEY=<key> ABIOS_MOCK_ENABLED=false ./scripts/run.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Auto-load deployments/.env if ABIOS_API_KEY is not already in the environment.
ENV_FILE="${ROOT_DIR}/deployments/.env"
if [[ -z "${ABIOS_API_KEY:-}" && -f "${ENV_FILE}" ]]; then
  # Export only lines that look like KEY=VALUE (skip comments and blanks).
  set -a
  # shellcheck disable=SC1090
  source <(grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "${ENV_FILE}")
  set +a
fi

if [[ -z "${ABIOS_API_KEY:-}" ]]; then
  echo "ERROR: ABIOS_API_KEY is not set." >&2
  echo "Set it in deployments/.env  or pass it inline:" >&2
  echo "  ABIOS_API_KEY=<token> ./scripts/run-atlas.sh" >&2
  exit 1
fi

export ABIOS_MOCK_ENABLED=false
KILL_DEV_PORTS="${KILL_DEV_PORTS:-}" exec "${ROOT_DIR}/scripts/run.sh"
