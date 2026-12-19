package schedule

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
)

func createSeries(ctx context.Context, tx pgx.Tx, institutionID int64, input m.Create, pair *int) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO lesson_series (institution_id,discipline_id,teacher_id,group_ids,starts_local,ends_local,pair_number)
		SELECT id,$2,$3,$4,$5::timestamptz AT TIME ZONE time_zone,$6::timestamptz AT TIME ZONE time_zone,$7 FROM institutions
		WHERE id=$1 AND ($6::timestamptz AT TIME ZONE time_zone)::date < ($5::timestamptz AT TIME ZONE time_zone)::date+7
		RETURNING lesson_series.id`, institutionID, input.DisciplineID, input.TeacherID, input.GroupIDs, input.StartsAt, input.EndsAt, pair).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, ErrInvalid
	}
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO lesson_series_details VALUES ($1,'-infinity',$2)`, id, input.LessonInfo)
	return id, err
}

// Создаем только экземпляры запрошенной недели. Дата экземпляра сохраняется при переносе.
func (r *Repository) ensureSeriesWeek(ctx context.Context, actor m.Actor, monday time.Time, zone string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT s.id FROM lesson_series s
		WHERE s.institution_id=$1 AND s.starts_local::date < $3::date+7
		AND NOT EXISTS (SELECT 1 FROM lessons l WHERE l.series_id=s.id
			AND l.occurrence_date=$3::date + (extract(isodow FROM s.starts_local)::int-1))
		AND EXISTS (SELECT 1 FROM role_assignments r WHERE r.institution_id=$1 AND r.user_id=$2 AND (
			r.role='admin' OR (r.role='teacher' AND r.discipline_id=s.discipline_id AND s.teacher_id=$2)
			OR (r.role='student' AND EXISTS (SELECT 1 FROM group_members gm WHERE gm.institution_id=$1 AND gm.user_id=$2
				AND gm.group_id=ANY(s.group_ids) AND (r.group_id IS NULL OR r.group_id=gm.group_id)))))
		ORDER BY s.id FOR UPDATE OF s`, actor.InstitutionID, actor.UserID, monday.Format(time.DateOnly))
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil || len(ids) == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `WITH candidates AS MATERIALIZED (
		SELECT s.*, $1::date + (extract(isodow FROM starts_local)::int-1) AS day
		FROM lesson_series s WHERE s.id=ANY($3::bigint[])
	), dates AS (
		SELECT *, (day + starts_local::time) AT TIME ZONE $2 AS starts_at,
			(day + (ends_local::date-starts_local::date) + ends_local::time) AT TIME ZONE $2 AS ends_at
		FROM candidates
		WHERE day>=starts_local::date
	), inserted AS (
		INSERT INTO lessons(institution_id,discipline_id,teacher_id,starts_at,ends_at,pair_number,lesson_type,lesson_format,
			topic,room,address,meeting_url,description,series_id,occurrence_date)
		SELECT d.institution_id,d.discipline_id,d.teacher_id,d.starts_at,
			CASE WHEN d.ends_at>d.starts_at THEN d.ends_at ELSE d.starts_at+(d.ends_local-d.starts_local) END,
			d.pair_number,v.info->>'type',v.info->>'format',
			v.info->>'topic',v.info->>'room',v.info->>'address',v.info->>'meetingUrl',v.info->>'description',d.id,d.day
		FROM dates d
		CROSS JOIN LATERAL (SELECT info FROM lesson_series_details WHERE series_id=d.id AND effective_from<=d.starts_at
			ORDER BY effective_from DESC LIMIT 1) v
		WHERE NOT EXISTS (SELECT 1 FROM lessons l WHERE l.series_id=d.id AND l.occurrence_date=d.day)
		ON CONFLICT(series_id,occurrence_date) DO NOTHING
		RETURNING id,institution_id,series_id
	)
	INSERT INTO lesson_groups(institution_id,lesson_id,group_id)
	SELECT l.institution_id,l.id,unnest(s.group_ids) FROM inserted l JOIN candidates s ON s.id=l.series_id`,
			monday.Format(time.DateOnly), zone, ids)
		return err
	})
}

func editSeries(ctx context.Context, tx pgx.Tx, lesson m.Lesson, info m.LessonInfo, admin bool, now time.Time) error {
	id := *lesson.SeriesID
	if admin {
		if _, err := tx.Exec(ctx, "UPDATE lesson_series_details SET info=$2 WHERE series_id=$1", id, info); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE lessons SET lesson_type=$2,lesson_format=$3,topic=$4,room=$5,address=$6,meeting_url=$7,description=$8
			WHERE series_id=$1 AND NOT cancelled`, id, info.Type, info.Format, info.Topic, info.Room, info.Address, info.MeetingURL, info.Description)
		return err
	}
	// Для преподавателя прошлые значения серии продолжают действовать для прошедших экземпляров.
	var template m.LessonInfo
	if err := tx.QueryRow(ctx, `SELECT info FROM lesson_series_details WHERE series_id=$1 ORDER BY effective_from DESC LIMIT 1`, id).Scan(&template); err != nil {
		return err
	}
	changeType := info.Type != unspecifiedFormat && info.Type != "credit" && info.Type != "exam"
	if changeType && template.Type != "credit" && template.Type != "exam" {
		template.Type = info.Type
	}
	template.Topic, template.Description = info.Topic, info.Description
	changeFormat := info.Format != unspecifiedFormat
	if changeFormat {
		template.Format, template.Room, template.Address, template.MeetingURL = info.Format, info.Room, info.Address, info.MeetingURL
	}
	if _, err := tx.Exec(ctx, `INSERT INTO lesson_series_details VALUES($1,$2,$3)
		ON CONFLICT (series_id,effective_from) DO UPDATE SET info=EXCLUDED.info`, id, now, template); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE lessons SET
		lesson_type=CASE WHEN $3 AND lesson_type NOT IN ('credit','exam') THEN $4 ELSE lesson_type END,
		topic=$5,description=$6,
		lesson_format=CASE WHEN $7 THEN $8 ELSE lesson_format END,
		room=CASE WHEN $7 THEN $9 ELSE room END,
		address=CASE WHEN $7 THEN $10 ELSE address END,
		meeting_url=CASE WHEN $7 THEN $11 ELSE meeting_url END
		WHERE series_id=$1 AND starts_at>$2 AND NOT cancelled`, id, now, changeType, info.Type, info.Topic, info.Description, changeFormat, info.Format, info.Room, info.Address, info.MeetingURL)
	return err
}
