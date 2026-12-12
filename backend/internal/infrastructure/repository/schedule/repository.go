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

const selectLesson = `SELECT l.id, d.id, d.name, t.id, t.email, l.starts_at, l.ends_at, l.cancelled,
    (SELECT jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name) ORDER BY g.id)
       FROM lesson_groups lg JOIN study_groups g ON g.id=lg.group_id WHERE lg.lesson_id=l.id)
    FROM lessons l JOIN disciplines d ON d.id=l.discipline_id JOIN users t ON t.id=l.teacher_id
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
	err := row.Scan(&l.ID, &l.Discipline.ID, &l.Discipline.Name, &l.Teacher.ID, &l.Teacher.Name, &l.StartsAt, &l.EndsAt, &l.Cancelled, &l.Groups)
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
		if !intervalValid(input.StartsAt, input.EndsAt) || len(input.GroupIDs) == 0 {
			return ErrInvalid
		}
		var valid bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND discipline_id=$2 AND user_id=$3 AND role='teacher' FOR SHARE)
            AND (SELECT count(*) FROM study_groups WHERE institution_id=$1 AND id=ANY($4::bigint[]))=cardinality($4::bigint[])`, a.InstitutionID, input.DisciplineID, input.TeacherID, input.GroupIDs).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return ErrInvalid
		}
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO lessons(institution_id,discipline_id,teacher_id,starts_at,ends_at) VALUES($1,$2,$3,$4,$5) RETURNING id`, a.InstitutionID, input.DisciplineID, input.TeacherID, input.StartsAt, input.EndsAt).Scan(&id)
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
		if err := requireAdmin(ctx, tx, a); err != nil {
			return err
		}
		var err error
		lesson, err = scanLesson(tx.QueryRow(ctx, selectLesson+" AND l.id=$3 FOR UPDATE OF l", a.InstitutionID, a.UserID, id))
		if err != nil {
			return err
		}
		oldStart, oldEnd := lesson.StartsAt, lesson.EndsAt
		var kind string
		switch input.Action {
		case "cancel":
			if input.StartsAt != nil || input.EndsAt != nil {
				return ErrInvalid
			}
			if lesson.Cancelled {
				return nil
			}
			lesson.Cancelled = true
			kind = "cancelled"
		case "move":
			if input.StartsAt == nil || input.EndsAt == nil || !intervalValid(*input.StartsAt, *input.EndsAt) {
				return ErrInvalid
			}
			if lesson.Cancelled {
				return ErrCancelled
			}
			lesson.StartsAt, lesson.EndsAt = input.StartsAt.Truncate(time.Microsecond), input.EndsAt.Truncate(time.Microsecond)
			if oldStart.Equal(lesson.StartsAt) && oldEnd.Equal(lesson.EndsAt) {
				return nil
			}
			kind = "moved"
		default:
			return ErrInvalid
		}
		_, err = tx.Exec(ctx, "UPDATE lessons SET starts_at=$2, ends_at=$3, cancelled=$4 WHERE id=$1", id, lesson.StartsAt, lesson.EndsAt, lesson.Cancelled)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO lesson_events(lesson_id,kind,group_ids,teacher_id,old_start,old_end,new_start,new_end)
            SELECT $1,$2,ARRAY(SELECT group_id FROM lesson_groups WHERE lesson_id=$1 ORDER BY group_id),$3,$4,$5,$6,$7`, id, kind, lesson.Teacher.ID, oldStart, oldEnd, lesson.StartsAt, lesson.EndsAt)
		return err
	})
	return lesson, err
}
