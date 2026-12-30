# mini-score
Web application that serves text based sport scores to clients.

Endpoints:
- `GET /` - directory page
- `GET /mlb` or `GET /mlb/{YYYY-MM-DD}` - MLB scores
- `GET /nfl` or `GET /nfl/{YYYY-MM-DD}` - NFL scoreboard

## Development

Requires Go (see `go.mod` for the minimum and toolchain versions).

```sh
make tools      # install pinned golangci-lint and govulncheck into ./bin
make check      # gofmt, go vet, golangci-lint, and unit tests
make vuln       # govulncheck against the Go vulnerability database
make test       # run unit tests
```

Individual analysis steps are also available: `make fmt`, `make fmt-check`,
`make vet`, and `make lint`.

### Configuration

The server and scheduler require PostgreSQL with the migrations in
`service/internal/nfl/logic/internal/data-access/db/migrations` applied:

```sh
make migrate-up NFL_CONNECTION_STRING=postgres://user:password@localhost:5432/postgres?sslmode=disable
```

Required environment variables: `POSTGRES_USER`, `POSTGRES_PASSWORD`,
`POSTGRES_DATABASE`, `POSTGRES_HOST`, `POSTGRES_PORT`, and
`POSTGRES_SSL_MODE`.

### Containers

Dockerfiles live in `dockerfiles/`:

- `service.Dockerfile` - HTTP service on port 8080
- `nflscheduler.Dockerfile` - NFL schedule/score sync worker
- `database.Dockerfile` - PostgreSQL with the schema seed data

Build them with `make docker-build-service`, `make docker-build-nflscheduler`,
and `make docker-build-database`.
