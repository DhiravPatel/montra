// Package thinktwice implements Think Twice, the cooling-off wishlist
// (docs/PENDING_FEATURE.md §4, docs/FEATURES.md): a person parks a
// purchase, waits the cooling-off period their own rules give it, then
// decides to buy, skip or wait longer with their category budget and the
// bills due before their next income in view. Skipped money is counted as
// Kept per currency (never added across currencies and never counted as
// income or savings anywhere else); bought items get a regret check. One
// accountability buddy per item sees only that item. Links are never
// fetched and no money is ever moved: "plan it into a goal" creates a
// planned goal contribution only.
package thinktwice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/budgets"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/goals"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/recurring"
)

const openItemsQ = `select count(*) from wishlist_items where user_id = $1 and status in ('waiting','ready_to_decide')`

// Service implements Think Twice.
type Service struct {
	DB        *database.DB
	Finance   *finance.Service
	Budgets   *budgets.Service
	Goals     *goals.Service
	Recurring *recurring.Service
	Now       func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// localDate is the calendar date of t in loc as a UTC-midnight value.
func localDate(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

// WishlistWait describes an item's cooling-off period.
type WishlistWait struct {
	Hours     int               `json:"hours" doc:"Length of the current wait period"`
	RuleHours *int              `json:"rule_hours,omitempty" doc:"The wait your rules gave when the item was added (omitted when no exchange rate existed)"`
	Source    string            `json:"source" enum:"rule,longer_than_rule,shorter_than_rule,chosen_no_rate"`
	Basis     WishlistWaitBasis `json:"basis"`
}

// WishlistReview is the regret-check answer.
type WishlistReview struct {
	Answer     string    `json:"answer" enum:"worth_it,meh,regret"`
	Note       *string   `json:"note,omitempty"`
	ReviewedAt time.Time `json:"reviewed_at"`
}

// WishlistBuddy is the owner's view of the accountability buddy request.
// The server sends no display text of its own: party_kind says what the
// client shows (named: display_name; deleted: a deleted member;
// montra_user: a member whose name you may not see), as in Lend & Borrow.
type WishlistBuddy struct {
	RequestID      uuid.UUID  `json:"request_id"`
	UserID         uuid.UUID  `json:"user_id"`
	PartyKind      string     `json:"party_kind" enum:"named,deleted,montra_user" doc:"What to show for the buddy; display_name only when named"`
	DisplayName    *string    `json:"display_name,omitempty" doc:"Only when party_kind is named"`
	ShareReason    bool       `json:"share_reason" doc:"The buddy sees your \"why\""`
	ShareDecision  bool       `json:"share_decision" doc:"You share your decision with this buddy (PUT /think-twice/items/{id}/buddy/share-decision); always false once they deleted their account"`
	SharedDecision *string    `json:"shared_decision,omitempty" enum:"waiting,bought,skipped" doc:"What the buddy sees while share_decision is on: waiting (waiting or ready to decide), bought (bought or reviewed) or skipped"`
	Status         string     `json:"status" enum:"pending,answered"`
	Answer         *string    `json:"answer,omitempty" enum:"yes,no" doc:"👍 yes / 👎 no; visible to you only"`
	Comment        *string    `json:"comment,omitempty"`
	AskedAt        time.Time  `json:"asked_at"`
	AnsweredAt     *time.Time `json:"answered_at,omitempty"`
}

// Party kinds of the other person (as Lend & Borrow's person.party_kind).
const (
	PartyNamed      = "named"
	PartyDeleted    = "deleted"
	PartyMontraUser = "montra_user"
)

// partyKind says what the client shows for a person: their name when the
// caller may see it, a deleted member, or a member whose name is hidden.
func partyKind(name *string, deleted bool) (string, *string) {
	switch {
	case deleted:
		return PartyDeleted, nil
	case name != nil && *name != "":
		return PartyNamed, name
	}
	return PartyMontraUser, nil
}

// WishlistItem is a wishlist item.
type WishlistItem struct {
	ID                    uuid.UUID       `json:"id"`
	Name                  string          `json:"name"`
	Price                 apitypes.Money  `json:"price" doc:"Current price"`
	AddedPrice            apitypes.Money  `json:"added_price" doc:"Price when the item was added"`
	PriceChange           apitypes.Money  `json:"price_change" doc:"price − added_price (negative: cheaper now)"`
	LinkURL               *string         `json:"link_url,omitempty" doc:"https only; Montra never opens or fetches it"`
	MerchantName          *string         `json:"merchant_name,omitempty" doc:"Shop or brand (helps match the purchase)"`
	CategoryID            *uuid.UUID      `json:"category_id,omitempty"`
	CategoryName          *string         `json:"category_name,omitempty"`
	Reason                *string         `json:"reason,omitempty" doc:"Why I want it"`
	PhotoFileID           *uuid.UUID      `json:"photo_file_id,omitempty" doc:"A wishlist_photo file (location metadata refused)"`
	Status                string          `json:"status" enum:"waiting,ready_to_decide,bought,skipped,reviewed,removed" doc:"A waiting item whose wait has ended is ready_to_decide"`
	Impulse               bool            `json:"impulse" doc:"Bought before the wait ended (buy now anyway)"`
	Wait                  WishlistWait    `json:"wait"`
	AddedAt               time.Time       `json:"added_at"`
	WaitEndsAt            time.Time       `json:"wait_ends_at" doc:"When the decision is due"`
	DecidedAt             *time.Time      `json:"decided_at,omitempty"`
	DecisionPrice         *apitypes.Money `json:"decision_price,omitempty" doc:"Price at the buy or skip decision"`
	Kept                  *apitypes.Money `json:"kept,omitempty" doc:"Skipped items: the amount counted in Kept"`
	BoughtAt              *time.Time      `json:"bought_at,omitempty"`
	LinkedTransactionID   *uuid.UUID      `json:"linked_transaction_id,omitempty" doc:"The purchase in your transactions"`
	PlannedGoalID         *uuid.UUID      `json:"planned_goal_id,omitempty"`
	PlannedContributionID *uuid.UUID      `json:"planned_contribution_id,omitempty" doc:"A planned (not recorded) goal contribution"`
	RegretCheckDays       *int16          `json:"regret_check_days,omitempty" enum:"7,30,90"`
	RegretDueOn           *string         `json:"regret_due_on,omitempty" doc:"Local date of the regret check"`
	Review                *WishlistReview `json:"review,omitempty"`
	OwnedItemID           *uuid.UUID      `json:"owned_item_id,omitempty" doc:"The Things I Own item tracking this purchase (POST /owned-items with wishlist_item_id); the regret check shows on both"`
	PossiblePurchases     int             `json:"possible_purchases" doc:"Bought items without a linked purchase: expenses the matching job found that may be this purchase (show \"Possible purchase found\"; GET .../purchase-matches lists them). 0 otherwise"`
	Buddy                 *WishlistBuddy  `json:"buddy,omitempty"`
	Version               int32           `json:"version"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

// WishlistPricePoint is one entry of the price history.
type WishlistPricePoint struct {
	Price      apitypes.Money `json:"price"`
	Source     string         `json:"source" enum:"added,updated"`
	RecordedAt time.Time      `json:"recorded_at"`
}

// WishlistItemDetail is an item with its price history.
type WishlistItemDetail struct {
	WishlistItem
	PriceHistory []WishlistPricePoint `json:"price_history" doc:"Oldest first"`
}

type itemRow struct {
	WishlistItem
	owner      uuid.UUID
	status     string // stored status
	price      int64
	added      int64
	cur        string
	decision   *int64
	kept       *int64
	ruleHours  *int
	dueOn      *time.Time
	answer     *string
	note       *string
	reviewedAt *time.Time
	removedAt  *time.Time
	basis      []byte
}

const itemCols = `i.id, i.user_id, i.name, i.price_minor, i.added_price_minor, i.currency, i.link_url, i.merchant_name, i.category_id, c.name,
	i.reason, i.photo_file_id, i.status, i.impulse, i.rule_wait_hours, i.wait_hours, i.wait_source, i.rule_basis, i.added_at, i.wait_ends_at,
	i.decided_at, i.decision_price_minor, i.kept_minor, i.bought_at, i.linked_transaction_id, i.planned_goal_id, i.planned_contribution_id,
	i.regret_check_days, i.regret_due_on, i.review_answer, i.review_note, i.reviewed_at, i.owned_item_id, i.removed_at, i.version,
	i.created_at, i.updated_at`

const itemFrom = ` from wishlist_items i left join categories c on c.id = i.category_id`

func scanItem(r pgx.Row, now time.Time) (*itemRow, error) {
	var x itemRow
	if err := r.Scan(&x.ID, &x.owner, &x.Name, &x.price, &x.added, &x.cur, &x.LinkURL, &x.MerchantName, &x.CategoryID, &x.CategoryName,
		&x.Reason, &x.PhotoFileID, &x.status, &x.Impulse, &x.ruleHours, &x.Wait.Hours, &x.Wait.Source, &x.basis, &x.AddedAt, &x.WaitEndsAt,
		&x.DecidedAt, &x.decision, &x.kept, &x.BoughtAt, &x.LinkedTransactionID, &x.PlannedGoalID, &x.PlannedContributionID,
		&x.RegretCheckDays, &x.dueOn, &x.answer, &x.note, &x.reviewedAt, &x.OwnedItemID, &x.removedAt, &x.Version,
		&x.CreatedAt, &x.UpdatedAt); err != nil {
		return nil, err
	}
	x.Price, x.AddedPrice, x.PriceChange = apitypes.M(x.price, x.cur), apitypes.M(x.added, x.cur), apitypes.M(x.price-x.added, x.cur)
	x.Status = wishlist.Effective(x.status, x.WaitEndsAt, now)
	x.DecisionPrice, x.Kept = apitypes.MP(x.decision, x.cur), apitypes.MP(x.kept, x.cur)
	x.Wait.RuleHours = x.ruleHours
	if len(x.basis) > 0 {
		_ = json.Unmarshal(x.basis, &x.Wait.Basis)
	}
	if x.dueOn != nil {
		d := finance.LocalDateString(*x.dueOn)
		x.RegretDueOn = &d
	}
	if x.answer != nil && x.reviewedAt != nil {
		x.Review = &WishlistReview{Answer: *x.answer, Note: x.note, ReviewedAt: *x.reviewedAt}
	}
	return &x, nil
}

// attachBuddies loads the open buddy requests of items (owner view).
func attachBuddies(ctx context.Context, tx pgx.Tx, items []*itemRow) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	by := map[uuid.UUID]*itemRow{}
	for i, it := range items {
		ids[i], by[it.ID] = it.ID, it
	}
	rows, err := tx.Query(ctx, `select r.item_id, r.id, r.buddy_user_id, p.display_name, r.buddy_deleted, r.share_reason, r.share_decision,
		r.status, r.answer, r.comment, r.asked_at, r.answered_at from wishlist_buddy_requests r
		left join lateral montra.minimal_profile(r.buddy_user_id) p on true
		where r.item_id = any($1) and r.status <> 'withdrawn'`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var itemID uuid.UUID
		var b WishlistBuddy
		var name *string
		var deleted bool
		if err := rows.Scan(&itemID, &b.RequestID, &b.UserID, &name, &deleted, &b.ShareReason, &b.ShareDecision, &b.Status, &b.Answer,
			&b.Comment, &b.AskedAt, &b.AnsweredAt); err != nil {
			return err
		}
		b.PartyKind, b.DisplayName = partyKind(name, deleted)
		// A buddy who deleted their account sees nothing: nothing is shared.
		b.ShareDecision = b.ShareDecision && !deleted
		if it := by[itemID]; it != nil {
			if d := wishlist.SharedDecision(it.Status); b.ShareDecision && d != "" {
				b.SharedDecision = &d
			}
			it.Buddy = &b
		}
	}
	return rows.Err()
}

// attachMatches counts the possible purchases the matching job stored for
// bought items without a linked purchase: expenses that still match, are
// not voided or deleted and are not linked to another item. A bounded
// lookup of the given items only (no matching on read).
func attachMatches(ctx context.Context, tx pgx.Tx, items []*itemRow) error {
	var ids []uuid.UUID
	by := map[uuid.UUID]*itemRow{}
	for _, it := range items {
		if it.LinkedTransactionID == nil && wishlist.Check(it.Status, wishlist.ActionLink) == nil {
			ids, by[it.ID] = append(ids, it.ID), it
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `select m.item_id, count(*)::int from wishlist_purchase_matches m join transactions t on t.id = m.transaction_id
		where m.item_id = any($1) and m.still_matches and t.deleted_at is null and t.status <> 'voided'
		  and not exists (select 1 from wishlist_items w where w.linked_transaction_id = m.transaction_id)
		group by m.item_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		if it := by[id]; it != nil {
			it.PossiblePurchases = n
		}
	}
	return rows.Err()
}

// load reads one of the caller's items (404 for anyone else's).
func (s *Service) load(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, forUpdate bool) (*itemRow, error) {
	q := `select ` + itemCols + itemFrom + ` where i.id = $1 and i.user_id = $2`
	if forUpdate {
		q += ` for update of i`
	}
	x, err := scanItem(tx.QueryRow(ctx, q, id, uid), s.now())
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("wishlist item")
	}
	if err != nil {
		return nil, err
	}
	if err := attachMatches(ctx, tx, []*itemRow{x}); err != nil {
		return nil, err
	}
	return x, attachBuddies(ctx, tx, []*itemRow{x})
}

func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*WishlistItemDetail, error) {
	x, err := s.load(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	out := &WishlistItemDetail{WishlistItem: x.WishlistItem, PriceHistory: []WishlistPricePoint{}}
	rows, err := tx.Query(ctx, `select price_minor, currency, source, recorded_at from wishlist_price_points where item_id = $1 and user_id = $2
		order by recorded_at, id`, id, uid)
	if err != nil {
		return nil, err
	}
	out.PriceHistory, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (WishlistPricePoint, error) {
		var p WishlistPricePoint
		var m int64
		var c string
		err := r.Scan(&m, &c, &p.Source, &p.RecordedAt)
		p.Price = apitypes.M(m, c)
		return p, err
	})
	return out, err
}

// Get returns one of the caller's items with its price history.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*WishlistItemDetail, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistItemDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// Tabs of the list.
var tabs = map[string]struct{ where, key, dir string }{
	"waiting": {`i.status = 'waiting' and i.wait_ends_at > @now`, "i.wait_ends_at", "asc"},
	"decide":  {`(i.status = 'ready_to_decide' or (i.status = 'waiting' and i.wait_ends_at <= @now))`, "i.wait_ends_at", "asc"},
	"bought":  {`i.status in ('bought','reviewed')`, "i.bought_at", "desc"},
	"skipped": {`i.status = 'skipped'`, "i.decided_at", "desc"},
	"removed": {`i.status = 'removed'`, "i.removed_at", "desc"},
	"all":     {`i.status <> 'removed'`, "i.created_at", "desc"},
}

type listCursor struct {
	Tab string    `json:"t"`
	At  time.Time `json:"a"`
	ID  uuid.UUID `json:"i"`
}

// List returns the caller's items in one tab, a page at a time.
func (s *Service) List(ctx context.Context, tab, cursor string, limit int) ([]WishlistItem, string, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, "", err
	}
	if tab == "" {
		tab = "all"
	}
	t, ok := tabs[tab]
	if !ok {
		return nil, "", apperr.FieldError("query.tab", "Unknown tab.")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	now := s.now()
	args := []any{uid, limit + 1}
	where := "i.user_id = $1 and " + t.where
	if strings.Contains(where, "@now") {
		args = append(args, now)
		where = strings.ReplaceAll(where, "@now", "$3")
	}
	if cursor != "" {
		var c listCursor
		if err := httpx.DecodeCursor(cursor, &c); err != nil || c.Tab != tab {
			return nil, "", apperr.FieldError("query.cursor", "Invalid cursor.")
		}
		op := ">"
		if t.dir == "desc" {
			op = "<"
		}
		args = append(args, c.At, c.ID)
		where += fmt.Sprintf(" and (%s, i.id) %s ($%d, $%d)", t.key, op, len(args)-1, len(args))
	}
	out := []WishlistItem{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+itemCols+itemFrom+` where `+where+` order by `+t.key+` `+t.dir+`, i.id `+t.dir+` limit $2`, args...)
		if err != nil {
			return err
		}
		var items []*itemRow
		for rows.Next() {
			x, err := scanItem(rows, now)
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
		if len(items) > limit {
			last := items[limit-1]
			at := last.CreatedAt
			switch t.key {
			case "i.wait_ends_at":
				at = last.WaitEndsAt
			case "i.bought_at":
				at = *last.BoughtAt
			case "i.decided_at":
				at = *last.DecidedAt
			case "i.removed_at":
				at = *last.removedAt
			}
			if next, err = httpx.EncodeCursor(listCursor{Tab: tab, At: at, ID: last.ID}); err != nil {
				return err
			}
			items = items[:limit]
		}
		if err := attachBuddies(ctx, tx, items); err != nil {
			return err
		}
		if err := attachMatches(ctx, tx, items); err != nil {
			return err
		}
		for _, x := range items {
			out = append(out, x.WishlistItem)
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return out, next, nil
}

// WishlistItemInput adds an item.
type WishlistItemInput struct {
	Name               string     `json:"name" minLength:"1" maxLength:"120"`
	Price              string     `json:"price" doc:"Decimal in currency, e.g. 12999.00"`
	Currency           string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: your base currency"`
	LinkURL            string     `json:"link_url,omitempty" maxLength:"2048" doc:"https only; never fetched"`
	MerchantName       string     `json:"merchant_name,omitempty" maxLength:"120"`
	CategoryID         *uuid.UUID `json:"category_id,omitempty"`
	Reason             string     `json:"reason,omitempty" maxLength:"1000" doc:"Why I want it"`
	PhotoFileID        *uuid.UUID `json:"photo_file_id,omitempty" doc:"A ready file you uploaded with purpose wishlist_photo"`
	WaitHours          int        `json:"wait_hours,omitempty" minimum:"0" maximum:"8760" doc:"0 or omitted: the wait your rules give. Required when there is no exchange rate for the currency (422 wait_required_no_rate)"`
	ConfirmShorterWait bool       `json:"confirm_shorter_wait,omitempty" doc:"Required to wait less than your rule (422 shorter_wait_needs_confirmation otherwise)"`
}

// cleanText trims s and returns nil when empty.
func cleanText(s string, max int) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if utf8.RuneCountInString(s) > max {
		r := []rune(s)
		s = string(r[:max])
	}
	return &s
}

// checkLink accepts https links only (never fetched).
func checkLink(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(s, " \t\r\n") || len(s) > 2048 {
		return nil, apperr.FieldError(field, "Enter an https link (https://…).")
	}
	return &s, nil
}

// checkPhoto requires a ready wishlist_photo file of the caller.
func checkPhoto(ctx context.Context, tx pgx.Tx, uid uuid.UUID, id *uuid.UUID, field string) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from files where id = $1 and owner_user_id = $2 and purpose = 'wishlist_photo'
		and status = 'ready')`, *id, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		if err := filescan.Gate(ctx, tx, *id); err != nil {
			return err
		}
		return apperr.FieldError(field, "Upload the photo first (purpose wishlist_photo).")
	}
	return nil
}

func waitError(err error, field string) error {
	switch {
	case errors.Is(err, wishlist.ErrWaitRange):
		return apperr.FieldError(field, "Choose a wait between 1 hour and 1 year.")
	case errors.Is(err, wishlist.ErrWaitRequired):
		return apperr.Rule("wait_required_no_rate", "There is no exchange rate for this currency yet, so choose how long to wait.", nil)
	case errors.Is(err, wishlist.ErrShorterUnconfirm):
		return apperr.Rule("shorter_wait_needs_confirmation", "This is shorter than your cooling-off rule. Confirm to wait less.", nil)
	}
	return err
}

// Create adds an item (idempotent per key).
func (s *Service) Create(ctx context.Context, key string, in WishlistItemInput) (*WishlistItemDetail, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out WishlistItemDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "wishlist.create", in, func() (WishlistItemDetail, error) {
			id, err := s.create(ctx, tx, uid, in)
			if err != nil {
				return WishlistItemDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, id)
			if err != nil {
				return WishlistItemDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// checkCap applies the fair-use cap on open items (GET /limits
// max_open_wishlist_items).
func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "wishlist_items", openItemsQ, caps.OpenWishlistItems)
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in WishlistItemInput) (uuid.UUID, error) {
	if err := checkCap(ctx, tx, uid); err != nil {
		return uuid.Nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	name := cleanText(in.Name, 120)
	if name == nil {
		return uuid.Nil, apperr.FieldError("body.name", "Enter a name.")
	}
	cur := in.Currency
	if cur == "" {
		cur = u.BaseCurrency
	}
	if !currency.Valid(cur) {
		return uuid.Nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	price, err := finance.ParseAmount("body.price", in.Price, cur)
	if err != nil {
		return uuid.Nil, err
	}
	link, err := checkLink("body.link_url", in.LinkURL)
	if err != nil {
		return uuid.Nil, err
	}
	if in.CategoryID != nil {
		if err := checkCategory(ctx, tx, uid, *in.CategoryID, "body.category_id"); err != nil {
			return uuid.Nil, err
		}
	}
	if err := checkPhoto(ctx, tx, uid, in.PhotoFileID, "body.photo_file_id"); err != nil {
		return uuid.Nil, err
	}
	st, err := ensureSettings(ctx, tx, u)
	if err != nil {
		return uuid.Nil, err
	}
	rule, basis, err := ruleWait(ctx, tx, uid, st, price, cur, in.CategoryID)
	if err != nil {
		return uuid.Nil, err
	}
	hours, source, err := wishlist.ChooseWait(rule, in.WaitHours, in.ConfirmShorterWait)
	if err != nil {
		return uuid.Nil, waitError(err, "body.wait_hours")
	}
	now := s.now()
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into wishlist_items (id, user_id, name, price_minor, added_price_minor, currency, link_url, merchant_name,
		category_id, reason, photo_file_id, rule_wait_hours, wait_hours, wait_source, rule_basis, added_at, wait_ends_at)
		values ($1,$2,$3,$4,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, uid, *name, price, cur, link, cleanText(in.MerchantName, 120),
		in.CategoryID, cleanText(in.Reason, 1000), in.PhotoFileID, rule, hours, source, basisJSON(basis), now,
		now.Add(time.Duration(hours)*time.Hour)); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `insert into wishlist_price_points (item_id, user_id, price_minor, currency, source, recorded_at)
		values ($1,$2,$3,$4,'added',$5)`, id, uid, price, cur, now); err != nil {
		return uuid.Nil, err
	}
	return id, audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_item", EntityID: &id, Action: "created",
		Changes: map[string]any{"wait_hours": hours, "wait_source": source, "currency": cur}})
}

// WishlistItemPatch edits an item that is waiting or ready to decide (only the
// fields sent change).
type WishlistItemPatch struct {
	Version      int32      `json:"version" doc:"Current version (409 VERSION_CONFLICT when stale)"`
	Name         *string    `json:"name,omitempty" minLength:"1" maxLength:"120"`
	Price        *string    `json:"price,omitempty" doc:"New price in the item currency; recorded in the price history with today's date"`
	LinkURL      *string    `json:"link_url,omitempty" maxLength:"2048"`
	MerchantName *string    `json:"merchant_name,omitempty" maxLength:"120"`
	CategoryID   *uuid.UUID `json:"category_id,omitempty" doc:"The wait is not recalculated"`
	Reason       *string    `json:"reason,omitempty" maxLength:"1000"`
	PhotoFileID  *uuid.UUID `json:"photo_file_id,omitempty"`
	Clear        []string   `json:"clear,omitempty" enum:"link_url,merchant_name,category_id,reason,photo_file_id" maxItems:"5"`
}

// lockItem loads the caller's item for an action and checks the version
// and the state machine.
func (s *Service) lockItem(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32, action string) (*itemRow, error) {
	x, err := s.load(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if version != x.Version {
		return nil, apperr.VersionConflict()
	}
	if err := wishlist.Check(x.Status, action); err != nil {
		return nil, apperr.Rule("invalid_status_transition", "This item is "+strings.ReplaceAll(x.Status, "_", " ")+", so it cannot do that.",
			map[string]string{"from": x.Status, "action": action})
	}
	return x, nil
}

// Update edits an item.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p WishlistItemPatch) (*WishlistItemDetail, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	clear := map[string]bool{}
	for _, c := range p.Clear {
		clear[c] = true
	}
	var out *WishlistItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.lockItem(ctx, tx, uid, id, p.Version, wishlist.ActionEdit)
		if err != nil {
			return err
		}
		name, link, merchant, cat, reason, photo := &x.Name, x.LinkURL, x.MerchantName, x.CategoryID, x.Reason, x.PhotoFileID
		if p.Name != nil {
			if name = cleanText(*p.Name, 120); name == nil {
				return apperr.FieldError("body.name", "Enter a name.")
			}
		}
		if p.LinkURL != nil {
			if link, err = checkLink("body.link_url", *p.LinkURL); err != nil {
				return err
			}
		}
		if p.MerchantName != nil {
			merchant = cleanText(*p.MerchantName, 120)
		}
		if p.CategoryID != nil {
			if err := checkCategory(ctx, tx, uid, *p.CategoryID, "body.category_id"); err != nil {
				return err
			}
			cat = p.CategoryID
		}
		if p.Reason != nil {
			reason = cleanText(*p.Reason, 1000)
		}
		if p.PhotoFileID != nil {
			if err := checkPhoto(ctx, tx, uid, p.PhotoFileID, "body.photo_file_id"); err != nil {
				return err
			}
			photo = p.PhotoFileID
		}
		for field, sent := range map[string]bool{"link_url": p.LinkURL != nil, "merchant_name": p.MerchantName != nil,
			"category_id": p.CategoryID != nil, "reason": p.Reason != nil, "photo_file_id": p.PhotoFileID != nil} {
			if clear[field] && sent {
				return apperr.FieldError("body.clear", "A field cannot be both sent and cleared: "+field+".")
			}
		}
		if clear["link_url"] {
			link = nil
		}
		if clear["merchant_name"] {
			merchant = nil
		}
		if clear["category_id"] {
			cat = nil
		}
		if clear["reason"] {
			reason = nil
		}
		if clear["photo_file_id"] {
			photo = nil
		}
		price := x.price
		if p.Price != nil {
			if price, err = finance.ParseAmount("body.price", *p.Price, x.cur); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update wishlist_items set name = $2, link_url = $3, merchant_name = $4, category_id = $5, reason = $6,
			photo_file_id = $7, price_minor = $8, version = version + 1 where id = $1`, id, *name, link, merchant, cat, reason, photo, price); err != nil {
			return err
		}
		changes := map[string]any{}
		if price != x.price {
			if _, err := tx.Exec(ctx, `insert into wishlist_price_points (item_id, user_id, price_minor, currency, source, recorded_at)
				values ($1,$2,$3,$4,'updated',$5)`, id, uid, price, x.cur, s.now()); err != nil {
				return err
			}
			changes["price_updated"] = true
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_item", EntityID: &id, Action: "updated",
			Changes: changes}); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// Remove marks an item removed: it counts nowhere (history kept).
func (s *Service) Remove(ctx context.Context, id uuid.UUID, version int32) (*WishlistItemDetail, error) {
	return s.act(ctx, id, version, wishlist.ActionRemove, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if _, err := tx.Exec(ctx, `update wishlist_items set status = 'removed', removed_at = $2, version = version + 1 where id = $1`,
			id, s.now()); err != nil {
			return err
		}
		// A removed item is no longer shared with anyone.
		_, err := tx.Exec(ctx, `update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = $2, answer = null, comment = null,
			answered_at = null, version = version + 1
			where item_id = $1 and status <> 'withdrawn'`, id, s.now())
		return err
	})
}

// act runs one state-machine action on the caller's item and audits it.
func (s *Service) act(ctx context.Context, id uuid.UUID, version int32, action string, fn func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error) (*WishlistItemDetail, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.lockItem(ctx, tx, uid, id, version, action)
		if err != nil {
			return err
		}
		if err := fn(tx, uid, x); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_item", EntityID: &id, Action: action,
			Changes: map[string]any{"from": x.Status}}); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}
