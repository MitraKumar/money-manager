// Package mcp hosts Money Manager's agent-facing adapters.
package mcp

import (
	"context"
	"errors"
	"net/http"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	sampleMonth   = "2026-12"
	sampleTool    = "get_sample_spending_summary"
	maxSampleBody = 64 << 10
)

type sampleSummaryInput struct {
	Month string `json:"month" jsonschema:"Calendar month in YYYY-MM format. The sample month is 2026-12."`
}

type sampleSummary struct {
	SampleData   bool   `json:"sampleData" jsonschema:"Always true. Values are synthetic, not a user ledger."`
	Month        string `json:"month"`
	Currency     string `json:"currency"`
	IncomeMinor  int64  `json:"incomeMinor"`
	ExpenseMinor int64  `json:"expenseMinor"`
	NetMinor     int64  `json:"netMinor"`
}

// RegisterSample adds an opt-in transport proof. It has no database, account,
// credential, or write dependencies. Use it only with public synthetic fixtures.
func RegisterSample(mux *http.ServeMux, enabled bool) {
	if !enabled {
		return
	}

	server := sdk.NewServer(&sdk.Implementation{
		Name: "money-manager-sample", Version: "0.1.0",
	}, &sdk.ServerOptions{
		Instructions: "This transport demo only serves synthetic Money Manager data. Do not use it to answer questions about any person's finances.",
	})
	sdk.AddTool(server, &sdk.Tool{
		Name:        sampleTool,
		Description: "Read a monthly spending summary from the synthetic Money Manager ledger. Never accesses any user's account.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}, readSampleSummary)

	// Stateless request/response transport needs no sticky sessions on Cloud Run.
	transport := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return server
	}, &sdk.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxSampleBody,
	})
	mux.Handle("/mcp", http.NewCrossOriginProtection().Handler(transport))
}

func readSampleSummary(_ context.Context, _ *sdk.CallToolRequest, input sampleSummaryInput) (*sdk.CallToolResult, sampleSummary, error) {
	month, err := time.Parse("2006-01", input.Month)
	if err != nil || month.Format("2006-01") != input.Month {
		return nil, sampleSummary{}, errors.New("month must use YYYY-MM, for example 2026-12")
	}
	if input.Month != sampleMonth {
		return nil, sampleSummary{}, errors.New("sample data is only available for 2026-12")
	}
	const income, expense = 50_000, 10_000
	return nil, sampleSummary{
		SampleData: true, Month: sampleMonth, Currency: "INR",
		IncomeMinor: income, ExpenseMinor: expense, NetMinor: income - expense,
	}, nil
}
