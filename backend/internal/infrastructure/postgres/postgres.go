package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	startupTimeout = 5 * time.Second

	sqlStateInvalidPassword                   = "28P01"
	sqlStateInvalidAuthorizationSpecification = "28000"
)

func New(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	startupContext, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	database, err := pgxpool.New(startupContext, databaseURL)
	if err != nil {
		// Ошибка драйвера может содержать строку подключения и пароль.
		return nil, errors.New("invalid PostgreSQL connection settings")
	}
	if err := database.Ping(startupContext); err != nil {
		database.Close()
		if startupContext.Err() != nil {
			return nil, fmt.Errorf("PostgreSQL startup check failed: %w", startupContext.Err())
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) {
			if postgresError.Code == sqlStateInvalidPassword ||
				postgresError.Code == sqlStateInvalidAuthorizationSpecification {
				return nil, errors.New("PostgreSQL authentication failed")
			}
			return nil, fmt.Errorf("PostgreSQL rejected connection (SQLSTATE %s)", postgresError.Code)
		}
		return nil, errors.New("PostgreSQL connection failed")
	}
	return database, nil
}
