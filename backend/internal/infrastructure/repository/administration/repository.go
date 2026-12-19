package administration

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	account "github.com/letsssgooo/StudApp/internal/entity/account"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const (
	maxNameLength               = 100
	sqlStateUniqueViolation     = "23505"
	sqlStateForeignKeyViolation = "23503"
	sqlStateCheckViolation      = "23514"
)

func validName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= maxNameLength && !strings.ContainsRune(s, 0)
}

// Читаем членства и роли одним снимком внутри транзакции сессии.
func (r *Repository) Memberships(ctx context.Context, tx pgx.Tx, user account.User) ([]account.Membership, error) {
	rows, err := tx.Query(ctx, `SELECT i.id, i.name, COALESCE(array_agg(DISTINCT
		CASE a.role WHEN 'student' THEN 'Студент' WHEN 'teacher' THEN 'Преподаватель'
		    WHEN 'assistant' THEN 'Ассистент' WHEN 'admin' THEN 'Администратор' END)
		FILTER (WHERE a.role IS NOT NULL), ARRAY[]::text[]),
		ARRAY(SELECT g.name FROM group_members gm JOIN study_groups g
			ON g.institution_id=gm.institution_id AND g.id=gm.group_id
			WHERE gm.institution_id=i.id AND gm.user_id=$1 ORDER BY g.name,g.id),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',g.id,'name',g.name) ORDER BY g.name,g.id)
			FROM group_members gm JOIN study_groups g ON g.institution_id=gm.institution_id AND g.id=gm.group_id
			WHERE gm.institution_id=i.id AND gm.user_id=$1),'[]'::jsonb),
		EXISTS (SELECT 1 FROM role_assignments r WHERE r.institution_id=i.id AND r.user_id=$1
		  AND (r.role='admin' OR (r.role='teacher' AND EXISTS (
		    SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=i.id AND gr.user_id=$1))))
		FROM institution_members m JOIN institutions i ON i.id=m.institution_id
		LEFT JOIN role_assignments a USING (institution_id,user_id)
		WHERE m.user_id=$1 GROUP BY i.id ORDER BY i.id`, user.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (account.Membership, error) {
		var m account.Membership
		err := row.Scan(&m.Institution.ID, &m.Institution.Name, &m.Roles, &m.Groups, &m.StudyGroups, &m.CanReviewApplications)
		return m, err
	})
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func hasRole(ctx context.Context, tx rowQuerier, actor model.Actor, role model.Role) (bool, error) {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role_assignments WHERE
		institution_id=$1 AND user_id=$2 AND role=$3 AND group_id IS NOT DISTINCT FROM $4::bigint
		AND discipline_id IS NOT DISTINCT FROM $5::bigint)`, actor.InstitutionID, actor.UserID, role.Name, role.GroupID, role.DisciplineID).Scan(&allowed)
	return allowed, err
}

// Can проверяет конкретное назначение с учетом области действия.
func (r *Repository) Can(ctx context.Context, actor model.Actor, role model.Role) (bool, error) {
	if !role.Valid() {
		return false, model.ErrInvalid
	}
	return hasRole(ctx, r.pool, actor, role)
}

// Проверка полномочия и изменение данных сериализованы в пределах одного заведения.
// Для чтения используется совместимая с другими читателями блокировка.
func (r *Repository) authorized(ctx context.Context, actor model.Actor, write bool, alternative *model.Role, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		lock := "FOR SHARE"
		if write {
			lock = "FOR UPDATE"
		}
		var id int64
		err := tx.QueryRow(ctx, "SELECT id FROM institutions WHERE id=$1 "+lock, actor.InstitutionID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrForbidden
		}
		if err != nil {
			return err
		}
		ok, err := hasRole(ctx, tx, actor, model.Role{Name: model.Admin})
		if err == nil && !ok && alternative != nil {
			if alternative.Name == model.Teacher && alternative.DisciplineID == nil {
				err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role_assignments
					WHERE institution_id=$1 AND user_id=$2 AND role='teacher')`, actor.InstitutionID, actor.UserID).Scan(&ok)
			} else {
				ok, err = hasRole(ctx, tx, actor, *alternative)
			}
		}
		if err != nil {
			return err
		}
		if !ok {
			return model.ErrForbidden
		}
		return fn(tx)
	})
}

func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) {
		switch pgerr.Code {
		case sqlStateUniqueViolation:
			return model.ErrConflict
		case sqlStateForeignKeyViolation:
			return model.ErrNotFound
		case sqlStateCheckViolation:
			return model.ErrInvalid
		}
	}
	return err
}

func (r *Repository) Groups(ctx context.Context, actor model.Actor) ([]model.Group, error) {
	var groups []model.Group
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,name FROM study_groups WHERE institution_id=$1 ORDER BY name,id", actor.InstitutionID)
		if err != nil {
			return err
		}
		groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.Group])
		return err
	})
	return groups, err
}

func (r *Repository) CreateGroup(ctx context.Context, actor model.Actor, name string) (model.Group, error) {
	name = strings.TrimSpace(name)
	var group model.Group
	err := r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		if !validName(name) {
			return model.ErrInvalid
		}
		return dbError(tx.QueryRow(ctx, `INSERT INTO study_groups(institution_id,name) VALUES($1,$2) RETURNING id,name`,
			actor.InstitutionID, name).Scan(&group.ID, &group.Name))
	})
	return group, err
}

func requireGroup(ctx context.Context, tx pgx.Tx, institutionID, groupID int64) error {
	var id int64
	return dbError(tx.QueryRow(ctx, "SELECT id FROM study_groups WHERE institution_id=$1 AND id=$2", institutionID, groupID).Scan(&id))
}

func requireDiscipline(ctx context.Context, tx pgx.Tx, institutionID, disciplineID int64) error {
	var id int64
	err := tx.QueryRow(ctx, "SELECT id FROM disciplines WHERE institution_id=$1 AND id=$2", institutionID, disciplineID).Scan(&id)
	return dbError(err)
}

// Администрация видит дисциплины заведения, преподаватель только те, которые ведет.
func (r *Repository) Disciplines(ctx context.Context, actor model.Actor) ([]model.Discipline, error) {
	var disciplines []model.Discipline
	err := r.authorized(ctx, actor, false, &model.Role{Name: model.Teacher}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.id,d.name FROM disciplines d WHERE d.institution_id=$1
		AND EXISTS (SELECT 1 FROM role_assignments a WHERE a.institution_id=d.institution_id
		AND a.user_id=$2 AND (a.role='admin' OR (a.role='teacher' AND a.discipline_id=d.id)))
		ORDER BY d.name,d.id`, actor.InstitutionID, actor.UserID)
		if err != nil {
			return err
		}
		disciplines, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.Discipline])
		return err
	})
	return disciplines, err
}
