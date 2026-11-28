package thinktwice

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// WishlistVersionInput carries the item version of a state change.
type WishlistVersionInput struct {
	Version int32 `json:"version" doc:"Current version (409 VERSION_CONFLICT when stale)"`
}

// WishlistBuyInput decides to buy.
type WishlistBuyInput struct {
	Version        int32 `json:"version"`
	ConfirmImpulse bool  `json:"confirm_impulse,omitempty" doc:"Required while the item is still waiting (buy now anyway): it is then marked impulse. 422 impulse_needs_confirmation otherwise"`
}

// Buy decides to buy: from ready_to_decide, or from waiting with
// confirm_impulse (marked impulse). The price now is the decision price;
// the regret check is scheduled with the settings delay.
func (s *Service) Buy(ctx context.Context, id uuid.UUID, in WishlistBuyInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionBuy, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		impulse := wishlist.IsImpulse(x.Status)
		if impulse && !in.ConfirmImpulse {
			return apperr.Rule("impulse_needs_confirmation", "You set a "+strconv.Itoa(x.Wait.Hours)+"-hour wait. Confirm to buy now anyway.",
				map[string]string{"wait_hours": strconv.Itoa(x.Wait.Hours), "wait_ends_at": x.WaitEndsAt.UTC().Format(time.RFC3339)})
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		now := s.now()
		due := wishlist.RegretDue(localDate(now, u.Loc), st.regretDays)
		if _, err = tx.Exec(ctx, `update wishlist_items set status = 'bought', impulse = $2, decided_at = $3, decision_price_minor = price_minor,
			bought_at = $3, regret_check_days = $4, regret_due_on = $5, regret_notified_at = null, version = version + 1 where id = $1`,
			x.ID, impulse, now, st.regretDays, due); err != nil {
			return err
		}
		// Expenses recorded before the item was marked bought can match too.
		return requestMatching(ctx, tx, uid, x.ID)
	})
}

// WishlistSkipInput decides not to buy.
type WishlistSkipInput struct {
	Version int32      `json:"version"`
	GoalID  *uuid.UUID `json:"goal_id,omitempty" doc:"Plan the kept amount into this goal (same currency): a planned contribution, never a recorded one"`
}

// Skip decides not to buy: the price now is added to Kept (in the item's
// currency). With goal_id, a planned contribution is added to that goal.
func (s *Service) Skip(ctx context.Context, id uuid.UUID, in WishlistSkipInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionSkip, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if _, err := tx.Exec(ctx, `update wishlist_items set status = 'skipped', decided_at = $2, decision_price_minor = price_minor,
			kept_minor = price_minor, version = version + 1 where id = $1`, x.ID, s.now()); err != nil {
			return err
		}
		if in.GoalID == nil {
			return nil
		}
		return s.plan(ctx, tx, uid, x.ID, *in.GoalID, x.price, x.cur)
	})
}

// WishlistPlanInput plans a skipped item's kept amount into a goal.
type WishlistPlanInput struct {
	Version int32     `json:"version"`
	GoalID  uuid.UUID `json:"goal_id" doc:"One of your goals in the item currency"`
}

// Plan adds a planned contribution of the kept amount to a goal for a
// skipped item that has none. Montra never moves money: the person records
// the contribution on the goal when they set the money aside.
func (s *Service) Plan(ctx context.Context, id uuid.UUID, in WishlistPlanInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionPlan, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if x.PlannedContributionID != nil {
			var open bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from goal_contributions where id = $1 and voided_at is null)`,
				*x.PlannedContributionID).Scan(&open); err != nil {
				return err
			}
			if open {
				return apperr.ConflictCode("already_planned", "This amount is already planned into a goal.", nil)
			}
		}
		return s.plan(ctx, tx, uid, x.ID, in.GoalID, *x.kept, x.cur)
	})
}

func (s *Service) plan(ctx context.Context, tx pgx.Tx, uid, itemID, goalID uuid.UUID, amount int64, cur string) error {
	cid, err := s.Goals.PlanContributionInTx(ctx, tx, uid, goalID, amount, cur, "Planned from Think Twice")
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update wishlist_items set planned_goal_id = $2, planned_contribution_id = $3 where id = $1`, itemID, goalID, cid)
	return err
}

// Reopen takes a skipped item back to the decision: its amount leaves Kept,
// and a still-planned goal contribution made from it is voided.
func (s *Service) Reopen(ctx context.Context, id uuid.UUID, in WishlistVersionInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionReopen, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if err := checkCap(ctx, tx, uid); err != nil {
			return err
		}
		if x.PlannedContributionID != nil {
			if _, err := s.Goals.VoidPlannedInTx(ctx, tx, uid, *x.PlannedContributionID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `update wishlist_items set status = 'ready_to_decide', decided_at = null, decision_price_minor = null,
			kept_minor = null, planned_goal_id = null, planned_contribution_id = null, version = version + 1 where id = $1`, x.ID)
		return err
	})
}

// WishlistWaitInput changes the wait.
type WishlistWaitInput struct {
	Version            int32 `json:"version"`
	WaitHours          int   `json:"wait_hours" minimum:"1" maximum:"8760" doc:"The new wait, counted from now"`
	ConfirmShorterWait bool  `json:"confirm_shorter_wait,omitempty" doc:"Required when the new end is before the end your rule gave (422 shorter_wait_needs_confirmation)"`
}

// Wait sets a new end of the cooling-off period, counted from now: to
// lengthen a wait, or to wait longer at the decision. Ending before the
// rule's end needs confirmation.
func (s *Service) Wait(ctx context.Context, id uuid.UUID, in WishlistWaitInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionWait, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		now := s.now()
		end := now.Add(time.Duration(in.WaitHours) * time.Hour)
		if err := wishlist.ChangeWait(now, x.AddedAt, x.ruleHours, end, in.ConfirmShorterWait); err != nil {
			return waitError(err, "body.wait_hours")
		}
		source := wishlist.SourceNoRate
		if x.ruleHours != nil {
			source = wishlist.SourceLonger
			ruleEnd := x.AddedAt.Add(time.Duration(*x.ruleHours) * time.Hour)
			if end.Before(ruleEnd) {
				source = wishlist.SourceShorter
			} else if end.Equal(ruleEnd) {
				source = wishlist.SourceRule
			}
		}
		_, err := tx.Exec(ctx, `update wishlist_items set status = 'waiting', wait_ends_at = $2, wait_hours = $3, wait_source = $4,
			ready_notified_at = null, version = version + 1 where id = $1`, x.ID, end, in.WaitHours, source)
		return err
	})
}

// WishlistReviewInput answers the regret check.
type WishlistReviewInput struct {
	Version int32  `json:"version"`
	Answer  string `json:"answer" enum:"worth_it,meh,regret"`
	Note    string `json:"note,omitempty" maxLength:"500"`
}

// Review answers the regret check of a bought item.
func (s *Service) Review(ctx context.Context, id uuid.UUID, in WishlistReviewInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionReview, func(tx pgx.Tx, _ uuid.UUID, x *itemRow) error {
		_, err := tx.Exec(ctx, `update wishlist_items set status = 'reviewed', review_answer = $2, review_note = $3, reviewed_at = $4,
			version = version + 1 where id = $1`, x.ID, in.Answer, cleanText(in.Note, 500), s.now())
		return err
	})
}

// WishlistLinkInput links the purchase transaction.
type WishlistLinkInput struct {
	Version       int32     `json:"version"`
	TransactionID uuid.UUID `json:"transaction_id" doc:"One of your expenses; each transaction can be linked to one item"`
}

// Link links a bought item to the expense that paid for it.
func (s *Service) Link(ctx context.Context, id uuid.UUID, in WishlistLinkInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionLink, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		return linkTx(ctx, tx, uid, x.ID, in.TransactionID)
	})
}

func linkTx(ctx context.Context, tx pgx.Tx, uid, itemID, txID uuid.UUID) error {
	var typ, status string
	err := tx.QueryRow(ctx, `select type, status from transactions where id = $1 and user_id = $2 and deleted_at is null`, txID, uid).Scan(&typ, &status)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.transaction_id", "Choose one of your expenses.")
	}
	if err != nil {
		return err
	}
	if (typ != "expense" && typ != "group_expense") || status == "voided" {
		return apperr.FieldError("body.transaction_id", "Choose one of your expenses.")
	}
	if _, err := tx.Exec(ctx, `update wishlist_items set linked_transaction_id = $2, version = version + 1 where id = $1`, itemID, txID); err != nil {
		if database.IsUniqueViolation(err, "wishlist_items_linked_tx_key") {
			return apperr.ConflictCode("transaction_already_linked", "This transaction is already linked to another wishlist item.", nil)
		}
		return err
	}
	return nil
}

// Unlink removes the purchase link.
func (s *Service) Unlink(ctx context.Context, id uuid.UUID, in WishlistVersionInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionLink, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if x.LinkedTransactionID == nil {
			return apperr.ConflictCode("not_linked", "No purchase is linked to this item.", nil)
		}
		if _, err := tx.Exec(ctx, `update wishlist_items set linked_transaction_id = null, version = version + 1 where id = $1`, x.ID); err != nil {
			return err
		}
		// Its stored possible purchases were not refreshed while it was linked.
		return requestMatching(ctx, tx, uid, x.ID)
	})
}

// WishlistPurchaseMatch is a transaction that looks like the item's purchase.
type WishlistPurchaseMatch struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	LocalDate     string         `json:"local_date"`
	Amount        apitypes.Money `json:"amount"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	CategoryID    *uuid.UUID     `json:"category_id,omitempty"`
	ReasonCodes   []string       `json:"reason_codes" enum:"amount_within_10_percent,same_category,merchant_matches,within_14_days" doc:"Why it matches"`
}

// PurchaseMatches lists expenses that match a bought item: the same
// currency, an amount within ±10 % of the decision price, a matching
// category or merchant, from the day of buying through 14 days later, and
// not linked to another item. Empty once a purchase is linked.
func (s *Service) PurchaseMatches(ctx context.Context, id uuid.UUID) ([]WishlistPurchaseMatch, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []WishlistPurchaseMatch{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		out, err = purchaseMatches(ctx, tx, uid, x, u.Loc)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// maxMatches bounds the matches listed (and stored) per item.
const maxMatches = 20

// purchaseMatches applies the matching rule (wishlist.Match) to one item:
// the caller's expenses in the item's currency within the amount band and
// the 14-day window, not linked to another item; at most maxMatches,
// oldest first. Nothing for items that cannot be linked or are linked.
func purchaseMatches(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, loc *time.Location) ([]WishlistPurchaseMatch, error) {
	out := []WishlistPurchaseMatch{}
	if wishlist.Check(x.Status, wishlist.ActionLink) != nil || x.LinkedTransactionID != nil || x.decision == nil || x.BoughtAt == nil {
		return out, nil
	}
	bought := localDate(*x.BoughtAt, loc)
	it := wishlist.MatchItem{Currency: x.cur, PriceMinor: *x.decision, BoughtOn: bought}
	if x.CategoryID != nil {
		it.CategoryID = x.CategoryID.String()
		var parent *uuid.UUID
		if err := tx.QueryRow(ctx, `select parent_id from categories where id = $1`, *x.CategoryID).Scan(&parent); err != nil && !database.IsNoRows(err) {
			return nil, err
		}
		if parent != nil {
			it.ParentID = parent.String()
		}
	}
	if x.MerchantName != nil {
		it.MerchantName = *x.MerchantName
	}
	if x.LinkURL != nil {
		it.LinkURL = *x.LinkURL
	}
	lo, hi := *x.decision-*x.decision/wishlist.MatchPercent-1, *x.decision+*x.decision/wishlist.MatchPercent+1
	rows, err := tx.Query(ctx, `select t.id, t.local_date, t.amount_minor, t.currency, t.description, m.name, t.category_id, c.parent_id
		from transactions t left join merchants m on m.id = t.merchant_id left join categories c on c.id = t.category_id
		where t.user_id = $1 and t.deleted_at is null and t.status <> 'voided' and t.type in ('expense','group_expense')
		  and t.currency = $2 and t.amount_minor between $3 and $4 and t.local_date between $5::date and $6::date
		  and not exists (select 1 from wishlist_items w where w.linked_transaction_id = t.id)
		order by t.local_date, t.created_at limit 200`, uid, x.cur, lo, hi, bought, bought.AddDate(0, 0, wishlist.MatchDays))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m WishlistPurchaseMatch
		var d time.Time
		var amt int64
		var cur string
		var parent *uuid.UUID
		if err := rows.Scan(&m.TransactionID, &d, &amt, &cur, &m.Description, &m.MerchantName, &m.CategoryID, &parent); err != nil {
			return nil, err
		}
		mt := wishlist.MatchTx{Currency: cur, AmountMinor: amt, LocalDate: d}
		if m.CategoryID != nil {
			mt.CategoryID = m.CategoryID.String()
		}
		if parent != nil {
			mt.CategoryParent = parent.String()
		}
		if m.MerchantName != nil {
			mt.MerchantName = *m.MerchantName
		}
		if m.Description != nil {
			mt.Description = *m.Description
		}
		ok, reasons := wishlist.Match(it, mt)
		if !ok {
			continue
		}
		m.LocalDate, m.Amount, m.ReasonCodes = finance.LocalDateString(d), apitypes.M(amt, cur), reasons
		out = append(out, m)
		if len(out) == maxMatches {
			break
		}
	}
	return out, rows.Err()
}

// WishlistPurchaseInput records the purchase as a new expense.
type WishlistPurchaseInput struct {
	Version      int32     `json:"version"`
	AccountID    uuid.UUID `json:"account_id" doc:"One of your accounts in the item currency"`
	LocalDate    string    `json:"local_date,omitempty" doc:"YYYY-MM-DD; default today"`
	MerchantName string    `json:"merchant_name,omitempty" maxLength:"120" doc:"Default: the item's shop"`
}

// RecordPurchase creates the expense for a bought item (amount = decision
// price, the item's category and name) and links it (idempotent per key).
func (s *Service) RecordPurchase(ctx context.Context, key string, id uuid.UUID, in WishlistPurchaseInput) (*WishlistItemDetail, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out WishlistItemDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "wishlist.purchase", struct {
			Item uuid.UUID
			In   WishlistPurchaseInput
		}{id, in}, func() (WishlistItemDetail, error) {
			x, err := s.lockItem(ctx, tx, uid, id, in.Version, wishlist.ActionLink)
			if err != nil {
				return WishlistItemDetail{}, err
			}
			if x.LinkedTransactionID != nil {
				return WishlistItemDetail{}, apperr.ConflictCode("already_linked", "A purchase is already linked to this item.", nil)
			}
			merchant := in.MerchantName
			if merchant == "" && x.MerchantName != nil {
				merchant = *x.MerchantName
			}
			txID, err := s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: "expense", AccountID: in.AccountID,
				Amount: money.Format(*x.decision, x.cur), Currency: x.cur, LocalDate: in.LocalDate, CategoryID: x.CategoryID,
				MerchantName: merchant, Description: x.Name}, "manual", nil)
			if err != nil {
				return WishlistItemDetail{}, err
			}
			if err := linkTx(ctx, tx, uid, x.ID, txID); err != nil {
				return WishlistItemDetail{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_item", EntityID: &x.ID,
				Action: "purchase_recorded", Changes: map[string]any{"transaction_id": txID, "account_id": in.AccountID}}); err != nil {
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
