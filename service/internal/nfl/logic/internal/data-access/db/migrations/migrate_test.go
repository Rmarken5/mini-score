package migrations

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadMigrationsEmbedded(t *testing.T) {
	migs, err := embeddedMigrations()
	require.NoError(t, err)
	require.Len(t, migs, 6)

	wantVersions := []string{"000001_first", "000002_second", "000003_third", "000004_indexes", "000005_unique_team_abbreviation", "000006_mlb_tables"}
	gotVersions := make([]string, len(migs))
	for i, m := range migs {
		gotVersions[i] = m.Version
		assert.Equal(t, m.Version+".up.sql", m.File)
		assert.NotContains(t, m.File, ".down.sql")
		assert.NotEmpty(t, strings.TrimSpace(m.SQL))
	}
	assert.Equal(t, wantVersions, gotVersions)

	versions, err := Versions()
	require.NoError(t, err)
	assert.Equal(t, wantVersions, versions)

	assert.Contains(t, migs[3].SQL, "CREATE INDEX IF NOT EXISTS idx_game_game_time")
	assert.Contains(t, migs[4].SQL, "CREATE UNIQUE INDEX IF NOT EXISTS idx_team_abbreviation_unique")
	assert.Contains(t, migs[5].SQL, "CREATE TABLE IF NOT EXISTS mlb_game")
	assert.Contains(t, migs[5].SQL, "CREATE TABLE IF NOT EXISTS mlb_inning_score")
}

func TestLoadMigrationsSortsAndExcludesDown(t *testing.T) {
	fsys := fstest.MapFS{
		"000003_third.up.sql":  {Data: []byte("-- third")},
		"000001_first.up.sql":  {Data: []byte("-- first")},
		"000002_second.up.sql": {Data: []byte("-- second")},
		"000002_second.down.sql": {
			Data: []byte("DROP TABLE game;"),
		},
		"README.md": {Data: []byte("not a migration")},
		"subdir":    {Mode: 0o755},
	}

	migs, err := loadMigrations(fsys)
	require.NoError(t, err)
	require.Len(t, migs, 3)

	assert.Equal(t, "000001_first", migs[0].Version)
	assert.Equal(t, "-- first", migs[0].SQL)
	assert.Equal(t, "000002_second", migs[1].Version)
	assert.Equal(t, "-- second", migs[1].SQL)
	assert.Equal(t, "000003_third", migs[2].Version)
	assert.Equal(t, "-- third", migs[2].SQL)
}

func newMockDB(t *testing.T) (*sqlx.DB, sqlmock.Sqlmock) {
	t.Helper()
	mockDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(func() { _ = mockDB.Close() })
	return sqlx.NewDb(mockDB, "postgres"), mock
}

func expectLockAndTable(mock sqlmock.Sqlmock) {
	mock.ExpectExec(advisoryLockSQL).
		WithArgs(int64(advisoryLockKey)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(createMigrationsTableSQL).
		WillReturnResult(sqlmock.NewResult(0, 0))
}

func expectUnlock(mock sqlmock.Sqlmock) {
	mock.ExpectExec(advisoryUnlockSQL).
		WithArgs(int64(advisoryLockKey)).
		WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestRunSkipsAlreadyAppliedMigrations(t *testing.T) {
	db, mock := newMockDB(t)
	migs, err := embeddedMigrations()
	require.NoError(t, err)

	expectLockAndTable(mock)
	rows := sqlmock.NewRows([]string{"version"})
	for _, m := range migs {
		rows.AddRow(m.Version)
	}
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(rows)
	expectUnlock(mock)

	require.NoError(t, Run(context.Background(), db))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunAppliesOnlyPendingMigrations(t *testing.T) {
	db, mock := newMockDB(t)
	migs, err := embeddedMigrations()
	require.NoError(t, err)
	require.Greater(t, len(migs), 1)

	expectLockAndTable(mock)
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(
		sqlmock.NewRows([]string{"version"}).AddRow(migs[0].Version),
	)

	for _, m := range migs[1:] {
		mock.ExpectBegin()
		mock.ExpectExec(m.SQL).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(recordMigrationSQL).
			WithArgs(m.Version).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
	}
	expectUnlock(mock)

	require.NoError(t, Run(context.Background(), db))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunRollsBackFailedMigrationAndUnlocks(t *testing.T) {
	db, mock := newMockDB(t)
	migs, err := embeddedMigrations()
	require.NoError(t, err)
	require.Greater(t, len(migs), 1)

	expectLockAndTable(mock)
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(
		sqlmock.NewRows([]string{"version"}).AddRow(migs[0].Version),
	)

	// First pending migration fails.
	mock.ExpectBegin()
	mock.ExpectExec(migs[1].SQL).WillReturnError(errors.New("syntax error"))
	mock.ExpectRollback()
	expectUnlock(mock)

	err = Run(context.Background(), db)
	require.Error(t, err)
	assert.Contains(t, err.Error(), migs[1].Version)
	assert.Contains(t, err.Error(), "syntax error")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunReturnsUnlockError(t *testing.T) {
	db, mock := newMockDB(t)
	migs, err := embeddedMigrations()
	require.NoError(t, err)

	expectLockAndTable(mock)
	rows := sqlmock.NewRows([]string{"version"})
	for _, m := range migs {
		rows.AddRow(m.Version)
	}
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(rows)
	mock.ExpectExec(advisoryUnlockSQL).
		WithArgs(int64(advisoryLockKey)).
		WillReturnError(errors.New("connection gone"))

	err = Run(context.Background(), db)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "release advisory lock")
	assert.Contains(t, err.Error(), "connection gone")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunNilDB(t *testing.T) {
	err := Run(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nil database")
}

func TestRunBaselinesLegacyGolangMigrateVersion(t *testing.T) {
	db, mock := newMockDB(t)
	migs, err := embeddedMigrations()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(migs), 5)

	expectLockAndTable(mock)
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(sqlmock.NewRows([]string{"version"}))
	mock.ExpectQuery(detectLegacyTableSQL).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(selectLegacyVersionSQL).WillReturnRows(sqlmock.NewRows([]string{"version", "dirty"}).AddRow(int64(3), false))

	for _, m := range migs[:3] {
		mock.ExpectExec(recordMigrationIfNewSQL).
			WithArgs(m.Version).
			WillReturnResult(sqlmock.NewResult(0, 1))
	}
	for _, m := range migs[3:] {
		mock.ExpectBegin()
		mock.ExpectExec(m.SQL).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(recordMigrationSQL).
			WithArgs(m.Version).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
	}
	expectUnlock(mock)

	require.NoError(t, Run(context.Background(), db))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunRejectsDirtyLegacySchemaMigrations(t *testing.T) {
	db, mock := newMockDB(t)

	expectLockAndTable(mock)
	mock.ExpectQuery(selectAppliedSQL).WillReturnRows(sqlmock.NewRows([]string{"version"}))
	mock.ExpectQuery(detectLegacyTableSQL).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(selectLegacyVersionSQL).WillReturnRows(sqlmock.NewRows([]string{"version", "dirty"}).AddRow(int64(3), true))
	expectUnlock(mock)

	err := Run(context.Background(), db)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dirty")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestMigrationNumber(t *testing.T) {
	n, err := migrationNumber("000005_unique_team_abbreviation")
	require.NoError(t, err)
	assert.Equal(t, 5, n)

	_, err = migrationNumber("bad")
	require.Error(t, err)
}
