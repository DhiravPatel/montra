package statement

import "testing"

func TestRemember(t *testing.T) {
	amount := 2
	mapping := ColumnMapping{HeaderRow: 0, DateColumn: 0, DateFormat: "DD/MM/YYYY", AmountColumn: &amount,
		SignConvention: SignPositiveIsOutflow, DescriptionColumns: []int{1}}
	head := []string{"Date", "Details", "Amount"}
	odd := []string{"When", "What", "How much"}
	past := []PastMapping{{Mapping: mapping, Header: head}, {Mapping: mapping, Header: odd}}
	table := func(header int, rows ...[]string) *Table {
		return &Table{Format: "csv", HeaderRow: header, Rows: rows}
	}

	for name, tb := range map[string]*Table{
		// Day and month could be either way round: the remembered choice decides.
		"the line moved down":               table(1, []string{"Account statement"}, head, []string{"03/04/2026", "Tea", "20.00"}),
		"headings the parser does not know": table(-1, []string{"Account statement"}, odd, []string{"03/04/2026", "Tea", "20.00"}),
		"spaces around headings":            table(-1, []string{""}, []string{"When ", " What", "How much"}, []string{"03/04/2026", "Tea", "20.00"}),
	} {
		got, ok := Remember(tb, Suggest(tb), past, "INR")
		if !ok || !got.Complete || got.Mapping.HeaderRow != 1 || got.Mapping.SignConvention != SignPositiveIsOutflow ||
			len(got.Notes) != 1 || got.Notes[0].Code != NoteMappingRemembered {
			t.Errorf("%s: %+v %v", name, got, ok)
		}
	}
	if mapping.HeaderRow != 0 || past[0].Mapping.HeaderRow != 0 {
		t.Fatal("the earlier mapping was changed")
	}

	for name, tb := range map[string]*Table{
		"the date format changed": table(0, head, []string{"2026-04-03", "Tea", "20.00"}),
		"some rows no longer fit": table(0, head, []string{"04/03/2026", "Tea", "20.00"}, []string{"04/23/2026", "Bus", "30.00"}),
		"no data rows":            table(0, head),
		"no headings":             table(-1, []string{"03/04/2026", "Tea", "20.00"}),
		"fewer columns":           table(0, []string{"Date", "Amount"}, []string{"03/04/2026", "20.00"}),
		"empty file":              table(-1),
	} {
		sg := Suggest(tb)
		if got, ok := Remember(tb, sg, past, "INR"); ok || got.Complete != sg.Complete {
			t.Errorf("%s: remembered = %+v", name, got)
		}
	}
}
