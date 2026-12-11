package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/httpapi"
	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

type catalogFixtureRecord struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	ParentID *string `json:"parentId"`
	Archived bool    `json:"archived"`
}

func TestCatalogHTTPAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	first, second := testdb.Owner(ctx, t, pool), testdb.Owner(ctx, t, pool)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DELETE FROM tags WHERE user_id IN ($1::text::uuid, $2::text::uuid)", first, second); err != nil {
			t.Errorf("remove synthetic tags: %v", err)
		}
	})
	mux := http.NewServeMux()
	resolve := func(r *http.Request) (string, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer first":
			return first, nil
		case "Bearer second":
			return second, nil
		case "Bearer not-onboarded":
			return "", httpapi.ErrLedgerOnboardingRequired
		default:
			return "", httpapi.ErrUnauthenticated
		}
	}
	store := postgres.NewLedgerStore(pool)
	httpapi.RegisterCatalog(mux, ledger.NewCatalog(store), resolve)
	httpapi.RegisterLedger(mux, ledger.NewService(store, nil), store, resolve)
	server := httptest.NewServer(mux)
	defer server.Close()

	call := func(method, path, identity, body string, want int, key ...string) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if identity != "" {
			req.Header.Set("Authorization", "Bearer "+identity)
		}
		if len(key) > 0 {
			req.Header.Set("Idempotency-Key", key[0])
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
		if res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s returned %d (%s), want %d and no-store", method, path, res.StatusCode, data, want)
		}
		return data
	}

	categoryPath, tagPath := "/api/v1/categories", "/api/v1/tags"
	create := func(path, who, body string) catalogFixtureRecord {
		t.Helper()
		got := decodeCatalogResponse[catalogFixtureRecord](t, call("POST", path, who, body, http.StatusCreated))
		if got.ID == "" || got.Archived {
			t.Fatalf("new catalog record: %+v", got)
		}
		return got
	}
	edit := func(path, id, body string) catalogFixtureRecord {
		t.Helper()
		return decodeCatalogResponse[catalogFixtureRecord](t, call("PATCH", path+"/"+id, "first", body, http.StatusOK))
	}
	list := func(path, who string, want int) []catalogFixtureRecord {
		t.Helper()
		out := decodeCatalogResponse[struct {
			Items []catalogFixtureRecord `json:"items"`
		}](t, call("GET", path, who, "", http.StatusOK)).Items
		if out == nil || len(out) != want {
			t.Fatalf("list %s for %s: %+v, want a populated array of length %d", path, who, out, want)
		}
		return out
	}
	children := func(id string) string { return `{"name":" Groceries ","kind":"expense","parentId":"` + id + `"}` }

	call("GET", categoryPath, "", "", http.StatusUnauthorized)
	call("POST", tagPath, "not-onboarded", `{"name":"Work"}`, http.StatusForbidden)
	call("GET", categoryPath+"?unknown=true", "first", "", http.StatusBadRequest)
	call("GET", tagPath+"?includeArchived=1", "first", "", http.StatusBadRequest)
	call("GET", categoryPath+"?kind=transfer", "first", "", http.StatusBadRequest)
	call("POST", categoryPath, "first", `{"name":"A","kind":"transfer"}`, http.StatusBadRequest)
	call("POST", categoryPath, "first", `{"name":"   ","kind":"expense"}`, http.StatusBadRequest)
	call("POST", tagPath, "first", `{"name":"Valid","userId":"untrusted"}`, http.StatusBadRequest)

	food := create(categoryPath, "first", `{"name":"Food","kind":"expense"}`)
	pay := create(categoryPath, "first", `{"name":"Pay","kind":"income"}`)
	travel := create(categoryPath, "first", `{"name":"Travel","kind":"expense","parentId":null}`)
	other := create(categoryPath, "second", `{"name":"Other owner","kind":"expense"}`)
	if food.ParentID != nil || food.Kind != "expense" || travel.ParentID != nil {
		t.Fatalf("unexpected root category data: food=%+v travel=%+v", food, travel)
	}
	call("POST", categoryPath, "first", children(pay.ID), http.StatusNotFound)
	call("POST", categoryPath, "first", children(other.ID), http.StatusNotFound)
	baby := create(categoryPath, "first", children(food.ID))
	if baby.ParentID == nil || *baby.ParentID != food.ID || baby.Name != "Groceries" {
		t.Fatalf("incorrect child category: %+v", baby)
	}

	// A root with children cannot be nested or archived with active children.
	call("POST", categoryPath, "first", children(baby.ID), http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+food.ID, "first", `{"archived":true}`, http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+food.ID, "first", `{"parentId":"`+travel.ID+`"}`, http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{"parentId":"`+baby.ID+`"}`, http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{"parentId":"`+other.ID+`"}`, http.StatusNotFound)
	call("PATCH", categoryPath+"/"+baby.ID, "second", `{"name":"Not mine"}`, http.StatusNotFound)
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{"kind":"income"}`, http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{"archived":null}`, http.StatusBadRequest)
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{}`, http.StatusBadRequest)
	list(categoryPath, "first", 4)
	list(categoryPath+"?kind=income", "first", 1)
	if got := list(categoryPath, "second", 1)[0]; got.ID != other.ID {
		t.Fatalf("second owner listed another ledger's category: %+v", got)
	}

	// Old entries retain their category ID and existing retries remain valid
	// after a category is moved and retired. New assignments must be active.
	account := decodeCatalogResponse[catalogFixtureRecord](t, call("POST", "/api/v1/accounts", "first",
		`{"name":"Cash","kind":"cash","openingBalanceMinor":0,"openingDate":"2026-12-01"}`,
		http.StatusCreated, "11111111-1111-4111-8111-121111111111"))
	var entryID, anotherID string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text, gen_random_uuid()::text").Scan(&entryID, &anotherID); err != nil {
		t.Fatal(err)
	}
	entry := func(id, cat string) string {
		return `{"id":"` + id + `","kind":"expense","accountId":"` + account.ID + `","categoryId":"` + cat +
			`","amountMinor":1000,"occurredOn":"2026-12-04","description":"Lunch"}`
	}
	const tx = "/api/v1/transactions"
	call("POST", tx, "first", entry(entryID, pay.ID), http.StatusNotFound)
	call("POST", tx, "first", entry(entryID, other.ID), http.StatusNotFound)
	call("POST", tx, "first", entry(entryID, baby.ID), http.StatusCreated)
	got := edit(categoryPath, baby.ID, `{"name":"Groceries and staples","parentId":"`+travel.ID+`"}`)
	if got.ParentID == nil || *got.ParentID != travel.ID || got.Name != "Groceries and staples" {
		t.Fatalf("reparented category: %+v", got)
	}
	if !edit(categoryPath, baby.ID, `{"archived":true}`).Archived || !edit(categoryPath, travel.ID, `{"archived":true}`).Archived {
		t.Fatal("category was not archived")
	}
	call("PATCH", categoryPath+"/"+baby.ID, "first", `{"archived":false}`, http.StatusBadRequest)
	list(categoryPath, "first", 2)
	list(categoryPath+"?kind=expense&includeArchived=true", "first", 3)
	call("POST", tx, "first", entry(anotherID, baby.ID), http.StatusNotFound)
	call("POST", tx, "first", entry(entryID, baby.ID), http.StatusOK)

	history := decodeCatalogResponse[struct {
		Items []struct {
			ID         string `json:"id"`
			CategoryID string `json:"categoryId"`
		} `json:"items"`
	}](t, call("GET", tx, "first", "", http.StatusOK))
	if len(history.Items) != 1 || history.Items[0].ID != entryID || history.Items[0].CategoryID != baby.ID {
		t.Fatalf("archiving changed transaction history: %+v", history.Items)
	}
	got = edit(categoryPath, baby.ID, `{"archived":false,"parentId":null}`)
	if got.Archived || got.ParentID != nil {
		t.Fatalf("restored root category: %+v", got)
	}

	tag := create(tagPath, "first", `{"name":"Weekend"}`)
	create(tagPath, "second", `{"name":"Weekend"}`)
	call("PATCH", tagPath+"/"+tag.ID, "second", `{"archived":true}`, http.StatusNotFound)
	call("PATCH", tagPath+"/"+tag.ID, "first", `{"name":null}`, http.StatusBadRequest)
	tag = edit(tagPath, tag.ID, `{"name":"Outings","archived":true}`)
	if !tag.Archived || tag.Name != "Outings" {
		t.Fatalf("incorrect archived tag: %+v", tag)
	}
	list(tagPath, "first", 0)
	list(tagPath+"?includeArchived=true", "first", 1)
	list(tagPath, "second", 1)
	if edit(tagPath, tag.ID, `{"archived":false}`).Archived {
		t.Fatal("tag was not restored")
	}
}

func decodeCatalogResponse[T any](t *testing.T, body []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("decode catalog response %q: %v", body, err)
	}
	return value
}
