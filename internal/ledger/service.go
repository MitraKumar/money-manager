package ledger

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound                = errors.New("ledger record not found")
	ErrConflict                = errors.New("transaction ID conflicts with an existing request")
	ErrAccountCreationConflict = errors.New("account creation key conflicts with an existing request")
)

// Account is an owner-scoped account and its exact balance on the accounting date.
type Account struct {
	ID string
	AccountInput
	Currency          string
	BalanceMinor      string // exact decimal integer; may exceed the entry amount range
	BalanceAsOf       string
	Hidden            bool
	Archived          bool
	ExcludeFromTotals bool
	SortOrder         int32
}

// AccountCreation reports whether a key created a new account or replayed it.
type AccountCreation struct {
	Account Account
	Created bool
}

// Transaction is a confirmed ledger entry.
type Transaction struct {
	TransactionInput
	Currency string
	Revision int
}

// Position is the exclusive resume point in the newest-first transaction order.
type Position struct {
	OccurredOn string
	ID         string
}

// ListQuery uses inclusive dates and includes both sides of an account transfer.
// Later HTTP callers bind a decoded cursor to the same filters before calling List.
type ListQuery struct {
	AccountID string
	From      string
	To        string
	Limit     int
	After     *Position
}

type Page struct {
	Items []Transaction
	Next  *Position
}

type Creation struct {
	Entry   Transaction
	Created bool // false means the same creation request was already recorded
}

// Store requires a verified, internal owner ID on every operation. Transport
// adapters must derive that ID from an authenticated principal, never request data.
type Store interface {
	CreateAccount(context.Context, string, string, AccountInput, time.Time) (AccountCreation, error)
	Account(context.Context, string, string, time.Time) (Account, error)
	ListAccounts(context.Context, string, AccountListQuery, time.Time) (AccountList, error)
	UpdateAccount(context.Context, string, string, AccountUpdate, time.Time) (Account, error)
	CreateTransaction(context.Context, string, TransactionInput) (Creation, error)
	List(context.Context, string, ListQuery) (Page, error)
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, now: now}
}

func (s *Service) CreateAccount(ctx context.Context, ownerID, key string, input AccountInput) (AccountCreation, error) {
	if !validUUID(ownerID) {
		return AccountCreation{}, ErrNotFound
	}
	if !validUUID(key) {
		return AccountCreation{}, &ValidationError{"Idempotency-Key", "must be a UUID"}
	}
	if err := input.Validate(); err != nil {
		return AccountCreation{}, err
	}
	return s.store.CreateAccount(ctx, strings.ToLower(ownerID), strings.ToLower(key), input, s.now())
}

func (s *Service) Account(ctx context.Context, ownerID, id string) (Account, error) {
	if !validUUID(ownerID) {
		return Account{}, ErrNotFound
	}
	if !validUUID(id) {
		return Account{}, &ValidationError{"id", "must be a UUID"}
	}
	return s.store.Account(ctx, strings.ToLower(ownerID), strings.ToLower(id), s.now())
}

func (s *Service) CreateTransaction(ctx context.Context, ownerID string, input TransactionInput) (Creation, error) {
	if !validUUID(ownerID) {
		return Creation{}, ErrNotFound
	}
	if err := input.Validate(); err != nil {
		return Creation{}, err
	}
	input.ID = strings.ToLower(input.ID)
	input.AccountID = strings.ToLower(input.AccountID)
	input.DestinationAccountID = lowerID(input.DestinationAccountID)
	input.CategoryID = lowerID(input.CategoryID)
	return s.store.CreateTransaction(ctx, strings.ToLower(ownerID), input)
}

func (s *Service) List(ctx context.Context, ownerID string, query ListQuery) (Page, error) {
	if !validUUID(ownerID) {
		return Page{}, ErrNotFound
	}
	if query.AccountID != "" && !validUUID(query.AccountID) {
		return Page{}, &ValidationError{"accountId", "must be a UUID"}
	}
	if query.From != "" && !validDate(query.From) {
		return Page{}, &ValidationError{"from", "must be a valid YYYY-MM-DD date"}
	}
	if query.To != "" && (!validDate(query.To) || query.From > query.To) {
		return Page{}, &ValidationError{"to", "must be a valid date on or after from"}
	}
	if query.Limit == 0 {
		query.Limit = 25
	}
	if query.Limit < 1 || query.Limit > 100 {
		return Page{}, &ValidationError{"limit", "must be between 1 and 100"}
	}
	if query.After != nil {
		if !validDate(query.After.OccurredOn) || !validUUID(query.After.ID) ||
			(query.From != "" && query.After.OccurredOn < query.From) ||
			(query.To != "" && query.After.OccurredOn > query.To) {
			return Page{}, &ValidationError{"cursor", "invalid transaction position"}
		}
		query.After = &Position{OccurredOn: query.After.OccurredOn, ID: strings.ToLower(query.After.ID)}
	}
	query.AccountID = strings.ToLower(query.AccountID)
	return s.store.List(ctx, strings.ToLower(ownerID), query)
}

func lowerID(id *string) *string {
	if id == nil {
		return nil
	}
	lower := strings.ToLower(*id)
	return &lower
}
