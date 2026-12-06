package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed schema/002_admin.sql
var adminMigration string

//go:embed schema/003_accounts.sql
var accountMigration string

// Migrate upgrades an existing v1 database before any requests are served.
func Migrate(ctx context.Context, database *sql.DB) (result error) {
	conn, err := database.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		// Restore connection settings even when startup is cancelled.
		if _, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON"); err != nil {
			result = fmt.Errorf("restore foreign keys: %w", err)
		}
	}()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	var version int
	if err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 1:
		if _, err = conn.ExecContext(ctx, adminMigration); err != nil {
			return fmt.Errorf("migrate v1 to v2: %w", err)
		}
	case 2:
	case 3:
	default:
		return fmt.Errorf("unsupported database version %d (expected 1 to 3)", version)
	}
	if version < 3 {
		if _, err = conn.ExecContext(ctx, accountMigration); err != nil {
			return fmt.Errorf("migrate accounts: %w", err)
		}
	}
	rows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	broken := rows.Next()
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if broken {
		return fmt.Errorf("migration foreign key check failed")
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}
