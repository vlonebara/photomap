//go:build integration

package handlers_test

import (
	"bytes"
	"errors"
	"github.com/vlonebara/photomap/service"
	"io"
	"os"
	"testing"
)

type revokeReader struct {
	io.Reader
	revoke func()
}

func (r *revokeReader) Read(p []byte) (int, error) {
	if r.revoke != nil {
		r.revoke()
		r.revoke = nil
	}
	return r.Reader.Read(p)
}

func TestUploadRevokedDuringRead(t *testing.T) {
	for _, action := range []string{"ban", "delete"} {
		t.Run(action, func(t *testing.T) {
			f := newAPI(t)
			admin := f.register(t, "admin@example.test", true)
			f.register(t, "owner@example.test", false)
			if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin' WHERE id=1"); err != nil {
				t.Fatal(err)
			}
			photos := service.NewPhotoService(f.store, f.media, f.events)
			reader := &revokeReader{Reader: bytes.NewReader(testImage(t)), revoke: func() {
				method, path := "POST", "/api/admin/users/2/ban"
				if action == "delete" {
					method, path = "DELETE", "/api/admin/users/2"
				}
				f.request(t, method, path, nil, admin, 204)
			}}
			draft := service.PhotoDraft{Title: "Valid", Description: "Description", Place: "Paris", Year: 1900, Latitude: 48, Longitude: 2}
			_, err := photos.Upload(t.Context(), &service.User{ID: 2, Role: "user"}, draft, reader)
			if !errors.Is(err, service.ErrForbidden) {
				t.Fatalf("revoked upload: %v", err)
			}
			files, err := os.ReadDir(f.media)
			if err != nil || len(files) != 0 {
				t.Fatalf("leaked files: %v %v", files, err)
			}
			var count int
			if err := f.store.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM photos").Scan(&count); err != nil || count != 0 {
				t.Fatal("revoked upload persisted", err)
			}
		})
	}
}

func TestStaleMutationAuthorization(t *testing.T) {
	for _, state := range []string{"demoted", "banned", "deleted", "system"} {
		t.Run(state, func(t *testing.T) {
			f := newAPI(t)
			moderator := f.register(t, "mod@example.test", true)
			owner := f.register(t, "owner@example.test", false)
			id := f.published(t, owner, moderator, nil)
			stale := &service.User{ID: 1, Role: "moderator"}
			statement := "UPDATE users SET role='user' WHERE id=1"
			if state != "demoted" {
				column := map[string]string{"banned": "banned", "deleted": "deleted", "system": "system"}[state]
				statement = "INSERT INTO account_state(user_id," + column + ") VALUES(1,1)"
			}
			if _, err := f.store.DB.ExecContext(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
			photos := service.NewPhotoService(f.store, f.media, f.events)
			draft := service.PhotoDraft{Title: "Valid", Description: "Description", Place: "Paris", Year: 1900, Latitude: 48, Longitude: 2}
			if _, err := photos.Edit(t.Context(), id, stale, draft); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale edit: %v", err)
			}
			if _, err := photos.Decide(t.Context(), id, stale, "unpublish"); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale decision: %v", err)
			}
			if state == "demoted" {
				return
			}
			if _, err := photos.SetStar(t.Context(), id, stale, true); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale star: %v", err)
			}
			if err := photos.Report(t.Context(), id, stale); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale report: %v", err)
			}
			if err := photos.Remove(t.Context(), id, stale); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale remove: %v", err)
			}
			media := t.TempDir()
			photos = service.NewPhotoService(f.store, media, f.events)
			if _, err := photos.Upload(t.Context(), stale, draft, bytes.NewReader(testImage(t))); !errors.Is(err, service.ErrForbidden) {
				t.Errorf("stale upload: %v", err)
			}
			files, err := os.ReadDir(media)
			if err != nil || len(files) != 0 {
				t.Fatalf("leaked media: %v %v", files, err)
			}
		})
	}
}

func TestAccountEventsAfterCommitOnly(t *testing.T) {
	f := newAPI(t)
	admin := f.register(t, "admin@example.test", true)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin'"); err != nil {
		t.Fatal(err)
	}
	owner := f.register(t, "owner@example.test", false)
	f.published(t, owner, admin, nil)
	events, close := f.events.Subscribe()
	defer close()
	<-events
	f.request(t, "POST", "/api/admin/users/2/ban", nil, admin, 204)
	revision, err := f.store.GetMapRevision(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if event.Revision != revision {
			t.Fatalf("revision %d != %d", event.Revision, revision)
		}
	default:
		t.Fatal("missing account revision event")
	}
	if _, err := f.store.DB.ExecContext(t.Context(), `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT,'test'); END;`); err != nil {
		t.Fatal(err)
	}
	f.request(t, "POST", "/api/admin/users/2/unban", nil, admin, 500)
	select {
	case event := <-events:
		t.Fatalf("rollback published %+v", event)
	default:
	}
	after, err := f.store.GetMapRevision(t.Context())
	if err != nil || after != revision {
		t.Fatal("rollback changed revision", err)
	}
}
