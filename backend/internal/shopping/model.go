package shopping

import (
	"context"
	"encoding/json"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
)

// list is one shopping_lists row.
type list struct {
	ID            uuid.UUID
	Owner         uuid.UUID
	Name          string
	Store         *string
	PlannedOn     *time.Time
	Currency      string
	BudgetID      *uuid.UUID
	CategoryID    *uuid.UUID
	Status        string
	StatusBefore  *string
	IsUsuals      bool
	GroupID       *uuid.UUID
	SourceListID  *uuid.UUID
	SourceKind    *string
	CarriedTo     *uuid.UUID
	DoneAt        *time.Time
	DoneBy        *uuid.UUID
	DoneByName    *string
	TransactionID *uuid.UUID
	GroupExpense  *uuid.UUID
	ArchivedAt    *time.Time
	Version       int32
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

const listCols = `l.id, l.owner_user_id, l.name, l.store_name, l.planned_on, l.currency, l.budget_id, l.category_id, l.status,
	l.status_before_archive, l.is_usuals, l.group_id, l.source_list_id, l.source_kind, l.carried_to_list_id, l.done_at, l.done_by,
	l.done_by_name, l.transaction_id, l.group_expense_id, l.archived_at, l.version, l.created_at, l.updated_at`

func (l *list) dest() []any {
	return []any{&l.ID, &l.Owner, &l.Name, &l.Store, &l.PlannedOn, &l.Currency, &l.BudgetID, &l.CategoryID, &l.Status, &l.StatusBefore,
		&l.IsUsuals, &l.GroupID, &l.SourceListID, &l.SourceKind, &l.CarriedTo, &l.DoneAt, &l.DoneBy, &l.DoneByName, &l.TransactionID,
		&l.GroupExpense, &l.ArchivedAt, &l.Version, &l.CreatedAt, &l.UpdatedAt}
}

// active reports whether items can still be added, changed and ticked.
func (l *list) active() bool { return l.Status == StatusOpen || l.Status == StatusShopping }

// loadList reads a list the caller can open (RLS), optionally locking it.
// Anything else answers 404, so nobody learns that a list exists.
func loadList(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*list, error) {
	q := `select ` + listCols + ` from shopping_lists l where l.id = $1`
	if lock {
		q += ` for update of l`
	}
	var l list
	err := tx.QueryRow(ctx, q, id).Scan(l.dest()...)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("shopping list")
	}
	return &l, err
}

// lockList locks a list for a versioned change.
func lockList(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32) (*list, error) {
	l, err := loadList(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if l.Version != version {
		return nil, apperr.VersionConflict()
	}
	return l, nil
}

// errNotActive refuses item changes on a list that is done or archived.
func errNotActive(l *list) error {
	return apperr.ConflictCode("list_not_open", "This list is "+l.Status+". Reopen or duplicate it to change its items.",
		map[string]string{"status": l.Status})
}

// errOwnerOnly answers a member asking for something only the owner does.
// The list exists for them, so this is a rule, not a 404.
func errOwnerOnly() error {
	return apperr.Rule("list_owner_only", "Only the list's owner can do this.", nil)
}

// item is one shopping_list_items row.
type item struct {
	ID           uuid.UUID
	ListID       uuid.UUID
	Name         string
	Quantity     *big.Rat
	Unit         *string
	Note         *string
	ProductID    *uuid.UUID
	ProductOwner *uuid.UUID
	Estimate     *int64
	Auto         *int64
	AutoOn       *time.Time
	AutoDetail   *autoDetail
	AutoReason   *string
	TickedAt     *time.Time
	TickedBy     *uuid.UUID
	TickedByName *string
	AddedBy      *uuid.UUID
	AddedByName  *string
	Paid         *int64
	PricePointID *uuid.UUID
	Version      int32
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const itemCols = `i.id, i.list_id, i.name, i.quantity::text, i.unit, i.note, i.product_id, i.product_owner_user_id, i.estimate_minor,
	i.auto_estimate_minor, i.auto_price_on, i.auto_detail, i.auto_reason, i.ticked_at, i.ticked_by, i.ticked_by_name, i.added_by,
	i.added_by_name, i.paid_minor, i.price_point_id, i.version, i.created_at, i.updated_at`

func scanItem(r pgx.Row) (*item, error) { return scanItemWith(r) }

// scanItemWith scans an item followed by extra columns.
func scanItemWith(r pgx.Row, extra ...any) (*item, error) {
	var x item
	var qty string
	var detail []byte
	dest := append([]any{&x.ID, &x.ListID, &x.Name, &qty, &x.Unit, &x.Note, &x.ProductID, &x.ProductOwner, &x.Estimate, &x.Auto, &x.AutoOn,
		&detail, &x.AutoReason, &x.TickedAt, &x.TickedBy, &x.TickedByName, &x.AddedBy, &x.AddedByName, &x.Paid, &x.PricePointID,
		&x.Version, &x.CreatedAt, &x.UpdatedAt}, extra...)
	if err := r.Scan(dest...); err != nil {
		return nil, err
	}
	x.Quantity, _ = new(big.Rat).SetString(qty)
	if x.Quantity == nil {
		x.Quantity = big.NewRat(1, 1)
	}
	if len(detail) > 0 {
		var d autoDetail
		if json.Unmarshal(detail, &d) == nil {
			x.AutoDetail = &d
		}
	}
	return &x, nil
}

func loadItems(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]*item, error) {
	rows, err := tx.Query(ctx, `select `+itemCols+` from shopping_list_items i where `+where+` order by i.created_at, i.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*item
	for rows.Next() {
		x, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// loadItem reads one item of a list, optionally locking it.
func loadItem(ctx context.Context, tx pgx.Tx, listID, id uuid.UUID, lock bool) (*item, error) {
	q := `select ` + itemCols + ` from shopping_list_items i where i.id = $1 and i.list_id = $2`
	if lock {
		q += ` for update of i`
	}
	x, err := scanItem(tx.QueryRow(ctx, q, id, listID))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("shopping list item")
	}
	return x, err
}

// effective is the estimate that counts: the typed one wins over the last
// price.
func (x *item) effective() *int64 {
	if x.Estimate != nil {
		return x.Estimate
	}
	return x.Auto
}

// ---------------------------------------------------------------- DTOs

// ShoppingPerson names someone on a shopping list.
type ShoppingPerson struct {
	UserID *uuid.UUID `json:"user_id,omitempty" doc:"Absent for a deleted account"`
	Name   string     `json:"name" doc:"The name label kept from when they acted; empty for a deleted account"`
	Kind   string     `json:"kind" enum:"you,member,former_member,deleted_member" doc:"former_member: no longer has access to the list (removed, left, unfriended, blocked or left the group); their name label is kept"`
}

// ShoppingMember is someone who can open the list right now.
type ShoppingMember struct {
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Role   string    `json:"role" enum:"owner,friend,group" doc:"friend: added by the owner; group: through the group the list is shared with"`
	IsYou  bool      `json:"is_you"`
}

// ShoppingGroupRef is the group a list is shared with.
type ShoppingGroupRef struct {
	ID   uuid.UUID `json:"id"`
	Name *string   `json:"name,omitempty" doc:"Absent when you are not in that group yourself"`
}

// ShoppingEstimate is an item's estimate and where it comes from.
type ShoppingEstimate struct {
	Amount         apitypes.Money  `json:"amount"`
	Source         string          `json:"source" enum:"typed,last_price" doc:"typed: entered by a person; last_price: the linked Price Book product's last price paid, per unit × quantity"`
	LabelCode      string          `json:"label_code" enum:"estimate_typed,estimate_last_price" doc:"estimate_last_price is shown as \"estimate, last price\" with price_date"`
	PriceDate      *string         `json:"price_date,omitempty" doc:"last_price: the date of the price point used"`
	PerUnit        *apitypes.Money `json:"per_unit,omitempty" doc:"last_price: the price per unit, rounded half away from zero"`
	PerUnitDecimal *string         `json:"per_unit_decimal,omitempty" doc:"last_price: the exact price per unit in major units to 6 decimals"`
	Units          *string         `json:"units,omitempty" doc:"last_price: the item's quantity in the product's unit"`
	Unit           *string         `json:"unit,omitempty" doc:"last_price: the product's unit"`
	ExactDecimal   *string         `json:"exact_decimal,omitempty" doc:"last_price: per unit × units in major units to 6 decimals, before rounding to amount"`
}

// ShoppingItemProduct is an item's link to a Price Book product.
type ShoppingItemProduct struct {
	Mine bool       `json:"mine" doc:"The product is in your Price Book. Other people see only the estimate"`
	ID   *uuid.UUID `json:"id,omitempty" doc:"Only when mine"`
	Name *string    `json:"name,omitempty" doc:"Only when mine"`
	Unit *string    `json:"unit,omitempty" doc:"Only when mine"`
}

// ShoppingItem is one thing to buy.
type ShoppingItem struct {
	ID               uuid.UUID            `json:"id"`
	Name             string               `json:"name"`
	Quantity         string               `json:"quantity" doc:"Up to 3 decimals"`
	Unit             *string              `json:"unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	Note             *string              `json:"note,omitempty"`
	Product          *ShoppingItemProduct `json:"product,omitempty"`
	Estimate         *ShoppingEstimate    `json:"estimate,omitempty" doc:"The estimate that counts in the totals: the typed one when there is one, else the last price"`
	LastPrice        *ShoppingEstimate    `json:"last_price,omitempty" doc:"The last-price estimate of a linked item, also while a typed estimate overrides it"`
	NoEstimateReason *string              `json:"no_estimate_reason,omitempty" enum:"not_linked,no_price,other_currency,unit_mismatch" doc:"Why there is no estimate. other_currency: the product was bought only in another currency, and currencies are never converted"`
	Ticked           bool                 `json:"ticked"`
	TickedAt         *time.Time           `json:"ticked_at,omitempty"`
	TickedBy         *ShoppingPerson      `json:"ticked_by,omitempty" doc:"Who ticked it; the name label is kept when they later lose access"`
	AddedBy          *ShoppingPerson      `json:"added_by,omitempty"`
	Paid             *apitypes.Money      `json:"paid,omitempty" doc:"The price paid, entered when the purchase was recorded"`
	PricePointID     *uuid.UUID           `json:"price_point_id,omitempty" doc:"The Price Book point that price created (only for the person whose Price Book it is)"`
	Version          int32                `json:"version"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

// ShoppingTotals are a list's exact totals in its one currency.
type ShoppingTotals struct {
	ItemCount                int            `json:"item_count"`
	TickedCount              int            `json:"ticked_count"`
	Estimated                apitypes.Money `json:"estimated" doc:"Sum of the estimates of every item that has one"`
	ItemsWithoutEstimate     int            `json:"items_without_estimate" doc:"Items the estimated total leaves out"`
	Ticked                   apitypes.Money `json:"ticked" doc:"Sum of the estimates of ticked items"`
	TickedWithoutEstimate    int            `json:"ticked_without_estimate"`
	Remaining                apitypes.Money `json:"remaining" doc:"Sum of the estimates of items not ticked yet"`
	RemainingWithoutEstimate int            `json:"remaining_without_estimate"`
}

// ShoppingPurchase is how a done list ended.
type ShoppingPurchase struct {
	Recorded       bool            `json:"recorded" doc:"False when the list was marked done without recording a purchase"`
	RecordedBy     *ShoppingPerson `json:"recorded_by,omitempty" doc:"Who finished the list"`
	TransactionID  *uuid.UUID      `json:"transaction_id,omitempty" doc:"Your own expense (only shown to the person who recorded it)"`
	GroupID        *uuid.UUID      `json:"group_id,omitempty"`
	GroupExpenseID *uuid.UUID      `json:"group_expense_id,omitempty" doc:"The group expense, for a list shared with a group"`
}

// ShoppingList is a list with its totals.
type ShoppingList struct {
	ID           uuid.UUID         `json:"id"`
	Name         string            `json:"name"`
	Store        *string           `json:"store,omitempty"`
	PlannedOn    *string           `json:"planned_on,omitempty"`
	Currency     string            `json:"currency"`
	Status       string            `json:"status" enum:"open,shopping,done,archived"`
	IsUsuals     bool              `json:"is_usuals" doc:"A list of usuals to start new lists from"`
	Role         string            `json:"role" enum:"owner,member"`
	Owner        ShoppingPerson    `json:"owner"`
	Shared       bool              `json:"shared" doc:"Someone besides the owner can open it"`
	PeopleCount  int               `json:"people_count" doc:"Everyone who can open it, the owner included"`
	Group        *ShoppingGroupRef `json:"group,omitempty"`
	BudgetID     *uuid.UUID        `json:"budget_id,omitempty" doc:"The linked budget (only shown to the owner)"`
	CategoryID   *uuid.UUID        `json:"category_id,omitempty" doc:"The category the recorded purchase starts with (only shown to the owner)"`
	Totals       ShoppingTotals    `json:"totals"`
	DoneAt       *time.Time        `json:"done_at,omitempty"`
	Purchase     *ShoppingPurchase `json:"purchase,omitempty" doc:"Present once the list is done"`
	SourceListID *uuid.UUID        `json:"source_list_id,omitempty"`
	SourceKind   *string           `json:"source_kind,omitempty" enum:"duplicate,usuals,carry_over"`
	CarriedToID  *uuid.UUID        `json:"carried_to_list_id,omitempty" doc:"The list its unticked items were carried to"`
	Version      int32             `json:"version"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// ShoppingBudgetLeft is "left in <budget> this period", shown beside the
// estimated total. Estimates are never sent to the budget.
type ShoppingBudgetLeft struct {
	BudgetID     uuid.UUID       `json:"budget_id"`
	Name         string          `json:"name"`
	Status       string          `json:"status" enum:"active,paused,archived"`
	PeriodStart  *string         `json:"period_start,omitempty"`
	PeriodEnd    *string         `json:"period_end,omitempty"`
	Remaining    *apitypes.Money `json:"remaining,omitempty" doc:"Left in the budget this period, in the budget's currency, exactly as the Budgets screen shows it; absent while the budget is paused or archived"`
	Overspent    *apitypes.Money `json:"overspent,omitempty"`
	SameCurrency bool            `json:"same_currency" doc:"False when the budget is in another currency than the list: the two figures are then only shown side by side, never compared"`
}

// ShoppingCan lists what the caller may do with the list now.
type ShoppingCan struct {
	EditList      bool `json:"edit_list" doc:"Change its settings, archive and delete it (the owner)"`
	ManageMembers bool `json:"manage_members" doc:"Share it and remove people (the owner)"`
	EditItems     bool `json:"edit_items" doc:"Add, change, remove and tick items (open or shopping)"`
	Start         bool `json:"start"`
	Reopen        bool `json:"reopen"`
	Finish        bool `json:"finish"`
	Leave         bool `json:"leave" doc:"Stop being a member (friends added one by one; group access follows the group)"`
	CarryOver     bool `json:"carry_over" doc:"Done with unticked items that were not carried over yet"`
}

// ShoppingListDetail is one list with everything on it.
type ShoppingListDetail struct {
	List     ShoppingList        `json:"list"`
	Items    []ShoppingItem      `json:"items"`
	People   []ShoppingMember    `json:"people" doc:"Everyone who can open the list right now"`
	Budget   *ShoppingBudgetLeft `json:"budget,omitempty" doc:"Only when a budget is linked and you can see it"`
	Can      ShoppingCan         `json:"can"`
	MaxItems int                 `json:"max_items" doc:"Fair-use cap of items on one list"`
	// budgetID is the linked budget, for attachBudget (never serialized:
	// only someone who can see the budget learns anything about it).
	budgetID *uuid.UUID
}

// ---------------------------------------------------------------- building

// people answers everyone who can open the list now.
func people(ctx context.Context, tx pgx.Tx, me, listID uuid.UUID) ([]ShoppingMember, error) {
	rows, err := tx.Query(ctx, `select user_id, display_name, role from montra.shopping_list_people($1)
		order by (role = 'owner') desc, lower(display_name), user_id`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShoppingMember{}
	for rows.Next() {
		var m ShoppingMember
		if err := rows.Scan(&m.UserID, &m.Name, &m.Role); err != nil {
			return nil, err
		}
		m.IsYou = m.UserID == me
		out = append(out, m)
	}
	return out, rows.Err()
}

// labeller turns a stored (user, name label) pair into a ShoppingPerson.
type labeller struct {
	me      uuid.UUID
	current map[uuid.UUID]bool
}

func newLabeller(me uuid.UUID, ps []ShoppingMember) labeller {
	l := labeller{me: me, current: map[uuid.UUID]bool{}}
	for _, p := range ps {
		l.current[p.UserID] = true
	}
	return l
}

func (l labeller) person(id *uuid.UUID, name *string) *ShoppingPerson {
	p := ShoppingPerson{UserID: id, Kind: "deleted_member"}
	if name != nil {
		p.Name = *name
	}
	switch {
	case id == nil:
		p.Name = ""
	case *id == l.me:
		p.Kind = "you"
	case l.current[*id]:
		p.Kind = "member"
	default:
		p.Kind = "former_member"
	}
	return &p
}

func autoEstimate(x *item, cur string) *ShoppingEstimate {
	if x.Auto == nil {
		return nil
	}
	e := ShoppingEstimate{Amount: money(*x.Auto, cur), Source: "last_price", LabelCode: "estimate_last_price", PriceDate: dateStrP(x.AutoOn)}
	if d := x.AutoDetail; d != nil {
		pu := money(d.PerUnitMinor, cur)
		e.PerUnit, e.PerUnitDecimal, e.Units, e.Unit, e.ExactDecimal = &pu, &d.PerUnitDecimal, &d.Units, &d.Unit, &d.TotalDecimal
	}
	return &e
}

// itemDTO renders an item for me. names carries my own products' names.
func itemDTO(x *item, cur string, lb labeller, names map[uuid.UUID]ProductRef) ShoppingItem {
	out := ShoppingItem{ID: x.ID, Name: x.Name, Quantity: pricecalc.FormatQuantity(x.Quantity), Unit: x.Unit, Note: x.Note,
		Ticked: x.TickedAt != nil, TickedAt: x.TickedAt, Version: x.Version, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
	if x.ProductID != nil {
		p := ShoppingItemProduct{Mine: x.ProductOwner != nil && *x.ProductOwner == lb.me}
		if p.Mine {
			p.ID = x.ProductID
			if ref, ok := names[*x.ProductID]; ok {
				p.Name, p.Unit = &ref.Name, &ref.Unit
			}
			out.PricePointID = x.PricePointID
		}
		out.Product = &p
	}
	out.LastPrice = autoEstimate(x, cur)
	switch {
	case x.Estimate != nil:
		out.Estimate = &ShoppingEstimate{Amount: money(*x.Estimate, cur), Source: "typed", LabelCode: "estimate_typed"}
	case out.LastPrice != nil:
		out.Estimate = out.LastPrice
	default:
		reason := ReasonNotLinked
		if x.ProductID != nil {
			reason = ReasonNoPrice
			if x.AutoReason != nil {
				reason = *x.AutoReason
			}
		}
		out.NoEstimateReason = &reason
	}
	if x.TickedAt != nil {
		out.TickedBy = lb.person(x.TickedBy, x.TickedByName)
	}
	if x.AddedBy != nil || x.AddedByName != nil {
		out.AddedBy = lb.person(x.AddedBy, x.AddedByName)
	}
	if x.Paid != nil {
		p := money(*x.Paid, cur)
		out.Paid = &p
	}
	return out
}

// totalsOf sums the estimates (integer sums in the list's one currency).
func totalsOf(items []*item, cur string) ShoppingTotals {
	var est, ticked, remaining int64
	t := ShoppingTotals{ItemCount: len(items)}
	for _, x := range items {
		e := x.effective()
		if x.TickedAt != nil {
			t.TickedCount++
		}
		switch {
		case e == nil && x.TickedAt != nil:
			t.ItemsWithoutEstimate++
			t.TickedWithoutEstimate++
		case e == nil:
			t.ItemsWithoutEstimate++
			t.RemainingWithoutEstimate++
		case x.TickedAt != nil:
			est += *e
			ticked += *e
		default:
			est += *e
			remaining += *e
		}
	}
	t.Estimated, t.Ticked, t.Remaining = money(est, cur), money(ticked, cur), money(remaining, cur)
	return t
}

// totalsQ computes the same totals in SQL (the lists overview and ticks).
const totalsQ = `select count(*)::int, count(*) filter (where i.ticked_at is not null)::int,
	coalesce(sum(coalesce(i.estimate_minor, i.auto_estimate_minor)), 0)::bigint,
	count(*) filter (where coalesce(i.estimate_minor, i.auto_estimate_minor) is null)::int,
	coalesce(sum(coalesce(i.estimate_minor, i.auto_estimate_minor)) filter (where i.ticked_at is not null), 0)::bigint,
	count(*) filter (where i.ticked_at is not null and coalesce(i.estimate_minor, i.auto_estimate_minor) is null)::int
	from shopping_list_items i where i.list_id = `

func totalsFrom(cur string, items, tickedN int, est int64, noEst int, tickedSum int64, tickedNoEst int) ShoppingTotals {
	return ShoppingTotals{ItemCount: items, TickedCount: tickedN, Estimated: money(est, cur), ItemsWithoutEstimate: noEst,
		Ticked: money(tickedSum, cur), TickedWithoutEstimate: tickedNoEst, Remaining: money(est-tickedSum, cur),
		RemainingWithoutEstimate: noEst - tickedNoEst}
}

func loadTotals(ctx context.Context, tx pgx.Tx, listID uuid.UUID, cur string) (ShoppingTotals, error) {
	var n, tn, noEst, tNoEst int
	var est, tSum int64
	if err := tx.QueryRow(ctx, totalsQ+`$1`, listID).Scan(&n, &tn, &est, &noEst, &tSum, &tNoEst); err != nil {
		return ShoppingTotals{}, err
	}
	return totalsFrom(cur, n, tn, est, noEst, tSum, tNoEst), nil
}

// listDTO renders the list for me.
func listDTO(l *list, me uuid.UUID, ps []ShoppingMember, groupName *string, totals ShoppingTotals) ShoppingList {
	lb := newLabeller(me, ps)
	out := ShoppingList{ID: l.ID, Name: l.Name, Store: l.Store, PlannedOn: dateStrP(l.PlannedOn), Currency: l.Currency, Status: l.Status,
		IsUsuals: l.IsUsuals, Role: "member", Shared: len(ps) > 1, PeopleCount: len(ps), Totals: totals, DoneAt: l.DoneAt,
		SourceListID: l.SourceListID, SourceKind: l.SourceKind, CarriedToID: l.CarriedTo, Version: l.Version, CreatedAt: l.CreatedAt,
		UpdatedAt: l.UpdatedAt}
	owner := l.Owner
	out.Owner = ShoppingPerson{UserID: &owner, Kind: "member"}
	for _, p := range ps {
		if p.UserID == l.Owner {
			out.Owner.Name = p.Name
		}
	}
	if l.Owner == me {
		out.Role, out.Owner.Kind = "owner", "you"
		out.BudgetID, out.CategoryID = l.BudgetID, l.CategoryID
	}
	if l.GroupID != nil {
		out.Group = &ShoppingGroupRef{ID: *l.GroupID, Name: groupName}
	}
	if l.DoneAt != nil {
		p := ShoppingPurchase{Recorded: l.TransactionID != nil || l.GroupExpense != nil}
		p.RecordedBy = lb.person(l.DoneBy, l.DoneByName)
		if l.DoneBy != nil && *l.DoneBy == me {
			p.TransactionID = l.TransactionID
		}
		if l.GroupExpense != nil {
			p.GroupID, p.GroupExpenseID = l.GroupID, l.GroupExpense
		}
		out.Purchase = &p
	}
	return out
}

// detail builds the list page for me. For a list that is still active it
// first brings the stored estimates up to date: links of people who lost
// access are dropped, and my own linked items are re-read from my Price
// Book, so a newer price shows as soon as its owner opens the list.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*ShoppingListDetail, error) {
	l, err := loadList(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if l.active() {
		if err := s.refreshEstimates(ctx, tx, me, []uuid.UUID{l.ID}); err != nil {
			return nil, err
		}
	}
	items, err := loadItems(ctx, tx, `i.list_id = $1`, l.ID)
	if err != nil {
		return nil, err
	}
	ps, err := people(ctx, tx, me, l.ID)
	if err != nil {
		return nil, err
	}
	var groupName *string
	if l.GroupID != nil {
		// RLS: the name shows only to someone who is in that group.
		if err := tx.QueryRow(ctx, `select (select name from groups where id = $1)`, *l.GroupID).Scan(&groupName); err != nil {
			return nil, err
		}
	}
	names, err := s.myProducts(ctx, tx, me, l.Currency, items)
	if err != nil {
		return nil, err
	}
	lb := newLabeller(me, ps)
	out := &ShoppingListDetail{List: listDTO(l, me, ps, groupName, totalsOf(items, l.Currency)), Items: make([]ShoppingItem, 0, len(items)),
		People: ps, MaxItems: caps.ShoppingListItems, budgetID: l.BudgetID}
	unticked := 0
	for _, x := range items {
		out.Items = append(out.Items, itemDTO(x, l.Currency, lb, names))
		if x.TickedAt == nil {
			unticked++
		}
	}
	owner := l.Owner == me
	friend := false
	for _, p := range ps {
		if p.IsYou && p.Role == "friend" {
			friend = true
		}
	}
	out.Can = ShoppingCan{EditList: owner && l.Status != StatusArchived, ManageMembers: owner && l.Status != StatusArchived,
		EditItems: l.active(), Start: l.Status == StatusOpen, Finish: l.active(),
		Reopen: l.Status == StatusShopping || (l.Status == StatusDone && l.TransactionID == nil && l.GroupExpense == nil),
		Leave:  friend, CarryOver: l.Status == StatusDone && unticked > 0 && l.CarriedTo == nil}
	return out, nil
}

// attachBudget adds "left in <budget> this period" for a caller who can
// see the linked budget. It runs after the list's own transaction: the
// Budgets service computes the figure exactly as its own screen does.
func (s *Service) attachBudget(ctx context.Context, d *ShoppingListDetail) {
	if d == nil || d.budgetID == nil || s.Budget == nil {
		return
	}
	b, err := s.Budget(ctx, *d.budgetID)
	if err != nil || b == nil {
		return // not visible to this person, or gone: the list still works
	}
	out := ShoppingBudgetLeft{BudgetID: b.ID, Name: b.Name, Status: b.Status, SameCurrency: b.Currency == d.List.Currency}
	if b.HasProgress {
		rem, over := money(b.Remaining, b.Currency), money(b.Overspent, b.Currency)
		out.PeriodStart, out.PeriodEnd, out.Remaining, out.Overspent = &b.PeriodStart, &b.PeriodEnd, &rem, &over
	}
	d.Budget = &out
}
