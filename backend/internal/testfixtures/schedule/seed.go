package schedule

import (
	"context"
	_ "embed"
	"github.com/jackc/pgx/v5"
)

//go:embed fixtures.sql
var fixtures string

// Seed запускается после подготовки тестовых пользователей и групп.
func Seed(ctx context.Context, tx pgx.Tx) error {
	result, err := tx.Exec(ctx, "INSERT INTO demo_seed_runs(name) VALUES ('schedule-v1') ON CONFLICT DO NOTHING")
	if err != nil || result.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, fixtures)
	return err
}
