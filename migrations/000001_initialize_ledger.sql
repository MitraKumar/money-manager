-- +goose Up
CREATE TYPE transaction_kind AS ENUM ('income', 'expense', 'transfer');

CREATE TABLE users (
    id uuid PRIMARY KEY,
    identity_issuer text NOT NULL,
    identity_subject text NOT NULL,
    display_name text,
    email text,
    currency_code varchar(3) NOT NULL,
    timezone text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_identity_key UNIQUE (identity_issuer, identity_subject)
);

CREATE TABLE accounts (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    name text NOT NULL,
    kind text NOT NULL,
    opening_balance_minor bigint NOT NULL DEFAULT 0,
    opening_date date NOT NULL,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_user_id_key UNIQUE (user_id, id),
    CONSTRAINT accounts_opening_balance_range CHECK (
        opening_balance_minor BETWEEN -9007199254740991 AND 9007199254740991
    )
);

CREATE TABLE categories (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    name text NOT NULL,
    kind transaction_kind NOT NULL,
    archived_at timestamptz,
    CONSTRAINT categories_user_id_kind_key UNIQUE (user_id, id, kind),
    CONSTRAINT categories_kind_check CHECK (kind IN ('income', 'expense'))
);

CREATE TABLE transactions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    kind transaction_kind NOT NULL,
    account_id uuid NOT NULL,
    destination_account_id uuid,
    category_id uuid,
    amount_minor bigint NOT NULL,
    occurred_on date NOT NULL,
    description text NOT NULL,
    revision integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    CONSTRAINT transactions_source_account_owner_fk FOREIGN KEY (user_id, account_id)
        REFERENCES accounts (user_id, id),
    CONSTRAINT transactions_destination_account_owner_fk FOREIGN KEY (user_id, destination_account_id)
        REFERENCES accounts (user_id, id),
    CONSTRAINT transactions_category_owner_kind_fk FOREIGN KEY (user_id, category_id, kind)
        REFERENCES categories (user_id, id, kind),
    CONSTRAINT transactions_amount_range CHECK (amount_minor BETWEEN 1 AND 9007199254740991),
    CONSTRAINT transactions_revision_check CHECK (revision > 0),
    CONSTRAINT transactions_shape_check CHECK (
        (kind = 'transfer'
            AND destination_account_id IS NOT NULL
            AND destination_account_id <> account_id
            AND category_id IS NULL)
        OR (kind IN ('income', 'expense') AND destination_account_id IS NULL)
    )
);

CREATE INDEX transactions_user_date_id_idx ON transactions (user_id, occurred_on, id);
CREATE INDEX transactions_user_account_date_idx ON transactions (user_id, account_id, occurred_on);
CREATE INDEX transactions_user_destination_date_idx ON transactions (user_id, destination_account_id, occurred_on);

-- +goose Down
DROP TABLE transactions;
DROP TABLE categories;
DROP TABLE accounts;
DROP TABLE users;
DROP TYPE transaction_kind;
