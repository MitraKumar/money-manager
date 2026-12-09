package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/MitraKumar/money-manager/internal/httpapi"
	"github.com/MitraKumar/money-manager/internal/mcp"
	"github.com/MitraKumar/money-manager/internal/webassets"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var pingDatabase func(context.Context) error
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		pool, err := pgxpool.New(context.Background(), databaseURL)
		if err != nil {
			return errors.New("invalid DATABASE_URL configuration")
		}
		defer pool.Close()
		pingDatabase = pool.Ping
	}

	mux := http.NewServeMux()
	httpapi.Register(mux, pingDatabase)
	mcp.RegisterSample(mux, os.Getenv("MONEY_MANAGER_MCP_SAMPLE") == "true")
	if err := webassets.Register(mux); err != nil {
		return err
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Listening on port %s", port)
	return server.ListenAndServe()
}
