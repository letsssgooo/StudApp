package accounts

import (
	"context"
	"github.com/jackc/pgx/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

// SeedApplications добавляет самостоятельные учетные записи для демонстрации заявок один раз.
func SeedApplications(ctx context.Context, tx pgx.Tx, password string) error {
	marker, err := tx.Exec(ctx, "INSERT INTO demo_seed_runs(name) VALUES ('applications-v1') ON CONFLICT DO NOTHING")
	if err != nil || marker.RowsAffected() == 0 {
		return err
	}
	if err := account.ValidateNewPassword(password); err != nil {
		return err
	}
	users := []struct {
		email string
		name  model.Name
	}{
		{"applicant-student@example.test", model.Name{LastName: "Федоров", FirstName: "Павел", MiddleName: "Игоревич"}},
		{"applicant-teacher@example.test", model.Name{LastName: "Белова", FirstName: "Мария", MiddleName: "Андреевна"}},
		{"applicant-admin@example.test", model.Name{LastName: "Крылова", FirstName: "Ольга", MiddleName: "Викторовна"}},
		{"applicant-group@example.test", model.Name{LastName: "Попов", FirstName: "Артем", MiddleName: "Сергеевич"}},
		{"applicant-transfer@example.test", model.Name{LastName: "Васильева", FirstName: "Дарья", MiddleName: "Олеговна"}},
	}
	for _, u := range users {
		if err = ensureTestUser(ctx, tx, u.email, password, u.name); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
 INSERT INTO study_groups(institution_id,name)
 SELECT id,'ПМИ247' FROM institutions WHERE name='Заведение А' ON CONFLICT DO NOTHING;
 INSERT INTO group_application_reviewers(institution_id,group_id,user_id)
 SELECT g.institution_id,g.id,u.id FROM study_groups g JOIN institutions i ON i.id=g.institution_id
 JOIN users u ON u.email IN ('admin@example.test','teacher@example.test')
 JOIN role_assignments r ON r.institution_id=i.id AND r.user_id=u.id AND r.role IN ('admin','teacher')
 WHERE i.name='Заведение А' AND g.name='ПМИ249' ON CONFLICT DO NOTHING;
 INSERT INTO institution_members(institution_id,user_id)
 SELECT i.id,u.id FROM institutions i CROSS JOIN users u WHERE i.name='Заведение А'
 AND u.email IN ('applicant-group@example.test','applicant-transfer@example.test');
 INSERT INTO group_members(institution_id,group_id,user_id)
 SELECT g.institution_id,g.id,u.id FROM study_groups g JOIN institutions i ON i.id=g.institution_id
 CROSS JOIN users u WHERE i.name='Заведение А' AND g.name='ПМИ249'
 AND u.email IN ('applicant-group@example.test','applicant-transfer@example.test');
 INSERT INTO role_assignments(institution_id,user_id,role,group_id)
 SELECT g.institution_id,g.user_id,'student',g.group_id FROM group_members g JOIN users u ON u.id=g.user_id
 WHERE u.email IN ('applicant-group@example.test','applicant-transfer@example.test');
 INSERT INTO institution_applications(user_id,institution_id,requested_role,group_id)
 SELECT u.id,g.institution_id,'student',g.id FROM study_groups g JOIN institutions i ON i.id=g.institution_id
 CROSS JOIN users u WHERE i.name='Заведение А' AND g.name='ПМИ249' AND u.email='applicant-student@example.test';
 INSERT INTO institution_applications(user_id,institution_id,requested_role)
 SELECT u.id,i.id,'teacher' FROM users u CROSS JOIN institutions i WHERE u.email='applicant-teacher@example.test' AND i.name='Заведение А';
 INSERT INTO application_disciplines(application_id,institution_id,discipline_id)
 SELECT a.id,a.institution_id,d.id FROM institution_applications a JOIN users u ON u.id=a.user_id
 JOIN disciplines d ON d.institution_id=a.institution_id AND d.name='Математика' WHERE u.email='applicant-teacher@example.test';
 INSERT INTO institution_applications(user_id,institution_id,requested_role,position,comment)
 SELECT u.id,i.id,'admin','Методист','Подключение для работы с учебными группами' FROM institutions i CROSS JOIN users u
 WHERE i.name='Заведение А' AND u.email='applicant-admin@example.test';
 INSERT INTO institution_applications(user_id,institution_id,requested_role,group_id,kind,source_institution_id,source_group_id)
 SELECT u.id,g.institution_id,'student',g.id,'group_change',g.institution_id,source.id
 FROM study_groups g JOIN institutions i ON i.id=g.institution_id
 JOIN study_groups source ON source.institution_id=i.id AND source.name='ПМИ249'
 CROSS JOIN users u WHERE i.name='Заведение А' AND g.name='ПМИ247' AND u.email='applicant-group@example.test';
 INSERT INTO institution_applications(user_id,institution_id,requested_role,kind,source_institution_id,group_id)
 SELECT u.id,g.institution_id,'student','institution_change',old.id,g.id
 FROM study_groups g JOIN institutions i ON i.id=g.institution_id
 JOIN institutions old ON old.name='Заведение А' CROSS JOIN users u
 WHERE i.name='Заведение Б' AND g.id=(SELECT min(id) FROM study_groups WHERE institution_id=i.id)
 AND u.email='applicant-transfer@example.test';
 `)
	return err
}
