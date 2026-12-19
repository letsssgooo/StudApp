package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	repository "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrUnavailable  = errors.New("membership source is unavailable")
	ErrBusy         = errors.New("too many account requests")
)

const maxParallelPasswordChecks = 2

type MembershipReader interface {
	Memberships(context.Context, pgx.Tx, model.User) ([]model.Membership, error)
}

type Service struct {
	repository           *repository.Repository
	memberships          MembershipReader
	sessionTTL           time.Duration
	passwordSlots        chan struct{}
	loginAttempts        attempts
	registrationAttempts attempts
}

func New(repo *repository.Repository, memberships MembershipReader, ttl time.Duration) *Service {
	return &Service{
		repository: repo, memberships: memberships, sessionTTL: ttl,
		passwordSlots:        make(chan struct{}, maxParallelPasswordChecks),
		loginAttempts:        attempts{limitPerEmail: maxLoginAttemptsPerEmail},
		registrationAttempts: attempts{limitPerEmail: maxRegistrationAttemptsPerEmail},
	}
}

const sessionTokenBytes = 32

func tokenDigest(token string) []byte {
	bytes, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(bytes) != sessionTokenBytes {
		return nil
	}
	hash := sha256.Sum256(bytes)
	return hash[:]
}

func (s *Service) acquirePasswordSlot() bool {
	select {
	case s.passwordSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Service) releasePasswordSlot() { <-s.passwordSlots }

func (s *Service) Login(ctx context.Context, email, password, previousToken string) (string, error) {
	email = normalizeEmail(email)
	if !s.loginAttempts.allow(email) || !s.acquirePasswordSlot() {
		return "", ErrBusy
	}
	defer s.releasePasswordSlot()
	userID, hash, err := s.repository.Credentials(ctx, email)
	if err != nil {
		return "", err
	}
	if !PasswordMatches(password, hash) {
		return "", ErrUnauthorized
	}
	raw := make([]byte, sessionTokenBytes)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	err = s.repository.CreateSession(ctx, userID, tokenDigest(token), tokenDigest(previousToken), time.Now().Add(s.sessionTTL))
	return token, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	digest := tokenDigest(token)
	if digest == nil {
		return nil
	}
	return s.repository.DeleteSession(ctx, digest)
}

func (s *Service) Session(ctx context.Context, token string, requested *int64) (model.Session, error) {
	var result model.Session
	hash := tokenDigest(token)
	if hash == nil {
		return result, ErrUnauthorized
	}
	err := s.repository.WithSession(ctx, hash, func(tx pgx.Tx, user model.User, saved *int64) (*int64, error) {
		if s.memberships == nil {
			return nil, ErrUnavailable
		}
		memberships, err := s.memberships.Memberships(ctx, tx, user)
		if err != nil {
			return nil, err
		}
		selected := saved
		if requested != nil {
			selected = requested
		} else if len(memberships) == 1 {
			selected = &memberships[0].Institution.ID
		}
		result = buildSession(user, memberships, selected)
		if result.CurrentInstitution == nil {
			if requested != nil {
				return nil, ErrForbidden
			}
			return nil, nil
		}
		return &result.CurrentInstitution.ID, nil
	})
	if errors.Is(err, repository.ErrNoSession) {
		return model.Session{}, ErrUnauthorized
	}
	return result, err
}

func buildSession(user model.User, memberships []model.Membership, selected *int64) model.Session {
	session := model.Session{User: user, Institutions: []model.Institution{}, Roles: []string{}, Groups: []string{}, StudyGroups: []model.Institution{}}
	for _, m := range memberships {
		session.Institutions = append(session.Institutions, m.Institution)
		if selected != nil && *selected == m.Institution.ID {
			session.CurrentInstitution = &m.Institution
			session.Roles = append(session.Roles, m.Roles...)
			session.Groups = append(session.Groups, m.Groups...)
			session.StudyGroups = append(session.StudyGroups, m.StudyGroups...)
			session.CanReviewApplications = m.CanReviewApplications
		}
	}
	return session
}
