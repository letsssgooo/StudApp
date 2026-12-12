package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	model "github.com/letsssgooo/StudApp/internal/entity/account"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

func TestRegistrationAndFirstAdmin(t *testing.T) {
	db := migratedAdministrationDatabase(t)
	repo := accountRepo.New(db)
	accounts := account.New(repo, adminRepo.New(db), time.Hour)
	auth := accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes()
	router := http.NewServeMux()
	router.Handle(accountPath+"/", http.StripPrefix(accountPath, auth))
	guest := adminClient{t: t, handler: router}
	const email = "registered@example.test"
	body := func(address, password string) string {
		return fmt.Sprintf(`{"email":%q,"password":%q}`, address, password)
	}

	guest.request("POST", accountPath+"/register", body("invalid", fixturePassword), 400, nil)
	guest.request("POST", accountPath+"/register", body(email, "New-12!"), 400, nil)
	const shortEmail = "eight@example.test"
	const eightCharacters = "New-123!"
	guest.request("POST", accountPath+"/register", body(shortEmail, eightCharacters), 201, nil)
	guest.request("POST", accountPath+"/login", body(shortEmail, eightCharacters), 204, nil)
	for _, status := range []int{201, 409, 409, 409, 409, 429} {
		response := guest.request("POST", accountPath+"/register", body("  REGISTERED@EXAMPLE.TEST  ", fixturePassword), status, nil)
		if len(response.Result().Cookies()) != 0 {
			t.Fatal("Регистрация выдала сессионную cookie")
		}
	}
	var session model.Session
	guest.login(email).request("GET", accountPath+"/session", "", 200, &session)
	if session.User.Email != email || len(session.Institutions) != 0 || len(session.Roles) != 0 {
		t.Fatal(session)
	}

	responses := make(chan int, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			request := httptest.NewRequest("POST", accountPath+"/register", strings.NewReader(body("race@example.test", fixturePassword)))
			request.Header.Set("Origin", testOrigin)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			responses <- response.Code
		}()
	}
	close(start)
	first, second := <-responses, <-responses
	if !((first == 201 && second == 409) || (first == 409 && second == 201)) {
		t.Fatalf("конкурирующие регистрации вернули %d и %d", first, second)
	}

	ctx := t.Context()
	hash := account.HashPassword(fixturePassword)
	if err := repo.CreateFirstAdmin(ctx, email, hash, "Заведение"); !errors.Is(err, accountRepo.ErrEmailTaken) {
		t.Fatalf("занятый email: %v", err)
	}
	if err := repo.CreateFirstAdmin(ctx, "first-admin@example.test", hash, "Заведение"); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateFirstAdmin(ctx, "other-admin@example.test", hash, "Другое заведение"); !errors.Is(err, accountRepo.ErrInstitutionExists) {
		t.Fatalf("повторная инициализация: %v", err)
	}
	admin := guest.login("first-admin@example.test")
	admin.selectInstitution("Заведение")
	admin.request("GET", accountPath+"/session", "", 200, &session)
	if len(session.Roles) != 1 || session.Roles[0] != "Администратор" {
		t.Fatal(session)
	}
	guest.login(email).request("GET", accountPath+"/session", "", 200, &session)
	if len(session.Institutions) != 0 {
		t.Fatal("существующая учетная запись получила членство", session)
	}
}
