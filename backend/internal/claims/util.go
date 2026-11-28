package claims

import (
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

func joinAnd(conds []string) string { return strings.Join(conds, " and ") }

// replaceArg swaps the "$?" placeholder for the n-th parameter.
func replaceArg(cond string, n int) string {
	return strings.ReplaceAll(cond, "$?", "$"+strconv.Itoa(n))
}

// trimRate renders a stored numeric rate without trailing zeros.
func trimRate(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}
