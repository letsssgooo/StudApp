CREATE TABLE lesson_series (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    institution_id BIGINT NOT NULL REFERENCES institutions(id),
    discipline_id BIGINT NOT NULL,
    teacher_id BIGINT NOT NULL REFERENCES users(id),
    group_ids BIGINT[] NOT NULL CHECK (cardinality(group_ids) > 0),
    starts_local TIMESTAMP NOT NULL,
    ends_local TIMESTAMP NOT NULL,
    pair_number INTEGER CHECK (pair_number BETWEEN 1 AND 20),
    CHECK (ends_local > starts_local AND ends_local::date < starts_local::date + 7),
    UNIQUE (institution_id, id),
    FOREIGN KEY (institution_id, discipline_id) REFERENCES disciplines(institution_id, id)
);

CREATE INDEX lesson_series_institution_idx ON lesson_series(institution_id, id);

CREATE TABLE lesson_series_details (
    series_id BIGINT NOT NULL REFERENCES lesson_series(id),
    effective_from TIMESTAMPTZ NOT NULL,
    info JSONB NOT NULL,
    PRIMARY KEY (series_id, effective_from)
);

ALTER TABLE lessons
    ADD COLUMN series_id BIGINT,
    ADD COLUMN occurrence_date DATE,
    ADD CHECK ((series_id IS NULL) = (occurrence_date IS NULL)),
    ADD FOREIGN KEY (institution_id, series_id) REFERENCES lesson_series(institution_id, id),
    ADD UNIQUE (series_id, occurrence_date);
