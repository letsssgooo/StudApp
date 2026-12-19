ALTER TABLE users
    ADD COLUMN first_name TEXT NOT NULL DEFAULT '' CHECK (length(first_name) <= 100 AND first_name = btrim(first_name)),
    ADD COLUMN last_name TEXT NOT NULL DEFAULT '' CHECK (length(last_name) <= 100 AND last_name = btrim(last_name)),
    ADD COLUMN middle_name TEXT NOT NULL DEFAULT '' CHECK (length(middle_name) <= 100 AND middle_name = btrim(middle_name)),
    ADD CONSTRAINT users_name_together CHECK (
        (first_name = '' AND last_name = '' AND middle_name = '') OR
        (first_name <> '' AND last_name <> '')
    );
