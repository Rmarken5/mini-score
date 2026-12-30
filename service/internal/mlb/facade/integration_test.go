package facade

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/migrations"
)

type stubDateFetcher struct {
	calls     int
	responses []fetcher.FetchScoreResponse
	err       error
}

func (s *stubDateFetcher) FetchScoreDays(_ context.Context, _ time.Time) ([]fetcher.FetchScoreResponse, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.responses, nil
}

// TestScoreFacadeIntegration_FallbackPersistsAndThenReadsDatabase requires a
// disposable PostgreSQL database. Set TEST_DATABASE_URL to run it (see
// `make test-integration`).
func TestScoreFacadeIntegration_FallbackPersistsAndThenReadsDatabase(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	db, err := sqlx.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	require.NoError(t, migrations.Run(ctx, db))

	const gameID = "990000123"
	cleanup := func() {
		_, _ = db.Exec(`DELETE FROM mlb_game WHERE id = $1`, gameID)
	}
	cleanup()
	t.Cleanup(cleanup)

	gameTime := time.Date(2040, time.April, 1, 17, 5, 0, 0, time.UTC)
	response := fetcher.FetchScoreResponse{
		GamePk: 990000123,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        9,
				CurrentInningOrdinal: "9th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: 2, Hits: 6, Errors: 0},
					Home: fetcher.TeamStat{Runs: 3, Hits: 8, Errors: 1},
				},
				Innings: fetcher.Innings{
					{Num: 1, Away: fetcher.Away{Runs: 1}, Home: fetcher.Home{Runs: 0}},
					{Num: 2, Away: fetcher.Away{Runs: 1}, Home: fetcher.Home{Runs: 3}},
				},
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: "F", DetailedState: "Final"},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: "BOS", TeamName: "BOS"},
				Home: fetcher.TeamData{Abbreviation: "NYY", TeamName: "NYY"},
			},
			DateTime: fetcher.DateTime{DateTime: gameTime, Time: "1:05", AMPM: "PM"},
		},
	}
	upstream := &stubDateFetcher{responses: []fetcher.FetchScoreResponse{response}}
	facade := NewScoreFacade(zerolog.Nop(), db, upstream)

	date := time.Date(2040, time.April, 1, 0, 0, 0, 0, time.UTC)
	out, err := facade.ProcessScoresCompact(ctx, date)
	require.NoError(t, err)
	assert.Equal(t, "Apr, 01 2040\nBOS@NYY 2-3 Final\n", out)
	assert.Equal(t, 1, upstream.calls)

	// Fallback persisted the game and both innings rows.
	repo := repository.New(db)
	start, end := mlbDayWindow(date)
	games, err := repo.ListGames(ctx, start, end)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, gameID, games[0].ID)
	innings, err := repo.ListInnings(ctx, start, end)
	require.NoError(t, err)
	assert.Len(t, innings, 4)

	// Once the date is stored, requests must be served from the DB even when
	// the upstream is unavailable.
	upstream.err = errors.New("mlb api unavailable")
	upstream.responses = nil
	out, err = facade.ProcessScoresCompact(ctx, date)
	require.NoError(t, err)
	assert.Equal(t, "Apr, 01 2040\nBOS@NYY 2-3 Final\n", out)
	assert.Equal(t, 1, upstream.calls, "stored date must not trigger the fallback again")

	pretty, err := facade.ProcessScores(ctx, date)
	require.NoError(t, err)
	assert.Contains(t, pretty, "BOS")
	assert.Contains(t, pretty, "NYY")
	assert.Equal(t, 1, upstream.calls)
}
