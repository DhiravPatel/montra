// Package shopping implements Shopping Lists (docs/WAVE4_FEATURES.md §4,
// docs/FEATURES.md §3.52, ADR-072): lists of things to buy with an
// estimated total read from the Price Book, shared with friends or a
// group, ticked off together, and finished as one recorded purchase.
//
// A list never changes a balance: estimates are plans, never sent to a
// budget, and "Record the purchase" only links the transaction (or group
// expense) the person recorded through the usual add-expense flow.
// Everything is private to the people who can open the list (its owner,
// friends added one by one, and the current members of the group it is
// shared with): anyone else gets 404, and row-level security enforces the
// same rule in the database.
//
// Concurrency: the list and every item carry a version for edits; a tick
// is a small idempotent update of one item row (the ticker's ID and the
// time), so two people ticking different items lose nothing and two people
// ticking the same item converge on "ticked". Other people's changes
// arrive by refetch; there are no websockets.
package shopping

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// List states.
const (
	StatusOpen     = "open"
	StatusShopping = "shopping"
	StatusDone     = "done"
	StatusArchived = "archived"
)

// Reasons an item has no estimate (ShoppingItem.no_estimate_reason).
const (
	ReasonNotLinked     = "not_linked"     // no Price Book product and nothing typed
	ReasonNoPrice       = "no_price"       // the product has no bought price yet
	ReasonOtherCurrency = "other_currency" // the product was bought only in another currency (never converted)
	ReasonUnitMismatch  = "unit_mismatch"  // the item's unit is of another kind than the product's
)

// Price is a Price Book product's latest bought price in one currency.
// Found is false when the product is not the caller's; PerUnit is nil when
// there is no such price (Reason: no_price or other_currency).
type Price struct {
	Found    bool
	Name     string
	Unit     string // the product's unit
	Archived bool
	Reason   string
	PointID  uuid.UUID
	Date     time.Time
	PerUnit  *big.Rat // exact minor units per product unit
	Pack     *big.Rat // the pack size last bought, in the product's unit
}

// ProductRef is a Price Book product offered while typing an item.
type ProductRef struct {
	ID    uuid.UUID
	Name  string
	Group *string
	Unit  string
}

// PricePaid is the price paid for one line when a list is finished.
type PricePaid struct {
	ProductID uuid.UUID
	PaidMinor int64
	Currency  string
	On        time.Time
	Quantity  *big.Rat
	Unit      string
	Store     string
	Field     string // prefix of field errors
}

// PriceBook connects My Price Book without this package depending on it
// (wired in internal/app). Every call runs inside the caller's transaction
// as uid, so a person only reads and writes their own Price Book.
type PriceBook interface {
	// LastPrices answers the latest bought price of each of the caller's
	// products in cur, per unit by the Price Book's own rule.
	LastPrices(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, productIDs []uuid.UUID) (map[uuid.UUID]Price, error)
	// SearchProducts lists the caller's active products matching q.
	SearchProducts(ctx context.Context, tx pgx.Tx, uid uuid.UUID, q string, limit int) ([]ProductRef, error)
	// AddPoint adds a bought price point through the Price Book's own
	// create path, marked with source shopping_list.
	AddPoint(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p PricePaid) (uuid.UUID, error)
}

// BudgetLeft is what is left in a budget this period, as the Budgets
// screen shows it.
type BudgetLeft struct {
	ID          uuid.UUID
	Name        string
	Currency    string
	Status      string
	HasProgress bool // false while the budget is paused or archived
	PeriodStart string
	PeriodEnd   string
	Remaining   int64
	Overspent   int64
}

// BudgetFunc reads a budget the caller can see (nil, nil when they
// cannot), through the Budgets service. It never writes to the budget.
type BudgetFunc func(ctx context.Context, budgetID uuid.UUID) (*BudgetLeft, error)

// Service implements Shopping Lists.
type Service struct {
	DB *database.DB
	// Prices is My Price Book; nil leaves linked items without automatic
	// estimates and refuses price points at finish.
	Prices PriceBook
	// Budget reads the linked budget; nil leaves "left in budget" out.
	Budget BudgetFunc
	Now    func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

// exponent is the currency's minor-unit digits.
func exponent(cur string) int {
	e := currency.Exponent(cur)
	if e < 0 {
		return 2
	}
	return e
}

// majorDecimal renders exact minor units as major units to 6 decimals.
func majorDecimal(r *big.Rat, cur string) string {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent(cur))), nil))
	return new(big.Rat).Quo(r, scale).FloatString(6)
}

// ---------------------------------------------------------------- text

// cleanText cleans optional free text: nil when empty; card, account,
// CVV, PIN, OTP and password values are refused (contains_secret).
func cleanText(field, s string, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

func requiredText(field, s string, maxRunes int, msg string) (string, error) {
	out, err := cleanText(field, s, maxRunes)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", apperr.FieldCode(field, textsafe.CodeRequired, msg, nil)
	}
	return *out, nil
}

// quantity parses an item quantity (default 1): positive, at most 3
// decimals, exactly as the Price Book reads quantities.
func quantity(field, s string) (*big.Rat, error) {
	if strings.TrimSpace(s) == "" {
		return big.NewRat(1, 1), nil
	}
	q, err := pricecalc.ParseQuantity(s)
	if err != nil {
		return nil, apperr.FieldError(field, "Enter a number greater than 0 with at most 3 decimals (up to 1,000,000,000).")
	}
	return q, nil
}

func unitField(field, u string) (*string, error) {
	if u == "" {
		return nil, nil
	}
	if !pricecalc.ValidUnit(u) {
		return nil, apperr.FieldError(field, "Choose a unit.")
	}
	return &u, nil
}

// ---------------------------------------------------------------- caps

// Fair-use caps (GET /limits max_open_shopping_lists,
// max_shopping_list_items): lists the person owns that are open or being
// shopped; items on one list.
const openListsQ = `select count(*) from shopping_lists where owner_user_id = $1 and status in ('open','shopping')`

func checkListCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "shopping_lists", openListsQ, caps.OpenShoppingLists)
}

// checkItemCap refuses more items once a list would hold over the cap.
func checkItemCap(ctx context.Context, tx pgx.Tx, listID uuid.UUID, adding int) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from shopping_list_items where list_id = $1`, listID).Scan(&n); err != nil {
		return err
	}
	if n+adding > caps.ShoppingListItems {
		return apperr.Rule("record_limit_reached", "A shopping list holds up to 200 items. Remove ones you no longer need.",
			map[string]string{"resource": "shopping_list_items", "limit": "200"})
	}
	return nil
}

// ---------------------------------------------------------------- audit & idempotency

func record(ctx context.Context, tx pgx.Tx, owner, actor, listID uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &owner, ActorUserID: &actor, EntityType: "shopping_list", EntityID: &listID,
		Action: action, Changes: changes})
}

// idem runs an idempotent create inside the caller's transaction.
func idem[T any](ctx context.Context, s *Service, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (T, error)) (*T, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out T
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, op, req, func() (T, error) { return fn(tx, uid) })
		return err
	})
	if err != nil {
		return nil, false, mapErr(err)
	}
	return &out, replayed, nil
}

// write runs fn as the caller in one transaction.
func (s *Service) write(ctx context.Context, fn func(tx pgx.Tx, me uuid.UUID) error) error {
	me, err := userCtx(ctx)
	if err != nil {
		return err
	}
	return mapErr(s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error { return fn(tx, me) }))
}

// mapErr maps database errors; a row-level-security refusal (someone lost
// access between the read and the write) answers 404 like any record the
// caller may not see.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if pe, ok := database.PgError(err); ok && pe.Code == "42501" {
		return apperr.NotFound("shopping list")
	}
	return database.MapError(err)
}

// myName is the caller's display name, kept as the label of their ticks.
func myName(ctx context.Context, tx pgx.Tx, me uuid.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select coalesce((select display_name from profiles where user_id = $1), '')`, me).Scan(&name)
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	return name, err
}
