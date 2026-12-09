package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	tests := []struct {
		name     string
		ping     func(context.Context) error
		code     int
		status   string
		database string
	}{
		{"fixture mode", nil, http.StatusOK, "ok", "not_configured"},
		{"database reachable", func(context.Context) error { return nil }, http.StatusOK, "ok", "ok"},
		{"database unreachable", func(context.Context) error { return errors.New("private driver details") }, http.StatusServiceUnavailable, "unavailable", "unavailable"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var ping func(context.Context) error
			called := false
			if test.ping != nil {
				ping = func(ctx context.Context) error {
					called = true
					if _, ok := ctx.Deadline(); !ok {
						t.Error("database check has no deadline")
					}
					return test.ping(ctx)
				}
			}
			mux := http.NewServeMux()
			Register(mux, ping)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

			var body struct{ Status, Database string }
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.code || body.Status != test.status || body.Database != test.database {
				t.Fatalf("health returned status %d and body %s", response.Code, response.Body)
			}
			if called != (test.ping != nil) {
				t.Fatal("unexpected database check invocation")
			}
			if strings.Contains(response.Body.String(), "private driver details") || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("health response exposed driver details or may be cached")
			}
		})
	}
}
