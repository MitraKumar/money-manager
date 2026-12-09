-- +goose Up
ALTER TABLE accounts
    ADD COLUMN creation_request_id uuid,
    ADD COLUMN creation_request_hash bytea,
    ADD CONSTRAINT accounts_creation_request_pair CHECK (
        (creation_request_id IS NULL AND creation_request_hash IS NULL)
        OR (creation_request_id IS NOT NULL AND creation_request_hash IS NOT NULL
            AND octet_length(creation_request_hash) = 32)
    ),
    ADD CONSTRAINT accounts_owner_creation_request_key UNIQUE (user_id, creation_request_id);

-- +goose Down
ALTER TABLE accounts
    DROP CONSTRAINT accounts_owner_creation_request_key,
    DROP CONSTRAINT accounts_creation_request_pair,
    DROP COLUMN creation_request_hash,
    DROP COLUMN creation_request_id;
