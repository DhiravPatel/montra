package taxsaver

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decode PNG proofs for the proof pack
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP proofs for the proof pack

	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/reports/render"
)

// PurposeExport is the file purpose of generated rent receipts and proof
// packs: stored privately, expiring, downloaded through short-lived signed
// links only.
const PurposeExport = "tax_saver_export"

// Document kinds.
const (
	KindRentReceipts = "rent_receipts"
	KindProofPack    = "proof_pack"
)

// MaxPackBytes bounds the proofs read into one proof pack.
const MaxPackBytes = 40 << 20

const maxImageSide = 1600

// TaxDocument is a generated rent-receipt set or proof pack. It has no URL
// of its own: download it with POST /tax-saver/documents/{id}/access.
type TaxDocument struct {
	ID           uuid.UUID `json:"id"`
	StartYear    int       `json:"start_year"`
	FY           string    `json:"fy"`
	Kind         string    `json:"kind" enum:"rent_receipts,proof_pack"`
	ReceiptCount int       `json:"receipt_count" doc:"Rent receipts: how many receipts the PDF holds"`
	HasCSV       bool      `json:"has_csv"`
	PDFSize      *int64    `json:"pdf_size_bytes,omitempty"`
	CSVSize      *int64    `json:"csv_size_bytes,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	Expired      bool      `json:"expired"`
	CreatedAt    time.Time `json:"created_at"`
}

// TaxDocumentList is a year's generated documents.
type TaxDocumentList struct {
	Limits    TaxLimitsInfo `json:"limits"`
	Documents []TaxDocument `json:"documents" doc:"Newest first (at most 50)"`
}

// TaxRentReceiptsInput describes the rent receipts to generate. Nothing
// here is stored except the generated PDF; the landlord's PAN is never
// asked for (its line is printed blank).
type TaxRentReceiptsInput struct {
	TenantName    string `json:"tenant_name" maxLength:"120"`
	LandlordName  string `json:"landlord_name" maxLength:"120"`
	PropertyLabel string `json:"property_label" maxLength:"200" doc:"The property's address as you want it printed"`
	MonthlyRent   string `json:"monthly_rent" doc:"INR, as a decimal string"`
	FromMonth     string `json:"from_month" doc:"YYYY-MM, inside the financial year"`
	ToMonth       string `json:"to_month" doc:"YYYY-MM, inside the financial year, not before from_month"`
	Frequency     string `json:"frequency" enum:"monthly,quarterly" doc:"One receipt per month, or one per quarter (April–June, July–September, October–December, January–March)"`
}

// TaxProofPackInput says what goes into a proof pack.
type TaxProofPackInput struct {
	IncludeProofs bool `json:"include_proofs,omitempty" doc:"Add the proof files: pictures become pages, PDFs are attached inside"`
}

// TaxDocumentAccessInput chooses the file of a document to download.
type TaxDocumentAccessInput struct {
	File string `json:"file,omitempty" enum:"pdf,csv" default:"pdf"`
}

func (s *Service) storageReady() error {
	if s.Store == nil || s.Store.Provider() == "disabled" {
		return apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is not configured in this environment.")
	}
	return nil
}

func (s *Service) retention() time.Duration {
	if s.Cfg != nil && s.Cfg.Product.Retention.ExportFiles > 0 {
		return s.Cfg.Product.Retention.ExportFiles
	}
	return 7 * 24 * time.Hour
}

// limitsMeta is the short header every document carries: the year, the
// Act and the table's status. The disclaimer and the review note are in
// aboutSection, wrapped so the PDF never cuts them off.
func limitsMeta(t *taxcalc.Table, today time.Time) []render.KV {
	info := limitsInfo(t)
	status := "reviewed"
	if !t.Reviewed() {
		status = "pending review"
	}
	return []render.KV{{Key: "Financial year", Value: "FY " + t.FY + " (" + info.From + " to " + info.To + ")"},
		{Key: "Act", Value: t.ActLabel}, {Key: "Limits table", Value: status}, {Key: "Prepared on", Value: dateStr(today)}}
}

// textWidth is how many characters fit in a full-width PDF text row.
const textWidth = 110

// aboutSection carries the disclaimer, the review note, the table's source
// and what Montra does not do, wrapped to the page width.
func aboutSection(t *taxcalc.Table) render.Section { return aboutSectionWidth(t, textWidth) }

// aboutSectionWidth is aboutSection wrapped to width runes (0: one row per
// paragraph, for the CSV, so the disclaimer is never split across cells).
func aboutSectionWidth(t *taxcalc.Table, width int) render.Section {
	paras := []string{taxcalc.Disclaimer(t.StartYear)}
	if !t.Reviewed() {
		paras = append(paras, "Limits table pending review: "+t.ReviewNote+".")
	}
	paras = append(paras, "Source: "+t.Source,
		"Montra tracks amounts against the limits it recorded. It does not compute tax or an HRA exemption and does not choose a regime.")
	sec := render.Section{Title: "About these limits", Columns: []render.Column{{Title: "", Kind: render.Text}}}
	for _, p := range paras {
		for _, line := range wrapTo(p, width) {
			sec.Rows = append(sec.Rows, []string{line})
		}
	}
	return sec
}

// wrapTo is wrap, or the whole text as one line when width is 0.
func wrapTo(s string, width int) []string {
	if width <= 0 {
		return []string{strings.Join(strings.Fields(s), " ")}
	}
	return wrap(s, width)
}

// wrap splits text into lines of at most width runes (on spaces when it
// can).
func wrap(s string, width int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		for len([]rune(w)) > width {
			r := []rune(w)
			if line != "" {
				out = append(out, line)
				line = ""
			}
			out = append(out, string(r[:width]))
			w = string(r[width:])
		}
		switch {
		case line == "":
			line = w
		case len([]rune(line))+1+len([]rune(w)) <= width:
			line += " " + w
		default:
			out = append(out, line)
			line = w
		}
	}
	if line != "" || len(out) == 0 {
		out = append(out, line)
	}
	return out
}

// wrappedRows adds label/value rows, continuing a long value on the next
// rows with an empty label.
func wrappedRows(label, value string, width int) [][]string {
	var rows [][]string
	for i, line := range wrap(value, width) {
		if i == 0 {
			rows = append(rows, []string{label, line})
		} else {
			rows = append(rows, []string{"", line})
		}
	}
	return rows
}

// ---------------------------------------------------------------- rent receipts

type receiptPeriod struct {
	from, to time.Time
	months   int
}

func parseMonth(field, s string) (time.Time, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, apperr.FieldError(field, "Use the format YYYY-MM.")
	}
	return t, nil
}

// quarterOf numbers the quarters of a financial year: April–June 0 …
// January–March 3.
func quarterOf(d time.Time) int { return (int(d.Month()) + 8) % 12 / 3 }

// periods splits from..to (first days of months) into receipt periods: one
// per month, or one per quarter of the financial year.
func periods(from, to time.Time, quarterly bool) []receiptPeriod {
	var out []receiptPeriod
	for d := from; !d.After(to); d = d.AddDate(0, 1, 0) {
		end := d.AddDate(0, 1, -1)
		if quarterly && len(out) > 0 {
			// Every month is in one financial year, so its quarter decides.
			if last := &out[len(out)-1]; quarterOf(last.from) == quarterOf(d) {
				last.to, last.months = end, last.months+1
				continue
			}
		}
		out = append(out, receiptPeriod{from: d, to: end, months: 1})
	}
	return out
}

// RentReceipts generates rent receipts for a year (idempotent per key).
func (s *Service) RentReceipts(ctx context.Context, key string, year int, in TaxRentReceiptsInput) (*TaxDocument, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	t, err := table(year)
	if err != nil {
		return nil, false, err
	}
	if err := s.storageReady(); err != nil {
		return nil, false, err
	}
	tenant, err := requiredText("body.tenant_name", in.TenantName, 120, "Enter the tenant's name.")
	if err != nil {
		return nil, false, err
	}
	landlord, err := requiredText("body.landlord_name", in.LandlordName, 120, "Enter the landlord's name.")
	if err != nil {
		return nil, false, err
	}
	property, err := requiredText("body.property_label", in.PropertyLabel, 200, "Enter the property's address.")
	if err != nil {
		return nil, false, err
	}
	rent, err := finance.ParseAmount("body.monthly_rent", in.MonthlyRent, Currency)
	if err != nil {
		return nil, false, err
	}
	from, err := parseMonth("body.from_month", in.FromMonth)
	if err != nil {
		return nil, false, err
	}
	to, err := parseMonth("body.to_month", in.ToMonth)
	if err != nil {
		return nil, false, err
	}
	if !taxcalc.InYear(year, from) || !taxcalc.InYear(year, to) {
		return nil, false, errOutsideYear(year)
	}
	if to.Before(from) {
		return nil, false, apperr.FieldError("body.to_month", "The last month cannot be before the first.")
	}
	if in.Frequency != "monthly" && in.Frequency != "quarterly" {
		return nil, false, apperr.FieldError("body.frequency", "Choose monthly or quarterly.")
	}
	ps := periods(from, to, in.Frequency == "quarterly")
	var out TaxDocument
	var replayed bool
	var stored []string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "tax_saver.rent_receipts", struct {
			Year int
			In   TaxRentReceiptsInput
		}{year, in}, func() (TaxDocument, error) {
			u, err := finance.LoadUser(ctx, tx, uid)
			if err != nil {
				return TaxDocument{}, err
			}
			today := s.today(u.Loc)
			doc := render.Document{Title: "Rent receipts, FY " + t.FY, Meta: limitsMeta(t, today), Sections: []render.Section{aboutSection(t)}}
			for i, p := range ps {
				amount := rent * int64(p.months)
				if amount/int64(p.months) != rent {
					return TaxDocument{}, apperr.FieldError("body.monthly_rent", "This amount is too large.")
				}
				sec := render.Section{
					Title:   "Rent receipt " + itoa(i+1) + " of " + itoa(len(ps)),
					Columns: []render.Column{{Title: "", Kind: render.Text}, {Title: "", Kind: render.Text}},
					Widths:  []float64{1, 3},
					Notes:   []string{"Received the rent above for the period shown. Landlord PAN is left blank: fill it in by hand."},
				}
				for _, kv := range [][2]string{{"Received from (tenant)", tenant}, {"Received by (landlord)", landlord}, {"Property", property},
					{"Rent period", dateStr(p.from) + " to " + dateStr(p.to)},
					{"Amount", "Rs " + m(amount).Amount + " (" + itoa(p.months) + " month(s) at Rs " + m(rent).Amount + ")"},
					{"Landlord PAN", "______________________ (fill in by hand)"}, {"Landlord signature", "______________________"}} {
					sec.Rows = append(sec.Rows, wrappedRows(kv[0], kv[1], 84)...)
				}
				doc.Sections = append(doc.Sections, sec)
			}
			var buf bytes.Buffer
			if err := render.PDF(&buf, doc); err != nil {
				return TaxDocument{}, err
			}
			pdfID, k, err := s.storeExport(ctx, tx, uid, "rent-receipts-fy"+t.FY+".pdf", "application/pdf", "pdf", buf.Bytes())
			if k != "" {
				stored = append(stored, k)
			}
			if err != nil {
				return TaxDocument{}, err
			}
			size := int64(buf.Len())
			d, err := s.recordDocument(ctx, tx, uid, year, KindRentReceipts, len(ps), pdfID, nil)
			if err != nil {
				return TaxDocument{}, err
			}
			d.PDFSize = &size
			return d, nil
		})
		return err
	})
	if err != nil {
		s.cleanup(ctx, stored)
		return nil, false, mapErr(err)
	}
	return &out, replayed, nil
}

// ---------------------------------------------------------------- proof pack

// ProofPack generates the proof pack of a year (idempotent per key): a PDF
// with the limits header, every category against its limit, the entries,
// the pulled sources and (when asked) the proofs, and a CSV of the same
// tables.
func (s *Service) ProofPack(ctx context.Context, key string, year int, in TaxProofPackInput) (*TaxDocument, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	t, err := table(year)
	if err != nil {
		return nil, false, err
	}
	if err := s.storageReady(); err != nil {
		return nil, false, err
	}
	var out TaxDocument
	var replayed bool
	var stored []string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "tax_saver.proof_pack", struct {
			Year int
			In   TaxProofPackInput
		}{year, in}, func() (TaxDocument, error) {
			d, keys, err := s.buildPack(ctx, tx, uid, t, in.IncludeProofs)
			stored = keys
			return d, err
		})
		return err
	})
	if err != nil {
		s.cleanup(ctx, stored)
		return nil, false, mapErr(err)
	}
	return &out, replayed, nil
}

func (s *Service) buildPack(ctx context.Context, tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table, includeProofs bool) (TaxDocument, []string, error) {
	var keys []string
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return TaxDocument{}, nil, err
	}
	today := s.today(u.Loc)
	ov, err := s.overview(ctx, tx, uid, t)
	if err != nil {
		return TaxDocument{}, nil, err
	}
	rows, err := tx.Query(ctx, `select `+entryCols+` from tax_saver_entries e where e.user_id = $1 and e.fy_start = $2 and e.removed_at is null
		order by e.category, e.entry_date, e.created_at, e.id`, uid, t.StartYear)
	if err != nil {
		return TaxDocument{}, nil, err
	}
	es, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*TaxEntry, error) { return scanEntry(r) })
	if err != nil {
		return TaxDocument{}, nil, err
	}
	if len(es) == 0 && len(ov.Sources) == 0 {
		return TaxDocument{}, nil, apperr.Rule("tax_year_empty", "Add an entry or confirm a source before exporting a proof pack.", nil)
	}
	if err := loadProofs(ctx, tx, es); err != nil {
		return TaxDocument{}, nil, err
	}
	meta := limitsMeta(t, today)
	if ov.Locked {
		meta = append(meta, render.KV{Key: "Year locked", Value: "pulled amounts as of " + ov.LockedAt.UTC().Format("2006-01-02")})
	}
	tables := packSections(t, ov, es, true)
	doc := render.Document{Title: "Tax Saver proof pack, FY " + t.FY, Meta: meta, Sections: tables}
	if includeProofs {
		if err := s.addProofs(ctx, tx, uid, es, &doc); err != nil {
			return TaxDocument{}, nil, err
		}
	}
	var buf bytes.Buffer
	if err := render.PDF(&buf, doc); err != nil {
		return TaxDocument{}, nil, err
	}
	base := "tax-saver-fy" + t.FY + "-" + today.Format("20060102")
	pdfID, k, err := s.storeExport(ctx, tx, uid, base+".pdf", "application/pdf", "pdf", buf.Bytes())
	if k != "" {
		keys = append(keys, k)
	}
	if err != nil {
		return TaxDocument{}, keys, err
	}
	var cb bytes.Buffer
	if err := render.CSV(&cb, render.Document{Title: doc.Title, Meta: meta, Sections: packSections(t, ov, es, false)}); err != nil {
		return TaxDocument{}, keys, err
	}
	csvID, k, err := s.storeExport(ctx, tx, uid, base+".csv", "text/csv", "csv", cb.Bytes())
	if k != "" {
		keys = append(keys, k)
	}
	if err != nil {
		return TaxDocument{}, keys, err
	}
	d, err := s.recordDocument(ctx, tx, uid, t.StartYear, KindProofPack, 0, pdfID, &csvID)
	if err != nil {
		return TaxDocument{}, keys, err
	}
	ps, cs := int64(buf.Len()), int64(cb.Len())
	d.PDFSize, d.CSVSize = &ps, &cs
	return d, keys, nil
}

// packSections builds the proof pack's tables. The PDF wraps long text to
// its column widths (wrapped true); the CSV keeps every value in one cell.
func packSections(t *taxcalc.Table, ov *TaxYearOverview, es []*TaxEntry, wrapped bool) []render.Section {
	descWidth, labelWidth, aboutWidth := 32, 22, textWidth
	if !wrapped {
		descWidth, labelWidth, aboutWidth = 0, 0, 0
	}
	labels := render.Section{Title: "Categories and their section references", Columns: []render.Column{{Title: "Category", Kind: render.Text},
		{Title: "Section reference (from the limits table)", Kind: render.Text}}, Widths: []float64{1, 2.6}}
	summary := render.Section{Title: "Categories against their limits (INR)", Columns: []render.Column{{Title: "Category", Kind: render.Text},
		{Title: "Limit", Kind: render.Money}, {Title: "Total", Kind: render.Money}, {Title: "Counted", Kind: render.Money},
		{Title: "Excess", Kind: render.Money}, {Title: "Remaining", Kind: render.Money}}, Widths: []float64{2.6, 1.2, 1.2, 1.2, 1.2, 1.2}}
	for _, c := range ov.Categories {
		limit, rem := "no limit", ""
		if c.Limit != nil {
			limit = c.Limit.Amount
		}
		if c.Remaining != nil {
			rem = c.Remaining.Amount
		}
		section := c.SectionLabel
		if c.FormerSection != nil {
			section += " (formerly " + *c.FormerSection + ")"
		}
		labels.Rows = append(labels.Rows, []string{categoryName(c.Category), section})
		summary.Rows = append(summary.Rows, []string{categoryName(c.Category), limit, c.Total.Amount, c.Counted.Amount, c.Excess.Amount, rem})
	}
	summary.Notes = []string{"Counted: the total up to the limit. Excess: the part beyond it.",
		"Home-loan principal counts inside investments and insurance.", "Preventive check-ups count inside health insurance."}
	entries := render.Section{Title: "Entries", Columns: []render.Column{{Title: "#", Kind: render.Number}, {Title: "Date", Kind: render.Date},
		{Title: "Category", Kind: render.Text}, {Title: "Description", Kind: render.Text}, {Title: "Amount (INR)", Kind: render.Money},
		{Title: "Ref.", Kind: render.Text}, {Title: "Proofs", Kind: render.Number}}, Widths: []float64{0.4, 1.1, 2.6, 3, 1.3, 0.8, 0.7}}
	for i, e := range es {
		desc := e.Description
		switch {
		case e.CheckupFor != nil:
			desc += " (for " + strings.ReplaceAll(*e.CheckupFor, "_", " and ") + ")"
		case e.DonationEligibility != nil:
			desc += " (" + itoa(*e.DonationEligibility) + "% eligible)"
		}
		for k, line := range wrapTo(desc, descWidth) {
			if k == 0 {
				entries.Rows = append(entries.Rows, []string{itoa(i + 1), e.Date, categoryName(e.Category), line, e.Amount.Amount,
					deref(e.ReferenceLast4), itoa(len(e.Proofs))})
			} else {
				entries.Rows = append(entries.Rows, []string{"", "", "", line, "", "", ""})
			}
		}
	}
	sources := render.Section{Title: "Pulled from Loans and Investments", Columns: []render.Column{{Title: "Source", Kind: render.Text},
		{Title: "Figure", Kind: render.Text}, {Title: "Category", Kind: render.Text}, {Title: "Amount", Kind: render.Money},
		{Title: "Currency", Kind: render.Text}, {Title: "Status", Kind: render.Text}}, Widths: []float64{2, 1.3, 2.6, 1.2, 0.8, 1.6}}
	for _, src := range ov.Sources {
		for _, l := range src.Lines {
			status := src.Status
			if src.Reason != nil {
				status += ", not INR"
			}
			for k, line := range wrapTo(src.Label, labelWidth) {
				if k == 0 {
					sources.Rows = append(sources.Rows, []string{line, strings.ReplaceAll(l.Part, "_", " "), categoryName(l.Category), l.Amount.Amount,
						l.Amount.Currency, status})
				} else {
					sources.Rows = append(sources.Rows, []string{line, "", "", "", "", ""})
				}
			}
		}
	}
	sources.Notes = []string{"Only confirmed sources in INR count.", "Loan figures: interest and principal paid in the year, as Loans records them."}
	return []render.Section{aboutSectionWidth(t, aboutWidth), labels, summary, entries, sources}
}

// addProofs adds every entry's proofs: pictures become pages, anything else
// (a PDF) is attached inside the pack.
func (s *Service) addProofs(ctx context.Context, tx pgx.Tx, uid uuid.UUID, es []*TaxEntry, doc *render.Document) error {
	var list [][]string
	var total int64
	for i, e := range es {
		for k, p := range e.Proofs {
			if p.Status != "ready" {
				continue
			}
			if p.SizeBytes != nil {
				total += *p.SizeBytes
			}
			if total > MaxPackBytes {
				return apperr.Rule("tax_pack_too_large", "The proofs are too large for one proof pack (40 MB). Export it without proofs.",
					map[string]string{"max_mb": "40"})
			}
			data, _, err := s.Files.ReadOwned(ctx, tx, p.FileID, uid, PurposeProof, MaxPackBytes)
			if err != nil {
				return err
			}
			caption := "Proof for entry " + itoa(i+1)
			if len(e.Proofs) > 1 {
				caption += " (" + itoa(k+1) + ")"
			}
			if im, ok := jpegPage(data, caption); ok {
				doc.Images = append(doc.Images, im)
				list = append(list, []string{itoa(i + 1), caption, "Page"})
				continue
			}
			name := "proof-" + itoa(i+1) + "-" + itoa(k+1) + extFor(deref(p.ContentType), deref(p.Name))
			doc.Attachments = append(doc.Attachments, render.Attachment{Name: name, MIME: deref(p.ContentType), Data: data})
			list = append(list, []string{itoa(i + 1), caption, "Attached file " + name})
		}
	}
	if len(list) == 0 {
		return apperr.Rule("tax_pack_no_proofs", "No entry has a proof yet. Attach proofs, or export without them.", nil)
	}
	doc.Sections = append(doc.Sections, render.Section{Title: "Proofs in this pack", Columns: []render.Column{{Title: "Entry", Kind: render.Number},
		{Title: "Document", Kind: render.Text}, {Title: "Where", Kind: render.Text}}, Rows: list,
		Notes: []string{"Pictures follow as pages. Attached files open from your PDF viewer's attachments panel."}})
	return nil
}

// ---------------------------------------------------------------- storage

func (s *Service) recordDocument(ctx context.Context, tx pgx.Tx, uid uuid.UUID, year int, kind string, receipts int, pdf uuid.UUID, csv *uuid.UUID) (TaxDocument, error) {
	id := uuid.New()
	now := s.now()
	expires := now.Add(s.retention())
	if _, err := tx.Exec(ctx, `insert into tax_saver_documents (id, user_id, fy_start, kind, receipt_count, pdf_file_id, csv_file_id, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`, id, uid, year, kind, receipts, pdf, csv, expires); err != nil {
		return TaxDocument{}, err
	}
	if err := ensureSettings(ctx, tx, uid); err != nil {
		return TaxDocument{}, err
	}
	if err := s.audit(ctx, tx, uid, "tax_saver_document", &id, "created", map[string]any{"fy_start": year, "kind": kind, "receipts": receipts}); err != nil {
		return TaxDocument{}, err
	}
	return TaxDocument{ID: id, StartYear: year, FY: taxcalc.FYLabel(year), Kind: kind, ReceiptCount: receipts, HasCSV: csv != nil, ExpiresAt: expires,
		CreatedAt: now}, nil
}

// storeExport writes a generated file privately (exports area, expiring)
// and records it as the caller's ready file. It returns the storage key so
// a failed transaction can remove the object.
func (s *Service) storeExport(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name, mime, ext string, data []byte) (uuid.UUID, string, error) {
	tmp, err := os.CreateTemp("", "montra-tax-*")
	if err != nil {
		return uuid.Nil, "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return uuid.Nil, "", err
	}
	if err := tmp.Close(); err != nil {
		return uuid.Nil, "", err
	}
	key := storage.NewKey()
	if err := s.Store.Put(ctx, storage.AreaExports, key, tmp.Name(), mime); err != nil {
		return uuid.Nil, "", apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is temporarily unavailable.").WithCause(err)
	}
	expires := s.now().Add(s.retention())
	var id uuid.UUID
	err = tx.QueryRow(ctx, `insert into files (owner_user_id, storage_area, provider, bucket, object_key, purpose, original_filename, detected_mime,
		extension, size_bytes, status, retention_until, scan_status) values ($1,'exports',$2,$3,$4,$5,$6,$7,$8,$9,'ready',$10,'skipped') returning id`,
		uid, s.Store.Provider(), s.Store.Bucket(storage.AreaExports), key, PurposeExport, name, mime, ext, len(data), expires).Scan(&id)
	return id, key, err
}

func (s *Service) cleanup(ctx context.Context, keys []string) {
	for _, k := range keys {
		if err := s.Store.Delete(ctx, storage.AreaExports, k); err != nil && !errors.Is(err, storage.ErrNotFound) {
			slog.WarnContext(ctx, "could not remove an unused tax saver file", slog.String("error_code", "tax_saver_cleanup_failed"))
		}
	}
}

// ListDocuments lists a year's generated documents.
func (s *Service) ListDocuments(ctx context.Context, year int) (*TaxDocumentList, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	t, err := table(year)
	if err != nil {
		return nil, err
	}
	out := &TaxDocumentList{Limits: limitsInfo(t), Documents: []TaxDocument{}}
	now := s.now()
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select d.id, d.fy_start, d.kind, d.receipt_count, d.csv_file_id is not null, pf.size_bytes, cf.size_bytes,
			d.expires_at, d.created_at, d.pdf_file_id is null from tax_saver_documents d left join files pf on pf.id = d.pdf_file_id
			left join files cf on cf.id = d.csv_file_id where d.user_id = $1 and d.fy_start = $2 order by d.created_at desc limit 50`, uid, year)
		if err != nil {
			return err
		}
		out.Documents, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (TaxDocument, error) {
			var d TaxDocument
			var fy int16
			var gone bool
			err := r.Scan(&d.ID, &fy, &d.Kind, &d.ReceiptCount, &d.HasCSV, &d.PDFSize, &d.CSVSize, &d.ExpiresAt, &d.CreatedAt, &gone)
			d.StartYear, d.FY = int(fy), taxcalc.FYLabel(int(fy))
			d.Expired = !now.Before(d.ExpiresAt) || gone
			return d, err
		})
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	if out.Documents == nil {
		out.Documents = []TaxDocument{}
	}
	return out, nil
}

// DocumentAccess issues a short-lived signed download link for a
// document's PDF or CSV (yours only; 410 once expired; 404 for anyone else
// and for a CSV that does not exist).
func (s *Service) DocumentAccess(ctx context.Context, id uuid.UUID, in TaxDocumentAccessInput) (*files.Access, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var pdf, csv *uuid.UUID
	var expires time.Time
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select pdf_file_id, csv_file_id, expires_at from tax_saver_documents where id = $1 and user_id = $2`, id, uid).
			Scan(&pdf, &csv, &expires)
		if database.IsNoRows(err) {
			return apperr.NotFound("tax saver document")
		}
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	file := pdf
	if in.File == "csv" {
		if csv == nil {
			return nil, apperr.NotFound("tax saver document file")
		}
		file = csv
	}
	if file == nil || !s.now().Before(expires) {
		return nil, apperr.New(apperr.CodeGone, 410, "This document has expired. Generate it again.")
	}
	return s.Files.IssueAccess(ctx, *file, "")
}

// ---------------------------------------------------------------- helpers

var categoryNames = map[string]string{
	taxcalc.InvestmentsAndInsurance: "Investments and insurance",
	taxcalc.HomeLoanPrincipal:       "Home-loan principal",
	taxcalc.NPSAdditional:           "NPS (additional)",
	taxcalc.HealthSelfFamily:        "Health ins.: self & family",
	taxcalc.HealthParents:           "Health ins.: parents",
	taxcalc.PreventiveCheckup:       "Preventive check-up",
	taxcalc.EducationLoanInterest:   "Education-loan interest",
	taxcalc.HomeLoanInterest:        "Home-loan int. (self-occ.)",
	taxcalc.SavingsInterest:         "Savings interest",
	taxcalc.Donations:               "Donations",
	taxcalc.RentPaid:                "Rent paid",
}

func categoryName(c string) string {
	if n, ok := categoryNames[c]; ok {
		return n
	}
	return c
}

// jpegPage decodes an image (JPEG, PNG or WebP) and re-encodes it as a
// baseline RGB JPEG no larger than maxImageSide (metadata is not carried
// over). Anything else (a PDF, HEIC) is not a page.
func jpegPage(data []byte, caption string) (render.Image, bool) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return render.Image{}, false
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return render.Image{}, false
	}
	if w > maxImageSide || h > maxImageSide {
		if w >= h {
			h, w = max(1, h*maxImageSide/w), maxImageSide
		} else {
			w, h = max(1, w*maxImageSide/h), maxImageSide
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}); err != nil {
		return render.Image{}, false
	}
	return render.Image{Caption: caption, JPEG: out.Bytes(), Width: w, Height: h}, true
}

func extFor(mime, name string) string {
	switch mime {
	case "application/pdf":
		return ".pdf"
	case "image/heic":
		return ".heic"
	}
	if i := strings.LastIndex(name, "."); i >= 0 && len(name)-i <= 6 {
		return strings.ToLower(name[i:])
	}
	return ""
}
