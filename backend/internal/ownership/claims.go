package ownership

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decode PNG pages and photos for the PDF
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP photos for the PDF

	"montra/backend/internal/domain/owned"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/reports/render"
)

// OwnedClaim is a warranty or insurance claim.
type OwnedClaim struct {
	ID                uuid.UUID  `json:"id"`
	Kind              string     `json:"kind" enum:"warranty,insurance"`
	OpenedOn          string     `json:"opened_on"`
	ReferenceLabel    *string    `json:"reference_label,omitempty" doc:"The service centre's or insurer's reference"`
	Status            string     `json:"status" enum:"open,approved,rejected,repaired,replaced"`
	IssueDescription  *string    `json:"issue_description,omitempty"`
	Outcome           *string    `json:"outcome,omitempty"`
	ClosedOn          *string    `json:"closed_on,omitempty"`
	ReplacementItemID *uuid.UUID `json:"replacement_item_id,omitempty" doc:"The new item record (warranty carried over)"`
	Version           int32      `json:"version"`
	CreatedAt         time.Time  `json:"created_at"`
}

func loadClaims(ctx context.Context, tx pgx.Tx, itemID uuid.UUID) ([]OwnedClaim, error) {
	rows, err := tx.Query(ctx, `select id, kind, opened_on, reference_label, status, issue_description, outcome, closed_on, replacement_item_id,
		version, created_at from owned_item_claims where item_id = $1 order by opened_on desc, created_at desc`, itemID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (OwnedClaim, error) {
		var c OwnedClaim
		var opened time.Time
		var closed *time.Time
		err := r.Scan(&c.ID, &c.Kind, &opened, &c.ReferenceLabel, &c.Status, &c.IssueDescription, &c.Outcome, &closed, &c.ReplacementItemID,
			&c.Version, &c.CreatedAt)
		c.OpenedOn, c.ClosedOn = dateStr(opened), dateStrP(closed)
		return c, err
	})
	if out == nil {
		out = []OwnedClaim{}
	}
	return out, err
}

// OwnedClaimInput opens a claim.
type OwnedClaimInput struct {
	Version          int32  `json:"version" doc:"The item's version"`
	Kind             string `json:"kind,omitempty" enum:"warranty,insurance," doc:"Default warranty"`
	OpenedOn         string `json:"opened_on,omitempty" doc:"YYYY-MM-DD; default today"`
	ReferenceLabel   string `json:"reference_label,omitempty" maxLength:"40"`
	IssueDescription string `json:"issue_description,omitempty" maxLength:"2000"`
}

// OpenClaim logs a claim.
func (s *Service) OpenClaim(ctx context.Context, id uuid.UUID, in OwnedClaimInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, in.Version, "claim_opened", func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		kind := in.Kind
		if kind == "" {
			kind = "warranty"
		}
		if kind != "warranty" && kind != "insurance" {
			return nil, apperr.FieldError("body.kind", "Choose warranty or insurance.")
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		on := s.today(u.Loc)
		if in.OpenedOn != "" {
			if on, err = parseDate("body.opened_on", in.OpenedOn); err != nil {
				return nil, err
			}
			if on.After(s.today(u.Loc)) {
				return nil, apperr.FieldError("body.opened_on", "The date cannot be in the future.")
			}
		}
		ref, err := cleanText("body.reference_label", in.ReferenceLabel, 40)
		if err != nil {
			return nil, err
		}
		issue, err := cleanText("body.issue_description", in.IssueDescription, 2000)
		if err != nil {
			return nil, err
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from owned_item_claims where item_id = $1`, x.ID).Scan(&n); err != nil {
			return nil, err
		}
		if n >= 50 {
			return nil, apperr.Rule("too_many_claims", "An item can keep up to 50 claims.", map[string]string{"limit": "50"})
		}
		cid := uuid.New()
		if _, err := tx.Exec(ctx, `insert into owned_item_claims (id, item_id, user_id, kind, opened_on, reference_label, issue_description)
			values ($1,$2,$3,$4,$5,$6,$7)`, cid, x.ID, uid, kind, on, ref, issue); err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `insert into owned_item_events (item_id, user_id, kind, ref_id, at) values ($1,$2,'claim_opened',$3,$4)`, x.ID, uid, cid, s.now())
		return map[string]any{"claim_id": cid}, err
	})
}

// OwnedClaimPatch updates a claim (only the fields sent change).
type OwnedClaimPatch struct {
	Version          int32   `json:"version" doc:"The claim's version"`
	Status           *string `json:"status,omitempty" enum:"open,approved,rejected,repaired" doc:"replaced: use POST .../replacement"`
	ReferenceLabel   *string `json:"reference_label,omitempty" maxLength:"40"`
	IssueDescription *string `json:"issue_description,omitempty" maxLength:"2000"`
	Outcome          *string `json:"outcome,omitempty" maxLength:"1000"`
	ClosedOn         *string `json:"closed_on,omitempty" doc:"YYYY-MM-DD; default today when the status closes it"`
}

func (s *Service) lockClaim(ctx context.Context, tx pgx.Tx, itemID, claimID uuid.UUID, version int32) (*OwnedClaim, error) {
	claims, err := loadClaims(ctx, tx, itemID)
	if err != nil {
		return nil, err
	}
	for _, c := range claims {
		if c.ID == claimID {
			if _, err := tx.Exec(ctx, `select 1 from owned_item_claims where id = $1 for update`, claimID); err != nil {
				return nil, err
			}
			if c.Version != version {
				return nil, apperr.VersionConflict()
			}
			return &c, nil
		}
	}
	return nil, apperr.NotFound("claim")
}

// UpdateClaim updates a claim's status, reference, issue or outcome. A
// claim's history stays even after the item's life ends.
func (s *Service) UpdateClaim(ctx context.Context, id, claimID uuid.UUID, p OwnedClaimPatch) (*OwnedItemDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *OwnedItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		c, err := s.lockClaim(ctx, tx, x.ID, claimID, p.Version)
		if err != nil {
			return err
		}
		if c.Status == "replaced" {
			return apperr.Rule("claim_closed", "This claim ended with a replacement and cannot change.", nil)
		}
		status, ref, issue, outcome := c.Status, c.ReferenceLabel, c.IssueDescription, c.Outcome
		if p.Status != nil {
			switch *p.Status {
			case "open", "approved", "rejected", "repaired":
				status = *p.Status
			default:
				return apperr.FieldError("body.status", "Choose open, approved, rejected or repaired (replacements have their own step).")
			}
		}
		if p.ReferenceLabel != nil {
			if ref, err = cleanText("body.reference_label", *p.ReferenceLabel, 40); err != nil {
				return err
			}
		}
		if p.IssueDescription != nil {
			if issue, err = cleanText("body.issue_description", *p.IssueDescription, 2000); err != nil {
				return err
			}
		}
		if p.Outcome != nil {
			if outcome, err = cleanText("body.outcome", *p.Outcome, 1000); err != nil {
				return err
			}
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		var closed *time.Time
		if status == "rejected" || status == "repaired" {
			d := s.today(u.Loc)
			if p.ClosedOn != nil {
				if d, err = parseDate("body.closed_on", *p.ClosedOn); err != nil {
					return err
				}
			}
			closed = &d
		}
		if _, err := tx.Exec(ctx, `update owned_item_claims set status = $2, reference_label = $3, issue_description = $4, outcome = $5, closed_on = $6,
			version = version + 1 where id = $1`, claimID, status, ref, issue, outcome, closed); err != nil {
			return err
		}
		if status != c.Status {
			if _, err := tx.Exec(ctx, `insert into owned_item_events (item_id, user_id, kind, ref_id, to_status, at) values ($1,$2,'claim_updated',$3,$4,$5)`,
				x.ID, uid, claimID, status, s.now()); err != nil {
				return err
			}
		}
		if err := bump(ctx, tx, x.ID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, x.ID, "claim_updated", map[string]any{"claim_id": claimID, "status": status}); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, x.ID)
		return err
	})
	return out, database.MapError(err)
}

// OwnedReplacementInput records that a claim replaced the item.
type OwnedReplacementInput struct {
	Version      int32  `json:"version" doc:"The claim's version"`
	Name         string `json:"name,omitempty" maxLength:"120" doc:"Default the replaced item's name"`
	Model        string `json:"model,omitempty" maxLength:"80"`
	SerialNumber string `json:"serial_number,omitempty" maxLength:"80"`
	ReceivedOn   string `json:"received_on,omitempty" doc:"YYYY-MM-DD; default today"`
	Outcome      string `json:"outcome,omitempty" maxLength:"1000"`
}

// Replace closes a claim as replaced: a new item record is created (no
// price: it cost nothing more) carrying the warranty over from the
// replaced item, and the replaced item's life ends as discarded with the
// claim linked (its reminders stop; history kept). Idempotent per key.
func (s *Service) Replace(ctx context.Context, key string, id, claimID uuid.UUID, in OwnedReplacementInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.replace", struct {
		ID, Claim uuid.UUID
		In        OwnedReplacementInput
	}{id, claimID, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		x, err := s.load(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		c, err := s.lockClaim(ctx, tx, x.ID, claimID, in.Version)
		if err != nil {
			return uuid.Nil, err
		}
		if c.Status == "replaced" || c.Status == "rejected" {
			return uuid.Nil, apperr.Rule("claim_closed", "This claim is closed.", map[string]string{"status": c.Status})
		}
		if _, err := owned.Next(x.Status, owned.ActionEnd, owned.StatusDiscarded); err != nil {
			return uuid.Nil, errTransition(x.Status, owned.ActionEnd)
		}
		outcome, err := cleanText("body.outcome", in.Outcome, 1000)
		if err != nil {
			return uuid.Nil, err
		}
		name := in.Name
		if name == "" {
			name = x.Name
		}
		model := in.Model
		if model == "" && x.Model != nil {
			model = *x.Model
		}
		newIn := OwnedItemInput{Name: name, Model: model, SerialNumber: in.SerialNumber, PurchasedOn: in.ReceivedOn, Price: "0", Currency: x.cur,
			CategoryID: x.CategoryID}
		if x.Room != nil {
			newIn.Room = *x.Room
		}
		if x.usageMethod != nil {
			newIn.UsageMethod = *x.usageMethod
			if x.estCount != nil && x.estPeriod != nil {
				newIn.UsageEstimateCount, newIn.UsageEstimatePeriod = int(*x.estCount), *x.estPeriod
			}
		}
		newID, err := s.create(ctx, tx, uid, newIn, "replacement", x)
		if err != nil {
			return uuid.Nil, err
		}
		// Extended warranties carry over too (their cost stays with the old item).
		if _, err := tx.Exec(ctx, `insert into owned_item_coverages (item_id, user_id, kind, provider, starts_on, ends_on, policy_ref_label)
			select $2, user_id, kind, provider, starts_on, ends_on, policy_ref_label from owned_item_coverages
			where item_id = $1 and kind = 'extended_warranty' and removed_at is null`, x.ID, newID); err != nil {
			return uuid.Nil, err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return uuid.Nil, err
		}
		today := s.today(u.Loc)
		if _, err := tx.Exec(ctx, `update owned_item_claims set status = 'replaced', replacement_item_id = $2, outcome = coalesce($3, outcome),
			closed_on = $4, version = version + 1 where id = $1`, claimID, newID, outcome, today); err != nil {
			return uuid.Nil, err
		}
		if _, err := s.setStatus(ctx, tx, uid, x, owned.ActionEnd, owned.StatusDiscarded, &claimID); err != nil {
			return uuid.Nil, err
		}
		if _, err := tx.Exec(ctx, `insert into owned_item_disposals (item_id, user_id, kind, disposed_on, notes, insurance_claim_id)
			values ($1,$2,'discarded',$3,'Replaced under a claim',$4)`, x.ID, uid, today, claimID); err != nil {
			return uuid.Nil, err
		}
		if _, err := tx.Exec(ctx, `insert into owned_item_events (item_id, user_id, kind, ref_id, at) values ($1,$2,'replaced',$3,$4),
			($3,$2,'replacement_created',$1,$4)`, x.ID, uid, newID, s.now()); err != nil {
			return uuid.Nil, err
		}
		return newID, nil
	})
}

// ---------------------------------------------------------------- claim packs

// Claim pack parts.
const (
	PartInvoice      = "invoice"
	PartWarrantyCard = "warranty_card"
	PartPhotos       = "photos"
	PartSerial       = "serial"
	PartServiceHist  = "service_history"
	PartIssue        = "issue_description"
)

var packParts = []string{PartInvoice, PartWarrantyCard, PartPhotos, PartSerial, PartServiceHist, PartIssue}

// OwnedClaimPack is a generated claim pack (a PDF). It has no URL of its
// own: download it with POST .../claim-packs/{id}/access, which answers a
// short-lived signed link for you only.
type OwnedClaimPack struct {
	ID        uuid.UUID  `json:"id"`
	ClaimID   *uuid.UUID `json:"claim_id,omitempty"`
	Parts     []string   `json:"parts" enum:"invoice,warranty_card,photos,serial,service_history,issue_description" doc:"Exactly what you ticked"`
	FileID    *uuid.UUID `json:"file_id,omitempty"`
	SizeBytes *int64     `json:"size_bytes,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	Expired   bool       `json:"expired"`
	CreatedAt time.Time  `json:"created_at"`
}

func loadPacks(ctx context.Context, tx pgx.Tx, itemID uuid.UUID, now time.Time) ([]OwnedClaimPack, error) {
	rows, err := tx.Query(ctx, `select p.id, p.claim_id, p.parts, p.file_id, f.size_bytes, p.expires_at, p.created_at from owned_item_claim_packs p
		left join files f on f.id = p.file_id where p.item_id = $1 order by p.created_at desc limit 50`, itemID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (OwnedClaimPack, error) {
		var p OwnedClaimPack
		err := r.Scan(&p.ID, &p.ClaimID, &p.Parts, &p.FileID, &p.SizeBytes, &p.ExpiresAt, &p.CreatedAt)
		p.Expired = !now.Before(p.ExpiresAt) || p.FileID == nil
		return p, err
	})
	if out == nil {
		out = []OwnedClaimPack{}
	}
	return out, err
}

// OwnedClaimPackInput says what goes into a claim pack. Item details that
// identify it (name, model, purchase date, seller and warranty dates) head
// every pack; everything else is included only when ticked.
type OwnedClaimPackInput struct {
	Parts            []string   `json:"parts" minItems:"1" maxItems:"6" enum:"invoice,warranty_card,photos,serial,service_history,issue_description"`
	IssueDescription string     `json:"issue_description,omitempty" maxLength:"2000" doc:"Required with issue_description unless the claim has one"`
	ClaimID          *uuid.UUID `json:"claim_id,omitempty" doc:"The claim this pack is for"`
}

// MaxPackBytes bounds the documents read into one claim pack.
const MaxPackBytes = 40 << 20

// maxImagePixels bounds the size of a picture drawn in the PDF.
const maxImageSide = 1600

type packDoc struct {
	fileID  uuid.UUID
	kind    string
	purpose string
	mime    string
	name    string
	size    int64
}

// CreateClaimPack builds the PDF with only the ticked parts (idempotent
// per key). It is stored privately and expires like other exports.
func (s *Service) CreateClaimPack(ctx context.Context, key string, id uuid.UUID, in OwnedClaimPackInput) (*OwnedClaimPack, bool, error) {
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
	if len(tick) == 0 {
		return nil, false, apperr.FieldError("body.parts", "Tick at least one part.")
	}
	var out OwnedClaimPack
	var replayed bool
	var storedKey string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "owned_items.claim_pack", struct {
			ID uuid.UUID
			In OwnedClaimPackInput
		}{id, in}, func() (OwnedClaimPack, error) {
			pack, k, err := s.buildPack(ctx, tx, uid, id, in, tick)
			storedKey = k
			return pack, err
		})
		return err
	})
	if err != nil {
		if storedKey != "" {
			if derr := s.Store.Delete(ctx, storage.AreaExports, storedKey); derr != nil && !errors.Is(derr, storage.ErrNotFound) {
				slog.WarnContext(ctx, "could not remove an unused claim pack file", slog.String("error_code", "claim_pack_cleanup_failed"))
			}
		}
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) buildPack(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, in OwnedClaimPackInput, tick map[string]bool) (OwnedClaimPack, string, error) {
	x, err := s.load(ctx, tx, uid, id, true)
	if err != nil {
		return OwnedClaimPack{}, "", err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return OwnedClaimPack{}, "", err
	}
	today := s.today(u.Loc)
	var claim *OwnedClaim
	if in.ClaimID != nil {
		claims, err := loadClaims(ctx, tx, x.ID)
		if err != nil {
			return OwnedClaimPack{}, "", err
		}
		for i := range claims {
			if claims[i].ID == *in.ClaimID {
				claim = &claims[i]
			}
		}
		if claim == nil {
			return OwnedClaimPack{}, "", apperr.FieldError("body.claim_id", "Choose a claim of this item.")
		}
	}
	empty := func(part string) error {
		return apperr.Rule("claim_part_empty", "There is nothing to include for one of the ticked parts. Untick it or add it to the item first.",
			map[string]string{"part": part})
	}
	doc := render.Document{Title: "Claim pack: " + x.Name}
	details := [][]string{{"Item", x.Name}}
	if x.Model != nil {
		details = append(details, []string{"Model", *x.Model})
	}
	details = append(details, []string{"Purchased on", x.PurchasedOn})
	if x.SellerName != nil {
		details = append(details, []string{"Seller", *x.SellerName})
	}
	if x.Warranty != nil {
		details = append(details, []string{"Warranty", x.Warranty.StartOn + " to " + x.Warranty.EndsOn})
	}
	for _, p := range x.extended {
		from := ""
		if p.Starts != nil {
			from = dateStr(*p.Starts) + " "
		}
		details = append(details, []string{"Extended warranty", strings.TrimSpace(from + "to " + dateStr(p.Ends))})
	}
	if tick[PartSerial] {
		if x.SerialNumber == nil {
			return OwnedClaimPack{}, "", empty(PartSerial)
		}
		details = append(details, []string{"Serial number", *x.SerialNumber})
	}
	if claim != nil {
		details = append(details, []string{"Claim opened on", claim.OpenedOn})
		if claim.ReferenceLabel != nil {
			details = append(details, []string{"Claim reference", *claim.ReferenceLabel})
		}
	}
	doc.Meta = []render.KV{{Key: "Prepared on", Value: dateStr(today)}}
	doc.Sections = append(doc.Sections, render.Section{Title: "Item details", Columns: []render.Column{{Title: "Detail", Kind: render.Text},
		{Title: "Value", Kind: render.Text}}, Rows: details})
	if tick[PartIssue] {
		issue := strings.TrimSpace(in.IssueDescription)
		if issue == "" && claim != nil && claim.IssueDescription != nil {
			issue = *claim.IssueDescription
		}
		if issue == "" {
			return OwnedClaimPack{}, "", apperr.FieldError("body.issue_description", "Describe the issue.")
		}
		cleaned, err := cleanText("body.issue_description", issue, 2000)
		if err != nil {
			return OwnedClaimPack{}, "", err
		}
		var rows [][]string
		for _, line := range wrap(*cleaned, 95) {
			rows = append(rows, []string{line})
		}
		doc.Sections = append(doc.Sections, render.Section{Title: "Description of the issue", Columns: []render.Column{{Title: "", Kind: render.Text}}, Rows: rows})
	}
	if tick[PartServiceHist] {
		rows, err := tx.Query(ctx, `select serviced_on, kind, coalesce(provider, ''), under_warranty, coalesce(notes, '') from owned_item_services
			where item_id = $1 and voided_at is null order by serviced_on, created_at`, x.ID)
		if err != nil {
			return OwnedClaimPack{}, "", err
		}
		var hist [][]string
		for rows.Next() {
			var on time.Time
			var kind, provider, notes string
			var under bool
			if err := rows.Scan(&on, &kind, &provider, &under, &notes); err != nil {
				rows.Close()
				return OwnedClaimPack{}, "", err
			}
			uw := "No"
			if under {
				uw = "Yes"
			}
			hist = append(hist, []string{dateStr(on), strings.ReplaceAll(kind, "_", " "), provider, uw, notes})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return OwnedClaimPack{}, "", err
		}
		if len(hist) == 0 {
			return OwnedClaimPack{}, "", empty(PartServiceHist)
		}
		doc.Sections = append(doc.Sections, render.Section{Title: "Service history", Columns: []render.Column{{Title: "Date", Kind: render.Date},
			{Title: "Kind", Kind: render.Text}, {Title: "Provider", Kind: render.Text}, {Title: "Under warranty", Kind: render.Text},
			{Title: "Notes", Kind: render.Text}}, Rows: hist})
	}
	// Documents: images become pages, PDFs are attached inside the pack.
	kinds := map[string]string{PartInvoice: "invoice", PartWarrantyCard: "warranty_card", PartPhotos: "photo"}
	captions := map[string]string{"invoice": "Invoice", "warranty_card": "Warranty card", "photo": "Photo"}
	var total int64
	var listed [][]string
	for _, part := range []string{PartInvoice, PartWarrantyCard, PartPhotos} {
		if !tick[part] {
			continue
		}
		kind := kinds[part]
		rows, err := tx.Query(ctx, `select d.file_id, f.purpose, coalesce(f.detected_mime, ''), coalesce(f.original_filename, 'file'), coalesce(f.size_bytes, 0)
			from owned_item_documents d join files f on f.id = d.file_id where d.item_id = $1 and d.kind = $2 and f.status = 'ready'
			order by d.position, d.created_at`, x.ID, kind)
		if err != nil {
			return OwnedClaimPack{}, "", err
		}
		docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (packDoc, error) {
			var d packDoc
			err := r.Scan(&d.fileID, &d.purpose, &d.mime, &d.name, &d.size)
			d.kind = kind
			return d, err
		})
		if err != nil {
			return OwnedClaimPack{}, "", err
		}
		if len(docs) == 0 {
			return OwnedClaimPack{}, "", empty(part)
		}
		for i, d := range docs {
			total += d.size
			if total > MaxPackBytes {
				return OwnedClaimPack{}, "", apperr.Rule("claim_pack_too_large", "The ticked documents are too large for one claim pack (40 MB). Untick some photos.",
					map[string]string{"max_mb": "40"})
			}
			data, _, err := s.Files.ReadOwned(ctx, tx, d.fileID, uid, d.purpose, MaxPackBytes)
			if err != nil {
				return OwnedClaimPack{}, "", err
			}
			caption := captions[kind]
			if len(docs) > 1 {
				caption += " " + itoa(i+1)
			}
			if im, ok := jpegPage(data, caption); ok {
				doc.Images = append(doc.Images, im)
				listed = append(listed, []string{caption, "Page"})
				continue
			}
			name := strings.ReplaceAll(strings.ToLower(caption), " ", "-") + extFor(d.mime, d.name)
			doc.Attachments = append(doc.Attachments, render.Attachment{Name: name, MIME: d.mime, Data: data})
			listed = append(listed, []string{caption, "Attached file " + name})
		}
	}
	if len(listed) > 0 {
		doc.Sections = append(doc.Sections, render.Section{Title: "Documents in this pack", Columns: []render.Column{{Title: "Document", Kind: render.Text},
			{Title: "Where", Kind: render.Text}}, Rows: listed,
			Notes: []string{"Pictures follow as pages. Attached files open from your PDF viewer's attachments panel."}})
	}
	var buf bytes.Buffer
	if err := render.PDF(&buf, doc); err != nil {
		return OwnedClaimPack{}, "", err
	}
	name := "claim-pack-" + slug(x.Name) + "-" + today.Format("20060102") + ".pdf"
	fileID, key, err := s.storeExport(ctx, tx, uid, PurposeClaimPack, name, "application/pdf", "pdf", buf.Bytes())
	if err != nil {
		return OwnedClaimPack{}, key, err
	}
	parts := []string{}
	for _, p := range packParts {
		if tick[p] {
			parts = append(parts, p)
		}
	}
	expires := s.now().Add(s.Cfg.Product.Retention.ExportFiles)
	pid := uuid.New()
	if _, err := tx.Exec(ctx, `insert into owned_item_claim_packs (id, item_id, user_id, claim_id, parts, file_id, expires_at) values ($1,$2,$3,$4,$5,$6,$7)`,
		pid, x.ID, uid, in.ClaimID, parts, fileID, expires); err != nil {
		return OwnedClaimPack{}, key, err
	}
	if err := s.audit(ctx, tx, uid, x.ID, "claim_pack_created", map[string]any{"pack_id": pid, "parts": parts}); err != nil {
		return OwnedClaimPack{}, key, err
	}
	size := int64(buf.Len())
	return OwnedClaimPack{ID: pid, ClaimID: in.ClaimID, Parts: parts, FileID: &fileID, SizeBytes: &size, ExpiresAt: expires, CreatedAt: s.now()}, key, nil
}

// storeExport writes a generated file privately (exports area, expiring)
// and records it as the caller's ready file. It returns the storage key so
// a failed transaction can remove the object.
func (s *Service) storeExport(ctx context.Context, tx pgx.Tx, uid uuid.UUID, purpose, name, mime, ext string, data []byte) (uuid.UUID, string, error) {
	tmp, err := os.CreateTemp("", "montra-owned-*")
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
		uid, s.Store.Provider(), s.Store.Bucket(storage.AreaExports), key, purpose, name, mime, ext, len(data), expires).Scan(&id)
	return id, key, err
}

// ClaimPackAccess issues a short-lived signed download link for a pack
// (yours only; 410 once it has expired).
func (s *Service) ClaimPackAccess(ctx context.Context, id, packID uuid.UUID) (*files.Access, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var fileID *uuid.UUID
	var expires time.Time
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select p.file_id, p.expires_at from owned_item_claim_packs p join owned_items i on i.id = p.item_id
			where p.id = $1 and p.item_id = $2 and i.user_id = $3`, packID, id, uid).Scan(&fileID, &expires)
		if database.IsNoRows(err) {
			return apperr.NotFound("claim pack")
		}
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	if fileID == nil || !s.now().Before(expires) {
		return nil, apperr.New(apperr.CodeGone, 410, "This claim pack has expired. Create it again.")
	}
	return s.Files.IssueAccess(ctx, *fileID, "")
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
		return "item"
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
