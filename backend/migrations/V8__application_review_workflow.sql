-- Старый демонстрационный аккаунт совмещал студента А и преподавателя Б.
-- Разделяем именно эти тестовые назначения, сохраняя занятия и их события.
DO $$
DECLARE
    student_id BIGINT;
    new_teacher_id BIGINT;
    institution_a BIGINT;
    institution_b BIGINT;
BEGIN
    SELECT id INTO student_id FROM users WHERE email = 'student@example.test';
    SELECT id INTO institution_a FROM institutions WHERE name = 'Заведение А';
    SELECT id INTO institution_b FROM institutions WHERE name = 'Заведение Б';
    IF EXISTS (SELECT 1 FROM institution_members WHERE user_id = student_id AND institution_id = institution_a)
       AND EXISTS (SELECT 1 FROM institution_members WHERE user_id = student_id AND institution_id = institution_b) THEN
        INSERT INTO users (email, password_hash, first_name, last_name, middle_name)
        SELECT 'teacher-b@example.test', password_hash, 'Сергей', 'Громов', 'Викторович'
        FROM users WHERE id = student_id RETURNING id INTO new_teacher_id;
        INSERT INTO institution_members VALUES (institution_b, new_teacher_id);
        INSERT INTO group_members (institution_id, group_id, user_id)
        SELECT institution_id, group_id, new_teacher_id FROM group_members
        WHERE institution_id = institution_b AND user_id = student_id;
        INSERT INTO role_assignments (institution_id, user_id, role, group_id, discipline_id)
        SELECT institution_id, new_teacher_id, role, group_id, discipline_id FROM role_assignments
        WHERE institution_id = institution_b AND user_id = student_id;
        UPDATE lesson_events e SET teacher_id = new_teacher_id FROM lessons l
        WHERE l.id = e.lesson_id AND l.institution_id = institution_b AND e.teacher_id = student_id;
        UPDATE lessons l SET teacher_id = new_teacher_id
        WHERE l.institution_id = institution_b AND l.teacher_id = student_id;
        DELETE FROM institution_members WHERE institution_id = institution_b AND user_id = student_id;
        UPDATE account_sessions SET institution_id = NULL WHERE user_id = student_id AND institution_id = institution_b;
    END IF;
END $$;

ALTER TABLE institution_members ADD CONSTRAINT institution_members_single_user UNIQUE (user_id);
ALTER TABLE users ADD COLUMN name_version BIGINT NOT NULL DEFAULT 1 CHECK (name_version > 0);

ALTER TABLE institution_applications
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'join' CHECK (kind IN ('join','group_change','institution_change')),
    ADD COLUMN source_institution_id BIGINT REFERENCES institutions(id),
    ADD COLUMN source_group_id BIGINT,
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
    ADD COLUMN assigned_reviewer_id BIGINT REFERENCES users(id),
    ADD COLUMN review_comment TEXT NOT NULL DEFAULT '' CHECK (length(review_comment) <= 500),
    ADD COLUMN reviewed_by BIGINT REFERENCES users(id),
    ADD COLUMN reviewed_at TIMESTAMPTZ,
    ADD FOREIGN KEY (source_institution_id, source_group_id) REFERENCES study_groups(institution_id,id),
    ADD CHECK (
        (kind='join' AND source_institution_id IS NULL AND source_group_id IS NULL)
        OR (kind='group_change' AND source_institution_id IS NOT NULL AND source_institution_id= institution_id AND requested_role='student')
        OR (kind='institution_change' AND source_institution_id IS NOT NULL AND source_institution_id<>institution_id AND source_group_id IS NULL)
    );

UPDATE institution_applications SET updated_at=created_at;
UPDATE institution_applications SET status='rejected',review_comment='Подайте новую заявку с актуальными данными.',
    reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP,version=version+1 WHERE status='needs_clarification';

ALTER TABLE institution_applications DROP CONSTRAINT institution_applications_status_check;
ALTER TABLE institution_applications ADD CHECK (status IN ('pending','approved','rejected','withdrawn'));
DROP INDEX institution_applications_active_idx;
CREATE UNIQUE INDEX institution_applications_active_idx ON institution_applications(user_id) WHERE status='pending';
CREATE INDEX institution_applications_reviewer_idx ON institution_applications(institution_id,assigned_reviewer_id,status);

CREATE TABLE group_application_reviewers (
    institution_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    PRIMARY KEY (institution_id,group_id,user_id),
    FOREIGN KEY (institution_id,group_id) REFERENCES study_groups(institution_id,id) ON DELETE CASCADE,
    FOREIGN KEY (institution_id,user_id) REFERENCES institution_members(institution_id,user_id) ON DELETE CASCADE
);
