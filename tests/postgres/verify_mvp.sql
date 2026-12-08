-- Run against a disposable migrated database. All fixtures are rolled back.
BEGIN;

CREATE FUNCTION pg_temp.expect_rejected(statement text, expected_state text, expected_constraint text)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    actual_state text;
    actual_constraint text;
BEGIN
    BEGIN
        EXECUTE statement;
    EXCEPTION WHEN OTHERS THEN
        GET STACKED DIAGNOSTICS actual_state = RETURNED_SQLSTATE, actual_constraint = CONSTRAINT_NAME;
        IF actual_state <> expected_state OR actual_constraint <> expected_constraint THEN
            RAISE EXCEPTION 'Expected % %, got % % for %',
                expected_state, expected_constraint, actual_state, actual_constraint, statement;
        END IF;
        RETURN;
    END;
    RAISE EXCEPTION 'Expected % to reject %', expected_constraint, statement;
END;
$$;

DO $$
DECLARE
    owner_a uuid := gen_random_uuid();
    owner_b uuid := gen_random_uuid();
    checking uuid := gen_random_uuid();
    savings uuid := gen_random_uuid();
    foreign_account uuid := gen_random_uuid();
    expense_category uuid := gen_random_uuid();
    foreign_category uuid := gen_random_uuid();
    income_category uuid := gen_random_uuid();
    entry_id uuid := gen_random_uuid();
    entry_sql constant text := 'INSERT INTO transactions
        (id, user_id, kind, account_id, destination_account_id, category_id, amount_minor, occurred_on, description, revision)
        VALUES (gen_random_uuid(), %L, %L, %L, %L, %L, %s, DATE ''2026-12-01'', ''Fixture entry'', %s)';
BEGIN
    INSERT INTO users (id, identity_issuer, identity_subject, currency_code, timezone)
    VALUES
        (owner_a, 'test-issuer:one', owner_a::text, 'INR', 'Asia/Kolkata'),
        (owner_b, 'test-issuer:two', owner_a::text, 'INR', 'Asia/Kolkata');
    PERFORM pg_temp.expect_rejected(
        format('INSERT INTO users (id, identity_issuer, identity_subject, currency_code, timezone)
            VALUES (gen_random_uuid(), ''test-issuer:one'', %L, ''INR'', ''Asia/Kolkata'')', owner_a::text),
        '23505', 'users_identity_key'
    );

    INSERT INTO accounts (id, user_id, name, kind, opening_balance_minor, opening_date)
    VALUES
        (checking, owner_a, 'Checking', 'bank', -10000, DATE '2026-12-01'),
        (savings, owner_a, 'Savings', 'savings', 0, DATE '2026-12-01'),
        (foreign_account, owner_b, 'Other checking', 'bank', 10000, DATE '2026-12-01');
    INSERT INTO categories (id, user_id, name, kind)
    VALUES
        (expense_category, owner_a, 'Groceries', 'expense'),
        (income_category, owner_a, 'Salary', 'income'),
        (foreign_category, owner_b, 'Other groceries', 'expense');

    INSERT INTO transactions (id, user_id, kind, account_id, category_id, amount_minor, occurred_on, description)
    VALUES
        (entry_id, owner_a, 'expense', checking, expense_category, 250, DATE '2026-12-01', 'Apples'),
        (gen_random_uuid(), owner_a, 'income', checking, income_category, 10000, DATE '2026-12-01', 'Salary'),
        (gen_random_uuid(), owner_a, 'expense', checking, NULL, 100, DATE '2026-12-01', 'Uncategorized');
    INSERT INTO transactions (id, user_id, kind, account_id, destination_account_id, amount_minor, occurred_on, description)
    VALUES (gen_random_uuid(), owner_a, 'transfer', checking, savings, 2000, DATE '2026-12-01', 'Move funds');

    IF (SELECT revision FROM transactions WHERE id = entry_id) <> 1 THEN
        RAISE EXCEPTION 'Expected initial revision 1';
    END IF;

    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', foreign_account, NULL, NULL, 100, 1),
        '23503', 'transactions_source_account_owner_fk');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'transfer', checking, foreign_account, NULL, 100, 1),
        '23503', 'transactions_destination_account_owner_fk');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, foreign_category, 100, 1),
        '23503', 'transactions_category_owner_kind_fk');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, income_category, 100, 1),
        '23503', 'transactions_category_owner_kind_fk');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'transfer', checking, checking, NULL, 100, 1),
        '23514', 'transactions_shape_check');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'transfer', checking, NULL, NULL, 100, 1),
        '23514', 'transactions_shape_check');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'transfer', checking, savings, expense_category, 100, 1),
        '23514', 'transactions_shape_check');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'income', checking, savings, NULL, 100, 1),
        '23514', 'transactions_shape_check');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, NULL, 0, 1),
        '23514', 'transactions_amount_range');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, NULL, -1, 1),
        '23514', 'transactions_amount_range');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, NULL, 9007199254740992, 1),
        '23514', 'transactions_amount_range');
    PERFORM pg_temp.expect_rejected(format(entry_sql, owner_a, 'expense', checking, NULL, NULL, 100, 0),
        '23514', 'transactions_revision_check');
    PERFORM pg_temp.expect_rejected(
        format('INSERT INTO accounts (id, user_id, name, kind, opening_balance_minor, opening_date)
            VALUES (gen_random_uuid(), %L, ''Big balance'', ''bank'', -9007199254740992, DATE ''2026-12-01'')', owner_a),
        '23514', 'accounts_opening_balance_range'
    );
    PERFORM pg_temp.expect_rejected(
        format('INSERT INTO categories (id, user_id, name, kind)
            VALUES (gen_random_uuid(), %L, ''Transfer'', ''transfer'')', owner_a),
        '23514', 'categories_kind_check'
    );
END;
$$;

ROLLBACK;
\echo 'MVP ledger schema checks passed; fixture rows rolled back.'
