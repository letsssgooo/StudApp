package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/letsssgooo/StudApp/internal/infrastructure/postgres"
	repository "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

const (
	setupTimeout             = 30 * time.Second
	maxPasswordInput         = 1024
	maxInstitutionNameLength = 100
)

func main() {
	email := flag.String("email", "", "email первого администратора")
	institution := flag.String("institution", "", "название первого заведения")
	flag.Parse()
	if err := create(*email, *institution); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Первое заведение и администратор созданы")
}

func create(email, institution string) error {
	email, err := account.RegistrationEmail(email)
	if err != nil {
		return errors.New("Укажите корректный email администратора")
	}
	institution = strings.TrimSpace(institution)
	if institution == "" || utf8.RuneCountInString(institution) > maxInstitutionNameLength {
		return errors.New("Укажите название заведения длиной от 1 до 100 символов")
	}
	password, err := io.ReadAll(io.LimitReader(os.Stdin, maxPasswordInput))
	if err != nil || account.ValidateNewPassword(string(password)) != nil {
		return errors.New("Введите пароль длиной от 8 до 128 символов")
	}

	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	db, err := postgres.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	err = repository.New(db).CreateFirstAdmin(ctx, email, account.HashPassword(string(password)), institution)
	switch {
	case errors.Is(err, repository.ErrEmailTaken):
		return errors.New("Email уже зарегистрирован. Укажите другой адрес для первого администратора")
	case errors.Is(err, repository.ErrInstitutionExists):
		return errors.New("В базе уже есть учебное заведение")
	case err != nil:
		return errors.New("Не удалось создать первое заведение и администратора. Проверьте подключение и миграции")
	default:
		return nil
	}
}
