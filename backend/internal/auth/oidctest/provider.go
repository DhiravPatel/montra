// Package oidctest is a fake OpenID Connect provider for tests (discovery,
// JWKS and token endpoints on an httptest server, signing ID tokens with
// its own RSA key). Tests point AUTH_GOOGLE_ISSUER at it; no real Google
// call is ever made.
package oidctest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// Claims describes the Google account the fake person signs in with.
type Claims struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

type issuedCode struct {
	claims        Claims
	nonce         string
	redirectURI   string
	codeChallenge string
	used          bool
}

// Provider is the fake IdP.
type Provider struct {
	Server       *httptest.Server
	ClientID     string
	ClientSecret string
	key          *rsa.PrivateKey
	kid          string

	mu    sync.Mutex
	codes map[string]*issuedCode
	// TamperNonce/TamperAudience make the next ID token wrong (tests).
	TamperNonce    bool
	TamperAudience bool
	// TokenRequests counts token-endpoint calls.
	TokenRequests int
	// Down makes every endpoint answer 503.
	Down bool
}

// New starts the provider. Issuer() is the server URL.
func New(t testing.TB, clientID, clientSecret string) *Provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{ClientID: clientID, ClientSecret: clientSecret, key: key, kid: "test-key-1", codes: map[string]*issuedCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/jwks", p.jwks)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

// Issuer is the issuer URL to configure.
func (p *Provider) Issuer() string { return p.Server.URL }

func (p *Provider) unavailable(w http.ResponseWriter) bool {
	p.mu.Lock()
	down := p.Down
	p.mu.Unlock()
	if down {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	return down
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	if p.unavailable(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer": p.Server.URL, "authorization_endpoint": p.Server.URL + "/authorize",
		"token_endpoint": p.Server.URL + "/token", "jwks_uri": p.Server.URL + "/jwks",
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	if p.unavailable(w) {
		return
	}
	pub := p.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "kid": p.kid, "use": "sig", "alg": "RS256",
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// Authorize is the person approving at the provider: it checks the
// authorization URL the API produced and returns the one-time code (and the
// state) the provider would send to the redirect URI.
func (p *Provider) Authorize(t testing.TB, authorizationURL string, c Claims) (code, state string) {
	t.Helper()
	u, err := url.Parse(authorizationURL)
	if err != nil {
		t.Fatalf("authorization url: %v", err)
	}
	q := u.Query()
	if u.Scheme+"://"+u.Host+u.Path != p.Server.URL+"/authorize" {
		t.Fatalf("authorization url %s is not this provider's endpoint", authorizationURL)
	}
	if q.Get("client_id") != p.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("nonce") == "" || q.Get("state") == "" || q.Get("redirect_uri") == "" {
		t.Fatalf("authorization url lacks required parameters: %s", authorizationURL)
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	code = base64.RawURLEncoding.EncodeToString(buf)
	p.mu.Lock()
	p.codes[code] = &issuedCode{claims: c, nonce: q.Get("nonce"), redirectURI: q.Get("redirect_uri"), codeChallenge: q.Get("code_challenge")}
	p.mu.Unlock()
	return code, q.Get("state")
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if p.unavailable(w) {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.TokenRequests++
	if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("client_id") != p.ClientID || r.Form.Get("client_secret") != p.ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	ic := p.codes[r.Form.Get("code")]
	if ic == nil || ic.used || ic.redirectURI != r.Form.Get("redirect_uri") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != ic.codeChallenge {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "PKCE verifier mismatch"})
		return
	}
	ic.used = true
	now := time.Now()
	nonce, aud := ic.nonce, p.ClientID
	if p.TamperNonce {
		nonce = "tampered-" + nonce
		p.TamperNonce = false
	}
	if p.TamperAudience {
		aud = "another-client"
		p.TamperAudience = false
	}
	claims := map[string]any{
		"iss": p.Server.URL, "sub": ic.claims.Subject, "aud": aud, "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(),
		"nonce": nonce, "email": ic.claims.Email, "email_verified": ic.claims.EmailVerified, "name": ic.claims.Name,
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": "fake-access", "token_type": "Bearer", "expires_in": 3600, "id_token": p.sign(claims)})
}

func (p *Provider) sign(claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": p.kid})
	payload, _ := json.Marshal(claims)
	signing := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
