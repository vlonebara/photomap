package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/vlonebara/photomap/db"
	"golang.org/x/crypto/bcrypt"
)

// Bind only the configured privileged identity, never an unrelated moderator.
func (s *AuthService) EnsureAdministrator(ctx context.Context, input AccountCredentials) error {
	input, err := normalizeCredentials(input)
	if err != nil {
		return err
	}

	return s.store.WithTx(ctx, func(q *db.Queries) error {
		user, err := q.GetAdministrator(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			user, err = q.GetUserByEmail(ctx, input.Email)
			if err == nil && user.Role != "admin" && user.Role != "moderator" {
				return ErrEmailExists
			}
			if errors.Is(err, sql.ErrNoRows) {
				if err := createAdministrator(ctx, q, input); err != nil {
					return err
				}
				user, err = q.GetUserByEmail(ctx, input.Email)
			}
		}

		if err != nil {
			return err
		}
		if err := q.BindAdministrator(ctx, user.ID); err != nil {
			return err
		}
		account, err := q.GetAccount(ctx, user.ID)
		if err != nil {
			return err
		}
		if account.Deleted != 0 || account.Banned != 0 || account.System != 0 {
			return ErrConflict
		}

		return updateAdministrator(ctx, q, user, input)
	})
}

func createAdministrator(ctx context.Context, q *db.Queries, input AccountCredentials) error {
	hash, err := passwordHash(input.Password)
	if err != nil {
		return err
	}

	err = q.CreateAdministrator(ctx, db.CreateAdministratorParams{
		Name:         input.Name,
		Email:        input.Email,
		PasswordHash: hash,
	})
	return accountWriteError(err)
}

// preserving the account ID and revoking sessions when credentials change
func updateAdministrator(ctx context.Context, q *db.Queries, user db.User, input AccountCredentials) error {
	passwordChanged := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)) != nil
	emailChanged := user.Email != input.Email
	if !passwordChanged && !emailChanged && user.Name == input.Name && user.Role == "admin" {
		return nil
	}

	hash := user.PasswordHash
	if passwordChanged {
		var err error
		hash, err = passwordHash(input.Password)
		if err != nil {
			return err
		}
	}

	err := q.UpdateAdministrator(ctx, db.UpdateAdministratorParams{
		ID:           user.ID,
		Name:         input.Name,
		Email:        input.Email,
		PasswordHash: hash,
	})
	if err != nil {
		return accountWriteError(err)
	}

	if passwordChanged || emailChanged {
		if err := q.DeleteUserSessions(ctx, user.ID); err != nil {
			return err
		}
	}
	if user.Name != input.Name {
		return q.InvalidateAuthorRevision(ctx, user.ID)
	}

	return nil
}
