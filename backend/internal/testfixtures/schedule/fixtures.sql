UPDATE institutions SET time_zone='Europe/Moscow' WHERE name IN ('Заведение А','Заведение Б');

INSERT INTO study_groups(institution_id,name)
SELECT id, CASE name WHEN 'Заведение А' THEN 'ЭАД248' ELSE 'ЭАД244' END
FROM institutions WHERE name IN ('Заведение А','Заведение Б')
ON CONFLICT DO NOTHING;

INSERT INTO group_members(institution_id,group_id,user_id)
SELECT g.institution_id,g.id,u.id FROM study_groups g
JOIN institutions i ON i.id=g.institution_id
JOIN users u ON u.email='single@example.test'
WHERE i.name='Заведение А' AND g.name='ЭАД248' ON CONFLICT DO NOTHING;

WITH examples(institution,discipline,teacher,study_group,starts) AS (VALUES
    ('Заведение А','Математика','teacher@example.test','ПМИ249','2026-12-11 10:00+03'::timestamptz),
    ('Заведение А','Математика','teacher@example.test','ПМИ249','2026-12-15 10:00+03'::timestamptz),
    ('Заведение А','Математика','teacher@example.test','ЭАД248','2026-12-10 11:00+03'::timestamptz),
    ('Заведение Б','Информатика','teacher-b@example.test','ЭАД244','2026-12-10 12:00+03'::timestamptz)
), inserted AS (
    INSERT INTO lessons(institution_id,discipline_id,teacher_id,starts_at,ends_at)
    SELECT i.id,d.id,u.id,e.starts,e.starts + interval '90 minutes'
    FROM examples e JOIN institutions i ON i.name=e.institution
    JOIN disciplines d ON d.institution_id=i.id AND d.name=e.discipline
    JOIN users u ON u.email=e.teacher
    RETURNING id,institution_id,starts_at
)
INSERT INTO lesson_groups(institution_id,lesson_id,group_id)
SELECT l.institution_id,l.id,g.id FROM inserted l
JOIN institutions i ON i.id=l.institution_id
JOIN examples e ON e.institution=i.name AND e.starts=l.starts_at
JOIN study_groups g ON g.institution_id=l.institution_id AND g.name=e.study_group;
