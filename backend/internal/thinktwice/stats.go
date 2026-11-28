package thinktwice

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// WishlistKept is Kept in one currency.
type WishlistKept struct {
	Currency  string         `json:"currency"`
	ThisMonth apitypes.Money `json:"this_month" doc:"Items skipped this month (your local calendar)"`
	ThisYear  apitypes.Money `json:"this_year"`
	AllTime   apitypes.Money `json:"all_time"`
	Items     int            `json:"items" doc:"Skipped items counted"`
}

// WishlistCategoryRegret is the regret record of one category.
type WishlistCategoryRegret struct {
	CategoryID            *uuid.UUID `json:"category_id,omitempty" doc:"Omitted for items without a category"`
	CategoryName          *string    `json:"category_name,omitempty"`
	Reviews               int        `json:"reviews"`
	WorthIt               int        `json:"worth_it"`
	Meh                   int        `json:"meh"`
	Regret                int        `json:"regret"`
	RegretRateBP          int64      `json:"regret_rate_bp"`
	CurrentMinWaitHours   *int       `json:"current_min_wait_hours,omitempty" doc:"The category's minimum wait today"`
	SuggestedMinWaitHours *int       `json:"suggested_min_wait_hours,omitempty" doc:"Offered after 5 or more reviews (Make waits longer): 14 days, or double the current minimum, at most 90 days. Applied only when you tap it"`
	SuggestionRuleCode    *string    `json:"suggestion_rule_code,omitempty" enum:"five_reviews_longer_wait" doc:"Why the suggestion is shown"`
}

// WishlistStats are the Think Twice statistics.
type WishlistStats struct {
	Kept             []WishlistKept           `json:"kept" doc:"Per currency; never added across currencies"`
	KeptNote         string                   `json:"kept_note" doc:"English; localize by kept_note_code"`
	KeptNoteCode     string                   `json:"kept_note_code" enum:"kept_is_not_income_or_savings"`
	Waiting          int                      `json:"waiting"`
	ReadyToDecide    int                      `json:"ready_to_decide"`
	Bought           int                      `json:"bought" doc:"Bought and reviewed items"`
	Skipped          int                      `json:"skipped"`
	Impulse          int                      `json:"impulse" doc:"Bought before the wait ended"`
	Decided          int                      `json:"decided" doc:"Bought + skipped"`
	AverageWaitHours *int64                   `json:"average_wait_hours,omitempty" doc:"From adding to deciding, over decided items (rounded)"`
	PriceDropped     int                      `json:"price_dropped" doc:"Decided items whose price at the decision was below the price when added"`
	PriceDroppedBP   int64                    `json:"price_dropped_bp" doc:"price_dropped / decided in basis points"`
	Categories       []WishlistCategoryRegret `json:"categories" doc:"Regret rate by category (reviewed items), most reviews first"`
}

const keptNote = "Money you decided not to spend on items you listed. It is not counted as income or savings anywhere else."

// Stats returns Kept per currency and the buy/skip/regret statistics.
func (s *Service) Stats(ctx context.Context) (*WishlistStats, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &WishlistStats{Kept: []WishlistKept{}, KeptNote: keptNote, KeptNoteCode: "kept_is_not_income_or_savings", Categories: []WishlistCategoryRegret{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		now := s.now()
		if out.Kept, err = kept(ctx, tx, uid, now, u); err != nil {
			return err
		}
		var waitSecs, decided int64
		if err := tx.QueryRow(ctx, `select
			count(*) filter (where status = 'waiting' and wait_ends_at > $2)::int,
			count(*) filter (where status = 'ready_to_decide' or (status = 'waiting' and wait_ends_at <= $2))::int,
			count(*) filter (where status in ('bought','reviewed'))::int,
			count(*) filter (where status = 'skipped')::int,
			count(*) filter (where status in ('bought','reviewed') and impulse)::int,
			count(*) filter (where status in ('bought','reviewed','skipped') and decision_price_minor < added_price_minor)::int,
			coalesce(sum(extract(epoch from decided_at - added_at)) filter (where status in ('bought','reviewed','skipped')), 0)::bigint,
			count(*) filter (where status in ('bought','reviewed','skipped'))::bigint
			from wishlist_items where user_id = $1`, uid, now).Scan(&out.Waiting, &out.ReadyToDecide, &out.Bought, &out.Skipped, &out.Impulse,
			&out.PriceDropped, &waitSecs, &decided); err != nil {
			return err
		}
		out.Decided = int(decided)
		if decided > 0 {
			avg := (waitSecs + decided*1800) / (decided * 3600) // rounded to the nearest hour
			out.AverageWaitHours = &avg
			out.PriceDroppedBP = (int64(out.PriceDropped)*20000 + decided) / (2 * decided)
		}
		rows, err := tx.Query(ctx, `select i.category_id, c.name,
			count(*) filter (where i.review_answer = 'worth_it')::int, count(*) filter (where i.review_answer = 'meh')::int,
			count(*) filter (where i.review_answer = 'regret')::int, w.min_wait_hours
			from wishlist_items i left join categories c on c.id = i.category_id
			left join wishlist_category_waits w on w.user_id = i.user_id and w.category_id = i.category_id
			where i.user_id = $1 and i.status = 'reviewed' group by i.category_id, c.name, w.min_wait_hours
			order by count(*) desc, c.name nulls last`, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c WishlistCategoryRegret
			if err := rows.Scan(&c.CategoryID, &c.CategoryName, &c.WorthIt, &c.Meh, &c.Regret, &c.CurrentMinWaitHours); err != nil {
				return err
			}
			r := wishlist.CategoryReviews{WorthIt: c.WorthIt, Meh: c.Meh, Regret: c.Regret}
			c.Reviews, c.RegretRateBP = r.Total(), r.RegretRateBP()
			cur := 0
			if c.CurrentMinWaitHours != nil {
				cur = *c.CurrentMinWaitHours
			}
			if h, ok := wishlist.SuggestLongerWait(r, cur); ok && c.CategoryID != nil {
				code := "five_reviews_longer_wait"
				c.SuggestedMinWaitHours, c.SuggestionRuleCode = &h, &code
			}
			out.Categories = append(out.Categories, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func kept(ctx context.Context, tx pgx.Tx, uid uuid.UUID, now time.Time, u finance.UserContext) ([]WishlistKept, error) {
	rows, err := tx.Query(ctx, `select currency, kept_minor, decided_at from wishlist_items where user_id = $1 and status = 'skipped'`, uid)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (wishlist.KeptItem, error) {
		var k wishlist.KeptItem
		err := r.Scan(&k.Currency, &k.Minor, &k.DecidedAt)
		return k, err
	})
	if err != nil {
		return nil, err
	}
	out := []WishlistKept{}
	for _, t := range wishlist.Kept(items, now, u.Loc) {
		out = append(out, WishlistKept{Currency: t.Currency, ThisMonth: apitypes.M(t.Month, t.Currency), ThisYear: apitypes.M(t.Year, t.Currency),
			AllTime: apitypes.M(t.AllTime, t.Currency), Items: t.Count})
	}
	return out, nil
}

// WishlistSummary feeds the think_twice dashboard widget.
type WishlistSummary struct {
	ReadyToDecide     int              `json:"ready_to_decide"`
	Waiting           int              `json:"waiting"`
	PossiblePurchases int              `json:"possible_purchases" doc:"Bought items without a linked purchase for which a possible purchase was found (\"Possible purchase found\")"`
	NextDecisionAt    *time.Time       `json:"next_decision_at,omitempty" doc:"The soonest end of a wait still running"`
	KeptThisMonth     []apitypes.Money `json:"kept_this_month" doc:"Per currency"`
}

// Summary returns the dashboard widget figures.
func (s *Service) Summary(ctx context.Context) (*WishlistSummary, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &WishlistSummary{KeptThisMonth: []apitypes.Money{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		now := s.now()
		if err := tx.QueryRow(ctx, `select
			count(*) filter (where status = 'ready_to_decide' or (status = 'waiting' and wait_ends_at <= $2))::int,
			count(*) filter (where status = 'waiting' and wait_ends_at > $2)::int,
			min(wait_ends_at) filter (where status = 'waiting' and wait_ends_at > $2)
			from wishlist_items where user_id = $1 and status in ('waiting','ready_to_decide')`, uid, now).
			Scan(&out.ReadyToDecide, &out.Waiting, &out.NextDecisionAt); err != nil {
			return err
		}
		// Driven by the stored matches (bounded by the matching job), not by
		// the bought items.
		if err := tx.QueryRow(ctx, `select count(distinct m.item_id)::int from wishlist_purchase_matches m
			join wishlist_items i on i.id = m.item_id join transactions t on t.id = m.transaction_id
			where m.user_id = $1 and m.still_matches and i.status in ('bought','reviewed') and i.linked_transaction_id is null
			  and t.deleted_at is null and t.status <> 'voided'
			  and not exists (select 1 from wishlist_items w where w.linked_transaction_id = m.transaction_id)`, uid).
			Scan(&out.PossiblePurchases); err != nil {
			return err
		}
		k, err := kept(ctx, tx, uid, now, u)
		if err != nil {
			return err
		}
		for _, x := range k {
			if x.ThisMonth.AmountMinor > 0 {
				out.KeptThisMonth = append(out.KeptThisMonth, x.ThisMonth)
			}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
