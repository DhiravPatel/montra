// Package passkeytest is a software WebAuthn authenticator for tests: it
// answers the creation and request options the API returns with ECDSA
// P-256 credentials, producing the same JSON a browser's
// PublicKeyCredential.toJSON() would. No CTAP, no attestation ("none"),
// deterministic flags; counters and the origin can be tampered with to
// exercise refusals.
package passkeytest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// Credential is a key the authenticator holds.
type Credential struct {
	ID         []byte
	UserHandle []byte
	Key        *ecdsa.PrivateKey
	SignCount  uint32
}

// Authenticator is a fake platform authenticator for one relying party.
type Authenticator struct {
	// RPID and Origin are what the client would report (tamper to test refusals).
	RPID   string
	Origin string
	// AAGUID identifies the authenticator model (zero = none).
	AAGUID [16]byte
	// BackupEligible marks created credentials as syncable (BE+BS flags).
	BackupEligible bool
	// UserVerified sets the UV flag on every ceremony (default true).
	UserVerified bool
	// Transports reported at registration.
	Transports []string

	mu    sync.Mutex
	creds []*Credential
}

// New creates an authenticator for rpID that reports origin.
func New(rpID, origin string) *Authenticator {
	return &Authenticator{RPID: rpID, Origin: origin, UserVerified: true, Transports: []string{"internal", "hybrid"},
		AAGUID: [16]byte{0x6d, 0x6f, 0x6e, 0x74, 0x72, 0x61, 0x2d, 0x74, 0x65, 0x73, 0x74, 0x2d, 0x61, 0x75, 0x74, 0x68}}
}

// Credentials returns the stored credentials (for tampering with counters).
func (a *Authenticator) Credentials() []*Credential {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]*Credential(nil), a.creds...)
}

// Forget drops every credential (a lost device).
func (a *Authenticator) Forget() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.creds = nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func b64d(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

func (a *Authenticator) flags(attested bool) byte {
	f := byte(0x01) // UP
	if a.UserVerified {
		f |= 0x04 // UV
	}
	if a.BackupEligible {
		f |= 0x08 | 0x10 // BE, BS
	}
	if attested {
		f |= 0x40 // AT
	}
	return f
}

func (a *Authenticator) clientData(typ, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": a.Origin, "crossOrigin": false})
	return b
}

func stringField(m map[string]any, key string) (string, bool) {
	v, ok := m[key].(string)
	return v, ok
}

// Create answers PublicKeyCredentialCreationOptions (the API's `options`)
// and returns the registration response JSON to send back. It refuses when
// one of its credentials is in excludeCredentials, like a real
// authenticator ("InvalidStateError").
func (a *Authenticator) Create(options map[string]any) (map[string]any, error) {
	challenge, ok := stringField(options, "challenge")
	if !ok {
		return nil, errors.New("options.challenge missing")
	}
	user, _ := options["user"].(map[string]any)
	handleB64, ok := stringField(user, "id")
	if !ok {
		return nil, errors.New("options.user.id missing")
	}
	handle, err := b64d(handleB64)
	if err != nil {
		return nil, fmt.Errorf("options.user.id: %w", err)
	}
	if rp, _ := options["rp"].(map[string]any); rp != nil {
		if id, ok := stringField(rp, "id"); ok && id != a.RPID {
			return nil, fmt.Errorf("options.rp.id %q is not this authenticator's rp %q", id, a.RPID)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if list, _ := options["excludeCredentials"].([]any); len(list) > 0 {
		for _, item := range list {
			d, _ := item.(map[string]any)
			id, _ := stringField(d, "id")
			for _, c := range a.creds {
				if b64(c.ID) == id {
					return nil, errors.New("InvalidStateError: a credential for this account already exists on this authenticator")
				}
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	cred := &Credential{ID: id, UserHandle: handle, Key: key}
	a.creds = append(a.creds, cred)

	// Uncompressed point: 0x04 || X (32 bytes) || Y (32 bytes).
	point, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	cose, err := webauthncbor.Marshal(map[int]any{
		1: 2, 3: -7, -1: 1, // EC2, ES256, P-256
		-2: point[1:33], -3: point[33:65],
	})
	if err != nil {
		return nil, err
	}
	authData := a.authData(true, cred.SignCount)
	authData = append(authData, a.AAGUID[:]...)
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(id))) //nolint:gosec // 32 bytes
	authData = append(authData, id...)
	authData = append(authData, cose...)
	attObj, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	if err != nil {
		return nil, err
	}
	transports := make([]any, 0, len(a.Transports))
	for _, t := range a.Transports {
		transports = append(transports, t)
	}
	return map[string]any{
		"id": b64(id), "rawId": b64(id), "type": "public-key", "authenticatorAttachment": "platform",
		"response": map[string]any{
			"clientDataJSON": b64(a.clientData("webauthn.create", challenge)), "attestationObject": b64(attObj), "transports": transports,
		},
		"clientExtensionResults": map[string]any{"credProps": map[string]any{"rk": true}},
	}, nil
}

func (a *Authenticator) authData(attested bool, signCount uint32) []byte {
	rp := sha256.Sum256([]byte(a.RPID))
	out := append([]byte{}, rp[:]...)
	out = append(out, a.flags(attested))
	return binary.BigEndian.AppendUint32(out, signCount)
}

// Get answers PublicKeyCredentialRequestOptions and returns the assertion
// JSON. With allowCredentials it uses the first matching credential;
// otherwise (discoverable sign-in) the most recently created one, or the
// one whose user handle equals userHandle when given.
func (a *Authenticator) Get(options map[string]any, userHandle []byte) (map[string]any, error) {
	challenge, ok := stringField(options, "challenge")
	if !ok {
		return nil, errors.New("options.challenge missing")
	}
	if id, ok := stringField(options, "rpId"); ok && id != a.RPID {
		return nil, fmt.Errorf("options.rpId %q is not this authenticator's rp %q", id, a.RPID)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var cred *Credential
	if list, _ := options["allowCredentials"].([]any); len(list) > 0 {
		for _, item := range list {
			d, _ := item.(map[string]any)
			id, _ := stringField(d, "id")
			for _, c := range a.creds {
				if b64(c.ID) == id {
					cred = c
				}
			}
		}
		if cred == nil {
			return nil, errors.New("NotAllowedError: none of the allowed credentials is on this authenticator")
		}
	} else {
		for i := len(a.creds) - 1; i >= 0; i-- {
			if userHandle == nil || string(a.creds[i].UserHandle) == string(userHandle) {
				cred = a.creds[i]
				break
			}
		}
		if cred == nil {
			return nil, errors.New("NotAllowedError: no passkey for this site on this authenticator")
		}
	}
	cred.SignCount++
	authData := a.authData(false, cred.SignCount)
	cdj := a.clientData("webauthn.get", challenge)
	cdh := sha256.Sum256(cdj)
	digest := sha256.Sum256(append(append([]byte{}, authData...), cdh[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, cred.Key, digest[:])
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": b64(cred.ID), "rawId": b64(cred.ID), "type": "public-key", "authenticatorAttachment": "platform",
		"response": map[string]any{
			"clientDataJSON": b64(cdj), "authenticatorData": b64(authData), "signature": b64(sig), "userHandle": b64(cred.UserHandle),
		},
		"clientExtensionResults": map[string]any{},
	}, nil
}
