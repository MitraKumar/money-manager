package ledger_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

func TestAccountInput(t *testing.T) {
	base := ledger.AccountInput{
		Name: "Travel savings", Kind: "bank", OpeningBalanceMinor: 0, OpeningDate: "2028-02-29",
	}
	for _, tc := range []struct {
		name   string
		change func(*ledger.AccountInput)
		field  string
	}{
		{"zero balance", func(*ledger.AccountInput) {}, ""},
		{"maximum", func(in *ledger.AccountInput) { in.OpeningBalanceMinor = ledger.MaxMinorAmount }, ""},
		{"negative loan balance", func(in *ledger.AccountInput) {
			in.Kind, in.OpeningBalanceMinor = "loan", -ledger.MaxMinorAmount
		}, ""},
		{"positive overflow", func(in *ledger.AccountInput) { in.OpeningBalanceMinor = ledger.MaxMinorAmount + 1 }, "openingBalanceMinor"},
		{"negative overflow", func(in *ledger.AccountInput) { in.OpeningBalanceMinor = -ledger.MaxMinorAmount - 1 }, "openingBalanceMinor"},
		{"invalid kind", func(in *ledger.AccountInput) { in.Kind = "unknown" }, "kind"},
		{"blank name", func(in *ledger.AccountInput) { in.Name = "\u00a0\t" }, "name"},
		{"NUL in name", func(in *ledger.AccountInput) { in.Name = "Account\x00name" }, "name"},
		{"invalid UTF-8", func(in *ledger.AccountInput) { in.Name = "\xff" }, "name"},
		{"non-leap February", func(in *ledger.AccountInput) { in.OpeningDate = "2027-02-29" }, "openingDate"},
		{"year zero", func(in *ledger.AccountInput) { in.OpeningDate = "0000-01-01" }, "openingDate"},
		{"timestamp instead of date", func(in *ledger.AccountInput) { in.OpeningDate = "2028-02-29T00:00:00Z" }, "openingDate"},
		{"unpadded date", func(in *ledger.AccountInput) { in.OpeningDate = "2028-2-9" }, "openingDate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.change(&in)
			checkField(t, in.Validate(), tc.field)
		})
	}
}

func TestTransactionInput(t *testing.T) {
	source := "aaaaaaaa-1111-4111-8111-111111111111"
	destination := "BBBBBBBB-2222-4222-8222-222222222222"
	category := "cccccccc-3333-4333-8333-333333333333"
	sameAccount := strings.ToUpper(source)
	empty := ""
	badID := "gggggggg-4444-4444-8444-444444444444"

	base := ledger.TransactionInput{
		ID: "dddddddd-4444-4444-8444-444444444444", Kind: "expense",
		AccountID: source, AmountMinor: 1, OccurredOn: "2026-12-09", Description: "দুপুরের খাবার",
	}
	transfer := func(in *ledger.TransactionInput, destination *string) {
		in.Kind, in.DestinationAccountID = "transfer", destination
	}

	for _, tc := range []struct {
		name   string
		change func(*ledger.TransactionInput)
		field  string
	}{
		{"uncategorized expense", func(*ledger.TransactionInput) {}, ""},
		{"categorized income", func(in *ledger.TransactionInput) {
			in.Kind, in.CategoryID, in.AmountMinor = "income", &category, ledger.MaxMinorAmount
		}, ""},
		{"transfer to distinct uppercase UUID", func(in *ledger.TransactionInput) { transfer(in, &destination) }, ""},
		{"same transfer account regardless of case", func(in *ledger.TransactionInput) { transfer(in, &sameAccount) }, "destinationAccountId"},
		{"missing transfer destination", func(in *ledger.TransactionInput) { transfer(in, nil) }, "destinationAccountId"},
		{"malformed transfer destination", func(in *ledger.TransactionInput) { transfer(in, &badID) }, "destinationAccountId"},
		{"transfer with category", func(in *ledger.TransactionInput) {
			transfer(in, &destination)
			in.CategoryID = &category
		}, "categoryId"},
		{"expense with destination", func(in *ledger.TransactionInput) { in.DestinationAccountID = &destination }, "destinationAccountId"},
		{"explicit empty category", func(in *ledger.TransactionInput) { in.CategoryID = &empty }, "categoryId"},
		{"invalid kind", func(in *ledger.TransactionInput) { in.Kind = "refund" }, "kind"},
		{"missing retry key", func(in *ledger.TransactionInput) { in.ID = "" }, "id"},
		{"malformed retry key", func(in *ledger.TransactionInput) { in.ID = badID }, "id"},
		{"malformed account ID", func(in *ledger.TransactionInput) { in.AccountID = strings.ReplaceAll(source, "-", "") }, "accountId"},
		{"wrong UUID separator", func(in *ledger.TransactionInput) { in.AccountID = strings.Replace(source, "-", ":", 1) }, "accountId"},
		{"zero amount", func(in *ledger.TransactionInput) { in.AmountMinor = 0 }, "amountMinor"},
		{"negative amount", func(in *ledger.TransactionInput) { in.AmountMinor = -1 }, "amountMinor"},
		{"amount past safe integer limit", func(in *ledger.TransactionInput) { in.AmountMinor = ledger.MaxMinorAmount + 1 }, "amountMinor"},
		{"invalid accounting date", func(in *ledger.TransactionInput) { in.OccurredOn = "2026-04-31" }, "occurredOn"},
		{"blank description", func(in *ledger.TransactionInput) { in.Description = " \t" }, "description"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.change(&in)
			checkField(t, in.Validate(), tc.field)
		})
	}
}

func TestValidationErrorsDoNotEchoInput(t *testing.T) {
	in := ledger.AccountInput{Name: "private value\x00"}
	err := in.Validate()
	checkField(t, err, "name")
	if strings.Contains(err.Error(), "private value") {
		t.Fatal("validation error exposed input")
	}
}

func checkField(t *testing.T, err error, field string) {
	t.Helper()
	if field == "" {
		if err != nil {
			t.Fatalf("unexpected validation error: %v", err)
		}
		return
	}
	var invalid *ledger.ValidationError
	if !errors.As(err, &invalid) || invalid.Field != field {
		t.Fatalf("want validation error for %s, got %v", field, err)
	}
}
