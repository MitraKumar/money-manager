package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/MitraKumar/money-manager/internal/httpapi"
	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/mcp"
	"github.com/MitraKumar/money-manager/internal/postgres"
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

	var pool *pgxpool.Pool
	var pingDatabase func(context.Context) error
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		var err error
		pool, err = pgxpool.New(context.Background(), databaseURL)
		if err != nil {
			return errors.New("invalid DATABASE_URL configuration")
		}
		defer pool.Close()
		pingDatabase = pool.Ping
	}

	mux := http.NewServeMux()
	httpapi.Register(mux, pingDatabase)

	issuer := os.Getenv("CLERK_ISSUER")
	origins := os.Getenv("CLERK_ALLOWED_ORIGINS")
	publicKey := os.Getenv("CLERK_PUBLIC_KEY_PEM")
	if issuer != "" || origins != "" || publicKey != "" {
		verifier, err := httpapi.NewClerkSessionVerifier(httpapi.ClerkSessionConfig{
			Issuer: issuer, AllowedOrigins: strings.Fields(origins), PublicKeyPEM: publicKey,
		})
		if err != nil {
			return err
		}
		if pool == nil {
			return errors.New("DATABASE_URL is required for Clerk onboarding")
		}
		store := postgres.NewLedgerStore(pool)
		profiles := ledger.NewProfiles(store)
		httpapi.RegisterCatalog(mux, ledger.NewCatalog(store), httpapi.ClerkLedgerOwner(verifier, profiles))
		httpapi.RegisterProfiles(mux, verifier, profiles)
		httpapi.RegisterLedger(mux, ledger.NewService(store, nil), store, httpapi.ClerkLedgerOwner(verifier, profiles))
	}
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
