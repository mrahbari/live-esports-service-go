# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder

WORKDIR /build

# Cache module downloads (layer invalidated only when go.sum changes)
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Statically linked binary — no CGO, no libc dependency
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w -X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)" \
    -o /bin/server ./cmd/server

# ── Runtime stage ─────────────────────────────────────────────────────────────
# distroless: no shell, no package manager, minimal CVE surface
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=builder /bin/server /server
COPY migrations/ /app/migrations/

EXPOSE 8080

# nonroot user (uid=65532) — matches distroless nonroot image
USER nonroot:nonroot

ENTRYPOINT ["/server"]
