package administration

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	account "github.com/letsssgooo/StudApp/internal/entity/account"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

const (
	catalogLimit              = 50
	maxApplicationDisciplines = 50
	maxApplicationComment     = 500
)

// Каталог подключения содержит только идентификаторы и названия учебной структуры.
func (r *Repository) CatalogInstitutions(ctx context.Context, query string) ([]account.Institution, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name FROM institutions
		WHERE strpos(lower(name),lower($1)) > 0 ORDER BY name,id LIMIT $2`, query, catalogLimit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[account.Institution])
}

func (r *Repository) CatalogGroups(ctx context.Context, institutionID int64, query string) ([]model.Group, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name FROM study_groups
		WHERE institution_id=$1 AND strpos(lower(name),lower($2)) > 0 ORDER BY name,id LIMIT $3`, institutionID, query, catalogLimit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Group])
}

func (r *Repository) CatalogDisciplines(ctx context.Context, institutionID int64, query string) ([]model.Discipline, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name FROM disciplines
		WHERE institution_id=$1 AND strpos(lower(name),lower($2)) > 0 ORDER BY name,id LIMIT $3`, institutionID, query, catalogLimit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Discipline])
}

func validApplication(input model.ApplicationInput) bool {
	if input.InstitutionID <= 0 {
		return false
	}
	switch input.Role {
	case model.Student:
		return input.GroupID != nil && *input.GroupID > 0 && len(input.DisciplineIDs) == 0 && input.Position == "" && input.Comment == ""
	case model.Teacher:
		if input.GroupID != nil || len(input.DisciplineIDs) == 0 || len(input.DisciplineIDs) > maxApplicationDisciplines || input.Position != "" || input.Comment != "" {
			return false
		}
		unique := make(map[int64]bool, len(input.DisciplineIDs))
		for _, id := range input.DisciplineIDs {
			if id <= 0 || unique[id] {
				return false
			}
			unique[id] = true
		}
		return true
	case model.Admin:
		return input.GroupID == nil && len(input.DisciplineIDs) == 0 && validName(input.Position) &&
			utf8.RuneCountInString(input.Comment) <= maxApplicationComment && !strings.ContainsRune(input.Comment, 0)
	default:
		return false
	}
}

func normalizeApplication(input *model.ApplicationInput) bool {
	input.Position = strings.TrimSpace(input.Position)
	input.Comment = strings.TrimSpace(input.Comment)
	if input.Kind == "" {
		input.Kind = model.ApplicationJoin
	}
	switch input.Kind {
	case model.ApplicationJoin, model.ApplicationInstitutionChange:
		if input.SourceGroupID != nil {
			return false
		}
	case model.ApplicationGroupChange:
		if input.Role != model.Student || (input.SourceGroupID != nil && *input.SourceGroupID <= 0) {
			return false
		}
	default:
		return false
	}
	return validApplication(*input)
}

func currentMembership(ctx context.Context, tx pgx.Tx, userID int64) (*int64, error) {
	var id *int64
	err := tx.QueryRow(ctx, "SELECT (SELECT institution_id FROM institution_members WHERE user_id=$1)", userID).Scan(&id)
	return id, err
}

func sameID(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// Сначала блокируем заведения в едином порядке, затем учетную запись заявителя.
func lockApplicationUser(ctx context.Context, tx pgx.Tx, userID int64, institutions ...int64) (*int64, int64, error) {
	member, err := currentMembership(ctx, tx, userID)
	if err != nil {
		return nil, 0, err
	}
	if member != nil {
		institutions = append(institutions, *member)
	}
	unique := map[int64]bool{}
	for _, id := range institutions {
		if id > 0 {
			unique[id] = true
		}
	}
	ids := make([]int64, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	rows, err := tx.Query(ctx, "SELECT id FROM institutions WHERE id=ANY($1::bigint[]) ORDER BY id FOR UPDATE", ids)
	if err != nil {
		return nil, 0, err
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, 0, err
	}
	if len(locked) != len(ids) {
		return nil, 0, model.ErrNotFound
	}
	var version int64
	var filled bool
	if err := tx.QueryRow(ctx, "SELECT name_version, first_name<>'' AND last_name<>'' FROM users WHERE id=$1 FOR UPDATE", userID).Scan(&version, &filled); err != nil {
		return nil, 0, dbError(err)
	}
	actual, err := currentMembership(ctx, tx, userID)
	if err != nil {
		return nil, 0, err
	}
	if !sameID(member, actual) {
		return nil, 0, model.ErrConflict
	}
	if !filled {
		return nil, 0, model.ErrInvalid
	}
	return actual, version, nil
}

func validateApplicationContext(ctx context.Context, tx pgx.Tx, userID int64, member *int64, input model.ApplicationInput) error {
	switch input.Kind {
	case model.ApplicationJoin:
		if member != nil {
			return model.ErrConflict
		}
	case model.ApplicationInstitutionChange:
		if member == nil || *member == input.InstitutionID {
			return model.ErrConflict
		}
	case model.ApplicationGroupChange:
		if member == nil || *member != input.InstitutionID {
			return model.ErrConflict
		}
		var student bool
		var groupCount int
		var sourceExists, targetExists bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='student'
			AND ($3::bigint IS NULL OR group_id IS NULL OR group_id=$3)),
			(SELECT count(*) FROM group_members WHERE institution_id=$1 AND user_id=$2),
			EXISTS(SELECT 1 FROM group_members WHERE institution_id=$1 AND user_id=$2 AND group_id=$3),
			EXISTS(SELECT 1 FROM group_members WHERE institution_id=$1 AND user_id=$2 AND group_id=$4)`,
			input.InstitutionID, userID, input.SourceGroupID, input.GroupID).Scan(&student, &groupCount, &sourceExists, &targetExists)
		if err != nil {
			return err
		}
		if !student || targetExists || (input.SourceGroupID == nil && groupCount != 0) || (input.SourceGroupID != nil && !sourceExists) {
			return model.ErrConflict
		}
	}
	if input.GroupID != nil {
		if err := requireGroup(ctx, tx, input.InstitutionID, *input.GroupID); err != nil {
			return err
		}
	}
	for _, id := range input.DisciplineIDs {
		if err := requireDiscipline(ctx, tx, input.InstitutionID, id); err != nil {
			return err
		}
	}
	return nil
}

func saveDisciplines(ctx context.Context, tx pgx.Tx, id int64, input model.ApplicationInput) error {
	for _, discipline := range input.DisciplineIDs {
		if _, err := tx.Exec(ctx, "INSERT INTO application_disciplines(application_id,institution_id,discipline_id) VALUES($1,$2,$3)", id, input.InstitutionID, discipline); err != nil {
			return dbError(err)
		}
	}
	return nil
}

func (r *Repository) CreateApplication(ctx context.Context, userID int64, input model.ApplicationInput) error {
	if !normalizeApplication(&input) || input.Version != 0 {
		return model.ErrInvalid
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		member, _, err := lockApplicationUser(ctx, tx, userID, input.InstitutionID)
		if err != nil {
			return err
		}
		if err := validateApplicationContext(ctx, tx, userID, member, input); err != nil {
			return err
		}
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO institution_applications(user_id,institution_id,requested_role,group_id,position,comment,kind,source_institution_id,source_group_id)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, userID, input.InstitutionID, input.Role, input.GroupID, input.Position, input.Comment, input.Kind, member, input.SourceGroupID).Scan(&id)
		if err != nil {
			return dbError(err)
		}
		return saveDisciplines(ctx, tx, id, input)
	})
}

type applicationRecord struct {
	ID, UserID, InstitutionID, Version                              int64
	SourceInstitutionID, SourceGroupID, GroupID, AssignedReviewerID *int64
	Kind, Role, Status, Position, Comment                           string
}

func readApplicationRecord(ctx context.Context, tx pgx.Tx, id int64, lock bool) (applicationRecord, error) {
	var a applicationRecord
	query := `SELECT id,user_id,institution_id,version,source_institution_id,source_group_id,group_id,assigned_reviewer_id,kind,requested_role,status,position,comment
		FROM institution_applications WHERE id=$1`
	if lock {
		query += " FOR UPDATE"
	}
	err := tx.QueryRow(ctx, query, id).Scan(&a.ID, &a.UserID, &a.InstitutionID, &a.Version, &a.SourceInstitutionID, &a.SourceGroupID, &a.GroupID, &a.AssignedReviewerID, &a.Kind, &a.Role, &a.Status, &a.Position, &a.Comment)
	return a, dbError(err)
}

func (r *Repository) UpdateApplication(ctx context.Context, userID, id int64, input model.ApplicationInput) error {
	if !normalizeApplication(&input) || input.Version <= 0 {
		return model.ErrInvalid
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		old, err := readApplicationRecord(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if old.UserID != userID {
			return model.ErrNotFound
		}
		member, _, err := lockApplicationUser(ctx, tx, userID, old.InstitutionID, input.InstitutionID)
		if err != nil {
			return err
		}
		a, err := readApplicationRecord(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if a.Status != model.ApplicationPending || a.Version != input.Version || a.Kind != input.Kind || !sameID(a.SourceInstitutionID, member) {
			return model.ErrConflict
		}
		if err := validateApplicationContext(ctx, tx, userID, member, input); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM application_disciplines WHERE application_id=$1", id); err != nil {
			return err
		}
		var reviewer *int64
		if a.AssignedReviewerID != nil && a.InstitutionID == input.InstitutionID {
			allowed, err := reviewerEligible(ctx, tx, input.InstitutionID, *a.AssignedReviewerID, input.Role, input.GroupID)
			if err != nil {
				return err
			}
			if allowed {
				reviewer = a.AssignedReviewerID
			}
		}
		_, err = tx.Exec(ctx, `UPDATE institution_applications SET institution_id=$2,requested_role=$3,group_id=$4,position=$5,comment=$6,
			source_group_id=$7,assigned_reviewer_id=$8,version=version+1,updated_at=now() WHERE id=$1`,
			id, input.InstitutionID, input.Role, input.GroupID, input.Position, input.Comment, input.SourceGroupID, reviewer)
		if err != nil {
			return dbError(err)
		}
		return saveDisciplines(ctx, tx, id, input)
	})
}

func (r *Repository) WithdrawApplication(ctx context.Context, userID, id, version int64) error {
	if version <= 0 {
		return model.ErrInvalid
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		a, err := readApplicationRecord(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if a.UserID != userID {
			return model.ErrNotFound
		}
		if _, _, err = lockApplicationUser(ctx, tx, userID, a.InstitutionID); err != nil {
			return err
		}
		a, err = readApplicationRecord(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if a.Status == model.ApplicationWithdrawn {
			return nil
		}
		if a.Status != model.ApplicationPending || a.Version != version {
			return model.ErrConflict
		}
		_, err = tx.Exec(ctx, "UPDATE institution_applications SET status='withdrawn',version=version+1,updated_at=now() WHERE id=$1", id)
		return err
	})
}

// В приложении возвращаются только актуальные сведения об ответственном.
const applicationSelect = `SELECT jsonb_build_object(
	'id',a.id,'kind',a.kind,'institution',jsonb_build_object('id',i.id,'name',i.name),
	'role',a.requested_role,'group',CASE WHEN g.id IS NOT NULL THEN jsonb_build_object('id',g.id,'name',g.name) END,
	'disciplines',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',d.id,'name',d.name) ORDER BY d.name,d.id)
		FROM application_disciplines ad JOIN disciplines d ON d.id=ad.discipline_id WHERE ad.application_id=a.id),'[]'::jsonb),
	'position',a.position,'comment',a.comment,'status',a.status,'createdAt',a.created_at,'updatedAt',a.updated_at,'version',a.version,
	'sourceInstitution',CASE WHEN si.id IS NOT NULL THEN jsonb_build_object('id',si.id,'name',si.name) END,
	'sourceGroup',CASE WHEN sg.id IS NOT NULL THEN jsonb_build_object('id',sg.id,'name',sg.name) END,
	'applicant',jsonb_build_object('id',u.id,'email',u.email,'firstName',u.first_name,'lastName',u.last_name,'middleName',u.middle_name,'nameVersion',u.name_version),
	'assignedReviewer',CASE WHEN ar.id IS NOT NULL THEN jsonb_build_object('id',ar.id,'name',COALESCE(NULLIF(concat_ws(' ',NULLIF(ar.last_name,''),NULLIF(ar.first_name,''),NULLIF(ar.middle_name,'')),''),ar.email)) END,
	'reviewedBy',CASE WHEN rb.id IS NOT NULL THEN jsonb_build_object('id',rb.id,'name',COALESCE(NULLIF(concat_ws(' ',NULLIF(rb.last_name,''),NULLIF(rb.first_name,''),NULLIF(rb.middle_name,'')),''),rb.email)) END,
	'reviewComment',a.review_comment,'reviewedAt',a.reviewed_at,
	'groupRouted', a.requested_role='student' AND EXISTS (
	SELECT 1 FROM group_application_reviewers gr JOIN role_assignments rr ON rr.institution_id=gr.institution_id AND rr.user_id=gr.user_id
	WHERE gr.institution_id=a.institution_id AND gr.group_id=a.group_id AND rr.role IN ('admin','teacher')))
	FROM institution_applications a JOIN users u ON u.id=a.user_id JOIN institutions i ON i.id=a.institution_id
	LEFT JOIN study_groups g ON g.id=a.group_id
	LEFT JOIN institutions si ON si.id=a.source_institution_id
	LEFT JOIN study_groups sg ON sg.id=a.source_group_id
	LEFT JOIN users ar ON ar.id=a.assigned_reviewer_id AND (a.status<>'pending' OR EXISTS (
	SELECT 1 FROM role_assignments ra WHERE ra.institution_id=a.institution_id AND ra.user_id=ar.id AND
	(ra.role='admin' OR (ra.role='teacher' AND a.requested_role='student' AND EXISTS (
	SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=a.institution_id AND gr.group_id=a.group_id AND gr.user_id=ar.id)))))
	LEFT JOIN users rb ON rb.id=a.reviewed_by`

func scanApplication(row pgx.Row) (model.Application, error) {
	var a model.Application
	err := row.Scan(&a)
	return a, dbError(err)
}

func (r *Repository) Applications(ctx context.Context, userID int64) ([]model.Application, error) {
	rows, err := r.pool.Query(ctx, applicationSelect+" WHERE a.user_id=$1 ORDER BY a.id DESC", userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Application, error) { return scanApplication(row) })
}
