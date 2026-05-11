# live-esports-service-go

Production-grade Go reimplementation of the Java Spring Boot live-esports polling service.

## Quick start

### Prerequisites

- Docker + Docker Compose
- Go 1.25+ (for local development)

### Run with mock data (no API key needed)

```bash
# Initialize go module if not already done
go mod tidy

# Start the service
cd live-esports-service-go
ABIOS_MOCK_ENABLED=true docker compose -f deployments/docker-compose.yml up --build
```

Service listens on `http://localhost:8080`.

### Run with a real Abios API key

```bash
cp deployments/.env.example deployments/.env
# Edit deployments/.env — set ABIOS_API_KEY and ABIOS_MOCK_ENABLED=false
docker compose -f deployments/docker-compose.yml up --build
```

### API Documentation & Testing

- **Postman Collection:** A Postman collection is available at `docs/postman/collection.json`. Import it into Postman to test all endpoints.

### Stop

```bash
docker compose -f deployments/docker-compose.yml down
```

## Using the scripts

All scripts live in `scripts/` and mirror the Java service's `scripts/` conventions.

| Script | Purpose |
|---|---|
| `scripts/run.sh` | Build and start the stack (Postgres + app) |
| `scripts/stop.sh` | Stop and remove containers |
| `scripts/build.sh` | Build the Docker image only |
| `scripts/test.sh` | Run unit tests inside Docker |
| `scripts/run-smoke-tests.sh` | Full HTTP smoke test suite |

```bash
# Start
./scripts/run.sh

# Run smoke tests (in another terminal once the service is up)
./scripts/run-smoke-tests.sh

# Stop
./scripts/stop.sh
```

## API endpoints

All endpoints return `{"items": [...], "count": N, "has_more": bool}`.

| Method | Path | Description |
|---|---|---|
| `GET` | `/v2/series/live` | Live and ongoing series |
| `GET` | `/v2/series/upcoming` | Upcoming series |
| `GET` | `/v2/teams/live` | Teams in live series |
| `GET` | `/v2/players/live` | Players in live series |
| `GET` | `/healthz/live` | Liveness probe |
| `GET` | `/healthz/ready` | Readiness probe |
| `GET` | `/metrics` | Prometheus metrics |

### Cursor pagination

```
GET /v2/series/live?take=10
GET /v2/series/live?take=10&cursor=<next_cursor>
```

## Configuration

All configuration is via environment variables. Defaults suit local development.

| Variable | Default | Description |
|---|---|---|
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_NAME` / `POSTGRES_DB` | `esports` | Database name |
| `DB_USER` / `POSTGRES_USER` | `esports` | Database user |
| `DB_PASSWORD` / `POSTGRES_PASSWORD` | _(empty)_ | Database password |
| `ABIOS_API_KEY` | _(empty)_ | Abios Atlas API key |
| `ABIOS_MOCK_ENABLED` | `false` | Use mock gateway (no real API calls) |
| `SERVER_PORT` / `PORT` | `8080` | HTTP listen port |
| `POLLING_ENABLED` | `true` | Enable background polling |
| `APP_POLLING_LIVE_INTERVAL_MS` | `3000ms` | Live poll interval (Go duration) |
| `APP_POLLING_UPCOMING_INTERVAL_MS` | `15000ms` | Upcoming poll interval |

## Development

### Run tests

```bash
# Unit tests only
docker run --rm -v "$(pwd):/workspace" -w /workspace golang:1.23-alpine go test ./...

# Or via the script
./scripts/test.sh
```

### Build binary locally

```bash
go build -o server ./cmd/server
```

### Apply schema migrations manually

Migrations run automatically on startup from the `migrations/` directory. The SQL file is idempotent (`CREATE TABLE IF NOT EXISTS`).

## Secrets management

The project uses environment variables for all secrets. **Never commit real credentials.**

For local development:
1. Copy `deployments/.env.example` to `deployments/.env`
2. Fill in `ABIOS_API_KEY` and `POSTGRES_PASSWORD`
3. Docker Compose loads `deployments/.env` automatically

For production, inject secrets via Kubernetes `Secret` objects or your platform's secret manager — the service reads the same env var names regardless of how they are injected.
