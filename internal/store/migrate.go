package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
)

//go:embed migrations/*.sql
var migrations embed.FS

func migrationFiles() []string {
	names, _ := fs.Glob(migrations, "migrations/*.sql")

	return names
}

func latestVersion() int {
	return len(migrationFiles())
}

func migrate(ctx context.Context, conn *sql.DB) error {
	files := migrationFiles()

	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(files) {
		return fmt.Errorf("database schema version %d is newer than this engine supports (%d)", version, len(files))
	}
	if version == 0 {
		if _, err := conn.ExecContext(ctx, "PRAGMA auto_vacuum = INCREMENTAL"); err != nil {
			return err
		}
	}

	for i := version; i < len(files); i++ {
		if err := apply(ctx, conn, files[i], i+1); err != nil {
			return fmt.Errorf("apply %s: %w", files[i], err)
		}
	}

	return nil
}

func apply(ctx context.Context, conn *sql.DB, name string, version int) error {
	src, err := migrations.ReadFile(name)
	if err != nil {
		return err
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(src)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}

	return tx.Commit()
}
