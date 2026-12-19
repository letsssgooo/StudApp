package account

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	repository "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
)

type testMemberships struct{ list []model.Membership }

func (m *testMemberships) Memberships(context.Context, pgx.Tx, model.User) ([]model.Membership, error) {
	return m.list, nil
}

func TestPasswordStorage(t *testing.T) {
	const password = "sample-password"
	a, b := HashPassword(password), HashPassword(password)
	if a == b || !PasswordMatches(password, a) || PasswordMatches("wrong", a) || PasswordMatches(password, "") {
		t.Fatal("проверка хеширования не прошла")
	}
}

func TestSessionReflectsMemberships(t *testing.T) {
	a, b := model.Institution{ID: 1, Name: "А"}, model.Institution{ID: 2, Name: "Б"}
	user := model.User{ID: 1}
	rows := []model.Membership{{Institution: a, Roles: []string{"Студент"}, Groups: []string{"ПМИ249"}}, {Institution: b, Roles: []string{"Преподаватель"}}}
	id := b.ID
	selected := buildSession(user, rows, &id)
	if selected.CurrentInstitution.ID != id || len(selected.Roles) != 1 || selected.Roles[0] != "Преподаватель" || len(selected.Groups) != 0 {
		t.Fatal("роли заведения не совпадают")
	}
	revoked := buildSession(user, rows[:1], &id)
	if revoked.CurrentInstitution != nil || len(revoked.Roles) != 0 || len(revoked.Groups) != 0 || len(revoked.Institutions) != 1 {
		t.Fatal("удаленное членство осталось доступным")
	}
	selected = buildSession(user, rows, &a.ID)
	if len(selected.Groups) != 1 || selected.Groups[0] != "ПМИ249" {
		t.Fatal("группы выбранного заведения не совпадают")
	}
}

// При заданном ACCOUNT_TEST_DATABASE_URL проверяем миграцию V1 -> V2 и полный цикл сессии в отдельной схеме.
func TestPostgresAccount(t *testing.T) {
	dsn := os.Getenv("ACCOUNT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("задайте ACCOUNT_TEST_DATABASE_URL для проверки с PostgreSQL")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("неверный ACCOUNT_TEST_DATABASE_URL")
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "studapp_test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	migrate := func(file string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join("..", "..", "..", "migrations", file))
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	migrate("V1__create_users.sql")
	exec("INSERT INTO users DEFAULT VALUES")
	migrate("V2__account_sessions.sql")
	migrate("V3__administration.sql")
	migrate("V4__schedule.sql")
	migrate("V5__account_names.sql")
	migrate("V6__institution_applications.sql")
	migrate("V7__lesson_details_and_slots.sql")
	migrate("V8__application_review_workflow.sql")
	var legacy int64
	if err = db.QueryRow(ctx, "SELECT id FROM users WHERE email IS NULL").Scan(&legacy); err != nil || legacy != 1 {
		t.Fatal("запись V1 не сохранилась", err)
	}
	const email = "user@example.test"
	hash := HashPassword("pass")
	exec("INSERT INTO users(email,password_hash) VALUES ($1,$2)", email, hash)
	if _, err = db.Exec(ctx, "INSERT INTO users(email,password_hash) VALUES ($1,$2)", email, hash); err == nil {
		t.Fatal("разрешен дубликат email")
	}
	a, b := model.Institution{ID: 1, Name: "А"}, model.Institution{ID: 2, Name: "Б"}
	members := &testMemberships{[]model.Membership{{Institution: a, Roles: []string{"Студент"}}, {Institution: b, Roles: []string{"Преподаватель"}}}}
	s := New(repository.New(db), members, time.Hour)
	for _, invalid := range []string{"user@example.test", "unknown@example.test"} {
		if _, err = s.Login(ctx, invalid, "wrong", ""); !errors.Is(err, ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	token, err := s.Login(ctx, " USER@example.TEST ", "pass", "")
	if err != nil {
		t.Fatal(err)
	}
	session := func(id *int64, want error) model.Session {
		t.Helper()
		res, err := s.Session(ctx, token, id)
		if !errors.Is(err, want) {
			t.Fatalf("session: %v, ожидалось %v", err, want)
		}
		return res
	}
	if v := session(nil, nil); v.CurrentInstitution != nil || len(v.Institutions) != 2 {
		t.Fatal("неверное начальное состояние")
	}
	session(&b.ID, nil)
	foreign := int64(3)
	session(&foreign, ErrForbidden)
	if v := session(nil, nil); v.CurrentInstitution.ID != b.ID {
		t.Fatal("отклоненный выбор изменил сессию")
	}
	members.list[1].Roles = nil
	if v := session(nil, nil); len(v.Roles) != 0 {
		t.Fatal("отозванная роль доступна")
	}
	members.list = members.list[:1]
	if v := session(nil, nil); v.CurrentInstitution == nil || v.CurrentInstitution.ID != a.ID || len(v.Institutions) != 1 {
		t.Fatal("отозванное членство доступно")
	}
	session(&b.ID, ErrForbidden)
	session(&a.ID, nil)
	exec("UPDATE account_sessions SET expires_at = now() - interval '1 second'")
	session(nil, ErrUnauthorized)
	token, err = s.Login(ctx, email, "pass", token)
	if err != nil {
		t.Fatal(err)
	}
	oldToken := token
	token, err = s.Login(ctx, email, "pass", oldToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Session(ctx, oldToken, nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("старая сессия продолжает действовать")
	}
	if err = s.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	session(nil, ErrUnauthorized)
	if err = s.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
}
