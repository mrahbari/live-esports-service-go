#!/usr/bin/env bash
# Run Go unit tests inside a Docker container.
# Integration tests (require a live DB) are skipped by default.
# Set RUN_INTEGRATION=1 to include them (a running postgres is expected on TEST_POSTGRES_DSN).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"


# Load deployments/.env so TEST_POSTGRES_DSN and other overrides set there are visible.
_ENV_FILE="${ROOT_DIR}/deployments/.env"
if [[ -f "${_ENV_FILE}" ]]; then
  set -a
  # shellcheck disable=SC1090
  source <(grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "${_ENV_FILE}")
  set +a
fi

GOPATH_CACHE="${HOME}/.cache/go"
mkdir -p "${GOPATH_CACHE}"

TEST_FLAGS="-race -count=1"
BUILD_TAGS=""

if [[ "${RUN_INTEGRATION:-0}" == "1" ]]; then
  BUILD_TAGS="-tags integration"
  echo "==> Running unit + integration tests (RUN_INTEGRATION=1)..."
else
  echo "==> Running unit tests..."
fi

docker run --rm \
  -u "$(id -u):$(id -g)" \
  -v "${ROOT_DIR}:/workspace" \
  -v "${GOPATH_CACHE}:/go/pkg/mod" \
  -e GOPATH=/go \
  -e GOCACHE=/go/cache \
  -e CGO_ENABLED=0 \
  -e TEST_POSTGRES_DSN="${TEST_POSTGRES_DSN:-}" \
  -w /workspace \
  golang:1.23-alpine \
  go test ${BUILD_TAGS} ${TEST_FLAGS} ./...

echo "==> Tests passed."
