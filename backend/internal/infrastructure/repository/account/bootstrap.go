package account

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	admin "github.com/letsssgooo/StudApp/internal/entity/administration"
)

var ErrInstitutionExists = errors.New("an institution already exists")

func (r *Repository) CreateFirstAdmin(ctx context.Context, email, passwordHash, institution string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Только один запуск может создать первое заведение.
		if _, err := tx.Exec(ctx, "LOCK TABLE institutions IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		var initialized bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM institutions)").Scan(&initialized); err != nil {
			return err
		}
		if initialized {
			return ErrInstitutionExists
		}
		userID, err := InsertUser(ctx, tx, email, passwordHash, model.Name{})
		if err != nil {
			return err
		}
		var institutionID int64
		if err := tx.QueryRow(ctx, "INSERT INTO institutions (name) VALUES ($1) RETURNING id", institution).Scan(&institutionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO institution_members (institution_id, user_id) VALUES ($1, $2)", institutionID, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO role_assignments (institution_id, user_id, role) VALUES ($1, $2, $3)", institutionID, userID, admin.Admin)
		return err
	})
}
