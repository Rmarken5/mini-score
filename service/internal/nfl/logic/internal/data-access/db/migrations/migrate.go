// Package migrations embeds the SQL migrations for the NFL database and
// provides a small, dependency-free runner that applies pending migrations in
// order while holding a PostgreSQL advisory lock.
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"
)

//go:embed *.sql
var embeddedFS embed.FS

const (
	// advisoryLockKey is a fixed application-specific key ("miniscor") used to
	// serialize migration runs across concurrent server/scheduler startups.
	advisoryLockKey int64 = 0x6d696e6973636f72

	createMigrationsTableSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`
	advisoryLockSQL    = `SELECT pg_advisory_lock($1)`
	advisoryUnlockSQL  = `SELECT pg_advisory_unlock($1)`
	selectAppliedSQL   = `SELECT version FROM schema_migrations`
	recordMigrationSQL = `INSERT INTO schema_migrations (version) VALUES ($1)`
)

// Migration describes a single embedded up migration.
type Migration struct {
	// Version is the migration file name without the ".up.sql" suffix, for
	// example "000001_first".
	Version string
	// File is the embedded file name, for example "000001_first.up.sql".
	File string
	// SQL is the raw migration contents.
	SQL string
}

// Run applies all pending embedded up migrations to db in lexicographic order.
//
// It acquires a PostgreSQL advisory lock on a dedicated connection so that
// concurrent callers (for example the API server and scheduler starting at the
// same time) cannot apply the same migration twice. Each migration is executed
// in its own transaction together with the schema_migrations row recording it.
// Already-applied versions are skipped. Failures are returned with context and
// never silently ignored.
func Run(ctx context.Context, db *sqlx.DB) (retErr error) {
	if db == nil {
		return errors.New("migrations: nil database handle")
	}

	migs, err := embeddedMigrations()
	if err != nil {
		return fmt.Errorf("migrations: load embedded migrations: %w", err)
	}

	conn, err := db.Connx(ctx)
	if err != nil {
		return fmt.Errorf("migrations: acquire connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, advisoryLockSQL, advisoryLockKey); err != nil {
		return fmt.Errorf("migrations: acquire advisory lock: %w", err)
	}
	defer func() {
		// Use a non-cancelled context so the lock is released even if the
		// caller's context was canceled mid-migration.
		if _, unlockErr := conn.ExecContext(context.WithoutCancel(ctx), advisoryUnlockSQL, advisoryLockKey); unlockErr != nil && retErr == nil {
			retErr = fmt.Errorf("migrations: release advisory lock: %w", unlockErr)
		}
	}()

	if _, err := conn.ExecContext(ctx, createMigrationsTableSQL); err != nil {
		return fmt.Errorf("migrations: create schema_migrations table: %w", err)
	}

	var applied []string
	if err := conn.SelectContext(ctx, &applied, selectAppliedSQL); err != nil {
		return fmt.Errorf("migrations: query applied migrations: %w", err)
	}
	appliedSet := make(map[string]struct{}, len(applied))
	for _, version := range applied {
		appliedSet[version] = struct{}{}
	}

	for _, m := range migs {
		if _, ok := appliedSet[m.Version]; ok {
			continue
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			return fmt.Errorf("migrations: apply %s (%s): %w", m.Version, m.File, err)
		}
		appliedSet[m.Version] = struct{}{}
	}

	return nil
}

// MustRun is like Run but panics if the migrations cannot be applied. It is
// intended for process startup paths where continuing without a migrated
// schema is not viable.
func MustRun(ctx context.Context, db *sqlx.DB) {
	if err := Run(ctx, db); err != nil {
		panic(err)
	}
}

// Versions returns the sorted versions of all embedded up migrations.
func Versions() ([]string, error) {
	migs, err := embeddedMigrations()
	if err != nil {
		return nil, err
	}
	versions := make([]string, len(migs))
	for i, m := range migs {
		versions[i] = m.Version
	}
	return versions, nil
}

func applyMigration(ctx context.Context, conn *sqlx.Conn, m Migration) (retErr error) {
	tx, err := conn.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if retErr != nil {
			_ = tx.Rollback()
		}
	}()

	// lib/pq executes multi-statement SQL via the simple query protocol when
	// no bind parameters are supplied, so the whole migration file can be sent
	// in one ExecContext call (including plpgsql $$ bodies).
	if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
		return fmt.Errorf("execute migration SQL: %w", err)
	}
	if _, err := tx.ExecContext(ctx, recordMigrationSQL, m.Version); err != nil {
		return fmt.Errorf("record migration version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func embeddedMigrations() ([]Migration, error) {
	return loadMigrations(embeddedFS)
}

// loadMigrations lists only *.up.sql files from fsys, sorted lexicographically
// by file name, and reads their contents. Down migrations and other files are
// ignored.
func loadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	migs := make([]Migration, 0, len(names))
	for _, name := range names {
		contents, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		migs = append(migs, Migration{
			Version: strings.TrimSuffix(name, ".up.sql"),
			File:    name,
			SQL:     string(contents),
		})
	}

	return migs, nil
}
