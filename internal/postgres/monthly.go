package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/reporting"
	"github.com/jackc/pgx/v5"
)

var _ reporting.MonthlyReader = (*LedgerStore)(nil)

const readMonthly = `
	SELECT u.currency_code,
		COALESCE(SUM(t.amount_minor) FILTER (WHERE t.kind = 'income'), 0)::text,
		COALESCE(SUM(t.amount_minor) FILTER (WHERE t.kind = 'expense'), 0)::text
	FROM users u
	LEFT JOIN transactions t ON t.user_id = u.id AND t.deleted_at IS NULL
		AND t.kind IN ('income', 'expense')
		AND t.occurred_on >= ($2::text || '-01')::date
		AND t.occurred_on < ($2::text || '-01')::date + INTERVAL '1 month'
	WHERE u.id = $1::text::uuid
	GROUP BY u.id, u.currency_code`

func (s *LedgerStore) Monthly(ctx context.Context, ownerID, month string) (reporting.MonthlyReport, error) {
	if !reporting.ValidMonth(month) {
		return reporting.MonthlyReport{}, &ledger.ValidationError{Field: "month", Message: "must be a valid YYYY-MM month"}
	}
	report := reporting.MonthlyReport{Month: month}
	var income, expense string
	err := s.pool.QueryRow(ctx, readMonthly, ownerID, month).Scan(&report.Currency, &income, &expense)
	if errors.Is(err, pgx.ErrNoRows) {
		return reporting.MonthlyReport{}, ledger.ErrNotFound
	}
	if err != nil {
		return reporting.MonthlyReport{}, fmt.Errorf("read monthly ledger report: %w", err)
	}
	report.IncomeMinor, err = parseReportTotal(income)
	if err != nil {
		return reporting.MonthlyReport{}, err
	}
	report.ExpenseMinor, err = parseReportTotal(expense)
	if err != nil {
		return reporting.MonthlyReport{}, err
	}
	report.NetMinor = report.IncomeMinor - report.ExpenseMinor
	return report, nil
}

func parseReportTotal(text string) (int64, error) {
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < 0 || value > ledger.MaxMinorAmount {
		return 0, ledger.ErrBalanceOutOfRange
	}
	return value, nil
}
