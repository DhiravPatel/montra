package insurance

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/inscalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// term is one insurance_policy_terms row.
type term struct {
	TermNo    int32
	StartOn   time.Time
	EndOn     *time.Time
	Cover     *int64
	Premium   *int64
	Frequency *string
	FirstDue  *time.Time
	GraceDays int16
}

// hasPremium reports whether the term has a premium schedule.
func (t *term) hasPremium() bool { return t.Premium != nil && t.Frequency != nil && t.FirstDue != nil }

// policy is one insurance_policies row with its current term.
type policy struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Kind         string
	Label        string
	Insurer      *string
	RefLast4     *string
	Currency     string
	Covered      []string
	Nominees     []string
	AgentLabel   *string
	AgentPhone   *string
	Notes        *string
	TopUp        *string
	RoomRent     *string
	OwnedItemID  *uuid.UUID
	OwnedItem    *string // derived: the linked vehicle's name
	Status       string  // as recorded: active, matured, surrendered, claimed_out, closed
	EndedOn      *time.Time
	ReinstatedOn *time.Time
	CurrentTerm  int32
	Version      int32
	CreatedAt    time.Time
	Term         term
}

const policyCols = `p.id, p.user_id, p.kind, p.label, p.insurer_label, p.ref_last4, p.currency, p.covered_people, p.nominees, p.agent_label,
	p.agent_phone, p.notes, p.top_up_note, p.room_rent_note, p.owned_item_id, o.name, p.status, p.ended_on, p.reinstated_on, p.current_term,
	p.version, p.created_at, t.term_no, t.start_on, t.end_on, t.cover_minor, t.premium_minor, t.frequency, t.first_due_on, t.grace_days`

const policyFrom = ` from insurance_policies p
	join insurance_policy_terms t on t.policy_id = p.id and t.term_no = p.current_term
	left join owned_items o on o.id = p.owned_item_id and o.user_id = p.user_id`

func scanPolicy(r pgx.Row) (*policy, error) {
	var p policy
	err := r.Scan(&p.ID, &p.UserID, &p.Kind, &p.Label, &p.Insurer, &p.RefLast4, &p.Currency, &p.Covered, &p.Nominees, &p.AgentLabel,
		&p.AgentPhone, &p.Notes, &p.TopUp, &p.RoomRent, &p.OwnedItemID, &p.OwnedItem, &p.Status, &p.EndedOn, &p.ReinstatedOn, &p.CurrentTerm,
		&p.Version, &p.CreatedAt, &p.Term.TermNo, &p.Term.StartOn, &p.Term.EndOn, &p.Term.Cover, &p.Term.Premium, &p.Term.Frequency,
		&p.Term.FirstDue, &p.Term.GraceDays)
	if err != nil {
		return nil, err
	}
	if p.Covered == nil {
		p.Covered = []string{}
	}
	if p.Nominees == nil {
		p.Nominees = []string{}
	}
	return &p, nil
}

// loadPolicy reads one of the caller's policies (RLS), optionally locking
// it. Anything else answers 404.
func loadPolicy(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*policy, error) {
	q := `select ` + policyCols + policyFrom + ` where p.id = $1 and p.user_id = $2`
	if lock {
		q += ` for update of p`
	}
	p, err := scanPolicy(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("policy")
	}
	return p, err
}

// loadPolicies reads the caller's policies, at most caps.Policies (every
// policy a person can have), soonest end first.
func loadPolicies(ctx context.Context, tx pgx.Tx, uid uuid.UUID, where string, args ...any) ([]*policy, error) {
	all := append([]any{uid}, args...)
	rows, err := tx.Query(ctx, `select `+policyCols+policyFrom+` where p.user_id = $1 and `+where+`
		order by p.created_at desc, p.id limit 500`, all...)
	if err != nil {
		return nil, err
	}
	out := []*policy{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	return out, rows.Err()
}

// payment is one insurance_premium_payments row with its transaction.
type payment struct {
	ID        uuid.UUID
	PolicyID  uuid.UUID
	TermNo    int32
	DueOn     time.Time
	Amount    int64
	PaidOn    time.Time
	TxID      *uuid.UUID
	Source    string
	RemovedAt *time.Time
	CreatedAt time.Time
	// From the transaction (nil when it was deleted for good).
	TxStatus      *string
	TxDeleted     *bool
	TxDescription *string
	TxAccountID   *uuid.UUID
	TxDate        *time.Time
	TxAmount      *int64
}

// counts reports whether the payment pays its premium: it is live and its
// transaction is posted and not deleted. A voided or deleted transaction
// un-pays the premium (the row stays as history).
func (p *payment) counts() bool {
	return p.RemovedAt == nil && p.TxStatus != nil && *p.TxStatus == "posted" && p.TxDeleted != nil && !*p.TxDeleted
}

// loadPayments reads the payments of the given policies, newest due date
// first. liveOnly leaves out removed ones (lists and totals need only the
// ones that can count).
func loadPayments(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID, liveOnly bool) (map[uuid.UUID][]payment, error) {
	out := map[uuid.UUID][]payment{}
	if len(ids) == 0 {
		return out, nil
	}
	q := `select pp.id, pp.policy_id, pp.term_no, pp.due_on, pp.amount_minor, pp.paid_on, pp.transaction_id, pp.source, pp.removed_at,
		pp.created_at, x.status, x.deleted_at is not null, x.description, x.account_id, x.local_date, x.amount_minor
		from insurance_premium_payments pp left join transactions x on x.id = pp.transaction_id and x.user_id = pp.user_id
		where pp.user_id = $1 and pp.policy_id = any($2)`
	if liveOnly {
		q += ` and pp.removed_at is null`
	}
	rows, err := tx.Query(ctx, q+` order by pp.due_on desc, pp.created_at desc`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p payment
		var deleted *bool
		if err := rows.Scan(&p.ID, &p.PolicyID, &p.TermNo, &p.DueOn, &p.Amount, &p.PaidOn, &p.TxID, &p.Source, &p.RemovedAt, &p.CreatedAt,
			&p.TxStatus, &deleted, &p.TxDescription, &p.TxAccountID, &p.TxDate, &p.TxAmount); err != nil {
			return nil, err
		}
		if p.TxStatus != nil {
			p.TxDeleted = deleted
		}
		out[p.PolicyID] = append(out[p.PolicyID], p)
	}
	return out, rows.Err()
}

// view is a policy as it stands today: its premium schedule and the
// status computed from it (R2).
type view struct {
	P         *policy
	Sched     inscalc.Schedule
	Status    string // active, in_grace, lapsed, or the recorded end status
	TermEnded bool   // the current term's end date has passed
	Paid      map[string]*payment
}

// terms are the current term's premium terms for inscalc.
func (p *policy) terms() inscalc.Terms {
	return inscalc.Terms{FirstDue: *p.Term.FirstDue, Frequency: *p.Term.Frequency, End: p.Term.EndOn, GraceDays: int(p.Term.GraceDays),
		Reinstated: p.ReinstatedOn}
}

// scheduleAhead is how many future due dates a schedule lists.
const scheduleAhead = 12

// viewOf computes a policy's schedule and status on today from its
// payments of the current term.
func viewOf(p *policy, pays []payment, today time.Time) *view {
	v := &view{P: p, Status: p.Status, TermEnded: inscalc.TermEnded(p.Term.EndOn, today), Paid: map[string]*payment{},
		Sched: inscalc.Schedule{Rows: []inscalc.Row{}, Status: inscalc.StatusActive}}
	paid := map[string]bool{}
	for i := range pays {
		pp := &pays[i]
		if pp.TermNo == p.CurrentTerm && pp.counts() {
			paid[dateStr(pp.DueOn)] = true
			v.Paid[dateStr(pp.DueOn)] = pp
		}
	}
	if !p.Term.hasPremium() {
		return v
	}
	v.Sched = inscalc.Build(p.terms(), paid, today, scheduleAhead)
	if p.Status == StatusActive {
		v.Status = v.Sched.Status
	} else {
		// An ended policy has no premium that is still expected.
		v.Sched.NextDue, v.Sched.GraceEnds, v.Sched.LapsedOn = nil, nil, nil
	}
	return v
}

// inForce reports whether the policy counts as cover on record (R4):
// active or in grace, and its term has not ended.
func (v *view) inForce() bool {
	return (v.Status == inscalc.StatusActive || v.Status == inscalc.StatusInGrace) && !v.TermEnded
}

// open reports whether the policy is still running as recorded (active,
// in grace or lapsed).
func (v *view) open() bool { return v.P.Status == StatusActive }

// ---------------------------------------------------------------- DTOs

// InsurancePolicyTerm is one term of a policy.
type InsurancePolicyTerm struct {
	TermNo     int32           `json:"term_no" doc:"1 for the first term; Renew adds the next"`
	StartOn    string          `json:"start_on"`
	EndOn      *string         `json:"end_on,omitempty" doc:"Absent for a policy with no end date (whole life): it never ends"`
	Cover      *apitypes.Money `json:"cover,omitempty" doc:"Cover amount (sum insured)"`
	Premium    *apitypes.Money `json:"premium,omitempty"`
	Frequency  *string         `json:"frequency,omitempty" enum:"once,monthly,quarterly,half_yearly,yearly"`
	FirstDueOn *string         `json:"first_due_on,omitempty" doc:"The date the schedule runs from: later due dates keep its day of the month (a shorter month uses its last day; 29 February falls on 28 February in common years)"`
	GraceDays  int16           `json:"grace_days"`
	Current    bool            `json:"current"`
}

func termDTO(t *term, cur string, current bool) InsurancePolicyTerm {
	return InsurancePolicyTerm{TermNo: t.TermNo, StartOn: dateStr(t.StartOn), EndOn: dateStrP(t.EndOn), Cover: moneyP(t.Cover, cur),
		Premium: moneyP(t.Premium, cur), Frequency: t.Frequency, FirstDueOn: dateStrP(t.FirstDue), GraceDays: t.GraceDays, Current: current}
}

// InsuranceVehicle is the Things I Own item a motor policy covers.
type InsuranceVehicle struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// InsurancePolicy is a policy as listed.
type InsurancePolicy struct {
	ID             uuid.UUID           `json:"id"`
	Kind           string              `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	Label          string              `json:"label"`
	InsurerLabel   *string             `json:"insurer_label,omitempty"`
	RefLast4       *string             `json:"ref_last4,omitempty" doc:"At most the last 4 characters of the policy number (Montra never stores the full number)"`
	Currency       string              `json:"currency"`
	CoveredPeople  []string            `json:"covered_people" doc:"Who is covered (labels)"`
	Nominees       []string            `json:"nominees" doc:"Nominees (labels)"`
	Status         string              `json:"status" enum:"active,in_grace,lapsed,matured,surrendered,claimed_out,closed" doc:"active, in_grace and lapsed come from the premium schedule today (lapsed as recorded here, not by the insurer); the others are what you recorded"`
	EndedOn        *string             `json:"ended_on,omitempty" doc:"The date recorded with matured, surrendered, claimed_out or closed"`
	TermEnded      bool                `json:"term_ended" doc:"The current term's end date has passed (renew it, or record how it ended). It no longer counts as cover on record"`
	Term           InsurancePolicyTerm `json:"term" doc:"The current term"`
	NextDueOn      *string             `json:"next_due_on,omitempty" doc:"The oldest premium still to pay (in the past while in grace or lapsed); absent when every premium of the term is paid or there is no premium schedule"`
	DaysToNextDue  *int                `json:"days_to_next_due,omitempty" doc:"Negative after the due date"`
	GraceEndsOn    *string             `json:"grace_ends_on,omitempty" doc:"While in grace: the last day of grace"`
	LapsedOn       *string             `json:"lapsed_on,omitempty" doc:"While lapsed: the first day past the grace days"`
	DaysToEnd      *int                `json:"days_to_end,omitempty" doc:"Days until the term's end date (negative after it)"`
	PremiumPerYear *apitypes.Money     `json:"premium_per_year,omitempty" doc:"premium × premiums per year (12, 4, 2 or 1); absent for a single premium"`
	Vehicle        *InsuranceVehicle   `json:"vehicle,omitempty" doc:"Motor: the Things I Own item it covers"`
	Version        int32               `json:"version"`
	CreatedAt      time.Time           `json:"created_at"`
}

func (v *view) dto(today time.Time) InsurancePolicy {
	p := v.P
	out := InsurancePolicy{ID: p.ID, Kind: p.Kind, Label: p.Label, InsurerLabel: p.Insurer, RefLast4: p.RefLast4, Currency: p.Currency,
		CoveredPeople: p.Covered, Nominees: p.Nominees, Status: v.Status, EndedOn: dateStrP(p.EndedOn), TermEnded: v.TermEnded,
		Term: termDTO(&p.Term, p.Currency, true), NextDueOn: dateStrP(v.Sched.NextDue), GraceEndsOn: dateStrP(v.Sched.GraceEnds),
		LapsedOn: dateStrP(v.Sched.LapsedOn), Version: p.Version, CreatedAt: p.CreatedAt}
	if v.Sched.NextDue != nil {
		n := inscalc.DaysBetween(today, *v.Sched.NextDue)
		out.DaysToNextDue = &n
	}
	if p.Term.EndOn != nil {
		n := inscalc.DaysBetween(today, *p.Term.EndOn)
		out.DaysToEnd = &n
	}
	if p.Term.hasPremium() && inscalc.PerYear(*p.Term.Frequency) > 0 {
		y := money(inscalc.AnnualPremium(*p.Term.Premium, *p.Term.Frequency), p.Currency)
		out.PremiumPerYear = &y
	}
	if p.OwnedItemID != nil && p.OwnedItem != nil {
		out.Vehicle = &InsuranceVehicle{ID: *p.OwnedItemID, Name: *p.OwnedItem}
	}
	return out
}

// InsuranceTransactionRef is the transaction behind a premium payment.
type InsuranceTransactionRef struct {
	ID          uuid.UUID      `json:"id"`
	LocalDate   string         `json:"local_date"`
	Amount      apitypes.Money `json:"amount"`
	Description *string        `json:"description,omitempty"`
	AccountID   uuid.UUID      `json:"account_id"`
	Status      string         `json:"status" doc:"The transaction's status now"`
	Deleted     bool           `json:"deleted"`
}

// InsuranceTaxHint says where a paid premium could go in the Tax Saver. It
// is only an offer: nothing is added until the person does it there.
type InsuranceTaxHint struct {
	Year     int    `json:"year" doc:"The Indian financial year's start year of the payment date (April–March)"`
	Category string `json:"category" enum:"investments_and_insurance,health_insurance_self_family" doc:"The Tax Saver category that matches the policy kind (life: investments and insurance; health and critical illness: health insurance, which the person may change to parents there)"`
}

// InsurancePremiumPayment is one premium payment (a linked transaction).
type InsurancePremiumPayment struct {
	ID          uuid.UUID                `json:"id"`
	TermNo      int32                    `json:"term_no"`
	DueOn       string                   `json:"due_on" doc:"The premium it pays"`
	Amount      apitypes.Money           `json:"amount" doc:"The transaction's amount when it was linked"`
	PaidOn      string                   `json:"paid_on" doc:"The transaction's date when it was linked"`
	Source      string                   `json:"source" enum:"linked,recorded" doc:"linked: an existing transaction; recorded: the expense recorded from the due row"`
	Counts      bool                     `json:"counts" doc:"False when the payment was removed, or its transaction was voided or deleted: the premium is unpaid again"`
	Removed     bool                     `json:"removed"`
	RemovedAt   *time.Time               `json:"removed_at,omitempty"`
	Transaction *InsuranceTransactionRef `json:"transaction,omitempty" doc:"Absent when the transaction no longer exists"`
	TaxSaver    *InsuranceTaxHint        `json:"tax_saver,omitempty" doc:"Present for a payment that counts, in INR, on a life, health or critical-illness policy: the client offers \"Add to Tax Saver\" (never automatic)"`
	CreatedAt   time.Time                `json:"created_at"`
}

func paymentDTO(p *policy, pp *payment) InsurancePremiumPayment {
	out := InsurancePremiumPayment{ID: pp.ID, TermNo: pp.TermNo, DueOn: dateStr(pp.DueOn), Amount: money(pp.Amount, p.Currency), PaidOn: dateStr(pp.PaidOn),
		Source: pp.Source, Counts: pp.counts(), Removed: pp.RemovedAt != nil, RemovedAt: pp.RemovedAt, CreatedAt: pp.CreatedAt}
	if pp.TxID != nil && pp.TxStatus != nil && pp.TxAccountID != nil && pp.TxDate != nil && pp.TxAmount != nil {
		out.Transaction = &InsuranceTransactionRef{ID: *pp.TxID, LocalDate: dateStr(*pp.TxDate), Amount: money(*pp.TxAmount, p.Currency),
			Description: pp.TxDescription, AccountID: *pp.TxAccountID, Status: *pp.TxStatus, Deleted: pp.TxDeleted != nil && *pp.TxDeleted}
	}
	if out.Counts && p.Currency == "INR" {
		cat := ""
		switch {
		case Life(p.Kind):
			cat = "investments_and_insurance"
		case p.Kind == KindHealth || p.Kind == KindCritical:
			cat = "health_insurance_self_family"
		}
		if cat != "" && pp.TxDate != nil {
			y := pp.TxDate.Year()
			if pp.TxDate.Month() < time.April {
				y--
			}
			out.TaxSaver = &InsuranceTaxHint{Year: y, Category: cat}
		}
	}
	return out
}

// InsurancePremiumDue is one row of the premium schedule.
type InsurancePremiumDue struct {
	DueOn       string                   `json:"due_on"`
	Amount      apitypes.Money           `json:"amount" doc:"The term's premium; for a paid row, what the linked transaction paid"`
	State       string                   `json:"state" enum:"paid,upcoming,due,in_grace,overdue,missed" doc:"upcoming: after today; due: today; in_grace: past due within the grace days; overdue: past the grace days (the policy lapsed on it); missed: unpaid on or before a reinstatement (it can still be paid)"`
	GraceEndsOn string                   `json:"grace_ends_on" doc:"due_on + grace days"`
	DaysLeft    int                      `json:"days_left" doc:"Days until due_on (negative after it)"`
	Payment     *InsurancePremiumPayment `json:"payment,omitempty"`
}

func (v *view) dues(today time.Time) []InsurancePremiumDue {
	out := []InsurancePremiumDue{}
	p := v.P
	if !p.Term.hasPremium() {
		return out
	}
	for _, r := range v.Sched.Rows {
		d := InsurancePremiumDue{DueOn: dateStr(r.Date), Amount: money(*p.Term.Premium, p.Currency), State: r.State, GraceEndsOn: dateStr(r.GraceEnds),
			DaysLeft: inscalc.DaysBetween(today, r.Date)}
		if pp := v.Paid[d.DueOn]; pp != nil {
			x := paymentDTO(p, pp)
			d.Payment, d.Amount = &x, x.Amount
		}
		out = append(out, d)
	}
	return out
}

// InsuranceDocument is a file attached to a policy or a claim.
type InsuranceDocument struct {
	FileID      uuid.UUID `json:"file_id"`
	Name        *string   `json:"name,omitempty"`
	ContentType *string   `json:"content_type,omitempty"`
	SizeBytes   *int64    `json:"size_bytes,omitempty"`
	Status      string    `json:"status"`
	AttachedAt  time.Time `json:"attached_at"`
}

// InsuranceClaim is one entry of the claims log.
type InsuranceClaim struct {
	ID          uuid.UUID                `json:"id"`
	PolicyID    uuid.UUID                `json:"policy_id"`
	ClaimDate   string                   `json:"claim_date"`
	WhatFor     string                   `json:"what_for"`
	Claimed     apitypes.Money           `json:"claimed"`
	Settled     *apitypes.Money          `json:"settled,omitempty"`
	Status      string                   `json:"status" enum:"filed,in_review,settled,partly_settled,rejected,withdrawn"`
	Transaction *InsuranceTransactionRef `json:"transaction,omitempty" doc:"The income transaction that received the settlement"`
	Documents   []InsuranceDocument      `json:"documents"`
	Version     int32                    `json:"version"`
	CreatedAt   time.Time                `json:"created_at"`
}

// InsuranceRenewalDefaults suggests the next term's dates.
type InsuranceRenewalDefaults struct {
	StartOn string `json:"start_on" doc:"The day after the current term ends"`
	EndOn   string `json:"end_on" doc:"One year later, less a day"`
}

// InsurancePolicyActions says what the caller may do now.
type InsurancePolicyActions struct {
	Edit       bool `json:"edit"`
	EditTerms  bool `json:"edit_terms" doc:"Dates, cover and premium terms can change while the policy is not ended"`
	PayPremium bool `json:"pay_premium"`
	Reinstate  bool `json:"reinstate" doc:"Only while lapsed"`
	Renew      bool `json:"renew" doc:"Health, motor, home and travel policies that are not ended"`
	End        bool `json:"end" doc:"Record matured, surrendered, claimed out or closed"`
	Reopen     bool `json:"reopen" doc:"Undo a recorded end"`
	AddClaim   bool `json:"add_claim"`
	Delete     bool `json:"delete"`
}

// InsurancePolicyDetail is one policy with everything computed from it.
type InsurancePolicyDetail struct {
	Policy          InsurancePolicy           `json:"policy"`
	AgentLabel      *string                   `json:"agent_label,omitempty" doc:"Agent or helpline (a label)"`
	AgentPhone      *string                   `json:"agent_phone,omitempty"`
	Notes           *string                   `json:"notes,omitempty"`
	TopUpNote       *string                   `json:"top_up_note,omitempty" doc:"Health: the top-up, as text"`
	RoomRentNote    *string                   `json:"room_rent_note,omitempty" doc:"Health: the room-rent limit, as text"`
	ReinstatedOn    *string                   `json:"reinstated_on,omitempty" doc:"The day you last reinstated it"`
	Schedule        []InsurancePremiumDue     `json:"schedule" doc:"The current term: every due date up to today, then the next 12 (oldest first)"`
	Payments        []InsurancePremiumPayment `json:"payments" doc:"Every payment of every term, newest due date first, removed ones included"`
	Terms           []InsurancePolicyTerm     `json:"terms" doc:"Every term, oldest first (renewals keep the earlier ones)"`
	Claims          []InsuranceClaim          `json:"claims" doc:"Newest first"`
	Documents       []InsuranceDocument       `json:"documents"`
	RenewalDefaults *InsuranceRenewalDefaults `json:"renewal_defaults,omitempty"`
	Actions         InsurancePolicyActions    `json:"actions"`
	Disclaimer      string                    `json:"disclaimer"`
}

const disclaimer = "Montra records what you enter. It never contacts an insurer and never recommends a product or an amount of cover."

func sortPolicies(vs []*view) {
	rank := func(v *view) int {
		switch v.Status {
		case inscalc.StatusLapsed:
			return 0
		case inscalc.StatusInGrace:
			return 1
		case inscalc.StatusActive:
			return 2
		}
		return 3
	}
	sort.SliceStable(vs, func(i, j int) bool {
		a, b := vs[i], vs[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		an, bn := a.Sched.NextDue, b.Sched.NextDue
		switch {
		case an != nil && bn != nil && !an.Equal(*bn):
			return an.Before(*bn)
		case (an == nil) != (bn == nil):
			return an != nil
		}
		return a.P.CreatedAt.After(b.P.CreatedAt)
	})
}
