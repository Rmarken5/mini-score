package db_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/migrations"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
)

// TestMigrationsAndRepository requires a disposable PostgreSQL database.
// Set TEST_DATABASE_URL to run it, for example:
//
//	TEST_DATABASE_URL=postgres://user:password@localhost:55432/postgres?sslmode=disable go test ./service/internal/nfl/logic/internal/data-access/db/...
func TestMigrationsAndRepository(t *testing.T) {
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

	// Applying migrations must succeed and be idempotent.
	require.NoError(t, migrations.Run(ctx, db))
	require.NoError(t, migrations.Run(ctx, db), "migrations.Run should be idempotent")

	versions, err := migrations.Versions()
	require.NoError(t, err)

	var applied int
	require.NoError(t, db.GetContext(ctx, &applied, `SELECT COUNT(*) FROM mini_score_schema_migrations`))
	assert.Equal(t, len(versions), applied)

	for _, table := range []string{"team", "game", "game_quarter_score", "mlb_game", "mlb_inning_score", "mini_score_schema_migrations"} {
		var exists bool
		err := db.GetContext(ctx, &exists, `SELECT to_regclass($1) IS NOT NULL`, "public."+table)
		require.NoError(t, err)
		assert.True(t, exists, "expected table %s to exist", table)
	}

	for _, index := range []string{
		"idx_game_game_time",
		"idx_game_quarter_score_game_id",
		"idx_game_quarter_score_team_id",
		"idx_mlb_game_game_time",
	} {
		var count int
		err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1`, index)
		require.NoError(t, err)
		assert.Equal(t, 1, count, "expected index %s to exist", index)
	}

	var triggerCount int
	err = db.GetContext(ctx, &triggerCount, `SELECT COUNT(*) FROM pg_trigger
		WHERE NOT tgisinternal
		  AND tgname IN (
		      'update_game_created_at',
		      'update_game_quarter_created_at',
		      'update_game_updated_at',
		      'update_game_quarter_updated_at'
		  )`)
	require.NoError(t, err)
	assert.Equal(t, 4, triggerCount, "expected all migration triggers to exist")

	repo := repository.NewRepository(zerolog.Nop(), db)

	teams, err := repo.GetAllTeams()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(teams), 32, "expected the 32 seeded teams")

	jets, err := repo.GetTeamByAbv("NYJ")
	require.NoError(t, err)
	require.NotNil(t, jets)
	assert.Equal(t, "New York Jets", jets.Name)

	bills, err := repo.GetTeamByAbv("BUF")
	require.NoError(t, err)
	require.NotNil(t, bills)

	gameID := "integration-test-" + uuid.NewString()
	gameTime := time.Now().UTC().Truncate(time.Second)
	game := repository.Game{
		ID:        gameID,
		GameTime:  gameTime,
		Quarter:   "1",
		GameClock: "15:00",
		AwayTeam:  jets.ID.String(),
		HomeTeam:  bills.ID.String(),
	}
	require.NoError(t, repo.InsertGame(game))

	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM game_quarter_score WHERE game_id = $1`, gameID)
		_, _ = db.Exec(`DELETE FROM game WHERE id = $1`, gameID)
	})

	got, err := repo.GetGame(gameID)
	require.NoError(t, err)
	assert.Equal(t, gameID, got.ID)
	assert.True(t, gameTime.Equal(got.GameTime), "game time should round-trip")
	assert.Equal(t, jets.ID.String(), got.AwayTeam)
	assert.Equal(t, bills.ID.String(), got.HomeTeam)

	_, err = db.ExecContext(ctx,
		`INSERT INTO game_quarter_score (game_id, team_id, quarter, score) VALUES ($1, $2, '1', 7)`,
		gameID, jets.ID)
	require.NoError(t, err)

	scores, err := repo.GetGameTeamQuarterScore(gameTime.Add(-time.Hour), nil)
	require.NoError(t, err)
	var found bool
	for _, score := range scores {
		if score.GameID == gameID && score.TeamAbbreviation == "NYJ" && score.Quarter == "1" {
			assert.Equal(t, "7", score.Score)
			found = true
		}
	}
	assert.True(t, found, "expected quarter score for inserted game")

	// Batch updates change only the provided games.
	updatedTime := gameTime.Add(2 * time.Hour)
	require.NoError(t, repo.UpdateGamesBatch([]repository.Game{{
		ID:        gameID,
		GameTime:  updatedTime,
		Quarter:   "2",
		GameClock: "12:34",
	}}))
	got, err = repo.GetGame(gameID)
	require.NoError(t, err)
	assert.True(t, updatedTime.Equal(got.GameTime), "batch update should change game time")
	assert.Equal(t, "2", got.Quarter)
	assert.Equal(t, "12:34", got.GameClock)
	require.NoError(t, repo.UpdateGamesBatch(nil), "empty batch update should be a no-op")

	// Batch quarter score upsert updates an existing row and inserts a new one.
	require.NoError(t, repo.UpsertQuarterScores([]repository.GameQuarterScore{
		{GameID: gameID, TeamID: "NYJ", Quarter: "1", Score: 14},
		{GameID: gameID, TeamID: "BUF", Quarter: "1", Score: 3},
	}))
	var jetsScore, billsScore int
	require.NoError(t, db.GetContext(ctx, &jetsScore, `SELECT score FROM game_quarter_score WHERE game_id = $1 AND team_id = (SELECT id FROM team WHERE abbreviation = 'NYJ') AND quarter = '1'`, gameID))
	require.NoError(t, db.GetContext(ctx, &billsScore, `SELECT score FROM game_quarter_score WHERE game_id = $1 AND team_id = (SELECT id FROM team WHERE abbreviation = 'BUF') AND quarter = '1'`, gameID))
	assert.Equal(t, 14, jetsScore)
	assert.Equal(t, 3, billsScore)
	require.NoError(t, repo.UpsertQuarterScores(nil), "empty score upsert should be a no-op")

	// Joined read path used by the NFL facade.
	joined, err := repo.GetGamesWithTeamAbv(updatedTime.Add(-time.Hour), &updatedTime)
	require.NoError(t, err)
	var joinedGame *repository.Game
	for i := range joined {
		if joined[i].ID == gameID {
			joinedGame = &joined[i]
			break
		}
	}
	require.NotNil(t, joinedGame, "expected inserted game in team-join query")
	assert.Equal(t, "NYJ", joinedGame.AwayTeam)
	assert.Equal(t, "BUF", joinedGame.HomeTeam)
}
