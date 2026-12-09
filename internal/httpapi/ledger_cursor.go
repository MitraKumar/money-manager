package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

func ledgerQuery(r *http.Request, allowed ...string) (url.Values, error) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, &ledger.ValidationError{Field: "query", Message: "invalid query parameters"}
	}
	for key, items := range values {
		if !slices.Contains(allowed, key) {
			return nil, &ledger.ValidationError{Field: "query", Message: "contains an unsupported parameter"}
		}
		if len(items) != 1 || items[0] == "" {
			return nil, &ledger.ValidationError{Field: key, Message: "must be supplied once and not empty"}
		}
	}
	return values, nil
}

type listCursor struct {
	Version int    `json:"v"`
	Filter  string `json:"f"`
	Date    string `json:"d"`
	ID      string `json:"i"`
}

func cursorFilter(owner string, query ledger.ListQuery) string {
	// Cursor contents are navigation only. Authenticated ownership is checked
	// separately by the service and store on every page.
	params, _ := json.Marshal([]string{strings.ToLower(owner), strings.ToLower(query.AccountID), query.From, query.To})
	sum := sha256.Sum256(params)
	return hex.EncodeToString(sum[:])
}

func makeListCursor(owner string, query ledger.ListQuery, point ledger.Position) string {
	data, _ := json.Marshal(listCursor{Version: 1, Filter: cursorFilter(owner, query), Date: point.OccurredOn, ID: point.ID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func readListCursor(owner string, query ledger.ListQuery, value string) (*ledger.Position, error) {
	invalid := &ledger.ValidationError{Field: "cursor", Message: "invalid cursor for these filters"}
	if len(value) > 512 {
		return nil, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, invalid
	}
	var cursor listCursor
	if err := json.Unmarshal(data, &cursor); err != nil || cursor.Version != 1 ||
		cursor.Filter != cursorFilter(owner, query) || cursor.Date == "" || cursor.ID == "" {
		return nil, invalid
	}
	return &ledger.Position{OccurredOn: cursor.Date, ID: cursor.ID}, nil
}
