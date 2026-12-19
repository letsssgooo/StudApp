CREATE TABLE lesson_materials (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    institution_id BIGINT NOT NULL,
    lesson_id BIGINT NOT NULL,
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    url TEXT NOT NULL CHECK (length(url) BETWEEN 1 AND 2048),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (institution_id, id),
    FOREIGN KEY (institution_id, lesson_id) REFERENCES lessons(institution_id, id) ON DELETE CASCADE
);

CREATE TABLE lesson_assignments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    institution_id BIGINT NOT NULL,
    lesson_id BIGINT NOT NULL,
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 4000),
    url TEXT NOT NULL DEFAULT '' CHECK (length(url) <= 2048),
    due_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (institution_id, id),
    FOREIGN KEY (institution_id, lesson_id) REFERENCES lessons(institution_id, id) ON DELETE CASCADE
);

CREATE INDEX lesson_materials_lesson_idx ON lesson_materials(institution_id, lesson_id, id);
CREATE INDEX lesson_assignments_lesson_idx ON lesson_assignments(institution_id, lesson_id, id);
