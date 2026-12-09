package postgres_test

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

func TestLedgerAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	first, second := testdb.Owner(ctx, t, pool), testdb.Owner(ctx, t, pool)
	service := ledger.NewService(postgres.NewLedgerStore(pool), func() time.Time {
		// The UTC instant is already December 9 in the owners' ledger timezone.
		return time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	})
	account := func(owner, name, date string, opening int64) ledger.Account {
		t.Helper()
		var key string
		if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&key); err != nil {
			t.Fatal(err)
		}
		created, err := service.CreateAccount(ctx, owner, key, ledger.AccountInput{
			Name: name, Kind: "bank", OpeningDate: date, OpeningBalanceMinor: opening,
		})
		if err != nil || !created.Created || created.Account.ID == "" || created.Account.BalanceAsOf != "2026-12-09" || created.Account.Currency != "INR" {
			t.Fatalf("create account = %+v, %v", created, err)
		}
		return created.Account
	}
	balance := func(owner, id string, want int64) {
		t.Helper()
		a, err := service.Account(ctx, owner, id)
		if err != nil || a.BalanceMinor != strconv.FormatInt(want, 10) || a.BalanceAsOf != "2026-12-09" {
			t.Fatalf("balance = %s on %q, %v; want %d on 2026-12-09", a.BalanceMinor, a.BalanceAsOf, err, want)
		}
	}
	id := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	newEntry := func(kind, accountID string, amount int64) ledger.TransactionInput {
		return ledger.TransactionInput{
			ID: id(), Kind: kind, AccountID: accountID, AmountMinor: amount,
			OccurredOn: "2026-12-09", Description: "Disposable fixture",
		}
	}
	create := func(owner string, input ledger.TransactionInput) ledger.Transaction {
		t.Helper()
		r, err := service.CreateTransaction(ctx, owner, input)
		if err != nil || !r.Created || r.Entry.ID != input.ID || r.Entry.Revision != 1 || r.Entry.Currency != "INR" {
			t.Fatalf("creation = %+v, %v", r, err)
		}
		return r.Entry
	}

	checking := account(first, "Checking", "2026-12-01", 100000)
	savings := account(first, "Savings", "2026-12-05", 0)
	foreign := account(second, "Other owner's account", "2026-12-01", -150)
	future := account(first, "Future account", "2026-12-10", 2000)
	if checking.BalanceMinor != "100000" || foreign.BalanceMinor != "-150" || future.BalanceMinor != "0" {
		t.Fatalf("incorrect opening balances: %s, %s, %s", checking.BalanceMinor, foreign.BalanceMinor, future.BalanceMinor)
	}
	balance(first, future.ID, 0)

	income := newEntry("income", checking.ID, 50000)
	expense := newEntry("expense", checking.ID, 10000)
	transfer := newEntry("transfer", checking.ID, 30000)
	transfer.DestinationAccountID = &savings.ID
	create(first, income)
	create(first, expense)
	balance(first, checking.ID, 140000)
	original := create(first, transfer)
	balance(first, checking.ID, 110000)
	balance(first, savings.ID, 30000)

	retry := transfer
	retry.ID = strings.ToUpper(retry.ID)
	r, err := service.CreateTransaction(ctx, first, retry)
	if err != nil || r.Created || r.Entry.ID != original.ID || r.Entry.AmountMinor != original.AmountMinor {
		t.Fatalf("retry = %+v, %v", r, err)
	}
	retry.AmountMinor++
	if _, err := service.CreateTransaction(ctx, first, retry); !errors.Is(err, ledger.ErrConflict) {
		t.Fatalf("changed retry error = %v", err)
	}
	balance(first, checking.ID, 110000)
	balance(first, savings.ID, 30000)

	filtered, err := service.List(ctx, first, ledger.ListQuery{
		AccountID: savings.ID, From: "2026-12-09", To: "2026-12-09",
	})
	if err != nil || len(filtered.Items) != 1 || filtered.Items[0].ID != transfer.ID || filtered.Next != nil {
		t.Fatalf("destination filter = %+v, %v", filtered, err)
	}

	// All three dates are equal: the UUID tie-breaker must drive pagination.
	wantOrder := []string{income.ID, expense.ID, transfer.ID}
	sort.Sort(sort.Reverse(sort.StringSlice(wantOrder)))
	var after *ledger.Position
	for index, want := range wantOrder {
		page, err := service.List(ctx, first, ledger.ListQuery{Limit: 1, After: after})
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != want ||
			(page.Next != nil) != (index < len(wantOrder)-1) {
			t.Fatalf("page %d = %+v, %v; want %s", index, page, err, want)
		}
		after = page.Next
	}
	if _, err := service.Account(ctx, second, checking.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("cross-owner account read error = %v", err)
	}
	if _, err := service.List(ctx, second, ledger.ListQuery{AccountID: checking.ID}); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("cross-owner account filter error = %v", err)
	}
	if _, err := service.CreateTransaction(ctx, second, newEntry("expense", checking.ID, 1)); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("cross-owner source error = %v", err)
	}
	cross := newEntry("transfer", checking.ID, 1)
	cross.DestinationAccountID = &foreign.ID
	if _, err := service.CreateTransaction(ctx, first, cross); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("cross-owner destination error = %v", err)
	}

	early := newEntry("transfer", checking.ID, 1)
	early.DestinationAccountID, early.OccurredOn = &savings.ID, "2026-12-04"
	_, err = service.CreateTransaction(ctx, first, early)
	var invalid *ledger.ValidationError
	if !errors.As(err, &invalid) || invalid.Field != "occurredOn" {
		t.Fatalf("transfer before destination opening date error = %v", err)
	}
	var category string
	if err := pool.QueryRow(ctx, `INSERT INTO categories (id,user_id,name,kind)
		VALUES (gen_random_uuid(),$1::text::uuid,'Fixture groceries','expense') RETURNING id::text`, second).Scan(&category); err != nil {
		t.Fatal(err)
	}
	crossCategory := newEntry("expense", checking.ID, 1)
	crossCategory.CategoryID = &category
	if _, err := service.CreateTransaction(ctx, first, crossCategory); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("cross-owner category error = %v", err)
	}

	// A future entry is listed but does not affect today's balance.
	futureIncome := newEntry("income", checking.ID, 25)
	futureIncome.OccurredOn = "2026-12-10"
	create(first, futureIncome)
	balance(first, checking.ID, 110000)
	if _, err := pool.Exec(ctx, "UPDATE transactions SET deleted_at=now() WHERE user_id=$1::text::uuid AND id=$2::text::uuid", first, income.ID); err != nil {
		t.Fatal(err)
	}
	balance(first, checking.ID, 60000)
	if _, err := service.CreateTransaction(ctx, first, income); !errors.Is(err, ledger.ErrConflict) {
		t.Fatalf("deleted entry retry = %v", err)
	}
	page, err := service.List(ctx, first, ledger.ListQuery{})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("list without deleted row = %+v, %v", page, err)
	}

	{ // Concurrent identical requests commit one entry.
		in := newEntry("income", foreign.ID, 25)
		var wg sync.WaitGroup
		done := make(chan ledger.Creation, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := service.CreateTransaction(ctx, second, in)
				if err != nil {
					t.Errorf("concurrent creation: %v", err)
					return
				}
				done <- r
			}()
		}
		wg.Wait()
		close(done)
		inserted, replies := 0, 0
		for r := range done {
			replies++
			if r.Created {
				inserted++
			}
		}
		if inserted != 1 || replies != 8 {
			t.Fatalf("concurrent inserts = %d with %d replies", inserted, replies)
		}
		balance(second, foreign.ID, -125)
	}

	// Postgres SUM(bigint) must stay exact even beyond a Go int64. We seed
	// valid independent transactions in one statement to keep the test fast.
	a := account(second, "Limit test", "2026-12-01", ledger.MaxMinorAmount)
	if _, err := pool.Exec(ctx, `INSERT INTO transactions
		(id, user_id, kind, account_id, amount_minor, occurred_on, description)
		SELECT gen_random_uuid(), $1::text::uuid, 'income', $2::text::uuid, $3, '2026-12-09', 'range fixture'
		FROM generate_series(1, 1025)`, second, a.ID, ledger.MaxMinorAmount); err != nil {
		t.Fatal(err)
	}
	got, err := service.Account(ctx, second, a.ID)
	if err != nil || got.BalanceMinor != "9241386435364256766" {
		t.Fatalf("balance beyond int64 = %q, %v", got.BalanceMinor, err)
	}
}

func TestAccountCreationRetryAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	owner := testdb.Owner(ctx, t, pool)
	store := postgres.NewLedgerStore(pool)
	service := ledger.NewService(store, nil)
	input := ledger.AccountInput{Name: "Retry", Kind: "bank", OpeningDate: "2026-12-01"}
	const key = "8ddd5e73-7ddf-46d1-8100-e7aa37763923"
	type answer struct {
		result ledger.AccountCreation
		err    error
	}
	const workers = 8
	start := make(chan struct{})
	answers := make(chan answer, workers)
	for range workers {
		go func() {
			<-start
			res, err := service.CreateAccount(ctx, owner, key, input)
			answers <- answer{res, err}
		}()
	}
	close(start)
	id, inserted := "", 0
	for range workers {
		a := <-answers
		if a.err != nil || a.result.Account.ID == "" {
			t.Fatalf("create or retry: %+v, %v", a.result, a.err)
		}
		if id != "" && a.result.Account.ID != id {
			t.Fatalf("retry returned different account ID: %s != %s", a.result.Account.ID, id)
		}
		id = a.result.Account.ID
		if a.result.Created {
			inserted++
		}
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM accounts WHERE user_id=$1::text::uuid", owner).Scan(&count); err != nil || inserted != 1 || count != 1 {
		t.Fatalf("created replies=%d, accounts=%d, error=%v", inserted, count, err)
	}
	// A later account rename must not change which original payload replays.
	if _, err := pool.Exec(ctx, "UPDATE accounts SET name='Renamed' WHERE id=$1::text::uuid", id); err != nil {
		t.Fatal(err)
	}
	got, err := service.CreateAccount(ctx, owner, key, input)
	if err != nil || got.Created || got.Account.ID != id || got.Account.Name != "Renamed" {
		t.Fatalf("replay of original request after rename = %+v, %v", got, err)
	}
}
