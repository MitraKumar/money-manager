package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func sampleMux(enabled bool) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterSample(mux, enabled)
	return mux
}

func TestSampleRouteDisabledByDefault(t *testing.T) {
	recorder := httptest.NewRecorder()
	sampleMux(false).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("disabled endpoint returned %d, want 404", recorder.Code)
	}
}

func TestSampleStreamableHTTP(t *testing.T) {
	testServer := httptest.NewServer(sampleMux(true))
	t.Cleanup(testServer.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client := sdk.NewClient(&sdk.Implementation{Name: "money-manager-test", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: testServer.URL + "/mcp", DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if version := session.InitializeResult().ProtocolVersion; version != "2026-07-28" {
		t.Fatalf("negotiated protocol %q, want 2026-07-28", version)
	}
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != sampleTool ||
		tools.Tools[0].InputSchema == nil || tools.Tools[0].OutputSchema == nil ||
		tools.Tools[0].Annotations == nil || !tools.Tools[0].Annotations.ReadOnlyHint {
		t.Fatalf("unexpected tools: %+v", tools.Tools)
	}

	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: sampleTool, Arguments: sampleSummaryInput{Month: sampleMonth}})
	if err != nil || result == nil || result.IsError {
		t.Fatalf("sample call returned %+v, %v", result, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var summary sampleSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	expected := sampleSummary{SampleData: true, Month: sampleMonth, Currency: "INR", IncomeMinor: 50_000, ExpenseMinor: 10_000, NetMinor: 40_000}
	if summary != expected {
		t.Fatalf("expected %+v, got %+v", expected, summary)
	}

	for _, scenario := range []struct {
		month, message string
	}{
		{"2026-13", "month must use YYYY-MM"},
		{"2026-11", "sample data is only available for 2026-12"},
	} {
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: sampleTool, Arguments: sampleSummaryInput{Month: scenario.month}})
		if err != nil || result == nil || !result.IsError {
			t.Fatalf("invalid month %q returned %+v, %v", scenario.month, result, err)
		}
		if len(result.Content) != 1 {
			t.Fatalf("invalid month %q returned unexpected content %+v", scenario.month, result.Content)
		}
		message, ok := result.Content[0].(*sdk.TextContent)
		if !ok || !strings.Contains(message.Text, scenario.message) {
			t.Fatalf("invalid month %q returned unclear error %+v", scenario.month, result.Content[0])
		}
	}
}

func TestSampleLegacyInitialize(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy-smoke","version":"1"}}}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	recorder := httptest.NewRecorder()
	sampleMux(true).ServeHTTP(recorder, request)
	var response struct {
		Result sdk.InitializeResult `json:"result"`
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &response) != nil || response.Result.ProtocolVersion != "2025-11-25" {
		t.Fatalf("legacy initialization returned %d %s", recorder.Code, recorder.Body.String())
	}
	if id := recorder.Header().Get("Mcp-Session-Id"); id != "" {
		t.Fatal("fixture transport should not issue session IDs")
	}
}

func TestSampleHTTPGuardrails(t *testing.T) {
	for _, scenario := range []struct {
		name, origin, body string
		want               int
	}{
		{"cross origin", "https://unrelated.example", "{}", http.StatusForbidden},
		{"body too large", "", strings.Repeat(" ", maxSampleBody+1), http.StatusRequestEntityTooLarge},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", strings.NewReader(scenario.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/json, text/event-stream")
			if scenario.origin != "" {
				request.Header.Set("Origin", scenario.origin)
			}
			recorder := httptest.NewRecorder()
			sampleMux(true).ServeHTTP(recorder, request)
			if recorder.Code != scenario.want {
				t.Fatalf("got %d, want %d: %s", recorder.Code, scenario.want, recorder.Body.String())
			}
		})
	}
}
