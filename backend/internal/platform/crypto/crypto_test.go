package crypto

import (
	"bytes"
	"testing"
	"time"
)

func TestPasswordHashing(t *testing.T) {
	p := Argon2Params{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16} // fast params for tests
	h, err := HashPassword("correct horse battery", p)
	if err != nil {
		t.Fatal(err)
	}
	ok, _, err := VerifyPassword("correct horse battery", h, p)
	if err != nil || !ok {
		t.Fatal("expected match")
	}
	ok, _, _ = VerifyPassword("wrong", h, p)
	if ok {
		t.Fatal("expected mismatch")
	}
	_, rehash, _ := VerifyPassword("correct horse battery", h, DefaultArgon2)
	if !rehash {
		t.Fatal("weaker params should require rehash")
	}
	if _, _, err := VerifyPassword("x", "$bcrypt$junk", p); err == nil {
		t.Fatal("expected ErrBadHash")
	}
}

func TestKeyringRoundTripAndRotation(t *testing.T) {
	k1 := bytes.Repeat([]byte{1}, 32)
	k2 := bytes.Repeat([]byte{2}, 32)
	old, _ := NewKeyring([]Key{{ID: "k1", Key: k1}})
	ct, kid, err := old.Encrypt([]byte("secret"), []byte("row-1"))
	if err != nil || kid != "k1" {
		t.Fatal(err)
	}
	rotated, _ := NewKeyring([]Key{{ID: "k2", Key: k2}, {ID: "k1", Key: k1}})
	pt, err := rotated.Decrypt(ct, kid, []byte("row-1"))
	if err != nil || string(pt) != "secret" {
		t.Fatalf("decrypt after rotation: %v", err)
	}
	if _, err := rotated.Decrypt(ct, kid, []byte("row-2")); err == nil {
		t.Fatal("AAD mismatch must fail")
	}
	if rotated.PrimaryKeyID() != "k2" {
		t.Fatal("primary key should be first")
	}
}

func TestSignedURL(t *testing.T) {
	s := NewSigner(bytes.Repeat([]byte{9}, 32))
	now := time.Unix(1_700_000_000, 0)
	if !s.VerifyURL("/files/1/content", "user-a", "1700000300", s.Sign("url", "/files/1/content", "user-a", "1700000300"), now) {
		t.Fatal("valid signature rejected")
	}
	if s.VerifyURL("/files/1/content", "user-b", "1700000300", s.Sign("url", "/files/1/content", "user-a", "1700000300"), now) {
		t.Fatal("subject swap accepted")
	}
	if s.VerifyURL("/files/1/content", "user-a", "1699999999", s.Sign("url", "/files/1/content", "user-a", "1699999999"), now) {
		t.Fatal("expired URL accepted")
	}
}

// RFC 6238 Appendix B test vectors (SHA-1, 8 digits truncated to 6 here via
// HOTP's modulo of 10^6; vectors below are the last 6 digits).
func TestTOTPVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	vectors := map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	}
	for ts, want := range vectors {
		if got := HOTP(secret, TOTPStep(time.Unix(ts, 0))); got != want {
			t.Errorf("TOTP(%d) = %s, want %s", ts, got, want)
		}
	}
	step, ok := VerifyTOTP(secret, "287082", time.Unix(59+30, 0)) // previous step accepted
	if !ok || step != 1 {
		t.Fatalf("drift window failed: %d %v", step, ok)
	}
	if _, ok := VerifyTOTP(secret, "287082", time.Unix(59+120, 0)); ok {
		t.Fatal("stale code accepted")
	}
}

func TestKeyringDerivePurpose(t *testing.T) {
	base, err := NewKeyring([]Key{{ID: "k1", Key: bytes.Repeat([]byte{7}, 32)}})
	if err != nil {
		t.Fatal(err)
	}
	mm, err := base.Derive("money_map")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := base.Derive("money_map")
	other, _ := base.Derive("other")
	ct, kid, err := mm.Encrypt([]byte("plain"), []byte("aad"))
	if err != nil || kid != "k1" {
		t.Fatalf("encrypt: %v %s", err, kid)
	}
	if pt, err := again.Decrypt(ct, kid, []byte("aad")); err != nil || string(pt) != "plain" {
		t.Fatalf("same purpose must decrypt: %v", err)
	}
	if _, err := base.Decrypt(ct, kid, []byte("aad")); err == nil {
		t.Fatal("the base keyring must not open a derived purpose")
	}
	if _, err := other.Decrypt(ct, kid, []byte("aad")); err == nil {
		t.Fatal("another purpose must not open it")
	}
	if _, err := base.Derive(""); err == nil {
		t.Fatal("empty purpose")
	}
}

func TestKeyringFingerprint(t *testing.T) {
	a, _ := NewKeyring([]Key{{ID: "k1", Key: bytes.Repeat([]byte{7}, 32)}})
	b, _ := NewKeyring([]Key{{ID: "k1", Key: bytes.Repeat([]byte{8}, 32)}})
	x1, x2 := a.Fingerprint([]byte("x")), a.Fingerprint([]byte("x"))
	if x1 != x2 || x1 == a.Fingerprint([]byte("y")) {
		t.Fatal("fingerprint must be stable and distinguish inputs")
	}
	if a.Fingerprint([]byte("x")) == b.Fingerprint([]byte("x")) {
		t.Fatal("fingerprint must depend on the key")
	}
}

// A derived purpose keyring rotates like the base one: with a new primary
// key added in front, ciphertext under the old key still opens, new
// ciphertext uses the new key ID, and a ring without the old key cannot
// open the old ciphertext.
func TestKeyringDeriveRotation(t *testing.T) {
	k1 := Key{ID: "k1", Key: bytes.Repeat([]byte{7}, 32)}
	k2 := Key{ID: "k2", Key: bytes.Repeat([]byte{9}, 32)}
	before, _ := NewKeyring([]Key{k1})
	after, _ := NewKeyring([]Key{k2, k1})
	only2, _ := NewKeyring([]Key{k2})
	oldRing, _ := before.Derive("money_map")
	newRing, _ := after.Derive("money_map")
	onlyNew, _ := only2.Derive("money_map")
	aad := []byte("money_map:entry:row")
	ct, kid, err := oldRing.Encrypt([]byte("old"), aad)
	if err != nil || kid != "k1" {
		t.Fatalf("old encrypt: %v %s", err, kid)
	}
	if pt, err := newRing.Decrypt(ct, kid, aad); err != nil || string(pt) != "old" {
		t.Fatalf("old ciphertext after rotation: %v", err)
	}
	ct2, kid2, err := newRing.Encrypt([]byte("new"), aad)
	if err != nil || kid2 != "k2" || newRing.PrimaryKeyID() != "k2" {
		t.Fatalf("new writes use the new key: %v %s", err, kid2)
	}
	if _, err := oldRing.Decrypt(ct2, kid2, aad); err == nil {
		t.Fatal("the old ring cannot know the new key")
	}
	if _, err := onlyNew.Decrypt(ct, kid, aad); err == nil {
		t.Fatal("without the old key the old ciphertext must not open")
	}
	if _, err := newRing.Decrypt(ct, kid, []byte("money_map:entry:other")); err == nil {
		t.Fatal("another row's associated data must not open it")
	}
}
