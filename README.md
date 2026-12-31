# mini-score
Web application that serves text based sport scores to clients.

Endpoints:
- `GET /` - directory page
- `GET /privacy` - public privacy policy page (the URL used on the Google Play listing)
- `GET /mlb` or `GET /mlb/{YYYY-MM-DD}` - MLB scores (pretty grid by default; `?format=compact` renders one line per game)
- `GET /nfl` or `GET /nfl/{YYYY-MM-DD}` - NFL scoreboard for the Tuesday–Monday week containing the date (pretty grid by default; `?format=compact` renders one line per game)
- `GET /v1/mlb` or `GET /v1/mlb/{YYYY-MM-DD}` - versioned read-only MLB scoreboard JSON (today when no date is given)
- `GET /v1/nfl` or `GET /v1/nfl/{YYYY-MM-DD}` - versioned read-only NFL scoreboard JSON for a single Eastern calendar day (today when no date is given)
- `GET /health` - liveness probe
- `GET /readyz` - readiness probe

Compact output prints the date header first, then one line per game in the
form `AWAY@HOME AWAY-HOME STATUS`, for example:

```text
BAL@CIN 0-0 Thu, 8:15 PM
```

An unsupported `format` value returns `400 Bad Request`.

## JSON API (v1)

The `/v1` routes are versioned, read-only JSON scoreboards intended for the
mobile app. They are built on the same MLB/NFL data loading paths as the text
routes, but NFL `/v1` responses are filtered to the single requested Eastern
calendar day (not the full Tuesday–Monday week).

Response schema:

```json
{
  "date": "2026-12-30",
  "league": "nfl",
  "games": [
    {
      "id": "401772123",
      "startTime": "2026-12-31T01:15:00Z",
      "away": {"abbr": "BAL", "score": 0},
      "home": {"abbr": "CIN", "score": 0},
      "status": "pre",
      "detail": "Thu, 8:15 PM"
    }
  ]
}
```

- `date` is the requested date (`YYYY-MM-DD`); `league` is `mlb` or `nfl`.
- `games` is always a JSON array (never `null`), sorted by `startTime`
  ascending then `id`. It is empty when there are no games.
- `id` is the MLB `gamePk` as a decimal string, or the NFL game ID.
- `startTime` is RFC3339 in UTC.
- `away` and `home` contain the team `abbr` and current `score` (runs for MLB,
  sum of quarter scores for NFL; `0` when unknown).
- `status` is one of `pre`, `live`, `final`, `delayed`, `postponed`, or
  `canceled`.
- `detail` is a display-ready short string (for example `Final`, `Delayed`,
  `Top 7th`, `Q4 05:43`, `Thu, 8:15 PM`, or `TBD`).
- `innings` is optional and only present for MLB games that have at least one
  known inning; it is omitted for pre-game MLB games and all NFL games. It has
  `away` and `home` arrays of per-inning runs where index `0` is inning 1:

```json
{
  "id": "823452",
  "startTime": "2026-06-15T22:40:00Z",
  "away": {"abbr": "MIA", "score": 0},
  "home": {"abbr": "PHI", "score": 7},
  "status": "final",
  "detail": "Final",
  "innings": {"away": [0, 0, 0, 0, 0, 0, 0, 0, 0], "home": [0, 1, 2, 0, 2, 0, 0, 2, 0]}
}
```

- `quarters` is optional and only present for NFL games that have started or
  finished (`status` `live` or `final`) and have at least one known quarter
  score; it is omitted before the game starts and for all MLB games. It has
  `away` and `home` arrays of per-quarter points where index `0` is Q1; entries
  beyond the 4th are overtime periods (index `4` is OT, index `5` is 2OT, and
  so on):

```json
{
  "id": "401873026",
  "startTime": "2026-11-01T18:00:00Z",
  "away": {"abbr": "BUF", "score": 36},
  "home": {"abbr": "BAL", "score": 10},
  "status": "final",
  "detail": "Final",
  "quarters": {"away": [10, 6, 7, 13], "home": [7, 0, 3, 0]}
}
```

Responses use `application/json; charset=utf-8` and share the existing HTTP
caching layer: strong quoted `ETag` (variants `mlb:json` and `nfl:json`),
`If-None-Match` → `304 Not Modified`, `Cache-Control`, and `Vary`.
`Cache-Control` for `/v1` is day-based for both leagues: once the requested
Eastern calendar day has ended the response uses `public, max-age=86400`;
today, future dates, and requests without a date use
`public, max-age=5, stale-while-revalidate=25`.

CORS is enabled on the `/v1` group only: any origin (`*`), `GET`/`HEAD`/`OPTIONS`,
`If-None-Match` and `Content-Type` request headers, `ETag` exposed, and
preflight max age `86400`. Invalid dates return `400`, internal failures return
a generic `500` without leaking underlying error text, and a facade without the
structured endpoint returns `501`.

## Mobile app

`mobile/` contains Mini Score, a deliberately small Expo (React Native) +
TypeScript app for people who want only scoreboards: NFL and MLB tabs, a
15-day date strip, a month-calendar date picker for jumping to any date (the
strip recenters on the picked date, with Today shortcuts), NFL quarter-by-
quarter and MLB inning-by-inning line scores, and one list of games. No
accounts, favorites, settings, ads, or tracking. The footer links to the live
Mini Score website, and an optional creator tip link can be enabled with
`EXPO_PUBLIC_TIP_URL` (hidden by default).

- Reads only the `/v1` JSON API; defaults to the production Cloud Run service
  and can be pointed elsewhere with `EXPO_PUBLIC_API_BASE_URL`.
- Sends `If-None-Match` with cached ETags, hydrates instantly from an
  AsyncStorage snapshot, and polls every 30s only while a live game is on
  screen and the app is in the foreground (otherwise just on foreground return
  and pull-to-refresh).
- Light/dark palettes from the system color scheme, plain `StyleSheet`, system
  fonts, no navigation or UI libraries.

```sh
cd mobile
npm install
npx expo start      # press i, a, or w; or: npm run web / npm run android / npm run ios
```

See [`mobile/README.md`](mobile/README.md) for the API contract, scripts, EAS
build/submit steps, and design notes, and [`mobile/RELEASE.md`](mobile/RELEASE.md)
for release signing, the signed AAB/APK build script, and the Google Play
upload checklist. CI runs the mobile typecheck and Jest suite in a separate
`mobile` job.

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

## Architecture & performance

- **NFL ingestion:** a single batch poller worker (env `NFL_POLL_INTERVAL`,
  default `10s`) fetches one ESPN scoreboard per tick from
  `site.api.espn.com`, updates only changed games in Postgres, and fetches
  per-game summary linescores only when a game's total score changes.
- **MLB ingestion:** the same worker also polls the MLB StatsAPI hydrated
  schedule (`hydrate=linescore,team`) for a rolling Eastern-time window
  (yesterday through tomorrow) every `MLB_POLL_INTERVAL` (default `10s`). It
  writes only changed games and inning scores to the `mlb_game` and
  `mlb_inning_score` tables in Postgres.
- **HTTP read paths:** `/nfl` and `/mlb` both read from Postgres first. The NFL
  read path briefly caches rendered scoreboards (env
  `NFL_SCOREBOARD_CACHE_TTL`, default `2s`) and never calls upstream sports
  APIs.
- **MLB fallback:** if `/mlb` is requested for a date with no stored games
  (for example a historical date outside the worker's rolling window), the
  service fetches that single hydrated date from the MLB API as a backup,
  renders it, persists the games/innings for subsequent requests, and caches
  results (including empty boards) in memory for `MLB_FALLBACK_CACHE_TTL`
  (default `30s`). Concurrent misses for the same date share one upstream
  request, and upstream failures degrade to an empty scoreboard instead of an
  error.
- **HTTP delivery:** responses carry `ETag` and honor `If-None-Match` with
  `304 Not Modified`. `Cache-Control` uses a long cache lifetime for past
  dates/weeks and `max-age=5, stale-while-revalidate=25` for current/future
  dates. Responses are gzipped with a 256-byte minimum threshold and include
  `Vary: User-Agent`.
- **Database pool:** connection pool size and lifetime are tunable per
  instance (see Configuration) to stay within serverless Postgres connection
  limits on Cloud Run.

## Development

Requires Go (see `go.mod` for the minimum and toolchain versions).

```sh
make tools      # install pinned golangci-lint and govulncheck into ./bin
make check      # gofmt, go vet, golangci-lint, and unit tests
make vuln       # govulncheck against the Go vulnerability database
make test       # run unit tests
make test-integration  # run unit + PostgreSQL integration tests (needs TEST_DATABASE_URL)
make bench      # run Go benchmarks with allocation stats
make mobile-check      # mobile typecheck + Jest suite (needs `cd mobile && npm install` once)
```

Individual analysis steps are also available: `make fmt`, `make fmt-check`,
`make vet`, `make lint`, and `make gen` (regenerate mocks).

### Configuration

Required environment variables: `POSTGRES_USER`, `POSTGRES_PASSWORD`,
`POSTGRES_DATABASE`, `POSTGRES_HOST`, `POSTGRES_PORT`, and
`POSTGRES_SSL_MODE`.

Optional database pool settings:

- `DB_MAX_OPEN_CONNS` - maximum open connections per instance (default `10`)
- `DB_MAX_IDLE_CONNS` - maximum idle connections (default same as `DB_MAX_OPEN_CONNS`)
- `DB_CONN_MAX_LIFETIME` - connection lifetime as a Go duration (default `5m`)

Optional service settings:

- `NFL_POLL_INTERVAL` - NFL batch poller interval (default `10s`)
- `NFL_SCOREBOARD_CACHE_TTL` - rendered NFL scoreboard cache TTL (default `2s`)
- `MLB_POLL_INTERVAL` - MLB worker poll interval (default `10s`)
- `MLB_FALLBACK_CACHE_TTL` - in-memory cache TTL for the MLB API fallback (default `30s`)

The HTTP server listens on `:8080` by default. Set `ADDR` (for example
`ADDR=:9090`) to override the listen address, or set `PORT` (for example
`PORT=9090`) to change just the port.

## NFL backfill

`service/cmd/nflbackfill` backfills completed NFL games for an inclusive range
of America/New_York calendar dates from ESPN scoreboards. It marks games final
(`F` / `Final`), repairs placeholder start times, and writes quarter-by-quarter
scores including overtime periods; it skips non-final games (live, scheduled,
postponed, canceled) without touching their rows, and skips final events whose
abbreviations are not NFL teams (for example the Pro Bowl) without treating
them as errors.

The command is idempotent: existing final games with matching start times are
not updated, and quarter score upserts are conditional no-ops when scores are
unchanged. Transient date fetch failures are retried and reported while other
dates still apply.

It uses the same required `POSTGRES_*` environment variables (and optional
`DB_*` pool settings) as the server and scheduler:

```sh
go run ./service/cmd/nflbackfill --from 2026-01-12 --to 2026-12-30
go run ./service/cmd/nflbackfill --from 2026-01-12 --to 2026-12-30 --dry-run
```

- `--from` is required (`YYYY-MM-DD`).
- `--to` defaults to today in America/New_York.
- `--workers` controls concurrent scoreboard fetches (1–8, default `4`).
- `--dry-run` fetches and validates but performs no database writes, while
  still reporting what would be inserted, updated, or unchanged.

A Makefile shortcut is available too:

```sh
make backfill-nfl FROM=2026-01-12 TO=2026-12-30 ARGS=--dry-run
```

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
