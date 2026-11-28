package kitty

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	dk "montra/backend/internal/domain/kitty"
	dl "montra/backend/internal/domain/ledger"
	mon "montra/backend/internal/domain/money"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// KittyPlanLineDTO is one person's line of the close plan with every step
// of the arithmetic: contributed − shares + adjustments = position;
// position + advances = net; net + rule adjustment − treat share =
// entitlement. Contributed, shares and adjustments are shown to the holder,
// group admins and the person themselves.
type KittyPlanLineDTO struct {
	Person         KittyPersonRef  `json:"person"`
	Holder         bool            `json:"holder"`
	Contributed    *apitypes.Money `json:"contributed,omitempty"`
	Shares         *apitypes.Money `json:"shares,omitempty"`
	Adjustments    *apitypes.Money `json:"adjustments,omitempty"`
	Position       apitypes.Money  `json:"position"`
	Advances       apitypes.Money  `json:"advances"`
	Net            apitypes.Money  `json:"net"`
	RuleAdjustment apitypes.Money  `json:"rule_adjustment" doc:"What the close rule changes (0 for return by usage)"`
	TreatShare     apitypes.Money  `json:"treat_share" doc:"donate: this person's share of the treat"`
	Remainder      apitypes.Money  `json:"remainder" doc:"Rounding remainder minor units (always on the holder)"`
	Entitlement    apitypes.Money  `json:"entitlement" doc:"What this person ends up with out of the pool"`
	Settle         apitypes.Money  `json:"settle" doc:"Member: positive, the holder refunds them; negative, they top up. Holder: net of everyone else's (the plan sums to zero)"`
}

// KittyPlanTransfer is one refund or top-up of the plan.
type KittyPlanTransfer struct {
	Kind   string         `json:"kind" enum:"refund,top_up"`
	From   KittyPersonRef `json:"from"`
	To     KittyPersonRef `json:"to"`
	Amount apitypes.Money `json:"amount"`
}

// KittyClosePlanDTO is a close plan.
type KittyClosePlanDTO struct {
	Rule       string              `json:"rule" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate"`
	Cash       apitypes.Money      `json:"cash_on_hand"`
	Advances   apitypes.Money      `json:"advances"`
	Leftover   apitypes.Money      `json:"leftover" doc:"cash_on_hand − advances: what equal and by-contribution rules share out"`
	Treat      apitypes.Money      `json:"treat" doc:"donate: the leftover spent on the treat"`
	Lines      []KittyPlanLineDTO  `json:"lines"`
	Transfers  []KittyPlanTransfer `json:"transfers"`
	Sum        apitypes.Money      `json:"sum" doc:"Σ settle; always exactly 0"`
	Frozen     bool                `json:"frozen" doc:"true once closing started"`
	ComputedAt time.Time           `json:"computed_at"`
}

// KittyCloseInput starts closing a kitty.
type KittyCloseInput struct {
	Version               int32      `json:"version"`
	Rule                  string     `json:"rule,omitempty" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate" doc:"Default: the kitty's close rule"`
	RolloverTargetKittyID *uuid.UUID `json:"rollover_target_kitty_id,omitempty" doc:"roll_over: another open kitty of the group with the same holder (422 kitty_rollover_holder) and currency (422 kitty_rollover_currency). Leave it out for a repeating kitty: the leftover rolls into the next period, which starts collecting now"`
	TreatDescription      string     `json:"treat_description,omitempty" maxLength:"200" doc:"donate: what the leftover is spent on (every member approves before it is recorded)"`
	FXRate                string     `json:"fx_rate,omitempty" doc:"donate in a kitty whose currency is not the group currency: group-currency units per kitty-currency unit (exact decimal). The treat is recorded in the group currency at this rate, which every member sees before approving (422 kitty_fx_rate_required without it)"`
}

// KittyMoveInput moves the caller's position into group balances.
type KittyMoveInput struct {
	Version int32  `json:"version"`
	FXRate  string `json:"fx_rate,omitempty" doc:"A kitty in another currency: group-currency units per kitty-currency unit that you confirm (exact decimal); the moved amount is converted at it (half away from zero) and the rate is kept with the move (422 kitty_fx_rate_required without it)"`
}

// KittyTreatFXDTO is the disclosed rate of a donate/treat in a kitty whose
// currency is not the group currency.
type KittyTreatFXDTO struct {
	Rate        string         `json:"rate" doc:"Group-currency units per kitty-currency unit (source manual)"`
	Source      string         `json:"source" enum:"manual"`
	GroupAmount apitypes.Money `json:"group_amount" doc:"The treat in the group currency"`
	At          time.Time      `json:"at"`
}

// KittySettlementAction acts on a close-plan settlement.
type KittySettlementAction struct {
	Version   int32      `json:"version"`
	Method    string     `json:"method,omitempty" enum:"cash,bank_transfer,upi,other" doc:"report: a label only"`
	Reason    string     `json:"reason,omitempty" maxLength:"500" doc:"dispute: what both of you will see"`
	AccountID *uuid.UUID `json:"account_id,omitempty" doc:"report (payer) or confirm (payee): record it in one of your accounts as a kitty_transfer"`
	FXRate    string     `json:"fx_rate,omitempty" doc:"move, for a kitty in another currency: group-currency units per kitty-currency unit that you confirm"`
}

// storedPlan is the frozen plan (domain values plus when it was made).
type storedPlan struct {
	Plan dk.Plan   `json:"plan"`
	At   time.Time `json:"at"`
}

func planFor(k *kittyRow, l *ledger, rule string) (dk.Plan, error) {
	p, err := dk.MakePlan(rule, k.Holder, l.list())
	if err != nil {
		return p, apperr.Internal(err)
	}
	return p, nil
}

// planDTO renders a plan for the caller (privacy as in KittyPlanLineDTO).
func planDTO(p dk.Plan, cur string, me uuid.UUID, a actor, ns map[uuid.UUID]KittyPersonRef, frozen bool, at time.Time) *KittyClosePlanDTO {
	out := &KittyClosePlanDTO{Rule: p.Rule, Cash: money(p.Cash, cur), Advances: money(p.Advances, cur), Leftover: money(p.Leftover, cur),
		Treat: money(p.Treat, cur), Lines: []KittyPlanLineDTO{}, Transfers: []KittyPlanTransfer{}, Sum: money(p.Sum(), cur), Frozen: frozen, ComputedAt: at}
	var holder uuid.UUID
	for _, l := range p.Lines {
		if l.Holder {
			holder = l.UserID
		}
	}
	for _, l := range p.Lines {
		line := KittyPlanLineDTO{Person: person(ns, l.UserID), Holder: l.Holder, Position: money(l.Position, cur), Advances: money(l.Advances, cur),
			Net: money(l.Net, cur), RuleAdjustment: money(l.RuleAdjustment, cur), TreatShare: money(l.TreatShare, cur), Remainder: money(l.Remainder, cur),
			Entitlement: money(l.Entitlement, cur), Settle: money(l.Settle, cur)}
		if a.privileged() || l.UserID == me {
			c, s, adj := money(l.Contributed, cur), money(l.Shares, cur), money(l.Adjustments, cur)
			line.Contributed, line.Shares, line.Adjustments = &c, &s, &adj
		}
		out.Lines = append(out.Lines, line)
		if !l.Holder && l.Settle != 0 {
			t := KittyPlanTransfer{Kind: "refund", From: person(ns, holder), To: person(ns, l.UserID), Amount: money(l.Settle, cur)}
			if l.Settle < 0 {
				t = KittyPlanTransfer{Kind: "top_up", From: person(ns, l.UserID), To: person(ns, holder), Amount: money(-l.Settle, cur)}
			}
			out.Transfers = append(out.Transfers, t)
		}
	}
	return out
}

// PreviewClosePlan shows the close plan a rule would give now.
func (s *Service) PreviewClosePlan(ctx context.Context, id uuid.UUID, rule string) (*KittyClosePlanDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *KittyClosePlanDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		k, a, err := s.access(ctx, tx, me, id, false)
		if err != nil {
			return err
		}
		asked := rule
		if rule == "" {
			rule = k.CloseRule
		}
		if _, err := oneOf("rule", rule, "", closeRules...); err != nil {
			return err
		}
		ns, _, err := names(ctx, tx, k.GroupID)
		if err != nil {
			return err
		}
		// The frozen plan, unless the holder or an admin is choosing another
		// rule while a treat waits for answers (a preview of that rule).
		if len(k.ClosePlan) > 0 && (asked == "" || !k.treatPending()) {
			var sp storedPlan
			if err := json.Unmarshal(k.ClosePlan, &sp); err != nil {
				return err
			}
			out = planDTO(sp.Plan, k.Currency, me, a, ns, true, sp.At)
			return nil
		}
		l, err := loadLedger(ctx, tx, k, nil)
		if err != nil {
			return err
		}
		p, err := planFor(k, l, rule)
		if err != nil {
			return err
		}
		out = planDTO(p, k.Currency, me, a, ns, false, s.now())
		return nil
	})
	return out, database.MapError(err)
}

// Close starts closing a kitty (holder or admins). While it is closing and
// no settlement exists yet (a donate/treat waits for approvals, or the plan
// went back to rule selection), it chooses the rule again: a new close
// round with a newly frozen plan.
func (s *Service) Close(ctx context.Context, id uuid.UUID, in KittyCloseInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder && !a.Admin {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if !k.replannable() {
			return errState(k.State)
		}
		rule, err := oneOf("body.rule", in.Rule, k.CloseRule, closeRules...)
		if err != nil {
			return err
		}
		var target *kittyRow
		nextPeriod := false
		if rule == dk.RuleRollOver {
			switch {
			case in.RolloverTargetKittyID == nil && k.Repeat == "monthly":
				nextPeriod = true
			case in.RolloverTargetKittyID == nil:
				return apperr.FieldError("body.rollover_target_kitty_id", "Choose the kitty to roll the leftover into.")
			default:
				if target, err = rolloverTarget(ctx, tx, k, *in.RolloverTargetKittyID); err != nil {
					return err
				}
			}
		}
		var desc *string
		var rate *big.Rat
		if rule == dk.RuleDonate {
			d, err := cleanName("body.treat_description", in.TreatDescription, 200)
			if err != nil {
				return err
			}
			desc = &d
			if a.HolderDeleted {
				// The cash a treat would spend went with the deleted holder.
				return apperr.Rule("kitty_holder_deleted",
					"The holder deleted their account: a group admin asks another member to take over before choosing a treat.", nil)
			}
			if k.Currency != a.Group.Currency {
				if rate, err = parseFXRate(in.FXRate, k.Currency, a.Group.Currency); err != nil {
					return err
				}
			}
		}
		if rate == nil && strings.TrimSpace(in.FXRate) != "" {
			return apperr.FieldError("body.fx_rate", "A rate is only needed to donate from a kitty in another currency.")
		}
		return s.startClose(ctx, tx, &me, k, closeChoice{rule: rule, target: target, nextPeriod: nextPeriod, treatDesc: desc, treatRate: rate})
	})
}

// rolloverTarget checks the kitty a leftover rolls into. Roll-over moves no
// money, so the leftover must stay where it physically is: with the same
// holder, in the same currency (ADR-056). Anything else is returned (or
// handed over first).
func rolloverTarget(ctx context.Context, tx pgx.Tx, k *kittyRow, id uuid.UUID) (*kittyRow, error) {
	target, err := loadKitty(ctx, tx, id, true)
	if err != nil || target.ID == k.ID || target.GroupID != k.GroupID || !target.open() {
		return nil, apperr.Rule("kitty_rollover_target", "Roll over into another open kitty of this group.", nil)
	}
	if target.Holder != k.Holder {
		return nil, apperr.Rule("kitty_rollover_holder",
			"Roll over only into a kitty with the same holder: the leftover stays with them. Hand one kitty over first, or return the leftover.", nil)
	}
	if target.Currency != k.Currency {
		return nil, apperr.Rule("kitty_rollover_currency",
			"Roll over only into a kitty in the same currency: the leftover is held in this kitty's currency. Return it instead.",
			map[string]string{"currency": k.Currency, "target_currency": target.Currency})
	}
	return target, nil
}

// parseFXRate reads a rate the person confirms: group-currency units per
// kitty-currency unit (422 kitty_fx_rate_required when it is missing).
func parseFXRate(raw, from, to string) (*big.Rat, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, apperr.Rule("kitty_fx_rate_required", "This kitty is in another currency than the group: enter the rate you use to convert it.",
			map[string]string{"currency": from, "group_currency": to})
	}
	r, err := mon.ParseRate(strings.TrimSpace(raw))
	if err != nil || r.Sign() <= 0 {
		return nil, apperr.FieldError("body.fx_rate", "Enter a positive exact rate ("+to+" per 1 "+from+").")
	}
	return r, nil
}

// convertSigned converts a signed kitty amount into the group currency
// (half away from zero), keeping its sign.
func convertSigned(amount int64, from, to string, rate *big.Rat) (int64, error) {
	abs := amount
	if abs < 0 {
		abs = -abs
	}
	c, err := mon.Convert(abs, from, to, rate)
	if err != nil {
		return 0, apperr.FieldError("body.fx_rate", "The converted amount is out of range.")
	}
	if c.ToMinor <= 0 {
		return 0, apperr.FieldCode("body.fx_rate", "converted_too_small", "The converted amount is less than the smallest unit of "+to+".",
			map[string]string{"currency": to})
	}
	if amount < 0 {
		return -c.ToMinor, nil
	}
	return c.ToMinor, nil
}

// closeChoice is what the person closing chose.
type closeChoice struct {
	rule       string
	target     *kittyRow
	nextPeriod bool // roll over into the next period of a repeating kitty
	treatDesc  *string
	treatRate  *big.Rat
}

// startClose freezes the plan and creates the settlements (or rolls over).
// From a closing kitty without settlements it starts a new close round.
func (s *Service) startClose(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k *kittyRow, c closeChoice) error {
	if !k.replannable() {
		return errState(k.State)
	}
	replan := k.State == StateClosing
	var pending int
	if err := tx.QueryRow(ctx, `select count(*) from kitty_contributions where kitty_id = $1 and status = 'reported'`, k.ID).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return apperr.Rule("kitty_contributions_pending", "Confirm or dispute the contributions waiting for you before closing.",
			map[string]string{"count": itoa(pending)})
	}
	var handover bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_handovers where kitty_id = $1 and status = 'pending')`, k.ID).Scan(&handover); err != nil {
		return err
	}
	if handover {
		return apperr.ConflictCode("kitty_handover_pending", "A handover is already waiting for an answer.", nil)
	}
	target := c.target
	if c.nextPeriod {
		next, err := s.nextPeriod(ctx, tx, k)
		if err != nil {
			return err
		}
		if err := event(ctx, tx, k, by, "period_closed", nil, &next.ID, nil, map[string]any{"leftover": "carry_over", "manual": true}); err != nil {
			return err
		}
		target = next
	}
	l, err := loadLedger(ctx, tx, k, nil)
	if err != nil {
		return err
	}
	p, err := planFor(k, l, c.rule)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(storedPlan{Plan: p, At: s.now().UTC()})
	if err != nil {
		return err
	}
	round := k.CloseRound
	if replan {
		round++
	}
	var rate *string
	if c.treatRate != nil {
		r := mon.FormatRate(c.treatRate)
		rate = &r
	}
	previous := k.CloseRule
	if _, err := tx.Exec(ctx, `update kitties set state = 'closing', closing_at = coalesce(closing_at, now()), close_rule = $2, close_plan = $3,
		treat_description = $4, rollover_target_kitty_id = $5, close_round = $6, treat_fx_rate = $7::numeric,
		treat_fx_rate_at = case when $7::text is null then null else now() end, version = version + 1 where id = $1`,
		k.ID, c.rule, raw, c.treatDesc, targetID(target), round, rate); err != nil {
		return err
	}
	k.State, k.CloseRule, k.ClosePlan, k.TreatDescription, k.CloseRound, k.TreatFXRate = StateClosing, c.rule, raw, c.treatDesc, round, rate
	if rate != nil {
		now := s.now()
		k.TreatFXRateAt = &now
	} else {
		k.TreatFXRateAt = nil
	}
	kind, action := "close_started", "close_started"
	params := map[string]any{"rule": c.rule}
	if replan {
		kind, action = "close_rule_changed", "close_rule_changed"
		params["previous_rule"], params["round"] = previous, round
	}
	if rate != nil {
		params["fx_rate"] = *rate
	}
	if err := event(ctx, tx, k, by, kind, nil, nil, &p.Cash, params); err != nil {
		return err
	}
	if err := record(ctx, tx, by, k, "kitty", k.ID, action, map[string]any{"rule": c.rule, "cash_minor": p.Cash, "round": round}); err != nil {
		return err
	}
	if c.rule == dk.RuleRollOver {
		return s.carry(ctx, tx, by, k, target, l)
	}
	ms, err := memberIDs(ctx, tx, k)
	if err != nil {
		return err
	}
	if err := notify(ctx, tx, k, by, NoticeClosing, ms); err != nil {
		return err
	}
	if c.rule == dk.RuleDonate && p.Treat > 0 {
		return nil // settlements are created once every member approves the treat
	}
	if err := createSettlements(ctx, tx, k, p); err != nil {
		return err
	}
	return s.finish(ctx, tx, by, k)
}

func targetID(t *kittyRow) *uuid.UUID {
	if t == nil {
		return nil
	}
	return &t.ID
}

func createSettlements(ctx context.Context, tx pgx.Tx, k *kittyRow, p dk.Plan) error {
	for _, l := range p.Lines {
		if l.Holder || l.Settle == 0 {
			continue
		}
		kind, payer, payee, amt := "refund", k.Holder, l.UserID, l.Settle
		if l.Settle < 0 {
			kind, payer, payee, amt = "top_up", l.UserID, k.Holder, -l.Settle
		}
		if _, err := tx.Exec(ctx, `insert into kitty_settlements (kitty_id, group_id, kind, payer_user_id, payee_user_id, member_user_id, amount_minor, currency)
			values ($1,$2,$3,$4,$5,$6,$7,$8)`, k.ID, k.GroupID, kind, payer, payee, l.UserID, amt, k.Currency); err != nil {
			return err
		}
	}
	return nil
}

// carry rolls every net position over into target (another kitty, or the
// next period) and closes k: carry_out here, carry_in there.
func (s *Service) carry(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k, target *kittyRow, l *ledger) error {
	src, dst := k.ID, target.ID
	for _, id := range l.order {
		m := l.members[id]
		if m.Position() == 0 && m.Advances == 0 {
			continue
		}
		if err := entry(ctx, tx, k, id, "carry_out", -m.Position(), -m.Advances, entryRef{kitty: &dst}, by); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id) values ($1,$2,$3) on conflict do nothing`, target.ID,
			target.GroupID, id); err != nil {
			return err
		}
		if err := entry(ctx, tx, target, id, "carry_in", m.Net(), 0, entryRef{kitty: &src}, by); err != nil {
			return err
		}
	}
	cash := l.cash
	if err := event(ctx, tx, target, by, "carried_in", nil, &src, &cash, map[string]any{"from_kitty_name": k.Name}); err != nil {
		return err
	}
	if err := event(ctx, tx, k, by, "rolled_over", nil, &dst, &cash, map[string]any{"to_kitty_name": target.Name}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update kitties set version = version + 1 where id = $1`, target.ID); err != nil {
		return err
	}
	return s.finish(ctx, tx, by, k)
}

// treatPending: a donate/treat plan waits for every member's answer (the
// treat is not recorded and no settlement exists yet).
func (k *kittyRow) treatPending() bool {
	return k.State == StateClosing && len(k.ClosePlan) > 0 && k.CloseRule == dk.RuleDonate && k.TreatExpenseID == nil && k.planTreat() > 0
}

// planTreat is the frozen plan's treat (0 without one).
func (k *kittyRow) planTreat() int64 {
	var sp storedPlan
	if len(k.ClosePlan) == 0 || json.Unmarshal(k.ClosePlan, &sp) != nil {
		return 0
	}
	return sp.Plan.Treat
}

// finish closes a closing kitty once every settlement is done. Settlements
// whose payee deleted their account are resolved first (ADR-056).
func (s *Service) finish(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k *kittyRow) error {
	if k.State != StateClosing || k.awaitingRule() || k.treatPending() {
		return nil
	}
	if err := s.resolveDeleted(ctx, tx, k, by); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from kitty_settlements where kitty_id = $1 and status in ('proposed','user_reported_paid','disputed')`,
		k.ID).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `update kitties set state = 'closed', closed_at = now(), low_balance_alerted_at = null, version = version + 1 where id = $1`,
		k.ID); err != nil {
		return err
	}
	k.State = StateClosed
	if err := event(ctx, tx, k, by, "closed", nil, nil, nil, map[string]any{"rule": k.CloseRule}); err != nil {
		return err
	}
	if err := record(ctx, tx, by, k, "kitty", k.ID, "closed", nil); err != nil {
		return err
	}
	if err := groups.LogKittyActivityInTx(ctx, tx, k.GroupID, by, groups.KittyActivityClosed, k.ID, k.Name, k.CloseRule); err != nil {
		return err
	}
	ms, err := memberIDs(ctx, tx, k)
	if err != nil {
		return err
	}
	return notify(ctx, tx, k, by, NoticeClosed, ms)
}

// holderParty is the holder's side of a settlement (a refund's payer, a
// top-up's payee): the holder when it was created, even if the kitty has
// had another holder since.
func (st settlementRow) holderParty() uuid.UUID {
	if st.Kind == "top_up" {
		return st.Payee
	}
	return st.Payer
}

// resolveDeleted resolves every open settlement whose payee (the person who
// would confirm it) deleted their account (ADR-056): a payment reported
// before the deletion is confirmed as reported; anything else is waived, as
// that person would have waived it. Recorded by the system: history,
// audit (by: whoever's action ran the check, nil for the system), and a
// notice to the other party. A deleted payer changes nothing: the payee
// (still here) confirms what they received or waives it.
func (s *Service) resolveDeleted(ctx context.Context, tx pgx.Tx, k *kittyRow, by *uuid.UUID) error {
	rows, err := tx.Query(ctx, `select id, kind, payer_user_id, payee_user_id, member_user_id, amount_minor, status, version from kitty_settlements
		where kitty_id = $1 and status in ('proposed','user_reported_paid','disputed') order by created_at, id`, k.ID)
	if err != nil {
		return err
	}
	sts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (settlementRow, error) {
		var st settlementRow
		err := r.Scan(&st.ID, &st.Kind, &st.Payer, &st.Payee, &st.Member, &st.Amount, &st.Status, &st.Version)
		return st, err
	})
	if err != nil {
		return err
	}
	for _, st := range sts {
		deleted, err := accountDeleted(ctx, tx, k.GroupID, st.Payee)
		if err != nil {
			return err
		}
		if !deleted {
			continue
		}
		sid, member := st.ID, st.Member
		ref := entryRef{settlement: &sid}
		outcome := "waived"
		if st.Status == "user_reported_paid" {
			outcome = "confirmed"
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'confirmed', confirmed_by = null, confirmed_at = now(),
				resolution = 'counterparty_deleted', version = version + 1 where id = $1`, sid); err != nil {
				return err
			}
			if err := entry(ctx, tx, k, member, st.Kind, settleDelta(st), 0, ref, nil); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'waived', waived_by = null, waived_at = now(),
				resolution = 'counterparty_deleted', version = version + 1 where id = $1`, sid); err != nil {
				return err
			}
			if err := waiverEntries(ctx, tx, k, st, nil); err != nil {
				return err
			}
		}
		params := map[string]any{"kind": st.Kind, "outcome": outcome, "reason": "counterparty_deleted"}
		if err := event(ctx, tx, k, nil, "settlement_resolved", &member, &sid, &st.Amount, params); err != nil {
			return err
		}
		if err := record(ctx, tx, by, k, "kitty_settlement", sid, "resolved_counterparty_deleted", params); err != nil {
			return err
		}
		if err := notify(ctx, tx, k, nil, NoticeSettleResolved, []uuid.UUID{st.Payer}); err != nil {
			return err
		}
	}
	return nil
}

// settleDelta is what a confirmed settlement does to the member's position
// and the cash: a refund paid out lowers both, a top-up received raises them.
func settleDelta(st settlementRow) int64 {
	if st.Kind == "top_up" {
		return st.Amount
	}
	return -st.Amount
}

// waiverEntries moves a waived settlement between the member and the
// holder's side: positions move, cash does not.
func waiverEntries(ctx context.Context, tx pgx.Tx, k *kittyRow, st settlementRow, by *uuid.UUID) error {
	sid := st.ID
	ref := entryRef{settlement: &sid}
	d := settleDelta(st)
	if err := entry(ctx, tx, k, st.Member, "waiver", d, 0, ref, by); err != nil {
		return err
	}
	return entry(ctx, tx, k, st.holderParty(), "waiver", -d, 0, ref, by)
}

// ResolveForDeletedAccount runs during account deletion (privacy, after the
// group memberships ended): every closing kitty with a settlement the
// deleted person would have had to confirm is resolved and, when nothing
// else is open, closed; a treat waiting for answers in a kitty the deleted
// person held goes back to rule selection (ADR-056).
func (s *Service) ResolveForDeletedAccount(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	rows, err := tx.Query(ctx, `select distinct k.id from kitties k join kitty_settlements st on st.kitty_id = k.id
		where k.state = 'closing' and st.payee_user_id = $1 and st.status in ('proposed','user_reported_paid','disputed') order by k.id`, uid)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		k, err := loadKitty(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		if err := s.finish(ctx, tx, nil, k); err != nil {
			return err
		}
	}
	// A treat still waiting for answers would spend cash that went with the
	// deleted holder: its plan goes back to rule selection at once (not only
	// when an admin replaces the holder), so nobody can record a treat that
	// nobody holds the money for, and the admins are asked to choose a rule.
	rows, err = tx.Query(ctx, `select id from kitties where state = 'closing' and holder_user_id = $1 and close_rule = 'donate'
		and close_plan is not null and treat_expense_id is null order by id`, uid)
	if err != nil {
		return err
	}
	if ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
		return err
	}
	for _, id := range ids {
		k, err := loadKitty(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if !k.treatPending() {
			continue
		}
		round := k.CloseRound
		if err := s.backToRuleSelection(ctx, tx, nil, k, "holder_deleted"); err != nil {
			return err
		}
		if err := event(ctx, tx, k, nil, "treat_cancelled", nil, nil, nil, map[string]any{"round": round, "reason": "holder_deleted"}); err != nil {
			return err
		}
		admins, err := holderAndAdmins(ctx, tx, k)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, k, nil, NoticeRuleNeeded, admins); err != nil {
			return err
		}
	}
	return nil
}

// treatAnswers counts, for the current close round, the active kitty
// members who have not approved yet, and whether me answered.
func treatAnswers(ctx context.Context, tx pgx.Tx, k *kittyRow, me uuid.UUID) (missing int, answered bool, err error) {
	err = tx.QueryRow(ctx, `select
		(select count(*) from kitty_members m join group_members gm on gm.group_id = m.group_id and gm.user_id = m.user_id and gm.status = 'active'
			where m.kitty_id = $1 and not exists (select 1 from kitty_close_approvals x where x.kitty_id = m.kitty_id and x.user_id = m.user_id
			and x.close_round = $2 and x.decision = 'approved')),
		exists (select 1 from kitty_close_approvals where kitty_id = $1 and close_round = $2 and user_id = $3)`, k.ID, k.CloseRound, me).
		Scan(&missing, &answered)
	return missing, answered, err
}

// ApproveTreat records the caller's approval of a donate/treat close; when
// every member has approved, the treat is recorded as a kitty-paid group
// expense (split per the frozen plan; in the group currency at the
// disclosed rate when the kitty is in another currency) and the remaining
// settlements start.
func (s *Service) ApproveTreat(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Member {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if !k.treatPending() {
			return errState(k.State)
		}
		tag, err := tx.Exec(ctx, `insert into kitty_close_approvals (kitty_id, group_id, user_id, close_round, decision) values ($1,$2,$3,$4,'approved')
			on conflict do nothing`, k.ID, k.GroupID, me, k.CloseRound)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if err := event(ctx, tx, k, &me, "treat_approved", &me, nil, nil, map[string]any{"round": k.CloseRound}); err != nil {
				return err
			}
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		missing, _, err := treatAnswers(ctx, tx, k, me)
		if err != nil {
			return err
		}
		if missing > 0 {
			return nil
		}
		return s.recordTreat(ctx, tx, me, k, a)
	})
}

// recordTreat records the approved treat and starts the settlements.
func (s *Service) recordTreat(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
	var sp storedPlan
	if err := json.Unmarshal(k.ClosePlan, &sp); err != nil {
		return err
	}
	var ids []uuid.UUID
	var weights []int64
	shares := map[uuid.UUID]int64{}
	for _, l := range sp.Plan.Lines {
		if l.TreatShare > 0 {
			ids = append(ids, l.UserID)
			weights = append(weights, l.TreatShare)
			shares[l.UserID] = l.TreatShare
		}
	}
	gcur := a.Group.Currency
	in := groups.GroupExpenseInput{Description: *k.TreatDescription, SplitMethod: "exact", PayerKittyID: &k.ID}
	groupShares := weights
	if k.Currency == gcur {
		in.Amount = money(sp.Plan.Treat, gcur).Amount
	} else {
		if k.TreatFXRate == nil {
			return apperr.Internal(errors.New("treat rate missing"))
		}
		rate, err := mon.ParseRate(*k.TreatFXRate)
		if err != nil {
			return apperr.Internal(err)
		}
		total, err := convertSigned(sp.Plan.Treat, k.Currency, gcur, rate)
		if err != nil {
			return err
		}
		if groupShares, err = dk.ByWeights(total, weights); err != nil {
			return apperr.Internal(err)
		}
		in.OriginalAmount, in.OriginalCurrency = money(sp.Plan.Treat, k.Currency).Amount, k.Currency
		in.FXRate, in.FXRateSource = *k.TreatFXRate, "manual"
	}
	for i, id := range ids {
		in.Participants = append(in.Participants, groups.ExpenseParticipantInput{UserID: id, Value: money(groupShares[i], gcur).Amount})
	}
	eid, err := s.Groups.CreateExpenseInTx(withTreat(ctx, k.ID, shares), tx, me, k.GroupID, in)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update kitties set treat_expense_id = $2 where id = $1`, k.ID, eid); err != nil {
		return err
	}
	k.TreatExpenseID = &eid
	if err := event(ctx, tx, k, &me, "treat_recorded", nil, &eid, &sp.Plan.Treat, nil); err != nil {
		return err
	}
	if err := createSettlements(ctx, tx, k, sp.Plan); err != nil {
		return err
	}
	return s.finish(ctx, tx, &me, k)
}

// DeclineTreat is a member saying no to a donate/treat close: the plan goes
// back to rule selection (the kitty stays closing, so nothing new is spent)
// and the holder and admins are asked to choose another rule.
func (s *Service) DeclineTreat(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Member {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if !k.treatPending() {
			return errState(k.State)
		}
		if _, answered, err := treatAnswers(ctx, tx, k, me); err != nil {
			return err
		} else if answered {
			return apperr.ConflictCode("kitty_treat_answered", "You already answered this treat.", nil)
		}
		if _, err := tx.Exec(ctx, `insert into kitty_close_approvals (kitty_id, group_id, user_id, close_round, decision) values ($1,$2,$3,$4,'declined')`,
			k.ID, k.GroupID, me, k.CloseRound); err != nil {
			return err
		}
		if err := s.backToRuleSelection(ctx, tx, &me, k, "treat_declined"); err != nil {
			return err
		}
		params := map[string]any{"round": k.CloseRound}
		if err := event(ctx, tx, k, &me, "treat_declined", &me, nil, nil, params); err != nil {
			return err
		}
		if err := record(ctx, tx, &me, k, "kitty", k.ID, "treat_declined", params); err != nil {
			return err
		}
		ms, err := memberIDs(ctx, tx, k)
		if err != nil {
			return err
		}
		managers, err := holderAndAdmins(ctx, tx, k)
		if err != nil {
			return err
		}
		isManager := map[uuid.UUID]bool{}
		for _, id := range managers {
			isManager[id] = true
		}
		var others []uuid.UUID
		for _, id := range ms {
			if !isManager[id] {
				others = append(others, id)
			}
		}
		if err := notify(ctx, tx, k, &me, NoticeTreatDeclined, others); err != nil {
			return err
		}
		return notify(ctx, tx, k, &me, NoticeRuleNeeded, managers)
	})
}

// backToRuleSelection clears a closing kitty's frozen plan (no settlement
// exists yet): the holder or an admin chooses the rule again.
func (s *Service) backToRuleSelection(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k *kittyRow, reason string) error {
	if _, err := tx.Exec(ctx, `update kitties set close_plan = null, treat_description = null, treat_fx_rate = null, treat_fx_rate_at = null,
		rollover_target_kitty_id = null, version = version + 1 where id = $1`, k.ID); err != nil {
		return err
	}
	k.ClosePlan, k.TreatDescription, k.TreatFXRate, k.TreatFXRateAt, k.RolloverTarget = nil, nil, nil, nil, nil
	return record(ctx, tx, by, k, "kitty", k.ID, "close_plan_cleared", map[string]any{"reason": reason})
}

type settlementRow struct {
	ID                   uuid.UUID
	Kind                 string
	Payer, Payee, Member uuid.UUID
	Amount               int64
	Status               string
	Version              int32
}

func loadSettlement(ctx context.Context, tx pgx.Tx, k *kittyRow, sid uuid.UUID) (settlementRow, error) {
	var st settlementRow
	err := tx.QueryRow(ctx, `select id, kind, payer_user_id, payee_user_id, member_user_id, amount_minor, status, version from kitty_settlements
		where id = $1 and kitty_id = $2 for update`, sid, k.ID).Scan(&st.ID, &st.Kind, &st.Payer, &st.Payee, &st.Member, &st.Amount, &st.Status, &st.Version)
	if database.IsNoRows(err) {
		return st, apperr.NotFound("settlement")
	}
	return st, err
}

// ActOnSettlement reports, confirms, disputes, waives or moves a close-plan
// settlement.
func (s *Service) ActOnSettlement(ctx context.Context, id, sid uuid.UUID, action string, in KittySettlementAction) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		st, err := loadSettlement(ctx, tx, k, sid)
		if err != nil {
			return err
		}
		if st.Version != in.Version {
			return apperr.VersionConflict()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		bad := func() error {
			return apperr.ConflictCode("kitty_settlement_state", "This settlement can't do that now.", map[string]string{"status": st.Status})
		}
		member := st.Member
		ref := entryRef{settlement: &sid}
		switch action {
		case "report":
			if me != st.Payer {
				return apperr.Forbidden()
			}
			if st.Status != "proposed" && st.Status != "disputed" {
				return bad()
			}
			method, err := oneOf("body.method", in.Method, "other", "cash", "bank_transfer", "upi", "other")
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'user_reported_paid', method = $2, reported_at = now(), version = version + 1
				where id = $1`, sid, method); err != nil {
				return err
			}
			if in.AccountID != nil {
				if err := s.linkTx(ctx, tx, me, k, *in.AccountID, dl.Outflow, st.Amount, k.Currency, s.today(a.Group.Timezone), nil, &sid, "payer",
					"body.account_id"); err != nil {
					return err
				}
			}
		case "confirm":
			if me != st.Payee {
				return apperr.Forbidden()
			}
			if st.Status != "proposed" && st.Status != "user_reported_paid" && st.Status != "disputed" {
				return bad()
			}
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'confirmed', confirmed_by = $2, confirmed_at = now(), version = version + 1
				where id = $1`, sid, me); err != nil {
				return err
			}
			if err := entry(ctx, tx, k, member, st.Kind, settleDelta(st), 0, ref, &me); err != nil {
				return err
			}
			if in.AccountID != nil {
				if err := s.linkTx(ctx, tx, me, k, *in.AccountID, dl.Inflow, st.Amount, k.Currency, s.today(a.Group.Timezone), nil, &sid, "payee",
					"body.account_id"); err != nil {
					return err
				}
			}
		case "dispute":
			if me != st.Payee {
				return apperr.Forbidden()
			}
			if st.Status != "user_reported_paid" {
				return bad()
			}
			var r *string
			if strings.TrimSpace(in.Reason) != "" {
				c, err := cleanName("body.reason", in.Reason, 500)
				if err != nil {
					return err
				}
				r = &c
			}
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'disputed', dispute_reason = $2, version = version + 1 where id = $1`, sid, r); err != nil {
				return err
			}
		case "waive":
			if me != st.Payee {
				return apperr.Forbidden()
			}
			if st.Status != "proposed" && st.Status != "user_reported_paid" && st.Status != "disputed" {
				return bad()
			}
			if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'waived', waived_by = $2, waived_at = now(), version = version + 1 where id = $1`,
				sid, me); err != nil {
				return err
			}
			// What the member was owed (refund) or owed (top-up) becomes the
			// holder side's: positions move, cash does not.
			if err := waiverEntries(ctx, tx, k, st, &me); err != nil {
				return err
			}
		case "move":
			if me != member {
				return apperr.Forbidden()
			}
			if st.Status != "proposed" && st.Status != "disputed" {
				return bad()
			}
			if err := s.moveSettlement(ctx, tx, me, k, a, st, in.FXRate); err != nil {
				return err
			}
		default:
			return apperr.BadRequest("Unknown action.")
		}
		if err := event(ctx, tx, k, &me, "settlement_"+action, &member, &sid, &st.Amount, map[string]any{"kind": st.Kind}); err != nil {
			return err
		}
		if err := record(ctx, tx, &me, k, "kitty_settlement", sid, action, map[string]any{"amount_minor": st.Amount}); err != nil {
			return err
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		return s.finish(ctx, tx, &me, k)
	})
}

// moveSettlement puts an open settlement into group balances instead of
// paying it: a debt between the member and the holder side.
func (s *Service) moveSettlement(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, st settlementRow, rate string) error {
	signed := st.Amount // the holder owes the member
	if st.Kind == "top_up" {
		signed = -st.Amount
	}
	if _, err := tx.Exec(ctx, `update kitty_settlements set status = 'moved_to_group', version = version + 1 where id = $1`, st.ID); err != nil {
		return err
	}
	sid := st.ID
	return s.move(ctx, tx, me, k, a, st.Member, st.holderParty(), signed, &sid, rate)
}

// move puts a member's kitty amount into group balances: a debt between the
// member and the holder (signed > 0: the holder owes the member). A kitty in
// another currency converts at the rate the member confirms; the move keeps
// the kitty amount and the rate, and the history discloses them.
func (s *Service) move(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, member, holder uuid.UUID, signed int64, settlement *uuid.UUID,
	rawRate string) error {
	if member == holder {
		return apperr.Rule("kitty_holder_position", "The holder keeps the kitty's cash; only members can move their position.", nil)
	}
	deleted, err := accountDeleted(ctx, tx, k.GroupID, holder)
	if err != nil {
		return err
	}
	if deleted {
		return apperr.Rule("kitty_counterparty_deleted",
			"The holder deleted their account, so this can't become a group balance; confirm what you received or waive it.", nil)
	}
	gcur := a.Group.Currency
	groupAmount := signed
	var orig *int64
	var origCur, rateText *string
	var rateAt *time.Time
	params := map[string]any{}
	if k.Currency != gcur {
		rate, err := parseFXRate(rawRate, k.Currency, gcur)
		if err != nil {
			return err
		}
		if groupAmount, err = convertSigned(signed, k.Currency, gcur, rate); err != nil {
			return err
		}
		r, now, cur, o := mon.FormatRate(rate), s.now(), k.Currency, signed
		orig, origCur, rateText, rateAt = &o, &cur, &r, &now
		params["fx_rate"], params["fx_rate_source"], params["group_amount_minor"], params["group_currency"] = r, "manual", groupAmount, gcur
	} else if strings.TrimSpace(rawRate) != "" {
		return apperr.FieldError("body.fx_rate", "This kitty is in the group currency; no rate is needed.")
	}
	mid := uuid.New()
	if _, err := tx.Exec(ctx, `insert into kitty_position_moves (id, kitty_id, group_id, user_id, holder_user_id, amount_minor, currency, settlement_id, created_by,
		original_amount_minor, original_currency, fx_rate, fx_rate_source, fx_rate_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::numeric,case when $12::text is null then null else 'manual' end,$13)`,
		mid, k.ID, k.GroupID, member, holder, groupAmount, gcur, settlement, me, orig, origCur, rateText, rateAt); err != nil {
		return err
	}
	ref := entryRef{move: &mid, settlement: settlement}
	if err := entry(ctx, tx, k, member, "moved_to_group", -signed, 0, ref, &me); err != nil {
		return err
	}
	if err := entry(ctx, tx, k, holder, "moved_to_group", signed, 0, ref, &me); err != nil {
		return err
	}
	if err := event(ctx, tx, k, &me, "position_moved", &member, &mid, &signed, params); err != nil {
		return err
	}
	return groups.LogKittyActivityInTx(ctx, tx, k.GroupID, &me, groups.KittyActivityMoved, k.ID, k.Name, "")
}

// MovePosition moves the caller's kitty position into group balances
// (members). While the kitty is open (or its close plan waits for a rule)
// the whole net position moves; once settlements exist, the caller's open
// settlements move, so the kitty can close (spec §1.6 F6).
func (s *Service) MovePosition(ctx context.Context, id uuid.UUID, in KittyMoveInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Member {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		switch {
		case k.open() || k.awaitingRule():
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			net := l.net(me)
			if net == 0 {
				return apperr.Rule("kitty_position_zero", "You have nothing to move.", nil)
			}
			if err := s.move(ctx, tx, me, k, a, me, k.Holder, net, nil, in.FXRate); err != nil {
				return err
			}
			if err := record(ctx, tx, &me, k, "kitty", k.ID, "position_moved", map[string]any{"amount_minor": net}); err != nil {
				return err
			}
			return bump(ctx, tx, k.ID)
		case k.treatPending():
			return apperr.Rule("kitty_treat_pending", "Every member answers the treat first; you can move what you owe or are owed after that.", nil)
		case k.State == StateClosing:
			sts, err := mySettlements(ctx, tx, k, me)
			if err != nil {
				return err
			}
			if len(sts) == 0 {
				return apperr.Rule("kitty_position_zero", "You have nothing to move.", nil)
			}
			for _, st := range sts {
				if st.Status != "proposed" && st.Status != "disputed" {
					return apperr.ConflictCode("kitty_settlement_state", "This settlement can't do that now.", map[string]string{"status": st.Status})
				}
				if err := s.moveSettlement(ctx, tx, me, k, a, st, in.FXRate); err != nil {
					return err
				}
				sid := st.ID
				if err := event(ctx, tx, k, &me, "settlement_move", &me, &sid, &st.Amount, map[string]any{"kind": st.Kind}); err != nil {
					return err
				}
				if err := record(ctx, tx, &me, k, "kitty_settlement", sid, "move", map[string]any{"amount_minor": st.Amount}); err != nil {
					return err
				}
			}
			if err := bump(ctx, tx, k.ID); err != nil {
				return err
			}
			return s.finish(ctx, tx, &me, k)
		}
		return errState(k.State)
	})
}

// mySettlements lists the caller's open settlements (they are the member).
func mySettlements(ctx context.Context, tx pgx.Tx, k *kittyRow, me uuid.UUID) ([]settlementRow, error) {
	rows, err := tx.Query(ctx, `select id, kind, payer_user_id, payee_user_id, member_user_id, amount_minor, status, version from kitty_settlements
		where kitty_id = $1 and member_user_id = $2 and status in ('proposed','user_reported_paid','disputed') order by created_at, id for update`, k.ID, me)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (settlementRow, error) {
		var st settlementRow
		err := r.Scan(&st.ID, &st.Kind, &st.Payer, &st.Payee, &st.Member, &st.Amount, &st.Status, &st.Version)
		return st, err
	})
}

// readClose adds the frozen plan, settlements and treat answers.
func (s *Service) readClose(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	if len(k.ClosePlan) > 0 {
		var sp storedPlan
		if err := json.Unmarshal(k.ClosePlan, &sp); err != nil {
			return err
		}
		d.ClosePlan = planDTO(sp.Plan, k.Currency, me, a, ns, true, sp.At)
		if k.TreatFXRate != nil && k.TreatFXRateAt != nil && sp.Plan.Treat > 0 {
			if rate, err := mon.ParseRate(*k.TreatFXRate); err == nil {
				if g, err := convertSigned(sp.Plan.Treat, k.Currency, a.Group.Currency, rate); err == nil {
					d.TreatFX = &KittyTreatFXDTO{Rate: mon.FormatRate(rate), Source: "manual", GroupAmount: money(g, a.Group.Currency), At: *k.TreatFXRateAt}
				}
			}
		}
	}
	rows, err := tx.Query(ctx, `select id, kind, payer_user_id, payee_user_id, member_user_id, amount_minor, method, status, dispute_reason, confirmed_at,
		resolution, version from kitty_settlements where kitty_id = $1 order by created_at, id`, k.ID)
	if err != nil {
		return err
	}
	type row struct {
		x                    KittySettlementDTO
		payer, payee, member uuid.UUID
	}
	var list []row
	for rows.Next() {
		var r row
		var amt int64
		if err := rows.Scan(&r.x.ID, &r.x.Kind, &r.payer, &r.payee, &r.member, &amt, &r.x.Method, &r.x.Status, &r.x.DisputeReason, &r.x.ConfirmedAt,
			&r.x.Resolution, &r.x.Version); err != nil {
			rows.Close()
			return err
		}
		r.x.Payer, r.x.Payee, r.x.Amount = person(ns, r.payer), person(ns, r.payee), money(amt, k.Currency)
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	live := a.Group.Active
	for _, r := range list {
		x := r.x
		x.CanReport = live && me == r.payer && (x.Status == "proposed" || x.Status == "disputed")
		x.CanConfirm = live && me == r.payee && (x.Status == "proposed" || x.Status == "user_reported_paid" || x.Status == "disputed")
		x.CanWaive = x.CanConfirm
		x.CanMove = live && me == r.member && (x.Status == "proposed" || x.Status == "disputed") && !ns[holderSide(x.Kind, r.payer, r.payee)].Deleted
		x.MoveNeedsRate = x.CanMove && k.Currency != a.Group.Currency
		d.Settlements = append(d.Settlements, x)
	}
	rows, err = tx.Query(ctx, `select user_id, decision from kitty_close_approvals where kitty_id = $1 and close_round = $2 order by approved_at`, k.ID, k.CloseRound)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var decision string
		if err := rows.Scan(&id, &decision); err != nil {
			rows.Close()
			return err
		}
		if decision == "approved" {
			d.TreatApprovals = append(d.TreatApprovals, person(ns, id))
		}
	}
	rows.Close()
	return rows.Err()
}

func holderSide(kind string, payer, payee uuid.UUID) uuid.UUID {
	if kind == "top_up" {
		return payee
	}
	return payer
}
