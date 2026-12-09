package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

// RegisterCatalog uses the same authenticated owner and bounded request
// handlers as the ledger routes.
func RegisterCatalog(mux *http.ServeMux, catalog *ledger.Catalog, resolve ResolveLedgerOwner) {
	h := catalogHandler{
		ledgerHandler: ledgerHandler{resolve: resolve, timeout: 5 * time.Second, logger: slog.Default()},
		catalog:       catalog,
	}
	mux.HandleFunc("GET /api/v1/categories", h.authenticated(h.listCategories))
	mux.HandleFunc("POST /api/v1/categories", h.authenticated(h.createCategory))
	mux.HandleFunc("PATCH /api/v1/categories/{id}", h.authenticated(h.editCategory))
	mux.HandleFunc("GET /api/v1/tags", h.authenticated(h.listTags))
	mux.HandleFunc("POST /api/v1/tags", h.authenticated(h.createTag))
	mux.HandleFunc("PATCH /api/v1/tags/{id}", h.authenticated(h.editTag))
}

type catalogHandler struct {
	ledgerHandler
	catalog *ledger.Catalog
}

type categoryResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	ParentID *string `json:"parentId,omitempty"`
	Archived bool    `json:"archived"`
}

type tagResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type catalogListResponse[T any] struct {
	Items []T `json:"items"`
}

func includeArchived(query url.Values) (bool, error) {
	switch v := query.Get("includeArchived"); v {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, &ledger.ValidationError{Field: "includeArchived", Message: "must be true or false"}
	}
}

func (h catalogHandler) listCategories(w http.ResponseWriter, r *http.Request, owner string) {
	query, err := ledgerQuery(r, "kind", "includeArchived")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	archived, err := includeArchived(query)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	items, err := h.catalog.ListCategories(r.Context(), owner, ledger.CategoryList{
		Kind: query.Get("kind"), IncludeArchived: archived,
	})
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	out := make([]categoryResponse, 0, len(items))
	for _, c := range items {
		out = append(out, categoryResponse(c))
	}
	ledgerJSON(w, http.StatusOK, catalogListResponse[categoryResponse]{Items: out})
}

func (h catalogHandler) createCategory(w http.ResponseWriter, r *http.Request, owner string) {
	var input struct {
		Name     string  `json:"name"`
		Kind     string  `json:"kind"`
		ParentID *string `json:"parentId"`
	}
	if !h.readLedgerJSON(w, r, &input) {
		return
	}
	c, err := h.catalog.CreateCategory(r.Context(), owner, ledger.CategoryInput(input))
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusCreated, categoryResponse(c))
}

// patchValue distinguishes omitted fields from an explicit null. The latter is
// valid only for parentId, where it means moving the category to the root.
type patchValue[T any] struct {
	present bool
	value   *T
}

func (p *patchValue[T]) UnmarshalJSON(raw []byte) error {
	p.present = true
	return json.Unmarshal(raw, &p.value)
}

func (h catalogHandler) editCategory(w http.ResponseWriter, r *http.Request, owner string) {
	var input struct {
		Name     patchValue[string] `json:"name"`
		ParentID patchValue[string] `json:"parentId"`
		Archived patchValue[bool]   `json:"archived"`
	}
	if !h.readLedgerJSON(w, r, &input) || !h.validCatalogPatch(w, r, input.Name, input.Archived) {
		return
	}
	c, err := h.catalog.EditCategory(r.Context(), owner, r.PathValue("id"), ledger.CategoryPatch{
		Name: input.Name.value, ParentID: input.ParentID.value, ParentChanged: input.ParentID.present, Archived: input.Archived.value,
	})
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusOK, categoryResponse(c))
}

func (h catalogHandler) listTags(w http.ResponseWriter, r *http.Request, owner string) {
	query, err := ledgerQuery(r, "includeArchived")
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	archived, err := includeArchived(query)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	items, err := h.catalog.ListTags(r.Context(), owner, archived)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	out := make([]tagResponse, 0, len(items))
	for _, t := range items {
		out = append(out, tagResponse(t))
	}
	ledgerJSON(w, http.StatusOK, catalogListResponse[tagResponse]{Items: out})
}

func (h catalogHandler) createTag(w http.ResponseWriter, r *http.Request, owner string) {
	var input struct {
		Name string `json:"name"`
	}
	if !h.readLedgerJSON(w, r, &input) {
		return
	}
	tag, err := h.catalog.CreateTag(r.Context(), owner, input.Name)
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusCreated, tagResponse(tag))
}

func (h catalogHandler) editTag(w http.ResponseWriter, r *http.Request, owner string) {
	var input struct {
		Name     patchValue[string] `json:"name"`
		Archived patchValue[bool]   `json:"archived"`
	}
	if !h.readLedgerJSON(w, r, &input) || !h.validCatalogPatch(w, r, input.Name, input.Archived) {
		return
	}
	tag, err := h.catalog.EditTag(r.Context(), owner, r.PathValue("id"), ledger.TagPatch{
		Name: input.Name.value, Archived: input.Archived.value,
	})
	if err != nil {
		h.ledgerError(w, r, err)
		return
	}
	ledgerJSON(w, http.StatusOK, tagResponse(tag))
}

func (h catalogHandler) validCatalogPatch(w http.ResponseWriter, r *http.Request, name patchValue[string], archived patchValue[bool]) bool {
	if name.present && name.value == nil {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "name", Message: "must be a string"})
		return false
	}
	if archived.present && archived.value == nil {
		h.ledgerError(w, r, &ledger.ValidationError{Field: "archived", Message: "must be a boolean"})
		return false
	}
	return true
}
