package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/letsssgooo/StudApp/internal/config"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	scheduleHTTP "github.com/letsssgooo/StudApp/internal/handlers/schedule"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	scheduleRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/schedule"
	"github.com/letsssgooo/StudApp/internal/services/account"
	"github.com/letsssgooo/StudApp/internal/services/schedule"
	fixtureSchedule "github.com/letsssgooo/StudApp/internal/testfixtures/schedule"
)

type lessonLinks struct {
	actor    m.Actor
	lessonID int64
}

func (f *lessonLinks) VisibleForLesson(_ context.Context, a m.Actor, id int64) ([]m.Ref, error) {
	if a == f.actor && id == f.lessonID {
		return []m.Ref{{ID: 17, Name: "Опубликовано для группы"}}, nil
	}
	return nil, nil
}

func TestScheduleHTTP(t *testing.T) {
	ctx := t.Context()
	db := administrationDatabase(t)
	migration, err := os.ReadFile("../../migrations/V4__schedule.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return fixtureSchedule.Seed(ctx, tx) }); err != nil {
			t.Fatal(err)
		}
	}
	accounts := account.New(accountRepo.New(db), adminRepo.New(db), time.Hour)
	links := &lessonLinks{}
	lessons := schedule.New(scheduleRepo.New(db), links, nil)
	routes := scheduleHTTP.New(accounts, lessons, testOrigin).Routes()
	api := New(config.Config{}, db, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes(), http.NotFoundHandler(), routes, slog.New(slog.NewTextHandler(io.Discard, nil)))
	guest := adminClient{t: t, handler: api.server.Handler}
	const path = "/api/schedule/lessons"
	const first = path + "?week=2026-12-07"
	const second = path + "?week=2026-12-14"
	guest.request("GET", first, "", 401, nil)
	student := guest.login("student@example.test")
	student.selectInstitution("Заведение А")
	admin := guest.login("admin@example.test")
	a := admin.selectInstitution("Заведение А")
	teacher := guest.login("teacher@example.test")
	teacher.selectInstitution("Заведение А")
	other := guest.login("single@example.test")
	other.selectInstitution("Заведение А")
	var week m.Week
	student.request("GET", first, "", 200, &week)
	if len(week.Lessons) != 1 || week.TimeZone != "Europe/Moscow" || week.WeekStart != "2026-12-07" {
		t.Fatal(week)
	}
	var current m.Week
	zone, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(zone)
	student.request("GET", fmt.Sprintf("%s?institutionId=%d", path, a), "", 200, &current)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	if current.WeekStart != monday.Format(time.DateOnly) {
		t.Fatalf("ожидалась текущая неделя заведения, получено %s", current.WeekStart)
	}
	student.request("GET", fmt.Sprintf("%s&institutionId=%d", first, a+1), "", 403, nil)
	seed := week.Lessons[0]
	seed.Groups = append([]m.Ref(nil), seed.Groups...)
	admin.request("GET", first, "", 200, &week)
	if len(week.Lessons) != 2 {
		t.Fatal(week)
	}
	teacher.request("GET", first, "", 200, &week)
	if len(week.Lessons) != 2 {
		t.Fatal(week)
	}
	student.request("GET", path+"?week=2026-12-08", "", 400, nil)
	original := path + fmt.Sprint("/", seed.ID)
	other.request("GET", original, "", 404, nil)
	student.selectInstitution("Заведение Б")
	student.request("GET", original, "", 404, nil)
	student.request("GET", first, "", 200, &week)
	if len(week.Lessons) != 1 || week.Lessons[0].Discipline.Name != "Информатика" {
		t.Fatal(week)
	}
	student.selectInstitution("Заведение А")
	create := func(group int64, end string) string {
		return fmt.Sprintf(`{"disciplineId":%d,"teacherId":%d,"groupIds":[%d],"startsAt":"2026-12-11T10:00:00+03:00","endsAt":%q}`, seed.Discipline.ID, seed.Teacher.ID, group, end)
	}
	const end = "2026-12-11T11:00:00+03:00"
	student.request("POST", path, create(seed.Groups[0].ID, end), 403, nil)
	admin.request("POST", path, create(seed.Groups[0].ID, "2026-12-11T09:00:00+03:00"), 400, nil)
	admin.request("POST", path, create(999999, end), 400, nil)
	var l m.Lesson
	admin.request("POST", path, create(seed.Groups[0].ID, end), 201, &l)
	link := fmt.Sprintf("%s/%d", path, l.ID)
	var uid int64
	if err := db.QueryRow(ctx, "SELECT id FROM users WHERE email='student@example.test'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	links.actor, links.lessonID = m.Actor{UserID: uid, InstitutionID: a}, l.ID
	var detail m.Detail
	student.request("GET", link, "", 200, &detail)
	if len(detail.Materials) != 1 || len(detail.Assignments) != 0 {
		t.Fatal(detail)
	}
	admin.request("GET", link, "", 200, &detail)
	if len(detail.Materials) != 0 {
		t.Fatal(detail)
	}
	const move = `{"action":"move","startsAt":"2026-12-14T00:00:00+03:00","endsAt":"2026-12-14T01:00:00+03:00"}`
	for range 2 {
		admin.request("PATCH", link, move, 200, nil)
	}
	student.request("GET", first, "", 200, &week)
	if len(week.Lessons) != 1 {
		t.Fatal(week)
	}
	student.request("GET", second, "", 200, &week)
	if len(week.Lessons) != 2 || week.Lessons[0].ID != l.ID {
		t.Fatal(week)
	}
	const cancel = `{"action":"cancel"}`
	for range 2 {
		admin.request("PATCH", link, cancel, 200, nil)
	}
	admin.request("PATCH", link, move, 409, nil)
	student.request("GET", link, "", 200, &detail)
	if !detail.Cancelled || len(detail.Materials) != 1 {
		t.Fatal(detail)
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM lesson_events WHERE lesson_id=$1 AND group_ids=$2 AND teacher_id=$3", l.ID, []int64{seed.Groups[0].ID}, seed.Teacher.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal(err, count)
	}
	if _, err := db.Exec(ctx, "DELETE FROM group_members WHERE user_id=$1 AND institution_id=$2", uid, a); err != nil {
		t.Fatal(err)
	}
	student.request("GET", link, "", 404, nil)
	if _, err := db.Exec(ctx, "DELETE FROM role_assignments WHERE role='admin' AND institution_id=$1", a); err != nil {
		t.Fatal(err)
	}
	admin.request("PATCH", link, cancel, 403, nil)
	student.request("POST", accountPath+"/logout", "", 204, nil)
	student.request("GET", link, "", 401, nil)
}
