package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/letsssgooo/StudApp/internal/infrastructure/postgres"
	"github.com/letsssgooo/StudApp/internal/services/account"
	fixtureAccounts "github.com/letsssgooo/StudApp/internal/testfixtures/accounts"
	fixtureSchedule "github.com/letsssgooo/StudApp/internal/testfixtures/schedule"
)

const seedTimeout = 30 * time.Second

func main() {
	if err := prepare(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Тестовые данные готовы")
}

func prepare() error {
	password := os.Getenv("TEST_USERS_PASSWORD")
	ctx, cancel := context.WithTimeout(context.Background(), seedTimeout)
	defer cancel()
	db, err := postgres.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := fixtureAccounts.Seed(ctx, tx, password); err != nil {
			if errors.Is(err, account.ErrInvalidPassword) {
				return errors.New("Для новых тестовых записей задайте TEST_USERS_PASSWORD длиной от 8 до 128 символов")
			}
			return errors.New("Не удалось подготовить тестовые учетные записи")
		}
		if err := fixtureSchedule.Seed(ctx, tx); err != nil {
			return errors.New("Не удалось подготовить тестовое расписание")
		}
		if err := fixtureAccounts.SeedApplications(ctx, tx, password); err != nil {
			return fmt.Errorf("Не удалось подготовить тестовые заявки: %w", err)
		}
		return nil
	})
}
