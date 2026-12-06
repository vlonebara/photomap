//go:build integration

package db_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vlonebara/photomap/db"
)

func TestDeleteExpiredSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photomap.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	connection, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	store := db.NewStore(connection)

	schema, err := os.ReadFile("schema/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.ExecContext(t.Context(), string(schema)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.ExecContext(t.Context(), `
		INSERT INTO users (name, email, password_hash) VALUES ('User', 'user@example.test', 'hash');
		INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
		VALUES (zeroblob(32), 1, 1, 99), (randomblob(32), 1, 1, 100), (randomblob(32), 1, 1, 101);
	`); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteExpiredSessions(t.Context(), 100); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := connection.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("remaining sessions = %d, want only the unexpired session", count)
	}
	var expiresAt int64
	if err := connection.QueryRowContext(t.Context(), "SELECT expires_at FROM sessions").Scan(&expiresAt); err != nil {
		t.Fatal(err)
	}
	if expiresAt != 101 {
		t.Fatalf("remaining session expires_at = %d, want 101", expiresAt)
	}
}
