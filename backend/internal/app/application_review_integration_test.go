package app

import (
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"os"
	"slices"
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

func TestApplicationReviewWorkflow(t *testing.T) {
	db := administrationDatabase(t)
	repo := adminRepo.New(db)
	accounts := account.New(accountRepo.New(db), repo, time.Hour)
	mux := http.NewServeMux()
	const root = "/api/administration"
	mux.Handle(accountPath+"/", http.StripPrefix(accountPath, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes()))
	mux.Handle(root+"/", http.StripPrefix(root, adminHTTP.New(accounts, repo, testOrigin).Routes()))
	guest := adminClient{t: t, handler: mux}
	admin := guest.login("admin@example.test")
	teacher := guest.login("teacher@example.test")
	otherAdmin := guest.login("admin-b@example.test")
	a := admin.selectInstitution("Заведение А")
	b := otherAdmin.selectInstitution("Заведение Б")
	queue := fmt.Sprintf("%s/institutions/%d/applications", root, a)
	queueB := fmt.Sprintf("%s/institutions/%d/applications", root, b)
	own := root + "/applications"
	var groups []adminModel.Group
	admin.request("GET", fmt.Sprintf("%s/institutions/%d/groups", root, a), "", 200, &groups)
	g := groups[0]
	var teacherSession accountModel.Session
	teacher.request("GET", accountPath+"/session", "", 200, &teacherSession)
	teacherID := teacherSession.User.ID
	reviewerPath := fmt.Sprintf("%s/institutions/%d/groups/%d/application-reviewers", root, a, g.ID)
	teacher.request("GET", queue, "", 403, nil)
	admin.request("PUT", reviewerPath, fmt.Sprintf(`{"userIds":[%d]}`, teacherID), 204, nil)
	var reviewers adminModel.ReviewerPage
	admin.request("GET", reviewerPath+"?q=Смирнов", "", 200, &reviewers)
	if len(reviewers.Selected) != 1 || len(reviewers.Items) != 1 {
		t.Fatal(reviewers)
	}
	applicant := guest.login("empty@example.test")
	body := fmt.Sprintf(`{"institutionId":%d,"role":"student","groupId":%d}`, a, g.ID)
	applicant.request("POST", own, body, 201, nil)
	applicant.request("POST", own, body, 409, nil)
	applicant.request("POST", own, fmt.Sprintf(`{"institutionId":%d,"role":"admin","position":"Декан"}`, b), 409, nil)
	admin.request("POST", fmt.Sprintf("%s/institutions/%d/members", root, a), `{"email":"empty@example.test"}`, 409, nil)
	var page adminModel.ApplicationPage
	teacher.request("GET", queue+"?status=pending&q=Орлов", "", 200, &page)
	if page.PendingCount != 1 || len(page.Items) != 1 || !page.Items[0].GroupRouted {
		t.Fatal(page)
	}
	app := page.Items[0]
	path := fmt.Sprintf("%s/%d", queue, app.ID)
	otherAdmin.request("GET", fmt.Sprintf("%s/%d", queueB, app.ID), "", 404, nil)
	applicant.request("GET", path, "", 403, nil)
	var candidates []adminModel.ApplicationReviewer
	admin.request("GET", path+"/reviewers?q=Смирнов", "", 200, &candidates)
	if len(candidates) != 1 || candidates[0].ID != teacherID {
		t.Fatal(candidates)
	}
	admin.request("PUT", path+"/reviewer", fmt.Sprintf(`{"version":%d,"reviewerId":%d}`, app.Version, teacherID), 204, nil)
	teacher.request("GET", path, "", 200, &app)
	if app.AssignedReviewer == nil || app.AssignedReviewer.ID != teacherID {
		t.Fatal(app)
	}
	decision := func(a adminModel.Application, status, comment string) string {
		return fmt.Sprintf(`{"status":%q,"comment":%q,"version":%d,"nameVersion":%d}`, status, comment, a.Version, a.Applicant.NameVersion)
	}
	applicant.request("PUT", accountPath+"/profile", `{"firstName":"Дмитрий","lastName":"Новый","middleName":"Павлович"}`, 204, nil)
	teacher.request("POST", path+"/decision", decision(app, "approved", ""), 409, nil)
	teacher.request("GET", path, "", 200, &app)
	if app.Applicant.LastName != "Новый" {
		t.Fatal(app.Applicant)
	}
	teacher.request("POST", path+"/decision", decision(app, "rejected", ""), 400, nil)
	teacher.request("POST", path+"/decision", decision(app, "rejected", "Уточните группу"), 204, nil)
	var history []adminModel.Application
	applicant.request("GET", own, "", 200, &history)
	if len(history) != 1 || history[0].Status != "rejected" || history[0].ReviewComment != "Уточните группу" {
		t.Fatal(history)
	}
	applicant.request("POST", own, body, 201, nil)
	applicant.request("GET", own, "", 200, &history)
	app = history[0]
	path = fmt.Sprintf("%s/%d", queue, app.ID)
	ownPath := fmt.Sprintf("%s/%d", own, app.ID)
	applicant.request("PUT", ownPath, fmt.Sprintf(`{"institutionId":%d,"role":"student","groupId":%d,"version":%d}`, a, g.ID, app.Version), 204, nil)
	teacher.request("POST", path+"/decision", decision(app, "approved", ""), 409, nil)
	teacher.request("GET", path, "", 200, &app)
	teacher.request("POST", path+"/decision", decision(app, "approved", ""), 204, nil)
	teacher.request("POST", path+"/decision", decision(app, "approved", ""), 409, nil)
	var session accountModel.Session
	applicant.request("GET", accountPath+"/session", "", 200, &session)
	if session.CurrentInstitution == nil || session.CurrentInstitution.ID != a || !slices.Contains(session.Roles, "Студент") || !slices.Contains(session.Groups, g.Name) {
		t.Fatal(session)
	}
	var newGroup adminModel.Group
	admin.request("POST", fmt.Sprintf("%s/institutions/%d/groups", root, a), `{"name":"ПМИ248"}`, 201, &newGroup)
	groupBody := fmt.Sprintf(`{"kind":"group_change","institutionId":%d,"role":"student","groupId":%d,"sourceGroupId":%d}`, a, newGroup.ID, g.ID)
	applicant.request("POST", own, groupBody, 201, nil)
	applicant.request("GET", own, "", 200, &history)
	app = history[0]
	path = fmt.Sprintf("%s/%d", queue, app.ID)
	teacher.request("GET", path, "", 404, nil)
	admin.request("POST", path+"/decision", decision(app, "approved", ""), 204, nil)
	applicant.request("GET", accountPath+"/session", "", 200, &session)
	if !slices.Equal(session.Groups, []string{newGroup.Name}) {
		t.Fatal(session)
	}
	transfer := fmt.Sprintf(`{"kind":"institution_change","institutionId":%d,"role":"admin","position":"Методист"}`, b)
	applicant.request("POST", own, transfer, 201, nil)
	applicant.request("GET", own, "", 200, &history)
	app = history[0]
	applicant.request("GET", accountPath+"/session", "", 200, &session)
	if session.CurrentInstitution.ID != a {
		t.Fatal(session)
	}
	otherAdmin.request("POST", fmt.Sprintf("%s/%d/decision", queueB, app.ID), decision(app, "approved", ""), 204, nil)
	applicant.request("GET", accountPath+"/session", "", 200, &session)
	if session.CurrentInstitution == nil || session.CurrentInstitution.ID != b || !slices.Equal(session.Roles, []string{"Администратор"}) {
		t.Fatal(session)
	}
	applicant.request("GET", queue, "", 403, nil)
	// Отзыв заявки и проверка прав после снятия назначения.
	freshEmail := "review-withdraw@example.test"
	guest.request("POST", accountPath+"/register", fmt.Sprintf(`{"email":%q,"password":%q,"firstName":"Иван","lastName":"Петров"}`, freshEmail, fixturePassword), 201, nil)
	fresh := guest.login(freshEmail)
	fresh.request("POST", own, body, 201, nil)
	fresh.request("GET", own, "", 200, &history)
	app = history[0]
	path = fmt.Sprintf("%s/%d", queue, app.ID)
	admin.request("PUT", path+"/reviewer", fmt.Sprintf(`{"version":%d,"reviewerId":%d}`, app.Version, teacherID), 204, nil)
	admin.request("PUT", reviewerPath, `{"userIds":[]}`, 204, nil)
	teacher.request("GET", queue, "", 403, nil)
	app = adminModel.Application{}
	admin.request("GET", path, "", 200, &app)
	if app.AssignedReviewer != nil || app.GroupRouted {
		t.Fatal(app)
	}
	fresh.request("POST", fmt.Sprintf("%s/%d/withdraw", own, app.ID), fmt.Sprintf(`{"version":%d}`, app.Version), 204, nil)
	fresh.request("GET", own, "", 200, &history)
	if history[0].Status != "withdrawn" {
		t.Fatal(history)
	}
}

func TestApplicationMigrationPreservesLegacyData(t *testing.T) {
	db := administrationDatabaseThrough(t, 7)
	ctx := t.Context()
	_, err := db.Exec(ctx, `
 INSERT INTO users(email,password_hash,first_name,last_name) VALUES('student@example.test','test','Максим','Соколов'),('legacy@example.test','test','Анна','Иванова');
 INSERT INTO institutions(name) VALUES ('Заведение А'),('Заведение Б');
 INSERT INTO institution_members VALUES (1,1),(2,1);
 INSERT INTO disciplines(institution_id,name) VALUES(2,'Информатика');
 INSERT INTO role_assignments(institution_id,user_id,role,discipline_id) VALUES(2,1,'teacher',1);
 INSERT INTO lessons(institution_id,discipline_id,teacher_id,starts_at,ends_at) VALUES(2,1,1,now(),now()+interval '1 hour');
 INSERT INTO lesson_events(lesson_id,kind,group_ids,teacher_id,old_start,old_end,new_start,new_end)
 SELECT id,'cancelled',ARRAY[]::bigint[],teacher_id,starts_at,ends_at,starts_at,ends_at FROM lessons;
 INSERT INTO institution_applications(user_id,institution_id,requested_role,position,status) VALUES(2,1,'admin','Методист','needs_clarification');
 `)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/V8__application_review_workflow.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var teacher string
	if err = db.QueryRow(ctx, `SELECT u.email FROM lessons l JOIN lesson_events le ON le.lesson_id=l.id JOIN users u ON u.id=l.teacher_id
 WHERE le.teacher_id=l.teacher_id`).Scan(&teacher); err != nil || teacher != "teacher-b@example.test" {
		t.Fatal(teacher, err)
	}
	var status, reason string
	if err = db.QueryRow(ctx, "SELECT status,review_comment FROM institution_applications").Scan(&status, &reason); err != nil || status != "rejected" || reason == "" {
		t.Fatal(status, reason, err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO institution_members VALUES(2,1)"); err == nil {
		t.Fatal("Второе членство разрешено")
	}
}

func TestApplicationConcurrentDecisionsAndTransfers(t *testing.T) {
	db := administrationDatabase(t)
	config := db.Config()
	config.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx := t.Context()
	repo := adminRepo.New(pool)
	var applicant, admin, adminB, group int64
	if err = pool.QueryRow(ctx, `SELECT (SELECT id FROM users WHERE email='empty@example.test'),(SELECT id FROM users WHERE email='admin@example.test'),
 (SELECT id FROM users WHERE email='admin-b@example.test'),(SELECT id FROM study_groups WHERE name='ПМИ249')`).Scan(&applicant, &admin, &adminB, &group); err != nil {
		t.Fatal(err)
	}
	a := adminModel.Actor{InstitutionID: 1, UserID: admin}
	b := adminModel.Actor{InstitutionID: 2, UserID: adminB}
	create := func(in adminModel.ApplicationInput) error { return repo.CreateApplication(ctx, applicant, in) }
	cat := make(chan error, 2)
	go func() { cat <- create(adminModel.ApplicationInput{InstitutionID: 1, Role: "student", GroupID: &group}) }()
	go func() {
		cat <- create(adminModel.ApplicationInput{InstitutionID: 2, Role: "admin", Position: "Методист"})
	}()
	first, second := <-cat, <-cat
	if !((first == nil && errors.Is(second, adminModel.ErrConflict)) || (second == nil && errors.Is(first, adminModel.ErrConflict))) {
		t.Fatal(first, second)
	}
	apps, err := repo.Applications(ctx, applicant)
	if err != nil || len(apps) != 1 {
		t.Fatal(apps, err)
	}
	app := apps[0]
	actor := a
	if app.Institution.ID == 2 {
		actor = b
	}
	decide := func(status, comment string) error {
		return repo.DecideApplication(ctx, actor, app.ID, adminModel.ApplicationDecision{Status: status, Comment: comment, Version: app.Version, NameVersion: app.Applicant.NameVersion})
	}
	go func() { cat <- decide("approved", "") }()
	go func() { cat <- decide("rejected", "Проверка конкуренции") }()
	first, second = <-cat, <-cat
	if !((first == nil && errors.Is(second, adminModel.ErrConflict)) || (second == nil && errors.Is(first, adminModel.ErrConflict))) {
		t.Fatal(first, second)
	}
	// Единственный администратор не может покинуть старое заведение.
	if err = repo.CreateApplication(ctx, admin, adminModel.ApplicationInput{Kind: "institution_change", InstitutionID: 2, Role: "admin", Position: "Методист"}); err != nil {
		t.Fatal(err)
	}
	apps, err = repo.Applications(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	app = apps[0]
	if err = repo.DecideApplication(ctx, b, app.ID, adminModel.ApplicationDecision{Status: "approved", Version: app.Version, NameVersion: app.Applicant.NameVersion}); !errors.Is(err, adminModel.ErrLastAdministrator) {
		t.Fatal(err)
	}
}

func TestApplicationRoleApprovalAndRollback(t *testing.T) {
	db := administrationDatabase(t)
	ctx := t.Context()
	repo := adminRepo.New(db)
	var admin, teacher, student int64
	if err := db.QueryRow(ctx, `SELECT (SELECT id FROM users WHERE email='admin@example.test'),
 (SELECT id FROM users WHERE email='teacher@example.test'),(SELECT id FROM users WHERE email='student@example.test')`).Scan(&admin, &teacher, &student); err != nil {
		t.Fatal(err)
	}
	actor := adminModel.Actor{InstitutionID: 1, UserID: admin}
	teacherActor := adminModel.Actor{InstitutionID: 1, UserID: teacher}
	var disciplines []int64
	rows, err := db.Query(ctx, "SELECT id FROM disciplines WHERE institution_id=1 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	disciplines, err = pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	createUser := func(email string) int64 {
		var id int64
		if err := db.QueryRow(ctx, "INSERT INTO users(email,password_hash,first_name,last_name) VALUES($1,'test','Иван','Тестов') RETURNING id", email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	applicant := createUser("teacher-approval@example.test")
	if err = repo.CreateApplication(ctx, applicant, adminModel.ApplicationInput{InstitutionID: 1, Role: "teacher", DisciplineIDs: disciplines}); err != nil {
		t.Fatal(err)
	}
	apps, err := repo.Applications(ctx, applicant)
	if err != nil {
		t.Fatal(err)
	}
	a := apps[0]
	decision := adminModel.ApplicationDecision{Status: "approved", Version: a.Version, NameVersion: a.Applicant.NameVersion}
	if err = repo.DecideApplication(ctx, teacherActor, a.ID, decision); !errors.Is(err, adminModel.ErrForbidden) {
		t.Fatal(err)
	}
	// Проверяем откат членства при ошибке выдачи роли.
	_, err = db.Exec(ctx, `CREATE FUNCTION refuse_teacher() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.role='teacher' THEN RAISE EXCEPTION 'test rollback'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER test_rollback BEFORE INSERT ON role_assignments FOR EACH ROW EXECUTE FUNCTION refuse_teacher()`)
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.DecideApplication(ctx, actor, a.ID, decision); err == nil {
		t.Fatal("Ожидалась ошибка транзакции")
	}
	var count int
	if err = db.QueryRow(ctx, "SELECT count(*) FROM institution_members WHERE user_id=$1", applicant).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	apps, err = repo.Applications(ctx, applicant)
	if err != nil || apps[0].Status != "pending" || apps[0].Version != a.Version {
		t.Fatal(apps, err)
	}
	if _, err = db.Exec(ctx, "DROP TRIGGER test_rollback ON role_assignments"); err != nil {
		t.Fatal(err)
	}
	if err = repo.DecideApplication(ctx, actor, a.ID, decision); err != nil {
		t.Fatal(err)
	}
	roles, err := repo.ListRoles(ctx, actor, applicant)
	if err != nil || len(roles) != 2 {
		t.Fatal(roles, err)
	}
	for _, role := range roles {
		if role.Name != "teacher" || role.DisciplineID == nil {
			t.Fatal(role)
		}
	}
	if err = repo.SetRole(ctx, actor, applicant, adminModel.Role{Name: "assistant", DisciplineID: &disciplines[0]}, true); !errors.Is(err, adminModel.ErrConflict) {
		t.Fatal(err)
	}
	// Роль ассистента сохраняется при смене группы и снимается при отзыве последней роли студента.
	if err = repo.SetRole(ctx, actor, student, adminModel.Role{Name: "assistant", DisciplineID: &disciplines[0]}, true); err != nil {
		t.Fatal(err)
	}
	var source int64
	if err = db.QueryRow(ctx, "SELECT id FROM study_groups WHERE name='ПМИ249'").Scan(&source); err != nil {
		t.Fatal(err)
	}
	next, err := repo.CreateGroup(ctx, actor, "ПМИ248")
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateApplication(ctx, student, adminModel.ApplicationInput{Kind: "group_change", InstitutionID: 1, Role: "student", SourceGroupID: &source, GroupID: &next.ID}); err != nil {
		t.Fatal(err)
	}
	apps, err = repo.Applications(ctx, student)
	if err != nil {
		t.Fatal(err)
	}
	a = apps[0]
	if err = repo.DecideApplication(ctx, actor, a.ID, adminModel.ApplicationDecision{Status: "approved", Version: a.Version, NameVersion: a.Applicant.NameVersion}); err != nil {
		t.Fatal(err)
	}
	roles, err = repo.ListRoles(ctx, actor, student)
	if err != nil || len(roles) != 2 {
		t.Fatal(roles, err)
	}
	if err = repo.SetRole(ctx, actor, student, adminModel.Role{Name: "student", GroupID: &next.ID}, false); err != nil {
		t.Fatal(err)
	}
	roles, err = repo.ListRoles(ctx, actor, student)
	if err != nil || len(roles) != 0 {
		t.Fatal(roles, err)
	}
	administrator := createUser("admin-approval@example.test")
	if err = repo.CreateApplication(ctx, administrator, adminModel.ApplicationInput{InstitutionID: 1, Role: "admin", Position: "Методист"}); err != nil {
		t.Fatal(err)
	}
	apps, err = repo.Applications(ctx, administrator)
	if err != nil {
		t.Fatal(err)
	}
	a = apps[0]
	if err = repo.DecideApplication(ctx, actor, a.ID, adminModel.ApplicationDecision{Status: "approved", Version: a.Version, NameVersion: a.Applicant.NameVersion}); err != nil {
		t.Fatal(err)
	}
	roles, err = repo.ListRoles(ctx, actor, administrator)
	if err != nil || len(roles) != 1 || roles[0].Name != "admin" {
		t.Fatal(roles, err)
	}
}

func TestApplicationQueuePaginationAndFilters(t *testing.T) {
	db := administrationDatabase(t)
	ctx := t.Context()
	repo := adminRepo.New(db)
	var admin, teacher, student, group int64
	if err := db.QueryRow(ctx, `SELECT (SELECT id FROM users WHERE email='admin@example.test'),(SELECT id FROM users WHERE email='teacher@example.test'),
 (SELECT id FROM users WHERE email='student@example.test'),(SELECT id FROM study_groups WHERE name='ПМИ249')`).Scan(&admin, &teacher, &student, &group); err != nil {
		t.Fatal(err)
	}
	actor := adminModel.Actor{InstitutionID: 1, UserID: admin}
	teacherActor := adminModel.Actor{InstitutionID: 1, UserID: teacher}
	if err := repo.SetGroupReviewers(ctx, actor, group, []int64{student}); !errors.Is(err, adminModel.ErrForbidden) {
		t.Fatal(err)
	}
	if err := repo.SetGroupReviewers(ctx, actor, group, []int64{admin, teacher}); err != nil {
		t.Fatal(err)
	}
	other, err := repo.CreateGroup(ctx, actor, "ЭАД248")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 17; i++ {
		var user int64
		if err = db.QueryRow(ctx, "INSERT INTO users(email,password_hash,first_name,last_name) VALUES($1,'test','Иван','Очередь') RETURNING id", fmt.Sprintf("queue-%02d@example.test", i)).Scan(&user); err != nil {
			t.Fatal(err)
		}
		target := group
		if i == 17 {
			target = other.ID
		}
		if err = repo.CreateApplication(ctx, user, adminModel.ApplicationInput{InstitutionID: 1, Role: "student", GroupID: &target}); err != nil {
			t.Fatal(err)
		}
	}
	f := adminModel.ApplicationFilter{Status: "pending", Role: "student", Query: "Очередь"}
	page, err := repo.ReviewApplications(ctx, actor, f)
	if err != nil || len(page.Items) != 15 || page.NextAfter == nil || page.PendingCount != 17 {
		t.Fatal(page, err)
	}
	f.After = *page.NextAfter
	rest, err := repo.ReviewApplications(ctx, actor, f)
	if err != nil || len(rest.Items) != 2 || rest.NextAfter != nil {
		t.Fatal(rest, err)
	}
	f.After = 0
	page, err = repo.ReviewApplications(ctx, teacherActor, f)
	if err != nil || page.PendingCount != 16 || len(page.Items) != 15 {
		t.Fatal(page, err)
	}
	selected := page.Items[0]
	if err = repo.AssignApplication(ctx, actor, selected.ID, selected.Version, &teacher); err != nil {
		t.Fatal(err)
	}
	f.ReviewerID = teacher
	page, err = repo.ReviewApplications(ctx, actor, f)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != selected.ID {
		t.Fatal(page, err)
	}
	if err = repo.AssignApplication(ctx, actor, selected.ID, page.Items[0].Version, nil); err != nil {
		t.Fatal(err)
	}
	page, err = repo.ReviewApplications(ctx, actor, f)
	if err != nil || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
	f.ReviewerID = 0
	f.GroupID = other.ID
	page, err = repo.ReviewApplications(ctx, teacherActor, f)
	if err != nil || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
}
