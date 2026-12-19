CREATE TABLE schedule_slots (
    institution_id BIGINT NOT NULL REFERENCES institutions(id),
    number INTEGER NOT NULL CHECK (number BETWEEN 1 AND 20),
    starts_at TIME NOT NULL,
    ends_at TIME NOT NULL CHECK (ends_at > starts_at),
    PRIMARY KEY (institution_id, number)
);

ALTER TABLE lessons
    ADD COLUMN pair_number INTEGER CHECK (pair_number BETWEEN 1 AND 20),
    ADD COLUMN lesson_type TEXT NOT NULL DEFAULT 'unspecified' CHECK (lesson_type IN ('unspecified', 'lecture', 'seminar', 'practice', 'laboratory', 'consultation', 'credit', 'exam')),
    ADD COLUMN lesson_format TEXT NOT NULL DEFAULT 'unspecified' CHECK (lesson_format IN ('unspecified', 'offline', 'online')),
    ADD COLUMN topic TEXT NOT NULL DEFAULT '' CHECK (length(topic) <= 200),
    ADD COLUMN room TEXT NOT NULL DEFAULT '' CHECK (length(room) <= 100),
    ADD COLUMN address TEXT NOT NULL DEFAULT '' CHECK (length(address) <= 300),
    ADD COLUMN meeting_url TEXT NOT NULL DEFAULT '' CHECK (length(meeting_url) <= 2048),
    ADD COLUMN description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    ADD CONSTRAINT lessons_place_check CHECK (
        (lesson_format = 'unspecified' AND room = '' AND address = '' AND meeting_url = '') OR
        (lesson_format = 'offline' AND btrim(room) <> '' AND btrim(address) <> '' AND meeting_url = '') OR
        (lesson_format = 'online' AND room = '' AND address = '')
    );

-- Номер старого занятия можно определить только при совпадении с сеткой.
WITH defaults(number, starts_at, ends_at) AS (VALUES
    (1, TIME '08:00', TIME '09:20'), (2, TIME '09:30', TIME '10:50'),
    (3, TIME '11:10', TIME '12:30'), (4, TIME '13:00', TIME '14:20'),
    (5, TIME '14:40', TIME '16:00'), (6, TIME '16:20', TIME '17:40'),
    (7, TIME '18:10', TIME '19:30'), (8, TIME '19:40', TIME '21:00')
)
UPDATE lessons l SET pair_number = s.number
FROM institutions i, defaults s
WHERE i.id = l.institution_id
  AND (l.starts_at AT TIME ZONE i.time_zone)::date = (l.ends_at AT TIME ZONE i.time_zone)::date
  AND (l.starts_at AT TIME ZONE i.time_zone)::time = s.starts_at
  AND (l.ends_at AT TIME ZONE i.time_zone)::time = s.ends_at;
