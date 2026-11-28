package ownership

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/reports/render"
)

// InventoryTotal is a value total in one currency.
type InventoryTotal struct {
	Value     apitypes.Money `json:"value"`
	Estimated bool           `json:"estimated" doc:"Some values are straight-line depreciation estimates: show \"estimated\""`
}

// InventoryItem is one item in the inventory.
type InventoryItem struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Model        *string    `json:"model,omitempty"`
	SerialNumber *string    `json:"serial_number,omitempty"`
	Status       string     `json:"status" enum:"owned,lent,in_repair"`
	PurchasedOn  string     `json:"purchased_on"`
	Value        OwnedValue `json:"value"`
	PhotoFileID  *uuid.UUID `json:"photo_file_id,omitempty"`
}

// InventoryGroup is a room or category with its items and totals.
type InventoryGroup struct {
	Key    string           `json:"key" doc:"The room, or the category id; empty for items without one"`
	Label  *string          `json:"label,omitempty" doc:"Room name or category name (absent: unassigned)"`
	Count  int              `json:"count"`
	Totals []InventoryTotal `json:"totals" doc:"Per currency (never added together)"`
	Items  []InventoryItem  `json:"items"`
}

// Inventory is the home inventory: items still in your life, grouped.
type Inventory struct {
	GroupBy   string           `json:"group_by" enum:"room,category"`
	Valuation string           `json:"valuation" enum:"value,purchase" doc:"value: the current value you entered, else depreciation (estimated) when on, else the purchase price; purchase: purchase prices only"`
	Groups    []InventoryGroup `json:"groups"`
	Totals    []InventoryTotal `json:"totals" doc:"All groups, per currency"`
	Count     int              `json:"count"`
}

// Inventory groups the caller's items that are still theirs (owned, lent
// or in repair) by room or category.
func (s *Service) Inventory(ctx context.Context, groupBy, valuation string) (*Inventory, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *Inventory
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.inventory(ctx, tx, uid, groupBy, valuation)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) inventory(ctx context.Context, tx pgx.Tx, uid uuid.UUID, groupBy, valuation string) (*Inventory, error) {
	if groupBy == "" {
		groupBy = "room"
	}
	if groupBy != "room" && groupBy != "category" {
		return nil, apperr.FieldError("query.group_by", "Choose room or category.")
	}
	if valuation == "" {
		valuation = "value"
	}
	if valuation != "value" && valuation != "purchase" {
		return nil, apperr.FieldError("query.valuation", "Choose value or purchase.")
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	rows, err := tx.Query(ctx, `select `+itemCols+itemFrom+` where i.user_id = $1 and i.status in ('owned','lent','in_repair')
		order by i.name, i.created_at limit 1001`, uid)
	if err != nil {
		return nil, err
	}
	var items []*itemRow
	for rows.Next() {
		x, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		x.Value = x.value(today)
		items = append(items, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := &Inventory{GroupBy: groupBy, Valuation: valuation, Groups: []InventoryGroup{}, Totals: []InventoryTotal{}, Count: len(items)}
	groups := map[string]*InventoryGroup{}
	var order []string
	all := totals{}
	for _, x := range items {
		key, label := "", (*string)(nil)
		if groupBy == "room" && x.Room != nil {
			key, label = strings.ToLower(*x.Room), x.Room
		}
		if groupBy == "category" && x.CategoryID != nil {
			key, label = x.CategoryID.String(), x.CategoryName
		}
		g, ok := groups[key]
		if !ok {
			g = &InventoryGroup{Key: key, Label: label, Items: []InventoryItem{}}
			groups[key] = g
			order = append(order, key)
		}
		v := x.Value
		if valuation == "purchase" {
			v = OwnedValue{Amount: x.Price, Basis: "purchase"}
		}
		g.Items = append(g.Items, InventoryItem{ID: x.ID, Name: x.Name, Model: x.Model, SerialNumber: x.SerialNumber, Status: x.Status,
			PurchasedOn: x.PurchasedOn, Value: v, PhotoFileID: x.PhotoFileID})
		g.Count++
		all.add(v)
	}
	sort.SliceStable(order, func(i, j int) bool {
		if (order[i] == "") != (order[j] == "") {
			return order[j] == ""
		}
		li, lj := groups[order[i]].Label, groups[order[j]].Label
		return li != nil && lj != nil && strings.ToLower(*li) < strings.ToLower(*lj)
	})
	for _, k := range order {
		g := groups[k]
		t := totals{}
		for _, it := range g.Items {
			t.add(it.Value)
		}
		g.Totals = t.list()
		out.Groups = append(out.Groups, *g)
	}
	out.Totals = all.list()
	return out, nil
}

type totals map[string]*InventoryTotal

func (t totals) add(v OwnedValue) {
	c := v.Amount.Currency
	x, ok := t[c]
	if !ok {
		x = &InventoryTotal{Value: apitypes.M(0, c)}
		t[c] = x
	}
	x.Value = apitypes.M(x.Value.AmountMinor+v.Amount.AmountMinor, c)
	x.Estimated = x.Estimated || v.Estimated
}

func (t totals) list() []InventoryTotal {
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]InventoryTotal, 0, len(keys))
	for _, k := range keys {
		out = append(out, *t[k])
	}
	return out
}

// InventoryExportInput asks for an inventory file.
type InventoryExportInput struct {
	Format    string `json:"format" enum:"pdf,csv"`
	GroupBy   string `json:"group_by,omitempty" enum:"room,category,"`
	Valuation string `json:"valuation,omitempty" enum:"value,purchase,"`
	Photos    bool   `json:"photos,omitempty" doc:"PDF: add each item's first photo as a page"`
}

// InventoryExport is a generated inventory file. Download it with
// POST /owned-items/inventory/exports/{id}/access (short-lived signed
// link, yours only).
type InventoryExport struct {
	FileID    uuid.UUID `json:"file_id"`
	Format    string    `json:"format" enum:"pdf,csv"`
	SizeBytes int64     `json:"size_bytes"`
	ExpiresAt time.Time `json:"expires_at"`
}

// MaxInventoryPhotos bounds the photo pages of an inventory PDF.
const MaxInventoryPhotos = 60

// ExportInventory writes the inventory as PDF or CSV (idempotent per key),
// with serial numbers, and photos in the PDF when asked.
func (s *Service) ExportInventory(ctx context.Context, key string, in InventoryExportInput) (*InventoryExport, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	if in.Format != "pdf" && in.Format != "csv" {
		return nil, false, apperr.FieldError("body.format", "Choose pdf or csv.")
	}
	if s.Store == nil || s.Store.Provider() == "disabled" {
		return nil, false, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is not configured in this environment.")
	}
	var out InventoryExport
	var replayed bool
	var storedKey string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "owned_items.inventory_export", in, func() (InventoryExport, error) {
			inv, err := s.inventory(ctx, tx, uid, in.GroupBy, in.Valuation)
			if err != nil {
				return InventoryExport{}, err
			}
			doc := inventoryDocument(inv, s.today(nil))
			if in.Format == "pdf" && in.Photos {
				n := 0
				for _, g := range inv.Groups {
					for _, it := range g.Items {
						if it.PhotoFileID == nil || n >= MaxInventoryPhotos {
							continue
						}
						data, _, err := s.Files.ReadOwned(ctx, tx, *it.PhotoFileID, uid, PurposePhoto, 15<<20)
						if err != nil {
							continue // a missing photo does not stop the inventory
						}
						if im, ok := jpegPage(data, it.Name); ok {
							doc.Images = append(doc.Images, im)
							n++
						}
					}
				}
			}
			var buf bytes.Buffer
			mime, ext := "text/csv", "csv"
			if in.Format == "pdf" {
				if doc.Rows() > render.MaxPDFRows {
					return InventoryExport{}, apperr.Rule("inventory_too_large", "The inventory is too large for a PDF. Export CSV instead.", nil)
				}
				mime, ext = "application/pdf", "pdf"
				err = render.PDF(&buf, doc)
			} else {
				err = render.CSV(&buf, doc)
			}
			if err != nil {
				return InventoryExport{}, err
			}
			name := "home-inventory-" + s.now().UTC().Format("20060102") + "." + ext
			fileID, k, err := s.storeExport(ctx, tx, uid, PurposeInventory, name, mime, ext, buf.Bytes())
			storedKey = k
			if err != nil {
				return InventoryExport{}, err
			}
			if err := s.audit(ctx, tx, uid, uid, "inventory_exported", map[string]any{"format": in.Format, "items": inv.Count}); err != nil {
				return InventoryExport{}, err
			}
			return InventoryExport{FileID: fileID, Format: in.Format, SizeBytes: int64(buf.Len()), ExpiresAt: s.now().Add(s.Cfg.Product.Retention.ExportFiles)}, nil
		})
		return err
	})
	if err != nil {
		if storedKey != "" {
			_ = s.Store.Delete(ctx, storage.AreaExports, storedKey)
		}
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func inventoryDocument(inv *Inventory, today time.Time) render.Document {
	doc := render.Document{Title: "Home inventory", Meta: []render.KV{{Key: "Prepared on", Value: dateStr(today)},
		{Key: "Grouped by", Value: inv.GroupBy}, {Key: "Items", Value: itoa(inv.Count)}}}
	cols := []render.Column{{Title: "Group", Kind: render.Text}, {Title: "Item", Kind: render.Text}, {Title: "Model", Kind: render.Text},
		{Title: "Serial number", Kind: render.Text}, {Title: "Purchased", Kind: render.Date}, {Title: "Value", Kind: render.Money},
		{Title: "Currency", Kind: render.Text}, {Title: "Basis", Kind: render.Text}}
	var rows [][]string
	estimated := false
	for _, g := range inv.Groups {
		label := "Unassigned"
		if g.Label != nil {
			label = *g.Label
		}
		for _, it := range g.Items {
			basis := it.Value.Basis
			if it.Value.Estimated {
				basis += " (estimated)"
				estimated = true
			}
			rows = append(rows, []string{label, it.Name, deref(it.Model), deref(it.SerialNumber), it.PurchasedOn, it.Value.Amount.Amount,
				it.Value.Amount.Currency, basis})
		}
	}
	notes := []string{"Totals are per currency and never added across currencies."}
	if estimated {
		notes = append(notes, "Values marked estimated use straight-line depreciation; they are estimates, not valuations.")
	}
	doc.Sections = append(doc.Sections, render.Section{Title: "Items", Columns: cols, Rows: rows, Notes: notes})
	var trows [][]string
	for _, g := range inv.Groups {
		label := "Unassigned"
		if g.Label != nil {
			label = *g.Label
		}
		for _, t := range g.Totals {
			e := ""
			if t.Estimated {
				e = "estimated"
			}
			trows = append(trows, []string{label, itoa(g.Count), t.Value.Amount, t.Value.Currency, e})
		}
	}
	for _, t := range inv.Totals {
		e := ""
		if t.Estimated {
			e = "estimated"
		}
		trows = append(trows, []string{"All", itoa(inv.Count), t.Value.Amount, t.Value.Currency, e})
	}
	doc.Sections = append(doc.Sections, render.Section{Title: "Totals", Columns: []render.Column{{Title: "Group", Kind: render.Text},
		{Title: "Items", Kind: render.Number}, {Title: "Value", Kind: render.Money}, {Title: "Currency", Kind: render.Text},
		{Title: "Estimate", Kind: render.Text}}, Rows: trows})
	return doc
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// InventoryExportAccess issues a short-lived signed link for an inventory
// export the caller made (410 once it has expired).
func (s *Service) InventoryExportAccess(ctx context.Context, fileID uuid.UUID) (*files.Access, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var until *time.Time
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select retention_until from files where id = $1 and owner_user_id = $2 and purpose = $3`, fileID, uid, PurposeInventory).
			Scan(&until)
		if database.IsNoRows(err) {
			return apperr.NotFound("inventory export")
		}
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	if until != nil && !s.now().Before(*until) {
		return nil, apperr.New(apperr.CodeGone, 410, "This export has expired. Export again.")
	}
	return s.Files.IssueAccess(ctx, fileID, "")
}

// ---------------------------------------------------------------- dashboard

// OwnershipSoon is an item with coverage ending or a service due.
type OwnershipSoon struct {
	ItemID uuid.UUID `json:"item_id"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind" enum:"return_window_end,warranty_end,extended_warranty_end,insurance_end,service_due"`
	On     *string   `json:"on,omitempty" doc:"The date (absent for a service due by usage)"`
}

// OwnershipSummary feeds the ownership dashboard widget.
type OwnershipSummary struct {
	Active         int             `json:"active" doc:"Items owned, lent or in repair"`
	Lent           int             `json:"lent"`
	InRepair       int             `json:"in_repair"`
	Returnable     int             `json:"returnable" doc:"Within their return window today"`
	CoverageEnding []OwnershipSoon `json:"coverage_ending" doc:"Return windows, warranties and insurance ending in the next 60 days, soonest first (at most 5)"`
	ServiceDue     []OwnershipSoon `json:"service_due" doc:"Services due now or in the next 30 days, soonest first (at most 5)"`
}

// Summary computes the dashboard widget.
func (s *Service) Summary(ctx context.Context) (*OwnershipSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &OwnershipSummary{CoverageEnding: []OwnershipSoon{}, ServiceDue: []OwnershipSoon{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		items, err := s.activeItems(ctx, tx, uid)
		if err != nil {
			return err
		}
		horizon, soon := today.AddDate(0, 0, WarrantyEndingDays), today.AddDate(0, 0, ServiceSoonDays)
		var ending, due []OwnershipSoon
		for _, x := range items {
			x.finish(today)
			out.Active++
			switch x.Status {
			case owned.StatusLent:
				out.Lent++
			case owned.StatusInRepair:
				out.InRepair++
			}
			for _, b := range x.Badges {
				if b == owned.BadgeReturnable {
					out.Returnable++
				}
			}
			for _, e := range itemDates(x) {
				if e.kind == "service_due" {
					if !e.on.After(soon) {
						on := dateStr(e.on)
						due = append(due, OwnershipSoon{ItemID: x.ID, Name: x.Name, Kind: e.kind, On: &on})
					}
					continue
				}
				if !e.on.Before(today) && !e.on.After(horizon) {
					on := dateStr(e.on)
					ending = append(ending, OwnershipSoon{ItemID: x.ID, Name: x.Name, Kind: e.kind, On: &on})
				}
			}
			for _, sc := range x.schedules {
				if ok, by := owned.Due(sc.domain(), today, x.latestReading); ok && by == "usage" {
					due = append(due, OwnershipSoon{ItemID: x.ID, Name: x.Name, Kind: "service_due"})
				}
			}
		}
		sortSoon(ending)
		sortSoon(due)
		out.CoverageEnding, out.ServiceDue = firstN(ending, 5), firstN(due, 5)
		return nil
	})
	return out, database.MapError(err)
}

func sortSoon(l []OwnershipSoon) {
	sort.SliceStable(l, func(i, j int) bool {
		if (l[i].On == nil) != (l[j].On == nil) {
			return l[i].On == nil // due by usage now comes first
		}
		return l[i].On != nil && *l[i].On < *l[j].On
	})
}

func firstN(l []OwnershipSoon, n int) []OwnershipSoon {
	if l == nil {
		return []OwnershipSoon{}
	}
	if len(l) > n {
		return l[:n]
	}
	return l
}

func (s *Service) activeItems(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]*itemRow, error) {
	rows, err := tx.Query(ctx, `select `+itemCols+itemFrom+` where i.user_id = $1 and i.status in ('owned','lent','in_repair') limit 1001`, uid)
	if err != nil {
		return nil, err
	}
	var items []*itemRow
	for rows.Next() {
		x, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, attach(ctx, tx, items)
}

type datedKind struct {
	kind string
	on   time.Time
	ref  uuid.UUID
}

// itemDates lists an item's dated ends: return window, warranty, extended
// warranty, insurance and date-based services.
func itemDates(x *itemRow) []datedKind {
	var out []datedKind
	if x.ReturnWindowDays != nil {
		out = append(out, datedKind{"return_window_end", owned.ReturnClosesOn(x.purchased, int(*x.ReturnWindowDays)), x.ID})
	}
	if e := x.coverageInput().ManufacturerEnds(); e != nil {
		out = append(out, datedKind{"warranty_end", *e, x.ID})
	}
	for _, p := range x.extended {
		out = append(out, datedKind{"extended_warranty_end", p.Ends, x.ID})
	}
	for _, p := range x.insurance {
		out = append(out, datedKind{"insurance_end", p.Ends, x.ID})
	}
	for _, sc := range x.schedules {
		if sc.nextOn != nil {
			out = append(out, datedKind{"service_due", *sc.nextOn, sc.id})
		}
	}
	return out
}

// CalendarEntry is a dated Things I Own entry for the planning calendar.
type CalendarEntry struct {
	Date       time.Time
	Kind       string // warranty_end, return_window_end, service_due
	Title      string
	Status     string // expected, scheduled, overdue
	EntityType string
	EntityID   uuid.UUID
}

// CalendarInTx lists return-window ends, warranty ends (manufacturer and
// extended) and date-based service due dates from..to (inclusive) for
// items still in the caller's life. Titles are the item names (the
// calendar is the person's own view, never a notification).
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	items, err := s.activeItems(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	from, to = owned.Day(from), owned.Day(to)
	var out []CalendarEntry
	for _, x := range items {
		for _, e := range itemDates(x) {
			if e.on.Before(from) || e.on.After(to) {
				continue
			}
			kind, status := e.kind, "expected"
			switch e.kind {
			case "extended_warranty_end":
				kind = "warranty_end"
			case "insurance_end":
				continue // insurance renewals are reminders, not calendar items
			case "service_due":
				status = "scheduled"
				if e.on.Before(today) {
					status = "overdue"
				}
			}
			out = append(out, CalendarEntry{Date: e.on, Kind: kind, Title: x.Name, Status: status, EntityType: "owned_item", EntityID: x.ID})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
