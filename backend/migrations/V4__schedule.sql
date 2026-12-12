ALTER TABLE institutions ADD COLUMN time_zone text NOT NULL DEFAULT 'UTC';

CREATE TABLE lessons (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    institution_id bigint NOT NULL REFERENCES institutions(id),
    discipline_id bigint NOT NULL,
    teacher_id bigint NOT NULL REFERENCES users(id),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    cancelled boolean NOT NULL DEFAULT false,
    UNIQUE (institution_id, id),
    FOREIGN KEY (institution_id, discipline_id) REFERENCES disciplines(institution_id, id)
);
CREATE INDEX lessons_week_idx ON lessons (institution_id, starts_at, id);

CREATE TABLE lesson_groups (
    institution_id bigint NOT NULL,
    lesson_id bigint NOT NULL,
    group_id bigint NOT NULL,
    PRIMARY KEY (lesson_id, group_id),
    FOREIGN KEY (institution_id, lesson_id) REFERENCES lessons(institution_id, id),
    FOREIGN KEY (institution_id, group_id) REFERENCES study_groups(institution_id, id)
);

-- Событие для notifications сохраняется в одной транзакции с изменением занятия.
CREATE TABLE lesson_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    lesson_id bigint NOT NULL REFERENCES lessons(id),
    kind text NOT NULL CHECK (kind IN ('moved', 'cancelled')),
    group_ids bigint[] NOT NULL,
    teacher_id bigint NOT NULL REFERENCES users(id),
    old_start timestamptz NOT NULL,
    old_end timestamptz NOT NULL,
    new_start timestamptz NOT NULL,
    new_end timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
