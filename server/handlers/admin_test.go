//go:build integration

package handlers_test

import (
	"fmt"
	"testing"
)

func TestAdminUserLifecycle(t *testing.T) {
	f := newAPI(t)
	admin := f.register(t, "admin@example.test", true)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin'"); err != nil {
		t.Fatal(err)
	}
	user := f.register(t, "user@example.test", false)
	id := f.published(t, user, admin, nil)
	search := f.request(t, "GET", "/api/moderation/photos?status=published&query=does-not-exist", nil, admin, 200)
	if search.Body.String() != "[]\n" {
		t.Fatal("search did not filter")
	}
	path := "/api/admin/users/2"
	f.request(t, "GET", "/api/admin/users", nil, user, 403)
	if _, err := f.store.DB.ExecContext(t.Context(), `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT,'test'); END;`); err != nil {
		t.Fatal(err)
	}
	f.request(t, "POST", path+"/ban", nil, admin, 500)
	f.request(t, "GET", "/api/auth/me", nil, user, 200)
	unchanged, err := f.store.GetPhoto(t.Context(), id)
	if err != nil || unchanged.AuthorID != 2 {
		t.Fatal("failed ban changed ownership")
	}
	if _, err := f.store.DB.ExecContext(t.Context(), "DROP TRIGGER fail_audit"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		f.request(t, "POST", path+"/ban", nil, admin, 204)
		f.request(t, "GET", "/api/auth/me", nil, user, 401)
		row, err := f.store.GetPhoto(t.Context(), id)
		if err != nil || row.AuthorName != "PhotoMap" {
			t.Fatal("transfer failed", err)
		}
		f.request(t, "POST", path+"/unban", nil, admin, 204)
		row, err = f.store.GetPhoto(t.Context(), id)
		if err != nil || row.AuthorID != 2 {
			t.Fatal("return failed", err)
		}
	}
	f.request(t, "PATCH", path, map[string]string{"name": "Updated", "role": "moderator"}, admin, 200)
	f.request(t, "POST", path+"/ban", nil, admin, 204)
	f.request(t, "DELETE", path, nil, admin, 204)
	row, err := f.store.GetPhoto(t.Context(), id)
	if err != nil || row.AuthorName != "PhotoMap" {
		t.Fatal("delete transfer failed", err)
	}
	self := fmt.Sprintf("/api/admin/users/%d", 1)
	f.request(t, "DELETE", self, nil, admin, 409)
	f.request(t, "POST", self+"/ban", nil, admin, 409)
	f.request(t, "PATCH", self, map[string]string{"role": "user"}, admin, 409)
	f.request(t, "GET", "/api/admin/audit", nil, admin, 200)
}
