// Package ledger contains the rules shared by the web API and MCP.
package ledger

import (
	"strings"
	"time"
	"unicode/utf8"
)

// MaxMinorAmount is the largest exact integer accepted by the web API.
const MaxMinorAmount int64 = 1<<53 - 1

// ValidationError identifies invalid input without echoing ledger data.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// AccountInput is the data needed to open an account. The authenticated
// owner is supplied separately by the caller.
type AccountInput struct {
	Name                string
	Kind                string
	OpeningBalanceMinor int64
	OpeningDate         string // accounting date in YYYY-MM-DD form
}

func (in AccountInput) Validate() error {
	if !validText(in.Name) {
		return &ValidationError{"name", "must be nonblank UTF-8 text without NUL"}
	}
	switch in.Kind {
	case "cash", "bank", "savings", "investment", "property", "insurance", "loan", "overdraft", "credit_card", "debit_card":
	default:
		return &ValidationError{"kind", "unknown account kind"}
	}
	if in.OpeningBalanceMinor < -MaxMinorAmount || in.OpeningBalanceMinor > MaxMinorAmount {
		return &ValidationError{"openingBalanceMinor", "outside the safe minor-unit range"}
	}
	if !validDate(in.OpeningDate) {
		return &ValidationError{"openingDate", "must be a valid YYYY-MM-DD date"}
	}
	return nil
}

// TransactionInput contains the data for a new confirmed entry. ID is the
// client-generated retry key. A nil optional ID is absent.
type TransactionInput struct {
	ID                   string
	Kind                 string
	AccountID            string
	DestinationAccountID *string
	CategoryID           *string
	AmountMinor          int64
	OccurredOn           string // accounting date in YYYY-MM-DD form
	Description          string
}

// Validate checks request fields without accessing storage. Ownership,
// account opening dates and existing retry keys must be checked by the
// persistence-backed use case.
func (in TransactionInput) Validate() error {
	if !validUUID(in.ID) {
		return &ValidationError{"id", "must be a UUID"}
	}
	if !validUUID(in.AccountID) {
		return &ValidationError{"accountId", "must be a UUID"}
	}
	switch in.Kind {
	case "transfer":
		if in.DestinationAccountID == nil || !validUUID(*in.DestinationAccountID) {
			return &ValidationError{"destinationAccountId", "a valid UUID is required for a transfer"}
		}
		if strings.EqualFold(in.AccountID, *in.DestinationAccountID) {
			return &ValidationError{"destinationAccountId", "must differ from the source account"}
		}
		if in.CategoryID != nil {
			return &ValidationError{"categoryId", "not allowed for a transfer"}
		}
	case "income", "expense":
		if in.DestinationAccountID != nil {
			return &ValidationError{"destinationAccountId", "only allowed for a transfer"}
		}
		if in.CategoryID != nil && !validUUID(*in.CategoryID) {
			return &ValidationError{"categoryId", "must be a UUID"}
		}
	default:
		return &ValidationError{"kind", "unknown transaction kind"}
	}
	if in.AmountMinor <= 0 || in.AmountMinor > MaxMinorAmount {
		return &ValidationError{"amountMinor", "must be positive and within the safe minor-unit range"}
	}
	if !validDate(in.OccurredOn) {
		return &ValidationError{"occurredOn", "must be a valid YYYY-MM-DD date"}
	}
	if !validText(in.Description) {
		return &ValidationError{"description", "must be nonblank UTF-8 text without NUL"}
	}
	return nil
}

func validText(value string) bool {
	return utf8.ValidString(value) && strings.IndexByte(value, 0) < 0 && strings.TrimSpace(value) != ""
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0 && date.Format(time.DateOnly) == value
}

// validUUID accepts the UUID hex-and-dash representation regardless of case.
func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := range len(value) {
		c := value[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}
