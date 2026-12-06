//go:build integration

package handlers_test

import (
	"errors"
	"github.com/vlonebara/photomap/service"
	"testing"
)

func TestBootstrapDoesNotTakeAnotherModerator(t *testing.T) {
	for _, role := range []string{"moderator", "user"} {
		t.Run(role, func(t *testing.T) {
			f := newAPI(t)
			cookie := f.register(t, "other@example.test", role == "moderator")
			before, err := f.store.GetUserByEmail(t.Context(), "other@example.test")
			if err != nil {
				t.Fatal(err)
			}
			auth, err := service.NewAuthService(f.store, testSecret)
			if err != nil {
				t.Fatal(err)
			}
			input := service.AccountCredentials{Name: "Configured", Email: "configured@example.test", Password: testPassword}
			if role == "user" {
				input.Email = "other@example.test"
			}
			err = auth.EnsureAdministrator(t.Context(), input)
			if role == "user" {
				if !errors.Is(err, service.ErrEmailExists) {
					t.Fatalf("ordinary user collision: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			after, err := f.store.GetUserByEmail(t.Context(), before.Email)
			if err != nil || after != before {
				t.Fatalf("unrelated identity changed: %+v %v", after, err)
			}
			f.request(t, "GET", "/api/auth/me", nil, cookie, 200)
		})
	}
}

func TestReservedEmailAndLegacyCollisions(t *testing.T) {
	f := newAPI(t)
	admin := f.register(t, "admin@example.test", true)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin'"); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"system@photomap.invalid", "deleted-42@photomap.invalid", " RANDOM@PHOTOMAP.INVALID "} {
		f.request(t, "POST", "/api/auth/register", map[string]string{"name": "Test", "email": email, "password": testPassword}, nil, 422)
		f.request(t, "PATCH", "/api/admin/users/1", map[string]string{"email": email}, admin, 422)
	}
	if _, err := f.store.DB.ExecContext(t.Context(), `INSERT INTO users(id,name,email,password_hash) VALUES(40,'Legacy system address','system@photomap.invalid','legacy-hash'),(41,'Legacy deletion address','deleted-42@photomap.invalid','legacy-hash'),(42,'Target','target@example.test','legacy-hash')`); err != nil {
		t.Fatal(err)
	}
	f.request(t, "POST", "/api/admin/users/42/ban", nil, admin, 204)
	var systemID int64
	if err := f.store.DB.QueryRowContext(t.Context(), "SELECT user_id FROM account_state WHERE system=1").Scan(&systemID); err != nil {
		t.Fatal(err)
	}
	if systemID == 40 || systemID == 41 {
		t.Fatal("legacy account captured")
	}
	f.request(t, "POST", "/api/admin/users/42/unban", nil, admin, 204)
	f.request(t, "POST", "/api/admin/users/42/ban", nil, admin, 204)
	f.request(t, "DELETE", "/api/admin/users/42", nil, admin, 204)
	for _, email := range []string{"system@photomap.invalid", "deleted-42@photomap.invalid"} {
		u, err := f.store.GetUserByEmail(t.Context(), email)
		if err != nil || u.PasswordHash != "legacy-hash" || u.Role != "user" {
			t.Fatalf("legacy account altered: %+v %v", u, err)
		}
	}
	var count int
	if err := f.store.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM account_state WHERE system=1").Scan(&count); err != nil || count != 1 {
		t.Fatal("system identity not stable", err)
	}
}
