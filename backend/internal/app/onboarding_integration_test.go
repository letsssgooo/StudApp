package app

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	accountModel "github.com/letsssgooo/StudApp/internal/entity/account"
	adminModel "github.com/letsssgooo/StudApp/internal/entity/administration"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	adminHTTP "github.com/letsssgooo/StudApp/internal/handlers/administration"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

func TestRegistrationOnboarding(t *testing.T) {
	db := administrationDatabase(t)
	var missingNames int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM users WHERE first_name='' OR last_name='' OR middle_name=''`).Scan(&missingNames); err != nil || missingNames != 0 {
		t.Fatalf("Тестовые пользователи без ФИО: %d, ошибка: %v", missingNames, err)
	}
	// В тестовой базе воспроизводим старую учетную запись, созданную до появления ФИО.
	if _, err := db.Exec(t.Context(), `UPDATE users SET first_name='',last_name='',middle_name='' WHERE email='empty@example.test'`); err != nil {
		t.Fatal(err)
	}
	admin := adminRepo.New(db)
	accounts := account.New(accountRepo.New(db), admin, time.Hour)
	router := http.NewServeMux()
	router.Handle(accountPath+"/", http.StripPrefix(accountPath, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes()))
	const path = "/api/administration"
	router.Handle(path+"/", http.StripPrefix(path, adminHTTP.New(accounts, admin, testOrigin).Routes()))
	guest := adminClient{t: t, handler: router}
	guest.request("GET", path+"/catalog/institutions", "", 401, nil)
	guest.request("POST", path+"/applications", `{"institutionId":1,"role":"admin"}`, 401, nil)
	guest.request("PUT", accountPath+"/registration/name", `{"firstName":"Иван","lastName":"Иванов"}`, 401, nil)
	legacy := guest.login("empty@example.test")
	legacy.request("PUT", accountPath+"/registration/name", `{"firstName":"Иван"}`, 400, nil)
	const legacyName = `{"firstName":"Иван","lastName":"Иванов"}`
	legacy.request("PUT", accountPath+"/registration/name", legacyName, 204, nil)
	legacy.request("PUT", accountPath+"/registration/name", legacyName, 204, nil)
	legacy.request("PUT", accountPath+"/registration/name", `{"firstName":"Другое","lastName":"Иванов"}`, 409, nil)
	var legacySession accountModel.Session
	legacy.request("GET", accountPath+"/session", "", 200, &legacySession)
	if legacySession.User.FirstName != "Иван" || legacySession.User.LastName != "Иванов" || len(legacySession.Institutions) != 0 {
		t.Fatal(legacySession)
	}

	register := func(email string) adminClient {
		body := fmt.Sprintf(`{"email":%q,"password":%q,"firstName":" Иван ","lastName":" Барбашин ","middleName":" Андреевич "}`, email, fixturePassword)
		guest.request("POST", accountPath+"/register", body, 201, nil)
		client := guest.login(email)
		var session accountModel.Session
		client.request("GET", accountPath+"/session", "", 200, &session)
		if session.User.FirstName != "Иван" || session.User.LastName != "Барбашин" || session.User.MiddleName != "Андреевич" || len(session.Institutions) != 0 || len(session.Roles) != 0 {
			t.Fatal(session)
		}
		return client
	}
	student := register("onboarding-student@example.test")
	var institutions []accountModel.Institution
	student.request("GET", path+"/catalog/institutions", "", 200, &institutions)
	if len(institutions) != 2 {
		t.Fatal(institutions)
	}
	a, b := institutions[0], institutions[1]
	var groups []adminModel.Group
	student.request("GET", fmt.Sprintf("%s/catalog/institutions/%d/groups?q=249", path, a.ID), "", 200, &groups)
	if len(groups) != 1 || groups[0].Name != "ПМИ249" {
		t.Fatal(groups)
	}
	var disciplines, foreignDisciplines []adminModel.Discipline
	student.request("GET", fmt.Sprintf("%s/catalog/institutions/%d/disciplines", path, a.ID), "", 200, &disciplines)
	student.request("GET", fmt.Sprintf("%s/catalog/institutions/%d/disciplines", path, b.ID), "", 200, &foreignDisciplines)
	if len(disciplines) != 2 || len(foreignDisciplines) != 1 {
		t.Fatal(disciplines, foreignDisciplines)
	}
	applicationPath := path + "/applications"
	student.request("GET", applicationPath, "", 200, nil)
	student.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"assistant"}`, a.ID), 400, nil)
	student.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"student"}`, a.ID), 400, nil)
	student.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"student","groupId":%d}`, b.ID, groups[0].ID), 404, nil)
	body := fmt.Sprintf(`{"institutionId":%d,"role":"student","groupId":%d}`, a.ID, groups[0].ID)
	student.request("POST", applicationPath, body, 201, nil)
	student.request("POST", applicationPath, body, 409, nil)
	student.request("PUT", accountPath+"/session/institution", fmt.Sprintf(`{"institutionId":%d}`, a.ID), 403, nil)
	student.request("GET", fmt.Sprintf("%s/institutions/%d/groups", path, a.ID), "", 403, nil)
	var applications []adminModel.Application
	guest.login("onboarding-student@example.test").request("GET", applicationPath, "", 200, &applications)
	if len(applications) != 1 || applications[0].Role != adminModel.Student || applications[0].Status != adminModel.ApplicationPending || applications[0].Group == nil || applications[0].Group.ID != groups[0].ID || applications[0].Institution.ID != a.ID {
		t.Fatal(applications)
	}

	teacher := register("onboarding-teacher@example.test")
	teacher.request("GET", applicationPath, "", 200, &applications)
	if len(applications) != 0 {
		t.Fatal("Пользователь получил чужие заявки", applications)
	}
	teacher.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"teacher","disciplineIds":[%d]}`, a.ID, foreignDisciplines[0].ID), 404, nil)
	teacher.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"teacher","disciplineIds":[%d,%d]}`, a.ID, disciplines[0].ID, disciplines[0].ID), 400, nil)
	teacher.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"teacher","disciplineIds":[%d,%d]}`, a.ID, disciplines[0].ID, disciplines[1].ID), 201, nil)
	teacher.request("GET", applicationPath, "", 200, &applications)
	if len(applications) != 1 || len(applications[0].Disciplines) != 2 || applications[0].Role != adminModel.Teacher {
		t.Fatal(applications)
	}

	administrator := register("onboarding-admin@example.test")
	administrator.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"admin"}`, a.ID), 400, nil)
	administrator.request("POST", applicationPath, fmt.Sprintf(`{"institutionId":%d,"role":"admin","position":"Методист","comment":"Проверка"}`, a.ID), 201, nil)
	administrator.request("GET", applicationPath, "", 200, &applications)
	if len(applications) != 1 || applications[0].Position != "Методист" || applications[0].Role != adminModel.Admin {
		t.Fatal(applications)
	}
	var memberships, roles int
	if err := db.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM institution_members m JOIN users u ON u.id=m.user_id WHERE u.email LIKE 'onboarding-%'),
		(SELECT count(*) FROM role_assignments a JOIN users u ON u.id=a.user_id WHERE u.email LIKE 'onboarding-%')`).Scan(&memberships, &roles); err != nil {
		t.Fatal(err)
	}
	if memberships != 0 || roles != 0 {
		t.Fatal("Заявка предоставила учебный доступ", memberships, roles)
	}
}
