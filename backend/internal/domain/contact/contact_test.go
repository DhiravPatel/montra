package contact

import (
	"encoding/hex"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]string{
		"  Asha.R@Example.COM ": "asha.r@example.com",
		"x@y.z":                 "x@y.z",
		"nope":                  "",
		"@example.com":          "",
		"a@b":                   "",
		"a b@example.com":       "",
	}
	for in, want := range cases {
		got, ok := NormalizeEmail(in)
		if (want == "") == ok || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := []struct{ in, region, want string }{
		{"98765 43210", "IN", "+919876543210"},
		{"098765-43210", "IN", "+919876543210"},
		{"+91 98765 43210", "", "+919876543210"},
		{"0091 9876543210", "IN", "+919876543210"},
		{"91 9876543210", "IN", "+919876543210"},
		{"(415) 555-2671", "US", "+14155552671"},
		{"07911 123456", "GB", "+447911123456"},
		{"98765 43210", "", "+919876543210"}, // no country: India
		{"98765 43210", "XX", "+919876543210"},
		{"12345", "IN", ""},           // too short for India
		{"5876543210", "IN", ""},      // Indian numbers start 6-9
		{"98765 43210 x12", "IN", ""}, // extension
		{"+0123456789", "IN", ""},
		{"", "IN", ""},
		{"call me", "IN", ""},
	}
	for _, c := range cases {
		got, ok := NormalizePhone(c.in, c.region)
		if (c.want == "") == ok || got != c.want {
			t.Errorf("NormalizePhone(%q, %q) = %q, %v; want %q", c.in, c.region, got, ok, c.want)
		}
	}
}

func TestHashIsSHA256OfNormalizedIdentifier(t *testing.T) {
	// Known vector so the web and mobile implementations can be checked against it.
	h := Hash("asha@example.com")
	if got := hex.EncodeToString(h[:]); got != "ea4e36a829983d27e865b649cd10fcb61f2f1bcd857b47ab709e7adbe941ab68" {
		t.Fatalf("hash(email) = %s", got)
	}
	p := Hash("+919876543210")
	if got := hex.EncodeToString(p[:]); got != "f3a47ce5ce3d4ca8ad15225a245b2759022f79489f5c62719b8c9490f7aab90e" {
		t.Fatalf("hash(phone) = %s", got)
	}
	if Hash("+919876543210") == Hash("+919876543211") {
		t.Fatal("different identifiers must hash differently")
	}
}
