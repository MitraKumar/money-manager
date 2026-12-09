package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

func TestConcurrentCategoryChangesAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner := testdb.Owner(ctx, t, pool)
	catalog := ledger.NewCatalog(postgres.NewLedgerStore(pool))
	root, err := catalog.CreateCategory(ctx, owner, ledger.CategoryInput{Name: "Food", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}

	concurrent := make(chan struct{})
	archived, created := make(chan error, 1), make(chan error, 1)
	go func() {
		<-concurrent
		retire := true
		_, err := catalog.EditCategory(ctx, owner, root.ID, ledger.CategoryPatch{Archived: &retire})
		archived <- err
	}()
	go func() {
		<-concurrent
		_, err := catalog.CreateCategory(ctx, owner, ledger.CategoryInput{
			Name: "Groceries", Kind: "expense", ParentID: &root.ID,
		})
		created <- err
	}()
	close(concurrent)
	archiveErr, createErr := <-archived, <-created
	var invalid *ledger.ValidationError
	if (archiveErr == nil) == (createErr == nil) ||
		!errors.As(archiveErr, &invalid) && !errors.As(createErr, &invalid) {
		t.Fatalf("expected just one change, got archive error %v and create error %v", archiveErr, createErr)
	}

	items, err := catalog.ListCategories(ctx, owner, ledger.CategoryList{})
	if err != nil || archiveErr == nil && len(items) != 0 || createErr == nil && len(items) != 2 {
		t.Fatalf("inconsistent active hierarchy: %+v, %v", items, err)
	}
}
