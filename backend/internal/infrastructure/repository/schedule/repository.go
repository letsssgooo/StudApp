package schedule

import (
	"context"
	"errors"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
)

var (
	ErrInvalid   = errors.New("invalid lesson")
	ErrForbidden = errors.New("schedule access denied")
	ErrMissing   = errors.New("lesson not found")
	ErrCancelled = errors.New("lesson is cancelled")
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db} }

const selectLesson = `SELECT l.id, d.id, d.name, t.id,
    COALESCE(NULLIF(concat_ws(' ', NULLIF(t.last_name,''), NULLIF(t.first_name,''), NULLIF(t.middle_name,'')),''), t.email),
    t.email,t.first_name,t.last_name,t.middle_name,
    l.starts_at,l.ends_at,l.cancelled,l.pair_number,l.series_id,l.lesson_type,l.lesson_format,l.topic,l.room,l.address,l.meeting_url,l.description,
    moved.old_start,moved.old_end,
    (SELECT jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name) ORDER BY g.id)
       FROM lesson_groups lg JOIN study_groups g ON g.id=lg.group_id WHERE lg.lesson_id=l.id)
    FROM lessons l JOIN disciplines d ON d.id=l.discipline_id JOIN users t ON t.id=l.teacher_id
    LEFT JOIN LATERAL (
        SELECT e.old_start,e.old_end FROM lesson_events e WHERE e.lesson_id=l.id AND e.kind='moved' ORDER BY e.id DESC LIMIT 1
    ) moved ON true
    WHERE l.institution_id=$1 AND EXISTS (
      SELECT 1 FROM role_assignments r WHERE r.institution_id=$1 AND r.user_id=$2 AND (
        r.role='admin' OR
        (r.role='teacher' AND l.teacher_id=$2 AND r.discipline_id=l.discipline_id) OR
        (r.role='student' AND EXISTS (
          SELECT 1 FROM group_members gm JOIN lesson_groups lg ON gm.group_id=lg.group_id
          WHERE gm.user_id=$2 AND lg.lesson_id=l.id AND (r.group_id IS NULL OR r.group_id=gm.group_id)
        ))
      )
    )`

func scanLesson(row pgx.Row) (m.Lesson, error) {
	var l m.Lesson
	err := row.Scan(&l.ID, &l.Discipline.ID, &l.Discipline.Name, &l.Teacher.ID, &l.Teacher.Ref.Name,
		&l.Teacher.Email, &l.Teacher.FirstName, &l.Teacher.LastName, &l.Teacher.MiddleName,
		&l.StartsAt, &l.EndsAt, &l.Cancelled, &l.PairNumber, &l.SeriesID, &l.Type, &l.Format, &l.Topic,
		&l.Room, &l.Address, &l.MeetingURL, &l.Description, &l.MovedFrom, &l.MovedUntil, &l.Groups)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrMissing
	}
	return l, err
}

func (r *Repository) One(ctx context.Context, a m.Actor, id int64) (m.Lesson, error) {
	return scanLesson(r.db.QueryRow(ctx, selectLesson+" AND l.id=$3", a.InstitutionID, a.UserID, id))
}

func (r *Repository) Week(ctx context.Context, a m.Actor, date string) (m.Week, error) {
	result := m.Week{Lessons: []m.Lesson{}}
	err := r.db.QueryRow(ctx, "SELECT time_zone FROM institutions WHERE id=$1", a.InstitutionID).Scan(&result.TimeZone)
	if err != nil {
		return result, err
	}
	zone, err := time.LoadLocation(result.TimeZone)
	if err != nil {
		return result, err
	}
	if date == "" {
		today := time.Now().In(zone)
		daysSinceMonday := (int(today.Weekday()) + 6) % 7
		date = today.AddDate(0, 0, -daysSinceMonday).Format(time.DateOnly)
	}
	start, err := time.ParseInLocation(time.DateOnly, date, zone)
	if err != nil || start.Weekday() != time.Monday {
		return result, ErrInvalid
	}
	result.WeekStart = date
	if err := r.ensureSeriesWeek(ctx, a, start, result.TimeZone); err != nil {
		return result, err
	}
	result.Slots, err = readSlots(ctx, r.db, a.InstitutionID)
	if err != nil {
		return result, err
	}
	rows, err := r.db.Query(ctx, selectLesson+" AND l.starts_at >= $3 AND l.starts_at < $4 ORDER BY l.starts_at,l.id", a.InstitutionID, a.UserID, start, start.AddDate(0, 0, 7))
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		l, err := scanLesson(rows)
		if err != nil {
			return result, err
		}
		result.Lessons = append(result.Lessons, l)
	}
	return result, rows.Err()
}

func requireAdmin(ctx context.Context, tx pgx.Tx, a m.Actor) error {
	// Тот же порядок блокировок, что и при изменении учебных назначений в administration.
	var one int
	err := tx.QueryRow(ctx, "SELECT 1 FROM institutions WHERE id=$1 FOR SHARE", a.InstitutionID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, "SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='admin' FOR SHARE", a.InstitutionID, a.UserID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func intervalValid(start, end time.Time) bool {
	return !start.IsZero() && end.Truncate(time.Microsecond).After(start.Truncate(time.Microsecond))
}

func (r *Repository) Create(ctx context.Context, a m.Actor, input m.Create) (m.Lesson, error) {
	var lesson m.Lesson
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := requireAdmin(ctx, tx, a); err != nil {
			return err
		}
		if !intervalValid(input.StartsAt, input.EndsAt) || len(input.GroupIDs) == 0 || !validateInfo(&input.LessonInfo, true) {
			return ErrInvalid
		}
		pair, err := pairForInterval(ctx, tx, a.InstitutionID, input.StartsAt, input.EndsAt)
		if err != nil {
			return err
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND discipline_id=$2 AND user_id=$3 AND role='teacher' FOR SHARE)
            AND (SELECT count(*) FROM study_groups WHERE institution_id=$1 AND id=ANY($4::bigint[]))=cardinality($4::bigint[])`, a.InstitutionID, input.DisciplineID, input.TeacherID, input.GroupIDs).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return ErrInvalid
		}
		var seriesID *int64
		if input.RepeatWeekly {
			id, err := createSeries(ctx, tx, a.InstitutionID, input, pair)
			if err != nil {
				return err
			}
			seriesID = &id
		}
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO lessons(institution_id,discipline_id,teacher_id,starts_at,ends_at,pair_number,lesson_type,lesson_format,topic,room,address,meeting_url,description,series_id,occurrence_date)
            VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,(SELECT starts_local::date FROM lesson_series WHERE id=$14)) RETURNING id`,
			a.InstitutionID, input.DisciplineID, input.TeacherID, input.StartsAt, input.EndsAt, pair,
			input.Type, input.Format, input.Topic, input.Room, input.Address, input.MeetingURL, input.Description, seriesID).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO lesson_groups (institution_id, lesson_id, group_id) SELECT $1,$2,unnest($3::bigint[])", a.InstitutionID, id, input.GroupIDs)
		if err != nil {
			return err
		}
		lesson, err = scanLesson(tx.QueryRow(ctx, selectLesson+" AND l.id=$3", a.InstitutionID, a.UserID, id))
		return err
	})
	return lesson, err
}

func (r *Repository) Change(ctx context.Context, a m.Actor, id int64, input m.Change) (m.Lesson, error) {
	var lesson m.Lesson
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		accessErr := requireAdmin(ctx, tx, a)
		admin := accessErr == nil
		if !admin && (!errors.Is(accessErr, ErrForbidden) || (input.Action != "edit" && input.Action != "cancel")) {
			return accessErr
		}
		// Изменения серии и ее экземпляров используют одинаковый порядок блокировок.
		if _, err := tx.Exec(ctx, `SELECT s.id FROM lesson_series s JOIN lessons l ON l.series_id=s.id
			WHERE l.institution_id=$1 AND l.id=$2 FOR UPDATE OF s`, a.InstitutionID, id); err != nil {
			return err
		}
		var err error
		lesson, err = scanLesson(tx.QueryRow(ctx, selectLesson+" AND l.id=$3 FOR UPDATE OF l", a.InstitutionID, a.UserID, id))
		if err != nil {
			if !admin && errors.Is(err, ErrMissing) {
				return ErrForbidden
			}
			return err
		}
		if input.Scope != "" && (input.Action != "edit" ||
			(input.Scope != "occurrence" && (input.Scope != "series" || lesson.SeriesID == nil))) {
			return ErrInvalid
		}
		now := time.Now().Truncate(time.Microsecond)
		if !admin {
			var assigned bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role_assignments
				WHERE institution_id=$1 AND user_id=$2 AND role='teacher' AND discipline_id=$3)`,
				a.InstitutionID, a.UserID, lesson.Discipline.ID).Scan(&assigned); err != nil {
				return err
			}
			if !assigned || lesson.Teacher.ID != a.UserID || !lesson.StartsAt.After(now) {
				return ErrForbidden
			}
			if lesson.Cancelled {
				return ErrCancelled
			}
		}
		oldStart, oldEnd := lesson.StartsAt, lesson.EndsAt
		var kind string
		switch input.Action {
		case "cancel":
			if input.StartsAt != nil || input.EndsAt != nil || input.Info != nil {
				return ErrInvalid
			}
			if lesson.Cancelled {
				return nil
			}
			lesson.Cancelled = true
			kind = "cancelled"
		case "move":
			if input.StartsAt == nil || input.EndsAt == nil || input.Info != nil || !intervalValid(*input.StartsAt, *input.EndsAt) {
				return ErrInvalid
			}
			if lesson.Cancelled {
				return ErrCancelled
			}
			lesson.StartsAt, lesson.EndsAt = input.StartsAt.Truncate(time.Microsecond), input.EndsAt.Truncate(time.Microsecond)
			if oldStart.Equal(lesson.StartsAt) && oldEnd.Equal(lesson.EndsAt) {
				return nil
			}
			lesson.PairNumber, err = pairForInterval(ctx, tx, a.InstitutionID, lesson.StartsAt, lesson.EndsAt)
			if err != nil {
				return err
			}
			kind = "moved"
		case "edit":
			if input.StartsAt != nil || input.EndsAt != nil || input.Info == nil {
				return ErrInvalid
			}
			if lesson.Cancelled {
				return ErrCancelled
			}
			if admin {
				if !validateInfo(input.Info, false) {
					return ErrInvalid
				}
			} else if err := validateTeacherEdit(lesson.LessonInfo, input.Info); err != nil {
				return err
			}
			if input.Scope == "series" {
				if err := editSeries(ctx, tx, lesson, *input.Info, admin, now); err != nil {
					return err
				}
				lesson, err = scanLesson(tx.QueryRow(ctx, selectLesson+" AND l.id=$3", a.InstitutionID, a.UserID, id))
				return err
			}
			lesson.LessonInfo = *input.Info
			_, err = tx.Exec(ctx, `UPDATE lessons SET lesson_type=$2,lesson_format=$3,topic=$4,room=$5,address=$6,meeting_url=$7,description=$8 WHERE id=$1`,
				id, lesson.Type, lesson.Format, lesson.Topic, lesson.Room, lesson.Address, lesson.MeetingURL, lesson.Description)
			return err
		default:
			return ErrInvalid
		}
		_, err = tx.Exec(ctx, "UPDATE lessons SET starts_at=$2, ends_at=$3, cancelled=$4, pair_number=$5 WHERE id=$1", id, lesson.StartsAt, lesson.EndsAt, lesson.Cancelled, lesson.PairNumber)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO lesson_events(lesson_id,kind,group_ids,teacher_id,old_start,old_end,new_start,new_end)
            SELECT $1,$2,ARRAY(SELECT group_id FROM lesson_groups WHERE lesson_id=$1 ORDER BY group_id),$3,$4,$5,$6,$7`, id, kind, lesson.Teacher.ID, oldStart, oldEnd, lesson.StartsAt, lesson.EndsAt)
		if err == nil && kind == "moved" {
			lesson.MovedFrom, lesson.MovedUntil = &oldStart, &oldEnd
		}
		return err
	})
	return lesson, err
}
