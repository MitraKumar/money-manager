// Package testdb supplies explicitly local, synthetic integration fixtures.
// It must only be imported from tests.
package testdb

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MONEY_MANAGER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONEY_MANAGER_TEST_DATABASE_URL for the disposable Postgres test")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		t.Fatal("test database URL is invalid")
	}
	password, hasPassword := u.User.Password()
	if (u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		(u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") ||
		u.User.Username() != "money_manager" || !hasPassword || password != "money_manager_local" ||
		u.Path != "/money_manager" || u.RawQuery != "sslmode=disable" {
		t.Fatal("use only the documented disposable loopback Postgres credentials")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("configure disposable database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	return pool
}

func Owner(ctx context.Context, t testing.TB, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO users
		(id, identity_issuer, identity_subject, currency_code, timezone)
		VALUES (gen_random_uuid(), 'ledger-test', gen_random_uuid()::text, 'INR', 'Asia/Kolkata')
		RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatalf("seed disposable owner after applying Goose migrations: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, stmt := range []string{
			"DELETE FROM transactions WHERE user_id=$1::text::uuid",
			"DELETE FROM categories WHERE user_id=$1::text::uuid",
			"DELETE FROM accounts WHERE user_id=$1::text::uuid",
			"DELETE FROM users WHERE id=$1::text::uuid",
		} {
			if _, err := pool.Exec(ctx, stmt, id); err != nil {
				t.Errorf("remove synthetic ledger rows: %v", err)
			}
		}
	})
	return id
}
