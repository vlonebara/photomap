//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"github.com/vlonebara/photomap/service"
	"strconv"
	"testing"
)

func TestAdminPaginationAndProtection(t *testing.T) {
	f := newAPI(t)
	cookie := f.register(t, "admin@example.test", true)
	_, err := f.store.DB.ExecContext(t.Context(), `UPDATE users SET role='admin'; INSERT INTO administrator_identity VALUES(1,1); INSERT INTO users(name,email,password_hash,role) VALUES('Other','other@example.test','disabled','admin');
 WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<510) INSERT INTO users(name,email,password_hash) SELECT 'Extra','extra'||x||'@example.test','disabled' FROM n;`)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"ban", "delete", "update"} {
		method, path := "POST", "/api/admin/users/1/"+action
		var body any
		if action == "delete" {
			method, path = "DELETE", "/api/admin/users/1"
		}
		if action == "update" {
			method, path, body = "PATCH", "/api/admin/users/1", map[string]string{"role": "user"}
		}
		response := f.request(t, method, path, body, cookie, 409)
		var e map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e["code"] != "protected_admin" {
			t.Fatalf("unexpected error %v", e)
		}
	}
	f.request(t, "PATCH", "/api/admin/users/2", map[string]string{"email": "admin@example.test"}, cookie, 409)
	response := f.request(t, "GET", "/api/admin/users?q=admin@example.test&limit=1", nil, cookie, 200)
	var users []service.Account
	if err := json.Unmarshal(response.Body.Bytes(), &users); err != nil || len(users) != 1 || users[0].ID != "1" {
		t.Fatalf("filter before limit: %s", response.Body.String())
	}
	first := f.request(t, "GET", "/api/admin/users?limit=1", nil, cookie, 200)
	next := f.request(t, "GET", "/api/admin/users?limit=1&offset=1", nil, cookie, 200)
	if first.Body.String() == next.Body.String() {
		t.Fatal("pagination repeated page")
	}
	for _, query := range []string{"limit=0", "limit=501", "offset=-1", "offset=100001", "limit=no"} {
		f.request(t, "GET", "/api/admin/users?"+query, nil, cookie, 422)
	}
	f.request(t, "GET", "/api/admin/audit?limit=0", nil, cookie, 422)
}

func TestConcurrentLastAdministratorDemotion(t *testing.T) {
	f := newAPI(t)
	if _, err := f.store.DB.ExecContext(t.Context(), `INSERT INTO users(id,name,email,password_hash,role) VALUES(1,'A','a@example.test','disabled','admin'),(2,'B','b@example.test','disabled','admin')`); err != nil {
		t.Fatal(err)
	}
	accounts := service.NewAccountService(f.store, f.events)
	start := make(chan struct{})
	results := make(chan error, 2)
	role := "user"
	for _, id := range []int64{1, 2} {
		go func() {
			<-start
			_, err := accounts.Change(t.Context(), &service.User{ID: id}, id, "update", service.AccountPatch{Role: &role})
			results <- err
		}()
	}
	close(start)
	success, conflict := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			success++
		} else if errors.Is(err, service.ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("success=%d conflict=%d", success, conflict)
	}
	n, err := f.store.CountActiveAdmins(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("remaining admins: %d %v", n, err)
	}
}

func TestModerationAudit(t *testing.T) {
	f := newAPI(t)
	admin := f.register(t, "admin@example.test", true)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE users SET role='admin'"); err != nil {
		t.Fatal(err)
	}
	owner := f.register(t, "owner@example.test", false)
	id := f.published(t, owner, admin, nil)
	path := "/api/moderation/photos/" + strconv.FormatInt(id, 10)
	f.request(t, "PATCH", path, map[string]string{"title": "Sensitive title not for audit"}, admin, 200)
	for offset, action := range []string{"photo.edit", "photo.approve"} {
		response := f.request(t, "GET", "/api/admin/audit?limit=1&offset="+strconv.Itoa(offset), nil, admin, 200)
		var page []map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page) != 1 || page[0]["action"] != action {
			t.Fatalf("audit page: %s", response.Body.String())
		}
	}
	if _, err := f.store.DB.ExecContext(t.Context(), `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT,'test'); END;`); err != nil {
		t.Fatal(err)
	}
	f.request(t, "PATCH", path, map[string]string{"title": "Should roll back"}, admin, 500)
	photo, err := f.store.GetPhoto(t.Context(), id)
	if err != nil || photo.Title != "Sensitive title not for audit" {
		t.Fatal("edit did not roll back", err)
	}
	f.decide(t, admin, id, "unpublish", 500)
	photo, err = f.store.GetPhoto(t.Context(), id)
	if err != nil || photo.Status != "published" {
		t.Fatal("decision did not roll back", err)
	}
}
