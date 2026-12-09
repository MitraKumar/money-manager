package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
)

type profileResponse struct {
	OnboardingComplete bool   `json:"onboardingComplete"`
	ID                 string `json:"id,omitempty"`
	Currency           string `json:"currency,omitempty"`
	Timezone           string `json:"timezone,omitempty"`
}

// ClerkLedgerOwner resolves a verified Clerk session to its internal owner ID.
func ClerkLedgerOwner(verifier *ClerkSessionVerifier, profiles *ledger.Profiles) ResolveLedgerOwner {
	return func(r *http.Request) (string, error) {
		identity, err := verifier.VerifyRequest(r)
		if err != nil {
			return "", err
		}
		profile, err := profiles.Get(r.Context(), identity.Issuer, identity.Subject)
		if errors.Is(err, ledger.ErrNotFound) {
			return "", ErrLedgerOnboardingRequired
		}
		return profile.ID, err
	}
}

func RegisterProfiles(mux *http.ServeMux, verifier *ClerkSessionVerifier, profiles *ledger.Profiles) {
	mux.HandleFunc("GET /api/v1/me", profileHandler(verifier, profiles, false))
	mux.HandleFunc("PUT /api/v1/onboarding", profileHandler(verifier, profiles, true))
}

func profileHandler(verifier *ClerkSessionVerifier, profiles *ledger.Profiles, complete bool) http.HandlerFunc {
	h := ledgerHandler{logger: slog.Default()}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Request-ID", rand.Text())
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		r = r.WithContext(ctx)

		identity, err := verifier.VerifyRequest(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			h.ledgerError(w, r, err)
			return
		}

		var profile ledger.Profile
		if complete {
			var input struct {
				Currency string `json:"currency"`
				Timezone string `json:"timezone"`
			}
			if !h.readLedgerJSON(w, r, &input) {
				return
			}
			profile, err = profiles.Complete(ctx, identity.Issuer, identity.Subject, ledger.Preferences(input))
		} else {
			profile, err = profiles.Get(ctx, identity.Issuer, identity.Subject)
			if errors.Is(err, ledger.ErrNotFound) {
				ledgerJSON(w, http.StatusOK, profileResponse{})
				return
			}
		}
		if err != nil {
			h.ledgerError(w, r, err)
			return
		}
		ledgerJSON(w, http.StatusOK, profileResponse{
			OnboardingComplete: true, ID: profile.ID, Currency: profile.Currency, Timezone: profile.Timezone,
		})
	}
}
