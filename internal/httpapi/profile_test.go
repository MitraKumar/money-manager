package httpapi

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MitraKumar/money-manager/internal/ledger"
	"github.com/MitraKumar/money-manager/internal/postgres"
	"github.com/MitraKumar/money-manager/internal/testdb"
)

type profileFixtures map[ClerkIdentity]ledger.Profile

func (s profileFixtures) Profile(_ context.Context, issuer, subject string) (ledger.Profile, error) {
	profile, ok := s[ClerkIdentity{issuer, subject}]
	if !ok {
		return ledger.Profile{}, ledger.ErrNotFound
	}
	return profile, nil
}

func (s profileFixtures) CreateProfile(_ context.Context, issuer, subject string, preferences ledger.Preferences) (ledger.Profile, error) {
	identity := ClerkIdentity{issuer, subject}
	if profile, ok := s[identity]; ok {
		return profile, nil
	}
	profile := ledger.Profile{ID: subject, Preferences: preferences}
	s[identity] = profile
	return profile, nil
}

func TestProfileRoutes(t *testing.T) {
	store := make(profileFixtures)
	testProfileRoutes(t, store, fixtureSubject)
	if len(store) != 1 {
		t.Fatalf("expected one stored profile, got %d", len(store))
	}
}

func TestProfileHTTPAgainstPostgres(t *testing.T) {
	pool := testdb.Open(t)
	subject := rand.Text()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DELETE FROM users WHERE identity_issuer = $1 AND identity_subject = $2", clerkFixtureIssuer, subject); err != nil {
			t.Errorf("remove synthetic profile: %v", err)
		}
	})
	testProfileRoutes(t, postgres.NewLedgerStore(pool), subject)
}

func testProfileRoutes(t *testing.T, store ledger.ProfileStore, subject string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewClerkSessionVerifier(clerkFixtureConfig(t, key.Public()))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	profiles := ledger.NewProfiles(store)
	RegisterProfiles(mux, verifier, profiles)
	RegisterLedger(mux, nil, nil, ClerkLedgerOwner(verifier, profiles))

	claims := clerkFixtureClaims()
	claims["sub"] = subject
	owner := signClerkFixture(t, key, claims)
	claims["sub"] = "other_owner"
	other := signClerkFixture(t, key, claims)
	claims["exp"] = time.Now().Add(-time.Minute).Unix()
	expired := signClerkFixture(t, key, claims)
	ownerProfile := profileResponse{OnboardingComplete: true, Currency: "INR", Timezone: "Asia/Kolkata"}
	const preferences = `{"currency":"INR","timezone":"Asia/Kolkata"}`

	for _, tc := range []struct {
		name, method, path, token, body string
		status                          int
		profile                         profileResponse
	}{
		{"missing token", "GET", "/me", "", "", 401, profileResponse{}},
		{"ledger missing token", "GET", "/accounts/example", "", "", 401, profileResponse{}},
		{"ledger expired token", "GET", "/accounts/example", expired, "", 401, profileResponse{}},
		{"expired token", "PUT", "/onboarding", expired, preferences, 401, profileResponse{}},
		{"new owner", "GET", "/me", owner, "", 200, profileResponse{}},
		{"ledger requires onboarding", "GET", "/accounts/example", owner, "", 403, profileResponse{}},
		{"forged owner field", "PUT", "/onboarding", owner, `{"currency":"INR","timezone":"UTC","user_id":"other_owner"}`, 400, profileResponse{}},
		{"invalid time zone", "PUT", "/onboarding", owner, `{"currency":"INR","timezone":"Local"}`, 400, profileResponse{}},
		{"invalid currency", "PUT", "/onboarding", owner, `{"currency":"inr","timezone":"UTC"}`, 400, profileResponse{}},
		{"unsupported currency", "PUT", "/onboarding", owner, `{"currency":"ZZZ","timezone":"UTC"}`, 400, profileResponse{}},
		{"no currency", "PUT", "/onboarding", owner, `{"currency":"XXX","timezone":"UTC"}`, 400, profileResponse{}},
		{"complete", "PUT", "/onboarding", owner, preferences, 200, ownerProfile},
		{"retry", "PUT", "/onboarding", owner, preferences, 200, ownerProfile},
		{"changed preference", "PUT", "/onboarding", owner, `{"currency":"USD","timezone":"UTC"}`, 409, profileResponse{}},
		{"read persisted profile", "GET", "/me", owner, "", 200, ownerProfile},
		{"other owner cannot select first owner", "GET", "/me?user_id=" + subject, other, "", 200, profileResponse{}},
		{"other owner cannot enter ledger", "GET", "/accounts/" + subject, other, "", 403, profileResponse{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/v1"+tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, headers = %v, body = %s", rec.Code, rec.Header(), rec.Body.String())
			}
			if tc.status == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("missing Bearer authentication challenge")
			}
			if tc.status == http.StatusOK {
				var got profileResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				want := tc.profile
				if want.OnboardingComplete {
					if got.ID == "" {
						t.Fatal("completed profile has no internal ID")
					}
					if ownerProfile.ID == "" {
						ownerProfile.ID = got.ID
					}
					want.ID = ownerProfile.ID
				}
				if got != want {
					t.Fatalf("profile = %+v, want %+v", got, want)
				}
			}
		})
	}
	if t.Failed() {
		return
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/example", nil)
	req.Header.Set("Authorization", "Bearer "+owner)
	if id, err := ClerkLedgerOwner(verifier, profiles)(req); err != nil || id != ownerProfile.ID {
		t.Fatalf("resolved owner = %q, %v; want %q", id, err, ownerProfile.ID)
	}
}
