#!/usr/bin/env bash
# Build the Go service binary inside a Docker container.
# Produces: go-service/bin/server
# Uses the host Go module cache to avoid re-downloading modules on every build.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Go module cache: reuse the host cache so repeated builds stay fast.
GOPATH_CACHE="${HOME}/.cache/go"
mkdir -p "${GOPATH_CACHE}"

echo "==> Building Go service..."
docker run --rm \
  -u "$(id -u):$(id -g)" \
  -v "${ROOT_DIR}:/workspace" \
  -v "${GOPATH_CACHE}:/go/pkg/mod" \
  -e GOPATH=/go \
  -e GOCACHE=/go/cache \
  -e CGO_ENABLED=0 \
  -e GOOS=linux \
  -e GOARCH=amd64 \
  -w /workspace \
  golang:1.23-alpine \
  go build -ldflags="-s -w" -o bin/server ./cmd/server

echo "==> Build complete: ${ROOT_DIR}/bin/server"
