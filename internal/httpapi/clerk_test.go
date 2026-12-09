package httpapi

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	clerkFixtureIssuer = "https://money-manager.clerk.accounts.dev"
	ledgerBrowser      = "https://money.example.test"
	otherBrowser       = "http://localhost:5173"
	fixtureSubject     = "user_example_owner"
)

func TestClerkSessionVerifierUsesVerifiedIdentity(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		key    crypto.Signer
		origin string
		status string
	}{
		{"RSA and a matching origin", rsaKey, ledgerBrowser, "active"},
		{"ES256 and no request origin or status", ecKey, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := clerkFixtureConfig(t, tc.key.Public())
			v, err := NewClerkSessionVerifier(config)
			if err != nil {
				t.Fatal(err)
			}
			// A caller cannot change the runtime allowlist by mutating the
			// slice from which the verifier was built.
			config.AllowedOrigins[0] = "https://untrusted.example.test"
			claims := clerkFixtureClaims()
			if tc.status != "" {
				claims["sts"] = tc.status
			}
			token := signClerkFixture(t, tc.key, claims)
			r := httptest.NewRequest(http.MethodPut, "/onboarding?user_id=untrusted", strings.NewReader(`{"user_id":"untrusted"}`))
			r.Header.Set("Authorization", "bearer "+token)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			got, err := v.VerifyRequest(r)
			want := ClerkIdentity{Issuer: clerkFixtureIssuer, Subject: fixtureSubject}
			if err != nil || got != want {
				t.Fatalf("identity = %+v, err = %v; want %+v", got, err, want)
			}
		})
	}
}

func TestClerkSessionVerifierRejectsInvalidRequests(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewClerkSessionVerifier(clerkFixtureConfig(t, key.Public()))
	if err != nil {
		t.Fatal(err)
	}
	stamped := func(t *testing.T, edit func(map[string]any)) string {
		t.Helper()
		claims := clerkFixtureClaims()
		edit(claims)
		return "Bearer " + signClerkFixture(t, key, claims)
	}
	valid := stamped(t, func(_ map[string]any) {})
	untrustedKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	untrustedKeyToken := signClerkFixture(t, untrustedKey, clerkFixtureClaims())
	otherRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	invalidSignature := signClerkFixture(t, otherRSA, clerkFixtureClaims())
	tests := []struct {
		name   string
		auth   []string
		origin []string
		cookie bool
	}{
		{"no credentials", nil, nil, false},
		{"cookie only", nil, nil, true},
		{"missing Bearer scheme", []string{strings.TrimPrefix(valid, "Bearer ")}, nil, false},
		{"wrong scheme", []string{"Basic " + strings.TrimPrefix(valid, "Bearer ")}, nil, false},
		{"empty bearer token", []string{"Bearer "}, nil, false},
		{"malformed token", []string{"Bearer malformed-sensitive-fixture"}, nil, false},
		{"ambiguous authorization", []string{valid, valid}, nil, false},
		{"unexpected signing algorithm", []string{"Bearer " + untrustedKeyToken}, nil, false},
		{"invalid signature", []string{"Bearer " + invalidSignature}, nil, false},
		{"expired token", []string{stamped(t, func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() })}, nil, false},
		{"not yet valid", []string{stamped(t, func(c map[string]any) { c["nbf"] = time.Now().Add(time.Minute).Unix() })}, nil, false},
		{"no expiration", []string{stamped(t, func(c map[string]any) { delete(c, "exp") })}, nil, false},
		{"wrong Clerk instance", []string{stamped(t, func(c map[string]any) { c["iss"] = "https://other.clerk.accounts.dev" })}, nil, false},
		{"no subject", []string{stamped(t, func(c map[string]any) { delete(c, "sub") })}, nil, false},
		{"blank session ID", []string{stamped(t, func(c map[string]any) { c["sid"] = " " })}, nil, false},
		{"generic JWT without session ID", []string{stamped(t, func(c map[string]any) { delete(c, "sid") })}, nil, false},
		{"pending session", []string{stamped(t, func(c map[string]any) { c["sts"] = "pending" })}, nil, false},
		{"revoked claim", []string{stamped(t, func(c map[string]any) { c["sts"] = "revoked" })}, nil, false},
		{"no signed browser origin", []string{stamped(t, func(c map[string]any) { delete(c, "azp") })}, []string{ledgerBrowser}, false},
		{"unapproved signed browser origin", []string{stamped(t, func(c map[string]any) { c["azp"] = ledgerBrowser + ".other.test" })}, nil, false},
		{"null request origin", []string{valid}, []string{"null"}, false},
		{"different but allowlisted request origin", []string{valid}, []string{otherBrowser}, false},
		{"ambiguous origin", []string{valid}, []string{ledgerBrowser, ledgerBrowser}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me?user_id=untrusted", nil)
			for _, value := range tc.auth {
				req.Header.Add("Authorization", value)
			}
			for _, value := range tc.origin {
				req.Header.Add("Origin", value)
			}
			if tc.cookie {
				req.AddCookie(&http.Cookie{Name: "__session", Value: strings.TrimPrefix(valid, "Bearer ")})
			}
			got, err := v.VerifyRequest(req)
			if got != (ClerkIdentity{}) || err != ErrUnauthenticated {
				t.Fatal("expected only a generic authentication error and no identity")
			}
		})
	}
}

func TestClerkSessionVerifierFailsClosedWithoutValidConfig(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	base := clerkFixtureConfig(t, key.Public())
	for _, tc := range []struct {
		name   string
		change func(*ClerkSessionConfig)
	}{
		{"no issuer", func(c *ClerkSessionConfig) { c.Issuer = "" }},
		{"HTTP issuer", func(c *ClerkSessionConfig) { c.Issuer = strings.Replace(c.Issuer, "https://", "http://", 1) }},
		{"issuer with path", func(c *ClerkSessionConfig) { c.Issuer += "/path" }},
		{"no allowlist", func(c *ClerkSessionConfig) { c.AllowedOrigins = nil }},
		{"wildcard allowlist", func(c *ClerkSessionConfig) { c.AllowedOrigins = []string{"https://*.example.test"} }},
		{"origin with path", func(c *ClerkSessionConfig) { c.AllowedOrigins = []string{ledgerBrowser + "/path"} }},
		{"no key", func(c *ClerkSessionConfig) { c.PublicKeyPEM = "" }},
		{"malformed key", func(c *ClerkSessionConfig) { c.PublicKeyPEM = "not a public key" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := base
			tc.change(&config)
			if verifier, err := NewClerkSessionVerifier(config); verifier != nil || err == nil {
				t.Fatal("accepted invalid verifier configuration")
			}
		})
	}
	var unconfigured ClerkSessionVerifier
	r := httptest.NewRequest(http.MethodGet, "/me", nil)
	r.Header.Set("Authorization", "Bearer fixture")
	if got, err := unconfigured.VerifyRequest(r); got != (ClerkIdentity{}) || err != ErrUnauthenticated {
		t.Fatal("an unconfigured verifier did not fail closed")
	}
}

func clerkFixtureClaims() map[string]any {
	now := time.Now()
	return map[string]any{
		"iss": clerkFixtureIssuer, "azp": ledgerBrowser, "sub": fixtureSubject,
		"sid": "sess_disposable_fixture", "v": 2, "iat": now.Add(-30 * time.Second).Unix(),
		"nbf": now.Add(-30 * time.Second).Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
}

func clerkFixtureConfig(t *testing.T, pubKey crypto.PublicKey) ClerkSessionConfig {
	t.Helper()
	encoded, err := x509.MarshalPKIXPublicKey(pubKey)
	if err != nil {
		t.Fatal(err)
	}
	return ClerkSessionConfig{
		Issuer: clerkFixtureIssuer, AllowedOrigins: []string{ledgerBrowser, otherBrowser},
		PublicKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
	}
}

func signClerkFixture(t *testing.T, key crypto.Signer, claims map[string]any) string {
	t.Helper()
	algorithm := jose.RS256
	if _, ok := key.(*ecdsa.PrivateKey); ok {
		algorithm = jose.ES256
	}
	opts := (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "fixture")
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, opts)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}
