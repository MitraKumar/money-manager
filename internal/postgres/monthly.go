package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/reporting"
	"github.com/jackc/pgx/v5"
)

var _ reporting.MonthlyReader = (*LedgerStore)(nil)

// SUM(bigint) gives exact numeric values; subtract before converting to
// integer text so neither the calculation nor the JSON response loses precision.
const readMonthly = `
	WITH totals AS (
		SELECT u.currency_code,
			COALESCE(SUM(t.amount_minor) FILTER (WHERE t.kind = 'income'), 0) AS income,
			COALESCE(SUM(t.amount_minor) FILTER (WHERE t.kind = 'expense'), 0) AS expense
		FROM users u
		LEFT JOIN transactions t ON t.user_id = u.id AND t.deleted_at IS NULL
			AND t.kind IN ('income', 'expense')
			AND t.occurred_on >= ($2::text || '-01')::date
			AND t.occurred_on < ($2::text || '-01')::date + INTERVAL '1 month'
		WHERE u.id = $1::text::uuid
		GROUP BY u.id, u.currency_code
	)
	SELECT currency_code, income::text, expense::text, (income - expense)::text FROM totals`

func (s *LedgerStore) Monthly(ctx context.Context, ownerID, month string) (reporting.MonthlyReport, error) {
	if !reporting.ValidMonth(month) {
		return reporting.MonthlyReport{}, &ledger.ValidationError{Field: "month", Message: "must be a valid YYYY-MM month"}
	}
	report := reporting.MonthlyReport{Month: month}
	err := s.pool.QueryRow(ctx, readMonthly, ownerID, month).Scan(
		&report.Currency, &report.IncomeMinor, &report.ExpenseMinor, &report.NetMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		return reporting.MonthlyReport{}, ledger.ErrNotFound
	}
	if err != nil {
		return reporting.MonthlyReport{}, fmt.Errorf("read monthly ledger report: %w", err)
	}
	return report, nil
}
