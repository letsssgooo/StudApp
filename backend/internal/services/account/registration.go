package account

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	repository "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
)

const (
	maxEmailBytes     = 254
	minPasswordLength = 8
	maxPasswordLength = 128
)

var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidPassword = errors.New("invalid password")
	ErrEmailTaken      = repository.ErrEmailTaken
)

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func RegistrationEmail(email string) (string, error) {
	email = normalizeEmail(email)
	if len(email) > maxEmailBytes {
		return "", ErrInvalidEmail
	}
	for _, char := range email {
		if char < 33 || char > 126 {
			return "", ErrInvalidEmail
		}
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Name != "" || parsed.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func ValidateNewPassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < minPasswordLength || length > maxPasswordLength || strings.TrimSpace(password) == "" {
		return ErrInvalidPassword
	}
	return nil
}

func (s *Service) Register(ctx context.Context, email, password string) error {
	email, err := RegistrationEmail(email)
	if err != nil {
		return err
	}
	if err := ValidateNewPassword(password); err != nil {
		return err
	}
	if !s.registrationAttempts.allow(email) || !s.acquirePasswordSlot() {
		return ErrBusy
	}
	defer s.releasePasswordSlot()

	return s.repository.CreateUser(ctx, email, HashPassword(password))
}
