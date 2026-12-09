-- +goose Up
ALTER TABLE categories
    ADD COLUMN parent_id uuid,
    ADD CONSTRAINT categories_parent_not_self CHECK (parent_id <> id),
    ADD CONSTRAINT categories_parent_owner_kind_fk
        FOREIGN KEY (user_id, parent_id, kind) REFERENCES categories (user_id, id, kind);

CREATE INDEX categories_user_parent_idx ON categories (user_id, parent_id)
    WHERE parent_id IS NOT NULL;

CREATE TABLE tags (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    name text NOT NULL,
    archived_at timestamptz,
    CONSTRAINT tags_user_id_key UNIQUE (user_id, id),
    CONSTRAINT tags_name_check CHECK (char_length(name) BETWEEN 1 AND 120 AND btrim(name) <> '')
);

-- +goose Down
DROP TABLE tags;
DROP INDEX categories_user_parent_idx;
ALTER TABLE categories
    DROP CONSTRAINT categories_parent_owner_kind_fk,
    DROP CONSTRAINT categories_parent_not_self,
    DROP COLUMN parent_id;
