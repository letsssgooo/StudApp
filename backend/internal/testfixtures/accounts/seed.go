package accounts

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

//go:embed fixtures.sql
var fixturesSQL string

// Seed заполняет локальную базу один раз и сохраняет последующие изменения назначений.
func Seed(ctx context.Context, tx pgx.Tx, password string) error {
	marker, err := tx.Exec(ctx, `INSERT INTO demo_seed_runs(name) VALUES ('administration-v1') ON CONFLICT DO NOTHING`)
	if err != nil || marker.RowsAffected() == 0 {
		return err
	}
	if err := account.ValidateNewPassword(password); err != nil {
		return err
	}
	emails := []string{
		"student@example.test", "single@example.test", "empty@example.test",
		"admin@example.test", "admin-b@example.test", "teacher@example.test",
	}
	for _, email := range emails {
		if err := ensureTestUser(ctx, tx, email, password); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, fixturesSQL)
	return err
}

func ensureTestUser(ctx context.Context, tx pgx.Tx, email, password string) error {
	inserted, err := tx.Exec(ctx, `INSERT INTO users (email,password_hash) VALUES ($1,$2)
		ON CONFLICT (email) DO NOTHING`, email, account.HashPassword(password))
	if err != nil || inserted.RowsAffected() == 1 {
		return err
	}
	// При обновлении с V2 сохраняем ID и реквизиты существующей демонстрационной записи.
	var existing string
	if err := tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE email = $1", email).Scan(&existing); err != nil {
		return err
	}
	if !account.PasswordMatches(password, existing) {
		return errors.New("test user password mismatch")
	}
	return nil
}
