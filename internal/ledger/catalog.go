package ledger

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Category.Kind is immutable because existing transactions depend on it.
type Category struct {
	ID       string
	Name     string
	Kind     string
	ParentID *string
	Archived bool
}

type CategoryList struct {
	Kind            string
	IncludeArchived bool
}

type CategoryInput struct {
	Name     string
	Kind     string
	ParentID *string
}

type CategoryPatch struct {
	Name          *string
	ParentID      *string
	ParentChanged bool // true with a nil ParentID moves the category to the root
	Archived      *bool
}

type Tag struct {
	ID       string
	Name     string
	Archived bool
}

type TagPatch struct {
	Name     *string
	Archived *bool
}

// CatalogStore receives an authenticated internal ledger owner on every call.
type CatalogStore interface {
	ListCategories(context.Context, string, CategoryList) ([]Category, error)
	CreateCategory(context.Context, string, CategoryInput) (Category, error)
	EditCategory(context.Context, string, string, CategoryPatch) (Category, error)
	ListTags(context.Context, string, bool) ([]Tag, error)
	CreateTag(context.Context, string, string) (Tag, error)
	EditTag(context.Context, string, string, TagPatch) (Tag, error)
}

type Catalog struct{ store CatalogStore }

func NewCatalog(store CatalogStore) *Catalog { return &Catalog{store: store} }

func (c *Catalog) ListCategories(ctx context.Context, owner string, query CategoryList) ([]Category, error) {
	if !validUUID(owner) {
		return nil, ErrNotFound
	}
	if query.Kind != "" && !validCategoryKind(query.Kind) {
		return nil, &ValidationError{"kind", "must be income or expense"}
	}
	return c.store.ListCategories(ctx, strings.ToLower(owner), query)
}

func (c *Catalog) CreateCategory(ctx context.Context, owner string, input CategoryInput) (Category, error) {
	if !validUUID(owner) {
		return Category{}, ErrNotFound
	}
	input.Name = strings.TrimSpace(input.Name)
	if err := validateCatalogName(input.Name); err != nil {
		return Category{}, err
	}
	if !validCategoryKind(input.Kind) {
		return Category{}, &ValidationError{"kind", "must be income or expense"}
	}
	if input.ParentID != nil && !validUUID(*input.ParentID) {
		return Category{}, &ValidationError{"parentId", "must be a UUID"}
	}
	input.ParentID = lowerID(input.ParentID)
	return c.store.CreateCategory(ctx, strings.ToLower(owner), input)
}

func (c *Catalog) EditCategory(ctx context.Context, owner, id string, input CategoryPatch) (Category, error) {
	if err := catalogRecordID(owner, id); err != nil {
		return Category{}, err
	}
	if input.Name == nil && input.Archived == nil && !input.ParentChanged {
		return Category{}, &ValidationError{"body", "supply at least one field"}
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if err := validateCatalogName(name); err != nil {
			return Category{}, err
		}
		input.Name = &name
	}
	if input.ParentChanged && input.ParentID != nil {
		if !validUUID(*input.ParentID) || strings.EqualFold(id, *input.ParentID) {
			return Category{}, &ValidationError{"parentId", "must be a different category UUID"}
		}
		input.ParentID = lowerID(input.ParentID)
	}
	return c.store.EditCategory(ctx, strings.ToLower(owner), strings.ToLower(id), input)
}

func (c *Catalog) ListTags(ctx context.Context, owner string, includeArchived bool) ([]Tag, error) {
	if !validUUID(owner) {
		return nil, ErrNotFound
	}
	return c.store.ListTags(ctx, strings.ToLower(owner), includeArchived)
}

func (c *Catalog) CreateTag(ctx context.Context, owner, name string) (Tag, error) {
	if !validUUID(owner) {
		return Tag{}, ErrNotFound
	}
	name = strings.TrimSpace(name)
	if err := validateCatalogName(name); err != nil {
		return Tag{}, err
	}
	return c.store.CreateTag(ctx, strings.ToLower(owner), name)
}

func (c *Catalog) EditTag(ctx context.Context, owner, id string, input TagPatch) (Tag, error) {
	if err := catalogRecordID(owner, id); err != nil {
		return Tag{}, err
	}
	if input.Name == nil && input.Archived == nil {
		return Tag{}, &ValidationError{"body", "supply at least one field"}
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if err := validateCatalogName(name); err != nil {
			return Tag{}, err
		}
		input.Name = &name
	}
	return c.store.EditTag(ctx, strings.ToLower(owner), strings.ToLower(id), input)
}

func catalogRecordID(owner, id string) error {
	if !validUUID(owner) {
		return ErrNotFound
	}
	if !validUUID(id) {
		return &ValidationError{"id", "must be a UUID"}
	}
	return nil
}

func validCategoryKind(kind string) bool { return kind == "income" || kind == "expense" }

func validateCatalogName(name string) error {
	if !validText(name) || utf8.RuneCountInString(name) > 120 {
		return &ValidationError{"name", "must be nonblank UTF-8 text without NUL and at most 120 characters"}
	}
	return nil
}
