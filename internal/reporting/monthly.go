// Package reporting contains read models for the confirmed ledger.
package reporting

import (
	"context"
	"time"
)

type MonthlyReport struct {
	Month        string
	Currency     string
	IncomeMinor  string
	ExpenseMinor string
	NetMinor     string
}

type MonthlyReader interface {
	Monthly(context.Context, string, string) (MonthlyReport, error)
}

func ValidMonth(input string) bool {
	month, err := time.Parse("2006-01", input)
	return err == nil && month.Year() > 0 && month.Format("2006-01") == input
}
