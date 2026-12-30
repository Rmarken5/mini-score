package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMockDB(t *testing.T) (*sqlx.DB, sqlmock.Sqlmock) {
	t.Helper()
	mockDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = mockDB.Close() })
	return sqlx.NewDb(mockDB, "postgres"), mock
}

func TestListGames(t *testing.T) {
	db, mock := newMockDB(t)
	start := time.Date(2024, time.July, 4, 4, 0, 0, 0, time.UTC)
	end := time.Date(2024, time.July, 5, 4, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)

	rows := sqlmock.NewRows([]string{
		"id", "game_time", "status_code", "detailed_state", "away_team", "home_team",
		"away_score", "home_score", "away_hits", "home_hits", "away_errors", "home_errors",
		"current_inning", "current_inning_ordinal", "inning_half",
	}).AddRow("744834", gameTime, "F", "Final", "NYM", "WSH", 0, 1, 5, 7, 0, 1, 9, "9th", "Top")
	mock.ExpectQuery("SELECT id, game_time, status_code").WithArgs(start, end).WillReturnRows(rows)

	games, err := New(db).ListGames(context.Background(), start, end)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, "744834", games[0].ID)
	assert.True(t, gameTime.Equal(games[0].GameTime))
	assert.Equal(t, "Final", games[0].DetailedState)
	assert.Equal(t, "NYM", games[0].AwayTeam)
	assert.Equal(t, 1, games[0].HomeScore)
	assert.Equal(t, "Top", games[0].InningHalf)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListGames_Error(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery("SELECT id, game_time, status_code").WillReturnError(errors.New("boom"))

	_, err := New(db).ListGames(context.Background(), time.Now(), time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "listing mlb games")
}

func TestListInnings(t *testing.T) {
	db, mock := newMockDB(t)
	start := time.Now().Add(-time.Hour)
	end := time.Now()
	rows := sqlmock.NewRows([]string{"game_id", "half", "inning", "runs"}).
		AddRow("744834", "away", 1, 0).
		AddRow("744834", "home", 1, 1)
	mock.ExpectQuery("SELECT i.game_id, i.half, i.inning, i.runs").WithArgs(start, end).WillReturnRows(rows)

	innings, err := New(db).ListInnings(context.Background(), start, end)
	require.NoError(t, err)
	require.Len(t, innings, 2)
	assert.Equal(t, InningScore{GameID: "744834", Half: "away", Inning: 1, Runs: 0}, innings[0])
	assert.Equal(t, InningScore{GameID: "744834", Half: "home", Inning: 1, Runs: 1}, innings[1])
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertGames(t *testing.T) {
	db, mock := newMockDB(t)
	gameTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)
	game := Game{
		ID: "744834", GameTime: gameTime, StatusCode: "I", DetailedState: "In Progress",
		AwayTeam: "NYM", HomeTeam: "WSH", AwayScore: 2, HomeScore: 3,
		AwayHits: 5, HomeHits: 7, AwayErrors: 0, HomeErrors: 1,
		CurrentInning: 3, CurrentInningOrdinal: "3rd", InningHalf: "Bottom",
	}
	innings := []InningScore{
		{GameID: "744834", Half: "away", Inning: 1, Runs: 1},
		{GameID: "744834", Half: "home", Inning: 1, Runs: 1},
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO mlb_game").WithArgs(
		game.ID, game.GameTime, game.StatusCode, game.DetailedState, game.AwayTeam, game.HomeTeam,
		game.AwayScore, game.HomeScore, game.AwayHits, game.HomeHits, game.AwayErrors, game.HomeErrors,
		game.CurrentInning, game.CurrentInningOrdinal, game.InningHalf,
	).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM mlb_inning_score WHERE game_id IN").WithArgs("744834").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("INSERT INTO mlb_inning_score").WithArgs(
		"744834", "away", 1, 1,
		"744834", "home", 1, 1,
	).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	require.NoError(t, New(db).UpsertGames(context.Background(), []Game{game}, innings))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertGames_NoGamesIsNoOp(t *testing.T) {
	db, mock := newMockDB(t)
	require.NoError(t, New(db).UpsertGames(context.Background(), nil, nil))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertGames_ClearsOldInningsWhenNewListEmpty(t *testing.T) {
	db, mock := newMockDB(t)
	game := Game{ID: "1", GameTime: time.Now(), AwayTeam: "AAA", HomeTeam: "BBB"}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO mlb_game").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM mlb_inning_score WHERE game_id IN").WithArgs("1").WillReturnResult(sqlmock.NewResult(0, 9))
	mock.ExpectCommit()

	require.NoError(t, New(db).UpsertGames(context.Background(), []Game{game}, nil))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpsertGames_RollsBackOnErrors(t *testing.T) {
	t.Run("game upsert error", func(t *testing.T) {
		db, mock := newMockDB(t)
		game := Game{ID: "1", GameTime: time.Now(), AwayTeam: "AAA", HomeTeam: "BBB"}
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO mlb_game").WillReturnError(errors.New("conflict"))
		mock.ExpectRollback()

		err := New(db).UpsertGames(context.Background(), []Game{game}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "upserting mlb games")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("inning insert error", func(t *testing.T) {
		db, mock := newMockDB(t)
		game := Game{ID: "1", GameTime: time.Now(), AwayTeam: "AAA", HomeTeam: "BBB"}
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO mlb_game").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("DELETE FROM mlb_inning_score WHERE game_id IN").WithArgs("1").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO mlb_inning_score").WillReturnError(errors.New("insert failed"))
		mock.ExpectRollback()

		err := New(db).UpsertGames(context.Background(), []Game{game}, []InningScore{{GameID: "1", Half: "away", Inning: 1, Runs: 2}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inserting mlb inning scores")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestBuildSQL_UniquePlaceholdersPerRow(t *testing.T) {
	placeholderRE := regexp.MustCompile(`\$(\d+)`)

	t.Run("games", func(t *testing.T) {
		games := []Game{
			{ID: "1", GameTime: time.Now(), AwayTeam: "AAA", HomeTeam: "BBB"},
			{ID: "2", GameTime: time.Now(), AwayTeam: "CCC", HomeTeam: "DDD"},
		}
		query, args := buildGameUpsert(games)
		assert.Len(t, args, len(games)*gameInsertColumns)
		seen := map[string]struct{}{}
		for _, match := range placeholderRE.FindAllStringSubmatch(query, -1) {
			seen[match[1]] = struct{}{}
		}
		assert.Len(t, seen, len(args), "every parameter must use a unique placeholder")
		assert.Contains(t, seen, "1")
		assert.Contains(t, seen, "30")
	})

	t.Run("innings", func(t *testing.T) {
		innings := []InningScore{
			{GameID: "1", Half: "away", Inning: 1, Runs: 2},
			{GameID: "1", Half: "home", Inning: 1, Runs: 3},
		}
		query, args := buildInningInsert(innings)
		assert.Len(t, args, len(innings)*4)
		seen := map[string]struct{}{}
		for _, match := range placeholderRE.FindAllStringSubmatch(query, -1) {
			seen[match[1]] = struct{}{}
		}
		assert.Len(t, seen, len(args))
		assert.Contains(t, seen, "8")
	})
}
