package administration

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

const memberPageSize = 15

const memberNameSQL = `concat_ws(' ', NULLIF(u.last_name,''), NULLIF(u.first_name,''), NULLIF(u.middle_name,''))`

// Поиск учитывает каждое слово запроса независимо от порядка ФИО.
func (r *Repository) SearchMembers(ctx context.Context, actor model.Actor, query, scope string, disciplineID int64) ([]model.MemberSummary, error) {
	items := []model.MemberSummary{}
	words := strings.Fields(query)
	var alternative *model.Role
	switch scope {
	case "members":
		alternative = &model.Role{Name: model.Teacher}
	case "invite":
	case "teachers":
		if disciplineID <= 0 {
			return nil, model.ErrInvalid
		}
	default:
		return nil, model.ErrInvalid
	}
	err := r.authorized(ctx, actor, false, alternative, func(tx pgx.Tx) error {
		if scope == "teachers" {
			if err := requireDiscipline(ctx, tx, actor.InstitutionID, disciplineID); err != nil {
				return err
			}
		}
		if len(words) == 0 {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT u.id,u.email,`+memberNameSQL+`
      FROM users u LEFT JOIN institution_members m ON m.user_id=u.id
      WHERE u.email IS NOT NULL AND u.password_hash IS NOT NULL
      AND (m.institution_id=$1 OR ($2='invite' AND m.user_id IS NULL))
      AND ($2<>'teachers' OR EXISTS (
        SELECT 1 FROM role_assignments r WHERE r.institution_id=$1 AND r.user_id=u.id
        AND r.role='teacher' AND r.discipline_id=$3))
      AND NOT EXISTS (SELECT 1 FROM unnest($4::text[]) word
        WHERE strpos(lower(concat_ws(' ',u.last_name,u.first_name,u.middle_name,u.email)),lower(word))=0)
      ORDER BY CASE WHEN lower(u.email)=lower($5) THEN 0 ELSE 1 END, lower(`+memberNameSQL+`),u.id LIMIT $6`,
			actor.InstitutionID, scope, disciplineID, words, strings.TrimSpace(query), memberPageSize)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.MemberSummary])
		return err
	})
	return items, err
}

func (r *Repository) Members(ctx context.Context, actor model.Actor, after int64) (model.MemberPage, error) {
	var page model.MemberPage
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT m.user_id, COALESCE(u.email, ''), `+memberNameSQL+`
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
	err := tx.QueryRow(ctx, "SELECT u.id,u.email,"+memberNameSQL+" FROM users u WHERE u.email=$1 AND u.password_hash IS NOT NULL",
		strings.ToLower(strings.TrimSpace(email))).Scan(&m.ID, &m.Email, &m.Name)
	return m, dbError(err)
}

func ensureMember(ctx context.Context, tx pgx.Tx, institutionID, userID int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO institution_members(institution_id,user_id) VALUES ($1,$2) ON CONFLICT (institution_id,user_id) DO NOTHING`, institutionID, userID)
	return dbError(err)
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
		var locked int64
		if err = tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", m.ID).Scan(&locked); err != nil {
			return err
		}
		member, err := currentMembership(ctx, tx, m.ID)
		if err != nil {
			return err
		}
		if member != nil && *member != actor.InstitutionID {
			return model.ErrConflict
		}
		if member == nil {
			var pending bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM institution_applications WHERE user_id=$1 AND status='pending')", m.ID).Scan(&pending); err != nil {
				return err
			}
			if pending {
				return model.ErrActiveApplication
			}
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
		err := tx.QueryRow(ctx, `SELECT u.id,u.email,`+memberNameSQL+` FROM users u JOIN institution_members m ON m.user_id=u.id
			WHERE m.institution_id=$1 AND u.email=$2`, actor.InstitutionID, strings.ToLower(strings.TrimSpace(email))).Scan(&m.ID, &m.Email, &m.Name)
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

func (r *Repository) DisciplineAssistants(ctx context.Context, actor model.Actor, disciplineID int64) ([]model.MemberSummary, error) {
	var assistants []model.MemberSummary
	teacher := model.Role{Name: model.Teacher, DisciplineID: &disciplineID}
	err := r.authorized(ctx, actor, false, &teacher, func(tx pgx.Tx) error {
		if err := requireDiscipline(ctx, tx, actor.InstitutionID, disciplineID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT u.id, COALESCE(u.email, ''), `+memberNameSQL+`
			FROM role_assignments a JOIN users u ON u.id = a.user_id
			WHERE a.institution_id = $1 AND a.discipline_id = $2 AND a.role = $3
			ORDER BY u.email NULLS LAST, u.id`, actor.InstitutionID, disciplineID, model.Assistant)
		if err != nil {
			return err
		}
		assistants, err = pgx.CollectRows(rows, pgx.RowToStructByPos[model.MemberSummary])
		return err
	})
	return assistants, err
}

func (r *Repository) GroupMembers(ctx context.Context, actor model.Actor, groupID int64) ([]model.Member, error) {
	members := []model.Member{}
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		if err := requireGroup(ctx, tx, actor.InstitutionID, groupID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT u.id,u.email,`+memberNameSQL+`,a.role,a.group_id,a.discipline_id FROM group_members g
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
			var email, fullName string
			var name *string
			var role model.Role
			if err := rows.Scan(&id, &email, &fullName, &name, &role.GroupID, &role.DisciplineID); err != nil {
				return err
			}
			if len(members) == 0 || members[len(members)-1].ID != id {
				members = append(members, model.Member{ID: id, Email: email, Name: fullName, Roles: []model.Role{}})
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
		if err := dbError(tx.QueryRow(ctx, "DELETE FROM group_members WHERE institution_id=$1 AND group_id=$2 AND user_id=$3 RETURNING user_id", actor.InstitutionID, groupID, userID).Scan(&removed)); err != nil {
			return err
		}
		return cleanAssistants(ctx, tx, actor.InstitutionID, userID)
	})
}

func (r *Repository) RemoveMember(ctx context.Context, actor model.Actor, userID int64) error {
	return r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		var removed int64
		if err := dbError(tx.QueryRow(ctx, "DELETE FROM institution_members WHERE institution_id=$1 AND user_id=$2 RETURNING user_id", actor.InstitutionID, userID).Scan(&removed)); err != nil {
			return err
		}
		return cleanReviewer(ctx, tx, actor.InstitutionID, userID)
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
		if grant && role.Name == model.Assistant {
			var student bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='student')", actor.InstitutionID, userID).Scan(&student); err != nil {
				return err
			}
			if !student {
				return model.ErrConflict
			}
		}
		if role.DisciplineID != nil {
			if err := requireDiscipline(ctx, tx, actor.InstitutionID, *role.DisciplineID); err != nil {
				return err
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
		if err != nil {
			return dbError(err)
		}
		if !grant && role.Name == model.Student {
			return cleanAssistants(ctx, tx, actor.InstitutionID, userID)
		}
		if !grant && (role.Name == model.Teacher || role.Name == model.Admin) {
			return cleanReviewer(ctx, tx, actor.InstitutionID, userID)
		}
		return nil
	})
}

func cleanAssistants(ctx context.Context, tx pgx.Tx, institution, user int64) error {
	_, err := tx.Exec(ctx, `DELETE FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='assistant'
 AND NOT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='student')`, institution, user)
	return err
}
