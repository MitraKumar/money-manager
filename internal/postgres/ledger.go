// Package postgres implements the ledger store using PostgreSQL.
package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LedgerStore struct {
	pool *pgxpool.Pool
}

var _ ledger.Store = (*LedgerStore)(nil)

func NewLedgerStore(pool *pgxpool.Pool) *LedgerStore {
	return &LedgerStore{pool: pool}
}

const createAccount = `
	WITH owner AS (
		SELECT id, currency_code, ($6::timestamptz AT TIME ZONE timezone)::date AS as_of
		FROM users WHERE id = $1::text::uuid
	), created AS (
		INSERT INTO accounts (id, user_id, name, kind, opening_balance_minor, opening_date,
			creation_request_id, creation_request_hash)
		SELECT gen_random_uuid(), id, $2, $3, $4, $5::text::date, $7::text::uuid, $8 FROM owner
		ON CONFLICT (user_id, creation_request_id) DO NOTHING
		RETURNING *
	)
	SELECT a.id::text, a.name, a.kind, a.opening_balance_minor, to_char(a.opening_date, 'YYYY-MM-DD'),
		o.currency_code, to_char(o.as_of, 'YYYY-MM-DD'),
		(CASE WHEN a.opening_date > o.as_of THEN 0 ELSE a.opening_balance_minor END)::text
	FROM created a JOIN owner o ON a.user_id = o.id`

func (s *LedgerStore) CreateAccount(ctx context.Context, ownerID, key string, in ledger.AccountInput, now time.Time) (ledger.AccountCreation, error) {
	// Version the canonical request fields independently of the evolving API and
	// account row. Do not copy the original account name or balance into retry metadata.
	payload, err := json.Marshal(struct {
		Version             int
		Name                string
		Kind                string
		OpeningBalanceMinor int64
		OpeningDate         string
	}{1, in.Name, in.Kind, in.OpeningBalanceMinor, in.OpeningDate})
	if err != nil {
		return ledger.AccountCreation{}, fmt.Errorf("encode account creation fields: %w", err)
	}
	digest := sha256.Sum256(payload)
	account, err := scanAccount(s.pool.QueryRow(ctx, createAccount,
		ownerID, in.Name, in.Kind, in.OpeningBalanceMinor, in.OpeningDate, now, key, digest[:]))
	if err == nil {
		return ledger.AccountCreation{Account: account, Created: true}, nil
	}
	if !errors.Is(err, ledger.ErrNotFound) {
		return ledger.AccountCreation{}, err
	}

	// Use a separate statement after ON CONFLICT so it sees a concurrent winner
	// that committed after the insert statement's READ COMMITTED snapshot.
	var id string
	var original []byte
	err = s.pool.QueryRow(ctx, `SELECT id::text, creation_request_hash FROM accounts
		WHERE user_id = $1::text::uuid AND creation_request_id = $2::text::uuid`, ownerID, key).Scan(&id, &original)
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.AccountCreation{}, ledger.ErrNotFound
	}
	if err != nil {
		return ledger.AccountCreation{}, fmt.Errorf("read prior account creation: %w", err)
	}
	if !bytes.Equal(original, digest[:]) {
		return ledger.AccountCreation{}, ledger.ErrAccountCreationConflict
	}
	account, err = s.Account(ctx, ownerID, id, now)
	return ledger.AccountCreation{Account: account}, err
}

const readAccount = `
	WITH owned_account AS (
		SELECT a.*, u.currency_code, ($3::timestamptz AT TIME ZONE u.timezone)::date AS as_of
		FROM accounts a JOIN users u ON a.user_id = u.id
		WHERE a.user_id = $1::text::uuid AND a.id = $2::text::uuid
	)
	SELECT a.id::text, a.name, a.kind, a.opening_balance_minor, to_char(a.opening_date, 'YYYY-MM-DD'),
		a.currency_code, to_char(a.as_of, 'YYYY-MM-DD'),
		(CASE WHEN a.opening_date > a.as_of THEN 0 ELSE a.opening_balance_minor + COALESCE((
			SELECT SUM(CASE WHEN t.kind = 'income' OR t.destination_account_id = a.id
				THEN t.amount_minor ELSE -t.amount_minor END)
			FROM transactions t
			WHERE t.user_id = a.user_id AND t.deleted_at IS NULL
				AND (t.account_id = a.id OR t.destination_account_id = a.id)
				AND t.occurred_on BETWEEN a.opening_date AND a.as_of
		), 0) END)::text
	FROM owned_account a`

func (s *LedgerStore) Account(ctx context.Context, ownerID, id string, now time.Time) (ledger.Account, error) {
	return scanAccount(s.pool.QueryRow(ctx, readAccount, ownerID, id, now))
}

type scanner interface {
	Scan(...any) error
}

func scanAccount(r scanner) (ledger.Account, error) {
	var a ledger.Account
	err := r.Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalanceMinor, &a.OpeningDate,
		&a.Currency, &a.BalanceAsOf, &a.BalanceMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Account{}, ledger.ErrNotFound
	}
	if err != nil {
		return ledger.Account{}, fmt.Errorf("read ledger account: %w", err)
	}
	// SUM(bigint) is PostgreSQL numeric. Its integer text form remains exact
	// when the derived balance exceeds the range of a single transaction.
	return a, nil
}

const transactionFields = `
	t.id::text, t.kind::text, t.account_id::text, COALESCE(t.destination_account_id::text, ''),
	COALESCE(t.category_id::text, ''), t.amount_minor, to_char(t.occurred_on, 'YYYY-MM-DD'), t.description,
	u.currency_code, t.revision, (t.deleted_at IS NOT NULL)`

const readTransaction = `SELECT ` + transactionFields + `
	FROM transactions t JOIN users u ON t.user_id = u.id
	WHERE t.user_id = $1::text::uuid AND t.id = $2::text::uuid`

const insertTransaction = `
	WITH inserted AS (
		INSERT INTO transactions (id, user_id, kind, account_id, destination_account_id,
			category_id, amount_minor, occurred_on, description)
		VALUES ($2::text::uuid, $1::text::uuid, $3::text::transaction_kind, $4::text::uuid,
			$5::text::uuid, $6::text::uuid, $7, $8::text::date, $9)
		ON CONFLICT (id) DO NOTHING
		RETURNING *
	)
	SELECT ` + transactionFields + ` FROM inserted t JOIN users u ON t.user_id = u.id`

func (s *LedgerStore) CreateTransaction(ctx context.Context, ownerID string, in ledger.TransactionInput) (ledger.Creation, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return ledger.Creation{}, fmt.Errorf("begin ledger transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	saved, deleted, err := scanTransaction(tx.QueryRow(ctx, readTransaction, ownerID, in.ID))
	switch {
	case err == nil:
		replayed, replayErr := replay(saved, deleted, in)
		return finishCreation(ctx, tx, replayed, replayErr)
	case !errors.Is(err, pgx.ErrNoRows):
		return ledger.Creation{}, fmt.Errorf("check prior ledger transaction: %w", err)
	}

	// Validate both accounts and category within the insert transaction, so
	// availability and accounting-date checks are not separated from the write.
	if err := checkReferences(ctx, tx, ownerID, in); err != nil {
		return ledger.Creation{}, err
	}
	saved, _, err = scanTransaction(tx.QueryRow(ctx, insertTransaction, ownerID, in.ID, in.Kind, in.AccountID,
		in.DestinationAccountID, in.CategoryID, in.AmountMinor, in.OccurredOn, in.Description))
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent insert may have won. A subsequent READ COMMITTED
		// statement can see it; still only look up rows owned by this caller.
		saved, deleted, err = scanTransaction(tx.QueryRow(ctx, readTransaction, ownerID, in.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ledger.Creation{}, ledger.ErrConflict
		}
		if err != nil {
			return ledger.Creation{}, fmt.Errorf("read concurrent ledger transaction: %w", err)
		}
		replayed, replayErr := replay(saved, deleted, in)
		return finishCreation(ctx, tx, replayed, replayErr)
	}
	if err != nil {
		return ledger.Creation{}, fmt.Errorf("insert ledger transaction: %w", err)
	}
	return finishCreation(ctx, tx, ledger.Creation{Entry: saved, Created: true}, nil)
}

func finishCreation(ctx context.Context, tx pgx.Tx, result ledger.Creation, err error) (ledger.Creation, error) {
	if err != nil {
		return ledger.Creation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Creation{}, fmt.Errorf("commit ledger transaction: %w", err)
	}
	return result, nil
}

func replay(saved ledger.Transaction, deleted bool, in ledger.TransactionInput) (ledger.Creation, error) {
	// The MVP can only create or list rows. Do not treat an edited record
	// as the original receipt when a later feature adds persisted edits.
	if deleted || saved.Revision != 1 || saved.Kind != in.Kind || saved.AccountID != in.AccountID ||
		value(saved.DestinationAccountID) != value(in.DestinationAccountID) ||
		value(saved.CategoryID) != value(in.CategoryID) || saved.AmountMinor != in.AmountMinor ||
		saved.OccurredOn != in.OccurredOn || saved.Description != in.Description {
		return ledger.Creation{}, ledger.ErrConflict
	}
	return ledger.Creation{Entry: saved}, nil
}

func checkReferences(ctx context.Context, tx pgx.Tx, ownerID string, in ledger.TransactionInput) error {
	rows, err := tx.Query(ctx, `SELECT to_char(opening_date, 'YYYY-MM-DD') FROM accounts
		WHERE user_id = $1::text::uuid AND archived_at IS NULL
			AND id IN ($2::text::uuid, $3::text::uuid)
		ORDER BY id FOR SHARE`, ownerID, in.AccountID, in.DestinationAccountID)
	if err != nil {
		return fmt.Errorf("look up ledger accounts: %w", err)
	}
	count, beforeOpening := 0, false
	for rows.Next() {
		var openingDate string
		if err := rows.Scan(&openingDate); err != nil {
			rows.Close()
			return fmt.Errorf("read ledger account date: %w", err)
		}
		count++
		beforeOpening = beforeOpening || in.OccurredOn < openingDate
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("look up ledger accounts: %w", err)
	}
	expected := 1
	if in.DestinationAccountID != nil {
		expected = 2
	}
	if count != expected {
		return ledger.ErrNotFound
	}
	if beforeOpening {
		return &ledger.ValidationError{Field: "occurredOn", Message: "must be on or after each account's opening date"}
	}
	if in.CategoryID != nil {
		var found int
		err := tx.QueryRow(ctx, `SELECT 1 FROM categories
			WHERE user_id = $1::text::uuid AND id = $2::text::uuid
				AND kind = $3::text::transaction_kind AND archived_at IS NULL
			FOR SHARE`, ownerID, in.CategoryID, in.Kind).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return ledger.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("look up ledger category: %w", err)
		}
	}
	return nil
}

const listTransactions = `SELECT ` + transactionFields + `
	FROM transactions t JOIN users u ON t.user_id = u.id
	WHERE t.user_id = $1::text::uuid AND t.deleted_at IS NULL
		AND ($2::text IS NULL OR t.account_id = $2::text::uuid OR t.destination_account_id = $2::text::uuid)
		AND ($3::text IS NULL OR t.occurred_on >= $3::text::date)
		AND ($4::text IS NULL OR t.occurred_on <= $4::text::date)
		AND ($5::text IS NULL OR (t.occurred_on, t.id) < ($5::text::date, $6::text::uuid))
	ORDER BY t.occurred_on DESC, t.id DESC
	LIMIT $7`

func (s *LedgerStore) List(ctx context.Context, ownerID string, query ledger.ListQuery) (ledger.Page, error) {
	if query.AccountID != "" {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM accounts WHERE user_id = $1::text::uuid AND id = $2::text::uuid
		)`, ownerID, query.AccountID).Scan(&exists); err != nil {
			return ledger.Page{}, fmt.Errorf("look up ledger filter account: %w", err)
		}
		if !exists {
			return ledger.Page{}, ledger.ErrNotFound
		}
	}
	var afterDate, afterID *string
	if query.After != nil {
		afterDate, afterID = &query.After.OccurredOn, &query.After.ID
	}
	rows, err := s.pool.Query(ctx, listTransactions, ownerID, optional(query.AccountID),
		optional(query.From), optional(query.To), afterDate, afterID, query.Limit+1)
	if err != nil {
		return ledger.Page{}, fmt.Errorf("list ledger transactions: %w", err)
	}
	defer rows.Close()

	page := ledger.Page{Items: make([]ledger.Transaction, 0, query.Limit)}
	for rows.Next() {
		entry, _, err := scanTransaction(rows)
		if err != nil {
			return ledger.Page{}, fmt.Errorf("read listed ledger transaction: %w", err)
		}
		if len(page.Items) == query.Limit {
			prior := page.Items[len(page.Items)-1]
			page.Next = &ledger.Position{OccurredOn: prior.OccurredOn, ID: prior.ID}
			break
		}
		page.Items = append(page.Items, entry)
	}
	if err := rows.Err(); err != nil {
		return ledger.Page{}, fmt.Errorf("list ledger transactions: %w", err)
	}
	return page, nil
}

func scanTransaction(r scanner) (ledger.Transaction, bool, error) {
	var t ledger.Transaction
	var destID, categoryID string
	var deleted bool
	err := r.Scan(&t.ID, &t.Kind, &t.AccountID, &destID, &categoryID, &t.AmountMinor,
		&t.OccurredOn, &t.Description, &t.Currency, &t.Revision, &deleted)
	t.DestinationAccountID = optional(destID)
	t.CategoryID = optional(categoryID)
	return t, deleted, err
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
