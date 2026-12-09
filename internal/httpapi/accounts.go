package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

type accountGroup struct {
	Kind  string            `json:"kind"`
	Items []accountResponse `json:"items"`
}

func (h ledgerHandler) listAccounts(w http.ResponseWriter, r *http.Request, owner string) {
	values, err := ledgerQuery(r, "includeHidden", "includeArchived")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	for key, values := range values {
		if values[0] != "true" && values[0] != "false" {
			h.ledgerError(w, r, &ledger.ValidationError{Field: key, Message: "must be true or false"})
			return
		}
	}
	result, err := h.useCases.ListAccounts(r.Context(), owner, ledger.AccountListQuery{
		IncludeHidden: values.Get("includeHidden") == "true", IncludeArchived: values.Get("includeArchived") == "true",
	})
	if errors.Is(err, ledger.ErrNotFound) {
		err = ErrLedgerOnboardingRequired
	}
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	groups := []accountGroup{}
	for _, account := range result.Items {
		if len(groups) == 0 || groups[len(groups)-1].Kind != account.Kind {
			groups = append(groups, accountGroup{Kind: account.Kind})
		}
		last := &groups[len(groups)-1]
		last.Items = append(last.Items, accountJSON(account))
	}
	ledgerJSON(w, http.StatusOK, struct {
		Currency          string         `json:"currency"`
		BalanceAsOf       string         `json:"balanceAsOf"`
		TotalBalanceMinor string         `json:"totalBalanceMinor"`
		Groups            []accountGroup `json:"groups"`
	}{result.Currency, result.BalanceAsOf, result.TotalBalanceMinor, groups})
}

// An omitted patch field is unchanged. A supplied field must not be null,
// even if other patch fields are valid.
type accountPatchField[T any] struct {
	value *T
}

func (f *accountPatchField[T]) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &f.value); err != nil {
		return err
	}
	if f.value == nil {
		return errors.New("account settings cannot be null")
	}
	return nil
}

func (h ledgerHandler) updateAccount(w http.ResponseWriter, r *http.Request, owner string) {
	var input struct {
		Name              accountPatchField[string] `json:"name"`
		Kind              accountPatchField[string] `json:"kind"`
		Hidden            accountPatchField[bool]   `json:"hidden"`
		Archived          accountPatchField[bool]   `json:"archived"`
		ExcludeFromTotals accountPatchField[bool]   `json:"excludeFromTotals"`
		SortOrder         accountPatchField[int32]  `json:"sortOrder"`
	}
	if !h.readLedgerJSON(w, r, &input) {
		return
	}
	account, err := h.useCases.UpdateAccount(r.Context(), owner, r.PathValue("id"), ledger.AccountUpdate{
		Name: input.Name.value, Kind: input.Kind.value, Hidden: input.Hidden.value,
		Archived: input.Archived.value, ExcludeFromTotals: input.ExcludeFromTotals.value, SortOrder: input.SortOrder.value,
	})
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusOK, accountJSON(account))
}

func (h ledgerHandler) accountActivity(w http.ResponseWriter, r *http.Request, owner string) {
	h.listTransactions(w, r, owner, r.PathValue("id"))
}
