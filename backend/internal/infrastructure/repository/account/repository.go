package account

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var ErrEmailTaken = errors.New("email already registered")
var ErrNameAlreadySet = errors.New("account name already set")

func (r *Repository) CreateUser(ctx context.Context, email, passwordHash string, name model.Name) error {
	_, err := InsertUser(ctx, r.pool, email, passwordHash, name)
	return err
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func InsertUser(ctx context.Context, db rowQuerier, email, passwordHash string, name model.Name) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO users (email, password_hash, first_name, last_name, middle_name) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (email) DO NOTHING RETURNING id`, email, passwordHash, name.FirstName, name.LastName, name.MiddleName).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrEmailTaken
	}
	return id, err
}

func (r *Repository) Credentials(ctx context.Context, email string) (int64, string, error) {
	var id int64
	var hash string
	err := r.pool.QueryRow(ctx, "SELECT id, password_hash FROM users WHERE email = $1", email).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return id, hash, err
}

// Заменяем прежнюю сессию этого браузера только после успешного входа.
func (r *Repository) CreateSession(ctx context.Context, userID int64, hash, previous []byte, expires time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM account_sessions WHERE token_hash = $1 OR expires_at <= now()", previous); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO account_sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)", userID, hash, expires)
		return err
	})
}

func (r *Repository) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM account_sessions WHERE token_hash = $1", hash)
	return err
}

func (r *Repository) CompleteName(ctx context.Context, hash []byte, name model.Name) error {
	return r.WithSession(ctx, hash, func(tx pgx.Tx, user model.User, current *int64) (*int64, error) {
		if user.Name == name {
			return current, nil
		}
		result, err := tx.Exec(ctx, `UPDATE users SET first_name=$2,last_name=$3,middle_name=$4,name_version=name_version+1
			WHERE id=$1 AND first_name='' AND last_name=''`, user.ID, name.FirstName, name.LastName, name.MiddleName)
		if err != nil {
			return nil, err
		}
		if result.RowsAffected() == 0 {
			var saved model.Name
			if err := tx.QueryRow(ctx, "SELECT first_name,last_name,middle_name FROM users WHERE id=$1", user.ID).
				Scan(&saved.FirstName, &saved.LastName, &saved.MiddleName); err != nil {
				return nil, err
			}
			if saved != name {
				return nil, ErrNameAlreadySet
			}
		}
		return current, nil
	})
}

func (r *Repository) UpdateName(ctx context.Context, hash []byte, name model.Name) error {
	return r.WithSession(ctx, hash, func(tx pgx.Tx, user model.User, current *int64) (*int64, error) {
		_, err := tx.Exec(ctx, `UPDATE users SET first_name=$2,last_name=$3,middle_name=$4,name_version=name_version+1
			WHERE id=$1 AND (first_name,last_name,middle_name) IS DISTINCT FROM ($2,$3,$4)`,
			user.ID, name.FirstName, name.LastName, name.MiddleName)
		return current, err
	})
}

var ErrNoSession = errors.New("session is missing or expired")

// Блокировка строки упорядочивает выбор заведения, чтение сессии и выход.
func (r *Repository) WithSession(ctx context.Context, hash []byte, selectInstitution func(pgx.Tx, model.User, *int64) (*int64, error)) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var user model.User
		var current *int64
		err := tx.QueryRow(ctx, `SELECT u.id, u.email, u.first_name, u.last_name, u.middle_name, u.name_version, s.institution_id
			FROM account_sessions s JOIN users u ON u.id = s.user_id
			WHERE s.token_hash = $1 AND s.expires_at > clock_timestamp()
			FOR UPDATE OF s`, hash).Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.MiddleName, &user.NameVersion, &current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSession
		}
		if err != nil {
			return err
		}
		next, err := selectInstitution(tx, user, current)
		if err != nil {
			return err
		}
		if (current == nil && next == nil) || (next != nil && current != nil && *current == *next) {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE account_sessions SET institution_id = $1 WHERE token_hash = $2", next, hash)
		return err
	})
}
