package schedule

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
)

func validateResource(input *m.ResourceInput, assignment bool) error {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.URL = strings.TrimSpace(input.URL)
	descriptionLimit := 2000
	if assignment {
		descriptionLimit = 4000
	}
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 200 ||
		utf8.RuneCountInString(input.Description) > descriptionLimit ||
		utf8.RuneCountInString(input.URL) > 2048 {
		return ErrInvalid
	}
	if input.URL == "" && assignment {
		return nil
	}
	parsed, err := url.Parse(input.URL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
		return ErrInvalid
	}
	return nil
}

func (r *Repository) canManageResource(ctx context.Context, tx pgx.Tx, a m.Actor, lessonID int64) error {
	var starts time.Time
	var cancelled bool
	var teacherID, disciplineID int64
	err := tx.QueryRow(ctx, `SELECT starts_at,cancelled,teacher_id,discipline_id FROM lessons
		WHERE institution_id=$1 AND id=$2 FOR UPDATE`, a.InstitutionID, lessonID).Scan(&starts, &cancelled, &teacherID, &disciplineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMissing
	}
	if err != nil {
		return err
	}
	if cancelled {
		return ErrCancelled
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments
		WHERE institution_id=$1 AND user_id=$2 AND role='admin') OR
		($2=$3 AND $4>now() AND EXISTS(SELECT 1 FROM role_assignments
		 WHERE institution_id=$1 AND user_id=$2 AND role='teacher' AND discipline_id=$5))`,
		a.InstitutionID, a.UserID, teacherID, starts, disciplineID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}

func (r *Repository) Materials(ctx context.Context, a m.Actor, lessonID int64) ([]m.Material, error) {
	rows, err := r.db.Query(ctx, `SELECT id,title,url,description FROM lesson_materials
		WHERE institution_id=$1 AND lesson_id=$2 ORDER BY id`, a.InstitutionID, lessonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []m.Material{}
	for rows.Next() {
		var item m.Material
		if err := rows.Scan(&item.ID, &item.Title, &item.URL, &item.Description); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) Assignments(ctx context.Context, a m.Actor, lessonID int64) ([]m.Assignment, error) {
	rows, err := r.db.Query(ctx, `SELECT id,title,description,url,due_at FROM lesson_assignments
		WHERE institution_id=$1 AND lesson_id=$2 ORDER BY id`, a.InstitutionID, lessonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []m.Assignment{}
	for rows.Next() {
		var item m.Assignment
		if err := rows.Scan(&item.ID, &item.Title, &item.Description, &item.URL, &item.DueAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) SaveMaterial(ctx context.Context, a m.Actor, lessonID, id int64, input m.ResourceInput) (m.Material, error) {
	var item m.Material
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := r.canManageResource(ctx, tx, a, lessonID); err != nil {
			return err
		}
		if err := validateResource(&input, false); err != nil {
			return err
		}
		if id == 0 {
			return tx.QueryRow(ctx, `INSERT INTO lesson_materials(institution_id,lesson_id,title,url,description)
				VALUES($1,$2,$3,$4,$5) RETURNING id,title,url,description`, a.InstitutionID, lessonID, input.Title, input.URL, input.Description).
				Scan(&item.ID, &item.Title, &item.URL, &item.Description)
		}
		return tx.QueryRow(ctx, `UPDATE lesson_materials SET title=$4,url=$5,description=$6
			WHERE institution_id=$1 AND lesson_id=$2 AND id=$3 RETURNING id,title,url,description`,
			a.InstitutionID, lessonID, id, input.Title, input.URL, input.Description).
			Scan(&item.ID, &item.Title, &item.URL, &item.Description)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrMissing
	}
	return item, err
}

func (r *Repository) SaveAssignment(ctx context.Context, a m.Actor, lessonID, id int64, input m.ResourceInput) (m.Assignment, error) {
	var item m.Assignment
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := r.canManageResource(ctx, tx, a, lessonID); err != nil {
			return err
		}
		if err := validateResource(&input, true); err != nil {
			return err
		}
		if id == 0 {
			return tx.QueryRow(ctx, `INSERT INTO lesson_assignments(institution_id,lesson_id,title,description,url,due_at)
				VALUES($1,$2,$3,$4,$5,$6) RETURNING id,title,description,url,due_at`, a.InstitutionID, lessonID,
				input.Title, input.Description, input.URL, input.DueAt).Scan(&item.ID, &item.Title, &item.Description, &item.URL, &item.DueAt)
		}
		return tx.QueryRow(ctx, `UPDATE lesson_assignments SET title=$4,description=$5,url=$6,due_at=$7
			WHERE institution_id=$1 AND lesson_id=$2 AND id=$3 RETURNING id,title,description,url,due_at`,
			a.InstitutionID, lessonID, id, input.Title, input.Description, input.URL, input.DueAt).
			Scan(&item.ID, &item.Title, &item.Description, &item.URL, &item.DueAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrMissing
	}
	return item, err
}

func (r *Repository) DeleteResource(ctx context.Context, a m.Actor, lessonID, id int64, kind string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := r.canManageResource(ctx, tx, a, lessonID); err != nil {
			return err
		}
		table := "lesson_materials"
		if kind == "assignments" {
			table = "lesson_assignments"
		}
		result, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE institution_id=$1 AND lesson_id=$2 AND id=$3", a.InstitutionID, lessonID, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrMissing
		}
		return nil
	})
}
