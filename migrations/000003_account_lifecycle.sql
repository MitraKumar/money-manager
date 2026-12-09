-- +goose Up
ALTER TABLE accounts
    ADD COLUMN hidden boolean NOT NULL DEFAULT false,
    ADD COLUMN exclude_from_totals boolean NOT NULL DEFAULT false,
    ADD COLUMN sort_order integer NOT NULL DEFAULT 2147483647,
    ADD CONSTRAINT accounts_sort_order_check CHECK (sort_order >= 0);

-- +goose Down
ALTER TABLE accounts
    DROP CONSTRAINT accounts_sort_order_check,
    DROP COLUMN sort_order,
    DROP COLUMN exclude_from_totals,
    DROP COLUMN hidden;
