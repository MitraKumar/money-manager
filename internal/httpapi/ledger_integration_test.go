package httpapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

type httpAccount struct {
	ID           string `json:"id"`
	Currency     string `json:"currency"`
	BalanceMinor string `json:"balanceMinor"`
	BalanceAsOf  string `json:"balanceAsOf"`
}

type httpEntry struct {
	ID          string `json:"id"`
	AmountMinor int64  `json:"amountMinor"`
	Revision    int    `json:"revision"`
}

type httpPage struct {
	Items      []httpEntry `json:"items"`
	NextCursor string      `json:"nextCursor"`
}

type httpReport struct {
	Month        string `json:"month"`
	Currency     string `json:"currency"`
	IncomeMinor  string `json:"incomeMinor"`
	ExpenseMinor string `json:"expenseMinor"`
	NetMinor     string `json:"netMinor"`
}

func TestLedgerHTTPAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	store := postgres.NewLedgerStore(pool)
	service := ledger.NewService(store, func() time.Time {
		return time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	})
	mux := http.NewServeMux()
	signingKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewClerkSessionVerifier(clerkFixtureConfig(t, signingKey.Public()))
	if err != nil {
		t.Fatal(err)
	}
	profiles := ledger.NewProfiles(store)
	RegisterProfiles(mux, verifier, profiles)
	RegisterLedger(mux, service, store, ClerkLedgerOwner(verifier, profiles))
	// Each invocation creates fresh synthetic identities through the public HTTP
	// onboarding route, never by injecting an owner ID or reusing live tokens.
	tokens := make(map[string]string)
	for _, label := range []string{"fixture-one", "fixture-two", "fixture-without-onboarding"} {
		subject := "ledger-http-test-" + rand.Text()
		claims := clerkFixtureClaims()
		claims["sub"] = subject
		tokens[label] = signClerkFixture(t, signingKey, claims)
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for _, stmt := range []string{
				`DELETE FROM transactions WHERE user_id IN (
					SELECT id FROM users WHERE identity_issuer=$1 AND identity_subject=$2)`,
				`DELETE FROM accounts WHERE user_id IN (
					SELECT id FROM users WHERE identity_issuer=$1 AND identity_subject=$2)`,
				`DELETE FROM users WHERE identity_issuer=$1 AND identity_subject=$2`,
			} {
				if _, err := pool.Exec(ctx, stmt, clerkFixtureIssuer, subject); err != nil {
					t.Errorf("remove HTTP fixture: %v", err)
				}
			}
		})
	}
	server := httptest.NewServer(mux)
	defer server.Close()

	send := func(method, path, token string, body any, status int, keys ...string) []byte {
		t.Helper()
		var raw []byte
		if body != nil {
			switch value := body.(type) {
			case json.RawMessage:
				raw = value
			default:
				var err error
				raw, err = json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, key := range keys {
			req.Header.Add("Idempotency-Key", key)
		}
		if signed, ok := tokens[token]; ok {
			token = signed
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Origin", ledgerBrowser)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") ||
			res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s returned %d, %q; want %d JSON with no-store", method, path, res.StatusCode, data, status)
		}
		return data
	}

	newKey := func() string {
		t.Helper()
		var key string
		if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	account := func(token, name string, opening int64) httpAccount {
		t.Helper()
		a := decodeLedgerResponse[httpAccount](t, send(http.MethodPost, "/api/v1/accounts", token, map[string]any{
			"name": name, "kind": "bank", "openingBalanceMinor": opening, "openingDate": "2026-12-01",
		}, http.StatusCreated, newKey()))
		if a.ID == "" || a.Currency != "INR" || a.BalanceAsOf != "2026-12-09" || a.BalanceMinor != strconv.FormatInt(opening, 10) {
			t.Fatalf("opened account = %+v", a)
		}
		return a
	}
	balance := func(token, id, want string) {
		t.Helper()
		r := send(http.MethodGet, "/api/v1/accounts/"+id, token, nil, http.StatusOK)
		a := decodeLedgerResponse[httpAccount](t, r)
		if a.BalanceMinor != want || a.BalanceAsOf != "2026-12-09" {
			t.Fatalf("account balance = %+v; want %s on ledger date", a, want)
		}
	}
	entry := func(kind, account, date string, amount int64) map[string]any {
		t.Helper()
		return map[string]any{"id": newKey(), "kind": kind, "accountId": account, "amountMinor": amount, "occurredOn": date, "description": "HTTP fixture"}
	}
	report := func(owner, month string, want httpReport) {
		t.Helper()
		r := send(http.MethodGet, "/api/v1/reports/monthly?month="+month, owner, nil, http.StatusOK)
		got := decodeLedgerResponse[httpReport](t, r)
		if got != want {
			t.Fatalf("monthly report = %+v; want %+v", got, want)
		}
	}
	checkError := func(data []byte, code string) {
		t.Helper()
		err := decodeLedgerResponse[struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}](t, data)
		if err.Code != code || err.Message == "" {
			t.Fatalf("error response = %+v; want %q", err, code)
		}
	}

	onboard := func(token string) profileResponse {
		t.Helper()
		const me, onboarding = "/api/v1/me", "/api/v1/onboarding"
		start := decodeLedgerResponse[profileResponse](t, send(http.MethodGet, me, token, nil, http.StatusOK))
		if start != (profileResponse{}) {
			t.Fatalf("new profile = %+v; expected no onboarding", start)
		}
		checkError(send(http.MethodGet, "/api/v1/transactions", token, nil, http.StatusForbidden), "onboarding_required")
		preferences := json.RawMessage(`{"currency":"INR","timezone":"Asia/Kolkata"}`)
		created := decodeLedgerResponse[profileResponse](t, send(http.MethodPut, onboarding, token, preferences, http.StatusOK))
		if !created.OnboardingComplete || created.ID == "" || created.Currency != "INR" || created.Timezone != "Asia/Kolkata" {
			t.Fatalf("onboarded profile = %+v", created)
		}
		persisted := decodeLedgerResponse[profileResponse](t, send(http.MethodGet, me, token, nil, http.StatusOK))
		if persisted != created {
			t.Fatalf("persisted profile = %+v, want %+v", persisted, created)
		}
		return persisted
	}
	first := onboard("fixture-one").ID
	second := onboard("fixture-two").ID
	if first == second {
		t.Fatal("separate signed identities resolved to the same profile")
	}

	checking := account("fixture-one", "Checking", 100000)
	savings := account("fixture-one", "Savings", 0)
	other := account("fixture-two", "Other owner", 10)
	const entries = "/api/v1/transactions"
	income := entry("income", checking.ID, "2026-12-08", 50000)
	expense := entry("expense", checking.ID, "2026-12-08", 10000)
	transfer := entry("transfer", checking.ID, "2026-12-09", 30000)
	transfer["destinationAccountId"] = savings.ID
	send(http.MethodPost, entries, "fixture-one", income, http.StatusCreated)
	send(http.MethodPost, entries, "fixture-one", expense, http.StatusCreated)
	balance("fixture-one", checking.ID, "140000")
	firstReceipt := send(http.MethodPost, entries, "fixture-one", transfer, http.StatusCreated)
	balance("fixture-one", checking.ID, "110000")
	balance("fixture-one", savings.ID, "30000")
	retryReceipt := send(http.MethodPost, entries, "fixture-one", transfer, http.StatusOK)
	if !bytes.Equal(firstReceipt, retryReceipt) {
		t.Fatal("the retry did not return the original creation receipt")
	}
	transfer["amountMinor"] = 31000
	checkError(send(http.MethodPost, entries, "fixture-one", transfer, http.StatusConflict), "transaction_conflict")
	balance("fixture-one", checking.ID, "110000")
	balance("fixture-one", savings.ID, "30000")

	dateFilter := url.Values{"accountId": {savings.ID}, "from": {"2026-12-09"}, "to": {"2026-12-09"}}
	page := decodeLedgerResponse[httpPage](t, send(http.MethodGet, entries+"?"+dateFilter.Encode(), "fixture-one", nil, http.StatusOK))
	if len(page.Items) != 1 || page.Items[0].ID != transfer["id"] || page.Items[0].AmountMinor != 30000 {
		t.Fatalf("incoming transfer filter = %+v", page)
	}
	query := url.Values{"limit": {"1"}, "from": {"2026-12-08"}}
	seen := make(map[string]bool)
	for i := 0; i < 3; i++ {
		page = decodeLedgerResponse[httpPage](t, send(http.MethodGet, entries+"?"+query.Encode(), "fixture-one", nil, http.StatusOK))
		if len(page.Items) != 1 || seen[page.Items[0].ID] || (page.NextCursor != "") != (i < 2) {
			t.Fatalf("unexpected page %d: %+v", i, page)
		}
		seen[page.Items[0].ID] = true
		if i == 0 {
			changed := url.Values{"from": {"2026-12-09"}, "cursor": {page.NextCursor}}
			checkError(send(http.MethodGet, entries+"?"+changed.Encode(), "fixture-one", nil, http.StatusBadRequest), "invalid_request")
			foreign := url.Values{"from": {"2026-12-08"}, "cursor": {page.NextCursor}}
			checkError(send(http.MethodGet, entries+"?"+foreign.Encode(), "fixture-two", nil, http.StatusBadRequest), "invalid_request")
		}
		query.Set("cursor", page.NextCursor)
	}
	if !reflect.DeepEqual(seen, map[string]bool{
		income["id"].(string): true, expense["id"].(string): true, transfer["id"].(string): true,
	}) {
		t.Fatalf("paginated transaction IDs = %v", seen)
	}
	page = decodeLedgerResponse[httpPage](t, send(http.MethodGet, entries, "fixture-two", nil, http.StatusOK))
	if page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("second owner saw unexpected entries = %+v", page)
	}

	checkError(send(http.MethodGet, "/api/v1/accounts/"+checking.ID, "fixture-two", nil, http.StatusNotFound), "not_found")
	checkError(send(http.MethodGet, entries+"?accountId="+checking.ID, "fixture-two", nil, http.StatusNotFound), "not_found")
	checkError(send(http.MethodPost, entries, "fixture-two", entry("expense", checking.ID, "2026-12-09", 1), http.StatusNotFound), "not_found")
	crossOwner := entry("transfer", checking.ID, "2026-12-09", 1)
	crossOwner["destinationAccountId"] = other.ID
	checkError(send(http.MethodPost, entries, "fixture-one", crossOwner, http.StatusNotFound), "not_found")

	// Ignore deleted rows and entries outside the specific reporting month.
	deleted := entry("income", checking.ID, "2026-12-31", 200)
	send(http.MethodPost, entries, "fixture-one", deleted, http.StatusCreated)
	if _, err := pool.Exec(ctx, "UPDATE transactions SET deleted_at=now() WHERE user_id=$1::text::uuid AND id=$2::text::uuid", first, deleted["id"]); err != nil {
		t.Fatal(err)
	}
	send(http.MethodPost, entries, "fixture-one", entry("income", checking.ID, "2027-01-01", 9999), http.StatusCreated)
	report("fixture-one", "2026-12", httpReport{Month: "2026-12", Currency: "INR", IncomeMinor: "50000", ExpenseMinor: "10000", NetMinor: "40000"})
	report("fixture-one", "2026-11", httpReport{Month: "2026-11", Currency: "INR", IncomeMinor: "0", ExpenseMinor: "0", NetMinor: "0"})
	report("fixture-two", "2026-12", httpReport{Month: "2026-12", Currency: "INR", IncomeMinor: "0", ExpenseMinor: "0", NetMinor: "0"})
	balance("fixture-one", checking.ID, "110000")

	for _, bad := range []string{
		entries + "?limit=0",
		entries + "?acountId=ignored",
		entries + "?month=2026-12",
		"/api/v1/reports/monthly?month=2026-12&limit=1",
		"/api/v1/reports/monthly?month=2026-12&unknown=1",
		entries + "?limit=1&limit=2",
		entries + "?cursor=bad",
		entries + "?from=2026-12-09&to=2026-12-08",
		"/api/v1/reports/monthly?month=2026-13",
	} {
		checkError(send(http.MethodGet, bad, "fixture-one", nil, http.StatusBadRequest), "invalid_request")
	}
	for _, invalid := range []json.RawMessage{
		json.RawMessage(`{"name":"No balance","kind":"bank","openingDate":"2026-12-01"}`),
		json.RawMessage(`{"name":"Wrong type","kind":"bank","openingDate":"2026-12-01","openingBalanceMinor":2.5}`),
		json.RawMessage(`{"name":"Override","kind":"bank","openingDate":"2026-12-01","openingBalanceMinor":0,"userId":"ignored"}`),
	} {
		checkError(send(http.MethodPost, "/api/v1/accounts", "fixture-one", invalid, http.StatusBadRequest), "invalid_request")
	}
	// Replay the same creation independently for two owners.
	const accounts = "/api/v1/accounts"
	accountBody := map[string]any{
		"name": "Retry fixture", "kind": "bank", "openingBalanceMinor": 7, "openingDate": "2026-12-01",
	}
	key := newKey()
	for _, keys := range [][]string{nil, {"not-a-uuid"}, {key, key}} {
		checkError(send(http.MethodPost, accounts, "fixture-one", accountBody, http.StatusBadRequest, keys...), "invalid_request")
	}
	created := decodeLedgerResponse[httpAccount](t, send(http.MethodPost, accounts, "fixture-one", accountBody, http.StatusCreated, key))
	replayed := decodeLedgerResponse[httpAccount](t, send(http.MethodPost, accounts, "fixture-one", accountBody, http.StatusOK, strings.ToUpper(key)))
	otherCreation := decodeLedgerResponse[httpAccount](t, send(http.MethodPost, accounts, "fixture-two", accountBody, http.StatusCreated, key))
	if created.ID == "" || created != replayed || created.ID == otherCreation.ID {
		t.Fatalf("unexpected create/replay/cross-owner responses: %v / %v / %v", created, replayed, otherCreation)
	}
	accountBody["name"] = "Changed request"
	checkError(send(http.MethodPost, accounts, "fixture-one", accountBody, http.StatusConflict, key), "account_creation_conflict")

	// Entries remain numeric and individually valid; even the unsafe-for-JS
	// odd totals must be returned exactly as signed decimal strings.
	positive := account("fixture-two", "Large positive", ledger.MaxMinorAmount)
	negative := account("fixture-two", "Large negative", -ledger.MaxMinorAmount)
	for _, row := range []map[string]any{
		entry("income", positive.ID, "2026-12-09", ledger.MaxMinorAmount),
		entry("income", positive.ID, "2026-12-09", 2),
		entry("expense", negative.ID, "2026-12-09", ledger.MaxMinorAmount),
		entry("expense", negative.ID, "2026-12-09", 4),
	} {
		send(http.MethodPost, entries, "fixture-two", row, http.StatusCreated)
	}
	balance("fixture-two", positive.ID, "18014398509481984")
	balance("fixture-two", negative.ID, "-18014398509481986")
	report("fixture-two", "2026-12", httpReport{
		Month: "2026-12", Currency: "INR", IncomeMinor: "9007199254740993",
		ExpenseMinor: "9007199254740995", NetMinor: "-2",
	})

	transfer["destinationAccountId"] = nil
	checkError(send(http.MethodPost, entries, "fixture-one", transfer, http.StatusBadRequest), "invalid_request")
	checkError(send(http.MethodGet, entries, "", nil, http.StatusUnauthorized), "unauthenticated")
	checkError(send(http.MethodGet, "/api/v1/reports/monthly?month=2026-12", "bad", nil, http.StatusUnauthorized), "unauthenticated")
	checkError(send(http.MethodGet, entries, "fixture-without-onboarding", nil, http.StatusForbidden), "onboarding_required")
}

func decodeLedgerResponse[T any](t *testing.T, body []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("decode response %q: %v", body, err)
	}
	return value
}

func TestLedgerRoutesFailClosedWithoutOwnerResolver(t *testing.T) {
	mux := http.NewServeMux()
	RegisterLedger(mux, nil, nil, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/accounts"},
		{http.MethodGet, "/api/v1/accounts/account-id"},
		{http.MethodPost, "/api/v1/transactions"},
		{http.MethodGet, "/api/v1/transactions"},
		{http.MethodGet, "/api/v1/reports/monthly"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r := httptest.NewRequest(route.method, route.path, nil)
			r.Header.Set("Authorization", "Bearer unverified-test-token")
			r.Header.Set("X-Owner-ID", "unverified-owner")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("route returned %d, %s; want an uncached 401", w.Code, w.Body)
			}
		})
	}
}
