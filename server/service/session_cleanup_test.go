//go:build integration

package service_test

import (
	"testing"
	"time"

	"github.com/vlonebara/photomap/db"
)

func TestSessionCleanupSerializesWithWrites(t *testing.T) {
	auth, store, input := administratorFixture(t)
	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.ExecContext(t.Context(), `INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
		SELECT zeroblob(32), id, 1, 2 FROM users LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	err := store.WithTx(t.Context(), func(q *db.Queries) error {
		if _, err := q.GetUserByEmail(t.Context(), input.Email); err != nil {
			return err
		}
		started := make(chan struct{})
		go func() {
			close(started)
			done <- auth.CleanupExpiredSessions(t.Context())
		}()
		<-started
		select {
		case err := <-done:
			t.Errorf("cleanup bypassed active write transaction: %v", err)
			done <- err
		case <-time.After(100 * time.Millisecond):
		}
		return q.DeleteExpiredSessions(t.Context(), 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expired sessions remaining = %d", count)
	}
}
