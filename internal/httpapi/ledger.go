package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/reporting"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrLedgerOnboardingRequired indicates that the caller has authenticated but
// does not yet have an internal ledger owner.
var ErrLedgerOnboardingRequired = errors.New("ledger onboarding required")

// ResolveLedgerOwner must authenticate the request and return the verified
// internal ledger owner. An owner ID supplied by the client is never trusted.
type ResolveLedgerOwner func(*http.Request) (string, error)

type LedgerUseCases interface {
	CreateAccount(context.Context, string, string, ledger.AccountInput) (ledger.AccountCreation, error)
	Account(context.Context, string, string) (ledger.Account, error)
	ListAccounts(context.Context, string, ledger.AccountListQuery) (ledger.AccountList, error)
	UpdateAccount(context.Context, string, string, ledger.AccountUpdate) (ledger.Account, error)
	CreateTransaction(context.Context, string, ledger.TransactionInput) (ledger.Creation, error)
	List(context.Context, string, ledger.ListQuery) (ledger.Page, error)
}

// RegisterLedger leaves production authentication and owner lookup to its caller.
func RegisterLedger(mux *http.ServeMux, useCases LedgerUseCases, reports reporting.MonthlyReader, resolve ResolveLedgerOwner) {
	registerLedger(mux, ledgerHandler{
		useCases: useCases, reports: reports, resolve: resolve,
		timeout: 5 * time.Second, logger: slog.Default(),
	})
}

func registerLedger(mux *http.ServeMux, h ledgerHandler) {
	mux.HandleFunc("GET /api/v1/accounts", h.authenticated(h.listAccounts))
	mux.HandleFunc("PATCH /api/v1/accounts/{id}", h.authenticated(h.updateAccount))
	mux.HandleFunc("GET /api/v1/accounts/{id}/activity", h.authenticated(h.accountActivity))
	mux.HandleFunc("POST /api/v1/accounts", h.authenticated(h.createAccount))
	mux.HandleFunc("GET /api/v1/accounts/{id}", h.authenticated(h.getAccount))
	mux.HandleFunc("POST /api/v1/transactions", h.authenticated(h.createEntry))
	mux.HandleFunc("GET /api/v1/transactions", h.authenticated(h.listEntries))
	mux.HandleFunc("GET /api/v1/reports/monthly", h.authenticated(h.monthly))
}

type ledgerHandler struct {
	useCases LedgerUseCases
	reports  reporting.MonthlyReader
	resolve  ResolveLedgerOwner
	timeout  time.Duration
	logger   *slog.Logger
}

func (h ledgerHandler) authenticated(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Generate our own correlation ID. Never log arbitrary request headers.
		w.Header().Set("X-Request-ID", rand.Text())
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		r = r.WithContext(ctx)
		if h.resolve == nil {
			h.ledgerError(w, r, ErrUnauthenticated)
			return
		}
		owner, err := h.resolve(r)
		if err != nil {
			h.ledgerError(w, r, err)
			return
		}
		if owner == "" {
			h.ledgerError(w, r, ErrUnauthenticated)
			return
		}
		next(w, r, owner)
	}
}

type accountRequest struct {
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	OpeningBalanceMinor *int64 `json:"openingBalanceMinor"`
	OpeningDate         string `json:"openingDate"`
}

type accountResponse struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	OpeningBalanceMinor int64  `json:"openingBalanceMinor"`
	OpeningDate         string `json:"openingDate"`
	Currency            string `json:"currency"`
	BalanceMinor        string `json:"balanceMinor"`
	BalanceAsOf         string `json:"balanceAsOf"`
	Hidden              bool   `json:"hidden"`
	Archived            bool   `json:"archived"`
	ExcludeFromTotals   bool   `json:"excludeFromTotals"`
	SortOrder           int32  `json:"sortOrder"`
}

func accountJSON(a ledger.Account) accountResponse {
	return accountResponse{
		ID: a.ID, Name: a.Name, Kind: a.Kind, OpeningBalanceMinor: a.OpeningBalanceMinor,
		OpeningDate: a.OpeningDate, Currency: a.Currency, BalanceMinor: a.BalanceMinor, BalanceAsOf: a.BalanceAsOf,
		Hidden: a.Hidden, Archived: a.Archived, ExcludeFromTotals: a.ExcludeFromTotals, SortOrder: a.SortOrder,
	}
}

func (h ledgerHandler) createAccount(w http.ResponseWriter, r *http.Request, owner string) {
	var input accountRequest
	if !h.readLedgerJSON(w, r, &input) {
		return
	}
	if input.OpeningBalanceMinor == nil {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "openingBalanceMinor", Message: "must be supplied in integer minor units"})
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "Idempotency-Key", Message: "supply exactly one UUID"})
		return
	}
	result, err := h.useCases.CreateAccount(r.Context(), owner, keys[0], ledger.AccountInput{
		Name: input.Name, Kind: input.Kind, OpeningBalanceMinor: *input.OpeningBalanceMinor, OpeningDate: input.OpeningDate,
	})
	if errors.Is(err, ledger.ErrNotFound) {
		err = ErrLedgerOnboardingRequired
	}
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	ledgerJSON(w, status, accountJSON(result.Account))
}

func (h ledgerHandler) getAccount(w http.ResponseWriter, r *http.Request, owner string) {
	account, err := h.useCases.Account(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusOK, accountJSON(account))
}

type entryRequest struct {
	ID                   string          `json:"id"`
	Kind                 string          `json:"kind"`
	AccountID            string          `json:"accountId"`
	DestinationAccountID json.RawMessage `json:"destinationAccountId"`
	CategoryID           json.RawMessage `json:"categoryId"`
	AmountMinor          *int64          `json:"amountMinor"`
	OccurredOn           string          `json:"occurredOn"`
	Description          string          `json:"description"`
}

type entryResponse struct {
	ID                   string  `json:"id"`
	Kind                 string  `json:"kind"`
	AccountID            string  `json:"accountId"`
	DestinationAccountID *string `json:"destinationAccountId,omitempty"`
	CategoryID           *string `json:"categoryId,omitempty"`
	AmountMinor          int64   `json:"amountMinor"`
	OccurredOn           string  `json:"occurredOn"`
	Description          string  `json:"description"`
	Currency             string  `json:"currency"`
	Revision             int     `json:"revision"`
}

func entryJSON(t ledger.Transaction) entryResponse {
	return entryResponse{
		ID: t.ID, Kind: t.Kind, AccountID: t.AccountID, DestinationAccountID: t.DestinationAccountID,
		CategoryID: t.CategoryID, AmountMinor: t.AmountMinor, OccurredOn: t.OccurredOn,
		Description: t.Description, Currency: t.Currency, Revision: t.Revision,
	}
}

func requestID(raw json.RawMessage, field string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	var id *string
	if err := json.Unmarshal(raw, &id); err != nil || id == nil {
		return nil, &ledger.ValidationError{Field: field, Message: "must be a UUID if supplied"}
	}
	return id, nil
}

func (h ledgerHandler) createEntry(w http.ResponseWriter, r *http.Request, owner string) {
	var input entryRequest
	if !h.readLedgerJSON(w, r, &input) {
		return
	}
	if input.AmountMinor == nil {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "amountMinor", Message: "must be supplied in integer minor units"})
		return
	}
	destination, err := requestID(input.DestinationAccountID, "destinationAccountId")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	category, err := requestID(input.CategoryID, "categoryId")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	result, err := h.useCases.CreateTransaction(r.Context(), owner, ledger.TransactionInput{
		ID: input.ID, Kind: input.Kind, AccountID: input.AccountID, DestinationAccountID: destination,
		CategoryID: category, AmountMinor: *input.AmountMinor, OccurredOn: input.OccurredOn, Description: input.Description,
	})
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	ledgerJSON(w, status, entryJSON(result.Entry))
}

func (h ledgerHandler) listEntries(w http.ResponseWriter, r *http.Request, owner string) {
	h.listTransactions(w, r, owner, "")
}

func (h ledgerHandler) listTransactions(w http.ResponseWriter, r *http.Request, owner, accountID string) {
	allowed := []string{"from", "to", "limit", "cursor"}
	if accountID == "" {
		allowed = append(allowed, "accountId")
	}
	values, err := ledgerQuery(r, allowed...)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	if accountID == "" {
		accountID = values.Get("accountId")
	}
	query := ledger.ListQuery{AccountID: accountID, From: values.Get("from"), To: values.Get("to")}
	if values.Has("limit") {
		query.Limit, err = strconv.Atoi(values.Get("limit"))
		if err != nil || query.Limit < 1 || query.Limit > 100 {
			h.ledgerError(w, r, &ledger.ValidationError{Field: "limit", Message: "must be between 1 and 100"})
			return
		}
	}
	if values.Has("cursor") {
		query.After, err = readListCursor(owner, query, values.Get("cursor"))
		if err != nil {
			h.ledgerError(w, r, err)
			return
		}
	}
	page, err := h.useCases.List(r.Context(), owner, query)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	out := struct {
		Items      []entryResponse `json:"items"`
		NextCursor string          `json:"nextCursor,omitempty"`
	}{Items: make([]entryResponse, 0, len(page.Items))}
	for _, item := range page.Items {
		out.Items = append(out.Items, entryJSON(item))
	}
	if page.Next != nil {
		out.NextCursor = makeListCursor(owner, query, *page.Next)
	}
	ledgerJSON(w, http.StatusOK, out)
}

func (h ledgerHandler) monthly(w http.ResponseWriter, r *http.Request, owner string) {
	values, err := ledgerQuery(r, "month")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	month := values.Get("month")
	if !reporting.ValidMonth(month) {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "month", Message: "must be a valid YYYY-MM month"})
		return
	}
	report, err := h.reports.Monthly(r.Context(), owner, month)
	if errors.Is(err, ledger.ErrNotFound) {
		err = ErrLedgerOnboardingRequired
	}
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusOK, monthlyResponse(report))
}

type monthlyResponse struct {
	Month        string `json:"month"`
	Currency     string `json:"currency"`
	IncomeMinor  string `json:"incomeMinor"`
	ExpenseMinor string `json:"expenseMinor"`
	NetMinor     string `json:"netMinor"`
}

func (h ledgerHandler) readLedgerJSON(w http.ResponseWriter, r *http.Request, input any) bool {
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "body", Message: "must be application/json"})
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil || decoder.Decode(new(any)) != io.EOF {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "body", Message: "must contain one valid JSON request"})
		return false
	}
	return true
}

func ledgerJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h ledgerHandler) ledgerError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *ledger.ValidationError
	status, code, message := http.StatusInternalServerError, "internal_error", "Could not complete the ledger request."
	switch {
	case errors.Is(err, ErrUnauthenticated):
		w.Header().Set("WWW-Authenticate", "Bearer")
		status, code, message = http.StatusUnauthorized, "unauthenticated", "Sign in to continue."
	case errors.Is(err, ErrLedgerOnboardingRequired):
		status, code, message = http.StatusForbidden, "onboarding_required", "Choose a ledger currency and timezone."
	case errors.Is(err, ledger.ErrNotFound):
		status, code, message = http.StatusNotFound, "not_found", "Record not found."
	case errors.Is(err, ledger.ErrOnboardingConflict):
		status, code, message = http.StatusConflict, "onboarding_conflict", "Onboarding already completed with different preferences."
	case errors.Is(err, ledger.ErrAccountCreationConflict):
		status, code, message = http.StatusConflict, "account_creation_conflict", "That account creation key conflicts with a previous request."
	case errors.Is(err, ledger.ErrConflict):
		status, code, message = http.StatusConflict, "transaction_conflict", "That transaction ID conflicts with a previous request."
	case errors.As(err, &invalid):
		status, code, message = http.StatusBadRequest, "invalid_request", invalid.Error()
	case errors.Is(err, context.DeadlineExceeded), pgconn.Timeout(err):
		status, code, message = http.StatusServiceUnavailable, "service_unavailable", "The ledger request timed out. Try again."
	case errors.Is(err, context.Canceled):
		status, code, message = http.StatusServiceUnavailable, "service_unavailable", "The ledger request was canceled."
	}
	if status >= 500 && !errors.Is(err, context.Canceled) {
		fields := []any{"request_id", w.Header().Get("X-Request-ID"), "route", r.Pattern, "status", status}
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) {
			fields = append(fields, "error_kind", "postgres", "sqlstate", dbErr.Code)
		} else if status == http.StatusServiceUnavailable {
			fields = append(fields, "error_kind", "timeout")
		} else {
			fields = append(fields, "error_kind", "unexpected")
		}
		// Raw storage errors can contain SQL, credentials, or ledger values.
		h.logger.ErrorContext(r.Context(), "ledger request failed", fields...)
	}
	ledgerJSON(w, status, struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: code, Message: message})
}
