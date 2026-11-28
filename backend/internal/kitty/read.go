package kitty

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// KittyPersonRef is a person in a kitty.
type KittyPersonRef struct {
	UserID  uuid.UUID `json:"user_id"`
	Name    string    `json:"name" doc:"Display name, or \"Deleted member\""`
	Deleted bool      `json:"deleted,omitempty"`
}

// KittyDTO is a kitty card: what every member may see.
type KittyDTO struct {
	ID                   uuid.UUID       `json:"id"`
	GroupID              uuid.UUID       `json:"group_id"`
	GroupName            string          `json:"group_name"`
	GroupCurrency        string          `json:"group_currency" doc:"The group's currency (group balances, kitty expenses and moves are recorded in it)"`
	Name                 string          `json:"name"`
	Currency             string          `json:"currency"`
	State                string          `json:"state" enum:"draft,collecting,active,closing,closed,cancelled"`
	Holder               KittyPersonRef  `json:"holder"`
	HolderAccepted       bool            `json:"holder_accepted" doc:"Nobody holds money without accepting; until then collecting cannot start"`
	HolderDeclined       bool            `json:"holder_declined"`
	StartRequested       bool            `json:"start_requested" doc:"Collecting starts as soon as the holder accepts"`
	CreatedBy            *uuid.UUID      `json:"created_by,omitempty"`
	PledgeMethod         string          `json:"pledge_method" enum:"equal,custom,shares"`
	CloseRule            string          `json:"close_rule" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate"`
	UnexplainedTreatment string          `json:"unexplained_treatment" enum:"holder_absorbs,split_equally"`
	TopUpBasis           string          `json:"top_up_basis" enum:"pledge_method,spend_so_far"`
	Repeat               string          `json:"repeat" enum:"none,monthly"`
	RepeatLeftover       string          `json:"repeat_leftover" enum:"carry_over,return"`
	AlertLevel           *apitypes.Money `json:"alert_level,omitempty"`
	LowBalance           bool            `json:"low_balance" doc:"Cash on hand is below the alert level"`
	CashOnHand           apitypes.Money  `json:"cash_on_hand" doc:"What the holder should have: confirmed contributions − kitty expenses + advances − refunds + top-ups ± discrepancies ± carry-over"`
	Pledged              apitypes.Money  `json:"pledged" doc:"Total pledges (initial and top-ups)"`
	Confirmed            apitypes.Money  `json:"confirmed" doc:"Total confirmed contributions"`
	PaidCount            int             `json:"paid_count" doc:"Members whose confirmed contributions cover their pledges (\"3 of 6 have paid\")"`
	PledgedCount         int             `json:"pledged_count" doc:"Members with a pledge"`
	MemberCount          int             `json:"member_count"`
	MyRole               string          `json:"my_role" enum:"holder,member,viewer" doc:"viewer: a group member not in this kitty"`
	MyPledge             apitypes.Money  `json:"my_pledge"`
	MyConfirmed          apitypes.Money  `json:"my_confirmed"`
	MyPending            apitypes.Money  `json:"my_pending" doc:"Your reported contributions waiting for the holder"`
	MyPosition           apitypes.Money  `json:"my_position" doc:"What you put in − your share of kitty expenses ± adjustments: positive, the kitty owes you"`
	MyAdvances           apitypes.Money  `json:"my_advances"`
	MyNet                apitypes.Money  `json:"my_net" doc:"my_position + my_advances"`
	ToConfirm            int             `json:"to_confirm" doc:"Contributions waiting for the holder (the holder only; 0 for others)"`
	PeriodNumber         int32           `json:"period_number"`
	PeriodStart          *string         `json:"period_start,omitempty"`
	PeriodEnd            *string         `json:"period_end,omitempty"`
	SeriesID             uuid.UUID       `json:"series_id"`
	Version              int32           `json:"version"`
	CreatedAt            time.Time       `json:"created_at"`
}

// KittyCashBreakdown is cash on hand worked out from the records.
type KittyCashBreakdown struct {
	Contributions apitypes.Money `json:"contributions" doc:"Confirmed contributions"`
	Expenses      apitypes.Money `json:"expenses" doc:"Kitty expenses (subtracted)"`
	Advances      apitypes.Money `json:"advances" doc:"Parts of expenses the holder paid from their own pocket (added back)"`
	Refunds       apitypes.Money `json:"refunds" doc:"Confirmed close refunds paid out (subtracted)"`
	TopUps        apitypes.Money `json:"top_ups" doc:"Confirmed close top-ups received"`
	Discrepancies apitypes.Money `json:"discrepancies" doc:"Recorded unexplained differences (±)"`
	Carry         apitypes.Money `json:"carry" doc:"Carried in from (or out to) another period or kitty"`
	Total         apitypes.Money `json:"total" doc:"Always equals cash_on_hand"`
}

// KittyMemberDTO is one member's line. Pledged, contributed and paid are
// shown to the holder, group admins and the member themselves only.
type KittyMemberDTO struct {
	Person       KittyPersonRef  `json:"person"`
	MemberStatus string          `json:"member_status" enum:"active,left,removed"`
	Holder       bool            `json:"holder"`
	InKitty      bool            `json:"in_kitty" doc:"false for someone with records who is no longer listed"`
	Pledged      *apitypes.Money `json:"pledged,omitempty"`
	Contributed  *apitypes.Money `json:"contributed,omitempty"`
	Pending      *apitypes.Money `json:"pending,omitempty"`
	Paid         *bool           `json:"paid,omitempty"`
	Shares       apitypes.Money  `json:"shares" doc:"Share of kitty expenses"`
	Adjustments  *apitypes.Money `json:"adjustments,omitempty" doc:"Discrepancies, refunds, top-ups, waivers, moves and carry-over"`
	Position     apitypes.Money  `json:"position"`
	Advances     apitypes.Money  `json:"advances"`
	Net          apitypes.Money  `json:"net"`
	PledgeShares *int32          `json:"pledge_shares,omitempty"`
}

// KittyContributionDTO is a contribution.
type KittyContributionDTO struct {
	ID              uuid.UUID       `json:"id"`
	Contributor     KittyPersonRef  `json:"contributor"`
	RecordedBy      *uuid.UUID      `json:"recorded_by,omitempty"`
	Amount          apitypes.Money  `json:"amount"`
	OriginalAmount  *apitypes.Money `json:"original_amount,omitempty"`
	FXRate          *string         `json:"fx_rate,omitempty" doc:"Kitty-currency units per original unit, as entered (disclosed)"`
	FXRateSource    *string         `json:"fx_rate_source,omitempty" enum:"manual"`
	Method          string          `json:"method" enum:"cash,upi,bank_transfer,other"`
	PaidOn          string          `json:"paid_on"`
	Status          string          `json:"status" enum:"reported,confirmed,disputed,voided"`
	DisputeNote     *string         `json:"dispute_note,omitempty"`
	VoidReason      *string         `json:"void_reason,omitempty"`
	ConfirmedBy     *uuid.UUID      `json:"confirmed_by,omitempty"`
	ConfirmedAt     *time.Time      `json:"confirmed_at,omitempty"`
	VoidedBy        *uuid.UUID      `json:"voided_by,omitempty"`
	VoidedAt        *time.Time      `json:"voided_at,omitempty"`
	MyTransactionID *uuid.UUID      `json:"my_transaction_id,omitempty" doc:"Your own linked kitty_transfer (never shown to others)"`
	Version         int32           `json:"version"`
	CreatedAt       time.Time       `json:"created_at"`
}

// KittyExpenseDTO is a kitty-paid group expense.
type KittyExpenseDTO struct {
	ExpenseID   uuid.UUID      `json:"expense_id"`
	Description string         `json:"description"`
	CategoryKey *string        `json:"category_key,omitempty"`
	ExpenseDate string         `json:"expense_date"`
	Amount      apitypes.Money `json:"amount" doc:"In the kitty currency"`
	GroupAmount apitypes.Money `json:"group_amount" doc:"In the group currency"`
	Advance     apitypes.Money `json:"advance"`
	MyShare     apitypes.Money `json:"my_share"`
	Status      string         `json:"status" enum:"active,disputed,deleted"`
	Version     int32          `json:"version" doc:"The group expense version (edit it through the group expense endpoints)"`
}

// KittyEventDTO is a history entry.
type KittyEventDTO struct {
	ID        int64           `json:"id"`
	Kind      string          `json:"kind"`
	Actor     *KittyPersonRef `json:"actor,omitempty"`
	Subject   *KittyPersonRef `json:"subject,omitempty"`
	RelatedID *uuid.UUID      `json:"related_id,omitempty"`
	Amount    *apitypes.Money `json:"amount,omitempty"`
	Params    map[string]any  `json:"params"`
	CreatedAt time.Time       `json:"created_at"`
}

// KittyHolderPeriod is one holder and their dates.
type KittyHolderPeriod struct {
	Holder KittyPersonRef `json:"holder"`
	From   time.Time      `json:"from"`
	To     *time.Time     `json:"to,omitempty"`
}

// KittyHandoverDTO is a holder handover.
type KittyHandoverDTO struct {
	ID          uuid.UUID       `json:"id"`
	From        KittyPersonRef  `json:"from"`
	To          KittyPersonRef  `json:"to"`
	Status      string          `json:"status" enum:"pending,accepted,declined,cancelled"`
	Replacement bool            `json:"replacement" doc:"The holder deleted their account and a group admin asked: on accept nothing is received and the cash on hand is a discrepancy attributed to the deleted holder"`
	RequestedBy *KittyPersonRef `json:"requested_by,omitempty" doc:"The outgoing holder, or the group admin who asked for a replacement"`
	Expected    *apitypes.Money `json:"expected,omitempty" doc:"Cash on hand when the new holder accepted"`
	Received    *apitypes.Money `json:"received,omitempty"`
	Version     int32           `json:"version"`
	CreatedAt   time.Time       `json:"created_at"`
}

// KittyDiscrepancyDTO is a recorded difference, visible to every member.
type KittyDiscrepancyDTO struct {
	ID           uuid.UUID       `json:"id"`
	Source       string          `json:"source" enum:"cash_count,handover"`
	Amount       apitypes.Money  `json:"amount" doc:"Positive: more cash than expected"`
	Treatment    string          `json:"treatment" enum:"holder_absorbs,split_equally"`
	AttributedTo *KittyPersonRef `json:"attributed_to,omitempty"`
	RecordedBy   *KittyPersonRef `json:"recorded_by,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// KittyCashCountDTO is a cash count.
type KittyCashCountDTO struct {
	ID         uuid.UUID           `json:"id"`
	CountedBy  *KittyPersonRef     `json:"counted_by,omitempty"`
	Counted    apitypes.Money      `json:"counted"`
	Expected   apitypes.Money      `json:"expected"`
	Difference apitypes.Money      `json:"difference"`
	Outcome    string              `json:"outcome" enum:"matches,missed_expense,missed_contribution,unexplained"`
	Lines      []KittyCountLineDTO `json:"lines"`
	CreatedAt  time.Time           `json:"created_at"`
}

// KittyCountLineDTO is one counted denomination.
type KittyCountLineDTO struct {
	Kind     string         `json:"kind" enum:"note,coin"`
	Value    apitypes.Money `json:"value"`
	Quantity int64          `json:"quantity"`
	Subtotal apitypes.Money `json:"subtotal"`
}

// KittyTopUpDTO is a top-up request with each member's share.
type KittyTopUpDTO struct {
	ID          uuid.UUID         `json:"id"`
	Total       apitypes.Money    `json:"total"`
	Basis       string            `json:"basis" enum:"pledge_method,spend_so_far"`
	RequestedBy *KittyPersonRef   `json:"requested_by,omitempty"`
	Shares      []KittyTopUpShare `json:"shares" doc:"Every share for the holder and admins; your own share otherwise"`
	CreatedAt   time.Time         `json:"created_at"`
}

// KittyTopUpShare is one member's part of a top-up.
type KittyTopUpShare struct {
	Person KittyPersonRef `json:"person"`
	Amount apitypes.Money `json:"amount"`
}

// KittySettlementDTO is a close-plan refund or top-up.
type KittySettlementDTO struct {
	ID            uuid.UUID      `json:"id"`
	Kind          string         `json:"kind" enum:"refund,top_up" doc:"refund: holder → member; top_up: member → holder"`
	Payer         KittyPersonRef `json:"payer"`
	Payee         KittyPersonRef `json:"payee"`
	Amount        apitypes.Money `json:"amount"`
	Method        string         `json:"method" enum:"cash,bank_transfer,upi,other"`
	Status        string         `json:"status" enum:"proposed,user_reported_paid,confirmed,disputed,waived,moved_to_group,cancelled"`
	DisputeReason *string        `json:"dispute_reason,omitempty"`
	ConfirmedAt   *time.Time     `json:"confirmed_at,omitempty"`
	Resolution    *string        `json:"resolution,omitempty" enum:"counterparty_deleted" doc:"Resolved by Montra because the person who had to confirm deleted their account (ADR-056): a payment reported before the deletion was confirmed, anything else waived"`
	Version       int32          `json:"version"`
	CanReport     bool           `json:"can_report"`
	CanConfirm    bool           `json:"can_confirm"`
	CanWaive      bool           `json:"can_waive"`
	CanMove       bool           `json:"can_move" doc:"Move this amount into group balances instead of paying"`
	MoveNeedsRate bool           `json:"move_needs_rate" doc:"The kitty is in another currency than the group: moving needs a rate you confirm (fx_rate)"`
}

// KittyPermissions says what the caller may do now.
type KittyPermissions struct {
	CanEdit            bool `json:"can_edit"`
	CanStart           bool `json:"can_start"`
	CanAcceptHolding   bool `json:"can_accept_holding"`
	CanStartSpending   bool `json:"can_start_spending"`
	CanCancel          bool `json:"can_cancel"`
	CanContribute      bool `json:"can_contribute"`
	CanRecordForOthers bool `json:"can_record_for_others"`
	CanConfirm         bool `json:"can_confirm"`
	CanAddExpense      bool `json:"can_add_expense"`
	CanAdvance         bool `json:"can_advance" doc:"The holder may cover a shortfall from their own pocket"`
	CanRequestTopUp    bool `json:"can_request_top_up"`
	CanCount           bool `json:"can_count"`
	CanHandOver        bool `json:"can_hand_over"`
	CanReplaceHolder   bool `json:"can_replace_holder" doc:"Group admins, when the holder deleted their account: ask another member to take over (POST /kitties/{id}/handovers)"`
	CanCancelHandover  bool `json:"can_cancel_handover" doc:"The pending handover can be cancelled by you (its outgoing holder; for a replacement, a group admin)"`
	CanClose           bool `json:"can_close" doc:"Start closing (open), or choose the rule again when the close plan went back to rule selection"`
	CanChangeCloseRule bool `json:"can_change_close_rule" doc:"Holder or admins while a donate/treat waits for approvals: choose another rule (POST /kitties/{id}/close)"`
	CanMovePosition    bool `json:"can_move_position" doc:"Open: your whole position; closing: your open settlements"`
	MoveNeedsRate      bool `json:"move_needs_rate" doc:"The kitty is in another currency than the group: moving needs a rate you confirm (fx_rate)"`
	CanApproveTreat    bool `json:"can_approve_treat"`
	CanDeclineTreat    bool `json:"can_decline_treat" doc:"Any kitty member who has not answered: the plan goes back to rule selection"`
	CanSetAccount      bool `json:"can_set_account"`
	CanAddMember       bool `json:"can_add_member"`
}

// KittyDetailDTO is everything about one kitty the caller may see.
type KittyDetailDTO struct {
	KittyDTO
	Cash              KittyCashBreakdown     `json:"cash"`
	Members           []KittyMemberDTO       `json:"members"`
	NotYetPaid        []KittyPersonRef       `json:"not_yet_paid,omitempty" doc:"Holder and group admins only"`
	Contributions     []KittyContributionDTO `json:"contributions" doc:"Every contribution for the holder and admins; your own otherwise"`
	Expenses          []KittyExpenseDTO      `json:"expenses"`
	TopUps            []KittyTopUpDTO        `json:"top_ups"`
	CashCounts        []KittyCashCountDTO    `json:"cash_counts"`
	Discrepancies     []KittyDiscrepancyDTO  `json:"discrepancies"`
	Handovers         []KittyHandoverDTO     `json:"handovers"`
	PendingHandover   *KittyHandoverDTO      `json:"pending_handover,omitempty"`
	Holders           []KittyHolderPeriod    `json:"holders"`
	History           []KittyEventDTO        `json:"history"`
	ClosePlan         *KittyClosePlanDTO     `json:"close_plan,omitempty" doc:"Frozen when closing started; absent while a closing kitty waits for its rule (close_awaiting_rule)"`
	CloseAwaitingRule bool                   `json:"close_awaiting_rule" doc:"Closing, but the plan went back to rule selection (a donate/treat was declined, or a holder replacement changed the cash): the holder or an admin chooses the rule"`
	CloseRound        int32                  `json:"close_round" doc:"Which frozen plan is current (a new round each time the rule is chosen again while closing)"`
	TreatFX           *KittyTreatFXDTO       `json:"treat_fx,omitempty" doc:"donate in a kitty in another currency: the rate every member approves"`
	Settlements       []KittySettlementDTO   `json:"settlements"`
	TreatApprovals    []KittyPersonRef       `json:"treat_approvals" doc:"Approvals of the current close round"`
	TreatDescription  *string                `json:"treat_description,omitempty"`
	RolloverTarget    *uuid.UUID             `json:"rollover_target_kitty_id,omitempty"`
	PreviousKittyID   *uuid.UUID             `json:"previous_kitty_id,omitempty"`
	NextKittyID       *uuid.UUID             `json:"next_kitty_id,omitempty"`
	MyAccountID       *uuid.UUID             `json:"my_account_id,omitempty" doc:"The holder's chosen account for \"Held for others\" (the holder only)"`
	Permissions       KittyPermissions       `json:"permissions"`
}

// names maps everyone who ever was in the group to a display name.
func names(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (map[uuid.UUID]KittyPersonRef, map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx, `select m.user_id, coalesce(p.display_name, m.display_name_snapshot, 'Former member'), m.status,
		coalesce(m.display_name_snapshot = 'Deleted member', false) from group_members m left join profiles p on p.user_id = m.user_id where m.group_id = $1`, groupID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out, st := map[uuid.UUID]KittyPersonRef{}, map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var name, status string
		var deleted bool
		if err := rows.Scan(&id, &name, &status, &deleted); err != nil {
			return nil, nil, err
		}
		if deleted {
			name = deletedName
		}
		out[id], st[id] = KittyPersonRef{UserID: id, Name: name, Deleted: deleted}, status
	}
	return out, st, rows.Err()
}

func person(ns map[uuid.UUID]KittyPersonRef, id uuid.UUID) KittyPersonRef {
	if p, ok := ns[id]; ok {
		return p
	}
	return KittyPersonRef{UserID: id, Name: "Former member"}
}

func personP(ns map[uuid.UUID]KittyPersonRef, id *uuid.UUID) *KittyPersonRef {
	if id == nil {
		return nil
	}
	p := person(ns, *id)
	return &p
}

// card builds a kitty's card for the caller.
func (s *Service) card(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, l *ledger, ns map[uuid.UUID]KittyPersonRef) (KittyDTO, error) {
	cur := k.Currency
	d := KittyDTO{ID: k.ID, GroupID: k.GroupID, GroupName: a.Group.Name, GroupCurrency: a.Group.Currency, Name: k.Name, Currency: cur, State: k.State, Holder: person(ns, k.Holder),
		HolderAccepted: k.HolderAcceptedAt != nil, HolderDeclined: k.HolderDeclinedAt != nil && k.HolderAcceptedAt == nil, StartRequested: k.StartRequested,
		CreatedBy: k.CreatedBy, PledgeMethod: k.PledgeMethod, CloseRule: k.CloseRule, UnexplainedTreatment: k.UnexplainedTreatment,
		TopUpBasis: k.TopUpBasis, Repeat: k.Repeat, RepeatLeftover: k.RepeatLeftover, CashOnHand: money(l.cash, cur),
		PeriodNumber: k.PeriodNumber, PeriodStart: dateStrP(k.PeriodStart), PeriodEnd: dateStrP(k.PeriodEnd), SeriesID: k.SeriesID,
		Version: k.Version, CreatedAt: k.CreatedAt, MyRole: "viewer"}
	if k.AlertLevel != nil {
		al := money(*k.AlertLevel, cur)
		d.AlertLevel = &al
		d.LowBalance = k.open() && l.cash < *k.AlertLevel
	}
	var pledged, confirmed int64
	for id := range l.inKitty {
		d.MemberCount++
		pledged += l.pledged[id]
		if l.pledged[id] > 0 {
			d.PledgedCount++
			if l.members[id].Contributed >= l.pledged[id] {
				d.PaidCount++
			}
		}
	}
	for _, m := range l.members {
		confirmed += m.Contributed
	}
	d.Pledged, d.Confirmed = money(pledged, cur), money(confirmed, cur)
	if a.Member {
		d.MyRole = "member"
	}
	if a.Holder {
		d.MyRole = "holder"
		if err := tx.QueryRow(ctx, `select count(*) from kitty_contributions where kitty_id = $1 and status = 'reported'`, k.ID).Scan(&d.ToConfirm); err != nil {
			return d, err
		}
	}
	m := l.members[me]
	if m == nil {
		m = &dk.Member{UserID: me}
	}
	d.MyPledge, d.MyConfirmed, d.MyPending = money(l.pledged[me], cur), money(m.Contributed, cur), money(l.pending[me], cur)
	d.MyPosition, d.MyAdvances, d.MyNet = money(m.Position(), cur), money(m.Advances, cur), money(m.Net(), cur)
	return d, nil
}

// detail builds the full view.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*KittyDetailDTO, error) {
	k, a, err := s.access(ctx, tx, me, id, false)
	if err != nil {
		return nil, err
	}
	l, err := loadLedger(ctx, tx, k, nil)
	if err != nil {
		return nil, err
	}
	ns, statuses, err := names(ctx, tx, k.GroupID)
	if err != nil {
		return nil, err
	}
	c, err := s.card(ctx, tx, me, k, a, l, ns)
	if err != nil {
		return nil, err
	}
	cur := k.Currency
	d := &KittyDetailDTO{KittyDTO: c, Members: []KittyMemberDTO{}, Contributions: []KittyContributionDTO{}, Expenses: []KittyExpenseDTO{},
		TopUps: []KittyTopUpDTO{}, CashCounts: []KittyCashCountDTO{}, Discrepancies: []KittyDiscrepancyDTO{}, Handovers: []KittyHandoverDTO{},
		Holders: []KittyHolderPeriod{}, History: []KittyEventDTO{}, Settlements: []KittySettlementDTO{}, TreatApprovals: []KittyPersonRef{},
		TreatDescription: k.TreatDescription, RolloverTarget: k.RolloverTarget, PreviousKittyID: k.PreviousKittyID,
		CloseAwaitingRule: k.awaitingRule(), CloseRound: k.CloseRound}
	p := l.parts
	d.Cash = KittyCashBreakdown{Contributions: money(p.Contributions, cur), Expenses: money(p.Expenses, cur), Advances: money(p.Advances, cur),
		Refunds: money(p.Refunds, cur), TopUps: money(p.TopUps, cur), Discrepancies: money(p.Discrepancies, cur), Carry: money(p.Carry, cur),
		Total: money(p.Total(), cur)}
	// Members.
	shares := map[uuid.UUID]*int32{}
	rows, err := tx.Query(ctx, `select user_id, pledge_shares from kitty_members where kitty_id = $1`, k.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var uid uuid.UUID
		var sh *int32
		if err := rows.Scan(&uid, &sh); err != nil {
			rows.Close()
			return nil, err
		}
		shares[uid] = sh
	}
	rows.Close()
	ids := append([]uuid.UUID(nil), l.order...)
	sort.SliceStable(ids, func(i, j int) bool {
		if (ids[i] == k.Holder) != (ids[j] == k.Holder) {
			return ids[i] == k.Holder
		}
		return person(ns, ids[i]).Name < person(ns, ids[j]).Name
	})
	for _, uid := range ids {
		m := l.members[uid]
		st := statuses[uid]
		if st == "" {
			st = "removed"
		}
		row := KittyMemberDTO{Person: person(ns, uid), MemberStatus: st, Holder: uid == k.Holder, InKitty: l.inKitty[uid], Shares: money(m.Shares, cur),
			Position: money(m.Position(), cur), Advances: money(m.Advances, cur), Net: money(m.Net(), cur), PledgeShares: shares[uid]}
		if a.privileged() || uid == me {
			pl, co, pe, adj := money(l.pledged[uid], cur), money(m.Contributed, cur), money(l.pending[uid], cur), money(m.Adjustments, cur)
			paid := l.pledged[uid] > 0 && m.Contributed >= l.pledged[uid]
			row.Pledged, row.Contributed, row.Pending, row.Adjustments, row.Paid = &pl, &co, &pe, &adj, &paid
			if a.privileged() && l.inKitty[uid] && l.pledged[uid] > 0 && !paid {
				d.NotYetPaid = append(d.NotYetPaid, person(ns, uid))
			}
		}
		d.Members = append(d.Members, row)
	}
	if a.privileged() && d.NotYetPaid == nil {
		d.NotYetPaid = []KittyPersonRef{}
	}
	if err := s.readContributions(ctx, tx, me, k, a, ns, d); err != nil {
		return nil, err
	}
	if err := s.readExpenses(ctx, tx, me, k, d); err != nil {
		return nil, err
	}
	if err := s.readTopUps(ctx, tx, me, k, a, ns, d); err != nil {
		return nil, err
	}
	if err := s.readCounts(ctx, tx, k, ns, d); err != nil {
		return nil, err
	}
	if err := s.readHandovers(ctx, tx, k, ns, d); err != nil {
		return nil, err
	}
	if err := s.readHistory(ctx, tx, me, k, a, ns, d); err != nil {
		return nil, err
	}
	if err := s.readClose(ctx, tx, me, k, a, ns, d); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `select id from kitties where previous_kitty_id = $1 order by period_number limit 1`, k.ID).Scan(&d.NextKittyID); err != nil &&
		!database.IsNoRows(err) {
		return nil, err
	}
	if a.Holder {
		var acct uuid.UUID
		if err := tx.QueryRow(ctx, `select account_id from kitty_holder_accounts where kitty_id = $1 and user_id = $2`, k.ID, me).Scan(&acct); err == nil {
			d.MyAccountID = &acct
		} else if !database.IsNoRows(err) {
			return nil, err
		}
	}
	d.Permissions = s.permissions(k, a, l)
	if h := d.PendingHandover; h != nil {
		d.Permissions.CanCancelHandover = a.Group.Active && canCancelHandover(me, a, h.From.UserID, h.Replacement)
	}
	if d.Permissions.CanMovePosition && k.State == StateClosing && !k.awaitingRule() {
		// Once settlements exist, what moves is the caller's open settlements.
		d.Permissions.CanMovePosition = false
		for _, x := range d.Settlements {
			if x.CanMove {
				d.Permissions.CanMovePosition = true
			}
		}
		d.Permissions.MoveNeedsRate = d.Permissions.CanMovePosition && k.Currency != a.Group.Currency
	}
	if a.Group.Active && a.Member && k.treatPending() {
		missing, answered, err := treatAnswers(ctx, tx, k, me)
		if err != nil {
			return nil, err
		}
		// Everyone still here approved (the last one missing left or deleted
		// their account): any member may record the treat now.
		d.Permissions.CanApproveTreat = !answered || missing == 0
		d.Permissions.CanDeclineTreat = !answered
	}
	return d, nil
}

func (s *Service) permissions(k *kittyRow, a actor, l *ledger) KittyPermissions {
	active := a.Group.Active
	open := k.open() && active
	manager := a.Holder || a.Admin || a.Creator
	p := KittyPermissions{
		CanEdit:            active && !k.final() && k.State != StateClosing && manager,
		CanStart:           active && k.State == StateDraft && (a.Creator || a.Admin || a.Holder),
		CanAcceptHolding:   active && k.State == StateDraft && a.Holder && k.HolderAcceptedAt == nil,
		CanStartSpending:   active && k.State == StateCollecting && (a.Holder || a.Admin),
		CanContribute:      open && a.Member,
		CanRecordForOthers: open && a.Holder,
		CanConfirm:         open && a.Holder,
		CanAddExpense:      open && a.Member,
		CanAdvance:         open && a.Holder,
		CanRequestTopUp:    open && (a.Holder || a.Admin || a.Member),
		CanCount:           open && a.Holder,
		CanHandOver:        open && a.Holder,
		CanReplaceHolder:   active && (k.open() || k.State == StateClosing) && a.Admin && a.HolderDeleted,
		CanClose:           active && (k.open() || k.awaitingRule()) && (a.Holder || a.Admin),
		CanChangeCloseRule: active && k.treatPending() && (a.Holder || a.Admin),
		CanSetAccount:      a.Holder && !k.final(),
		CanAddMember:       active && (k.State == StateDraft || k.open()) && manager,
	}
	p.CanCancel = active && (k.State == StateDraft || k.open()) && (a.Creator || a.Holder || a.Admin) && l.parts.Contributions == 0 && l.parts.Expenses == 0
	p.CanMovePosition = active && (k.open() || k.State == StateClosing) && !k.treatPending() && a.Member && !a.Holder && !a.HolderDeleted && l.net(a.ID) != 0
	p.MoveNeedsRate = p.CanMovePosition && k.Currency != a.Group.Currency
	return p
}

// readContributions lists contributions: all for the holder and admins,
// the caller's own otherwise.
func (s *Service) readContributions(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select c.id, c.contributor_user_id, c.recorded_by, c.amount_minor, c.original_amount_minor, c.original_currency,
		c.fx_rate::text, c.fx_rate_source, c.method, c.paid_on, c.status, c.dispute_note, c.void_reason, c.confirmed_by, c.confirmed_at, c.voided_by,
		c.voided_at, c.version, c.created_at,
		(select l.transaction_id from kitty_transaction_links l where l.contribution_id = c.id and l.user_id = $3 limit 1)
		from kitty_contributions c where c.kitty_id = $1 and ($2 or c.contributor_user_id = $3)
		order by c.paid_on desc, c.created_at desc limit 500`, k.ID, a.privileged(), me)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c KittyContributionDTO
		var who uuid.UUID
		var amt int64
		var origAmt *int64
		var origCur *string
		var paid time.Time
		if err := rows.Scan(&c.ID, &who, &c.RecordedBy, &amt, &origAmt, &origCur, &c.FXRate, &c.FXRateSource, &c.Method, &paid, &c.Status,
			&c.DisputeNote, &c.VoidReason, &c.ConfirmedBy, &c.ConfirmedAt, &c.VoidedBy, &c.VoidedAt, &c.Version, &c.CreatedAt, &c.MyTransactionID); err != nil {
			return err
		}
		c.Contributor, c.Amount, c.PaidOn = person(ns, who), money(amt, k.Currency), dateStr(paid)
		if origAmt != nil && origCur != nil {
			om := money(*origAmt, *origCur)
			c.OriginalAmount = &om
		}
		c.FXRate = trimRate(c.FXRate)
		d.Contributions = append(d.Contributions, c)
	}
	return rows.Err()
}

// readExpenses lists the kitty-paid expenses.
func (s *Service) readExpenses(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select e.id, e.description, e.category_key, e.expense_date, ke.amount_minor, e.amount_minor, e.currency, ke.advance_minor,
		coalesce((select sh.share_minor from kitty_expense_shares sh where sh.expense_id = e.id and sh.user_id = $2), 0), e.status, e.version
		from kitty_expenses ke join group_expenses e on e.id = ke.expense_id and e.payer_kitty_id = ke.kitty_id
		where ke.kitty_id = $1 order by e.expense_date desc, e.created_at desc limit 500`, k.ID, me)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x KittyExpenseDTO
		var date time.Time
		var amt, gAmt, adv, mine int64
		var gCur string
		if err := rows.Scan(&x.ExpenseID, &x.Description, &x.CategoryKey, &date, &amt, &gAmt, &gCur, &adv, &mine, &x.Status, &x.Version); err != nil {
			return err
		}
		x.ExpenseDate, x.Amount, x.GroupAmount, x.Advance, x.MyShare = dateStr(date), money(amt, k.Currency), money(gAmt, gCur), money(adv, k.Currency),
			money(mine, k.Currency)
		d.Expenses = append(d.Expenses, x)
	}
	return rows.Err()
}

func (s *Service) readTopUps(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select r.id, r.total_minor, r.basis, r.requested_by, r.created_at,
		coalesce((select jsonb_agg(jsonb_build_object('u', p.user_id, 'a', p.amount_minor) order by p.amount_minor desc, p.user_id)
			from kitty_pledges p where p.top_up_request_id = r.id and ($2 or p.user_id = $3)), '[]')
		from kitty_top_up_requests r where r.kitty_id = $1 order by r.created_at desc`, k.ID, a.privileged(), me)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t KittyTopUpDTO
		var total int64
		var by *uuid.UUID
		var raw []byte
		if err := rows.Scan(&t.ID, &total, &t.Basis, &by, &t.CreatedAt, &raw); err != nil {
			return err
		}
		t.Total, t.RequestedBy, t.Shares = money(total, k.Currency), personP(ns, by), []KittyTopUpShare{}
		var ps []struct {
			U uuid.UUID `json:"u"`
			A int64     `json:"a"`
		}
		if err := json.Unmarshal(raw, &ps); err != nil {
			return err
		}
		for _, p := range ps {
			t.Shares = append(t.Shares, KittyTopUpShare{Person: person(ns, p.U), Amount: money(p.A, k.Currency)})
		}
		d.TopUps = append(d.TopUps, t)
	}
	return rows.Err()
}

func (s *Service) readCounts(ctx context.Context, tx pgx.Tx, k *kittyRow, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select id, counted_by, counted_minor, expected_minor, difference_minor, outcome, lines, created_at
		from kitty_cash_counts where kitty_id = $1 order by created_at desc limit 50`, k.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c KittyCashCountDTO
		var by *uuid.UUID
		var counted, expected, diff int64
		var raw []byte
		if err := rows.Scan(&c.ID, &by, &counted, &expected, &diff, &c.Outcome, &raw, &c.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		c.CountedBy, c.Counted, c.Expected, c.Difference = personP(ns, by), money(counted, k.Currency), money(expected, k.Currency), money(diff, k.Currency)
		var ls []struct {
			K string `json:"kind"`
			V int64  `json:"value_minor"`
			Q int64  `json:"quantity"`
		}
		if err := json.Unmarshal(raw, &ls); err != nil {
			rows.Close()
			return err
		}
		c.Lines = []KittyCountLineDTO{}
		for _, x := range ls {
			c.Lines = append(c.Lines, KittyCountLineDTO{Kind: x.K, Value: money(x.V, k.Currency), Quantity: x.Q, Subtotal: money(x.V*x.Q, k.Currency)})
		}
		d.CashCounts = append(d.CashCounts, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select id, source, amount_minor, treatment, attributed_user_id, recorded_by, created_at from kitty_discrepancies
		where kitty_id = $1 order by created_at desc`, k.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x KittyDiscrepancyDTO
		var amt int64
		var attr, by *uuid.UUID
		if err := rows.Scan(&x.ID, &x.Source, &amt, &x.Treatment, &attr, &by, &x.CreatedAt); err != nil {
			return err
		}
		x.Amount, x.AttributedTo, x.RecordedBy = money(amt, k.Currency), personP(ns, attr), personP(ns, by)
		d.Discrepancies = append(d.Discrepancies, x)
	}
	return rows.Err()
}

func (s *Service) readHandovers(ctx context.Context, tx pgx.Tx, k *kittyRow, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select id, from_user_id, to_user_id, status, replacement, requested_by, expected_minor, received_minor, decided_at,
		version, created_at from kitty_handovers where kitty_id = $1 order by created_at`, k.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	from := k.CreatedAt
	if k.HolderAcceptedAt != nil && k.PreviousKittyID == nil {
		from = *k.HolderAcceptedAt
	}
	first := true
	for rows.Next() {
		var h KittyHandoverDTO
		var f, t uuid.UUID
		var by *uuid.UUID
		var exp, rec *int64
		var decided *time.Time
		if err := rows.Scan(&h.ID, &f, &t, &h.Status, &h.Replacement, &by, &exp, &rec, &decided, &h.Version, &h.CreatedAt); err != nil {
			return err
		}
		h.From, h.To, h.RequestedBy = person(ns, f), person(ns, t), personP(ns, by)
		if exp != nil {
			e := money(*exp, k.Currency)
			h.Expected = &e
		}
		if rec != nil {
			r := money(*rec, k.Currency)
			h.Received = &r
		}
		d.Handovers = append(d.Handovers, h)
		if h.Status == "pending" {
			hh := h
			d.PendingHandover = &hh
		}
		if h.Status == "accepted" && decided != nil {
			if first {
				first = false
			}
			end := *decided
			d.Holders = append(d.Holders, KittyHolderPeriod{Holder: person(ns, f), From: from, To: &end})
			from = end
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if k.HolderAcceptedAt != nil {
		var end *time.Time
		if k.ClosedAt != nil {
			end = k.ClosedAt
		} else if k.CancelledAt != nil {
			end = k.CancelledAt
		}
		d.Holders = append(d.Holders, KittyHolderPeriod{Holder: person(ns, k.Holder), From: from, To: end})
	}
	return nil
}

// readHistory lists the history. Contribution events say who paid what, so
// a plain member sees only their own (the holder and admins see all; spec
// §1.8: other members see "3 of 6 have paid", not who). Voids of
// contributions stay visible to the contributor, the holder and admins.
func (s *Service) readHistory(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor, ns map[uuid.UUID]KittyPersonRef, d *KittyDetailDTO) error {
	rows, err := tx.Query(ctx, `select id, kind, actor_user_id, subject_user_id, related_id, amount_minor, params, created_at from kitty_events
		where kitty_id = $1 and ($2 or kind not in ('contribution_reported','contribution_recorded','contribution_confirmed','contribution_disputed',
			'contribution_voided','member_added') or subject_user_id = $3)
		order by id desc limit 300`, k.ID, a.privileged(), me)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e KittyEventDTO
		var actor, subject *uuid.UUID
		var amt *int64
		var raw []byte
		if err := rows.Scan(&e.ID, &e.Kind, &actor, &subject, &e.RelatedID, &amt, &raw, &e.CreatedAt); err != nil {
			return err
		}
		e.Actor, e.Subject = personP(ns, actor), personP(ns, subject)
		if amt != nil {
			m := money(*amt, k.Currency)
			e.Amount = &m
		}
		e.Params = map[string]any{}
		if err := json.Unmarshal(raw, &e.Params); err != nil {
			return err
		}
		d.History = append(d.History, e)
	}
	return rows.Err()
}

// Get returns one kitty.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*KittyDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *KittyDetailDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

// ListFilter narrows a group's kitty list.
type ListFilter struct {
	State string `query:"state" enum:"open,closed,all" doc:"open (default): draft to closing; closed: closed and cancelled"`
}

// ListForGroup returns a group's kitties (cards).
func (s *Service) ListForGroup(ctx context.Context, groupID uuid.UUID, f ListFilter) ([]KittyDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []KittyDTO{}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		g, err := s.Groups.MemberInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		cond := `k.state in ('draft','collecting','active','closing')`
		switch f.State {
		case "closed":
			cond = `k.state in ('closed','cancelled')`
		case "all":
			cond = `true`
		}
		rows, err := tx.Query(ctx, `select `+kittyCols+` from kitties k where k.group_id = $1 and `+cond+` order by
			case k.state when 'closing' then 0 when 'active' then 1 when 'collecting' then 2 when 'draft' then 3 else 4 end, k.created_at desc limit 500`, groupID)
		if err != nil {
			return err
		}
		ks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*kittyRow, error) { return scanKitty(r) })
		if err != nil {
			return err
		}
		ns, _, err := names(ctx, tx, groupID)
		if err != nil {
			return err
		}
		for _, k := range ks {
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			a := actor{ID: me, Group: g, Holder: k.Holder == me, Admin: g.Role == "owner" || g.Role == "admin", Member: l.inKitty[me]}
			c, err := s.card(ctx, tx, me, k, a, l, ns)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return nil
	})
	return out, database.MapError(err)
}

// ListMine returns the caller's open kitties across groups (dashboard
// widget "kitty": my active kitties and positions).
func (s *Service) ListMine(ctx context.Context) ([]KittyDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []KittyDTO{}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+kittyCols+` from kitties k where k.state in ('draft','collecting','active','closing')
			and (k.holder_user_id = $1 or exists (select 1 from kitty_members m where m.kitty_id = k.id and m.user_id = $1))
			order by k.updated_at desc limit 100`, me)
		if err != nil {
			return err
		}
		ks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*kittyRow, error) { return scanKitty(r) })
		if err != nil {
			return err
		}
		for _, k := range ks {
			g, err := s.Groups.MemberInTx(ctx, tx, k.GroupID)
			if err != nil {
				continue
			}
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			ns, _, err := names(ctx, tx, k.GroupID)
			if err != nil {
				return err
			}
			a := actor{ID: me, Group: g, Holder: k.Holder == me, Admin: g.Role == "owner" || g.Role == "admin", Member: l.inKitty[me]}
			c, err := s.card(ctx, tx, me, k, a, l, ns)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return nil
	})
	return out, database.MapError(err)
}

func trimRate(r *string) *string {
	if r == nil {
		return nil
	}
	v := *r
	for len(v) > 1 && v[len(v)-1] == '0' {
		v = v[:len(v)-1]
	}
	if len(v) > 0 && v[len(v)-1] == '.' {
		v = v[:len(v)-1]
	}
	return &v
}
