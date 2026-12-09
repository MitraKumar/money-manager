package httpapi

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
)

// ErrUnauthenticated is safe to use for all request authentication failures.
// It intentionally does not reveal claims, tokens, or verifier errors.
var ErrUnauthenticated = errors.New("authentication required")

// ClerkIdentity is the verified external identity to look up in the ledger.
// Subject is not the internal ledger owner's ID.
type ClerkIdentity struct {
	Issuer  string
	Subject string
}

// ClerkSessionConfig must come from trusted server configuration. Issuer is
// the instance's exact Clerk Frontend API URL, and AllowedOrigins contains
// exact browser origins (scheme and host with optional port).
type ClerkSessionConfig struct {
	Issuer         string
	AllowedOrigins []string
	PublicKeyPEM   string
}

// ClerkSessionVerifier verifies browser bearer tokens offline using a
// configured public key. It does not fetch keys or check live session state;
// the runtime must replace the verifier if Clerk rotates its signing key.
type ClerkSessionVerifier struct {
	issuer  string
	origins map[string]struct{}
	key     *clerk.JSONWebKey
}

func NewClerkSessionVerifier(config ClerkSessionConfig) (*ClerkSessionVerifier, error) {
	if !strings.HasPrefix(config.Issuer, "https://") || !isOrigin(config.Issuer) {
		return nil, errors.New("Clerk issuer must be an exact HTTPS origin")
	}
	if len(config.AllowedOrigins) == 0 {
		return nil, errors.New("at least one allowed browser origin is required")
	}
	origins := make(map[string]struct{}, len(config.AllowedOrigins))
	for _, origin := range config.AllowedOrigins {
		if !isOrigin(origin) {
			return nil, errors.New("allowed browser origins must be exact HTTP or HTTPS origins")
		}
		origins[origin] = struct{}{}
	}
	key, err := clerk.JSONWebKeyFromPEM(config.PublicKeyPEM)
	if err != nil {
		return nil, errors.New("invalid Clerk verification public key")
	}
	switch publicKey := key.Key.(type) {
	case *rsa.PublicKey:
		if publicKey.N.BitLen() < 2048 {
			return nil, errors.New("Clerk RSA verification public key is too small")
		}
	case *ecdsa.PublicKey:
		if key.Algorithm != "ES256" {
			return nil, errors.New("Clerk ECDSA verification public key must use P-256")
		}
	default:
		return nil, errors.New("unsupported Clerk verification public key")
	}
	return &ClerkSessionVerifier{issuer: config.Issuer, origins: origins, key: key}, nil
}

// VerifyRequest trusts only signed session claims, not request IDs or cookies.
// This browser-only verifier requires an approved signed azp even though Clerk
// can omit it for originless requests. A present Origin must match that claim.
func (v *ClerkSessionVerifier) VerifyRequest(r *http.Request) (ClerkIdentity, error) {
	var empty ClerkIdentity
	if v == nil || v.key == nil || r == nil {
		return empty, ErrUnauthenticated
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return empty, ErrUnauthenticated
	}
	parts := strings.Fields(values[0])
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return empty, ErrUnauthenticated
	}

	requestOrigins := r.Header.Values("Origin")
	if len(requestOrigins) > 1 {
		return empty, ErrUnauthenticated
	}
	var appClaims struct {
		Status string `json:"sts"`
	}
	claims, err := jwt.Verify(r.Context(), &jwt.VerifyParams{
		Token:  parts[1],
		JWK:    v.key,
		Leeway: 0,
		AuthorizedPartyHandler: func(azp string) bool {
			_, allowed := v.origins[azp]
			return allowed && (len(requestOrigins) == 0 || requestOrigins[0] == azp)
		},
		CustomClaimsConstructor: func(_ context.Context) any { return &appClaims },
	})
	if err != nil || claims == nil ||
		claims.Issuer != v.issuer || strings.TrimSpace(claims.Subject) == "" ||
		strings.TrimSpace(claims.SessionID) == "" || claims.Expiry == nil ||
		*claims.Expiry <= time.Now().Unix() ||
		(appClaims.Status != "" && appClaims.Status != "active") {
		return empty, ErrUnauthenticated
	}
	return ClerkIdentity{Issuer: claims.Issuer, Subject: claims.Subject}, nil
}

func isOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.Hostname() != "" && u.User == nil && !strings.Contains(raw, "*") &&
		raw == u.Scheme+"://"+u.Host
}
