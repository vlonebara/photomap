//go:build integration

package db_test

import (
	"github.com/vlonebara/photomap/db"
	"os"
	"testing"
)

func TestMigrateVersionsAndRollback(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(string(rune('0'+version)), func(t *testing.T) {
			s := newTestStore(t)
			schema, err := os.ReadFile("schema/001_init.sql")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.DB.ExecContext(t.Context(), string(schema)); err != nil {
				t.Fatal(err)
			}
			if _, err = s.DB.ExecContext(t.Context(), `INSERT INTO users(id,name,email,password_hash,role) VALUES(42,'Owner','owner@example.test','hash','moderator');
 INSERT INTO sessions VALUES(zeroblob(32),42,1,9999999999);
 INSERT INTO photos(id,author_id,title,description,place,longitude,latitude,year,image_key,image_type,image_bytes,status) VALUES(7,42,'Title','Description','Place',0,0,1900,'image','image/jpeg',10,'published');
 INSERT INTO photo_stars(photo_id,user_id) VALUES(7,42);
 INSERT INTO photo_reports(photo_id,reporter_id) VALUES(7,42);
 INSERT INTO photo_moderation(photo_id,moderator_id,action,previous_status) VALUES(7,42,'approve','pending');`); err != nil {
				t.Fatal(err)
			}
			if version == 2 {
				migration, err := os.ReadFile("schema/002_admin.sql")
				if err != nil {
					t.Fatal(err)
				}
				conn, err := s.DB.Conn(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if _, err = conn.ExecContext(t.Context(), "PRAGMA foreign_keys=OFF; BEGIN;"+string(migration)+"COMMIT; PRAGMA foreign_keys=ON;"); err != nil {
					t.Fatal(err)
				}
				conn.Close()
			}
			if _, err = s.DB.ExecContext(t.Context(), "CREATE TABLE account_state (sentinel TEXT)"); err != nil {
				t.Fatal(err)
			}
			if err = db.Migrate(t.Context(), s.DB); err == nil {
				t.Fatal("expected migration failure")
			}
			var got int
			if err = s.DB.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&got); err != nil || got != version {
				t.Fatalf("rollback version %d %v", got, err)
			}
			if _, err = s.DB.ExecContext(t.Context(), "DROP TABLE account_state"); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err = db.Migrate(t.Context(), s.DB); err != nil {
					t.Fatal(err)
				}
			}
			for _, table := range []string{"users", "sessions", "photos", "photo_stars", "photo_reports", "photo_moderation"} {
				var count int
				if err = s.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 1 {
					t.Fatalf("%s %d %v", table, count, err)
				}
			}
			if _, err = s.DB.ExecContext(t.Context(), "UPDATE users SET role='admin' WHERE id=42"); err != nil {
				t.Fatal(err)
			}
			if _, err = s.DB.ExecContext(t.Context(), "UPDATE photos SET author_id=999 WHERE id=7"); err == nil {
				t.Fatal("FK disabled")
			}
		})
	}
}
