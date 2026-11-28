package search

import "testing"

// The prefix tsquery is built from letters, digits and marks only, so no
// input can change the query's shape, and every word is a prefix term.
func TestTSQuery(t *testing.T) {
	cases := map[string]string{
		"dinner":           "'dinner':*",
		"Pizza  Dinner":    "'pizza':* & 'dinner':*",
		"blue-tokai":       "'blue':* & 'tokai':*",
		"%%":               "",
		"bo__":             "'bo':*",
		"it's & (a) | b:*": "'it':* & 's':* & 'a':* & 'b':*",
		"café 2026":        "'café':* & '2026':*",
		"holiday plus":     "'holiday':* & 'plus':*",
		"'; drop table x;": "'drop':* & 'table':* & 'x':*",
	}
	for in, want := range cases {
		if got := tsQuery(in); got != want {
			t.Errorf("tsQuery(%q) = %q, want %q", in, got, want)
		}
	}
}
