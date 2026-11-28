package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/breaker"
	montracrypto "montra/backend/internal/platform/crypto"
)

// oidcClient is a minimal OpenID Connect relying party for the
// authorization-code flow with PKCE (Google). Discovery and JWKS documents
// are cached; every network call goes through a circuit breaker and surfaces
// as PROVIDER_UNAVAILABLE when the provider is down.
type oidcClient struct {
	issuer       string
	clientID     string
	clientSecret string
	http         *http.Client
	breaker      *breaker.Breaker
	now          func() time.Time

	mu        sync.Mutex
	discovery *oidcDiscovery
	discAt    time.Time
	jwks      map[string]*rsa.PublicKey
	jwksAt    time.Time
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// oidcClaims are the ID-token claims Montra uses.
type oidcClaims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Nonce         string `json:"nonce"`
	Issuer        string `json:"iss"`
	Audience      jsonAudience
	ExpiresAt     int64 `json:"exp"`
	IssuedAt      int64 `json:"iat"`
}

// jsonAudience accepts "aud" as a string or an array of strings.
type jsonAudience []string

func (a *jsonAudience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = jsonAudience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

const (
	oidcDiscoveryTTL = 24 * time.Hour
	oidcJWKSTTL      = 6 * time.Hour
	oidcMaxBody      = 256 << 10
)

func newOIDCClient(issuer, clientID, clientSecret string, hc *http.Client) *oidcClient {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &oidcClient{issuer: strings.TrimRight(issuer, "/"), clientID: clientID, clientSecret: clientSecret, http: hc,
		breaker: breaker.New("auth.google", breaker.Options{}), now: time.Now}
}

var errProvider = apperr.Unavailable(apperr.CodeProviderUnavailable, "Google sign-in is temporarily unavailable. Try again shortly.")

func (c *oidcClient) getJSON(ctx context.Context, rawURL string, out any) error {
	return c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("oidc: GET %s: status %d", rawURL, resp.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, oidcMaxBody)).Decode(out)
	})
}

func (c *oidcClient) discover(ctx context.Context) (*oidcDiscovery, error) {
	c.mu.Lock()
	cached, at := c.discovery, c.discAt
	c.mu.Unlock()
	if cached != nil && c.now().Sub(at) < oidcDiscoveryTTL {
		return cached, nil
	}
	var d oidcDiscovery
	if err := c.getJSON(ctx, c.issuer+"/.well-known/openid-configuration", &d); err != nil {
		return nil, errProvider.WithCause(err)
	}
	for _, u := range []string{d.AuthorizationEndpoint, d.TokenEndpoint, d.JWKSURI} {
		if p, err := url.Parse(u); err != nil || (p.Scheme != "https" && !strings.HasPrefix(c.issuer, "http://")) || p.Host == "" {
			return nil, errProvider.WithCause(fmt.Errorf("oidc: discovery document has an invalid endpoint %q", u))
		}
	}
	c.mu.Lock()
	c.discovery, c.discAt = &d, c.now()
	c.mu.Unlock()
	return &d, nil
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (c *oidcClient) keys(ctx context.Context, force bool) (map[string]*rsa.PublicKey, error) {
	c.mu.Lock()
	cached, at := c.jwks, c.jwksAt
	c.mu.Unlock()
	if cached != nil && !force && c.now().Sub(at) < oidcJWKSTTL {
		return cached, nil
	}
	d, err := c.discover(ctx)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := c.getJSON(ctx, d.JWKSURI, &doc); err != nil {
		return nil, errProvider.WithCause(err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256") {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	c.mu.Lock()
	c.jwks, c.jwksAt = keys, c.now()
	c.mu.Unlock()
	return keys, nil
}

// authorizationURL builds the Google consent URL (code flow, PKCE S256).
func (c *oidcClient) authorizationURL(ctx context.Context, redirectURI, state, nonce, codeVerifier, loginHint string) (string, error) {
	d, err := c.discover(ctx)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	q := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	sep := "?"
	if strings.Contains(d.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return d.AuthorizationEndpoint + sep + q.Encode(), nil
}

var errOIDCCodeRejected = errors.New("oidc: the provider rejected the authorization code")

// exchangeWithNonceHash is exchange for a nonce that is stored hashed.
func (c *oidcClient) exchangeWithNonceHash(ctx context.Context, code, codeVerifier, redirectURI string, nonceHash []byte) (*oidcClaims, error) {
	return c.exchange(ctx, code, codeVerifier, redirectURI, func(nonce string) bool {
		return subtle.ConstantTimeCompare(montracrypto.HashToken(nonce), nonceHash) == 1
	})
}

// exchange redeems an authorization code and returns the verified ID-token
// claims; nonceOK accepts the nonce claim. A rejected code (reused,
// expired, wrong PKCE verifier) is an errOIDCCodeRejected, not a provider
// outage.
func (c *oidcClient) exchange(ctx context.Context, code, codeVerifier, redirectURI string, nonceOK func(string) bool) (*oidcClaims, error) {
	d, err := c.discover(ctx)
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {codeVerifier},
		"redirect_uri":  {redirectURI},
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
	}
	var tok struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	rejected := false
	err = c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, oidcMaxBody))
		if resp.StatusCode >= 500 {
			return fmt.Errorf("oidc: token endpoint status %d", resp.StatusCode)
		}
		_ = json.Unmarshal(body, &tok)
		if resp.StatusCode != http.StatusOK || tok.IDToken == "" {
			rejected = true // a 4xx is this request's fault, not the provider's health
		}
		return nil
	})
	if err != nil {
		return nil, errProvider.WithCause(err)
	}
	if rejected {
		return nil, errOIDCCodeRejected
	}
	return c.verifyIDToken(ctx, tok.IDToken, nonceOK)
}

// verifyIDToken checks the signature (RS256 against the provider's JWKS),
// issuer, audience, expiry and nonce of an ID token.
func (c *oidcClient) verifyIDToken(ctx context.Context, raw string, nonceOK func(string) bool) (*oidcClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, errors.New("oidc: malformed id_token")
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("oidc: malformed id_token header")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil || header.Alg != "RS256" {
		return nil, errors.New("oidc: unsupported id_token algorithm")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("oidc: malformed id_token signature")
	}
	keys, err := c.keys(ctx, false)
	if err != nil {
		return nil, err
	}
	key, ok := keys[header.Kid]
	if !ok {
		// Key rotation: refresh once.
		if keys, err = c.keys(ctx, true); err != nil {
			return nil, err
		}
		if key, ok = keys[header.Kid]; !ok {
			return nil, errors.New("oidc: unknown signing key")
		}
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, errors.New("oidc: invalid id_token signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("oidc: malformed id_token payload")
	}
	var claims oidcClaims
	var audRaw struct {
		Aud jsonAudience `json:"aud"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, errors.New("oidc: malformed id_token claims")
	}
	if err := json.Unmarshal(payload, &audRaw); err != nil {
		return nil, errors.New("oidc: malformed id_token audience")
	}
	claims.Audience = audRaw.Aud
	now := c.now()
	switch {
	case claims.Issuer != c.issuer && (c.issuer != "https://accounts.google.com" || claims.Issuer != "accounts.google.com"):
		return nil, errors.New("oidc: unexpected issuer")
	case !containsString(claims.Audience, c.clientID):
		return nil, errors.New("oidc: unexpected audience")
	case claims.ExpiresAt == 0 || now.Unix() > claims.ExpiresAt+60:
		return nil, errors.New("oidc: id_token expired")
	case claims.IssuedAt != 0 && now.Unix()+300 < claims.IssuedAt:
		return nil, errors.New("oidc: id_token issued in the future")
	case claims.Subject == "":
		return nil, errors.New("oidc: id_token without subject")
	case claims.Nonce == "" || !nonceOK(claims.Nonce):
		return nil, errors.New("oidc: nonce mismatch")
	}
	return &claims, nil
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
