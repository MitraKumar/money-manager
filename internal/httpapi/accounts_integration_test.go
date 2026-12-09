package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/httpapi"
	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

type lifecycleAccount struct {
	ID                  string
	Name                string
	Kind                string
	OpeningBalanceMinor int64
	OpeningDate         string
	Currency            string
	BalanceMinor        string
	BalanceAsOf         string
	Hidden              bool
	Archived            bool
	ExcludeFromTotals   bool
	SortOrder           int32
}

type accountListResponse struct {
	Currency          string
	BalanceAsOf       string
	TotalBalanceMinor string
	Groups            []struct {
		Kind  string
		Items []lifecycleAccount
	}
}

func TestAccountLifecycleHTTPAgainstPostgres(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	first := testdb.Owner(ctx, t, db)
	second := testdb.Owner(ctx, t, db)
	now := func() time.Time { return time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC) }
	store := postgres.NewLedgerStore(db)
	mux := http.NewServeMux()
	httpapi.RegisterLedger(mux, ledger.NewService(store, now), store, func(r *http.Request) (string, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer first-account-fixture":
			return first, nil
		case "Bearer second-account-fixture":
			return second, nil
		default:
			return "", httpapi.ErrUnauthenticated
		}
	})
	const (
		firstToken  = "Bearer first-account-fixture"
		secondToken = "Bearer second-account-fixture"
		accounts    = "/api/v1/accounts"
		entries     = "/api/v1/transactions"
		when        = "2026-12-09"
	)

	request := func(method, path, body, token, key string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Authorization", token)
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s = %d, %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	getList := func(query, token string) accountListResponse {
		t.Helper()
		w := request("GET", accounts+query, "", token, "", 200)
		return decodeLifecycleJSON[accountListResponse](t, w)
	}
	getAccount := func(id string) lifecycleAccount {
		t.Helper()
		w := request("GET", accounts+"/"+id, "", firstToken, "", 200)
		return decodeLifecycleJSON[lifecycleAccount](t, w)
	}
	update := func(id, body string) lifecycleAccount {
		t.Helper()
		w := request("PATCH", accounts+"/"+id, body, firstToken, "", 200)
		return decodeLifecycleJSON[lifecycleAccount](t, w)
	}
	makeAccount := func(input, key, token string) lifecycleAccount {
		t.Helper()
		w := request("POST", accounts, input, token, key, 201)
		return decodeLifecycleJSON[lifecycleAccount](t, w)
	}
	names := func(list accountListResponse) []string {
		out := []string{}
		for _, group := range list.Groups {
			for _, a := range group.Items {
				if a.Kind != group.Kind || a.BalanceAsOf != list.BalanceAsOf {
					t.Fatalf("inconsistent account or grouping: %+v", list)
				}
				out = append(out, a.Name)
			}
		}
		return out
	}
	assertAccounts := func(query, total string, want ...string) {
		t.Helper()
		list := getList(query, firstToken)
		if list.TotalBalanceMinor != total || list.Currency != "INR" || list.BalanceAsOf != when ||
			!reflect.DeepEqual(names(list), want) {
			t.Fatalf("list %q = %+v, accounts %v; want total %s and %v", query, list, names(list), total, want)
		}
	}
	empty := getList("", firstToken)
	if empty.Groups == nil || len(empty.Groups) != 0 || empty.TotalBalanceMinor != "0" ||
		empty.Currency != "INR" || empty.BalanceAsOf != when {
		t.Fatalf("empty account list = %+v", empty)
	}
	unauthorized := request("GET", accounts, "", "", "", 401)
	if unauthorized.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("unauthenticated account listing should request bearer auth")
	}

	const (
		checkingKey = "16000000-0000-0000-0000-000000000011"
		checkingIn  = `{"name":"Checking","kind":"bank","openingDate":"2026-12-07","openingBalanceMinor":9007199254740991}`
	)
	checking := makeAccount(checkingIn, checkingKey, firstToken)
	savings := makeAccount(`{"name":"Savings","kind":"bank","openingDate":"2026-12-07","openingBalanceMinor":20}`,
		"16000000-0000-0000-0000-000000000012", firstToken)
	cash := makeAccount(`{"name":"Cash","kind":"cash","openingDate":"2026-12-07","openingBalanceMinor":-5}`,
		"16000000-0000-0000-0000-000000000013", firstToken)
	future := makeAccount(`{"name":"Future","kind":"property","openingDate":"2026-12-10","openingBalanceMinor":90}`,
		"16000000-0000-0000-0000-000000000014", firstToken)
	makeAccount(`{"name":"Other owner","kind":"bank","openingDate":"2026-12-07","openingBalanceMinor":23}`,
		"16000000-0000-0000-0000-000000000015", secondToken)
	if checking.SortOrder != 2147483647 || checking.Hidden || checking.Archived || checking.ExcludeFromTotals || future.BalanceMinor != "0" {
		t.Fatalf("incorrect create defaults or future balance: checking %+v, future %+v", checking, future)
	}
	assertAccounts("", "9007199254741006", "Checking", "Savings", "Cash", "Future")
	otherList := getList("", secondToken)
	if otherList.TotalBalanceMinor != "23" || !reflect.DeepEqual(names(otherList), []string{"Other owner"}) {
		t.Fatalf("other account leaked into owner listing: %+v", otherList)
	}

	changed := update(checking.ID, `{"name":"Daily","sortOrder":2}`)
	update(savings.ID, `{"sortOrder":1}`)
	if changed.Name != "Daily" || changed.SortOrder != 2 || changed.OpeningBalanceMinor != checking.OpeningBalanceMinor ||
		changed.BalanceMinor != checking.BalanceMinor || changed.OpeningDate != checking.OpeningDate {
		t.Fatalf("account metadata patch modified opening data: %+v", changed)
	}
	retry := request("POST", accounts, checkingIn, firstToken, checkingKey, 200)
	if replay := decodeLifecycleJSON[lifecycleAccount](t, retry); replay.ID != checking.ID || replay.Name != "Daily" || replay.SortOrder != 2 {
		t.Fatalf("original create retry did not return current account: %+v", replay)
	}
	assertAccounts("", "9007199254741006", "Savings", "Daily", "Cash", "Future")

	transferID := "16000000-0000-0000-0000-000000000021"
	transfer := `{"id":"` + transferID + `","kind":"transfer","accountId":"` + checking.ID +
		`","destinationAccountId":"` + savings.ID + `","amountMinor":40,"occurredOn":"2026-12-08","description":"Transfer"}`
	request("POST", entries, transfer, firstToken, "", 201)
	assertAccounts("", "9007199254741006", "Savings", "Daily", "Cash", "Future")
	income := `{"id":"16000000-0000-0000-0000-000000000022","kind":"income","accountId":"` + savings.ID +
		`","amountMinor":11,"occurredOn":"2026-12-09","description":"Income"}`
	request("POST", entries, income, firstToken, "", 201)
	if source, dest := getAccount(checking.ID), getAccount(savings.ID); source.BalanceMinor != "9007199254740951" || dest.BalanceMinor != "71" {
		t.Fatalf("incorrect transfer balances: %s and %s", source.BalanceMinor, dest.BalanceMinor)
	}
	before := request("GET", "/api/v1/reports/monthly?month=2026-12", "", firstToken, "", 200).Body.String()

	if updated := update(cash.ID, `{"hidden":true,"kind":"debit_card"}`); !updated.Hidden || updated.Kind != "debit_card" {
		t.Fatalf("wrong hidden/group state: %+v", updated)
	}
	assertAccounts("", "9007199254741017", "Savings", "Daily", "Future")
	assertAccounts("?includeHidden=true", "9007199254741017", "Savings", "Daily", "Cash", "Future")
	update(savings.ID, `{"excludeFromTotals":true}`)
	assertAccounts("", "9007199254740946", "Savings", "Daily", "Future")
	update(checking.ID, `{"archived":true}`)
	assertAccounts("", "-5", "Savings", "Future")
	assertAccounts("?includeHidden=true&includeArchived=true", "-5", "Savings", "Daily", "Cash", "Future")

	current := getAccount(checking.ID)
	if !current.Archived || current.BalanceMinor != "9007199254740951" || current.BalanceAsOf != when {
		t.Fatalf("archiving did not retain the balance/history date: %+v", current)
	}
	type activityPage struct {
		NextCursor string
		Items      []struct {
			ID                   string
			AccountID            string
			DestinationAccountID string
		}
	}
	sourcePath := accounts + "/" + checking.ID + "/activity"
	destPath := accounts + "/" + savings.ID + "/activity"
	sourcePage := decodeLifecycleJSON[activityPage](t, request("GET", sourcePath, "", firstToken, "", 200))
	destHead := decodeLifecycleJSON[activityPage](t, request("GET", destPath+"?limit=1", "", firstToken, "", 200))
	if destHead.NextCursor == "" || len(destHead.Items) != 1 || destHead.Items[0].ID == transferID {
		t.Fatalf("incorrect activity first page: %+v", destHead)
	}
	destTail := decodeLifecycleJSON[activityPage](t, request("GET", destPath+"?cursor="+url.QueryEscape(destHead.NextCursor), "", firstToken, "", 200))
	if len(sourcePage.Items) != 1 || len(destTail.Items) != 1 || sourcePage.Items[0].ID != transferID ||
		sourcePage.Items[0] != destTail.Items[0] || destTail.Items[0].DestinationAccountID != savings.ID {
		t.Fatalf("transfer history missing or inconsistent: %+v, %+v", sourcePage, destTail)
	}
	noActivity := decodeLifecycleJSON[activityPage](t, request("GET", sourcePath+"?from=2026-12-09", "", firstToken, "", 200))
	if noActivity.Items == nil || len(noActivity.Items) != 0 {
		t.Fatalf("activity date filter = %+v", noActivity)
	}
	request("GET", sourcePath+"?cursor="+url.QueryEscape(destHead.NextCursor), "", firstToken, "", 400)
	request("GET", sourcePath+"?accountId="+savings.ID, "", firstToken, "", 400)

	archivedEntry := `{"id":"16000000-0000-0000-0000-000000000023","kind":"income","accountId":"` + checking.ID +
		`","amountMinor":1,"occurredOn":"2026-12-09","description":"New entry"}`
	request("POST", entries, archivedEntry, firstToken, "", 404)
	request("POST", entries, transfer, firstToken, "", 200)
	after := request("GET", "/api/v1/reports/monthly?month=2026-12", "", firstToken, "", 200).Body.String()
	if before != after {
		t.Fatalf("account settings unexpectedly changed cash flow: before %s after %s", before, after)
	}
	update(checking.ID, `{"archived":false}`)
	update(savings.ID, `{"excludeFromTotals":false}`)
	update(cash.ID, `{"hidden":false}`)
	assertAccounts("", "9007199254741017", "Savings", "Daily", "Cash", "Future")
	request("POST", entries, archivedEntry, firstToken, "", 201)
	assertAccounts("", "9007199254741018", "Savings", "Daily", "Cash", "Future")

	request("PATCH", accounts+"/"+checking.ID, `{"name":"Unauthorized"}`, secondToken, "", 404)
	request("GET", accounts+"/"+checking.ID, "", secondToken, "", 404)
	request("GET", sourcePath, "", secondToken, "", 404)
	for _, payload := range []string{`{}`, `{"sortOrder":-1}`, `{"sortOrder":2147483648}`, `{"kind":"other"}`, `{"name":"   "}`, `{"name":"X","hidden":null}`, `{"openingBalanceMinor":0}`, `{"ownerId":"other","hidden":true}`} {
		request("PATCH", accounts+"/"+checking.ID, payload, firstToken, "", 400)
	}
	request("GET", accounts+"?includeHidden=yes", "", firstToken, "", 400)
	request("GET", accounts+"?includeArchived=true&includeArchived=false", "", firstToken, "", 400)
}

func decodeLifecycleJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response: %v (%s)", err, w.Body.String())
	}
	return value
}
