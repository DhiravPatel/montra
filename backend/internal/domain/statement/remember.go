package statement

import (
	"slices"
	"strings"
)

// NoteMappingRemembered says the mapping came from the person's last
// completed import with the same headings, not from guessing.
const NoteMappingRemembered = "mapping_remembered"

// rememberSearchRows is how far down a file the remembered heading line is
// looked for (banks print a varying amount of text above the table).
const rememberSearchRows = 50

// PastMapping is the mapping of an earlier completed import with the cells
// of the heading line it named. The person may have pointed at that line
// themselves: it need not be one the parser recognizes as a header.
type PastMapping struct {
	Mapping ColumnMapping
	Header  []string
}

// Remember reuses the first of past (newest first) whose heading line is in
// this table, in place of the suggestion sg. Only the column choices and
// formats are carried over: the line may sit elsewhere this time. A mapping
// is used only when it reads at least one row, and no fewer rows than a
// complete suggestion does: a bank that changed its date format under the
// same headings falls back to sg.
func Remember(t *Table, sg Suggestion, past []PastMapping, currency string) (Suggestion, bool) {
	readable := func(m ColumnMapping) int {
		n := 0
		for _, r := range t.Rows[m.HeaderRow+1:] {
			if _, err := Normalize(r, m, currency); err == nil {
				n++
			}
		}
		return n
	}
	for _, p := range past {
		at := headingLine(t, p.Header)
		if at < 0 {
			continue
		}
		m := p.Mapping
		m.HeaderRow = at
		if m.Validate(len(t.Rows[at])) != nil {
			continue
		}
		n := readable(m)
		if n == 0 || (sg.Complete && n < readable(sg.Mapping)) {
			continue
		}
		return Suggestion{Mapping: m, Complete: true, Notes: []Note{{Code: NoteMappingRemembered,
			Text: "The columns were set as in your last import with the same headings."}}}, true
	}
	return sg, false
}

// headingLine is the index of the first line equal to header (ignoring
// spaces around cells) near the top of the table, or -1.
func headingLine(t *Table, header []string) int {
	if len(header) == 0 {
		return -1
	}
	same := func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	for i, r := range t.Rows[:min(len(t.Rows), rememberSearchRows)] {
		if slices.EqualFunc(r, header, same) {
			return i
		}
	}
	return -1
}
