package kitty

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Hooks implements groups.KittyHooks.
type Hooks struct{ S *Service }

var _ groups.KittyHooks = Hooks{}

type treatKey struct{}

// treatMark is the donate/treat expense a closing kitty records for itself
// (the only expense a closing kitty accepts) with each person's share from
// the frozen plan, in the kitty currency.
type treatMark struct {
	kitty  uuid.UUID
	shares map[uuid.UUID]int64
}

func withTreat(ctx context.Context, kittyID uuid.UUID, shares map[uuid.UUID]int64) context.Context {
	return context.WithValue(ctx, treatKey{}, treatMark{kitty: kittyID, shares: shares})
}

// treatShares returns the plan's shares when ctx records kittyID's treat.
func treatShares(ctx context.Context, kittyID uuid.UUID) (map[uuid.UUID]int64, bool) {
	v, ok := ctx.Value(treatKey{}).(treatMark)
	if !ok || v.kitty != kittyID {
		return nil, false
	}
	return v.shares, true
}

// KittyExpenseWritten validates a kitty-paid expense against the kitty's
// cash on hand and records it in the kitty currency, with the holder's
// advance when the kitty was short (spec §1.6 C).
func (h Hooks) KittyExpenseWritten(ctx context.Context, tx pgx.Tx, uid uuid.UUID, e groups.KittyExpense) error {
	k, err := loadKitty(ctx, tx, e.KittyID, true)
	if err != nil || k.GroupID != e.GroupID {
		return apperr.FieldError("body.payer_kitty_id", "Choose a kitty of this group.")
	}
	planShares, treat := treatShares(ctx, k.ID)
	if !k.open() && (!treat || k.State != StateClosing) {
		return apperr.ConflictCode("kitty_not_open", "This kitty no longer takes expenses.", map[string]string{"state": k.State})
	}
	// The amount in the kitty currency.
	amount := e.Amount
	if k.Currency != e.GroupCurrency {
		if e.OriginalCurrency == nil || *e.OriginalCurrency != k.Currency || e.OriginalAmount == nil {
			return apperr.FieldCode("body.original_currency", "kitty_currency",
				"This kitty is in "+k.Currency+": enter the amount paid in "+k.Currency+" with the rate to "+e.GroupCurrency+".",
				map[string]string{"currency": k.Currency})
		}
		amount = *e.OriginalAmount
	}
	members := map[uuid.UUID]bool{}
	rows, err := tx.Query(ctx, `select user_id from kitty_members where kitty_id = $1`, k.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		members[id] = true
	}
	// Only the kitty's members spend from it (permissions.can_add_expense).
	if !members[uid] && uid != k.Holder {
		return apperr.FieldCode("body.payer_kitty_id", "kitty_member_required", "Only members of this kitty can pay from it.", nil)
	}
	for i, p := range e.Participants {
		if !members[p] {
			return apperr.FieldCode("body.participants["+strconv.Itoa(i)+"].user_id", "kitty_member_required",
				"Everyone sharing a kitty expense must be in the kitty.", nil)
		}
	}
	shares := e.Shares
	switch {
	case treat:
		// The treat follows the frozen plan exactly, whatever the rounding of
		// the group-currency split.
		shares = make([]int64, len(e.Participants))
		var sum int64
		for i, p := range e.Participants {
			shares[i] = planShares[p]
			sum += shares[i]
		}
		if sum != amount {
			return apperr.Internal(errors.New("treat shares do not match the plan"))
		}
	case amount != e.Amount:
		// Re-allocate the group-currency split exactly in the kitty currency.
		if shares, err = dk.ByWeights(amount, e.Shares); err != nil {
			return apperr.FieldError("body.original_amount", "The amount cannot be split in "+k.Currency+".")
		}
	}
	l, err := loadLedger(ctx, tx, k, &e.ExpenseID)
	if err != nil {
		return err
	}
	available := l.cash // cash on hand without this expense
	var prevAdv int64
	var prevUser *uuid.UUID
	if !e.Created {
		if err := tx.QueryRow(ctx, `select advance_minor, advance_user_id from kitty_expenses where expense_id = $1`, e.ExpenseID).Scan(&prevAdv,
			&prevUser); err != nil && !database.IsNoRows(err) {
			return err
		}
	}
	// An edit keeps an advance already paid (never more than the amount);
	// it grows only when the kitty is short again.
	adv := min(prevAdv, amount)
	needed := amount - available
	if needed > adv {
		holder := uid == k.Holder
		if !holder || !e.Advance {
			can := "false"
			if holder {
				can = "true"
			}
			return apperr.Rule("kitty_insufficient_funds", "The kitty doesn't have enough cash for this.", map[string]string{
				"available": money(max(available-adv, 0), k.Currency).Amount, "shortfall": money(needed-adv, k.Currency).Amount, "currency": k.Currency,
				"can_advance": can, "kitty_id": k.ID.String()})
		}
		adv = needed
	}
	var advUser *uuid.UUID
	if adv > 0 {
		advUser = prevUser
		if advUser == nil || adv > prevAdv {
			h := k.Holder
			advUser = &h
		}
	}
	if _, err := tx.Exec(ctx, `insert into kitty_expenses (expense_id, kitty_id, group_id, amount_minor, advance_minor, advance_user_id)
		values ($1,$2,$3,$4,$5,$6) on conflict (expense_id) do update set amount_minor = excluded.amount_minor, advance_minor = excluded.advance_minor,
		advance_user_id = excluded.advance_user_id`, e.ExpenseID, k.ID, k.GroupID, amount, adv, advUser); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from kitty_expense_shares where expense_id = $1`, e.ExpenseID); err != nil {
		return err
	}
	for i, p := range e.Participants {
		if _, err := tx.Exec(ctx, `insert into kitty_expense_shares (expense_id, kitty_id, group_id, user_id, share_minor) values ($1,$2,$3,$4,$5)`,
			e.ExpenseID, k.ID, k.GroupID, p, shares[i]); err != nil {
			return err
		}
	}
	kind := "expense_added"
	if !e.Created {
		kind = "expense_edited"
	}
	eid := e.ExpenseID
	params := map[string]any{}
	if adv > 0 {
		params["advance_minor"] = adv
	}
	if err := event(ctx, tx, k, &uid, kind, nil, &eid, &amount, params); err != nil {
		return err
	}
	if k.State == StateCollecting {
		if err := activate(ctx, tx, &uid, k); err != nil {
			return err
		}
	}
	if err := bump(ctx, tx, k.ID); err != nil {
		return err
	}
	return checkLowBalance(ctx, tx, k, available-amount+adv, &uid)
}

// KittyExpenseRemoving refuses to delete an expense of a kitty that is no
// longer open (its close plan is fixed) and logs the deletion otherwise.
func (h Hooks) KittyExpenseRemoving(ctx context.Context, tx pgx.Tx, uid uuid.UUID, groupID, kittyID, expenseID uuid.UUID) error {
	k, err := loadKitty(ctx, tx, kittyID, true)
	if err != nil {
		return err
	}
	if !k.open() {
		return apperr.ConflictCode("kitty_not_open", "This kitty no longer takes expenses.", map[string]string{"state": k.State})
	}
	var amount int64
	if err := tx.QueryRow(ctx, `select amount_minor from kitty_expenses where expense_id = $1`, expenseID).Scan(&amount); err != nil && !database.IsNoRows(err) {
		return err
	}
	eid := expenseID
	if err := event(ctx, tx, k, &uid, "expense_deleted", nil, &eid, &amount, nil); err != nil {
		return err
	}
	if err := bump(ctx, tx, k.ID); err != nil {
		return err
	}
	l, err := loadLedger(ctx, tx, k, &eid)
	if err != nil {
		return err
	}
	return checkLowBalance(ctx, tx, k, l.cash, &uid)
}

// KittyHolder returns the current holder.
func (h Hooks) KittyHolder(ctx context.Context, tx pgx.Tx, kittyID uuid.UUID) (uuid.UUID, error) {
	k, err := loadKitty(ctx, tx, kittyID, false)
	if err != nil {
		return uuid.Nil, err
	}
	return k.Holder, nil
}

// LeaveGuard: a holder hands the kitty over first; a member leaves once
// their position is zero or moved into group balances (spec §1.8).
func (h Hooks) LeaveGuard(ctx context.Context, tx pgx.Tx, groupID, userID uuid.UUID) error {
	rows, err := tx.Query(ctx, `select `+kittyCols+` from kitties k where k.group_id = $1 and k.state in ('draft','collecting','active','closing')`, groupID)
	if err != nil {
		return err
	}
	ks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*kittyRow, error) { return scanKitty(r) })
	if err != nil {
		return err
	}
	for _, k := range ks {
		if k.Holder == userID && k.State != StateDraft {
			return apperr.Rule("hand_over_first", "Hand the kitty over to another member before leaving.", map[string]string{"kitty_id": k.ID.String()})
		}
		l, err := loadLedger(ctx, tx, k, nil)
		if err != nil {
			return err
		}
		if l.net(userID) != 0 || l.pending[userID] != 0 {
			return apperr.Rule("kitty_position_open", "Settle your kitty position, or move it into group balances, before leaving.",
				map[string]string{"kitty_id": k.ID.String()})
		}
	}
	return nil
}

// ArchiveGuard: active kitties must be closed before the group is archived
// or deleted.
func (h Hooks) ArchiveGuard(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from kitties where group_id = $1 and state in ('collecting','active','closing') limit 1`, groupID).Scan(&id)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return apperr.Rule("kitty_active", "Close the group's active kitties first.", map[string]string{"kitty_id": id.String()})
}
