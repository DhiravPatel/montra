package giftregister

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/reports/render"
)

// Export renders the register, or one event, as CSV or PDF with the
// existing report renderer (formula-safe CSV cells, escaped PDF text).
// Amounts stay per currency; items are marked estimated.
func (s *Service) Export(ctx context.Context, registerID, eventID *uuid.UUID, format string) ([]byte, string, string, error) {
	if format != "csv" && format != "pdf" {
		return nil, "", "", apperr.FieldError("query.format", "Choose csv or pdf.")
	}
	var doc render.Document
	var name string
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		t, u, err := today(ctx, tx, me, s.now())
		if err != nil {
			return err
		}
		var r *register
		var ev *eventRow
		where := `g.register_id = $1 order by g.gift_date desc, g.created_at desc limit 5001`
		var args []any
		if eventID != nil {
			if ev, r, err = loadEvent(ctx, tx, *eventID, t, false); err != nil {
				return err
			}
			where, args = `g.event_id = $1 order by g.envelope_number nulls last, g.created_at limit 5001`, []any{ev.ID}
		} else {
			if r, err = resolve(ctx, tx, me, registerID); err != nil {
				return err
			}
			args = []any{r.ID}
		}
		p := newPeople(me, r)
		if err := p.load(ctx, tx); err != nil {
			return err
		}
		gifts, err := queryGifts(ctx, tx, where, args...)
		if err != nil {
			return err
		}
		if len(gifts) > MaxGifts {
			gifts = gifts[:MaxGifts]
		}
		doc = render.Document{Title: "Gift register", Meta: []render.KV{
			{Key: "Exported", Value: s.now().In(u.Loc).Format("2006-01-02 15:04")},
			{Key: "Note", Value: Notice},
			{Key: "Currencies", Value: "Amounts in different currencies are never added together. Items show their estimated value."},
			{Key: "Voided", Value: "Voided entries are listed for the record and left out of the totals."},
		}}
		name = "gift-register"
		if ev != nil {
			doc.Title = ev.Title + " - gifts"
			doc.Meta = append(doc.Meta, render.KV{Key: "Event", Value: ev.Title + " (" + strings.ReplaceAll(ev.EventType, "_", " ") + ", " + ev.EventDate + ")"})
			name = slug(ev.Title) + "-gifts"
		}
		rows := make([][]string, 0, len(gifts))
		var calc []giftcalc.Gift
		for _, x := range gifts {
			g := x.dto(p)
			event, etype := "", ""
			if g.Event != nil {
				event, etype = g.Event.Title, strings.ReplaceAll(g.Event.EventType, "_", " ")
			}
			item, note, env, est := "", "", "", "no"
			if g.ItemName != nil {
				item = *g.ItemName
			}
			if g.Note != nil {
				note = *g.Note
			}
			if g.EnvelopeNumber != nil {
				env = strconv.Itoa(int(*g.EnvelopeNumber))
			}
			if g.Estimated {
				est = "estimated"
			}
			status := "counted"
			if g.Voided {
				status = "voided"
			}
			rows = append(rows, []string{g.GiftDate, g.Direction, g.Family.Name, event, etype, g.Kind, item, g.Amount.Amount, g.Amount.Currency, est, env,
				addedByText(g.AddedBy), note, status})
			if x.live() {
				calc = append(calc, x.calc())
			}
		}
		doc.Sections = append(doc.Sections, render.Section{Title: "Gifts", Columns: []render.Column{
			{Title: "Date", Kind: render.Date}, {Title: "Direction", Kind: render.Text}, {Title: "Family", Kind: render.Text},
			{Title: "Event", Kind: render.Text}, {Title: "Event type", Kind: render.Text}, {Title: "Kind", Kind: render.Text},
			{Title: "Item", Kind: render.Text}, {Title: "Amount", Kind: render.Money}, {Title: "Currency", Kind: render.Text},
			{Title: "Value", Kind: render.Text}, {Title: "Envelope", Kind: render.Text}, {Title: "Added by", Kind: render.Text},
			{Title: "Note", Kind: render.Text}, {Title: "Status", Kind: render.Text}}, Rows: rows})
		tot, err := giftcalc.Reciprocity(calc)
		if err != nil {
			return err
		}
		trows := make([][]string, 0, len(tot))
		for _, x := range totalsDTO(tot) {
			trows = append(trows, []string{x.Currency, x.Given.Cash.Amount, x.Given.ItemsEstimated.Amount, strconv.Itoa(x.Given.Count),
				x.Received.Cash.Amount, x.Received.ItemsEstimated.Amount, strconv.Itoa(x.Received.Count)})
		}
		doc.Sections = append(doc.Sections, render.Section{Title: "Totals by currency", Columns: []render.Column{
			{Title: "Currency", Kind: render.Text}, {Title: "Given (cash)", Kind: render.Money}, {Title: "Given (items, estimated)", Kind: render.Money},
			{Title: "Given (count)", Kind: render.Number}, {Title: "Received (cash)", Kind: render.Money},
			{Title: "Received (items, estimated)", Kind: render.Money}, {Title: "Received (count)", Kind: render.Number}}, Rows: trows})
		if ev != nil && ev.Side == SideOurs {
			counts, err := loadCounts(ctx, tx, p, ev.ID)
			if err != nil {
				return err
			}
			if len(counts) > 0 {
				crows := make([][]string, 0, len(counts))
				for _, c := range counts {
					dep := "no"
					if c.Deposited {
						dep = "yes"
					}
					crows = append(crows, []string{c.Currency, strconv.Itoa(c.EntriesCount), c.Entries.Amount, c.Counted.Amount, c.Difference.Amount, dep})
				}
				doc.Sections = append(doc.Sections, render.Section{Title: "Envelope count", Columns: []render.Column{
					{Title: "Currency", Kind: render.Text}, {Title: "Entries", Kind: render.Number}, {Title: "Entered cash", Kind: render.Money},
					{Title: "Counted cash", Kind: render.Money}, {Title: "Difference", Kind: render.Money}, {Title: "Deposited", Kind: render.Text}},
					Rows: crows})
			}
		}
		if format == "pdf" && doc.Rows() > render.MaxPDFRows {
			return apperr.Rule("pdf_too_large", "Too many rows for a PDF. Choose CSV.", map[string]string{"max_rows": strconv.Itoa(render.MaxPDFRows)})
		}
		name += "-" + dateStr(t)
		return nil
	})
	if err != nil {
		return nil, "", "", err
	}
	var buf bytes.Buffer
	ctype := "text/csv; charset=utf-8"
	if format == "pdf" {
		ctype = "application/pdf"
		err = render.PDF(&buf, doc)
	} else {
		err = render.CSV(&buf, doc)
	}
	if err != nil {
		return nil, "", "", err
	}
	return buf.Bytes(), name + "." + format, ctype, nil
}

func addedByText(a GiftAddedBy) string {
	switch a.Kind {
	case "you":
		return "you"
	case "former_editor":
		return "a former editor"
	}
	if a.DisplayName != nil {
		return *a.DisplayName
	}
	return strings.ReplaceAll(a.Kind, "_", "-")
}

// slug is a lower-case ASCII file name part.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "event"
	}
	return out
}
