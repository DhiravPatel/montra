package taxsaver

import (
	"embed"
	"fmt"
	"sort"
	"strconv"

	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/platform/apperr"
)

// The limits tables: one JSON file per financial year, shipped with the
// backend and documented in docs/TAX_SAVER_LIMITS.md. A table is
// "pending_review" until the owner signs it off; every response for its
// year carries that status and the clients show a badge.
//
//go:embed limits/*.json
var limitFiles embed.FS

var tables, tablesErr = loadTables()

func loadTables() (map[int]*taxcalc.Table, error) {
	entries, err := limitFiles.ReadDir("limits")
	if err != nil {
		return nil, err
	}
	out := map[int]*taxcalc.Table{}
	for _, e := range entries {
		b, err := limitFiles.ReadFile("limits/" + e.Name())
		if err != nil {
			return nil, err
		}
		t, err := taxcalc.ParseTable(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		want := fmt.Sprintf("fy%d_%02d.json", t.StartYear, (t.StartYear+1)%100)
		if e.Name() != want {
			return nil, fmt.Errorf("%s: a table for FY %s belongs in %s", e.Name(), t.FY, want)
		}
		out[t.StartYear] = t
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no limits tables")
	}
	return out, nil
}

// Tables returns every limits table by start year (an error when a shipped
// table is invalid: the tests and start-up checks catch it).
func Tables() (map[int]*taxcalc.Table, error) { return tables, tablesErr }

// Years lists the financial years Montra has a table for, newest first.
func Years() []int {
	out := make([]int, 0, len(tables))
	for y := range tables {
		out = append(out, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// table returns a year's table, or 422 tax_year_not_supported.
func table(year int) (*taxcalc.Table, error) {
	if tablesErr != nil {
		return nil, tablesErr
	}
	t := tables[year]
	if t == nil {
		ys := Years()
		params := map[string]string{"year": strconv.Itoa(year)}
		if len(ys) > 0 {
			params["newest"] = strconv.Itoa(ys[0])
			params["oldest"] = strconv.Itoa(ys[len(ys)-1])
		}
		return nil, apperr.Rule("tax_year_not_supported", "Montra has no limits table for this financial year yet.", params)
	}
	return t, nil
}

// DisclaimerCode is the stable code of the disclaimer text.
const DisclaimerCode = "limits_as_recorded_old_regime_check_professional"

// TaxLimitsInfo is shown on every Tax Saver screen: the year, the Act, the
// disclaimer and whether the limits table is reviewed.
type TaxLimitsInfo struct {
	FY             string `json:"fy" doc:"For example 2025-26"`
	StartYear      int    `json:"start_year" doc:"The year the financial year starts in April of"`
	From           string `json:"from" doc:"First day (YYYY-MM-DD, 1 April)"`
	To             string `json:"to" doc:"Last day (YYYY-MM-DD, 31 March)"`
	Act            string `json:"act" enum:"income_tax_act_1961,income_tax_act_2025"`
	ActLabel       string `json:"act_label" doc:"For example \"Income-tax Act, 1961\""`
	TableStatus    string `json:"table_status" enum:"reviewed,pending_review" doc:"pending_review until the owner signs the table off: show a \"pending review\" badge"`
	PendingReview  bool   `json:"pending_review" doc:"table_status is pending_review"`
	ReviewNote     string `json:"review_note,omitempty" doc:"What is still to verify (pending_review only)"`
	Source         string `json:"source" doc:"Where the limits come from"`
	Disclaimer     string `json:"disclaimer" doc:"\"Limits for FY {year} as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.\" (English; localize with disclaimer_code and fy)"`
	DisclaimerCode string `json:"disclaimer_code" enum:"limits_as_recorded_old_regime_check_professional"`
}

func limitsInfo(t *taxcalc.Table) TaxLimitsInfo {
	from, to := taxcalc.Bounds(t.StartYear)
	out := TaxLimitsInfo{FY: t.FY, StartYear: t.StartYear, From: dateStr(from), To: dateStr(to), Act: t.Act, ActLabel: t.ActLabel,
		TableStatus: t.Status, PendingReview: !t.Reviewed(), Source: t.Source, Disclaimer: taxcalc.Disclaimer(t.StartYear),
		DisclaimerCode: DisclaimerCode}
	if !t.Reviewed() {
		out.ReviewNote = t.ReviewNote
	}
	return out
}
