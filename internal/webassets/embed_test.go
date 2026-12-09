package webassets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MitraKumar/money-manager/internal/httpapi"
)

func TestFrontendRoutes(t *testing.T) {
	mux := http.NewServeMux()
	httpapi.Register(mux, nil)
	if err := Register(mux); err != nil {
		t.Fatal(err)
	}

	root := httptest.NewRecorder()
	mux.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusOK || !strings.Contains(root.Body.String(), `id="root"`) {
		t.Fatalf("React entry point returned %d and %q", root.Code, root.Body.String())
	}

	for _, route := range []string{
		"/overview", "/overview/", "/transactions?accountId=a", "/transactions/new",
		"/transactions/example-id", "/accounts", "/accounts/example-id/", "/settings", "/sign-in", "/sign-up", "/onboarding",
	} {
		t.Run(route, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil))
			if response.Code != http.StatusOK || response.Body.String() != root.Body.String() {
				t.Fatalf("%s should return the React entry point, got status %d", route, response.Code)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-cache" {
				t.Fatalf("%s cache control = %q, want no-cache", route, got)
			}
		})
	}

	for _, route := range []string{"/assets/missing.js", "/api/v1/unknown", "/v1/health", "/not-a-page"} {
		t.Run(route, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil))
			if response.Code != http.StatusNotFound || response.Body.String() == root.Body.String() {
				t.Fatalf("%s should remain a real 404, got status %d", route, response.Code)
			}
		})
	}

	health := httptest.NewRecorder()
	mux.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("API health route shadowed: %d with %q", health.Code, health.Body.String())
	}
}
