package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"path"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// migrations holds the SQL migrations, named NNNNN_name.sql, and baseline.sql,
// which goose skips because it has no version.
//
//go:embed migrations
var migrations embed.FS

// baseline is migration 1: the schema production had before there were
// migrations. A database that already has it, like production, records the
// migration as applied without running it.
var baseline = goose.NewGoMigration(1, &goose.GoFunc{RunTx: applyBaseline}, nil)

func applyBaseline(ctx context.Context, tx *sql.Tx) error {
	var exists bool

	err := tx.QueryRowContext(ctx, `SELECT to_regclass('public.movie') IS NOT NULL`).Scan(&exists)

	if err != nil {
		return err
	}

	if exists {
		return nil
	}

	schema, err := migrations.ReadFile("migrations/baseline.sql")

	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, string(schema)); err != nil {
		return err
	}

	// The dump sets an empty search_path and other settings for the session.
	// Reset them, so goose can record the version and the pooled connection
	// works as before.
	_, err = tx.ExecContext(ctx, `RESET ALL`)

	return err
}

// Migrate applies the migrations db is missing. A Postgres advisory lock
// keeps two machines starting at once from running them both. It returns
// the names of the migrations it applied.
func Migrate(ctx context.Context, db *sql.DB) ([]string, error) {
	provider, err := newProvider(db)

	if err != nil {
		return nil, err
	}

	results, err := provider.Up(ctx)

	if err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	applied := make([]string, 0, len(results))

	for _, result := range results {
		slog.Info("Applied migration", "version", result.Source.Version, "duration", result.Duration)

		// The baseline is a Go migration, with no file
		name := "baseline"

		if result.Source.Path != "" {
			name = path.Base(result.Source.Path)
		}

		applied = append(applied, name)
	}

	return applied, nil
}

// newProvider reads the migrations, with the baseline, and locks the
// database while it applies them.
func newProvider(db *sql.DB) (*goose.Provider, error) {
	dir, err := fs.Sub(migrations, "migrations")

	if err != nil {
		return nil, err
	}

	locker, err := lock.NewPostgresSessionLocker()

	if err != nil {
		return nil, err
	}

	return goose.NewProvider(
		goose.DialectPostgres,
		db,
		dir,
		goose.WithGoMigrations(baseline),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSessionLocker(locker),
	)
}
