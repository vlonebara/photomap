package service

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type AccountCredentials struct {
	Name     string
	Email    string
	Password string
}

// applying the same account rules to registration and server configuration
func normalizeCredentials(input AccountCredentials) (AccountCredentials, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return input, err
	}

	input.Email = email
	if err := validateAccountEmail(email); err != nil {
		return input, err
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return input, invalid("name", "Укажите имя")
	}

	if utf8.RuneCountInString(input.Password) < 8 || len(input.Password) > 72 {
		return input, invalid("password", "Пароль должен содержать от 8 символов и не более 72 байт")
	}

	return input, nil
}

// checking email without accepting display names or malformed addresses
func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return "", invalid("email", "Введите корректный email")
	}

	return email, nil
}

// keeping one password hashing policy for all accounts
func validateAccountEmail(email string) error {
	if strings.HasSuffix(email, "@photomap.invalid") {
		return invalid("email", "Этот домен зарезервирован для служебных аккаунтов")
	}
	return nil
}

func passwordHash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// mapping duplicate emails without exposing database details
func accountWriteError(err error) error {
	var databaseError *sqlite.Error
	if errors.As(err, &databaseError) && databaseError.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrEmailExists
	}

	return err
}
