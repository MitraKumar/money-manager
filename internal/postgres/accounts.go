package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

// accountBalance uses one signed numeric expression for account detail and
// listing. PostgreSQL returns numeric from SUM(bigint); do not cast to bigint.
const accountBalance = `(CASE WHEN a.opening_date > a.as_of THEN 0 ELSE a.opening_balance_minor + COALESCE((
	SELECT SUM(CASE WHEN t.kind = 'income' OR t.destination_account_id = a.id
		THEN t.amount_minor ELSE -t.amount_minor END)
	FROM transactions t
	WHERE t.user_id = a.user_id AND t.deleted_at IS NULL
		AND (t.account_id = a.id OR t.destination_account_id = a.id)
		AND t.occurred_on BETWEEN a.opening_date AND a.as_of
), 0) END)`

// In an empty account list, the outer join still supplies the owner's
// currency and date. The empty ID makes that one row a metadata-only snapshot.
const accountColumns = `COALESCE(a.id::text, ''), COALESCE(a.name, ''), COALESCE(a.kind, ''),
	COALESCE(a.opening_balance_minor, 0), COALESCE(to_char(a.opening_date, 'YYYY-MM-DD'), ''),
	a.currency_code, to_char(a.as_of, 'YYYY-MM-DD'), COALESCE(` + accountBalance + `::text, '0'),
	COALESCE(a.hidden, false), (a.archived_at IS NOT NULL), COALESCE(a.exclude_from_totals, false),
	COALESCE(a.sort_order, 0)`

const readAccount = `
	WITH owned_account AS (
		SELECT a.*, u.currency_code, ($3::timestamptz AT TIME ZONE u.timezone)::date AS as_of
		FROM accounts a JOIN users u ON a.user_id = u.id
		WHERE a.user_id = $1::text::uuid AND a.id = $2::text::uuid
	)
	SELECT ` + accountColumns + ` FROM owned_account a`

func (s *LedgerStore) Account(ctx context.Context, ownerID, id string, now time.Time) (ledger.Account, error) {
	return scanAccount(s.pool.QueryRow(ctx, readAccount, ownerID, id, now))
}

const listAccounts = `
	WITH owned_accounts AS (
		SELECT a.*, u.currency_code, ($2::timestamptz AT TIME ZONE u.timezone)::date AS as_of
		FROM users u LEFT JOIN accounts a ON a.user_id = u.id AND ($3 OR a.archived_at IS NULL)
		WHERE u.id = $1::text::uuid
	)
	SELECT ` + accountColumns + ` FROM owned_accounts a
	ORDER BY a.kind COLLATE "C", a.sort_order, a.created_at, a.id`

func (s *LedgerStore) ListAccounts(ctx context.Context, ownerID string, query ledger.AccountListQuery, now time.Time) (ledger.AccountList, error) {
	rows, err := s.pool.Query(ctx, listAccounts, ownerID, now, query.IncludeArchived)
	if err != nil {
		return ledger.AccountList{}, fmt.Errorf("list ledger accounts: %w", err)
	}
	defer rows.Close()

	var total big.Int
	result := ledger.AccountList{Items: []ledger.Account{}}
	for rows.Next() {
		row, err := scanAccount(rows)
		if err != nil {
			return ledger.AccountList{}, err
		}
		result.Currency, result.BalanceAsOf = row.Currency, row.BalanceAsOf
		if row.ID == "" {
			continue
		}
		if !row.Archived && !row.ExcludeFromTotals {
			var balance big.Int
			if _, ok := balance.SetString(row.BalanceMinor, 10); !ok {
				return ledger.AccountList{}, errors.New("invalid stored account balance")
			}
			total.Add(&total, &balance)
		}
		if query.IncludeHidden || !row.Hidden {
			result.Items = append(result.Items, row)
		}
	}
	if err := rows.Err(); err != nil {
		return ledger.AccountList{}, fmt.Errorf("list ledger accounts: %w", err)
	}
	if result.Currency == "" {
		return ledger.AccountList{}, ledger.ErrNotFound
	}
	result.TotalBalanceMinor = total.String()
	return result, nil
}

const updateAccount = `
	UPDATE accounts SET
		name = COALESCE($3, name),
		kind = COALESCE($4, kind),
		hidden = COALESCE($5, hidden),
		archived_at = CASE
			WHEN $6::boolean THEN COALESCE(archived_at, $9::timestamptz)
			WHEN NOT $6::boolean THEN NULL
			ELSE archived_at
		END,
		exclude_from_totals = COALESCE($7, exclude_from_totals),
		sort_order = COALESCE($8, sort_order)
	WHERE user_id = $1::text::uuid AND id = $2::text::uuid`

func (s *LedgerStore) UpdateAccount(ctx context.Context, ownerID, id string, in ledger.AccountUpdate, now time.Time) (ledger.Account, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ledger.Account{}, fmt.Errorf("begin account update: %w", err)
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, updateAccount, ownerID, id, in.Name, in.Kind, in.Hidden, in.Archived, in.ExcludeFromTotals, in.SortOrder, now)
	if err != nil {
		return ledger.Account{}, fmt.Errorf("update ledger account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ledger.Account{}, ledger.ErrNotFound
	}
	snapshot, err := scanAccount(tx.QueryRow(ctx, readAccount, ownerID, id, now))
	if err != nil {
		return ledger.Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Account{}, fmt.Errorf("commit account update: %w", err)
	}
	return snapshot, nil
}
