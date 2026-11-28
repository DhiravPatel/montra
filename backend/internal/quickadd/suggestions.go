package quickadd

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
)

// QuickAddSuggestion offers "Save as a favourite?" for something recorded again
// and again. It is a rule, not a guess: the counts it shows are the rule.
type QuickAddSuggestion struct {
	Type       string              `json:"type" enum:"expense,income"`
	Merchant   finance.MerchantRef `json:"merchant"`
	Category   finance.CategoryRef `json:"category"`
	Amount     apitypes.Money      `json:"amount"`
	Account    QuickAddAccountRef  `json:"account" doc:"The active account these transactions used most often (ties: the most recent)"`
	Times      int                 `json:"times" doc:"How many matching transactions are in the window (at least 3)"`
	LastDate   string              `json:"last_date" doc:"YYYY-MM-DD of the most recent one"`
	WindowDays int                 `json:"window_days" doc:"The window: transactions dated today or up to this many days before"`
}

// QuickAddFavourites is what the favourites row shows.
type QuickAddFavourites struct {
	PinsVersion int32                `json:"pins_version"`
	MaxPins     int                  `json:"max_pins"`
	Favourites  []QuickAddTemplate   `json:"favourites" doc:"The pinned templates in the person's order"`
	Suggestions []QuickAddSuggestion `json:"suggestions" doc:"At most 3: the same type, merchant, category and amount recorded at least 3 times in the last 60 days, with no template for it and not dismissed"`
}

// QuickAddDismissInput dismisses one suggestion for good.
type QuickAddDismissInput struct {
	Type       string    `json:"type" enum:"expense,income"`
	MerchantID uuid.UUID `json:"merchant_id"`
	CategoryID uuid.UUID `json:"category_id"`
	Amount     string    `json:"amount" doc:"The suggestion's amount as a decimal"`
	Currency   string    `json:"currency" pattern:"^[A-Z]{3}$"`
}

// Favourites returns the pinned templates and the suggestions.
func (s *Service) Favourites(ctx context.Context) (*QuickAddFavourites, error) {
	return read(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (QuickAddFavourites, error) {
		out := QuickAddFavourites{MaxPins: MaxPins}
		var err error
		if out.PinsVersion, err = pinsVersion(ctx, tx, uid); err != nil {
			return out, err
		}
		if out.Favourites, err = listTemplates(ctx, tx, uid, ` and t.pinned_position is not null`, `t.pinned_position, t.id`); err != nil {
			return out, err
		}
		out.Suggestions, err = s.suggestions(ctx, tx, uid)
		return out, err
	})
}

// suggestionsSQL is the whole rule (W4 §3), deterministic:
//
//   - the person's own expenses and income, posted or pending, not voided,
//     with a merchant and a category, not made by a recurring rule (those
//     already record themselves), dated from $2 to $3 (today − 60 days to
//     today, in the person's time zone);
//   - grouped by type, merchant, category, amount and currency, kept when
//     there are at least 3;
//   - the merchant and the category are still active, and one of the
//     accounts used is still active (the one used most, then most recently);
//   - no template of the same type, merchant and category has that amount
//     or no amount at all;
//   - the person has not dismissed it.
//
// Ordered by how often, then how recently, then merchant name, amount and
// merchant ID, so the same records always give the same suggestions.
const suggestionsSQL = `with recent as (
	select t.type, t.merchant_id, t.category_id, t.amount_minor, t.currency, t.account_id, t.local_date
	from transactions t
	where t.user_id = $1 and t.deleted_at is null and t.status in ('posted','pending') and t.type in ('expense','income')
	  and t.merchant_id is not null and t.category_id is not null and t.recurring_rule_id is null
	  and t.local_date >= $2 and t.local_date <= $3
), grouped as (
	select type, merchant_id, category_id, amount_minor, currency, count(*)::int as times, max(local_date) as last_date
	from recent group by type, merchant_id, category_id, amount_minor, currency having count(*) >= $4
)
select g.type, m.id, m.name, c.id, c.name, c.icon, c.color, c.parent_id, c.system_key, g.amount_minor, g.currency,
	a.id, a.name, a.currency, a.account_type, g.times, g.last_date
from grouped g
join merchants m on m.id = g.merchant_id and m.user_id = $1 and m.status = 'active'
join categories c on c.id = g.category_id and c.user_id = $1 and c.status = 'active'
join lateral (
	select r.account_id from recent r join financial_accounts fa on fa.id = r.account_id and fa.user_id = $1 and fa.status = 'active'
	where r.type = g.type and r.merchant_id = g.merchant_id and r.category_id = g.category_id
	  and r.amount_minor = g.amount_minor and r.currency = g.currency
	group by r.account_id order by count(*) desc, max(r.local_date) desc, r.account_id limit 1) used on true
join financial_accounts a on a.id = used.account_id
where not exists (select 1 from quick_add_templates q where q.user_id = $1 and q.type = g.type and q.merchant_id = g.merchant_id
	and q.category_id = g.category_id and (q.amount_minor is null or (q.amount_minor = g.amount_minor and q.currency = g.currency)))
  and not exists (select 1 from quick_add_suggestion_dismissals d where d.user_id = $1 and d.type = g.type and d.merchant_id = g.merchant_id
	and d.category_id = g.category_id and d.amount_minor = g.amount_minor and d.currency = g.currency)
order by g.times desc, g.last_date desc, lower(m.name), g.amount_minor, m.id
limit $5`

func (s *Service) suggestions(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]QuickAddSuggestion, error) {
	out := []QuickAddSuggestion{}
	// Nothing to offer once the template cap is reached.
	var n int
	if err := tx.QueryRow(ctx, templatesQ, uid).Scan(&n); err != nil {
		return nil, err
	}
	if n >= caps.QuickAddTemplates {
		return out, nil
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	now := s.now().In(u.Loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := tx.Query(ctx, suggestionsSQL, uid, today.AddDate(0, 0, -SuggestionWindowDays), today, SuggestionMinTimes, maxSuggestions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d QuickAddSuggestion
		var amount int64
		var cur string
		var last time.Time
		if err := rows.Scan(&d.Type, &d.Merchant.ID, &d.Merchant.Name, &d.Category.ID, &d.Category.Name, &d.Category.Icon, &d.Category.Color,
			&d.Category.ParentID, &d.Category.SystemKey, &amount, &cur, &d.Account.ID, &d.Account.Name, &d.Account.Currency, &d.Account.AccountType,
			&d.Times, &last); err != nil {
			return nil, err
		}
		d.Amount, d.LastDate, d.WindowDays = apitypes.M(amount, cur), finance.LocalDateString(last), SuggestionWindowDays
		out = append(out, d)
	}
	return out, rows.Err()
}

// Dismiss hides one suggestion for good (repeating it changes nothing).
func (s *Service) Dismiss(ctx context.Context, in QuickAddDismissInput) error {
	if !currency.Valid(in.Currency) {
		return apperr.FieldError("body.currency", "Unknown currency.")
	}
	amount, err := finance.ParseAmount("body.amount", in.Amount, in.Currency)
	if err != nil {
		return err
	}
	_, err = write(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (struct{}, error) {
		_, err := tx.Exec(ctx, `insert into quick_add_suggestion_dismissals (user_id, type, merchant_id, category_id, amount_minor, currency)
			values ($1,$2,$3,$4,$5,$6) on conflict on constraint quick_add_suggestion_dismissals_key do nothing`,
			uid, in.Type, in.MerchantID, in.CategoryID, amount, in.Currency)
		return struct{}{}, err
	})
	return err
}
