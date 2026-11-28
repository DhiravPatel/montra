package ownership

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
)

// OwnedItemRef is a short reference to another item.
type OwnedItemRef struct {
	ID      uuid.UUID      `json:"id"`
	Name    string         `json:"name"`
	Status  string         `json:"status" enum:"owned,lent,in_repair,sold,given_away,discarded,lost,stolen"`
	Price   apitypes.Money `json:"price"`
	Version int32          `json:"version" doc:"That item's version (e.g. to unlink an accessory with PATCH /owned-items/{id} clear parent_item_id)"`
}

// OwnedCheckItNow is the checklist shown before a warranty ends.
type OwnedCheckItNow struct {
	EndsOn string   `json:"ends_on" doc:"The warranty (or extended warranty) that ends soonest"`
	Items  []string `json:"items" enum:"any_issues,book_checkup,gather_documents" doc:"Checklist (localize by code): any issues? book a free check-up before cover ends; keep the invoice and warranty card ready"`
}

// OwnedWishlistLink is the Think Twice purchase this item tracks; the
// regret check is the same review shown on both.
type OwnedWishlistLink struct {
	WishlistItemID uuid.UUID  `json:"wishlist_item_id"`
	Status         string     `json:"status" enum:"bought,reviewed" doc:"reviewed once the regret check was answered"`
	RegretDueOn    *string    `json:"regret_due_on,omitempty"`
	RegretAnswer   *string    `json:"regret_answer,omitempty" enum:"worth_it,meh,regret" doc:"Answer with POST /think-twice/items/{id}/review"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
	WishlistVer    int32      `json:"wishlist_version" doc:"Version to send with the review"`
}

// OwnedLoanLink is the Lend & Borrow loan the item is (or was) out on.
type OwnedLoanLink struct {
	ItemLoanID uuid.UUID `json:"item_loan_id"`
	Status     string    `json:"status" enum:"lent,returned,closed_with_note,given_away"`
	DueBackOn  *string   `json:"due_back_on,omitempty"`
}

// OwnedTimelineEntry is one dated event of the item's life (newest first).
type OwnedTimelineEntry struct {
	On    string     `json:"on"`
	At    *time.Time `json:"at,omitempty"`
	Kind  string     `json:"kind" enum:"purchased,status,service,claim,reading,check_in,coverage" doc:"status: see status_to; service: see service_kind"`
	RefID *uuid.UUID `json:"ref_id,omitempty"`
	// Event details (localized by the client).
	StatusTo    *string `json:"status_to,omitempty"`
	Event       *string `json:"event,omitempty" doc:"Status-history event code (lent, returned, in_repair, back, sold, given_away, discarded, lost, stolen, claim_opened, claim_updated, replaced, replacement_created)"`
	ServiceKind *string `json:"service_kind,omitempty"`
	ClaimStatus *string `json:"claim_status,omitempty"`
	Reading     *int64  `json:"reading,omitempty"`
}

// OwnedItemDetail is an item with everything about its life.
type OwnedItemDetail struct {
	OwnedItem
	Notes           *string              `json:"notes,omitempty"`
	Coverages       []OwnedCoverage      `json:"coverages"`
	Documents       []OwnedDocument      `json:"documents"`
	Schedules       []OwnedSchedule      `json:"schedules"`
	Services        []OwnedService       `json:"services" doc:"Newest first"`
	Usage           []OwnedUsageEntry    `json:"usage" doc:"Readings and check-ins, newest first (latest 100)"`
	LatestReading   *int64               `json:"latest_reading,omitempty"`
	CheckIns        int64                `json:"check_ins"`
	Claims          []OwnedClaim         `json:"claims" doc:"Newest first"`
	ClaimPacks      []OwnedClaimPack     `json:"claim_packs" doc:"Newest first; download with POST .../claim-packs/{id}/access"`
	Disposal        *OwnedDisposal       `json:"disposal,omitempty" doc:"The end of the item's life"`
	Accessories     []OwnedItemRef       `json:"accessories" doc:"Items linked as accessories (their price counts in the cost of ownership)"`
	Parent          *OwnedItemRef        `json:"parent,omitempty"`
	ReplacedItem    *OwnedItemRef        `json:"replaced_item,omitempty" doc:"The item this one replaced"`
	ReplacementItem *OwnedItemRef        `json:"replacement_item,omitempty" doc:"The item that replaced this one"`
	CostOfOwnership []OwnedCostTotal     `json:"cost_of_ownership" doc:"Per currency, itemized; each total is exactly the sum of its parts"`
	CostPerUse      *OwnedCostPerUse     `json:"cost_per_use,omitempty" doc:"When a way to count uses is set"`
	CheckItNow      *OwnedCheckItNow     `json:"check_it_now,omitempty" doc:"Shown within 30 days of a warranty ending"`
	Wishlist        *OwnedWishlistLink   `json:"wishlist,omitempty"`
	Loan            *OwnedLoanLink       `json:"loan,omitempty" doc:"The latest Lend & Borrow loan of this item"`
	Timeline        []OwnedTimelineEntry `json:"timeline" doc:"Purchase, status changes, services, claims, coverages and readings; newest first"`
}

// detail builds the full item view.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*OwnedItemDetail, error) {
	x, err := s.load(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	d := &OwnedItemDetail{OwnedItem: x.OwnedItem, Notes: x.notes, Coverages: []OwnedCoverage{}, Documents: []OwnedDocument{},
		Schedules: []OwnedSchedule{}, Services: []OwnedService{}, Usage: []OwnedUsageEntry{}, Claims: []OwnedClaim{}, ClaimPacks: []OwnedClaimPack{},
		Accessories: []OwnedItemRef{}, Timeline: []OwnedTimelineEntry{}, LatestReading: x.latestReading}
	tl := []OwnedTimelineEntry{{On: x.PurchasedOn, Kind: "purchased"}}

	// Coverages.
	rows, err := tx.Query(ctx, `select `+coverageCols+`, created_at from owned_item_coverages where item_id = $1 and removed_at is null order by ends_on`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c OwnedCoverage
		var starts *time.Time
		var ends, created time.Time
		var cost *int64
		var cur *string
		if err := rows.Scan(&c.ID, &c.Kind, &c.Provider, &starts, &ends, &c.PolicyRefLabel, &cost, &cur, &c.CostTransactionID, &c.Version, &created); err != nil {
			rows.Close()
			return nil, err
		}
		c.StartsOn, c.EndsOn = dateStrP(starts), dateStr(ends)
		if cost != nil && cur != nil {
			c.Cost = apitypes.MP(cost, *cur)
		}
		c.Active = (starts == nil || !today.Before(owned.Day(*starts))) && !today.After(owned.Day(ends))
		d.Coverages = append(d.Coverages, c)
		cid := c.ID
		tl = append(tl, OwnedTimelineEntry{On: dateStr(created.In(u.Loc)), At: &created, Kind: "coverage", RefID: &cid})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Documents.
	rows, err = tx.Query(ctx, `select d.file_id, d.kind, d.service_id, f.original_filename, f.detected_mime, f.size_bytes, f.status, d.created_at
		from owned_item_documents d join files f on f.id = d.file_id where d.item_id = $1 order by d.kind, d.position, d.created_at`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var doc OwnedDocument
		if err := rows.Scan(&doc.FileID, &doc.Kind, &doc.ServiceID, &doc.Filename, &doc.ContentType, &doc.SizeBytes, &doc.Status, &doc.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		d.Documents = append(d.Documents, doc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Schedules.
	for _, sc := range x.schedules {
		d.Schedules = append(d.Schedules, sc.dto(today, x.latestReading))
	}

	// Services.
	rows, err = tx.Query(ctx, `select id, schedule_id, serviced_on, kind, provider, cost_minor, cost_currency, transaction_id, under_warranty, reading,
		notes, voided_at, created_at from owned_item_services where item_id = $1 order by serviced_on desc, created_at desc`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var sv OwnedService
		var on time.Time
		var cost *int64
		var cur *string
		var voided *time.Time
		if err := rows.Scan(&sv.ID, &sv.ScheduleID, &on, &sv.Kind, &sv.Provider, &cost, &cur, &sv.TransactionID, &sv.UnderWarranty, &sv.Reading,
			&sv.Notes, &voided, &sv.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		sv.ServicedOn, sv.Voided = dateStr(on), voided != nil
		if cost != nil && cur != nil {
			sv.Cost = apitypes.MP(cost, *cur)
		}
		d.Services = append(d.Services, sv)
		if !sv.Voided {
			sid, kind := sv.ID, sv.Kind
			tl = append(tl, OwnedTimelineEntry{On: sv.ServicedOn, Kind: "service", RefID: &sid, ServiceKind: &kind})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Usage.
	if err := tx.QueryRow(ctx, `select count(*) from owned_item_usage where item_id = $1 and kind = 'check_in'`, id).Scan(&d.CheckIns); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select id, kind, recorded_on, reading, source, created_at from owned_item_usage where item_id = $1
		order by recorded_on desc, created_at desc limit 100`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e OwnedUsageEntry
		var on time.Time
		if err := rows.Scan(&e.ID, &e.Kind, &on, &e.Reading, &e.Source, &e.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		e.RecordedOn = dateStr(on)
		d.Usage = append(d.Usage, e)
		eid := e.ID
		tl = append(tl, OwnedTimelineEntry{On: e.RecordedOn, Kind: e.Kind, RefID: &eid, Reading: e.Reading})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Claims, packs and disposal.
	if d.Claims, err = loadClaims(ctx, tx, id); err != nil {
		return nil, err
	}
	for _, c := range d.Claims {
		cid, st := c.ID, c.Status
		tl = append(tl, OwnedTimelineEntry{On: c.OpenedOn, Kind: "claim", RefID: &cid, ClaimStatus: &st})
	}
	if d.ClaimPacks, err = loadPacks(ctx, tx, id, s.now()); err != nil {
		return nil, err
	}
	if d.Disposal, err = loadDisposal(ctx, tx, id); err != nil {
		return nil, err
	}

	// Status history.
	rows, err = tx.Query(ctx, `select kind, to_status, ref_id, at from owned_item_events where item_id = $1 and kind <> 'created' order by at`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var kind string
		var to *string
		var ref *uuid.UUID
		var at time.Time
		if err := rows.Scan(&kind, &to, &ref, &at); err != nil {
			rows.Close()
			return nil, err
		}
		k, a := kind, at
		tl = append(tl, OwnedTimelineEntry{On: dateStr(at.In(u.Loc)), At: &a, Kind: "status", Event: &k, StatusTo: to, RefID: ref})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Related items.
	ref := func(q string, args ...any) ([]OwnedItemRef, error) {
		rows, err := tx.Query(ctx, `select id, name, status, purchase_price_minor, currency, version from owned_items where `+q+` order by created_at`, args...)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (OwnedItemRef, error) {
			var o OwnedItemRef
			var p int64
			var c string
			err := r.Scan(&o.ID, &o.Name, &o.Status, &p, &c, &o.Version)
			o.Price = apitypes.M(p, c)
			return o, err
		})
	}
	if d.Accessories, err = ref(`parent_item_id = $1 and user_id = $2`, id, uid); err != nil {
		return nil, err
	}
	if d.Accessories == nil {
		d.Accessories = []OwnedItemRef{}
	}
	one := func(q string, args ...any) (*OwnedItemRef, error) {
		l, err := ref(q, args...)
		if err != nil || len(l) == 0 {
			return nil, err
		}
		return &l[0], nil
	}
	if x.ParentItemID != nil {
		if d.Parent, err = one(`id = $1 and user_id = $2`, *x.ParentItemID, uid); err != nil {
			return nil, err
		}
	}
	if x.ReplacedItemID != nil {
		if d.ReplacedItem, err = one(`id = $1 and user_id = $2`, *x.ReplacedItemID, uid); err != nil {
			return nil, err
		}
	}
	if d.ReplacementItem, err = one(`replaced_item_id = $1 and user_id = $2`, id, uid); err != nil {
		return nil, err
	}

	// Costs.
	parts, err := s.costParts(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	d.CostOfOwnership = costTotals(x.cur, parts)
	if d.CostPerUse, err = s.costPerUse(ctx, tx, x, parts, today); err != nil {
		return nil, err
	}

	// Check it now.
	var ends []time.Time
	if x.Warranty != nil {
		e, _ := time.Parse("2006-01-02", x.Warranty.EndsOn)
		ends = append(ends, e)
	}
	ends = append(ends, x.coverageEnds...)
	if until, ok := owned.CheckItNow(x.Status, ends, today); ok {
		d.CheckItNow = &OwnedCheckItNow{EndsOn: dateStr(*until), Items: []string{"any_issues", "book_checkup", "gather_documents"}}
	}

	// Think Twice and Lend & Borrow links.
	if s.Wishlist != nil {
		if d.Wishlist, err = s.Wishlist.ForOwnedItem(ctx, tx, uid, id); err != nil {
			return nil, err
		}
	}
	var loan OwnedLoanLink
	var due *time.Time
	err = tx.QueryRow(ctx, `select id, status, due_back_on from item_loans where owned_item_id = $1 and owner_user_id = $2
		order by created_at desc limit 1`, id, uid).Scan(&loan.ItemLoanID, &loan.Status, &due)
	if err == nil {
		loan.DueBackOn = dateStrP(due)
		d.Loan = &loan
	} else if !database.IsNoRows(err) {
		return nil, err
	}

	sort.SliceStable(tl, func(i, j int) bool {
		if tl[i].On != tl[j].On {
			return tl[i].On > tl[j].On
		}
		return tl[i].Kind == "status" && tl[j].Kind != "status"
	})
	d.Timeline = tl
	return d, nil
}

// Get returns one of the caller's items.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*OwnedItemDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *OwnedItemDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// ListFilter selects items.
type ListFilter struct {
	Filter     string    `query:"filter" enum:"active,returnable,warranty_ending,service_due,ended,all," doc:"active (default): owned, lent or in repair; returnable: within the return window now; warranty_ending: a warranty, extended warranty or insurance ends in the next 60 days; service_due: a service is due now or by date in the next 30 days; ended: sold, given away, discarded, lost or stolen; all"`
	Status     string    `query:"status" enum:"owned,lent,in_repair,sold,given_away,discarded,lost,stolen," doc:"Only this status (e.g. owned, to pick an item to lend)"`
	Room       string    `query:"room" maxLength:"60" doc:"Exact room (case-insensitive)"`
	CategoryID uuid.UUID `query:"category_id"`
	Q          string    `query:"q" maxLength:"100" doc:"Name, model or serial number contains"`
	Cursor     string    `query:"cursor" maxLength:"512"`
	Limit      int       `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type listCursor struct {
	At time.Time `json:"a"`
	ID uuid.UUID `json:"i"`
	F  string    `json:"f"`
}

// List returns the caller's items, newest first, a page at a time. The
// computed filters (returnable, warranty_ending, service_due) are
// evaluated today in the person's time zone.
func (s *Service) List(ctx context.Context, f ListFilter) ([]OwnedItem, string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, "", err
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if f.Filter == "" {
		f.Filter = "active"
	}
	sig := f.Filter + "|" + f.Status + "|" + strings.ToLower(f.Room) + "|" + f.CategoryID.String() + "|" + f.Q
	where := []string{"i.user_id = $1"}
	args := []any{uid}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "@", fmt.Sprintf("$%d", len(args))))
	}
	switch f.Filter {
	case "active", "returnable", "warranty_ending", "service_due":
		where = append(where, "i.status in ('owned','lent','in_repair')")
	case "ended":
		where = append(where, "i.status in ('sold','given_away','discarded','lost','stolen')")
	case "all":
	default:
		return nil, "", apperr.FieldError("query.filter", "Unknown filter.")
	}
	if f.Status != "" {
		add("i.status = @", f.Status)
	}
	if r := strings.TrimSpace(f.Room); r != "" {
		add("lower(i.room) = lower(@)", r)
	}
	if f.CategoryID != uuid.Nil {
		add("(i.category_id = @ or i.category_id in (select id from categories where parent_id = @))", f.CategoryID)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add(`(i.name ilike @ escape '\' or i.model ilike @ escape '\' or i.serial_number ilike @ escape '\')`, likePattern(q))
	}
	if f.Cursor != "" {
		var c listCursor
		if err := httpx.DecodeCursor(f.Cursor, &c); err != nil || c.F != sig {
			return nil, "", apperr.FieldError("query.cursor", "Invalid cursor.")
		}
		args = append(args, c.At, c.ID)
		where = append(where, fmt.Sprintf("(i.created_at, i.id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	computed := f.Filter == "returnable" || f.Filter == "warranty_ending" || f.Filter == "service_due"
	out := []OwnedItem{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		limit := f.Limit + 1
		if computed {
			limit = caps1000 + 1 // computed filters read every active item (at most the cap) and page in memory
		}
		rows, err := tx.Query(ctx, `select `+itemCols+itemFrom+` where `+strings.Join(where, " and ")+
			fmt.Sprintf(" order by i.created_at desc, i.id desc limit %d", limit), args...)
		if err != nil {
			return err
		}
		var items []*itemRow
		for rows.Next() {
			x, err := scanItem(rows)
			if err != nil {
				rows.Close()
				return err
			}
			items = append(items, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := attach(ctx, tx, items); err != nil {
			return err
		}
		var kept []*itemRow
		for _, x := range items {
			x.finish(today)
			if !computed || matches(x, f.Filter, today) {
				kept = append(kept, x)
			}
		}
		if len(kept) > f.Limit {
			last := kept[f.Limit-1]
			if next, err = httpx.EncodeCursor(listCursor{At: last.CreatedAt, ID: last.ID, F: sig}); err != nil {
				return err
			}
			kept = kept[:f.Limit]
		}
		for _, x := range kept {
			out = append(out, x.OwnedItem)
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return out, next, nil
}

const caps1000 = 1000

// Filter windows.
const (
	WarrantyEndingDays = 60
	ServiceSoonDays    = 30
)

func matches(x *itemRow, filter string, today time.Time) bool {
	switch filter {
	case "returnable":
		for _, b := range x.Badges {
			if b == owned.BadgeReturnable {
				return true
			}
		}
	case "warranty_ending":
		if x.CoverageEndsOn != nil {
			e, _ := time.Parse("2006-01-02", *x.CoverageEndsOn)
			return !e.After(today.AddDate(0, 0, WarrantyEndingDays))
		}
	case "service_due":
		if x.ServiceDue {
			return true
		}
		if x.NextServiceDueOn != nil {
			e, _ := time.Parse("2006-01-02", *x.NextServiceDueOn)
			return !e.After(today.AddDate(0, 0, ServiceSoonDays))
		}
	}
	return false
}

func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// OwnedItemInput creates an item by hand, from a transaction, from a
// receipt, or from a bought Think Twice item. The source fills in what it
// knows (name, price, date, seller, category, invoice); fields sent here
// win.
type OwnedItemInput struct {
	TransactionID       *uuid.UUID           `json:"transaction_id,omitempty" doc:"One of your expenses; the price is this item's share (shares of one transaction cannot exceed its amount: 422 price_share_exceeded)"`
	ReceiptID           *uuid.UUID           `json:"receipt_id,omitempty" doc:"One of your receipts: its pages become the invoice"`
	WishlistItemID      *uuid.UUID           `json:"wishlist_item_id,omitempty" doc:"A bought Think Twice item (\"Track this item\")"`
	ParentItemID        *uuid.UUID           `json:"parent_item_id,omitempty" doc:"Accessory of one of your items still in your life (same checks and codes as PATCH /owned-items/{id})"`
	Name                string               `json:"name,omitempty" maxLength:"120" doc:"Required unless the source provides it"`
	CategoryID          *uuid.UUID           `json:"category_id,omitempty"`
	Room                string               `json:"room,omitempty" maxLength:"60"`
	Model               string               `json:"model,omitempty" maxLength:"80"`
	SerialNumber        string               `json:"serial_number,omitempty" maxLength:"80" doc:"Serial and model numbers are fine; card, account and policy numbers are refused (contains_secret)"`
	SellerName          string               `json:"seller_name,omitempty" maxLength:"120"`
	Notes               string               `json:"notes,omitempty" maxLength:"2000"`
	Price               string               `json:"price,omitempty" doc:"Decimal; required unless the source provides it (0 for a gift)"`
	Currency            string               `json:"currency,omitempty" pattern:"^([A-Z]{3})?$" doc:"Default: the source's or your base currency"`
	PurchasedOn         string               `json:"purchased_on,omitempty" doc:"YYYY-MM-DD; default the source's date or today"`
	ReturnWindowDays    int                  `json:"return_window_days,omitempty" enum:"0,7,10,15,30"`
	WarrantyMonths      int                  `json:"warranty_months,omitempty" minimum:"0" maximum:"240"`
	WarrantyStarts      string               `json:"warranty_starts,omitempty" enum:"purchase,installation," doc:"Default purchase"`
	InstalledOn         string               `json:"installed_on,omitempty" doc:"Required when the warranty starts at installation"`
	CurrentValue        string               `json:"current_value,omitempty" doc:"What it is worth now (inventory)"`
	DepreciationYears   int                  `json:"depreciation_years,omitempty" minimum:"0" maximum:"50" doc:"Straight-line depreciation to zero over N years (estimated)"`
	UsageMethod         string               `json:"usage_method,omitempty" enum:"check_ins,estimated,readings,"`
	UsageEstimateCount  int                  `json:"usage_estimate_count,omitempty" minimum:"0" maximum:"1000"`
	UsageEstimatePeriod string               `json:"usage_estimate_period,omitempty" enum:"day,week,month,"`
	UsageUnit           string               `json:"usage_unit,omitempty" enum:"km,hours,"`
	Coverages           []OwnedCoverageInput `json:"coverages,omitempty" maxItems:"5" doc:"Extended warranty or insurance"`
	Documents           []OwnedDocumentInput `json:"documents,omitempty" maxItems:"30" doc:"Photos, invoice, warranty card"`
}

// OwnedItemPrefill is what a source fills in.
type OwnedItemPrefill struct {
	Name              *string         `json:"name,omitempty"`
	Price             *apitypes.Money `json:"price,omitempty" doc:"From a transaction: what is left after other items' shares"`
	PurchasedOn       *string         `json:"purchased_on,omitempty"`
	SellerName        *string         `json:"seller_name,omitempty"`
	CategoryID        *uuid.UUID      `json:"category_id,omitempty"`
	TransactionID     *uuid.UUID      `json:"transaction_id,omitempty"`
	ReceiptID         *uuid.UUID      `json:"receipt_id,omitempty"`
	WishlistItemID    *uuid.UUID      `json:"wishlist_item_id,omitempty"`
	InvoiceFileIDs    []uuid.UUID     `json:"invoice_file_ids" doc:"The receipt's pages (attached as the invoice)"`
	TransactionAmount *apitypes.Money `json:"transaction_amount,omitempty"`
	SharesUsed        *apitypes.Money `json:"shares_used,omitempty" doc:"Other items' shares of the transaction"`
	ExistingItems     []OwnedItemRef  `json:"existing_items" doc:"Items already backed by this transaction or receipt"`
}

type prefill struct {
	OwnedItemPrefill
	cur       string
	price     *int64
	purchased *time.Time
	txAmount  *int64
	others    []int64
}

// Prefill returns what a transaction, receipt or wishlist item fills in.
func (s *Service) Prefill(ctx context.Context, txID, receiptID, wishlistID *uuid.UUID) (*OwnedItemPrefill, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *OwnedItemPrefill
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := s.prefill(ctx, tx, uid, OwnedItemInput{TransactionID: txID, ReceiptID: receiptID, WishlistItemID: wishlistID}, "query")
		if err != nil {
			return err
		}
		out = &p.OwnedItemPrefill
		return nil
	})
	return out, database.MapError(err)
}

func (s *Service) prefill(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in OwnedItemInput, scope string) (*prefill, error) {
	p := &prefill{}
	p.InvoiceFileIDs, p.ExistingItems = []uuid.UUID{}, []OwnedItemRef{}
	n := 0
	for _, v := range []*uuid.UUID{in.TransactionID, in.ReceiptID, in.WishlistItemID} {
		if v != nil {
			n++
		}
	}
	if n > 1 && (in.TransactionID == nil || in.ReceiptID == nil || in.WishlistItemID != nil) {
		return nil, apperr.FieldError(scope+".wishlist_item_id", "Choose one source: a transaction, a receipt or a wishlist item.")
	}
	if in.WishlistItemID != nil {
		if s.Wishlist == nil {
			return nil, apperr.FieldError(scope+".wishlist_item_id", "Think Twice is not available.")
		}
		w, err := s.Wishlist.Purchase(ctx, tx, uid, *in.WishlistItemID)
		if err != nil {
			return nil, err
		}
		p.WishlistItemID, p.Name, p.SellerName, p.CategoryID = in.WishlistItemID, &w.Name, w.MerchantName, w.CategoryID
		p.cur, p.price = w.Currency, &w.PriceMinor
		if w.BoughtOn != nil {
			p.purchased = w.BoughtOn
		}
		if w.TransactionID != nil {
			in.TransactionID = w.TransactionID
		}
	}
	if in.ReceiptID != nil {
		var rTx *uuid.UUID
		var merchant *string
		var date *time.Time
		var total *int64
		var cur *string
		err := tx.QueryRow(ctx, `select r.transaction_id, e.merchant_name, e.receipt_date, e.total_minor, e.currency from receipts r
			left join receipt_extractions e on e.id = r.current_extraction_id where r.id = $1 and r.user_id = $2 and r.status <> 'discarded'`,
			*in.ReceiptID, uid).Scan(&rTx, &merchant, &date, &total, &cur)
		if database.IsNoRows(err) {
			return nil, apperr.FieldError(scope+".receipt_id", "Choose one of your receipts.")
		}
		if err != nil {
			return nil, err
		}
		p.ReceiptID = in.ReceiptID
		if merchant != nil && *merchant != "" {
			p.SellerName = merchant
			p.Name = merchant
		}
		var line *string
		if err := tx.QueryRow(ctx, `select li.description from receipts r join receipt_line_items li on li.extraction_id = r.current_extraction_id
			where r.id = $1 and li.description is not null and li.description <> '' order by li.amount_minor desc nulls last, li.position limit 1`,
			*in.ReceiptID).Scan(&line); err != nil && !database.IsNoRows(err) {
			return nil, err
		}
		if line != nil {
			p.Name = line
		}
		if date != nil {
			d := owned.Day(*date)
			p.purchased = &d
		}
		if total != nil && cur != nil && *total > 0 {
			p.price, p.cur = total, *cur
		}
		if in.TransactionID == nil {
			in.TransactionID = rTx
		}
	}
	if in.TransactionID != nil {
		var desc, merchant *string
		var cat, receipt *uuid.UUID
		var on time.Time
		amount, cur, err := expenseAmount(ctx, tx, uid, *in.TransactionID, scope+".transaction_id")
		if err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `select t.description, m.name, t.category_id, t.local_date, t.receipt_id from transactions t
			left join merchants m on m.id = t.merchant_id where t.id = $1`, *in.TransactionID).Scan(&desc, &merchant, &cat, &on, &receipt); err != nil {
			return nil, err
		}
		p.TransactionID = in.TransactionID
		rows, err := tx.Query(ctx, `select id, name, status, purchase_price_minor, currency, version from owned_items where transaction_id = $1
			and user_id = $2 order by created_at`, *in.TransactionID, uid)
		if err != nil {
			return nil, err
		}
		p.ExistingItems, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (OwnedItemRef, error) {
			var o OwnedItemRef
			var pm int64
			var c string
			err := r.Scan(&o.ID, &o.Name, &o.Status, &pm, &c, &o.Version)
			o.Price = apitypes.M(pm, c)
			return o, err
		})
		if err != nil {
			return nil, err
		}
		if p.ExistingItems == nil {
			p.ExistingItems = []OwnedItemRef{}
		}
		var used int64
		for _, e := range p.ExistingItems {
			p.others = append(p.others, e.Price.AmountMinor)
			used += e.Price.AmountMinor
		}
		left := owned.Remaining(amount, p.others)
		p.cur, p.price, p.txAmount = cur, &left, &amount
		p.TransactionAmount, p.SharesUsed = apitypes.MP(&amount, cur), apitypes.MP(&used, cur)
		if p.Name == nil {
			switch {
			case desc != nil && strings.TrimSpace(*desc) != "":
				p.Name = desc
			case merchant != nil:
				p.Name = merchant
			}
		}
		if p.SellerName == nil {
			p.SellerName = merchant
		}
		if p.CategoryID == nil {
			p.CategoryID = cat
		}
		d := owned.Day(on)
		p.purchased = &d
		if p.ReceiptID == nil && receipt != nil {
			p.ReceiptID = receipt
		}
	}
	if p.ReceiptID != nil {
		rows, err := tx.Query(ctx, `select rf.file_id from receipt_files rf join files f on f.id = rf.file_id
			where rf.receipt_id = $1 and rf.user_id = $2 and f.status = 'ready' order by rf.page_no`, *p.ReceiptID, uid)
		if err != nil {
			return nil, err
		}
		if p.InvoiceFileIDs, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			return nil, err
		}
		if p.InvoiceFileIDs == nil {
			p.InvoiceFileIDs = []uuid.UUID{}
		}
	}
	if p.Name != nil {
		n := clip(strings.TrimSpace(*p.Name), 120)
		p.Name = &n
	}
	if p.SellerName != nil {
		n := clip(strings.TrimSpace(*p.SellerName), 120)
		p.SellerName = &n
	}
	if p.price != nil {
		p.Price = apitypes.MP(p.price, p.cur)
	}
	p.PurchasedOn = dateStrP(p.purchased)
	return p, nil
}

// Create creates an item (idempotent per key). Reminders follow from its
// dates; the receipt's pages become the invoice.
func (s *Service) Create(ctx context.Context, key string, in OwnedItemInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.create", in, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		return s.create(ctx, tx, uid, in, "", nil)
	})
}

type itemValues struct {
	name, cur                         string
	category                          *uuid.UUID
	room, model, serial, seller, note *string
	price                             int64
	purchased                         time.Time
	returnDays, warrMonths, deprYears *int16
	warrStarts                        string
	warrStartOn                       *time.Time
	current                           *int64
	currentOn                         *time.Time
	usageMethod, estPeriod, unit      *string
	estCount                          *int16
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// values validates the editable fields (shared by create and update).
func (s *Service) values(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in OwnedItemInput, today time.Time, v *itemValues) error {
	var err error
	if in.Name != "" {
		n, err := cleanText("body.name", in.Name, 120)
		if err != nil {
			return err
		}
		if n != nil {
			v.name = *n
		}
	}
	if strings.TrimSpace(v.name) == "" {
		return apperr.FieldError("body.name", "Name the item.")
	}
	if in.CategoryID != nil {
		if err := checkCategory(ctx, tx, uid, *in.CategoryID, "body.category_id"); err != nil {
			return err
		}
		v.category = in.CategoryID
	}
	for _, f := range []struct {
		field, val string
		max        int
		dst        **string
		ident      bool
	}{{"body.room", in.Room, 60, &v.room, false}, {"body.model", in.Model, 80, &v.model, true}, {"body.serial_number", in.SerialNumber, 80, &v.serial, true},
		{"body.seller_name", in.SellerName, 120, &v.seller, false}, {"body.notes", in.Notes, 2000, &v.note, false}} {
		if f.val == "" {
			continue
		}
		cleanFn := cleanText
		if f.ident {
			cleanFn = cleanIdent
		}
		if *f.dst, err = cleanFn(f.field, f.val, f.max); err != nil {
			return err
		}
	}
	if in.PurchasedOn != "" {
		if v.purchased, err = parseDate("body.purchased_on", in.PurchasedOn); err != nil {
			return err
		}
	}
	if v.purchased.After(today) {
		return apperr.FieldError("body.purchased_on", "The purchase date cannot be in the future.")
	}
	switch in.ReturnWindowDays {
	case 0:
	case 7, 10, 15, 30:
		v.returnDays = nullable16(in.ReturnWindowDays)
	default:
		return apperr.FieldError("body.return_window_days", "Choose 7, 10, 15 or 30 days.")
	}
	if in.WarrantyMonths > 0 {
		v.warrMonths = nullable16(in.WarrantyMonths)
	}
	switch in.WarrantyStarts {
	case "", "purchase":
		if v.warrStarts != "carried_over" {
			v.warrStarts, v.warrStartOn = "purchase", nil
		}
	case "installation":
		if in.InstalledOn == "" {
			return apperr.FieldError("body.installed_on", "Enter the installation date.")
		}
		on, err := parseDate("body.installed_on", in.InstalledOn)
		if err != nil {
			return err
		}
		if on.Before(v.purchased) {
			return apperr.FieldError("body.installed_on", "Installation cannot be before the purchase.")
		}
		v.warrStarts, v.warrStartOn = "installation", &on
	default:
		return apperr.FieldError("body.warranty_starts", "Choose purchase or installation.")
	}
	if in.CurrentValue != "" {
		cv, err := finance.ParseSignedAmount("body.current_value", in.CurrentValue, v.cur)
		if err != nil {
			return err
		}
		if cv < 0 {
			return apperr.FieldError("body.current_value", "Amount cannot be negative.")
		}
		v.current, v.currentOn = &cv, &today
	}
	if in.DepreciationYears > 0 {
		v.deprYears = nullable16(in.DepreciationYears)
	}
	if in.UsageMethod != "" {
		m := in.UsageMethod
		v.usageMethod, v.estCount, v.estPeriod = &m, nil, nil
		switch m {
		case owned.UsesEstimated:
			if in.UsageEstimateCount <= 0 || in.UsageEstimatePeriod == "" {
				return apperr.FieldError("body.usage_estimate_count", "Say about how often you use it (e.g. 5 times a week).")
			}
			v.estCount, v.estPeriod = nullable16(in.UsageEstimateCount), strOrNil(in.UsageEstimatePeriod)
		case owned.UsesReadings:
			if in.UsageUnit == "" && v.unit == nil {
				return apperr.FieldError("body.usage_unit", "Choose km or hours.")
			}
		case owned.UsesCheckIns:
		default:
			return apperr.FieldError("body.usage_method", "Choose check_ins, estimated or readings.")
		}
	}
	if in.UsageUnit != "" {
		v.unit = strOrNil(in.UsageUnit)
	}
	return nil
}

// create inserts an item inside tx. replacedFrom carries a warranty over
// from the item a claim replaced.
func (s *Service) create(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in OwnedItemInput, source string, replacedFrom *itemRow) (uuid.UUID, error) {
	if err := checkCap(ctx, tx, uid); err != nil {
		return uuid.Nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	today := s.today(u.Loc)
	p, err := s.prefill(ctx, tx, uid, in, "body")
	if err != nil {
		return uuid.Nil, err
	}
	v := itemValues{cur: u.BaseCurrency, purchased: today, warrStarts: "purchase", category: p.CategoryID}
	if p.Name != nil {
		v.name = *p.Name
	}
	if p.cur != "" {
		v.cur = p.cur
	}
	if p.purchased != nil {
		v.purchased = *p.purchased
	}
	if p.SellerName != nil && in.SellerName == "" {
		v.seller = p.SellerName
	}
	if in.Currency != "" {
		if !currency.Valid(in.Currency) {
			return uuid.Nil, apperr.FieldError("body.currency", "Unsupported currency.")
		}
		if p.TransactionID != nil && in.Currency != v.cur {
			return uuid.Nil, apperr.FieldError("body.currency", "The item uses the currency of its transaction.")
		}
		v.cur = in.Currency
	}
	if replacedFrom != nil {
		v.warrStarts, v.warrStartOn = "carried_over", ptr(replacedFrom.warrantyStart())
		v.warrMonths = replacedFrom.warrMonths
		v.unit = replacedFrom.usageUnit
	}
	if err := s.values(ctx, tx, uid, in, today, &v); err != nil {
		return uuid.Nil, err
	}
	switch {
	case in.Price != "":
		if v.price, err = finance.ParseSignedAmount("body.price", in.Price, v.cur); err != nil {
			return uuid.Nil, err
		}
		if v.price < 0 {
			return uuid.Nil, apperr.FieldError("body.price", "Amount cannot be negative.")
		}
	case p.price != nil:
		v.price = *p.price
	case replacedFrom != nil:
		v.price = 0
	default:
		return uuid.Nil, apperr.FieldError("body.price", "Enter the price (0 for a gift).")
	}
	if p.TransactionID != nil {
		// Lock the transaction so concurrent items cannot both take the last share.
		if _, err := tx.Exec(ctx, `select 1 from transactions where id = $1 for update`, *p.TransactionID); err != nil {
			return uuid.Nil, err
		}
		var others []int64
		if err := tx.QueryRow(ctx, `select coalesce(array_agg(purchase_price_minor), '{}') from owned_items where transaction_id = $1`,
			*p.TransactionID).Scan(&others); err != nil {
			return uuid.Nil, err
		}
		if err := owned.CheckShare(*p.txAmount, others, v.price); err != nil {
			left := owned.Remaining(*p.txAmount, others)
			return uuid.Nil, apperr.Rule("price_share_exceeded",
				"The items backed by this transaction would add up to more than its amount. At most "+apitypes.M(left, v.cur).Amount+" is left.",
				map[string]string{"remaining": apitypes.M(left, v.cur).Amount, "currency": v.cur, "transaction_amount": apitypes.M(*p.txAmount, v.cur).Amount})
		}
	}
	if in.ParentItemID != nil {
		if err := checkParent(ctx, tx, uid, uuid.Nil, *in.ParentItemID); err != nil {
			return uuid.Nil, err
		}
	}
	if source == "" {
		switch {
		case p.WishlistItemID != nil:
			source = "wishlist"
		case p.TransactionID != nil:
			source = "transaction"
		case p.ReceiptID != nil:
			source = "receipt"
		default:
			source = "manual"
		}
	}
	var replaced *uuid.UUID
	if replacedFrom != nil {
		replaced = &replacedFrom.ID
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into owned_items (id, user_id, name, category_id, room, model, serial_number, seller_name, notes, currency,
		purchase_price_minor, purchased_on, source, transaction_id, receipt_id, wishlist_item_id, parent_item_id, replaced_item_id, return_window_days,
		warranty_months, warranty_starts, warranty_start_on, current_value_minor, current_value_on, depreciation_years, usage_method,
		usage_estimate_count, usage_estimate_period, usage_unit)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29)`,
		id, uid, v.name, v.category, v.room, v.model, v.serial, v.seller, v.note, v.cur, v.price, v.purchased, source, p.TransactionID, p.ReceiptID,
		p.WishlistItemID, in.ParentItemID, replaced, v.returnDays, v.warrMonths, v.warrStarts, v.warrStartOn, v.current, v.currentOn, v.deprYears,
		v.usageMethod, v.estCount, v.estPeriod, v.unit); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `insert into owned_item_events (item_id, user_id, kind, to_status) values ($1,$2,'created','owned')`, id, uid); err != nil {
		return uuid.Nil, err
	}
	x, err := s.load(ctx, tx, uid, id, true)
	if err != nil {
		return uuid.Nil, err
	}
	for i, c := range in.Coverages {
		cv, err := s.coverageValues(ctx, tx, uid, x, c, fmt.Sprintf("body.coverages[%d]", i))
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := s.insertCoverage(ctx, tx, uid, x, cv); err != nil {
			return uuid.Nil, err
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, f := range p.InvoiceFileIDs {
		seen[f] = true
		if _, err := tx.Exec(ctx, `insert into owned_item_documents (item_id, file_id, user_id, kind, position) values ($1,$2,$3,'invoice',$4)
			on conflict do nothing`, id, f, uid, len(seen)-1); err != nil {
			return uuid.Nil, err
		}
	}
	for i, d := range in.Documents {
		if seen[d.FileID] {
			continue
		}
		seen[d.FileID] = true
		if err := attachDocument(ctx, tx, uid, id, d, fmt.Sprintf("body.documents[%d]", i)); err != nil {
			return uuid.Nil, err
		}
	}
	if p.WishlistItemID != nil {
		if err := s.Wishlist.Attach(ctx, tx, uid, *p.WishlistItemID, id); err != nil {
			return uuid.Nil, err
		}
	}
	return id, s.audit(ctx, tx, uid, id, "created", map[string]any{"source": source, "currency": v.cur})
}

// OwnedItemPatch edits an item (only the fields sent change).
type OwnedItemPatch struct {
	Version             int32      `json:"version" doc:"Current version (409 VERSION_CONFLICT when stale)"`
	Name                *string    `json:"name,omitempty" maxLength:"120"`
	CategoryID          *uuid.UUID `json:"category_id,omitempty"`
	Room                *string    `json:"room,omitempty" maxLength:"60"`
	Model               *string    `json:"model,omitempty" maxLength:"80"`
	SerialNumber        *string    `json:"serial_number,omitempty" maxLength:"80"`
	SellerName          *string    `json:"seller_name,omitempty" maxLength:"120"`
	Notes               *string    `json:"notes,omitempty" maxLength:"2000"`
	Price               *string    `json:"price,omitempty" doc:"The share when a transaction backs several items (422 price_share_exceeded)"`
	PurchasedOn         *string    `json:"purchased_on,omitempty"`
	ReturnWindowDays    *int       `json:"return_window_days,omitempty" enum:"0,7,10,15,30" doc:"0 removes it"`
	WarrantyMonths      *int       `json:"warranty_months,omitempty" minimum:"0" maximum:"240" doc:"0 removes it"`
	WarrantyStarts      *string    `json:"warranty_starts,omitempty" enum:"purchase,installation"`
	InstalledOn         *string    `json:"installed_on,omitempty"`
	CurrentValue        *string    `json:"current_value,omitempty" doc:"Empty string removes it"`
	DepreciationYears   *int       `json:"depreciation_years,omitempty" minimum:"0" maximum:"50" doc:"0 turns it off"`
	UsageMethod         *string    `json:"usage_method,omitempty" enum:"check_ins,estimated,readings,none"`
	UsageEstimateCount  *int       `json:"usage_estimate_count,omitempty" minimum:"0" maximum:"1000"`
	UsageEstimatePeriod *string    `json:"usage_estimate_period,omitempty" enum:"day,week,month"`
	UsageUnit           *string    `json:"usage_unit,omitempty" enum:"km,hours"`
	ParentItemID        *uuid.UUID `json:"parent_item_id,omitempty" doc:"Make this an accessory of one of your items (its price then counts in that item's cost of ownership). One level only: the parent cannot be an accessory, and an item with accessories cannot become one (422 VALIDATION_ERROR on body.parent_item_id, codes accessory_parent_invalid, accessory_of_itself, accessory_parent_is_accessory, accessory_has_accessories, accessory_parent_ended (the parent's life has ended)). clear parent_item_id unlinks it"`
	Clear               []string   `json:"clear,omitempty" enum:"category_id,room,model,serial_number,seller_name,notes,parent_item_id" maxItems:"7"`
}

// Update edits an item.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p OwnedItemPatch) (*OwnedItemDetail, error) {
	return s.mutateLocked(ctx, id, p.Version, "updated", p.ParentItemID != nil, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		today := s.today(u.Loc)
		v := itemValues{name: x.Name, cur: x.cur, category: x.CategoryID, room: x.Room, model: x.Model, serial: x.SerialNumber, seller: x.SellerName,
			note: x.notes, price: x.price, purchased: x.purchased, returnDays: x.ReturnWindowDays, warrMonths: x.warrMonths, warrStarts: x.warrStarts,
			warrStartOn: x.warrStartOn, current: x.currentValue, currentOn: x.currentOn, deprYears: x.DepreciationYears, usageMethod: x.usageMethod,
			estCount: x.estCount, estPeriod: x.estPeriod, unit: x.usageUnit}
		in := OwnedItemInput{CategoryID: p.CategoryID}
		set := func(dst *string, src *string) {
			if src != nil {
				*dst = *src
			}
		}
		set(&in.Name, p.Name)
		set(&in.Room, p.Room)
		set(&in.Model, p.Model)
		set(&in.SerialNumber, p.SerialNumber)
		set(&in.SellerName, p.SellerName)
		set(&in.Notes, p.Notes)
		set(&in.PurchasedOn, p.PurchasedOn)
		set(&in.InstalledOn, p.InstalledOn)
		set(&in.UsageEstimatePeriod, p.UsageEstimatePeriod)
		set(&in.UsageUnit, p.UsageUnit)
		if p.Name != nil && strings.TrimSpace(*p.Name) == "" {
			return nil, apperr.FieldError("body.name", "Name the item.")
		}
		if p.ReturnWindowDays != nil {
			in.ReturnWindowDays = *p.ReturnWindowDays
			if *p.ReturnWindowDays == 0 {
				v.returnDays = nil
			}
		} else if x.ReturnWindowDays != nil {
			in.ReturnWindowDays = int(*x.ReturnWindowDays)
		}
		if p.WarrantyMonths != nil {
			in.WarrantyMonths = *p.WarrantyMonths
			if *p.WarrantyMonths == 0 {
				v.warrMonths = nil
			}
		}
		if p.WarrantyStarts != nil {
			in.WarrantyStarts = *p.WarrantyStarts
			if *p.WarrantyStarts == "installation" && p.InstalledOn == nil && x.warrStartOn != nil {
				in.InstalledOn = dateStr(*x.warrStartOn)
			}
		} else if x.warrStarts == "installation" {
			in.WarrantyStarts = "installation"
			if p.InstalledOn == nil {
				in.InstalledOn = dateStr(*x.warrStartOn)
			}
		}
		if p.CurrentValue != nil {
			if *p.CurrentValue == "" {
				v.current, v.currentOn = nil, nil
			} else {
				in.CurrentValue = *p.CurrentValue
			}
		}
		if p.DepreciationYears != nil {
			in.DepreciationYears = *p.DepreciationYears
			if *p.DepreciationYears == 0 {
				v.deprYears = nil
			}
		}
		if p.UsageMethod != nil {
			if *p.UsageMethod == "none" {
				v.usageMethod, v.estCount, v.estPeriod = nil, nil, nil
			} else {
				in.UsageMethod = *p.UsageMethod
				if p.UsageEstimateCount != nil {
					in.UsageEstimateCount = *p.UsageEstimateCount
				} else if x.estCount != nil {
					in.UsageEstimateCount = int(*x.estCount)
				}
				if in.UsageEstimatePeriod == "" && x.estPeriod != nil {
					in.UsageEstimatePeriod = *x.estPeriod
				}
			}
		}
		if err := s.values(ctx, tx, uid, in, today, &v); err != nil {
			return nil, err
		}
		for _, c := range p.Clear {
			switch c {
			case "category_id":
				v.category = nil
			case "room":
				v.room = nil
			case "model":
				v.model = nil
			case "serial_number":
				v.serial = nil
			case "seller_name":
				v.seller = nil
			case "notes":
				v.note = nil
			}
		}
		if p.Price != nil {
			if v.price, err = finance.ParseSignedAmount("body.price", *p.Price, x.cur); err != nil {
				return nil, err
			}
			if v.price < 0 {
				return nil, apperr.FieldError("body.price", "Amount cannot be negative.")
			}
			if x.TransactionID != nil {
				amount, _, err := expenseAmount(ctx, tx, uid, *x.TransactionID, "body.price")
				if err == nil {
					if _, err := tx.Exec(ctx, `select 1 from transactions where id = $1 for update`, *x.TransactionID); err != nil {
						return nil, err
					}
					var others []int64
					if err := tx.QueryRow(ctx, `select coalesce(array_agg(purchase_price_minor), '{}') from owned_items where transaction_id = $1 and id <> $2`,
						*x.TransactionID, x.ID).Scan(&others); err != nil {
						return nil, err
					}
					if owned.CheckShare(amount, others, v.price) != nil {
						left := owned.Remaining(amount, others)
						return nil, apperr.Rule("price_share_exceeded",
							"The items backed by this transaction would add up to more than its amount. At most "+apitypes.M(left, x.cur).Amount+" is left.",
							map[string]string{"remaining": apitypes.M(left, x.cur).Amount, "currency": x.cur, "transaction_amount": apitypes.M(amount, x.cur).Amount})
					}
				}
			}
		}
		parent := x.ParentItemID
		changes := map[string]any{}
		for _, c := range p.Clear {
			if c == "parent_item_id" {
				if p.ParentItemID != nil {
					return nil, apperr.FieldError("body.clear", "A field cannot be both sent and cleared: parent_item_id.")
				}
				parent = nil
			}
		}
		if p.ParentItemID != nil {
			if err := checkParent(ctx, tx, uid, x.ID, *p.ParentItemID); err != nil {
				return nil, err
			}
			parent = p.ParentItemID
		}
		if !sameID(parent, x.ParentItemID) {
			changes["parent_item_id"] = parent
		}
		_, err = tx.Exec(ctx, `update owned_items set name = $2, category_id = $3, room = $4, model = $5, serial_number = $6, seller_name = $7, notes = $8,
			purchase_price_minor = $9, purchased_on = $10, return_window_days = $11, warranty_months = $12, warranty_starts = $13, warranty_start_on = $14,
			current_value_minor = $15, current_value_on = $16, depreciation_years = $17, usage_method = $18, usage_estimate_count = $19,
			usage_estimate_period = $20, usage_unit = $21, parent_item_id = $22 where id = $1`,
			x.ID, v.name, v.category, v.room, v.model, v.serial, v.seller, v.note, v.price, v.purchased, v.returnDays, v.warrMonths, v.warrStarts,
			v.warrStartOn, v.current, v.currentOn, v.deprYears, v.usageMethod, v.estCount, v.estPeriod, v.unit, parent)
		return changes, err
	})
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// Detail codes of an invalid accessory link (body.parent_item_id).
const (
	CodeParentInvalid       = "accessory_parent_invalid"
	CodeParentSelf          = "accessory_of_itself"
	CodeParentIsAccessory   = "accessory_parent_is_accessory"
	CodeAccessoryHasOwnList = "accessory_has_accessories"
	CodeParentEnded         = "accessory_parent_ended"
)

// lockAccessoryLinks serializes the accessory links of one person
// (transaction-scoped advisory lock). Taking it again in the same
// transaction is harmless.
func lockAccessoryLinks(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('owned_items.parent:' || $1::text, 0))`, uid)
	return err
}

// checkParent checks that item (uuid.Nil for a new item) may become an
// accessory of parent: parent is one of the caller's items still in their
// life, not the item itself, not an accessory, and the item has no
// accessories of its own. One level only, so no cycle can form. Accessory
// links of one person are serialized (lockAccessoryLinks), so two
// concurrent changes cannot each pass the check and nest items; a PATCH
// takes the lock before its row lock (mutateLocked), so concurrent links
// queue instead of deadlocking.
func checkParent(ctx context.Context, tx pgx.Tx, uid, item, parent uuid.UUID) error {
	if err := lockAccessoryLinks(ctx, tx, uid); err != nil {
		return err
	}
	if parent == item {
		return apperr.FieldCode("body.parent_item_id", CodeParentSelf, "An item cannot be its own accessory.", nil)
	}
	var grand *uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `select parent_item_id, status from owned_items where id = $1 and user_id = $2`, parent, uid).Scan(&grand, &status)
	if database.IsNoRows(err) {
		return apperr.FieldCode("body.parent_item_id", CodeParentInvalid, "Choose one of your items.", nil)
	}
	if err != nil {
		return err
	}
	// An item whose life has ended keeps its history: its cost of
	// ownership does not gain accessories afterwards.
	if owned.Terminal(status) {
		return apperr.FieldCode("body.parent_item_id", CodeParentEnded, "That item's life has ended. Choose an item you still have.",
			map[string]string{"status": status})
	}
	if grand != nil {
		return apperr.FieldCode("body.parent_item_id", CodeParentIsAccessory, "That item is an accessory itself. Choose the main item.", nil)
	}
	if item != uuid.Nil {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from owned_items where parent_item_id = $1 and user_id = $2`, item, uid).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return apperr.FieldCode("body.parent_item_id", CodeAccessoryHasOwnList, "This item has accessories of its own, so it cannot be an accessory.",
				map[string]string{"accessories": itoa(n)})
		}
	}
	return nil
}

// Rooms lists the rooms the caller used (for filters and suggestions).
func (s *Service) Rooms(ctx context.Context) ([]string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select min(room) from owned_items where user_id = $1 and room is not null group by lower(room) order by 1 limit 200`, uid)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if out == nil {
		out = []string{}
	}
	return out, database.MapError(err)
}
