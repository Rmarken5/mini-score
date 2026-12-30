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

func TestGameQuarterScoreDAOImpl_InsertQuarterScore(t *testing.T) {

	testCases := map[string]struct {
		mockDB func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		err    error
	}{
		"should return nil error when successful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta("insert into game_quarter_score (game_id, team_id, quarter, score, created_at, updated_at, deleted_at) values ($1, (select id from team where abbreviation = $2), $3, $4, $5, $6, $7);")).WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		"should return error when unsuccessful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta("insert into game_quarter_score (game_id, team_id, quarter, score, created_at, updated_at, deleted_at) values ($1, (select id from team where abbreviation = $2), $3, $4, $5, $6, $7);")).WillReturnError(sql.ErrConnDone)
			},
			err: ErrInsertQuarterScore,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dbx := sqlx.NewDb(db, "postgres")
			dao := &GameQuarterScoreDAOImpl{
				logger: zerolog.Nop(),
				db:     dbx,
			}

			// Call the function
			err = dao.InsertQuarterScore(GameQuarterScore{
				GameID:    "0",
				TeamID:    uuid.NewString(),
				Quarter:   "1",
				Score:     0,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
				DeletedAt: nil,
			})

			// Assert the results
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestGameQuarterScoreDAOImpl_UpdateQuarterScore(t *testing.T) {

	testCases := map[string]struct {
		mockDB func(db *sql.DB, sqlMock sqlmock.Sqlmock)
		err    error
	}{
		"should return nil error when successful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta(updateScoreStmt)).WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		"should return error when unsuccessful": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(updateScoreStmt).WillReturnError(sql.ErrConnDone)
			},
			err: ErrUpdateQuarterScore,
		},
		"should return no quarter score error when no rows affected": {
			mockDB: func(db *sql.DB, sqlMock sqlmock.Sqlmock) {
				sqlMock.ExpectExec(regexp.QuoteMeta(updateScoreStmt)).WillReturnResult(sqlmock.NewResult(0, 0))
			},
			err: ErrNoQuarterScore,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// Mock the database query
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)

			tc.mockDB(db, mock)
			// Create a new TeamDAOImpl with the mocks database and logger
			dao := &GameQuarterScoreDAOImpl{
				logger: zerolog.Nop(),
				db:     sqlx.NewDb(db, "postgres"),
			}
			// Call the function
			err = dao.UpdateQuarterScore(21, uuid.NewString(), uuid.NewString(), "1")

			// Assert the results
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestGameQuarterScoreDAOImpl_UpsertQuarterScores(t *testing.T) {
	scores := []GameQuarterScore{
		{GameID: "g1", TeamID: "PIT", Quarter: "1", Score: 7},
		{GameID: "g1", TeamID: "SF", Quarter: "2", Score: 3},
	}
	expectedSQL := "INSERT INTO game_quarter_score (game_id, team_id, quarter, score) VALUES ($1, (SELECT id FROM team WHERE abbreviation = $2), $3, $4), ($5, (SELECT id FROM team WHERE abbreviation = $6), $7, $8) ON CONFLICT (game_id, team_id, quarter) DO UPDATE SET score = EXCLUDED.score, updated_at = NOW() WHERE game_quarter_score.score IS DISTINCT FROM EXCLUDED.score"

	t.Run("successful upsert", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectExec(regexp.QuoteMeta(expectedSQL)).
			WithArgs("g1", "PIT", "1", 7, "g1", "SF", "2", 3).
			WillReturnResult(sqlmock.NewResult(0, 2))
		dao := &GameQuarterScoreDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		require.NoError(t, dao.UpsertQuarterScores(scores))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns wrapped error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		mock.ExpectExec(regexp.QuoteMeta(expectedSQL)).WillReturnError(sql.ErrConnDone)
		dao := &GameQuarterScoreDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		err = dao.UpsertQuarterScores(scores)
		assert.ErrorIs(t, err, ErrInsertQuarterScore)
		assert.ErrorIs(t, err, sql.ErrConnDone)
	})

	t.Run("empty is a no-op", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		dao := &GameQuarterScoreDAOImpl{logger: zerolog.Nop(), db: sqlx.NewDb(db, "postgres")}
		require.NoError(t, dao.UpsertQuarterScores(nil))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
