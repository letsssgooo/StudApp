package account

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	model "github.com/letsssgooo/StudApp/internal/entity/account"
	repository "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
)

const (
	maxEmailBytes     = 254
	minPasswordLength = 8
	maxPasswordLength = 128
	maxNameLength     = 100
)

var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidPassword = errors.New("invalid password")
	ErrInvalidName     = errors.New("invalid name")
	ErrEmailTaken      = repository.ErrEmailTaken
	ErrNameAlreadySet  = repository.ErrNameAlreadySet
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

func registrationName(name model.Name) (model.Name, error) {
	name.FirstName = strings.TrimSpace(name.FirstName)
	name.LastName = strings.TrimSpace(name.LastName)
	name.MiddleName = strings.TrimSpace(name.MiddleName)
	// Ранее зарегистрированные и вызывающие старый контракт учетные записи могут иметь пустое ФИО.
	if name == (model.Name{}) {
		return name, nil
	}
	if name.FirstName == "" || name.LastName == "" {
		return model.Name{}, ErrInvalidName
	}
	for _, value := range []string{name.FirstName, name.LastName, name.MiddleName} {
		if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxNameLength || strings.ContainsFunc(value, unicode.IsControl) {
			return model.Name{}, ErrInvalidName
		}
	}
	return name, nil
}

func (s *Service) Register(ctx context.Context, email, password string, name model.Name) error {
	email, err := RegistrationEmail(email)
	if err != nil {
		return err
	}
	if err := ValidateNewPassword(password); err != nil {
		return err
	}
	name, err = registrationName(name)
	if err != nil {
		return err
	}
	if !s.registrationAttempts.allow(email) || !s.acquirePasswordSlot() {
		return ErrBusy
	}
	defer s.releasePasswordSlot()

	return s.repository.CreateUser(ctx, email, HashPassword(password), name)
}

func (s *Service) CompleteName(ctx context.Context, token string, name model.Name) error {
	hash := tokenDigest(token)
	if hash == nil {
		return ErrUnauthorized
	}
	name, err := registrationName(name)
	if err != nil || name == (model.Name{}) {
		return ErrInvalidName
	}
	err = s.repository.CompleteName(ctx, hash, name)
	if errors.Is(err, repository.ErrNoSession) {
		return ErrUnauthorized
	}
	return err
}

func (s *Service) UpdateName(ctx context.Context, token string, name model.Name) error {
	hash := tokenDigest(token)
	if hash == nil {
		return ErrUnauthorized
	}
	name, err := registrationName(name)
	if err != nil || name == (model.Name{}) {
		return ErrInvalidName
	}
	err = s.repository.UpdateName(ctx, hash, name)
	if errors.Is(err, repository.ErrNoSession) {
		return ErrUnauthorized
	}
	return err
}
