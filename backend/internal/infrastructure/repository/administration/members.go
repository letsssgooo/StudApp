package administration

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

const memberPageSize = 15

func (r *Repository) Members(ctx context.Context, actor model.Actor, after int64) (model.MemberPage, error) {
	var page model.MemberPage
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT m.user_id, COALESCE(u.email, '')
			FROM institution_members m JOIN users u ON u.id = m.user_id
			WHERE m.institution_id = $1 AND m.user_id > $2
			ORDER BY m.user_id LIMIT $3`, actor.InstitutionID, after, memberPageSize+1)
		if err != nil {
			return err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[model.MemberSummary])
		if err != nil {
			return err
		}
		if len(items) > memberPageSize {
			items = items[:memberPageSize]
			page.NextAfter = strconv.FormatInt(items[len(items)-1].ID, 10)
		}
		page.Items = items
		return nil
	})
	return page, err
}

func userByEmail(ctx context.Context, tx pgx.Tx, email string) (model.Member, error) {
	var m model.Member
	m.Roles = []model.Role{}
	err := tx.QueryRow(ctx, "SELECT id,email FROM users WHERE email=$1 AND password_hash IS NOT NULL",
		strings.ToLower(strings.TrimSpace(email))).Scan(&m.ID, &m.Email)
	return m, dbError(err)
}

func ensureMember(ctx context.Context, tx pgx.Tx, institutionID, userID int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO institution_members(institution_id,user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, institutionID, userID)
	return err
}

func readRoles(ctx context.Context, tx pgx.Tx, institutionID, userID int64) ([]model.Role, error) {
	rows, err := tx.Query(ctx, `SELECT role,group_id,discipline_id FROM role_assignments
		WHERE institution_id=$1 AND user_id=$2 ORDER BY role,group_id,discipline_id`, institutionID, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Role])
}

func (r *Repository) AddMember(ctx context.Context, actor model.Actor, email string) (model.Member, error) {
	return r.addMember(ctx, actor, nil, email)
}

func (r *Repository) AddGroupMember(ctx context.Context, actor model.Actor, groupID int64, email string) (model.Member, error) {
	return r.addMember(ctx, actor, &groupID, email)
}

func (r *Repository) addMember(ctx context.Context, actor model.Actor, groupID *int64, email string) (model.Member, error) {
	var m model.Member
	err := r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		if groupID != nil {
			if err := requireGroup(ctx, tx, actor.InstitutionID, *groupID); err != nil {
				return err
			}
		}
		var err error
		m, err = userByEmail(ctx, tx, email)
		if err != nil {
			return err
		}
		if err = ensureMember(ctx, tx, actor.InstitutionID, m.ID); err != nil {
			return err
		}
		if groupID != nil {
			_, err = tx.Exec(ctx, `INSERT INTO group_members(institution_id,group_id,user_id)
				VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, actor.InstitutionID, *groupID, m.ID)
			if err != nil {
				return err
			}
		}
		m.Roles, err = readRoles(ctx, tx, actor.InstitutionID, m.ID)
		return err
	})
	return m, err
}

// Поиск по email показывает только существующих участников выбранного заведения.
func (r *Repository) FindMember(ctx context.Context, actor model.Actor, email string) (model.Member, error) {
	var m model.Member
	m.Roles = []model.Role{}
	err := r.authorized(ctx, actor, false, &model.Role{Name: model.Teacher}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT u.id,u.email FROM users u JOIN institution_members m ON m.user_id=u.id
			WHERE m.institution_id=$1 AND u.email=$2`, actor.InstitutionID, strings.ToLower(strings.TrimSpace(email))).Scan(&m.ID, &m.Email)
		if err != nil {
			return dbError(err)
		}
		allowed, err := hasRole(ctx, tx, actor, model.Role{Name: model.Admin})
		if err != nil {
			return err
		}
		if allowed {
			m.Roles, err = readRoles(ctx, tx, actor.InstitutionID, m.ID)
		}
		return err
	})
	return m, err
}

func (r *Repository) GroupMembers(ctx context.Context, actor model.Actor, groupID int64) ([]model.Member, error) {
	members := []model.Member{}
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		if err := requireGroup(ctx, tx, actor.InstitutionID, groupID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT u.id,u.email,a.role,a.group_id,a.discipline_id FROM group_members g
			JOIN users u ON u.id=g.user_id
			LEFT JOIN role_assignments a ON a.institution_id=g.institution_id AND a.user_id=g.user_id
			WHERE g.institution_id=$1 AND g.group_id=$2
			ORDER BY u.id,a.role,a.group_id,a.discipline_id`, actor.InstitutionID, groupID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var email string
			var name *string
			var role model.Role
			if err := rows.Scan(&id, &email, &name, &role.GroupID, &role.DisciplineID); err != nil {
				return err
			}
			if len(members) == 0 || members[len(members)-1].ID != id {
				members = append(members, model.Member{ID: id, Email: email, Roles: []model.Role{}})
			}
			if name != nil {
				role.Name = *name
				last := &members[len(members)-1]
				last.Roles = append(last.Roles, role)
			}
		}
		return rows.Err()
	})
	return members, err
}

func (r *Repository) RemoveGroupMember(ctx context.Context, actor model.Actor, groupID, userID int64) error {
	return r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		var removed int64
		return dbError(tx.QueryRow(ctx, "DELETE FROM group_members WHERE institution_id=$1 AND group_id=$2 AND user_id=$3 RETURNING user_id", actor.InstitutionID, groupID, userID).Scan(&removed))
	})
}

func (r *Repository) RemoveMember(ctx context.Context, actor model.Actor, userID int64) error {
	return r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		var removed int64
		return dbError(tx.QueryRow(ctx, "DELETE FROM institution_members WHERE institution_id=$1 AND user_id=$2 RETURNING user_id", actor.InstitutionID, userID).Scan(&removed))
	})
}

func requireMember(ctx context.Context, tx pgx.Tx, institutionID, userID int64) error {
	var id int64
	return dbError(tx.QueryRow(ctx, "SELECT user_id FROM institution_members WHERE institution_id=$1 AND user_id=$2", institutionID, userID).Scan(&id))
}

func (r *Repository) ListRoles(ctx context.Context, actor model.Actor, userID int64) ([]model.Role, error) {
	var roles []model.Role
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		if err := requireMember(ctx, tx, actor.InstitutionID, userID); err != nil {
			return err
		}
		var err error
		roles, err = readRoles(ctx, tx, actor.InstitutionID, userID)
		return err
	})
	return roles, err
}

func (r *Repository) SetRole(ctx context.Context, actor model.Actor, userID int64, role model.Role, grant bool) error {
	if !role.Valid() {
		return model.ErrInvalid
	}
	var teacher *model.Role
	if role.Name == model.Assistant {
		teacher = &model.Role{Name: model.Teacher, DisciplineID: role.DisciplineID}
	}
	return r.authorized(ctx, actor, true, teacher, func(tx pgx.Tx) error {
		if err := requireMember(ctx, tx, actor.InstitutionID, userID); err != nil {
			return err
		}
		if role.DisciplineID != nil {
			var id int64
			err := tx.QueryRow(ctx, "SELECT id FROM disciplines WHERE institution_id=$1 AND id=$2", actor.InstitutionID, *role.DisciplineID).Scan(&id)
			if err != nil {
				return dbError(err)
			}
		}
		if role.GroupID != nil {
			var id int64
			err := tx.QueryRow(ctx, "SELECT user_id FROM group_members WHERE institution_id=$1 AND group_id=$2 AND user_id=$3",
				actor.InstitutionID, *role.GroupID, userID).Scan(&id)
			if err != nil {
				return dbError(err)
			}
		}
		query := `DELETE FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role=$3 AND
			group_id IS NOT DISTINCT FROM $4::bigint AND discipline_id IS NOT DISTINCT FROM $5::bigint`
		if grant {
			query = `INSERT INTO role_assignments(institution_id,user_id,role,group_id,discipline_id)
				VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`
		}
		_, err := tx.Exec(ctx, query, actor.InstitutionID, userID, role.Name, role.GroupID, role.DisciplineID)
		return dbError(err)
	})
}
