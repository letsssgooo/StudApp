package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/letsssgooo/StudApp/internal/config"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	adminModel "github.com/letsssgooo/StudApp/internal/entity/administration"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	adminHTTP "github.com/letsssgooo/StudApp/internal/handlers/administration"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	"github.com/letsssgooo/StudApp/internal/services/account"
	fixtureAccounts "github.com/letsssgooo/StudApp/internal/testfixtures/accounts"
)

const (
	testOrigin      = "https://studapp.test"
	fixturePassword = "integration-test-password"
	accountPath     = "/api/account"
)

func administrationDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedAdministrationDatabase(t)
	seedAdministration(t, pool)
	return pool
}

func migratedAdministrationDatabase(t *testing.T) *pgxpool.Pool {
	return administrationDatabaseThrough(t, 9)
}

func administrationDatabaseThrough(t *testing.T, lastVersion int) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("ACCOUNT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Для проверки нужен ACCOUNT_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("Неверные параметры тестовой БД")
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	name := fmt.Sprintf("admin_test_%d", time.Now().UnixNano())
	schema := pgx.Identifier{name}.Sanitize()
	if _, err = db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	local := cfg.Copy()
	local.ConnConfig.RuntimeParams["search_path"] = name
	// Единственное соединение также проверяет чтение членств внутри транзакции сессии.
	local.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, local)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for version := 1; version <= lastVersion; version++ {
		files, err := filepath.Glob(fmt.Sprintf("../../migrations/V%d__*.sql", version))
		if err != nil || len(files) != 1 {
			t.Fatalf("миграция V%d: %v, %v", version, files, err)
		}
		sql, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

func seedAdministration(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), db, func(tx pgx.Tx) error {
		return fixtureAccounts.Seed(t.Context(), tx, fixturePassword)
	}); err != nil {
		t.Fatal(err)
	}
}

type adminClient struct {
	t       *testing.T
	handler http.Handler
	cookie  *http.Cookie
}

func (c adminClient) request(method, path, body string, status int, result any) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Origin", testOrigin)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	response := httptest.NewRecorder()
	c.handler.ServeHTTP(response, req)
	if response.Code != status {
		c.t.Fatalf("%s %s: получен %d, ожидался %d (%s)", method, path, response.Code, status, response.Body.String())
	}
	if result != nil {
		if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
			c.t.Fatal(err)
		}
	}
	return response
}

func (c adminClient) login(email string) adminClient {
	c.t.Helper()
	response := c.request("POST", accountPath+"/login", fmt.Sprintf(`{"email":%q,"password":%q}`, email, fixturePassword), 204, nil)
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		c.t.Fatal("Ожидалась сессионная cookie")
	}
	c.cookie = cookies[0]
	return c
}
func (c adminClient) selectInstitution(name string) int64 {
	c.t.Helper()
	var session model.Session
	c.request("GET", accountPath+"/session", "", 200, &session)
	for _, institution := range session.Institutions {
		if institution.Name == name {
			c.request("PUT", accountPath+"/session/institution", fmt.Sprintf(`{"institutionId":%d}`, institution.ID), 200, &session)
			return institution.ID
		}
	}
	c.t.Fatalf("Нет членства в %s", name)
	return 0
}

func TestAdministrationHTTP(t *testing.T) {
	db := administrationDatabase(t)
	repo := adminRepo.New(db)
	accounts := account.New(accountRepo.New(db), repo, time.Hour)
	auth := accountHTTP.New(accounts, time.Hour, true, testOrigin)
	adminHandler := adminHTTP.New(accounts, repo, testOrigin)
	api := New(config.Config{}, db, auth.Routes(), adminHandler.Routes(), http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	guest := adminClient{t: t, handler: api.server.Handler}
	admin := guest.login("admin@example.test")
	adminB := guest.login("admin-b@example.test")
	teacher := guest.login("teacher@example.test")
	student := guest.login("student@example.test")
	a := admin.selectInstitution("Заведение А")
	b := adminB.selectInstitution("Заведение Б")
	teacher.selectInstitution("Заведение А")
	student.selectInstitution("Заведение А")
	path := fmt.Sprintf("/api/administration/institutions/%d", a)
	pathB := fmt.Sprintf("/api/administration/institutions/%d", b)
	search := func(client adminClient, q, scope string, code int) []adminModel.MemberSummary {
		t.Helper()
		var items []adminModel.MemberSummary
		var result any
		if code == 200 {
			result = &items
		}
		client.request("GET", path+"/members/search?scope="+scope+"&q="+url.QueryEscape(q), "", code, result)
		return items
	}
	for _, q := range []string{"Соколов Максим", "максим  сокол", "student@example", "Андреевич student@"} {
		found := search(admin, q, "members", 200)
		if len(found) != 1 || found[0].Email != "student@example.test" || found[0].Name != "Соколов Максим Андреевич" {
			t.Fatal(q, found)
		}
	}
	if found := search(teacher, "Кузнецова", "members", 200); len(found) != 1 || found[0].Email != "single@example.test" {
		t.Fatal(found)
	}
	if found := search(admin, "Орлов", "members", 200); len(found) != 0 {
		t.Fatal(found)
	}
	if found := search(admin, "Орлов", "invite", 200); len(found) != 1 || found[0].Email != "empty@example.test" {
		t.Fatal(found)
	}
	if found := search(admin, "Морозова", "invite", 200); len(found) != 0 {
		t.Fatal(found)
	}
	search(teacher, "Орлов", "invite", 403)
	search(student, "Соколов", "members", 403)
	search(admin, "Соколов", "unknown", 400)
	search(admin, strings.Repeat("x", 601), "members", 400)
	if found := search(admin, strings.Repeat("x", 254), "members", 200); len(found) != 0 {
		t.Fatal(found)
	}
	var subjects []adminModel.Discipline
	teacher.request("GET", path+"/disciplines", "", 200, &subjects)
	var teachers []adminModel.MemberSummary
	admin.request("GET", fmt.Sprintf("%s/members/search?scope=teachers&disciplineId=%d&q=%s", path, subjects[0].ID, url.QueryEscape("Алексей Смирнов")), "", 200, &teachers)
	if len(teachers) != 1 || teachers[0].Email != "teacher@example.test" || teachers[0].Name != "Смирнов Алексей Николаевич" {
		t.Fatal(teachers)
	}
	admin.request("GET", path+"/members/search?scope=teachers&q="+url.QueryEscape("Смирнов"), "", 400, nil)

	guest.request("GET", path+"/groups", "", 401, nil)
	student.request("GET", path+"/groups", "", 403, nil)
	admin.request("GET", pathB+"/groups", "", 403, nil)
	var foreignGroup adminModel.Group
	adminB.request("POST", pathB+"/groups", `{"name":"ИТ-Б"}`, 201, &foreignGroup)
	admin.request("POST", fmt.Sprintf("%s/groups/%d/members", path, foreignGroup.ID), `{"email":"empty@example.test"}`, 404, nil)

	const newMember = `{"email":"empty@example.test"}`
	teacher.request("POST", path+"/members/lookup", newMember, 404, nil)
	var added adminModel.Member
	admin.request("POST", path+"/members", newMember, 200, &added)
	teacher.request("POST", path+"/members/lookup", newMember, 200, &added)
	admin.request("DELETE", fmt.Sprintf("%s/members/%d", path, added.ID), "", 204, nil)
	teacher.request("POST", path+"/members/lookup", newMember, 404, nil)
	var group adminModel.Group
	admin.request("POST", path+"/groups", `{"name":"ИТ-21"}`, 201, &group)
	members := fmt.Sprintf("%s/groups/%d/members", path, group.ID)
	var member adminModel.Member
	for i := 0; i < 2; i++ {
		admin.request("POST", members, `{"email":"student@example.test"}`, 200, &member)
	}
	var roster []adminModel.Member
	admin.request("GET", members, "", 200, &roster)
	if len(roster) != 1 || roster[0].ID != member.ID {
		t.Fatal("Ожидался один участник")
	}
	memberPath := fmt.Sprintf("%s/members/%d", path, member.ID)
	groupRole := fmt.Sprintf(`{"name":"student","groupId":%d}`, group.ID)
	admin.request("PUT", memberPath+"/roles", groupRole, 204, nil)
	var disciplines []adminModel.Discipline
	teacher.request("GET", path+"/disciplines", "", 200, &disciplines)
	if len(disciplines) != 1 || disciplines[0].Name != "Математика" {
		t.Fatalf("Дисциплины преподавателя: %v", disciplines)
	}
	assistantsPath := fmt.Sprintf("%s/disciplines/%d/assistants", path, disciplines[0].ID)
	var assistants []adminModel.MemberSummary
	teacher.request("GET", assistantsPath, "", 200, &assistants)
	if assistants == nil || len(assistants) != 0 {
		t.Fatalf("До назначения ожидался пустой список: %v", assistants)
	}
	assistantRole := fmt.Sprintf(`{"name":"assistant","disciplineId":%d}`, disciplines[0].ID)
	teacher.request("PUT", memberPath+"/roles", assistantRole, 204, nil)
	teacher.request("PUT", memberPath+"/roles", `{"name":"admin"}`, 403, nil)
	var all []adminModel.Discipline
	admin.request("GET", path+"/disciplines", "", 200, &all)
	var otherMember adminModel.Member
	admin.request("POST", path+"/members/lookup", `{"email":"single@example.test"}`, 200, &otherMember)
	for _, d := range all {
		if d.ID != disciplines[0].ID {
			otherRole := fmt.Sprintf(`{"name":"assistant","disciplineId":%d}`, d.ID)
			teacher.request("PUT", memberPath+"/roles", otherRole, 403, nil)
			admin.request("PUT", fmt.Sprintf("%s/members/%d/roles", path, otherMember.ID), otherRole, 204, nil)
			teacher.request("GET", fmt.Sprintf("%s/disciplines/%d/assistants", path, d.ID), "", 403, nil)
		}
	}
	for _, viewer := range []adminClient{teacher, admin} {
		viewer.request("GET", assistantsPath, "", 200, &assistants)
		if len(assistants) != 1 || assistants[0].ID != member.ID || assistants[0].Email != member.Email {
			t.Fatalf("Ожидался ассистент выбранной дисциплины: %v", assistants)
		}
	}
	student.request("GET", assistantsPath, "", 403, nil)
	var session model.Session
	student.request("GET", accountPath+"/session", "", 200, &session)
	if !slices.Contains(session.Roles, "Ассистент") {
		t.Fatalf("Назначение не видно: %v", session.Roles)
	}
	if !slices.Contains(session.Groups, "ПМИ249") || !slices.Contains(session.Groups, group.Name) || len(session.Groups) != 2 {
		t.Fatalf("Группы не соответствуют членству: %v", session.Groups)
	}
	teacher.request("DELETE", fmt.Sprintf("%s/roles?name=assistant&disciplineId=%d", memberPath, disciplines[0].ID), "", 204, nil)
	teacher.request("GET", assistantsPath, "", 200, &assistants)
	if assistants == nil || len(assistants) != 0 {
		t.Fatalf("После снятия роли ожидался пустой список: %v", assistants)
	}
	admin.request("DELETE", fmt.Sprintf("%s/%d", members, member.ID), "", 204, nil)
	var roles []adminModel.Role
	admin.request("GET", memberPath+"/roles", "", 200, &roles)
	for _, role := range roles {
		if role.GroupID != nil && *role.GroupID == group.ID {
			t.Fatal("Роль удаленной связи с группой сохранилась")
		}
	}
	student.request("GET", accountPath+"/session", "", 200, &session)
	if session.CurrentInstitution == nil || slices.Contains(session.Roles, "Ассистент") || !slices.Contains(session.Roles, "Студент") {
		t.Fatalf("Неверные назначения после отзыва: %v", session)
	}
	if len(session.Groups) != 1 || session.Groups[0] != "ПМИ249" {
		t.Fatalf("Удаленная группа осталась в сессии: %v", session.Groups)
	}

	admin.request("GET", path+"/settings", "", 404, nil)
	admin.request("PUT", path+"/settings", "{}", 404, nil)
	admin.request("DELETE", memberPath, "", 204, nil)
	seedAdministration(t, db)
	student.request("GET", accountPath+"/session", "", 200, &session)
	if session.CurrentInstitution != nil || len(session.Institutions) != 0 || len(session.Roles) != 0 {
		t.Fatalf("Отзыв членства: %v", session)
	}
	student.request("PUT", accountPath+"/session/institution", fmt.Sprintf(`{"institutionId":%d}`, a), 403, nil)
	student.request("PUT", accountPath+"/session/institution", fmt.Sprintf(`{"institutionId":%d}`, b), 403, nil)
}
