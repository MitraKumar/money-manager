package ledger

import (
	"context"
	"strings"
)

func validAccountKind(kind string) bool {
	switch kind {
	case "cash", "bank", "savings", "investment", "property", "insurance", "loan", "overdraft", "credit_card", "debit_card":
		return true
	default:
		return false
	}
}

// AccountListQuery changes the visible rows, never the balance aggregate.
type AccountListQuery struct {
	IncludeHidden   bool
	IncludeArchived bool
}

// AccountList holds one accounting-date snapshot of an owner's accounts.
type AccountList struct {
	Currency          string
	BalanceAsOf       string
	TotalBalanceMinor string
	Items             []Account
}

// AccountUpdate is a metadata-only patch. An absent field is unchanged.
// Opening balances and dates are immutable so metadata cannot rewrite history.
type AccountUpdate struct {
	Name              *string
	Kind              *string
	Hidden            *bool
	Archived          *bool
	ExcludeFromTotals *bool
	SortOrder         *int32
}

func (in AccountUpdate) Validate() error {
	if in.Name == nil && in.Kind == nil && in.Hidden == nil && in.Archived == nil &&
		in.ExcludeFromTotals == nil && in.SortOrder == nil {
		return &ValidationError{"body", "supply at least one account setting"}
	}
	if in.Name != nil && !validText(*in.Name) {
		return &ValidationError{"name", "must be nonblank UTF-8 text without NUL"}
	}
	if in.Kind != nil && !validAccountKind(*in.Kind) {
		return &ValidationError{"kind", "unknown account kind"}
	}
	if in.SortOrder != nil && *in.SortOrder < 0 {
		return &ValidationError{"sortOrder", "must be a nonnegative integer"}
	}
	return nil
}

func (s *Service) ListAccounts(ctx context.Context, ownerID string, query AccountListQuery) (AccountList, error) {
	if !validUUID(ownerID) {
		return AccountList{}, ErrNotFound
	}
	return s.store.ListAccounts(ctx, strings.ToLower(ownerID), query, s.now())
}

func (s *Service) UpdateAccount(ctx context.Context, ownerID, id string, input AccountUpdate) (Account, error) {
	if !validUUID(ownerID) {
		return Account{}, ErrNotFound
	}
	if !validUUID(id) {
		return Account{}, &ValidationError{"id", "must be a UUID"}
	}
	if err := input.Validate(); err != nil {
		return Account{}, err
	}
	return s.store.UpdateAccount(ctx, strings.ToLower(ownerID), strings.ToLower(id), input, s.now())
}
