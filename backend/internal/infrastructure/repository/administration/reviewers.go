package administration

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

const eligibleSQL = `EXISTS (SELECT 1 FROM role_assignments rr WHERE rr.institution_id=$1 AND rr.user_id=$2
 AND (rr.role='admin' OR (rr.role='teacher' AND $3='student' AND EXISTS (
 SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=$1 AND gr.group_id=$4 AND gr.user_id=$2))))`

func reviewerEligible(ctx context.Context, tx pgx.Tx, institution, user int64, role string, group *int64) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT "+eligibleSQL, institution, user, role, group).Scan(&ok)
	return ok, err
}

func clearInvalidAssignments(ctx context.Context, tx pgx.Tx, institution int64) error {
	_, err := tx.Exec(ctx, `UPDATE institution_applications a SET assigned_reviewer_id=NULL,version=version+1,updated_at=now()
 WHERE a.institution_id=$1 AND a.status='pending' AND a.assigned_reviewer_id IS NOT NULL AND NOT EXISTS (
 SELECT 1 FROM role_assignments rr WHERE rr.institution_id=a.institution_id AND rr.user_id=a.assigned_reviewer_id
 AND (rr.role='admin' OR (rr.role='teacher' AND a.requested_role='student' AND EXISTS (
 SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=a.institution_id AND gr.group_id=a.group_id AND gr.user_id=rr.user_id))))`, institution)
	return err
}

func cleanReviewer(ctx context.Context, tx pgx.Tx, institution, user int64) error {
	_, err := tx.Exec(ctx, `DELETE FROM group_application_reviewers gr WHERE gr.institution_id=$1 AND gr.user_id=$2
 AND NOT EXISTS (SELECT 1 FROM role_assignments r WHERE r.institution_id=$1 AND r.user_id=$2 AND r.role IN ('admin','teacher'))`, institution, user)
	if err != nil {
		return err
	}
	return clearInvalidAssignments(ctx, tx, institution)
}

const reviewerFields = `SELECT u.id,COALESCE(NULLIF(concat_ws(' ',NULLIF(u.last_name,''),NULLIF(u.first_name,''),NULLIF(u.middle_name,'')),''),u.email),u.email FROM users u `

func collectReviewers(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]model.ApplicationReviewer, error) {
	rows, err := tx.Query(ctx, reviewerFields+query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.ApplicationReviewer])
}

func (r *Repository) GroupReviewers(ctx context.Context, actor model.Actor, group int64, q string) (model.ReviewerPage, error) {
	var result model.ReviewerPage
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		if err := requireGroup(ctx, tx, actor.InstitutionID, group); err != nil {
			return err
		}
		var err error
		result.Selected, err = collectReviewers(ctx, tx, `JOIN group_application_reviewers gr ON gr.user_id=u.id WHERE gr.institution_id=$1 AND gr.group_id=$2 AND EXISTS(SELECT 1 FROM role_assignments rr WHERE rr.institution_id=$1 AND rr.user_id=gr.user_id AND rr.role IN ('admin','teacher')) ORDER BY 2,u.id`, actor.InstitutionID, group)
		if err != nil {
			return err
		}
		result.Items, err = collectReviewers(ctx, tx, `WHERE EXISTS(SELECT 1 FROM role_assignments rr WHERE rr.institution_id=$1 AND rr.user_id=u.id AND rr.role IN ('admin','teacher'))
 AND strpos(lower(concat_ws(' ',u.last_name,u.first_name,u.middle_name,u.email)),lower($2))>0 ORDER BY 2,u.id LIMIT 15`, actor.InstitutionID, q)
		return err
	})
	return result, err
}

func (r *Repository) SetGroupReviewers(ctx context.Context, actor model.Actor, group int64, ids []int64) error {
	if len(ids) > 50 {
		return model.ErrInvalid
	}
	return r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		if err := requireGroup(ctx, tx, actor.InstitutionID, group); err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return model.ErrInvalid
			}
			seen[id] = true
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role IN ('admin','teacher'))`, actor.InstitutionID, id).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return model.ErrForbidden
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM group_application_reviewers WHERE institution_id=$1 AND group_id=$2", actor.InstitutionID, group); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := tx.Exec(ctx, "INSERT INTO group_application_reviewers VALUES($1,$2,$3)", actor.InstitutionID, group, id); err != nil {
				return err
			}
		}
		return clearInvalidAssignments(ctx, tx, actor.InstitutionID)
	})
}

func (r *Repository) ReviewerCandidates(ctx context.Context, actor model.Actor, q string) ([]model.ApplicationReviewer, error) {
	var items []model.ApplicationReviewer
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		var err error
		items, err = collectReviewers(ctx, tx, `WHERE EXISTS(SELECT 1 FROM role_assignments rr WHERE rr.institution_id=$1 AND rr.user_id=u.id AND
		(rr.role='admin' OR (rr.role='teacher' AND EXISTS(SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=$1 AND gr.user_id=u.id))))
		AND strpos(lower(concat_ws(' ',u.last_name,u.first_name,u.middle_name,u.email)),lower($2))>0 ORDER BY 2,u.id LIMIT 15`, actor.InstitutionID, q)
		return err
	})
	return items, err
}

func (r *Repository) ApplicationReviewers(ctx context.Context, actor model.Actor, id int64, q string) ([]model.ApplicationReviewer, error) {
	var items []model.ApplicationReviewer
	err := r.authorized(ctx, actor, false, nil, func(tx pgx.Tx) error {
		a, err := readApplicationRecord(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if a.InstitutionID != actor.InstitutionID {
			return model.ErrNotFound
		}
		if a.Status != model.ApplicationPending {
			return model.ErrConflict
		}
		items, err = collectReviewers(ctx, tx, `WHERE u.id<>$5 AND EXISTS(SELECT 1 FROM role_assignments rr WHERE rr.institution_id=$1 AND rr.user_id=u.id
 AND (rr.role='admin' OR (rr.role='teacher' AND $2='student' AND EXISTS(SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=$1 AND gr.group_id=$3 AND gr.user_id=u.id))))
 AND strpos(lower(concat_ws(' ',u.last_name,u.first_name,u.middle_name,u.email)),lower($4))>0 ORDER BY 2,u.id LIMIT 15`, a.InstitutionID, a.Role, a.GroupID, q, a.UserID)
		return err
	})
	return items, err
}

func (r *Repository) AssignApplication(ctx context.Context, actor model.Actor, id, version int64, reviewer *int64) error {
	if version <= 0 || reviewer != nil && *reviewer <= 0 {
		return model.ErrInvalid
	}
	return r.authorized(ctx, actor, true, nil, func(tx pgx.Tx) error {
		a, err := readApplicationRecord(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if a.InstitutionID != actor.InstitutionID {
			return model.ErrNotFound
		}
		if a.Status != model.ApplicationPending || a.Version != version {
			return model.ErrConflict
		}
		if reviewer != nil {
			ok, err := reviewerEligible(ctx, tx, a.InstitutionID, *reviewer, a.Role, a.GroupID)
			if err != nil {
				return err
			}
			if !ok || *reviewer == a.UserID {
				return model.ErrForbidden
			}
		}
		_, err = tx.Exec(ctx, "UPDATE institution_applications SET assigned_reviewer_id=$2,version=version+1,updated_at=now() WHERE id=$1", id, reviewer)
		return err
	})
}

const reviewScope = `a.institution_id=$1 AND ($3::boolean OR (a.requested_role='student' AND EXISTS (SELECT 1 FROM group_application_reviewers gr WHERE gr.institution_id=$1 AND gr.group_id=a.group_id AND gr.user_id=$2)))`

func queueAccess(ctx context.Context, tx pgx.Tx, actor model.Actor) (bool, error) {
	admin, err := hasRole(ctx, tx, actor, model.Role{Name: model.Admin})
	if err != nil || admin {
		return admin, err
	}
	var ok bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM group_application_reviewers WHERE institution_id=$1 AND user_id=$2)", actor.InstitutionID, actor.UserID).Scan(&ok)
	if err == nil && !ok {
		return false, model.ErrForbidden
	}
	return false, err
}

func (r *Repository) ReviewApplications(ctx context.Context, actor model.Actor, f model.ApplicationFilter) (model.ApplicationPage, error) {
	page := model.ApplicationPage{Items: []model.Application{}}
	if f.Status != "" && f.Status != "pending" && f.Status != "approved" && f.Status != "rejected" && f.Status != "withdrawn" || f.Role != "" && f.Role != "student" && f.Role != "teacher" && f.Role != "admin" {
		return page, model.ErrInvalid
	}
	err := r.authorized(ctx, actor, false, &model.Role{Name: model.Teacher}, func(tx pgx.Tx) error {
		admin, err := queueAccess(ctx, tx, actor)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM institution_applications a WHERE "+reviewScope+" AND status='pending'", actor.InstitutionID, actor.UserID, admin).Scan(&page.PendingCount); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, applicationSelect+" WHERE "+reviewScope+` AND ($4='' OR a.status=$4) AND ($5='' OR a.requested_role=$5)
 AND ($6::bigint=0 OR a.group_id=$6) AND ($7::bigint=0 OR a.assigned_reviewer_id=$7)
 AND strpos(lower(concat_ws(' ',u.last_name,u.first_name,u.middle_name,u.email,g.name)),lower($8))>0
 AND ($9::bigint=0 OR a.id<$9) ORDER BY a.id DESC LIMIT 16`, actor.InstitutionID, actor.UserID, admin, f.Status, f.Role, f.GroupID, f.ReviewerID, f.Query, f.After)
		if err != nil {
			return err
		}
		page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Application, error) { return scanApplication(row) })
		if err != nil {
			return err
		}
		if len(page.Items) > 15 {
			page.Items = page.Items[:15]
			last := page.Items[14].ID
			page.NextAfter = &last
		}
		return nil
	})
	return page, err
}

func (r *Repository) ReviewApplication(ctx context.Context, actor model.Actor, id int64) (model.Application, error) {
	var result model.Application
	err := r.authorized(ctx, actor, false, &model.Role{Name: model.Teacher}, func(tx pgx.Tx) error {
		admin, err := queueAccess(ctx, tx, actor)
		if err != nil {
			return err
		}
		result, err = scanApplication(tx.QueryRow(ctx, applicationSelect+" WHERE "+reviewScope+" AND a.id=$4", actor.InstitutionID, actor.UserID, admin, id))
		return err
	})
	return result, err
}

func (r *Repository) DecideApplication(ctx context.Context, actor model.Actor, id int64, d model.ApplicationDecision) error {
	d.Comment = strings.TrimSpace(d.Comment)
	if d.Version <= 0 || d.NameVersion <= 0 || d.Status != "approved" && d.Status != "rejected" || d.Status == "rejected" && d.Comment == "" || utf8.RuneCountInString(d.Comment) > 500 || strings.ContainsRune(d.Comment, 0) {
		return model.ErrInvalid
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		old, err := readApplicationRecord(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if old.InstitutionID != actor.InstitutionID {
			return model.ErrNotFound
		}
		member, nameVersion, err := lockApplicationUser(ctx, tx, old.UserID, old.InstitutionID)
		if err != nil {
			return err
		}
		a, err := readApplicationRecord(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if a.InstitutionID != actor.InstitutionID {
			return model.ErrConflict
		}
		ok, err := reviewerEligible(ctx, tx, a.InstitutionID, actor.UserID, a.Role, a.GroupID)
		if err != nil {
			return err
		}
		if !ok || a.UserID == actor.UserID {
			return model.ErrForbidden
		}
		if a.Status != model.ApplicationPending || a.Version != d.Version || nameVersion != d.NameVersion {
			return model.ErrConflict
		}
		if d.Status == model.ApplicationApproved {
			if err = approveApplication(ctx, tx, a, member); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE institution_applications SET status=$2,review_comment=$3,reviewed_by=$4,reviewed_at=now(),updated_at=now(),version=version+1 WHERE id=$1`, id, d.Status, d.Comment, actor.UserID)
		return dbError(err)
	})
}

func approveApplication(ctx context.Context, tx pgx.Tx, a applicationRecord, member *int64) error {
	if !sameID(a.SourceInstitutionID, member) {
		return model.ErrConflict
	}
	rows, err := tx.Query(ctx, "SELECT discipline_id FROM application_disciplines WHERE application_id=$1", a.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	input := model.ApplicationInput{Kind: a.Kind, InstitutionID: a.InstitutionID, Role: a.Role, GroupID: a.GroupID, SourceGroupID: a.SourceGroupID, DisciplineIDs: ids, Position: a.Position, Comment: a.Comment}
	if !normalizeApplication(&input) {
		return model.ErrInvalid
	}
	if err = validateApplicationContext(ctx, tx, a.UserID, member, input); err != nil {
		return err
	}
	if a.Kind == model.ApplicationInstitutionChange {
		var sole bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id=$2 AND role='admin')
 AND NOT EXISTS(SELECT 1 FROM role_assignments WHERE institution_id=$1 AND user_id<>$2 AND role='admin')`, *member, a.UserID).Scan(&sole); err != nil {
			return err
		}
		if sole {
			return model.ErrLastAdministrator
		}
		if _, err = tx.Exec(ctx, "DELETE FROM institution_members WHERE institution_id=$1 AND user_id=$2", *member, a.UserID); err != nil {
			return err
		}
		if err = cleanReviewer(ctx, tx, *member, a.UserID); err != nil {
			return err
		}
	}
	if err = ensureMember(ctx, tx, a.InstitutionID, a.UserID); err != nil {
		return err
	}
	if a.Role == model.Student {
		if _, err = tx.Exec(ctx, "INSERT INTO group_members(institution_id,group_id,user_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", a.InstitutionID, a.GroupID, a.UserID); err != nil {
			return dbError(err)
		}
	}
	if a.Role == model.Teacher {
		for _, discipline := range ids {
			if _, err = tx.Exec(ctx, "INSERT INTO role_assignments(institution_id,user_id,role,discipline_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", a.InstitutionID, a.UserID, a.Role, discipline); err != nil {
				return dbError(err)
			}
		}
	} else {
		if _, err = tx.Exec(ctx, "INSERT INTO role_assignments(institution_id,user_id,role,group_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", a.InstitutionID, a.UserID, a.Role, a.GroupID); err != nil {
			return dbError(err)
		}
	}
	if a.Kind == model.ApplicationGroupChange && a.SourceGroupID != nil {
		_, err = tx.Exec(ctx, "DELETE FROM group_members WHERE institution_id=$1 AND group_id=$2 AND user_id=$3", a.InstitutionID, a.SourceGroupID, a.UserID)
	}
	return dbError(err)
}
