package postgres

import (
	"context"
	"errors"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/jackc/pgx/v5"
)

var _ ledger.ProfileStore = (*LedgerStore)(nil)

func (s *LedgerStore) Profile(ctx context.Context, issuer, subject string) (ledger.Profile, error) {
	return scanProfile(s.pool.QueryRow(ctx, `
		SELECT id::text, currency_code, timezone FROM users
		WHERE identity_issuer = $1 AND identity_subject = $2`, issuer, subject))
}

func (s *LedgerStore) CreateProfile(ctx context.Context, issuer, subject string, preferences ledger.Preferences) (ledger.Profile, error) {
	profile, err := scanProfile(s.pool.QueryRow(ctx, `
		INSERT INTO users (id, identity_issuer, identity_subject, currency_code, timezone)
		VALUES (gen_random_uuid(), $1, $2, $3, $4)
		ON CONFLICT (identity_issuer, identity_subject) DO NOTHING
		RETURNING id::text, currency_code, timezone`, issuer, subject, preferences.Currency, preferences.Timezone))
	if errors.Is(err, ledger.ErrNotFound) {
		// A fresh statement can see a competing insert after it commits.
		return s.Profile(ctx, issuer, subject)
	}
	return profile, err
}

func scanProfile(row pgx.Row) (ledger.Profile, error) {
	var profile ledger.Profile
	err := row.Scan(&profile.ID, &profile.Currency, &profile.Timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Profile{}, ledger.ErrNotFound
	}
	return profile, err
}
