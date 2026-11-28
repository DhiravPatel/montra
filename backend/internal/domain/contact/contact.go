// Package contact holds the pure rules of privacy-preserving contact
// discovery (FRND-003): how an email address or phone number is normalized
// before it is hashed, the client-side hash (SHA-256 of the normalized
// identifier), and the consent that gates matching. The server re-hashes
// client hashes with a secret pepper before storing or comparing them
// (internal/social); that keyed step is deliberately not here, because
// clients must never hold the pepper.
//
// The same normalization is implemented by the web and mobile clients
// (web/src/features/social/contacts.ts, mobile/lib/features/social/domain/
// contact_hashing.dart); the three must agree or nothing matches.
package contact

import (
	"crypto/sha256"
	"strings"
)

// ConsentType is the consent that makes a person findable by contacts and
// lets them match their own contacts.
const ConsentType = "contacts_discovery"

// ConsentVersion is the wording that covers hashed contact matching.
// Earlier versions ("recorded only: there is no matching feature") do not.
const ConsentVersion = "2026-11-16"

// MaxHashes is the most hashes one match request may carry.
const MaxHashes = 500

// DailyMatches is how many match requests a person may run per day.
const DailyMatches = 5

// DefaultRegion is the calling region assumed when the account has no
// country (Montra is India-first).
const DefaultRegion = "IN"

// Kinds of identifiers that can match.
const (
	KindEmail = "email"
	KindPhone = "phone"
)

// NormalizeEmail lowercases and trims an address. It returns false for
// anything that is not shaped like one user@host address.
func NormalizeEmail(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	at := strings.LastIndexByte(s, '@')
	if at < 1 || at == len(s)-1 || strings.ContainsAny(s, " \t\r\n,;<>") || len(s) > 320 {
		return "", false
	}
	if !strings.Contains(s[at+1:], ".") {
		return "", false
	}
	return s, true
}

// callingCodes maps ISO 3166-1 alpha-2 regions to their calling code. It
// covers the regions Montra's account country list offers; a region that
// is missing falls back to DefaultRegion.
var callingCodes = map[string]string{
	"IN": "91", "US": "1", "CA": "1", "GB": "44", "AE": "971", "SG": "65", "AU": "61", "NZ": "64",
	"DE": "49", "FR": "33", "NL": "31", "IE": "353", "ES": "34", "IT": "39", "PT": "351", "CH": "41",
	"AT": "43", "BE": "32", "SE": "46", "NO": "47", "DK": "45", "FI": "358", "PL": "48", "JP": "81",
	"KR": "82", "HK": "852", "MY": "60", "TH": "66", "ID": "62", "PH": "63", "VN": "84", "LK": "94",
	"BD": "880", "NP": "977", "PK": "92", "SA": "966", "QA": "974", "KW": "965", "OM": "968", "BH": "973",
	"ZA": "27", "KE": "254", "NG": "234", "BR": "55", "MX": "52", "MU": "230", "IL": "972", "TR": "90",
}

// CallingCode returns the calling code of an ISO region (DefaultRegion's
// when the region is unknown or empty).
func CallingCode(region string) string {
	if c, ok := callingCodes[strings.ToUpper(strings.TrimSpace(region))]; ok {
		return c
	}
	return callingCodes[DefaultRegion]
}

// NormalizePhone turns what a person typed or stored in their address book
// into E.164 (+<country code><number>, 8 to 15 digits). Spaces, dashes,
// dots and brackets are ignored; "00" means "+"; a number without a country
// code gets region's calling code after any national trunk "0" is dropped;
// in India the national number must then be 10 digits starting 6-9. Numbers
// that cannot be read return false and are skipped (never sent or stored).
func NormalizePhone(raw, region string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	plus := false
	var digits strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == '+' && i == 0:
			plus = true
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')' || r == ' ':
		default:
			return "", false // letters, extensions ("x12"), stars
		}
	}
	d := digits.String()
	if !plus && strings.HasPrefix(d, "00") {
		plus, d = true, d[2:]
	}
	if !plus {
		cc := CallingCode(region)
		national := strings.TrimLeft(d, "0")
		if cc == "91" {
			// An Indian mobile or landline typed with its own code (e.g. 91 98765 43210).
			if len(national) == 12 && strings.HasPrefix(national, "91") && national[2] >= '6' {
				national = national[2:]
			}
			if len(national) != 10 || national[0] < '6' {
				return "", false
			}
		} else if len(national) < 6 {
			return "", false
		}
		d = cc + national
	}
	if len(d) < 8 || len(d) > 15 || d[0] == '0' {
		return "", false
	}
	return "+" + d, true
}

// Hash is the client-side hash of a normalized identifier: SHA-256 of its
// UTF-8 bytes. It is what clients send; the server never stores it as is.
func Hash(normalized string) [32]byte {
	return sha256.Sum256([]byte(normalized))
}
