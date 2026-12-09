package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/jackc/pgx/v5/pgconn"
)

type accountReaderStub struct {
	LedgerUseCases
	read func(context.Context) error
}

func (s accountReaderStub) Account(ctx context.Context, _, _ string) (ledger.Account, error) {
	return ledger.Account{}, s.read(ctx)
}

func TestLedgerDeadlineCoversOwnerLookupAndStorage(t *testing.T) {
	waitForDeadline := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	for _, step := range []string{"owner lookup", "storage"} {
		t.Run(step, func(t *testing.T) {
			var logs bytes.Buffer
			mux := http.NewServeMux()
			registerLedger(mux, ledgerHandler{
				timeout:  10 * time.Millisecond,
				logger:   slog.New(slog.NewTextHandler(&logs, nil)),
				useCases: accountReaderStub{read: waitForDeadline},
				resolve: func(r *http.Request) (string, error) {
					if step == "owner lookup" {
						return "", waitForDeadline(r.Context())
					}
					return "fixture", nil
				},
			})
			// The outer timeout makes an omitted ledger deadline fail quickly
			// without leaving the test stuck in the stub.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/accounts/synthetic", nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if ctx.Err() != nil || w.Code != http.StatusServiceUnavailable ||
				!strings.Contains(w.Body.String(), `"code":"service_unavailable"`) ||
				!strings.Contains(logs.String(), "error_kind=timeout") {
				t.Fatalf("deadline response=%d %s logs=%s outer error=%v", w.Code, w.Body, logs.String(), ctx.Err())
			}
		})
	}
}

func TestLedgerFailureLogsCorrelationWithoutLedgerData(t *testing.T) {
	var logs bytes.Buffer
	mux := http.NewServeMux()
	registerLedger(mux, ledgerHandler{
		timeout: time.Second,
		logger:  slog.New(slog.NewTextHandler(&logs, nil)),
		resolve: func(*http.Request) (string, error) { return "private-owner-id", nil },
		useCases: accountReaderStub{read: func(context.Context) error {
			return fmt.Errorf("read failed: %w", &pgconn.PgError{
				Code: "08006", Message: "private database detail", Detail: "secret record",
			})
		}},
	})
	r := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/private-account-id?private-query", nil)
	r.Header.Set("X-Request-ID", "client-chosen-id")
	r.Header.Set("Authorization", "Bearer private-token")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	id := w.Header().Get("X-Request-ID")
	if w.Code != http.StatusInternalServerError || id == "" || !strings.Contains(logs.String(), "request_id="+id) ||
		!strings.Contains(logs.String(), "GET /api/v1/accounts/{id}") || !strings.Contains(logs.String(), "sqlstate=08006") {
		t.Fatalf("response=%d %s request id=%q logs=%s", w.Code, w.Body, id, logs.String())
	}
	for _, private := range []string{"private-", "secret record", "client-chosen-id"} {
		if strings.Contains(logs.String(), private) || strings.Contains(w.Body.String(), private) {
			t.Fatalf("response or logs contain %q", private)
		}
	}
}
