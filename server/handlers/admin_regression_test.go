//go:build integration

package handlers_test

import (
	"errors"
	"github.com/vlonebara/photomap/service"
	"testing"
)

func TestNameRevision(t *testing.T) {
	f := newAPI(t)
	admin := f.register(t, "admin@example.test", true)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin'"); err != nil {
		t.Fatal(err)
	}
	owner := f.register(t, "owner@example.test", false)
	f.published(t, owner, admin, nil)
	events, stop := f.events.Subscribe()
	defer stop()
	before := <-events
	f.request(t, "PATCH", "/api/admin/users/2", map[string]string{"name": "New name"}, admin, 200)
	select {
	case e := <-events:
		if e.Revision <= before.Revision {
			t.Fatal("revision unchanged")
		}
	default:
		t.Fatal("name edit did not publish")
	}
	auth, err := service.NewAuthService(f.store, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	f.published(t, admin, admin, nil)
	old, err := f.store.GetMapRevision(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.EnsureAdministrator(t.Context(), service.AccountCredentials{Name: "Renamed administrator", Email: "admin@example.test", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	revision, err := f.store.GetMapRevision(t.Context())
	if err != nil || revision <= old {
		t.Fatal("bootstrap name revision", revision, err)
	}
}

func TestProtectedReadsRejectStaleIdentity(t *testing.T) {
	for _, state := range []string{"demoted", "banned", "deleted"} {
		t.Run(state, func(t *testing.T) {
			f := newAPI(t)
			cookie := f.register(t, "owner@example.test", true)
			id := f.published(t, cookie, cookie, nil)
			stale := &service.User{ID: 1, Role: "moderator"}
			photos := service.NewPhotoService(f.store, f.media, f.events)
			statement := "UPDATE users SET role='user' WHERE id=1"
			if state != "demoted" {
				statement = "INSERT INTO account_state(user_id," + state + ") VALUES(1,1)"
			}
			if _, err := f.store.DB.ExecContext(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
			if _, err := photos.GetManaged(t.Context(), id, stale, true); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("managed: %v", err)
			}
			if image, err := photos.PrivateImage(t.Context(), id, stale, true, false); err == nil {
				image.File.Close()
				t.Error("private image allowed")
			} else if !errors.Is(err, service.ErrForbidden) {
				t.Error(err)
			}
			if _, err := photos.ModerationQueue(t.Context(), stale, ""); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("queue: %v", err)
			}
			if state != "demoted" {
				if _, err := photos.GetManaged(t.Context(), id, stale, false); !errors.Is(err, service.ErrForbidden) {
					t.Errorf("owner: %v", err)
				}
				if _, err := photos.ListOwn(t.Context(), stale); !errors.Is(err, service.ErrForbidden) {
					t.Errorf("own list: %v", err)
				}
			}
		})
	}
}
