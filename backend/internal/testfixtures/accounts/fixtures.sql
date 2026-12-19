-- Вся подготовка примера и отметка о ее выполнении входят в одну транзакцию.
INSERT INTO institutions (name) VALUES ('Заведение А'), ('Заведение Б');

INSERT INTO disciplines (institution_id, name)
SELECT i.id, d.name
FROM (VALUES
    ('Заведение А', 'Математика'),
    ('Заведение А', 'История'),
    ('Заведение Б', 'Информатика')
) AS d(institution, name)
JOIN institutions i ON i.name = d.institution;

INSERT INTO study_groups (institution_id, name)
SELECT id, 'ПМИ249' FROM institutions WHERE name = 'Заведение А';

INSERT INTO institution_members (institution_id, user_id)
SELECT i.id, u.id
FROM (VALUES
    ('Заведение А', 'admin@example.test'),
    ('Заведение Б', 'admin-b@example.test'),
    ('Заведение А', 'teacher@example.test'),
    ('Заведение А', 'student@example.test'),
    ('Заведение Б', 'teacher-b@example.test'),
    ('Заведение А', 'single@example.test')
) AS m(institution, email)
JOIN institutions i ON i.name = m.institution
JOIN users u ON u.email = m.email;

INSERT INTO group_members (institution_id, group_id, user_id)
SELECT i.id, g.id, u.id FROM institutions i
JOIN study_groups g ON g.institution_id = i.id AND g.name = 'ПМИ249'
JOIN users u ON u.email = 'student@example.test'
WHERE i.name = 'Заведение А';

INSERT INTO role_assignments (institution_id, user_id, role, group_id, discipline_id)
SELECT i.id, u.id, a.role, g.id, d.id
FROM (VALUES
    ('Заведение А', 'admin@example.test', 'admin', NULL, NULL),
    ('Заведение Б', 'admin-b@example.test', 'admin', NULL, NULL),
    ('Заведение А', 'teacher@example.test', 'teacher', NULL, 'Математика'),
    ('Заведение А', 'student@example.test', 'student', 'ПМИ249', NULL),
    ('Заведение Б', 'teacher-b@example.test', 'teacher', NULL, 'Информатика'),
    ('Заведение А', 'single@example.test', 'student', NULL, NULL)
) AS a(institution, email, role, study_group, discipline)
JOIN institutions i ON i.name = a.institution
JOIN users u ON u.email = a.email
LEFT JOIN study_groups g ON g.institution_id = i.id AND g.name = a.study_group
LEFT JOIN disciplines d ON d.institution_id = i.id AND d.name = a.discipline;
