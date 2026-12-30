# mini-score
Web application that serves text based sport scores to clients.

Endpoints:
- `GET /` - directory page
- `GET /mlb` or `GET /mlb/{YYYY-MM-DD}` - MLB scores
- `GET /nfl` or `GET /nfl/{YYYY-MM-DD}` - NFL scoreboard for the Tuesday–Monday week containing the date
- `GET /healthz` - liveness probe
- `GET /readyz` - readiness probe

## Quickstart (Docker Compose)

```sh
make compose-up      # or: docker compose up --build
```

This starts PostgreSQL, the HTTP service, and the NFL scheduler on a dedicated
compose network. The service is available at http://localhost:8081 (container
port 8080). Both the server and scheduler automatically apply the embedded
database migrations on startup, so no separate migration step is required.

Useful commands:

```sh
make compose-logs    # follow logs from all services
make compose-ps      # show container status
make compose-down    # stop and remove containers (keeps the db volume)
```

Containers run as a non-root `app` user.

## Development

Requires Go (see `go.mod` for the minimum and toolchain versions).

```sh
make tools      # install pinned golangci-lint and govulncheck into ./bin
make check      # gofmt, go vet, golangci-lint, and unit tests
make vuln       # govulncheck against the Go vulnerability database
make test       # run unit tests
```

Individual analysis steps are also available: `make fmt`, `make fmt-check`,
`make vet`, `make lint`, and `make gen` (regenerate mocks).

### Configuration

Required environment variables: `POSTGRES_USER`, `POSTGRES_PASSWORD`,
`POSTGRES_DATABASE`, `POSTGRES_HOST`, `POSTGRES_PORT`, and
`POSTGRES_SSL_MODE`.

The HTTP server listens on `:8080` by default. Set `ADDR` (for example
`ADDR=:9090`) to override the listen address, or set `PORT` (for example
`PORT=9090`) to change just the port.

### Migrations

The server and scheduler apply the embedded migrations in
`service/internal/nfl/logic/internal/data-access/db/migrations` automatically
on startup. The Makefile targets remain available for manual use against a
local database:

```sh
make migrate-up NFL_CONNECTION_STRING=postgres://user:password@localhost:5432/postgres?sslmode=disable
make migrate-down NFL_CONNECTION_STRING=postgres://user:password@localhost:5432/postgres?sslmode=disable
```

### Containers

Dockerfiles live in `dockerfiles/` and are built from the repository root
context (the shared rules live in the root `.dockerignore`):

- `service.Dockerfile` - HTTP service on port 8080
- `nflscheduler.Dockerfile` - NFL schedule/score sync worker
- `database.Dockerfile` - PostgreSQL with matching defaults (user/password, db `postgres`)

Build them with `make docker-build-service`, `make docker-build-nflscheduler`,
`make docker-build-database`, or all at once with `make docker-build-all`.
The existing `make docker-run-*` targets use the registry image tags for
manual container runs; see `docker-compose.yml` for the wired-up local stack.
