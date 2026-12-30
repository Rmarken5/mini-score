package repository

import (
	"database/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"regexp"
	"testing"
	"time"
)

func TestGameDAOImpl_InsertGame(t *testing.T) {
	var (
		inputGame = Game{
			ID:        "1",
			GameTime:  time.Now(),
			Quarter:   "1",
			GameClock: "15:00",
			AwayTeam:  "PIT",
			HomeTeam:  "CIN",
		}
	)
	testCases := map[string]struct {
		input  Game
		mockDB func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		err    error
	}{
		"should return nil error when successful": {
			input: inputGame,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta("insert into game (id, game_time, quarter, game_clock, away_team, home_team) values ($1, $2, $3, $4, $5, $6);")).WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		"should return error when unsuccessful": {
			input: inputGame,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta("insert into game (id, game_time, quarter, game_clock, away_team, home_team) values ($1, $2, $3, $4, $5, $6);")).WillReturnError(sql.ErrConnDone)
			},
			err: ErrInsertGame,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			// Call the function
			err = dao.InsertGame(tc.input)

			// Assert the results
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestGameDAOImpl_GetGames(t *testing.T) {
	endTime := time.Now()
	testCases := map[string]struct {
		start         time.Time
		end           *time.Time
		mockDB        func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		expectedCount int
		expectedErr   error
	}{
		"should get games between times": {
			start: time.Now(),
			end:   &endTime,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				rows := sqlMock.NewRows([]string{"id", "game_time", "quarter", "game_clock", "away_team", "home_team", "created_at", "updated_at", "deleted_at"})
				rows.AddRow(1, time.Now(), "1", "15:00", uuid.New(), uuid.New(), time.Now(), time.Now(), nil)
				rows.AddRow(1, time.Now(), "1", "15:00", uuid.New(), uuid.New(), time.Now(), time.Now(), nil)
				sqlMock.ExpectQuery(regexp.QuoteMeta("select id, game_time, quarter, game_clock, away_team, home_team, created_at, updated_at, deleted_at from game where deleted_at is null and game_time >= $1 and game_time <= $2")).WillReturnRows(rows)
			},
			expectedCount: 2,
			expectedErr:   nil,
		},
		"should get games after start": {
			start: time.Now(),
			end:   nil,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				rows := sqlMock.NewRows([]string{"id", "game_time", "quarter", "game_clock", "away_team", "home_team", "created_at", "updated_at", "deleted_at"})
				rows.AddRow(1, time.Now(), "1", "15:00", uuid.New(), uuid.New(), time.Now(), time.Now(), nil)
				rows.AddRow(1, time.Now(), "1", "15:00", uuid.New(), uuid.New(), time.Now(), time.Now(), nil)
				sqlMock.ExpectQuery(regexp.QuoteMeta(getGamesStmt)).WillReturnRows(rows)
			},
			expectedCount: 2,
			expectedErr:   nil,
		},
		"should return err no games when no games": {
			start: time.Now(),
			end:   &endTime,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectQuery(regexp.QuoteMeta("select id, game_time, quarter, game_clock, away_team, home_team, created_at, updated_at, deleted_at from game where deleted_at is null and game_time >= $1 and game_time <= $2")).WillReturnError(sql.ErrNoRows)
			},
			expectedCount: 0,
			expectedErr:   ErrNoGames,
		},
		"generic error": {
			start: time.Now(),
			end:   &endTime,
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectQuery(regexp.QuoteMeta("select id, game_time, quarter, game_clock, away_team, home_team, created_at, updated_at, deleted_at from game where deleted_at is null and game_time >= $1 and game_time <= $2")).WillReturnError(sql.ErrConnDone)
			},
			expectedCount: 0,
			expectedErr:   ErrSqlError,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			// Call the function
			games, err := dao.GetGames(tc.start, tc.end)

			// Assert the results
			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Len(t, games, tc.expectedCount)
		})
	}
}

func TestGameDAOImpl_GetGame(t *testing.T) {
	var (
		haveHomeTeam = uuid.New()
		haveAwayTeam = uuid.New()
		haveId       = "1"
		haveGameTime = time.Now()
	)
	testCases := map[string]struct {
		mockDB       func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		expectedGame Game
		expectedErr  error
	}{
		"should get game for id": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				rows := sqlMock.NewRows([]string{"id", "game_time", "quarter", "game_clock", "away_team", "home_team", "created_at", "updated_at", "deleted_at"})
				rows.AddRow(haveId, haveGameTime, "1", "15:00", haveAwayTeam, haveHomeTeam, haveGameTime, haveGameTime, nil)
				sqlMock.ExpectQuery(regexp.QuoteMeta(getGameStmt)).WillReturnRows(rows)
			},
			expectedGame: Game{
				ID:        haveId,
				GameTime:  haveGameTime,
				Quarter:   "1",
				GameClock: "15:00",
				AwayTeam:  haveAwayTeam.String(),
				HomeTeam:  haveHomeTeam.String(),
				CreatedAt: haveGameTime,
				UpdatedAt: haveGameTime,
				DeletedAt: nil,
			},
			expectedErr: nil,
		},
		"should return err no game when no game": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectQuery(regexp.QuoteMeta(getGameStmt)).WillReturnError(sql.ErrNoRows)
			},
			expectedGame: Game{},
			expectedErr:  ErrNoGame,
		},
		"generic error": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectQuery(regexp.QuoteMeta(getGameStmt)).WillReturnError(sql.ErrConnDone)
			},
			expectedGame: Game{},
			expectedErr:  ErrSqlError,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			// Call the function
			game, err := dao.GetGame("1")

			// Assert the results
			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, tc.expectedGame, game)
		})
	}
}

func TestGameDAOImpl_UpdateQuarterGameClock(t *testing.T) {

	testCases := map[string]struct {
		mockDB func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		err    error
	}{
		"should return nil error when successful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta(updateQuarterGameClock)).WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		"should return error when unsuccessful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta(updateQuarterGameClock)).WillReturnError(sql.ErrConnDone)
			},
			err: ErrUpdateGameClock,
		},
		"should return no game error when no rows affected": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta(updateQuarterGameClock)).WillReturnResult(sqlmock.NewResult(0, 0))
			},
			err: ErrNoGame,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			// Call the function
			err = dao.UpdateQuarterGameClock("1", "1", uuid.NewString())

			// Assert the results
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestGameDAOImpl_UpdateGameClockAndTimeMissingGame(t *testing.T) {
	testCases := map[string]struct {
		stmt string
		call func(dao *GameDAOImpl) error
		err  error
	}{
		"update game clock": {
			stmt: updateGameClock,
			call: func(dao *GameDAOImpl) error { return dao.UpdateGameClock("missing", "12:00") },
			err:  ErrNoGame,
		},
		"update game time": {
			stmt: updateGameTimeStmt,
			call: func(dao *GameDAOImpl) error { return dao.UpdateGameTime("missing", time.Now()) },
			err:  ErrNoGame,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)
			defer func() { _ = db.Close() }()

			mock.ExpectExec(regexp.QuoteMeta(tc.stmt)).WillReturnResult(sqlmock.NewResult(0, 0))
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}

			err = tc.call(dao)
			assert.ErrorIs(t, err, tc.err)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGameDAOImpl_GetGameTeamQuarterScore(t *testing.T) {
	var (
		haveId = "1"
	)
	testCases := map[string]struct {
		mockDB        func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		expectedGames []GameTeamQuarterScore
		expectedErr   error
	}{
		"should get games for dates": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				rows := sqlMock.NewRows([]string{"id", "abbreviation", "quarter", "score"})
				rows.AddRow(haveId, "PIT", "1", "0")
				rows.AddRow(haveId, "PIT", "2", "7")
				rows.AddRow(haveId, "PIT", "3", "3")
				rows.AddRow(haveId, "PIT", "4", "10")
				rows.AddRow(haveId, "HOU", "1", "7")
				rows.AddRow(haveId, "HOU", "2", "3")
				rows.AddRow(haveId, "HOU", "3", "7")
				rows.AddRow(haveId, "HOU", "4", "0")
				stmt := getGameTeamQuarterScoreStmt + " and g.game_time <= $2" + getGameTeamQuarterScoreOrderBy
				sqlMock.ExpectQuery(regexp.QuoteMeta(stmt)).WillReturnRows(rows)
			},
			expectedGames: []GameTeamQuarterScore{
				{
					GameID:           haveId,
					TeamAbbreviation: "PIT",
					Quarter:          "1",
					Score:            "0",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "PIT",
					Quarter:          "2",
					Score:            "7",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "PIT",
					Quarter:          "3",
					Score:            "3",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "PIT",
					Quarter:          "4",
					Score:            "10",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "HOU",
					Quarter:          "1",
					Score:            "7",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "HOU",
					Quarter:          "2",
					Score:            "3",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "HOU",
					Quarter:          "3",
					Score:            "7",
				},
				{
					GameID:           haveId,
					TeamAbbreviation: "HOU",
					Quarter:          "4",
					Score:            "0",
				},
			},
			expectedErr: nil,
		},
		"should return err no games when no game": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				stmt := getGameTeamQuarterScoreStmt + " and g.game_time <= $2" + getGameTeamQuarterScoreOrderBy
				sqlMock.ExpectQuery(regexp.QuoteMeta(stmt)).WillReturnError(sql.ErrNoRows)
			},
			expectedGames: []GameTeamQuarterScore(nil),
			expectedErr:   ErrNoGames,
		},
		"generic error": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				stmt := getGameTeamQuarterScoreStmt + " and g.game_time <= $2" + getGameTeamQuarterScoreOrderBy
				sqlMock.ExpectQuery(regexp.QuoteMeta(stmt)).WillReturnError(sql.ErrConnDone)
			},
			expectedGames: []GameTeamQuarterScore(nil),
			expectedErr:   ErrSqlError,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			end := time.Now()
			// Call the function
			games, err := dao.GetGameTeamQuarterScore(time.Now(), &end)

			// Assert the results
			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, tc.expectedGames, games)
		})
	}

}

func TestGameDAOImpl_InsertGameWithQuarterScores(t *testing.T) {
	inputGame := Game{
		ID:        "1",
		GameTime:  time.Now(),
		Quarter:   "",
		GameClock: "",
		AwayTeam:  uuid.NewString(),
		HomeTeam:  uuid.NewString(),
	}
	quarterScores := []GameQuarterScore{
		{GameID: "1", TeamID: "PIT", Quarter: "1", Score: 0},
		{GameID: "1", TeamID: "PIT", Quarter: "2", Score: 0},
	}
	const gameInsert = "insert into game (id, game_time, quarter, game_clock, away_team, home_team) values ($1, $2, $3, $4, $5, $6);"
	const scoreInsert = "insert into game_quarter_score (game_id, team_id, quarter, score, created_at, updated_at, deleted_at) values ($1, (select id from team where abbreviation = $2), $3, $4, $5, $6, $7);"

	testCases := map[string]struct {
		mockDB func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		err    error
	}{
		"should commit game and quarter scores": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectBegin()
				sqlMock.ExpectExec(regexp.QuoteMeta(gameInsert)).WillReturnResult(sqlmock.NewResult(1, 1))
				sqlMock.ExpectExec(regexp.QuoteMeta(scoreInsert)).WillReturnResult(sqlmock.NewResult(1, 1))
				sqlMock.ExpectExec(regexp.QuoteMeta(scoreInsert)).WillReturnResult(sqlmock.NewResult(1, 1))
				sqlMock.ExpectCommit()
			},
		},
		"should rollback when game insert fails": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectBegin()
				sqlMock.ExpectExec(regexp.QuoteMeta(gameInsert)).WillReturnError(sql.ErrConnDone)
				sqlMock.ExpectRollback()
			},
			err: ErrInsertGame,
		},
		"should rollback when quarter score insert fails": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectBegin()
				sqlMock.ExpectExec(regexp.QuoteMeta(gameInsert)).WillReturnResult(sqlmock.NewResult(1, 1))
				sqlMock.ExpectExec(regexp.QuoteMeta(scoreInsert)).WillReturnResult(sqlmock.NewResult(1, 1))
				sqlMock.ExpectExec(regexp.QuoteMeta(scoreInsert)).WillReturnError(sql.ErrConnDone)
				sqlMock.ExpectRollback()
			},
			err: ErrInsertQuarterScore,
		},
		"should fail when transaction cannot start": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectBegin().WillReturnError(sql.ErrConnDone)
			},
			err: ErrInsertGame,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)
			defer func() { _ = db.Close() }()

			tc.mockDB(db, mock)
			dao := &GameDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}

			err = dao.InsertGameWithQuarterScores(inputGame, quarterScores)
			assert.ErrorIs(t, err, tc.err)
			if tc.err != nil {
				assert.ErrorIs(t, err, sql.ErrConnDone)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGameDAOImpl_ErrorCauseIsPreserved(t *testing.T) {
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery(regexp.QuoteMeta(getGameStmt)).WillReturnError(sql.ErrConnDone)
	dao := &GameDAOImpl{
		logger: zerolog.Nop(),
		db:     sqlx.NewDb(db, "postgres"),
	}
	_, err = dao.GetGame("1")
	assert.ErrorIs(t, err, ErrSqlError)
	assert.ErrorIs(t, err, sql.ErrConnDone)
}

func TestGameDAOImpl_UpdateGamesBatch(t *testing.T) {
	now := time.Date(2026, 1, 1, 1, 15, 0, 0, time.UTC)
	games := []Game{
		{ID: "1", GameTime: now, Quarter: "2", GameClock: "10:00"},
		{ID: "2", GameTime: now.Add(time.Hour), Quarter: "F", GameClock: "Final"},
	}
	expectedSQL := "UPDATE game AS g SET game_time = v.game_time, quarter = v.quarter, game_clock = v.game_clock FROM (VALUES ($1::text, $2::timestamptz, $3::text, $4::text), ($5::text, $6::timestamptz, $7::text, $8::text)) AS v(id, game_time, quarter, game_clock) WHERE g.id = v.id AND g.deleted_at IS NULL"

	t.Run("successful batch update", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectExec(regexp.QuoteMeta(expectedSQL)).
			WithArgs("1", now, "2", "10:00", "2", now.Add(time.Hour), "F", "Final").
			WillReturnResult(sqlmock.NewResult(0, 2))
		dao := &GameDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		require.NoError(t, dao.UpdateGamesBatch(games))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns wrapped error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectExec(regexp.QuoteMeta(expectedSQL)).WillReturnError(sql.ErrConnDone)
		dao := &GameDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		err = dao.UpdateGamesBatch(games)
		assert.ErrorIs(t, err, ErrUpdateGames)
		assert.ErrorIs(t, err, sql.ErrConnDone)
	})

	t.Run("empty is a no-op", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		dao := &GameDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		require.NoError(t, dao.UpdateGamesBatch(nil))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
