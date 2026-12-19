package accounts

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

//go:embed fixtures.sql
var fixturesSQL string

var testUsers = []struct {
	email string
	name  model.Name
}{
	{"student@example.test", model.Name{LastName: "Соколов", FirstName: "Максим", MiddleName: "Андреевич"}},
	{"single@example.test", model.Name{LastName: "Кузнецова", FirstName: "Анна", MiddleName: "Сергеевна"}},
	{"empty@example.test", model.Name{LastName: "Орлов", FirstName: "Дмитрий", MiddleName: "Павлович"}},
	{"admin@example.test", model.Name{LastName: "Волков", FirstName: "Андрей", MiddleName: "Викторович"}},
	{"admin-b@example.test", model.Name{LastName: "Морозова", FirstName: "Елена", MiddleName: "Игоревна"}},
	{"teacher-b@example.test", model.Name{LastName: "Громов", FirstName: "Сергей", MiddleName: "Викторович"}},
	{"teacher@example.test", model.Name{LastName: "Смирнов", FirstName: "Алексей", MiddleName: "Николаевич"}},
}

// Seed заполняет локальную базу один раз и сохраняет последующие изменения назначений.
func Seed(ctx context.Context, tx pgx.Tx, password string) error {
	marker, err := tx.Exec(ctx, `INSERT INTO demo_seed_runs(name) VALUES ('administration-v1') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if marker.RowsAffected() == 0 {
		for _, user := range testUsers {
			if err := fillMissingName(ctx, tx, user.email, user.name); err != nil {
				return err
			}
		}
		return nil
	}
	if err := account.ValidateNewPassword(password); err != nil {
		return err
	}
	for _, user := range testUsers {
		if err := ensureTestUser(ctx, tx, user.email, password, user.name); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, fixturesSQL)
	return err
}

func ensureTestUser(ctx context.Context, tx pgx.Tx, email, password string, name model.Name) error {
	inserted, err := tx.Exec(ctx, `INSERT INTO users (email,password_hash,first_name,last_name,middle_name) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (email) DO NOTHING`, email, account.HashPassword(password), name.FirstName, name.LastName, name.MiddleName)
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
	return fillMissingName(ctx, tx, email, name)
}

func fillMissingName(ctx context.Context, tx pgx.Tx, email string, name model.Name) error {
	_, err := tx.Exec(ctx, `UPDATE users SET first_name=$2,last_name=$3,middle_name=$4
		WHERE email=$1 AND first_name='' AND last_name=''`, email, name.FirstName, name.LastName, name.MiddleName)
	return err
}
