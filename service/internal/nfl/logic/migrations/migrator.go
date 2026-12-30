// Package migrations exposes the embedded NFL database migrations to binaries
// outside the internal NFL logic subtree. The implementation lives beside the
// SQL files so it can embed them directly.
package migrations

import (
	"context"

	"github.com/jmoiron/sqlx"
	dbmigrations "github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/migrations"
)

// Run applies all pending embedded up migrations to db.
func Run(ctx context.Context, db *sqlx.DB) error {
	return dbmigrations.Run(ctx, db)
}

// MustRun applies all pending embedded up migrations and panics on error.
func MustRun(ctx context.Context, db *sqlx.DB) {
	dbmigrations.MustRun(ctx, db)
}

// Versions returns the embedded up-migration versions in order.
func Versions() ([]string, error) {
	return dbmigrations.Versions()
}
