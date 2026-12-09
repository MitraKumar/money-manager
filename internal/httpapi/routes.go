package httpapi

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

func Register(mux *http.ServeMux, pingDatabase func(context.Context) error) {
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		database := "not_configured"
		code := http.StatusOK

		if pingDatabase != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			database = "ok"
			if err := pingDatabase(ctx); err != nil {
				status = "unavailable"
				database = "unavailable"
				code = http.StatusServiceUnavailable
			}
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		if err := json.NewEncoder(w).Encode(map[string]string{"status": status, "database": database}); err != nil {
			log.Printf("write health response: %v", err)
		}
	})
}
