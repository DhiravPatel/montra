// Package ownership implements Things I Own (docs/PENDING_FEATURE.md §5,
// docs/FEATURES.md §3.38): a purchase becomes an item with a life. Items
// keep their return window, warranty, extended warranty and insurance,
// service schedules and log, usage readings and check-ins, claims and
// claim packs, and the end of their life. Total cost of ownership is
// itemized per currency (never added across currencies), cost per use is a
// falling curve, and estimated figures (estimated uses, depreciation) are
// always flagged as estimates. Reminders fire exactly once per threshold
// (durable sent-markers) and stop when the item ends its life. Everything
// is private to its owner: anyone else gets 404. No warranty data is ever
// fetched from outside and nothing is decided by AI.
package ownership

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/storage"
)

// Service implements Things I Own.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Files   *files.Service
	Store   storage.Store
	Cfg     *config.Config
	// Wishlist connects Think Twice ("Track this item" and the regret
	// check shown on both); nil leaves wishlist links unavailable.
	Wishlist WishlistLink
	// Gifts records a given-away item as a gift given in the Gift
	// Register; nil leaves that option unavailable.
	Gifts GiftRecorder
	Now   func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the calendar date in loc.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return owned.Day(s.now().In(loc))
}

// Item fair-use cap (GET /limits max_owned_items): every item counts,
// ended ones included (they keep their history).
const itemsQ = `select count(*) from owned_items where user_id = $1`

// Warnings on an item.
const (
	WarnTransactionVoided = "linked_transaction_voided"
)

// OwnedWarranty is the manufacturer warranty.
type OwnedWarranty struct {
	Months  int16  `json:"months"`
	Starts  string `json:"starts" enum:"purchase,installation,carried_over" doc:"carried_over: a replacement keeps the replaced item's warranty"`
	StartOn string `json:"start_on" doc:"First covered day"`
	EndsOn  string `json:"ends_on" doc:"Last covered day"`
}

// OwnedValue is what an item is worth for the inventory.
type OwnedValue struct {
	Amount    apitypes.Money `json:"amount"`
	Basis     string         `json:"basis" enum:"purchase,current,depreciated" doc:"purchase price, the current value you entered, or straight-line depreciation"`
	Estimated bool           `json:"estimated" doc:"True for depreciation: always show it as \"estimated\""`
	AsOf      *string        `json:"as_of,omitempty" doc:"When you entered the current value"`
}

// OwnedUsageSettings says how uses are counted for cost per use.
type OwnedUsageSettings struct {
	Method         string  `json:"method" enum:"check_ins,estimated,readings"`
	EstimateCount  *int16  `json:"estimate_count,omitempty" doc:"Estimated: uses per period"`
	EstimatePeriod *string `json:"estimate_period,omitempty" enum:"day,week,month"`
	Unit           *string `json:"unit,omitempty" enum:"km,hours" doc:"Readings: what the readings measure"`
}

// OwnedItem is one item (list view).
type OwnedItem struct {
	ID                uuid.UUID           `json:"id"`
	Name              string              `json:"name"`
	CategoryID        *uuid.UUID          `json:"category_id,omitempty"`
	CategoryName      *string             `json:"category_name,omitempty"`
	Room              *string             `json:"room,omitempty" doc:"Room or where it is kept"`
	Model             *string             `json:"model,omitempty"`
	SerialNumber      *string             `json:"serial_number,omitempty"`
	SellerName        *string             `json:"seller_name,omitempty"`
	Price             apitypes.Money      `json:"price" doc:"Purchase price: this item's share when one transaction backs several items"`
	PurchasedOn       string              `json:"purchased_on"`
	Source            string              `json:"source" enum:"manual,transaction,receipt,wishlist,replacement"`
	TransactionID     *uuid.UUID          `json:"transaction_id,omitempty" doc:"The purchase in your transactions"`
	ReceiptID         *uuid.UUID          `json:"receipt_id,omitempty"`
	WishlistItemID    *uuid.UUID          `json:"wishlist_item_id,omitempty" doc:"Think Twice item it came from"`
	ParentItemID      *uuid.UUID          `json:"parent_item_id,omitempty" doc:"Accessory of this item"`
	AccessoryCount    int                 `json:"accessory_count" doc:"Items linked to this one as accessories (an item with accessories cannot become an accessory)"`
	ReplacedItemID    *uuid.UUID          `json:"replaced_item_id,omitempty" doc:"A replacement: the item a claim replaced"`
	Status            string              `json:"status" enum:"owned,lent,in_repair,sold,given_away,discarded,lost,stolen"`
	Badges            []string            `json:"badges" enum:"returnable,in_warranty,extended_warranty,insured,out_of_warranty" doc:"Computed today; none once the item's life has ended"`
	ReturnWindowDays  *int16              `json:"return_window_days,omitempty" enum:"7,10,15,30"`
	ReturnClosesOn    *string             `json:"return_closes_on,omitempty" doc:"Last day to return it"`
	Warranty          *OwnedWarranty      `json:"warranty,omitempty"`
	CoverageEndsOn    *string             `json:"coverage_ends_on,omitempty" doc:"The soonest upcoming end of a warranty, extended warranty or insurance"`
	NextServiceDueOn  *string             `json:"next_service_due_on,omitempty" doc:"Soonest date-based service due"`
	ServiceDue        bool                `json:"service_due" doc:"A schedule is due now (by date or usage)"`
	Value             OwnedValue          `json:"value"`
	CurrentValue      *apitypes.Money     `json:"current_value,omitempty"`
	DepreciationYears *int16              `json:"depreciation_years,omitempty" doc:"Straight-line depreciation is on (estimated)"`
	UsageSettings     *OwnedUsageSettings `json:"usage_settings,omitempty" doc:"How uses are counted for cost per use"`
	PhotoFileID       *uuid.UUID          `json:"photo_file_id,omitempty" doc:"First photo (location data refused); read with GET /files/{id}/access"`
	Warnings          []string            `json:"warnings" enum:"linked_transaction_voided" doc:"linked_transaction_voided: the purchase was voided; the item stays"`
	EndedAt           *time.Time          `json:"ended_at,omitempty"`
	Version           int32               `json:"version"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
}

type itemRow struct {
	OwnedItem
	owner         uuid.UUID
	cur           string
	price         int64
	purchased     time.Time
	warrMonths    *int16
	warrStarts    string
	warrStartOn   *time.Time
	currentValue  *int64
	currentOn     *time.Time
	usageMethod   *string
	estCount      *int16
	estPeriod     *string
	usageUnit     *string
	txStatus      *string
	notes         *string
	coverageEnds  []time.Time // extended warranty ends (for badges and reminders)
	extended      []owned.Period
	insurance     []owned.Period
	schedules     []scheduleRow
	latestReading *int64
}

const itemCols = `i.id, i.user_id, i.name, i.category_id, c.name, i.room, i.model, i.serial_number, i.seller_name, i.currency,
	i.purchase_price_minor, i.purchased_on, i.source, i.transaction_id, i.receipt_id, i.wishlist_item_id, i.parent_item_id, i.replaced_item_id,
	i.status, i.return_window_days, i.warranty_months, i.warranty_starts, i.warranty_start_on, i.current_value_minor, i.current_value_on,
	i.depreciation_years, i.usage_method, i.usage_estimate_count, i.usage_estimate_period, i.usage_unit, i.ended_at, i.version, i.created_at,
	i.updated_at, t.status, i.notes,
	(select d.file_id from owned_item_documents d join files f on f.id = d.file_id where d.item_id = i.id and d.kind = 'photo'
	  and f.status = 'ready' order by d.position, d.created_at limit 1)`

const itemFrom = ` from owned_items i left join categories c on c.id = i.category_id left join transactions t on t.id = i.transaction_id`

func scanItem(r pgx.Row) (*itemRow, error) {
	var x itemRow
	if err := r.Scan(&x.ID, &x.owner, &x.Name, &x.CategoryID, &x.CategoryName, &x.Room, &x.Model, &x.SerialNumber, &x.SellerName, &x.cur,
		&x.price, &x.purchased, &x.Source, &x.TransactionID, &x.ReceiptID, &x.WishlistItemID, &x.ParentItemID, &x.ReplacedItemID,
		&x.Status, &x.ReturnWindowDays, &x.warrMonths, &x.warrStarts, &x.warrStartOn, &x.currentValue, &x.currentOn,
		&x.DepreciationYears, &x.usageMethod, &x.estCount, &x.estPeriod, &x.usageUnit, &x.EndedAt, &x.Version, &x.CreatedAt,
		&x.UpdatedAt, &x.txStatus, &x.notes, &x.PhotoFileID); err != nil {
		return nil, err
	}
	x.purchased = owned.Day(x.purchased)
	x.Price, x.PurchasedOn = apitypes.M(x.price, x.cur), dateStr(x.purchased)
	x.CurrentValue = apitypes.MP(x.currentValue, x.cur)
	if x.usageMethod != nil {
		x.UsageSettings = &OwnedUsageSettings{Method: *x.usageMethod, EstimateCount: x.estCount, EstimatePeriod: x.estPeriod, Unit: x.usageUnit}
	}
	x.Warnings = []string{}
	if x.TransactionID != nil && x.txStatus != nil && *x.txStatus == "voided" {
		x.Warnings = append(x.Warnings, WarnTransactionVoided)
	}
	return &x, nil
}

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

// warrantyStart is the first covered day of the manufacturer warranty.
func (x *itemRow) warrantyStart() time.Time {
	if x.warrStartOn != nil {
		return owned.Day(*x.warrStartOn)
	}
	return x.purchased
}

func (x *itemRow) coverageInput() owned.CoverageInput {
	c := owned.CoverageInput{Status: x.Status, PurchasedOn: x.purchased, WarrantyStart: x.warrantyStart(), Extended: x.extended, Insurance: x.insurance}
	if x.ReturnWindowDays != nil {
		c.ReturnWindowDays = int(*x.ReturnWindowDays)
	}
	if x.warrMonths != nil {
		c.WarrantyMonths = int(*x.warrMonths)
	}
	return c
}

// finish computes the derived fields (badges, dates, value) for today.
func (x *itemRow) finish(today time.Time) {
	cov := x.coverageInput()
	x.Badges = owned.Badges(cov, today)
	if x.ReturnWindowDays != nil {
		x.ReturnClosesOn = dateStrP(ptr(owned.ReturnClosesOn(x.purchased, int(*x.ReturnWindowDays))))
	}
	var ends []time.Time
	if e := cov.ManufacturerEnds(); e != nil {
		x.Warranty = &OwnedWarranty{Months: *x.warrMonths, Starts: x.warrStarts, StartOn: dateStr(x.warrantyStart()), EndsOn: dateStr(*e)}
		ends = append(ends, *e)
	}
	for _, p := range x.extended {
		ends = append(ends, p.Ends)
	}
	for _, p := range x.insurance {
		ends = append(ends, p.Ends)
	}
	var soonest *time.Time
	for _, e := range ends {
		if !e.Before(today) && (soonest == nil || e.Before(*soonest)) {
			v := e
			soonest = &v
		}
	}
	if !owned.Terminal(x.Status) {
		x.CoverageEndsOn = dateStrP(soonest)
	}
	var due *time.Time
	for _, sc := range x.schedules {
		if sc.nextOn != nil && (due == nil || sc.nextOn.Before(*due)) {
			v := *sc.nextOn
			due = &v
		}
		if ok, _ := owned.Due(sc.domain(), today, x.latestReading); ok && !owned.Terminal(x.Status) {
			x.ServiceDue = true
		}
	}
	if !owned.Terminal(x.Status) {
		x.NextServiceDueOn = dateStrP(due)
	}
	x.Value = x.value(today)
}

func (x *itemRow) value(today time.Time) OwnedValue {
	switch {
	case x.currentValue != nil:
		return OwnedValue{Amount: apitypes.M(*x.currentValue, x.cur), Basis: "current", AsOf: dateStrP(x.currentOn)}
	case x.DepreciationYears != nil:
		return OwnedValue{Amount: apitypes.M(owned.StraightLine(x.price, x.purchased, today, int(*x.DepreciationYears)), x.cur),
			Basis: "depreciated", Estimated: true}
	}
	return OwnedValue{Amount: apitypes.M(x.price, x.cur), Basis: "purchase"}
}

func ptr[T any](v T) *T { return &v }

// attach loads the coverages, schedules and latest reading of items (the
// inputs of badges, reminders and due services) and their accessory counts.
func attach(ctx context.Context, tx pgx.Tx, items []*itemRow) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	by := map[uuid.UUID]*itemRow{}
	for i, it := range items {
		ids[i], by[it.ID] = it.ID, it
	}
	rows, err := tx.Query(ctx, `select item_id, kind, starts_on, ends_on from owned_item_coverages where item_id = any($1) and removed_at is null
		order by ends_on`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var kind string
		var p owned.Period
		if err := rows.Scan(&id, &kind, &p.Starts, &p.Ends); err != nil {
			rows.Close()
			return err
		}
		x := by[id]
		if x == nil {
			continue
		}
		p.Ends = owned.Day(p.Ends)
		if kind == CoverExtended {
			x.extended = append(x.extended, p)
			x.coverageEnds = append(x.coverageEnds, p.Ends)
		} else {
			x.insurance = append(x.insurance, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select item_id, `+scheduleCols+` from owned_item_service_schedules s where item_id = any($1) and removed_at is null
		order by created_at`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		sc, err := scanSchedule(rows, &id)
		if err != nil {
			rows.Close()
			return err
		}
		if x := by[id]; x != nil {
			x.schedules = append(x.schedules, *sc)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select parent_item_id, count(*)::int from owned_items where parent_item_id = any($1) group by parent_item_id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return err
		}
		if x := by[id]; x != nil {
			x.AccessoryCount = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select distinct on (item_id) item_id, reading from owned_item_usage where item_id = any($1) and kind = 'reading'
		order by item_id, reading desc`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var r int64
		if err := rows.Scan(&id, &r); err != nil {
			return err
		}
		if x := by[id]; x != nil {
			x.latestReading = &r
		}
	}
	return rows.Err()
}

// load reads one of the caller's items (404 for anyone else's).
func (s *Service) load(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*itemRow, error) {
	q := `select ` + itemCols + itemFrom + ` where i.id = $1 and i.user_id = $2`
	if lock {
		q += ` for update of i`
	}
	x, err := scanItem(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("owned item")
	}
	if err != nil {
		return nil, err
	}
	if err := attach(ctx, tx, []*itemRow{x}); err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	x.finish(s.today(u.Loc))
	return x, nil
}

// lock loads an item for a change and checks its version.
func (s *Service) lock(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (*itemRow, error) {
	x, err := s.load(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if version != x.Version {
		return nil, apperr.VersionConflict()
	}
	return x, nil
}

// bump increments an item's version (every change to it or its parts).
func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update owned_items set version = version + 1 where id = $1`, id)
	return err
}

func errEnded(status string) error {
	return apperr.Rule("item_ended", "This item's life has ended, so it cannot be changed. Its history is kept.", map[string]string{"status": status})
}

// ---------------------------------------------------------------- text

var accountRe = regexp.MustCompile(`(?i)\b(?:a/?c|acct|account|policy|folio|ifsc|card)\b[^0-9]{0,20}\d[\d -]{7,}\d`)

// secret reports whether free text holds a card number, a labelled CVV,
// PIN, OTP or password, or a labelled account, card or policy number.
func secret(s string) bool { return textsafe.Secret(s) || accountRe.MatchString(s) }

// cleanText cleans optional free text: nil when empty, contains_secret for
// card, account or policy numbers.
func cleanText(field, s string, maxRunes int) (*string, error) {
	return clean(field, s, maxRunes, secret)
}

// cleanIdent cleans a serial or model number: long digit runs are allowed
// (an IMEI passes the Luhn check), labelled secrets are not.
func cleanIdent(field, s string, maxRunes int) (*string, error) {
	return clean(field, s, maxRunes, func(v string) bool { return textsafe.LabelledSecret(v) || accountRe.MatchString(v) })
}

func clean(field, s string, maxRunes int, isSecret func(string) bool) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, nil
	}
	if isSecret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card, account or policy numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

// CodeMaskedOnly is the detail code for a reference longer than 4
// characters where only the last 4 may be kept.
const CodeMaskedOnly = "masked_only"

var labelRe = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)

// policyLabel accepts the last 4 letters or digits of a policy reference.
func policyLabel(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !labelRe.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, "Keep only the last 4 letters or digits of the policy number.", map[string]string{"max": "4"})
	}
	return &s, nil
}

// checkCategory requires one of the caller's active categories.
func checkCategory(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, field string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from categories where id = $1 and user_id = $2 and status = 'active')`, id, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.FieldError(field, "Choose one of your categories.")
	}
	return nil
}

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return owned.Day(t), err
}

func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "owned_items", itemsQ, caps.OwnedItems)
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }
