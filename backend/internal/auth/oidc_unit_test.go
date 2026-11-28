package auth

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"montra/backend/internal/auth/oidctest"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/crypto"
)

// The OIDC client discovers endpoints, builds a PKCE authorization URL,
// redeems the code and verifies the ID token (signature, audience, nonce);
// a tampered token or a reused code is rejected, and an unreachable
// provider surfaces as PROVIDER_UNAVAILABLE.
func TestOIDCClientAgainstFakeProvider(t *testing.T) {
	ctx := context.Background()
	p := oidctest.New(t, "client-1", "secret-1")
	c := newOIDCClient(p.Issuer(), "client-1", "secret-1", nil)
	verifier := crypto.MustRandomToken(48)
	nonce := crypto.MustRandomToken(32)
	nonceHash := crypto.HashToken(nonce)
	authURL, err := c.authorizationURL(ctx, "http://localhost:5173/auth/google/callback", "state-1", nonce, verifier, "asha@example.com")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.Parse(authURL)
	if q.Query().Get("login_hint") != "asha@example.com" || q.Query().Get("scope") != "openid email profile" {
		t.Fatalf("authorization url: %s", authURL)
	}
	code, state := p.Authorize(t, authURL, oidctest.Claims{Subject: "sub-1", Email: "asha@example.com", EmailVerified: true, Name: "Asha"})
	if state != "state-1" {
		t.Fatalf("state = %s", state)
	}
	claims, err := c.exchangeWithNonceHash(ctx, code, verifier, "http://localhost:5173/auth/google/callback", nonceHash)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if claims.Subject != "sub-1" || !claims.EmailVerified || claims.Email != "asha@example.com" {
		t.Fatalf("claims = %+v", claims)
	}
	// A code works once.
	if _, err := c.exchangeWithNonceHash(ctx, code, verifier, "http://localhost:5173/auth/google/callback", nonceHash); !errors.Is(err, errOIDCCodeRejected) {
		t.Fatalf("reused code: %v", err)
	}
	// Wrong PKCE verifier.
	code, _ = p.Authorize(t, authURL, oidctest.Claims{Subject: "sub-1", Email: "asha@example.com", EmailVerified: true})
	if _, err := c.exchangeWithNonceHash(ctx, code, "wrong-verifier", "http://localhost:5173/auth/google/callback", nonceHash); !errors.Is(err, errOIDCCodeRejected) {
		t.Fatalf("wrong verifier: %v", err)
	}
	// Nonce mismatch.
	p.TamperNonce = true
	code, _ = p.Authorize(t, authURL, oidctest.Claims{Subject: "sub-1", Email: "asha@example.com", EmailVerified: true})
	if _, err := c.exchangeWithNonceHash(ctx, code, verifier, "http://localhost:5173/auth/google/callback", nonceHash); err == nil || errors.Is(err, errOIDCCodeRejected) {
		t.Fatalf("tampered nonce: %v", err)
	}
	// Audience mismatch.
	p.TamperAudience = true
	code, _ = p.Authorize(t, authURL, oidctest.Claims{Subject: "sub-1", Email: "asha@example.com", EmailVerified: true})
	if _, err := c.exchangeWithNonceHash(ctx, code, verifier, "http://localhost:5173/auth/google/callback", nonceHash); err == nil {
		t.Fatal("tampered audience accepted")
	}
	// Provider down: a provider error, not a rejection.
	p.Down = true
	code, _ = p.Authorize(t, authURL, oidctest.Claims{Subject: "sub-1", Email: "asha@example.com", EmailVerified: true})
	_, err = c.exchangeWithNonceHash(ctx, code, verifier, "http://localhost:5173/auth/google/callback", nonceHash)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeProviderUnavailable {
		t.Fatalf("provider down: %v", err)
	}
}
