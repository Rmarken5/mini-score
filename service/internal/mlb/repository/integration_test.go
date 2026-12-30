package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/migrations"
)

// TestMLBRepositoryIntegration requires a disposable PostgreSQL database.
// Set TEST_DATABASE_URL to run it (see `make test-integration`).
func TestMLBRepositoryIntegration(t *testing.T) {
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

	repo := repository.New(db)
	gameOneID := "mlb-int-1-" + uuid.NewString()
	gameTwoID := "mlb-int-2-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM mlb_game WHERE id IN ($1, $2)`, gameOneID, gameTwoID)
	})

	gameTimeOne := time.Date(2026, time.June, 15, 17, 5, 0, 0, time.UTC)
	gameTimeTwo := gameTimeOne.Add(3 * time.Hour)
	games := []repository.Game{
		{
			ID: gameOneID, GameTime: gameTimeOne, StatusCode: "I", DetailedState: "In Progress",
			AwayTeam: "NYM", HomeTeam: "WSH", AwayScore: 2, HomeScore: 3,
			AwayHits: 5, HomeHits: 7, AwayErrors: 0, HomeErrors: 1,
			CurrentInning: 7, CurrentInningOrdinal: "7th", InningHalf: "Bottom",
		},
		{
			ID: gameTwoID, GameTime: gameTimeTwo, StatusCode: "S", DetailedState: "Scheduled",
			AwayTeam: "BOS", HomeTeam: "NYY",
		},
	}
	innings := []repository.InningScore{
		{GameID: gameOneID, Half: "away", Inning: 1, Runs: 1},
		{GameID: gameOneID, Half: "home", Inning: 1, Runs: 0},
		{GameID: gameOneID, Half: "away", Inning: 2, Runs: 1},
		{GameID: gameOneID, Half: "home", Inning: 2, Runs: 3},
	}
	require.NoError(t, repo.UpsertGames(ctx, games, innings))
	require.NoError(t, repo.UpsertGames(ctx, nil, nil), "empty upsert should be a no-op")

	// Range is [start, end): the second game at the end boundary is excluded.
	listed, err := repo.ListGames(ctx, gameTimeOne.Add(-time.Hour), gameTimeTwo)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, gameOneID, listed[0].ID)
	assert.True(t, gameTimeOne.Equal(listed[0].GameTime))
	assert.Equal(t, "NYM", listed[0].AwayTeam)
	assert.Equal(t, "WSH", listed[0].HomeTeam)
	assert.Equal(t, 2, listed[0].AwayScore)
	assert.Equal(t, 3, listed[0].HomeScore)
	assert.Equal(t, 5, listed[0].AwayHits)
	assert.Equal(t, 7, listed[0].HomeHits)
	assert.Equal(t, 1, listed[0].HomeErrors)
	assert.Equal(t, 7, listed[0].CurrentInning)
	assert.Equal(t, "7th", listed[0].CurrentInningOrdinal)
	assert.Equal(t, "Bottom", listed[0].InningHalf)

	all, err := repo.ListGames(ctx, gameTimeOne, gameTimeTwo.Add(time.Second))
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, gameOneID, all[0].ID)
	assert.Equal(t, gameTwoID, all[1].ID)

	listedInnings, err := repo.ListInnings(ctx, gameTimeOne.Add(-time.Hour), gameTimeTwo)
	require.NoError(t, err)
	require.Len(t, listedInnings, 4)
	assert.Equal(t, []repository.InningScore{
		{GameID: gameOneID, Half: "away", Inning: 1, Runs: 1},
		{GameID: gameOneID, Half: "home", Inning: 1, Runs: 0},
		{GameID: gameOneID, Half: "away", Inning: 2, Runs: 1},
		{GameID: gameOneID, Half: "home", Inning: 2, Runs: 3},
	}, listedInnings)

	// Re-upserting identical data leaves updated_at untouched (conditional upsert).
	var before time.Time
	require.NoError(t, db.GetContext(ctx, &before, `SELECT updated_at FROM mlb_game WHERE id = $1`, gameOneID))
	time.Sleep(20 * time.Millisecond)
	require.NoError(t, repo.UpsertGames(ctx, games[:1], innings))
	var after time.Time
	require.NoError(t, db.GetContext(ctx, &after, `SELECT updated_at FROM mlb_game WHERE id = $1`, gameOneID))
	assert.True(t, before.Equal(after), "unchanged game should not be rewritten")

	// Updated score and shortened innings replace prior inning rows.
	updatedGame := games[0]
	updatedGame.StatusCode = "F"
	updatedGame.DetailedState = "Final"
	updatedGame.AwayScore = 4
	updatedGame.HomeScore = 5
	updatedInnings := []repository.InningScore{
		{GameID: gameOneID, Half: "away", Inning: 1, Runs: 4},
		{GameID: gameOneID, Half: "home", Inning: 1, Runs: 5},
	}
	require.NoError(t, repo.UpsertGames(ctx, []repository.Game{updatedGame}, updatedInnings))

	got, err := repo.ListGames(ctx, gameTimeOne, gameTimeOne.Add(time.Second))
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "F", got[0].StatusCode)
	assert.Equal(t, 4, got[0].AwayScore)
	assert.Equal(t, 5, got[0].HomeScore)

	gotInnings, err := repo.ListInnings(ctx, gameTimeOne, gameTimeOne.Add(time.Second))
	require.NoError(t, err)
	assert.Equal(t, updatedInnings, gotInnings, "old innings beyond the new set should be removed")

	// Deleting the game cascades to inning rows.
	_, err = db.ExecContext(ctx, `DELETE FROM mlb_game WHERE id = $1`, gameOneID)
	require.NoError(t, err)
	var orphanCount int
	require.NoError(t, db.GetContext(ctx, &orphanCount, `SELECT COUNT(*) FROM mlb_inning_score WHERE game_id = $1`, gameOneID))
	assert.Equal(t, 0, orphanCount)

	_, err = db.ExecContext(ctx, `DELETE FROM mlb_game WHERE id = $1`, gameTwoID)
	require.NoError(t, err)

	// ListInnings error path with a cancelled context.
	cancelledCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	_, err = repo.ListGames(cancelledCtx, time.Now(), time.Now().Add(time.Hour))
	require.Error(t, err)
	_, err = repo.ListInnings(cancelledCtx, time.Now(), time.Now().Add(time.Hour))
	require.Error(t, err)
}
