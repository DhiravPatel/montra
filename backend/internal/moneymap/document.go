package moneymap

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/reports/render"
)

// MoneyMapDocItem is one item of a snapshot section: the person's fields
// and, for pulled items, the record as it was when the snapshot was taken.
type MoneyMapDocItem struct {
	SourceType *string        `json:"source_type,omitempty" enum:"account,bill,subscription,recurring_rule,owned_item,iou,loan,holding,policy"`
	Fields     MoneyMapFields `json:"fields"`
	Record     *MoneyMapLive  `json:"record,omitempty"`
}

// MoneyMapDocSection is one permitted section.
type MoneyMapDocSection struct {
	Key    string            `json:"key" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
	Items  []MoneyMapDocItem `json:"items"`
	Letter *string           `json:"letter,omitempty" doc:"The letter (section letter)"`
	Masked bool              `json:"masked" doc:"Some text in this section looked like a full number, a password or an ID and is shown masked"`
}

// MoneyMapDocument is exactly what a contact sees: a read-only copy of the
// sections chosen for them. Previews are built live; snapshots are the
// copy taken at release (or when shared now).
type MoneyMapDocument struct {
	OwnerName  string               `json:"owner_name"`
	Kind       string               `json:"kind" enum:"preview,release,manual" doc:"manual: shared now by the person"`
	SnapshotAt time.Time            `json:"snapshot_at" doc:"\"Snapshot as of {date}\""`
	Sections   []MoneyMapDocSection `json:"sections"`
	Disclaimer string               `json:"disclaimer"`
	Masked     bool                 `json:"masked" doc:"Some text looked like a full account, card, policy or identity number, a password or a login ID and is shown masked (a number keeps its last 4 characters, e.g. \"SBI ••••8901\"). Usually the name of a record pulled from Montra: rename it there, or edit the entry. The preview tells the owner."`
}

// buildDocument reads the owner's map and live records inside an RLS
// transaction of the owner and keeps the given sections (only the ones
// marked relevant). Pulled records that are no longer available are left
// out.
func (s *Service) buildDocument(ctx context.Context, tx pgx.Tx, uid uuid.UUID, sections []string, kind string, at time.Time) (*MoneyMapDocument, error) {
	m, err := loadMap(ctx, tx, uid, false)
	if err != nil {
		return nil, err
	}
	name, err := ownerName(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	doc := &MoneyMapDocument{OwnerName: name, Kind: kind, SnapshotAt: at, Sections: []MoneyMapDocSection{}, Disclaimer: Disclaimer}
	allowed := map[string]bool{}
	for _, k := range sections {
		allowed[k] = true
	}
	entries, err := s.loadEntries(ctx, tx, uid, "")
	if err != nil {
		return nil, err
	}
	auto, err := s.automatic(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, k := range mm.Sections {
		if !allowed[k] || !m.relevant(k) {
			continue
		}
		sec := MoneyMapDocSection{Key: k, Items: []MoneyMapDocItem{}}
		if k == mm.SecLetter {
			if sec.Letter, err = s.letterText(uid, m); err != nil {
				return nil, err
			}
			doc.Sections = append(doc.Sections, sec)
			continue
		}
		for _, e := range entries {
			if e.Section != k || (e.Live != nil && !e.Live.Available) {
				continue
			}
			sec.Items = append(sec.Items, MoneyMapDocItem{SourceType: e.SourceType, Fields: e.Fields, Record: e.Live})
		}
		for _, r := range auto[k] {
			rec := r
			sec.Items = append(sec.Items, MoneyMapDocItem{SourceType: ptr(r.Kind), Record: &rec})
		}
		doc.Sections = append(doc.Sections, sec)
	}
	maskDocument(doc)
	return doc, nil
}

// maskDocument hides in a copy everything the secret check refuses (spec
// §8.2), whatever its source: names and labels of records pulled from
// Montra (accounts, bills, subscriptions, recurring rules, owned items,
// IOUs, loans, holdings), which are not checked when they are saved there, and text saved
// before the check was tightened. Numbers keep their last 4 characters
// ("SBI 30012345678901" -> "SBI ••••8901"). Previews, snapshots and PDFs
// all go through it (stored snapshots again when they are read: flags
// already set at the copy are kept), and Masked tells the owner's preview
// that something was hidden.
func maskDocument(doc *MoneyMapDocument) {
	for i := range doc.Sections {
		sec := &doc.Sections[i]
		text := func(p *string) {
			if p == nil {
				return
			}
			if v, masked := mm.Mask(*p); masked {
				*p, sec.Masked = v, true
			}
		}
		text(sec.Letter)
		for j := range sec.Items {
			f := &sec.Items[j].Fields
			for _, p := range []*string{f.Label, f.Institution, f.Branch, f.Last4, f.Nominee, f.SumAssured, f.Location, f.Frequency, f.Note,
				f.Email} {
				text(p)
			}
			// A phone number is shown as typed while it is still a phone number
			// under today's rule (Phone); anything else is masked like text.
			if f.Phone != nil && !mm.Phone(*f.Phone) {
				if v, masked := mm.Mask(*f.Phone); masked {
					*f.Phone, sec.Masked = v, true
				}
			}
			if r := sec.Items[j].Record; r != nil {
				text(&r.Name)
				text(r.Detail)
				text(r.LastDigits)
			}
		}
		doc.Masked = doc.Masked || sec.Masked
	}
}

var sectionTitles = map[string]string{
	mm.SecAccounts: "Accounts", mm.SecInsurance: "Insurance", mm.SecInvestments: "Investments", mm.SecLiabilities: "Loans and liabilities",
	mm.SecOwedToMe: "Money owed to me", mm.SecRecurring: "Recurring commitments", mm.SecValuables: "Valuables and documents",
	mm.SecPeople: "People to contact", mm.SecLetter: "A letter",
}

func val(p *string) string {
	if p == nil {
		return ""
	}
	return strings.ReplaceAll(*p, "_", " ")
}

func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " - ")
}

// pdf renders a snapshot for a contact, watermarked with their name and
// the download date on every page.
func pdf(doc *MoneyMapDocument, contactName string, downloadedAt time.Time) ([]byte, error) {
	mark := fmt.Sprintf("For %s - %s", contactName, downloadedAt.UTC().Format("2006-01-02"))
	d := render.Document{Title: doc.OwnerName + "'s Money Map", Watermark: mark, Meta: []render.KV{
		{Key: "Snapshot as of", Value: doc.SnapshotAt.UTC().Format("2006-01-02")},
		{Key: "Prepared for", Value: contactName},
		{Key: "Downloaded", Value: downloadedAt.UTC().Format("2006-01-02 15:04 MST")},
		{Key: "Note", Value: doc.Disclaimer},
	}}
	cols := []render.Column{{Title: "Item", Kind: render.Text}, {Title: "Details", Kind: render.Text}, {Title: "Note", Kind: render.Text}}
	// Details carry the most (a value with its date, a maturity, a decision):
	// they get the widest column.
	widths := []float64{1, 1.6, 1}
	for _, sec := range doc.Sections {
		rs := render.Section{Title: sectionTitles[sec.Key], Columns: cols, Widths: widths}
		if sec.Key == mm.SecLetter {
			rs.Columns = []render.Column{{Title: "Letter", Kind: render.Text}}
			if sec.Letter != nil {
				for _, line := range strings.Split(*sec.Letter, "\n") {
					rs.Rows = append(rs.Rows, []string{line})
				}
			}
			d.Sections = append(d.Sections, rs)
			continue
		}
		for _, it := range sec.Items {
			f := it.Fields
			title := join(val(f.Label), val(f.Type), val(f.Role))
			// The decision (Continue, Cancel, Decide later) leads the line: a long
			// line is clipped to the column.
			decision := labelled("Decision", f.Decision)
			details := join(val(f.Institution), val(f.Branch), lastDigits(f.Last4), labelled("Nominee", f.Nominee),
				labelled("Sum assured", f.SumAssured), labelled("Renews", f.RenewalOn), labelled("Kept at", f.Location), val(f.Phone),
				val(f.Email), val(f.Frequency))
			if r := it.Record; r != nil {
				title = join(r.Name, title)
				amount := ""
				if r.Amount != nil {
					amount = r.Amount.Amount + " " + r.Amount.Currency
				}
				switch r.Kind {
				case SrcHolding:
					// The type names the item; the value and its basis lead the
					// details, which are clipped to the column.
					title = join(r.Name, holdingType(r.HoldingType))
					details = join(holdingValue(r, amount), val(r.Detail), labelled("Matures", r.MaturesOn), details)
				case SrcPolicy:
					// Label, kind and insurer only: never a policy number.
					title = join(r.Name, policyKind(r.PolicyKind))
					details = join(val(r.Detail), details)
				default:
					details = join(val(r.Detail), val(r.AccountType), labelled("Loan type", r.LoanType), lastDigits(r.LastDigits), amount,
						val(r.Frequency), labelled("Next", r.NextDate), val(r.Direction), details)
				}
			}
			details = join(decision, details)
			rs.Rows = append(rs.Rows, []string{title, details, val(f.Note)})
		}
		if len(rs.Rows) == 0 {
			rs.Notes = []string{"Nothing in this section."}
		}
		d.Sections = append(d.Sections, rs)
	}
	var buf bytes.Buffer
	if err := render.PDF(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// policyKinds names insurance policy kinds in the PDF.
var policyKinds = map[string]string{"term_life": "Term life", "savings_life": "Savings-linked life", "health": "Health",
	"personal_accident": "Personal accident", "critical_illness": "Critical illness", "motor": "Motor", "home": "Home", "travel": "Travel",
	"other": "Other"}

func policyKind(p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	if t, ok := policyKinds[*p]; ok {
		return t
	}
	return val(p)
}

// holdingTypes names holding types in the PDF.
var holdingTypes = map[string]string{"fd": "Fixed deposit", "rd": "Recurring deposit", "ppf": "PPF", "epf": "EPF", "nps": "NPS",
	"mutual_fund": "Mutual fund", "stock": "Stocks", "gold": "Gold", "real_estate": "Real estate", "other": "Other"}

func holdingType(p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	if t, ok := holdingTypes[*p]; ok {
		return t
	}
	return val(p)
}

// holdingValue prints a holding's value with its basis: "1250.00 INR as
// of 2026-11-01" (" (stale)" when older than 90 days) or "… at cost".
func holdingValue(r *MoneyMapLive, amount string) string {
	if amount == "" {
		return ""
	}
	if r.ValueBasis != nil && *r.ValueBasis == "cost" {
		return amount + " at cost"
	}
	out := amount
	if r.ValueAsOf != nil {
		out += " as of " + *r.ValueAsOf
	}
	if r.ValueStale {
		out += " (stale)"
	}
	return out
}

func lastDigits(p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	return "ending " + *p
}

func labelled(label string, p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	return label + ": " + val(p)
}
