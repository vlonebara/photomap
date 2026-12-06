package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"github.com/vlonebara/photomap/db"
	"strconv"
	"strings"
)

type AccountPatch struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
	Role  *string `json:"role"`
}
type Account struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Banned bool   `json:"banned"`
}
type AccountService struct {
	store  *db.Store
	events *Events
}

func NewAccountService(store *db.Store, events *Events) *AccountService {
	return &AccountService{store: store, events: events}
}

// Read current permissions in the same transaction as the protected mutation.
func activeAccount(ctx context.Context, q *db.Queries, user *User, moderator bool) error {
	if user == nil {
		return ErrUnauthorized
	}
	a, err := q.GetAccount(ctx, user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	if a.Banned != 0 || a.Deleted != 0 || a.System != 0 {
		return ErrForbidden
	}
	if moderator && a.Role != "moderator" && a.Role != "admin" {
		return ErrForbidden
	}
	return nil
}

func adminAccess(ctx context.Context, q *db.Queries, user *User) error {
	if user == nil {
		return ErrUnauthorized
	}
	a, err := q.GetAccount(ctx, user.ID)
	if err != nil {
		return err
	}
	if a.Role != "admin" || a.Banned != 0 || a.Deleted != 0 || a.System != 0 {
		return ErrForbidden
	}
	return nil
}
func accountJSON(a db.GetAccountRow) Account {
	return Account{strconv.FormatInt(a.ID, 10), a.Name, a.Email, a.Role, a.Banned != 0}
}

type Page struct {
	Limit  int64
	Offset int64
}

func (p Page) Validate() error {
	if p.Limit < 1 || p.Limit > 500 || p.Offset < 0 || p.Offset > 100000 {
		return invalid("pagination", "limit: 1–500, offset: 0–100000")
	}
	return nil
}

func (s *AccountService) List(ctx context.Context, user *User, query string, page Page) ([]Account, error) {
	if err := adminAccess(ctx, s.store.Queries, user); err != nil {
		return nil, err
	}
	if err := page.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.store.ListAccounts(ctx, db.ListAccountsParams{Search: strings.TrimSpace(query), PageLimit: page.Limit, PageOffset: page.Offset})
	if err != nil {
		return nil, err
	}
	result := make([]Account, 0)
	for _, row := range rows {
		a := accountJSON(db.GetAccountRow(row))
		result = append(result, a)
	}
	return result, nil
}
func (s *AccountService) Audit(ctx context.Context, user *User, page Page) ([]db.AuditLog, error) {
	if err := page.Validate(); err != nil {
		return nil, err
	}
	var rows []db.AuditLog
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		if err := adminAccess(ctx, q, user); err != nil {
			return err
		}
		var err error
		rows, err = q.ListAudit(ctx, db.ListAuditParams{Limit: page.Limit, Offset: page.Offset})
		return err
	})
	return rows, err
}

func (s *AccountService) Change(ctx context.Context, user *User, id int64, action string, patch AccountPatch) (Account, error) {
	var result Account
	var revision int64
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		if err := adminAccess(ctx, q, user); err != nil {
			return err
		}
		a, err := q.GetAccount(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if a.System != 0 || a.Deleted != 0 {
			return ErrConflict
		}
		role := a.Role
		if patch.Role != nil {
			role = *patch.Role
			if role != "user" && role != "moderator" && role != "admin" {
				return invalid("role", "Неизвестная роль")
			}
		}
		if a.Role == "admin" && a.Banned == 0 && (action == "ban" || action == "delete" || role != "admin") {
			protected, err := q.IsEnvironmentAdministrator(ctx, id)
			if err != nil {
				return err
			}
			if protected {
				return ErrProtectedAdmin
			}
			n, err := q.CountActiveAdmins(ctx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrConflict
			}
		}
		switch action {
		case "update":
			name, email := a.Name, a.Email
			if patch.Name != nil {
				name = strings.TrimSpace(*patch.Name)
				if name == "" || len(name) > 200 {
					return invalid("name", "Укажите имя до 200 байт")
				}
			}
			if patch.Email != nil {
				email, err = normalizeEmail(*patch.Email)
				if err != nil {
					return err
				}
				if err := validateAccountEmail(email); err != nil {
					return err
				}
			}
			if err = q.UpdateAccount(ctx, db.UpdateAccountParams{ID: id, Name: name, Email: email, Role: role}); err != nil {
				return err
			}
			if name != a.Name {
				if err := q.InvalidateAuthorRevision(ctx, id); err != nil {
					return err
				}
			}
			if email != a.Email || role != a.Role {
				if err = q.DeleteUserSessions(ctx, id); err != nil {
					return err
				}
			}
		case "ban", "unban", "delete":
			if (action == "ban" && a.Banned != 0) || (action == "unban" && a.Banned == 0) {
				return ErrConflict
			}
			system, err := q.GetSystemAccount(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				var email string
				email, err = freeServiceEmail(ctx, q, "system@photomap.invalid")
				if err != nil {
					return err
				}
				var systemID int64
				systemID, err = q.CreateSystemAccount(ctx, email)
				if err != nil {
					return err
				}
				if err = q.MarkSystemAccount(ctx, systemID); err != nil {
					return err
				}
				system, err = q.GetSystemAccount(ctx)
				if err != nil {
					return err
				}
			}
			if err != nil {
				return err
			}
			if system.PasswordHash != "!system-disabled" {
				return ErrConflict
			}
			state := db.SetAccountStateParams{UserID: id}
			if action == "unban" {
				if err = q.ReturnPhotos(ctx, db.ReturnPhotosParams{Owner: id, SystemID: system.ID}); err != nil {
					return err
				}
				if err = q.DeletePhotoTransfers(ctx, id); err != nil {
					return err
				}
			} else {
				state.Banned = 1
				if action == "ban" {
					if err = q.RecordPhotoTransfers(ctx, id); err != nil {
						return err
					}
				}
				if err = q.TransferPhotos(ctx, db.TransferPhotosParams{AuthorID: system.ID, AuthorID_2: id}); err != nil {
					return err
				}
				if err = q.DeleteUserSessions(ctx, id); err != nil {
					return err
				}
				if action == "delete" {
					state.Deleted = 1
					if err = q.DeleteAccountStars(ctx, id); err != nil {
						return err
					}
					if err = q.DeletePhotoTransfers(ctx, id); err != nil {
						return err
					}
					email, err := freeServiceEmail(ctx, q, "deleted-"+strconv.FormatInt(id, 10)+"@photomap.invalid")
					if err != nil {
						return err
					}
					if err = q.AnonymizeAccount(ctx, db.AnonymizeAccountParams{ID: id, Email: email}); err != nil {
						return err
					}
				}
			}
			if err = q.SetAccountState(ctx, state); err != nil {
				return err
			}
		default:
			return ErrConflict
		}
		if err = q.RecordAudit(ctx, db.RecordAuditParams{ActorID: user.ID, TargetID: id, Action: action}); err != nil {
			return err
		}
		a, err = q.GetAccount(ctx, id)
		result = accountJSON(a)
		if err != nil {
			return err
		}
		revision, err = q.GetMapRevision(ctx)
		return err
	})
	if err == nil {
		s.events.Publish(revision)
	}
	return result, accountWriteError(err)
}

// Called inside the write transaction; legacy accounts are never overwritten.
func freeServiceEmail(ctx context.Context, q *db.Queries, email string) (string, error) {
	for {
		_, err := q.GetUserByEmail(ctx, email)
		if errors.Is(err, sql.ErrNoRows) {
			return email, nil
		}
		if err != nil {
			return "", err
		}
		email = rand.Text() + "@photomap.invalid"
	}
}
