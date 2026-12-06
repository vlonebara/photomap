package service

import "testing"

func TestModeratorRoles(t *testing.T) {
	for _, role := range []string{"user", "moderator", "admin", "unknown"} {
		t.Run(role, func(t *testing.T) {
			err := requireModerator(&User{Role: role})
			want := role == "moderator" || role == "admin"
			if (err == nil) != want {
				t.Fatalf("role %s: %v", role, err)
			}
		})
	}
}
