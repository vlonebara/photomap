//go:build integration

package service_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vlonebara/photomap/db"
	"github.com/vlonebara/photomap/service"
	"golang.org/x/crypto/bcrypt"
)

// preparing administrator checks without using the working database
func administratorFixture(t *testing.T) (*service.AuthService, *db.Store, service.AccountCredentials) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "photomap.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	connection, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })

	schema, err := os.ReadFile("../db/schema/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.ExecContext(t.Context(), string(schema)); err != nil {
		t.Fatal(err)
	}

	store := db.NewStore(connection)
	if err := db.Migrate(t.Context(), connection); err != nil {
		t.Fatal(err)
	}
	auth, err := service.NewAuthService(store, "private-test-signing-key-at-least-32-bytes")
	if err != nil {
		t.Fatal(err)
	}

	input := service.AccountCredentials{
		Name:     "Administrator",
		Email:    "admin@example.test",
		Password: "TestPassword123!",
	}
	return auth, store, input
}

func TestEnsureAdministratorCreatesAccount(t *testing.T) {
	t.Parallel()
	auth, store, input := administratorFixture(t)
	input.Name = " Administrator "
	input.Email = " ADMIN@example.test "
	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}

	user, err := store.GetUserByEmail(t.Context(), "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if user.Name != "Administrator" || user.Role != "admin" {
		t.Fatal("administrator name or role is incorrect")
	}
	if user.PasswordHash == input.Password {
		t.Fatal("password was stored without hashing")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		t.Fatal("stored password hash does not match the configured password")
	}

	if _, err := auth.Login(t.Context(), user.Email, input.Password); err != nil {
		t.Fatal(err)
	}
	photos, err := store.ListPublishedPhotos(t.Context())
	if err != nil || len(photos) != 0 {
		t.Fatal("administrator setup populated the public map")
	}
}

func TestEnsureAdministratorPreservesUnchangedSessions(t *testing.T) {
	t.Parallel()
	auth, store, input := administratorFixture(t)
	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	session, err := auth.Login(t.Context(), input.Email, input.Password)
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.GetAdministrator(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	after, err := store.GetAdministrator(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if before.ID != after.ID || before.PasswordHash != after.PasswordHash {
		t.Fatal("unchanged configuration replaced the administrator")
	}
	if _, err := auth.Authenticate(t.Context(), session.Token); err != nil {
		t.Fatal("unchanged configuration revoked an active session")
	}
}

func TestEnsureAdministratorUpdatesCredentials(t *testing.T) {
	t.Parallel()
	auth, _, input := administratorFixture(t)
	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	previous, err := auth.Login(t.Context(), input.Email, input.Password)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := auth.Register(t.Context(), "User", "user@example.test", "UserPassword123!")
	if err != nil {
		t.Fatal(err)
	}

	updated := service.AccountCredentials{
		Name:     "Updated administrator",
		Email:    "updated@example.test",
		Password: "ChangedPassword123!",
	}
	if err := auth.EnsureAdministrator(t.Context(), updated); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authenticate(t.Context(), previous.Token); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatal("previous administrator session remains active")
	}
	if _, err := auth.Login(t.Context(), input.Email, input.Password); !errors.Is(err, service.ErrCredentials) {
		t.Fatal("previous credentials still allow login")
	}
	if _, err := auth.Login(t.Context(), updated.Email, input.Password); !errors.Is(err, service.ErrCredentials) {
		t.Fatal("previous password still allows login")
	}
	current, err := auth.Login(t.Context(), updated.Email, updated.Password)
	if err != nil {
		t.Fatal(err)
	}
	if current.User.ID != previous.User.ID || current.User.Role != "admin" {
		t.Fatal("updating credentials changed the administrator identity")
	}
	if _, err := auth.Authenticate(t.Context(), ordinary.Token); err != nil {
		t.Fatal("updating administrator credentials revoked another user's session")
	}
}

func TestEnsureAdministratorRejectsExistingUserEmail(t *testing.T) {
	t.Parallel()
	auth, _, input := administratorFixture(t)
	ordinary, err := auth.Register(t.Context(), "User", input.Email, "UserPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.EnsureAdministrator(t.Context(), input); !errors.Is(err, service.ErrEmailExists) {
		t.Fatal("administrator setup accepted an email owned by another user")
	}
	user, err := auth.Authenticate(t.Context(), ordinary.Token)
	if err != nil || user.Role != "user" {
		t.Fatal("administrator setup changed another user's permissions")
	}
}

func TestEnsureAdministratorRollsBackSessionRevocationFailure(t *testing.T) {
	t.Parallel()
	auth, store, input := administratorFixture(t)
	if err := auth.EnsureAdministrator(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	session, err := auth.Login(t.Context(), input.Email, input.Password)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.DB.ExecContext(t.Context(), `
		CREATE TRIGGER fail_session_delete BEFORE DELETE ON sessions
		BEGIN SELECT RAISE(ABORT, 'injected session deletion failure'); END;
	`)
	if err != nil {
		t.Fatal(err)
	}
	updated := input
	updated.Password = "ChangedPassword123!"
	if err := auth.EnsureAdministrator(t.Context(), updated); err == nil {
		t.Fatal("administrator update succeeded despite failed session revocation")
	}
	if _, err := auth.Authenticate(t.Context(), session.Token); err != nil {
		t.Fatal("failed administrator update invalidated the previous session")
	}
	if _, err := auth.Login(t.Context(), input.Email, input.Password); err != nil {
		t.Fatal("failed administrator update replaced the password")
	}
}

func TestEnsureAdministratorRejectsInvalidConfiguration(t *testing.T) {
	t.Parallel()
	auth, store, input := administratorFixture(t)
	tests := []struct {
		name  string
		input service.AccountCredentials
	}{
		{name: "missing name", input: service.AccountCredentials{Email: input.Email, Password: input.Password}},
		{name: "invalid email", input: service.AccountCredentials{Name: input.Name, Email: "invalid", Password: input.Password}},
		{name: "missing password", input: service.AccountCredentials{Name: input.Name, Email: input.Email}},
		{name: "short password", input: service.AccountCredentials{Name: input.Name, Email: input.Email, Password: "short"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var invalid *service.ValidationError
			if err := auth.EnsureAdministrator(t.Context(), test.input); !errors.As(err, &invalid) {
				t.Fatal("invalid administrator configuration was accepted")
			}
		})
	}

	var count int
	if err := store.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("invalid configuration created an account")
	}
}
