package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/jackc/pgx/v5"
)

var _ ledger.CatalogStore = (*LedgerStore)(nil)

const categoryColumns = `id::text, name, kind::text, parent_id::text, archived_at IS NOT NULL`

func scanCategory(row scanner) (ledger.Category, error) {
	var c ledger.Category
	err := row.Scan(&c.ID, &c.Name, &c.Kind, &c.ParentID, &c.Archived)
	return c, err
}

func (s *LedgerStore) ListCategories(ctx context.Context, owner string, query ledger.CategoryList) ([]ledger.Category, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+categoryColumns+` FROM categories
		WHERE user_id = $1::text::uuid AND ($2::text = '' OR kind::text = $2)
			AND ($3::boolean OR archived_at IS NULL)
		ORDER BY kind, parent_id IS NOT NULL, lower(name), id`, owner, query.Kind, query.IncludeArchived)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ledger.Category, error) {
		return scanCategory(row)
	})
	if err != nil {
		return nil, fmt.Errorf("read categories: %w", err)
	}
	return items, nil
}

// Serialize hierarchy changes for one owner so a parent cannot be moved or
// archived between validating a child and committing it. NO KEY UPDATE leaves
// foreign-key checks on the owner free to proceed.
func lockCategoryOwner(ctx context.Context, tx pgx.Tx, owner string) error {
	var found int
	err := tx.QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1::text::uuid FOR NO KEY UPDATE`, owner).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock category owner: %w", err)
	}
	return nil
}

func categoryParent(ctx context.Context, tx pgx.Tx, owner, kind string, id *string, childArchived bool) error {
	if id == nil {
		return nil
	}
	var nested, archived bool
	err := tx.QueryRow(ctx, `SELECT parent_id IS NOT NULL, archived_at IS NOT NULL FROM categories
		WHERE user_id = $1::text::uuid AND id = $2::text::uuid AND kind = $3::text::transaction_kind`,
		owner, *id, kind).Scan(&nested, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find parent category: %w", err)
	}
	if nested {
		return &ledger.ValidationError{Field: "parentId", Message: "subcategories cannot have children"}
	}
	if archived && !childArchived {
		return &ledger.ValidationError{Field: "parentId", Message: "an active category requires an active parent"}
	}
	return nil
}

func (s *LedgerStore) CreateCategory(ctx context.Context, owner string, input ledger.CategoryInput) (ledger.Category, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return ledger.Category{}, fmt.Errorf("begin category creation: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockCategoryOwner(ctx, tx, owner); err != nil {
		return ledger.Category{}, err
	}
	if err := categoryParent(ctx, tx, owner, input.Kind, input.ParentID, false); err != nil {
		return ledger.Category{}, err
	}
	c, err := scanCategory(tx.QueryRow(ctx, `INSERT INTO categories (id, user_id, name, kind, parent_id)
		VALUES (gen_random_uuid(), $1::text::uuid, $2, $3::text::transaction_kind, $4::text::uuid)
		RETURNING `+categoryColumns, owner, input.Name, input.Kind, input.ParentID))
	if err != nil {
		return ledger.Category{}, fmt.Errorf("insert category: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Category{}, fmt.Errorf("commit category creation: %w", err)
	}
	return c, nil
}

func (s *LedgerStore) EditCategory(ctx context.Context, owner, id string, input ledger.CategoryPatch) (ledger.Category, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return ledger.Category{}, fmt.Errorf("begin category edit: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockCategoryOwner(ctx, tx, owner); err != nil {
		return ledger.Category{}, err
	}

	c, err := scanCategory(tx.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories
		WHERE user_id = $1::text::uuid AND id = $2::text::uuid`, owner, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Category{}, ledger.ErrNotFound
	}
	if err != nil {
		return ledger.Category{}, fmt.Errorf("read category to edit: %w", err)
	}
	if input.Name != nil {
		c.Name = *input.Name
	}
	if input.Archived != nil {
		c.Archived = *input.Archived
	}
	if input.ParentChanged {
		c.ParentID = input.ParentID
	}
	if err := categoryParent(ctx, tx, owner, c.Kind, c.ParentID, c.Archived); err != nil {
		return ledger.Category{}, err
	}

	if c.ParentID != nil || c.Archived {
		var children, activeChildren bool
		err := tx.QueryRow(ctx, `SELECT
			count(*) > 0, count(*) FILTER (WHERE archived_at IS NULL) > 0
			FROM categories WHERE user_id = $1::text::uuid AND parent_id = $2::text::uuid`, owner, id).
			Scan(&children, &activeChildren)
		if err != nil {
			return ledger.Category{}, fmt.Errorf("check category children: %w", err)
		}
		if c.ParentID != nil && children {
			return ledger.Category{}, &ledger.ValidationError{Field: "parentId", Message: "move children before nesting this category"}
		}
		if c.Archived && activeChildren {
			return ledger.Category{}, &ledger.ValidationError{Field: "archived", Message: "archive or move active children first"}
		}
	}

	// Preserve identity, kind and the original archive timestamp on a retry.
	c, err = scanCategory(tx.QueryRow(ctx, `UPDATE categories SET name = $3, parent_id = $4::text::uuid,
		archived_at = CASE WHEN $5::boolean THEN COALESCE(archived_at, now()) END
		WHERE user_id = $1::text::uuid AND id = $2::text::uuid
		RETURNING `+categoryColumns, owner, id, c.Name, c.ParentID, c.Archived))
	if err != nil {
		return ledger.Category{}, fmt.Errorf("update category: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ledger.Category{}, fmt.Errorf("commit category edit: %w", err)
	}
	return c, nil
}

const tagColumns = `id::text, name, archived_at IS NOT NULL`

func scanTag(row scanner) (ledger.Tag, error) {
	var t ledger.Tag
	err := row.Scan(&t.ID, &t.Name, &t.Archived)
	return t, err
}

func (s *LedgerStore) ListTags(ctx context.Context, owner string, includeArchived bool) ([]ledger.Tag, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+tagColumns+` FROM tags
		WHERE user_id = $1::text::uuid AND ($2::boolean OR archived_at IS NULL)
		ORDER BY lower(name), id`, owner, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ledger.Tag, error) { return scanTag(row) })
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}
	return items, nil
}

func (s *LedgerStore) CreateTag(ctx context.Context, owner, name string) (ledger.Tag, error) {
	t, err := scanTag(s.pool.QueryRow(ctx, `INSERT INTO tags (id, user_id, name)
		SELECT gen_random_uuid(), id, $2 FROM users WHERE id = $1::text::uuid
		RETURNING `+tagColumns, owner, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Tag{}, ledger.ErrNotFound
	}
	if err != nil {
		return ledger.Tag{}, fmt.Errorf("insert tag: %w", err)
	}
	return t, nil
}

func (s *LedgerStore) EditTag(ctx context.Context, owner, id string, input ledger.TagPatch) (ledger.Tag, error) {
	t, err := scanTag(s.pool.QueryRow(ctx, `UPDATE tags SET name = COALESCE($3::text, name),
		archived_at = CASE WHEN $4::boolean THEN COALESCE(archived_at, now())
			WHEN $4::boolean IS NULL THEN archived_at END
		WHERE user_id = $1::text::uuid AND id = $2::text::uuid
		RETURNING `+tagColumns, owner, id, input.Name, input.Archived))
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Tag{}, ledger.ErrNotFound
	}
	if err != nil {
		return ledger.Tag{}, fmt.Errorf("update tag: %w", err)
	}
	return t, nil
}
