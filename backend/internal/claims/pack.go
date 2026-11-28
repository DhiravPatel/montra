package claims

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decode PNG receipts for the PDF
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP receipts for the PDF

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/reports/render"
)

// Claim pack parts the person can tick. The summary table (each expense's
// date and amounts, the rate of an expense in another currency, approved
// amounts once approved) and the claim's totals head every pack.
const (
	PartReceipts     = "receipts"     // receipt pages and attachments: pictures become pages, PDFs are attached inside
	PartCategories   = "categories"   // each expense's category (a column)
	PartDescriptions = "descriptions" // each expense's description and merchant (a column)
	PartNotes        = "notes"        // the claim's notes
	PartCSV          = "csv"          // the summary table as a separate CSV file as well
)

var packParts = []string{PartReceipts, PartCategories, PartDescriptions, PartNotes, PartCSV}

// PurposeClaimPack is the file purpose of generated claim packs (shared
// with Things I Own's claim packs): stored privately, expiring, downloaded
// through short-lived signed links only.
const PurposeClaimPack = "claim_pack"

// MaxPackBytes bounds the receipts read into one claim pack.
const MaxPackBytes = 40 << 20

const maxImageSide = 1600

// ClaimPackDTO is a generated claim pack. It has no URL of its own:
// download it with POST /claims/{id}/packs/{pack_id}/access.
type ClaimPackDTO struct {
	ID        uuid.UUID `json:"id"`
	Parts     []string  `json:"parts" enum:"receipts,categories,descriptions,notes,csv" doc:"Exactly what you ticked (the summary table is always there)"`
	HasCSV    bool      `json:"has_csv"`
	PDFSize   *int64    `json:"pdf_size_bytes,omitempty"`
	CSVSize   *int64    `json:"csv_size_bytes,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	Expired   bool      `json:"expired"`
	CreatedAt time.Time `json:"created_at"`
}

// ClaimPackInput says what goes into a claim pack.
type ClaimPackInput struct {
	Parts []string `json:"parts" maxItems:"5" enum:"receipts,categories,descriptions,notes,csv" doc:"Only these parts are included; none = the summary table alone"`
}

// ClaimPackAccessInput chooses the file of a pack to download.
type ClaimPackAccessInput struct {
	File string `json:"file,omitempty" enum:"pdf,csv" default:"pdf"`
}

func loadPacks(ctx context.Context, tx pgx.Tx, claimID uuid.UUID, now time.Time) ([]ClaimPackDTO, error) {
	rows, err := tx.Query(ctx, `select p.id, p.parts, p.csv_file_id is not null, pf.size_bytes, cf.size_bytes, p.expires_at, p.created_at,
		p.pdf_file_id is null from reimbursement_claim_packs p left join files pf on pf.id = p.pdf_file_id left join files cf on cf.id = p.csv_file_id
		where p.claim_id = $1 order by p.created_at desc limit 50`, claimID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimPackDTO, error) {
		var p ClaimPackDTO
		var gone bool
		err := r.Scan(&p.ID, &p.Parts, &p.HasCSV, &p.PDFSize, &p.CSVSize, &p.ExpiresAt, &p.CreatedAt, &gone)
		p.Expired = !now.Before(p.ExpiresAt) || gone
		return p, err
	})
	if out == nil {
		out = []ClaimPackDTO{}
	}
	return out, err
}

// CreatePack builds the claim pack (idempotent per key): a PDF with the
// summary table plus only the ticked parts, and a CSV when ticked. Both are
// stored privately and expire like other exports.
func (s *Service) CreatePack(ctx context.Context, key string, id uuid.UUID, in ClaimPackInput) (*ClaimPackDTO, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	if s.Store == nil || s.Store.Provider() == "disabled" {
		return nil, false, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is not configured in this environment.")
	}
	tick := map[string]bool{}
	for _, p := range in.Parts {
		ok := false
		for _, k := range packParts {
			ok = ok || k == p
		}
		if !ok {
			return nil, false, apperr.FieldError("body.parts", "Unknown part: "+p+".")
		}
		tick[p] = true
	}
	var out ClaimPackDTO
	var replayed bool
	var stored []string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "claims.pack", struct {
			ID uuid.UUID
			In ClaimPackInput
		}{id, in}, func() (ClaimPackDTO, error) {
			pack, keys, err := s.buildPack(ctx, tx, uid, id, tick)
			stored = keys
			return pack, err
		})
		return err
	})
	if err != nil {
		for _, k := range stored {
			if derr := s.Store.Delete(ctx, storage.AreaExports, k); derr != nil && !errors.Is(derr, storage.ErrNotFound) {
				slog.WarnContext(ctx, "could not remove an unused claim pack file", slog.String("error_code", "claim_pack_cleanup_failed"))
			}
		}
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

type packFile struct {
	fileID        uuid.UUID
	purpose, mime string
	name          string
	size          int64
	item          int
}

func (s *Service) buildPack(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, tick map[string]bool) (ClaimPackDTO, []string, error) {
	var keys []string
	c, err := loadClaim(ctx, tx, uid, id, true)
	if err != nil {
		return ClaimPackDTO{}, nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return ClaimPackDTO{}, nil, err
	}
	today := s.today(u.Loc)
	items, err := loadItems(ctx, tx, c.ID)
	if err != nil {
		return ClaimPackDTO{}, nil, err
	}
	// The pack lists what the claim holds now: rejected items are shown
	// (with their decision) once the claim is approved; a draft or a
	// cancelled claim lists what it held.
	if len(items) == 0 {
		return ClaimPackDTO{}, nil, apperr.Rule("claim_empty", "Add at least one expense before exporting a claim pack.", nil)
	}
	pays, err := loadPayments(ctx, tx, c.ID)
	if err != nil {
		return ClaimPackDTO{}, nil, err
	}
	tot, err := claimcalc.Compute(c.Status, domainItems(items, c.Currency), livePayments(pays), c.WrittenOff)
	if err != nil {
		return ClaimPackDTO{}, nil, err
	}
	decided := c.Status == claimcalc.StatusApproved || c.Status == claimcalc.StatusPaid || c.Status == claimcalc.StatusClosed
	fx := false
	for _, it := range items {
		fx = fx || it.Rate != nil
	}
	summary := render.Section{Title: "Expenses", Columns: []render.Column{{Title: "#", Kind: render.Number}, {Title: "Date", Kind: render.Date}}}
	if tick[PartDescriptions] {
		summary.Columns = append(summary.Columns, render.Column{Title: "Description", Kind: render.Text})
	}
	if tick[PartCategories] {
		summary.Columns = append(summary.Columns, render.Column{Title: "Category", Kind: render.Text})
	}
	summary.Columns = append(summary.Columns, render.Column{Title: "Amount", Kind: render.Money}, render.Column{Title: "Currency", Kind: render.Text})
	if fx {
		summary.Columns = append(summary.Columns, render.Column{Title: "Rate", Kind: render.Number})
	}
	summary.Columns = append(summary.Columns, render.Column{Title: "Claimed (" + c.Currency + ")", Kind: render.Money})
	if decided {
		summary.Columns = append(summary.Columns, render.Column{Title: "Decision", Kind: render.Text},
			render.Column{Title: "Approved (" + c.Currency + ")", Kind: render.Money})
	}
	for i, it := range items {
		row := []string{itoa(i + 1), dateStr(it.SpentOn)}
		if tick[PartDescriptions] {
			parts := []string{}
			if it.Description != nil {
				parts = append(parts, *it.Description)
			}
			if it.Merchant != nil {
				parts = append(parts, *it.Merchant)
			}
			row = append(row, strings.Join(parts, " · "))
		}
		if tick[PartCategories] {
			row = append(row, it.CategoryName)
		}
		row = append(row, apitypes.M(it.ExpenseMinor, it.ExpenseCurrency).Amount, it.ExpenseCurrency)
		if fx {
			r := ""
			if it.Rate != nil {
				r = *it.Rate
			}
			row = append(row, r)
		}
		row = append(row, apitypes.M(it.ClaimMinor, c.Currency).Amount)
		if decided {
			approved := ""
			if it.Approved != nil && it.Decision == claimcalc.DecisionApproved {
				approved = apitypes.M(*it.Approved, c.Currency).Amount
			}
			row = append(row, it.Decision, approved)
		}
		summary.Rows = append(summary.Rows, row)
	}
	if fx {
		summary.Notes = append(summary.Notes, "Rate: "+c.Currency+" per one unit of the expense's currency, as entered when it was added. Claimed amounts are rounded half away from zero.")
	}
	totals := render.Section{Title: "Totals (" + c.Currency + ")", Columns: []render.Column{{Title: "Figure", Kind: render.Text},
		{Title: "Amount", Kind: render.Money}}}
	totals.Rows = append(totals.Rows, []string{"Claimed", apitypes.M(tot.Claimed, c.Currency).Amount})
	if decided {
		totals.Rows = append(totals.Rows, []string{"Approved", apitypes.M(tot.Approved, c.Currency).Amount},
			[]string{"Paid", apitypes.M(tot.Paid, c.Currency).Amount}, []string{"Outstanding (approved − paid)", apitypes.M(tot.Outstanding, c.Currency).Amount})
	}
	meta := []render.KV{{Key: "Payer", Value: c.PayerName}, {Key: "Currency", Value: c.Currency}, {Key: "Status", Value: c.Status}}
	if c.PeriodFrom != nil || c.PeriodTo != nil {
		meta = append(meta, render.KV{Key: "Period", Value: strings.TrimSpace(strPtrDate(c.PeriodFrom) + " to " + strPtrDate(c.PeriodTo))})
	}
	if c.Reference != nil {
		meta = append(meta, render.KV{Key: "Reference", Value: *c.Reference})
	}
	if c.SubmittedOn != nil {
		meta = append(meta, render.KV{Key: "Submitted on", Value: dateStr(*c.SubmittedOn)})
	}
	meta = append(meta, render.KV{Key: "Prepared on", Value: dateStr(today)})
	doc := render.Document{Title: "Reimbursement claim: " + c.Title, Meta: meta, Sections: []render.Section{summary, totals}}
	if tick[PartNotes] {
		if c.Notes == nil {
			return ClaimPackDTO{}, nil, errPartEmpty(PartNotes)
		}
		var rows [][]string
		for _, line := range wrap(*c.Notes, 95) {
			rows = append(rows, []string{line})
		}
		doc.Sections = append(doc.Sections, render.Section{Title: "Notes", Columns: []render.Column{{Title: "", Kind: render.Text}}, Rows: rows})
	}
	if tick[PartReceipts] {
		if err := s.addReceipts(ctx, tx, uid, items, &doc); err != nil {
			return ClaimPackDTO{}, nil, err
		}
	}
	var buf bytes.Buffer
	if err := render.PDF(&buf, doc); err != nil {
		return ClaimPackDTO{}, nil, err
	}
	base := "claim-" + slug(c.Title) + "-" + today.Format("20060102")
	pdfID, k, err := s.storeExport(ctx, tx, uid, base+".pdf", "application/pdf", "pdf", buf.Bytes())
	if k != "" {
		keys = append(keys, k)
	}
	if err != nil {
		return ClaimPackDTO{}, keys, err
	}
	var csvID *uuid.UUID
	var csvSize *int64
	if tick[PartCSV] {
		var cb bytes.Buffer
		if err := render.CSV(&cb, render.Document{Title: doc.Title, Meta: meta, Sections: []render.Section{summary, totals}}); err != nil {
			return ClaimPackDTO{}, keys, err
		}
		id, k, err := s.storeExport(ctx, tx, uid, base+".csv", "text/csv", "csv", cb.Bytes())
		if k != "" {
			keys = append(keys, k)
		}
		if err != nil {
			return ClaimPackDTO{}, keys, err
		}
		n := int64(cb.Len())
		csvID, csvSize = &id, &n
	}
	parts := []string{}
	for _, p := range packParts {
		if tick[p] {
			parts = append(parts, p)
		}
	}
	expires := s.now().Add(s.Cfg.Product.Retention.ExportFiles)
	pid := uuid.New()
	if _, err := tx.Exec(ctx, `insert into reimbursement_claim_packs (id, claim_id, user_id, parts, pdf_file_id, csv_file_id, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7)`, pid, c.ID, uid, parts, pdfID, csvID, expires); err != nil {
		return ClaimPackDTO{}, keys, err
	}
	if err := event(ctx, tx, uid, c.ID, "pack_created", "", "", nil, &pid); err != nil {
		return ClaimPackDTO{}, keys, err
	}
	if err := s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "pack_created", map[string]any{"pack_id": pid, "parts": parts}); err != nil {
		return ClaimPackDTO{}, keys, err
	}
	size := int64(buf.Len())
	return ClaimPackDTO{ID: pid, Parts: parts, HasCSV: csvID != nil, PDFSize: &size, CSVSize: csvSize, ExpiresAt: expires, CreatedAt: s.now()}, keys, nil
}

func errPartEmpty(part string) error {
	return apperr.Rule("claim_part_empty", "There is nothing to include for one of the ticked parts. Untick it or add it first.",
		map[string]string{"part": part})
}

func strPtrDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return dateStr(*t)
}

// addReceipts adds every item's receipt pages and attachments: pictures
// become pages, anything else (a PDF) is attached inside the pack.
func (s *Service) addReceipts(ctx context.Context, tx pgx.Tx, uid uuid.UUID, items []itemRow, doc *render.Document) error {
	var list [][]string
	var total int64
	for i, it := range items {
		if it.TransactionID == nil || it.ReleasedAt != nil {
			continue
		}
		rows, err := tx.Query(ctx, `select f.id, f.purpose, coalesce(f.detected_mime, ''), coalesce(f.original_filename, 'file'), coalesce(f.size_bytes, 0)
			from (select rf.file_id, rf.page_no as ord, 0 as grp from transactions t join receipt_files rf on rf.receipt_id = t.receipt_id where t.id = $1
			      union all
			      select ta.file_id, 0, 1 from transaction_attachments ta where ta.transaction_id = $1) x
			join files f on f.id = x.file_id where f.owner_user_id = $2 and f.status = 'ready'
			order by x.grp, x.ord, f.created_at, f.id`, *it.TransactionID, uid)
		if err != nil {
			return err
		}
		docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (packFile, error) {
			var d packFile
			err := r.Scan(&d.fileID, &d.purpose, &d.mime, &d.name, &d.size)
			d.item = i + 1
			return d, err
		})
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for k, d := range docs {
			if seen[d.fileID] {
				continue
			}
			seen[d.fileID] = true
			total += d.size
			if total > MaxPackBytes {
				return apperr.Rule("claim_pack_too_large", "The receipts are too large for one claim pack (40 MB). Untick receipts or split the claim.",
					map[string]string{"max_mb": "40"})
			}
			data, _, err := s.Files.ReadOwned(ctx, tx, d.fileID, uid, d.purpose, MaxPackBytes)
			if err != nil {
				return err
			}
			caption := "Receipt for expense " + itoa(d.item)
			if len(docs) > 1 {
				caption += " (" + itoa(k+1) + ")"
			}
			if im, ok := jpegPage(data, caption); ok {
				doc.Images = append(doc.Images, im)
				list = append(list, []string{itoa(d.item), caption, "Page"})
				continue
			}
			name := "receipt-" + itoa(d.item) + "-" + itoa(k+1) + extFor(d.mime, d.name)
			doc.Attachments = append(doc.Attachments, render.Attachment{Name: name, MIME: d.mime, Data: data})
			list = append(list, []string{itoa(d.item), caption, "Attached file " + name})
		}
	}
	if len(list) == 0 {
		return errPartEmpty(PartReceipts)
	}
	doc.Sections = append(doc.Sections, render.Section{Title: "Receipts in this pack", Columns: []render.Column{{Title: "Expense", Kind: render.Number},
		{Title: "Document", Kind: render.Text}, {Title: "Where", Kind: render.Text}}, Rows: list,
		Notes: []string{"Pictures follow as pages. Attached files open from your PDF viewer's attachments panel."}})
	return nil
}

// storeExport writes a generated file privately (exports area, expiring)
// and records it as the caller's ready file. It returns the storage key so
// a failed transaction can remove the object.
func (s *Service) storeExport(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name, mime, ext string, data []byte) (uuid.UUID, string, error) {
	tmp, err := os.CreateTemp("", "montra-claim-*")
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
	expires := s.now().Add(s.Cfg.Product.Retention.ExportFiles)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `insert into files (owner_user_id, storage_area, provider, bucket, object_key, purpose, original_filename, detected_mime,
		extension, size_bytes, status, retention_until, scan_status) values ($1,'exports',$2,$3,$4,$5,$6,$7,$8,$9,'ready',$10,'skipped') returning id`,
		uid, s.Store.Provider(), s.Store.Bucket(storage.AreaExports), key, PurposeClaimPack, name, mime, ext, len(data), expires).Scan(&id)
	return id, key, err
}

// PackAccess issues a short-lived signed download link for a pack's PDF
// or CSV (yours only; 410 once expired; 404 for anyone else and for a CSV
// that was not ticked).
func (s *Service) PackAccess(ctx context.Context, id, packID uuid.UUID, in ClaimPackAccessInput) (*files.Access, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var pdf, csv *uuid.UUID
	var expires time.Time
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select p.pdf_file_id, p.csv_file_id, p.expires_at from reimbursement_claim_packs p
			where p.id = $1 and p.claim_id = $2 and p.user_id = $3`, packID, id, uid).Scan(&pdf, &csv, &expires)
		if database.IsNoRows(err) {
			return apperr.NotFound("claim pack")
		}
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	file := pdf
	if in.File == "csv" {
		if csv == nil {
			return nil, apperr.NotFound("claim pack file")
		}
		file = csv
	}
	if file == nil || !s.now().Before(expires) {
		return nil, apperr.New(apperr.CodeGone, 410, "This claim pack has expired. Create it again.")
	}
	return s.Files.IssueAccess(ctx, *file, "")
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

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "claim"
	}
	return out
}

// wrap splits text into lines of at most width runes (on spaces when it
// can), keeping the person's line breaks.
func wrap(s string, width int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		line := ""
		for _, w := range words {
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
		out = append(out, line)
	}
	return out
}
