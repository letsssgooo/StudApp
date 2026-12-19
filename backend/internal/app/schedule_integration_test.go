package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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
	teacherB := guest.login("teacher-b@example.test")
	teacherB.selectInstitution("Заведение Б")
	teacherB.request("GET", original, "", 404, nil)
	teacherB.request("GET", first, "", 200, &week)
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

func TestScheduleDetailsAndSlots(t *testing.T) {
	ctx := t.Context()
	db := administrationDatabase(t)
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return fixtureSchedule.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	accounts := account.New(accountRepo.New(db), adminRepo.New(db), time.Hour)
	lessons := schedule.New(scheduleRepo.New(db), nil, nil)
	api := New(config.Config{}, db, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes(), http.NotFoundHandler(),
		scheduleHTTP.New(accounts, lessons, testOrigin).Routes(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	guest := adminClient{t: t, handler: api.server.Handler}
	admin := guest.login("admin@example.test")
	a := admin.selectInstitution("Заведение А")
	adminB := guest.login("admin-b@example.test")
	adminB.selectInstitution("Заведение Б")
	student := guest.login("student@example.test")
	student.selectInstitution("Заведение А")
	other := guest.login("single@example.test")
	other.selectInstitution("Заведение А")

	const path = "/api/schedule/lessons"
	const weekURL = path + "?week=2026-12-07"
	const slotsURL = "/api/schedule/slots"
	var week m.Week
	student.request("GET", weekURL, "", 200, &week)
	if len(week.Slots) != 8 || week.Slots[1].StartsAt != "09:30" {
		t.Fatal(week.Slots)
	}
	seed := week.Lessons[0]
	seed.Groups = append([]m.Ref(nil), seed.Groups...)
	if seed.Teacher.Ref.Name == seed.Teacher.Email || seed.Teacher.FirstName == "" || seed.Teacher.Email != "teacher@example.test" {
		t.Fatal(seed.Teacher)
	}

	const customSlots = `{"slots":[{"number":1,"startsAt":"08:00","endsAt":"09:20"},{"number":2,"startsAt":"09:40","endsAt":"11:00"}]}`
	guest.request("PUT", slotsURL, customSlots, 401, nil)
	student.request("PUT", slotsURL, customSlots, 403, nil)
	admin.request("PUT", slotsURL, `{"slots":[{"number":1,"startsAt":"08:00","endsAt":"10:00"},{"number":2,"startsAt":"09:40","endsAt":"11:00"}]}`, 400, nil)
	admin.request("PUT", slotsURL, `{"slots":[]}`, 400, nil)
	var settings m.SlotSettings
	admin.request("PUT", slotsURL, customSlots, 200, &settings)
	student.request("GET", weekURL, "", 200, &week)
	if len(week.Slots) != 2 || week.Slots[1].StartsAt != "09:40" {
		t.Fatal(week.Slots)
	}
	adminB.request("GET", weekURL, "", 200, &week)
	if len(week.Slots) != 8 {
		t.Fatal("Сетка другого заведения изменилась")
	}

	create := func(info string) string {
		return fmt.Sprintf(`{"disciplineId":%d,"teacherId":%d,"groupIds":[%d],"startsAt":"2026-12-18T09:40:00+03:00","endsAt":"2026-12-18T11:00:00+03:00",%s}`,
			seed.Discipline.ID, seed.Teacher.ID, seed.Groups[0].ID, info)
	}
	admin.request("POST", path, create(`"type":"unknown","format":"offline","room":"305","address":"Покровский бульвар, 11"`), 400, nil)
	admin.request("POST", path, create(`"type":"lecture","format":"offline","room":"305"`), 400, nil)
	admin.request("POST", path, create(`"type":"lecture","format":"online","meetingUrl":"javascript:alert(1)"`), 400, nil)
	admin.request("POST", path, create(`"type":"lecture","format":"online","room":"305"`), 400, nil)
	var created m.Lesson
	admin.request("POST", path, create(`"type":"lecture","format":"offline","topic":"Графы","room":"305","address":"Покровский бульвар, 11","description":"Взять ноутбук"`), 201, &created)
	if created.PairNumber == nil || *created.PairNumber != 2 || created.Topic != "Графы" || created.Address != "Покровский бульвар, 11" {
		t.Fatal(created)
	}
	link := fmt.Sprintf("%s/%d", path, created.ID)
	var detail m.Detail
	student.request("GET", link, "", 200, &detail)
	if detail.Teacher.Email != seed.Teacher.Email || detail.Description != "Взять ноутбук" || detail.Type != "lecture" {
		t.Fatal(detail)
	}
	other.request("GET", link, "", 404, nil)
	adminB.request("GET", link, "", 404, nil)
	student.request("GET", fmt.Sprintf("%s?institutionId=%d", link, a+99999), "", 403, nil)
	const edit = `{"action":"edit","info":{"type":"seminar","format":"online","topic":"Графы","meetingUrl":"https://example.test/lesson"}}`
	student.request("PATCH", link, edit, 403, nil)
	admin.request("PATCH", link, edit, 200, &created)
	if created.Format != "online" || created.Room != "" || created.MeetingURL != "https://example.test/lesson" {
		t.Fatal(created)
	}
	admin.request("PUT", slotsURL, `{"slots":[{"number":1,"startsAt":"09:40","endsAt":"11:00"}]}`, 200, nil)
	student.request("GET", link, "", 200, &detail)
	if detail.PairNumber == nil || *detail.PairNumber != 2 {
		t.Fatal("Номер существующего занятия изменился при смене сетки")
	}
	admin.request("PATCH", link, `{"action":"move","startsAt":"2026-12-19T09:40:00+03:00","endsAt":"2026-12-19T11:00:00+03:00"}`, 200, &created)
	if created.PairNumber == nil || *created.PairNumber != 1 || created.MovedFrom == nil {
		t.Fatal(created)
	}
	admin.request("PATCH", link, `{"action":"move","startsAt":"2026-12-19T12:15:00+03:00","endsAt":"2026-12-19T13:00:00+03:00"}`, 200, &created)
	if created.PairNumber != nil || created.MovedFrom == nil || !created.MovedFrom.Equal(time.Date(2026, 12, 19, 6, 40, 0, 0, time.UTC)) {
		t.Fatal(created)
	}
	admin.request("PATCH", link, `{"action":"cancel"}`, 200, nil)
	admin.request("PATCH", link, edit, 409, nil)
	student.request("GET", link, "", 200, &detail)
	if !detail.Cancelled || detail.MovedFrom == nil {
		t.Fatal(detail)
	}
	teacher := guest.login("teacher@example.test")
	pastLink := fmt.Sprintf("%s/%d", path, seed.ID)
	past := time.Now().UTC().Add(-48 * time.Hour)
	admin.request("PATCH", pastLink, fmt.Sprintf(`{"action":"move","startsAt":%q,"endsAt":%q}`,
		past.Format(time.RFC3339), past.Add(time.Hour).Format(time.RFC3339)), 200, nil)
	teacher.request("PATCH", pastLink, edit, 403, nil)
	teacher.request("PATCH", pastLink, `{"action":"cancel"}`, 403, nil)
	// Начало в будущем относительно времени теста, независимо от даты запуска.
	start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
	end := start.Add(80 * time.Minute)
	future := fmt.Sprintf(`{"disciplineId":%d,"teacherId":%d,"groupIds":[%d],"startsAt":%q,"endsAt":%q,"type":"lecture","format":"online"}`,
		seed.Discipline.ID, seed.Teacher.ID, seed.Groups[0].ID, start.Format(time.RFC3339), end.Format(time.RFC3339))
	admin.request("POST", path, future, 201, &created)
	link = fmt.Sprintf("%s/%d", path, created.ID)
	const teacherEdit = `{"action":"edit","info":{"type":"seminar","format":"online","topic":"Графы","description":"Взять ноутбук","meetingUrl":"https://example.test/lesson"}}`
	teacher.request("PATCH", link, `{"action":"move"}`, 403, nil)
	teacher.request("PATCH", link, `{"action":"edit","info":{"type":"exam","format":"online"}}`, 403, nil)
	teacher.request("PATCH", link, `{"action":"edit","info":{"type":"seminar","format":"offline","room":"305","address":"Покровский бульвар, 11"}}`, 200, &created)
	if created.Format != "offline" || created.Room != "305" || created.Address != "Покровский бульвар, 11" || created.MeetingURL != "" {
		t.Fatal(created)
	}
	teacher.request("PATCH", link, `{"action":"edit","info":{"type":"seminar","format":"offline","room":"305"}}`, 400, nil)
	teacher.request("PATCH", link, `{"action":"edit","info":{"type":"seminar","format":"online","room":"305"}}`, 400, nil)
	student.request("PATCH", link, teacherEdit, 403, nil)
	teacher.request("PATCH", link, teacherEdit, 200, &created)
	if created.Type != "seminar" || created.Topic != "Графы" || created.Description != "Взять ноутбук" || created.MeetingURL != "https://example.test/lesson" ||
		!created.StartsAt.Equal(start) || !created.EndsAt.Equal(end) {
		t.Fatal(created)
	}
	teacher.request("PATCH", link, `{"action":"cancel"}`, 200, &created)
	if !created.Cancelled {
		t.Fatal(created)
	}
	teacher.request("PATCH", link, teacherEdit, 409, nil)
	teacher.request("PATCH", link, `{"action":"cancel"}`, 409, nil)
	cancelledID := created.ID
	admin.request("POST", path, future, 201, &created)
	revokedLink := fmt.Sprintf("%s/%d", path, created.ID)
	if _, err := db.Exec(ctx, "DELETE FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND discipline_id=$3 AND role='teacher'", a, seed.Teacher.ID, seed.Discipline.ID); err != nil {
		t.Fatal(err)
	}
	teacher.request("PATCH", revokedLink, teacherEdit, 403, nil)
	var cancellationCount int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM lesson_events WHERE lesson_id=$1 AND kind='cancelled'", cancelledID).Scan(&cancellationCount); err != nil || cancellationCount != 1 {
		t.Fatal(cancellationCount, err)
	}

}

func TestWeeklyLessonSeries(t *testing.T) {
	ctx := t.Context()
	db := administrationDatabase(t)
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return fixtureSchedule.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	accounts := account.New(accountRepo.New(db), adminRepo.New(db), time.Hour)
	lessons := schedule.New(scheduleRepo.New(db), nil, nil)
	api := New(config.Config{}, db, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes(), http.NotFoundHandler(),
		scheduleHTTP.New(accounts, lessons, testOrigin).Routes(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	guest := adminClient{t: t, handler: api.server.Handler}
	admin := guest.login("admin@example.test")
	teacher := guest.login("teacher@example.test")
	student := guest.login("student@example.test")
	other := guest.login("single@example.test")
	const path = "/api/schedule/lessons"
	var seed m.Week
	student.request("GET", path+"?week=2026-12-07", "", 200, &seed)
	source := seed.Lessons[0]
	zone, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().In(zone).AddDate(0, 0, -22)
	start := time.Date(day.Year(), day.Month(), day.Day(), 9, 30, 0, 0, zone)
	end := start.Add(80 * time.Minute)
	body := fmt.Sprintf(`{"disciplineId":%d,"teacherId":%d,"groupIds":[%d],"startsAt":%q,"endsAt":%q,"type":"lecture","format":"online","topic":"Начальная тема","repeatWeekly":true}`,
		source.Discipline.ID, source.Teacher.ID, source.Groups[0].ID, start.Format(time.RFC3339), end.Format(time.RFC3339))
	var first m.Lesson
	teacher.request("POST", path, body, 403, nil)
	admin.request("POST", path, body, 201, &first)
	if first.SeriesID == nil || first.PairNumber == nil || *first.PairNumber != 2 {
		t.Fatal(first)
	}
	weekURL := func(offset int) string {
		date := start.AddDate(0, 0, offset*7)
		monday := date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
		return path + "?week=" + monday.Format(time.DateOnly)
	}
	find := func(client adminClient, offset int) m.Lesson {
		t.Helper()
		var week m.Week
		client.request("GET", weekURL(offset), "", 200, &week)
		var result m.Lesson
		for _, lesson := range week.Lessons {
			if lesson.SeriesID != nil && *lesson.SeriesID == *first.SeriesID {
				if result.ID != 0 {
					t.Fatal("Дубликат занятия", week)
				}
				result = lesson
			}
		}
		if result.ID == 0 || !result.StartsAt.Equal(start.AddDate(0, 0, offset*7)) || !result.EndsAt.Equal(end.AddDate(0, 0, offset*7)) {
			t.Fatal(week, result)
		}
		return result
	}
	future := find(student, 4)
	if same := find(teacher, 4); same.ID != future.ID {
		t.Fatal(same, future)
	}
	if future.ID == first.ID || len(future.Groups) != 1 || future.Groups[0].ID != source.Groups[0].ID {
		t.Fatal(future)
	}
	var outside m.Week
	other.request("GET", weekURL(4), "", 200, &outside)
	for _, lesson := range outside.Lessons {
		if lesson.SeriesID != nil && *lesson.SeriesID == *first.SeriesID {
			t.Fatal(lesson)
		}
	}
	link := fmt.Sprintf("%s/%d", path, future.ID)
	edit := func(scope, topic string) string {
		return fmt.Sprintf(`{"action":"edit","scope":%q,"info":{"type":"seminar","format":"online","topic":%q}}`, scope, topic)
	}
	teacher.request("PATCH", link, edit("occurrence", "Только это занятие"), 200, nil)
	if a, b := find(teacher, 4), find(teacher, 5); a.Topic != "Только это занятие" || b.Topic != "Начальная тема" {
		t.Fatal(a, b)
	}
	teacher.request("PATCH", link, `{"action":"edit","scope":"series","info":{"type":"seminar","format":"offline","topic":"Новая тема","room":"305","address":"Покровский бульвар, 11"}}`, 200, nil)
	for _, offset := range []int{4, 5, 6, 60} {
		if got := find(teacher, offset); got.Topic != "Новая тема" || got.Type != "seminar" || got.Format != "offline" || got.Room != "305" || got.Address != "Покровский бульвар, 11" {
			t.Fatal(got)
		}
	}
	if got := find(teacher, 1); got.Topic != "Начальная тема" || got.Format != "online" {
		t.Fatal(got)
	}
	teacher.request("PATCH", link, `{"action":"cancel"}`, 200, nil)
	if a, b := find(teacher, 4), find(teacher, 5); !a.Cancelled || b.Cancelled {
		t.Fatal(a, b)
	}
	admin.request("PATCH", fmt.Sprintf("%s/%d", path, first.ID), edit("series", "Общая тема"), 200, nil)
	if a, b, c := find(admin, 1), find(admin, 7), find(admin, 4); a.Topic != "Общая тема" || b.Topic != "Общая тема" || c.Topic != "Новая тема" {
		t.Fatal(a, b, c)
	}
}
