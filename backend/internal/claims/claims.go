package claims

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
)

// Claim actions a client may offer now (ClaimDTO.actions).
const (
	ActEdit          = "edit"
	ActAddItems      = "add_items"
	ActRemoveItems   = "remove_items"
	ActSubmit        = "submit"
	ActApprove       = "approve"
	ActRecordPayment = "record_payment"
	ActClose         = "close"
	ActCancel        = "cancel"
	ActExport        = "export"
)

// ClaimTotals are a claim's figures in its currency. Outstanding =
// approved − paid, exactly; rejected items never count.
type ClaimTotals struct {
	Claimed          apitypes.Money `json:"claimed" doc:"Every item as submitted (rejected ones included)"`
	Approved         apitypes.Money `json:"approved" doc:"Approved amounts of approved items"`
	Rejected         apitypes.Money `json:"rejected" doc:"Claim amounts of rejected items"`
	Paid             apitypes.Money `json:"paid" doc:"Payments applied to the claim"`
	OtherIncome      apitypes.Money `json:"other_income" doc:"Extra above what was owed, marked as other income (counted as income)"`
	Outstanding      apitypes.Money `json:"outstanding" doc:"Approved − paid while the claim waits for money; zero once paid, closed or cancelled"`
	AwaitingApproval apitypes.Money `json:"awaiting_approval" doc:"A submitted claim's claimed total"`
	WrittenOff       apitypes.Money `json:"written_off" doc:"What was still owed when the claim was closed short"`
}

// ClaimSummaryDTO is a claim in a list.
type ClaimSummaryDTO struct {
	ID             uuid.UUID   `json:"id"`
	Title          string      `json:"title"`
	PayerID        uuid.UUID   `json:"payer_id"`
	PayerName      string      `json:"payer_name"`
	Currency       string      `json:"currency"`
	PeriodFrom     *string     `json:"period_from,omitempty"`
	PeriodTo       *string     `json:"period_to,omitempty"`
	ReferenceLabel *string     `json:"reference_label,omitempty" doc:"The payer's claim reference, if you keep one"`
	Status         string      `json:"status" enum:"draft,submitted,approved,paid,closed,cancelled"`
	SubmittedOn    *string     `json:"submitted_on,omitempty"`
	ApprovedOn     *string     `json:"approved_on,omitempty"`
	PaidOn         *string     `json:"paid_on,omitempty" doc:"When payments reached the approved total"`
	ClosedOn       *string     `json:"closed_on,omitempty"`
	CancelledOn    *string     `json:"cancelled_on,omitempty"`
	WaitingDays    *int        `json:"waiting_days,omitempty" doc:"Days since submission while submitted, or approved and not fully paid"`
	ItemCount      int         `json:"item_count"`
	Totals         ClaimTotals `json:"totals"`
	Version        int32       `json:"version"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// ClaimItemDTO is one expense in a claim.
type ClaimItemDTO struct {
	ID                uuid.UUID            `json:"id"`
	TransactionID     *uuid.UUID           `json:"transaction_id,omitempty" doc:"Absent when the expense no longer exists"`
	SpentOn           string               `json:"spent_on"`
	Description       *string              `json:"description,omitempty"`
	MerchantName      *string              `json:"merchant_name,omitempty"`
	Category          *finance.CategoryRef `json:"category,omitempty"`
	ExpenseAmount     apitypes.Money       `json:"expense_amount" doc:"What was claimable when it was added: the expense less refunds, in its own currency"`
	FXRate            *string              `json:"fx_rate,omitempty" doc:"Claim-currency units per one unit of the expense currency, as entered; absent in the claim currency"`
	RoundingDelta     *string              `json:"rounding_delta,omitempty" doc:"With fx_rate: exact − rounded claim amount, in claim minor units"`
	ClaimAmount       apitypes.Money       `json:"claim_amount" doc:"expense_amount × fx_rate, rounded half away from zero (or the same amount)"`
	Decision          string               `json:"decision" enum:"pending,approved,rejected"`
	ApprovedAmount    *apitypes.Money      `json:"approved_amount,omitempty"`
	RejectedTo        *string              `json:"rejected_to,omitempty" enum:"not_claimed,written_off"`
	Reimbursed        apitypes.Money       `json:"reimbursed" doc:"Its share of the payments (claim currency)"`
	ReimbursedExpense apitypes.Money       `json:"reimbursed_expense" doc:"The same in the expense's currency: what leaves spending in the net view"`
	Released          bool                 `json:"released" doc:"No longer holds the expense (rejected, or the claim was cancelled)"`
	HasReceipt        bool                 `json:"has_receipt"`
}

// ClaimPaymentDTO is money received for a claim.
type ClaimPaymentDTO struct {
	ID                uuid.UUID       `json:"id"`
	TransactionID     *uuid.UUID      `json:"transaction_id,omitempty"`
	Amount            apitypes.Money  `json:"amount" doc:"Applied to the claim"`
	OtherIncome       apitypes.Money  `json:"other_income" doc:"The extra above what was owed, marked as other income"`
	TransactionAmount *apitypes.Money `json:"transaction_amount,omitempty" doc:"The whole incoming transaction"`
	ReceivedOn        string          `json:"received_on"`
	Origin            string          `json:"origin" enum:"recorded,linked" doc:"recorded: Montra recorded a reimbursement; linked: an incoming transaction you had"`
	Note              *string         `json:"note,omitempty"`
	Removed           bool            `json:"removed"`
	RemovedAt         *time.Time      `json:"removed_at,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
}

// ClaimEventDTO is one step of a claim's timeline.
type ClaimEventDTO struct {
	Kind       string     `json:"kind" enum:"created,edited,item_added,item_removed,submitted,approved,payment_recorded,payment_removed,paid,closed,cancelled,pack_created,reminder_sent"`
	FromStatus *string    `json:"from_status,omitempty"`
	ToStatus   *string    `json:"to_status,omitempty"`
	OnDate     *string    `json:"on_date,omitempty" doc:"The date it happened (submitted, approved, received)"`
	RefID      *uuid.UUID `json:"ref_id,omitempty" doc:"The item, payment or pack it concerns"`
	At         time.Time  `json:"at"`
}

// ClaimDTO is a claim with its items, payments, timeline and packs.
type ClaimDTO struct {
	ClaimSummaryDTO
	Notes    *string           `json:"notes,omitempty"`
	Items    []ClaimItemDTO    `json:"items"`
	Payments []ClaimPaymentDTO `json:"payments" doc:"Newest first; removed ones stay as history"`
	Timeline []ClaimEventDTO   `json:"timeline" doc:"Oldest first"`
	Packs    []ClaimPackDTO    `json:"packs" doc:"Newest first; download with POST /claims/{id}/packs/{pack_id}/access"`
	Actions  []string          `json:"actions" enum:"edit,add_items,remove_items,submit,approve,record_payment,close,cancel,export" doc:"What you may do now"`
}

// ---------------------------------------------------------------- rows

type claimRow struct {
	ID, PayerID                                            uuid.UUID
	PayerName, Title, Currency, Status                     string
	PeriodFrom, PeriodTo                                   *time.Time
	Reference, Notes                                       *string
	SubmittedOn, ApprovedOn, PaidOn, ClosedOn, CancelledOn *time.Time
	WrittenOff                                             int64
	Version                                                int32
	CreatedAt, UpdatedAt                                   time.Time
}

const claimCols = `c.id, c.payer_id, p.name, c.title, c.currency, c.status, c.period_from, c.period_to, c.reference_label, c.notes,
	c.submitted_on, c.approved_on, c.paid_on, c.closed_on, c.cancelled_on, c.written_off_minor, c.version, c.created_at, c.updated_at`

const claimFrom = ` from reimbursement_claims c join reimbursement_payers p on p.id = c.payer_id`

// claimSums are the aggregates a list needs (same rules as claimcalc).
const claimSums = `(select count(*) from reimbursement_claim_items i where i.claim_id = c.id)::int,
	coalesce((select sum(i.claim_amount_minor) from reimbursement_claim_items i where i.claim_id = c.id), 0)::bigint,
	coalesce((select sum(i.approved_minor) from reimbursement_claim_items i where i.claim_id = c.id and i.decision = 'approved'), 0)::bigint,
	coalesce((select sum(i.claim_amount_minor) from reimbursement_claim_items i where i.claim_id = c.id and i.decision = 'rejected'), 0)::bigint,
	coalesce((select sum(x.amount_minor) from reimbursement_claim_payments x where x.claim_id = c.id and x.removed_at is null), 0)::bigint,
	coalesce((select sum(x.other_income_minor) from reimbursement_claim_payments x where x.claim_id = c.id and x.removed_at is null), 0)::bigint`

func scanClaim(r pgx.Row, extra ...any) (*claimRow, error) {
	var c claimRow
	dst := []any{&c.ID, &c.PayerID, &c.PayerName, &c.Title, &c.Currency, &c.Status, &c.PeriodFrom, &c.PeriodTo, &c.Reference, &c.Notes,
		&c.SubmittedOn, &c.ApprovedOn, &c.PaidOn, &c.ClosedOn, &c.CancelledOn, &c.WrittenOff, &c.Version, &c.CreatedAt, &c.UpdatedAt}
	if err := r.Scan(append(dst, extra...)...); err != nil {
		return nil, err
	}
	return &c, nil
}

// loadClaim reads one of the caller's claims, optionally locked (404 for
// anyone else's).
func loadClaim(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*claimRow, error) {
	q := `select ` + claimCols + claimFrom + ` where c.id = $1 and c.user_id = $2`
	if lock {
		q += ` for update of c`
	}
	c, err := scanClaim(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("claim")
	}
	return c, err
}

// lockForChange loads and locks a claim and checks its version.
func lockForChange(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (*claimRow, error) {
	c, err := loadClaim(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if c.Version != version {
		return nil, apperr.VersionConflict()
	}
	return c, nil
}

// bump moves a claim's version after a change.
func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update reimbursement_claims set version = version + 1 where id = $1`, id)
	return err
}

type itemRow struct {
	ID                 uuid.UUID
	TransactionID      *uuid.UUID
	SpentOn            time.Time
	ExpenseMinor       int64
	ExpenseCurrency    string
	Rate               *string
	ClaimMinor         int64
	Decision           string
	Approved           *int64
	RejectedTo         *string
	Reimbursed         int64
	ReimbursedExpense  int64
	ReleasedAt         *time.Time
	Description        *string
	Merchant           *string
	Category           *finance.CategoryRef
	HasReceipt         bool
	CategoryName       string
	TransactionDeleted bool
}

func loadItems(ctx context.Context, tx pgx.Tx, claimID uuid.UUID) ([]itemRow, error) {
	rows, err := tx.Query(ctx, `select i.id, i.transaction_id, i.spent_on, i.expense_amount_minor, i.expense_currency, i.fx_rate::text,
		i.claim_amount_minor, i.decision, i.approved_minor, i.rejected_to, i.reimbursed_minor, i.reimbursed_expense_minor, i.released_at,
		t.description, mer.name, c.id, c.name, c.icon, c.color, c.parent_id, c.system_key,
		(t.receipt_id is not null or exists (select 1 from transaction_attachments ta where ta.transaction_id = t.id)), t.id is null
		from reimbursement_claim_items i left join transactions t on t.id = i.transaction_id
		left join merchants mer on mer.id = t.merchant_id left join categories c on c.id = t.category_id
		where i.claim_id = $1 order by i.position, i.created_at, i.id`, claimID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (itemRow, error) {
		var it itemRow
		var catID, catParent *uuid.UUID
		var catName, catIcon, catColor, catKey *string
		var hasReceipt *bool
		err := r.Scan(&it.ID, &it.TransactionID, &it.SpentOn, &it.ExpenseMinor, &it.ExpenseCurrency, &it.Rate, &it.ClaimMinor, &it.Decision,
			&it.Approved, &it.RejectedTo, &it.Reimbursed, &it.ReimbursedExpense, &it.ReleasedAt, &it.Description, &it.Merchant,
			&catID, &catName, &catIcon, &catColor, &catParent, &catKey, &hasReceipt, &it.TransactionDeleted)
		if it.Rate != nil {
			v := trimRate(*it.Rate)
			it.Rate = &v
		}
		if catID != nil && catName != nil {
			it.Category = &finance.CategoryRef{ID: *catID, Name: *catName, Icon: catIcon, Color: catColor, ParentID: catParent, SystemKey: catKey}
			it.CategoryName = *catName
		}
		it.HasReceipt = hasReceipt != nil && *hasReceipt
		return it, err
	})
}

func (it itemRow) domain(claimCur string) claimcalc.Item {
	d := claimcalc.Item{ExpenseMinor: it.ExpenseMinor, ExpenseCurrency: it.ExpenseCurrency, ClaimCurrency: claimCur, ClaimMinor: it.ClaimMinor,
		Decision: it.Decision}
	if it.Rate != nil {
		d.Rate = *it.Rate
	}
	if it.Approved != nil {
		d.ApprovedMinor = *it.Approved
	}
	return d
}

type paymentRow struct {
	ID            uuid.UUID
	TransactionID *uuid.UUID
	Amount, Other int64
	ReceivedOn    time.Time
	Origin        string
	RetypedFrom   *string
	Note          *string
	RemovedAt     *time.Time
	CreatedAt     time.Time
	TxAmount      *int64
}

func loadPayments(ctx context.Context, tx pgx.Tx, claimID uuid.UUID) ([]paymentRow, error) {
	rows, err := tx.Query(ctx, `select x.id, x.transaction_id, x.amount_minor, x.other_income_minor, x.received_on, x.origin, x.retyped_from, x.note,
		x.removed_at, x.created_at, t.amount_minor from reimbursement_claim_payments x left join transactions t on t.id = x.transaction_id
		where x.claim_id = $1 order by x.received_on desc, x.created_at desc, x.id`, claimID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (paymentRow, error) {
		var p paymentRow
		err := r.Scan(&p.ID, &p.TransactionID, &p.Amount, &p.Other, &p.ReceivedOn, &p.Origin, &p.RetypedFrom, &p.Note, &p.RemovedAt, &p.CreatedAt, &p.TxAmount)
		return p, err
	})
}

func livePayments(ps []paymentRow) []claimcalc.Payment {
	out := []claimcalc.Payment{}
	for _, p := range ps {
		if p.RemovedAt == nil {
			out = append(out, claimcalc.Payment{AmountMinor: p.Amount, OtherIncomeMinor: p.Other})
		}
	}
	return out
}

func domainItems(items []itemRow, claimCur string) []claimcalc.Item {
	out := make([]claimcalc.Item, len(items))
	for i, it := range items {
		out[i] = it.domain(claimCur)
	}
	return out
}

func totalsDTO(t claimcalc.Totals, cur string) ClaimTotals {
	return ClaimTotals{Claimed: apitypes.M(t.Claimed, cur), Approved: apitypes.M(t.Approved, cur), Rejected: apitypes.M(t.Rejected, cur),
		Paid: apitypes.M(t.Paid, cur), OtherIncome: apitypes.M(t.OtherIncome, cur), Outstanding: apitypes.M(t.Outstanding, cur),
		AwaitingApproval: apitypes.M(t.AwaitingApproval, cur), WrittenOff: apitypes.M(t.WrittenOff, cur)}
}

func (s *Service) summaryDTO(c *claimRow, items int, t claimcalc.Totals, today time.Time) ClaimSummaryDTO {
	out := ClaimSummaryDTO{ID: c.ID, Title: c.Title, PayerID: c.PayerID, PayerName: c.PayerName, Currency: c.Currency,
		PeriodFrom: datePtr(c.PeriodFrom), PeriodTo: datePtr(c.PeriodTo), ReferenceLabel: c.Reference, Status: c.Status,
		SubmittedOn: datePtr(c.SubmittedOn), ApprovedOn: datePtr(c.ApprovedOn), PaidOn: datePtr(c.PaidOn), ClosedOn: datePtr(c.ClosedOn),
		CancelledOn: datePtr(c.CancelledOn), ItemCount: items, Totals: totalsDTO(t, c.Currency), Version: c.Version, CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt}
	if c.SubmittedOn != nil && (c.Status == claimcalc.StatusSubmitted || c.Status == claimcalc.StatusApproved) {
		n := claimcalc.WaitingDays(*c.SubmittedOn, today)
		out.WaitingDays = &n
	}
	return out
}

// detail assembles the full claim.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c *claimRow) (*ClaimDTO, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	items, err := loadItems(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	pays, err := loadPayments(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	tot, err := claimcalc.Compute(c.Status, domainItems(items, c.Currency), livePayments(pays), c.WrittenOff)
	if err != nil {
		return nil, err
	}
	out := &ClaimDTO{ClaimSummaryDTO: s.summaryDTO(c, len(items), tot, s.today(u.Loc)), Notes: c.Notes, Items: []ClaimItemDTO{},
		Payments: []ClaimPaymentDTO{}, Timeline: []ClaimEventDTO{}}
	for _, it := range items {
		d := ClaimItemDTO{ID: it.ID, TransactionID: it.TransactionID, SpentOn: dateStr(it.SpentOn), Description: it.Description,
			MerchantName: it.Merchant, Category: it.Category, ExpenseAmount: apitypes.M(it.ExpenseMinor, it.ExpenseCurrency), FXRate: it.Rate,
			ClaimAmount: apitypes.M(it.ClaimMinor, c.Currency), Decision: it.Decision, RejectedTo: it.RejectedTo,
			Reimbursed: apitypes.M(it.Reimbursed, c.Currency), ReimbursedExpense: apitypes.M(it.ReimbursedExpense, it.ExpenseCurrency),
			Released: it.ReleasedAt != nil, HasReceipt: it.HasReceipt}
		if it.Approved != nil && it.Decision == claimcalc.DecisionApproved {
			a := apitypes.M(*it.Approved, c.Currency)
			d.ApprovedAmount = &a
		}
		if it.Rate != nil {
			if conv, err := claimcalc.ItemAmount(it.ExpenseMinor, it.ExpenseCurrency, c.Currency, *it.Rate); err == nil {
				d.RoundingDelta = &conv.RoundingDelta
			}
		}
		out.Items = append(out.Items, d)
	}
	for _, p := range pays {
		d := ClaimPaymentDTO{ID: p.ID, TransactionID: p.TransactionID, Amount: apitypes.M(p.Amount, c.Currency), OtherIncome: apitypes.M(p.Other, c.Currency),
			ReceivedOn: dateStr(p.ReceivedOn), Origin: p.Origin, Note: p.Note, Removed: p.RemovedAt != nil, RemovedAt: p.RemovedAt, CreatedAt: p.CreatedAt}
		if p.TxAmount != nil {
			a := apitypes.M(*p.TxAmount, c.Currency)
			d.TransactionAmount = &a
		}
		out.Payments = append(out.Payments, d)
	}
	rows, err := tx.Query(ctx, `select kind, from_status, to_status, on_date, ref_id, at from reimbursement_claim_events where claim_id = $1
		order by at, id limit 500`, c.ID)
	if err != nil {
		return nil, err
	}
	out.Timeline, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimEventDTO, error) {
		var e ClaimEventDTO
		var on *time.Time
		err := r.Scan(&e.Kind, &e.FromStatus, &e.ToStatus, &on, &e.RefID, &e.At)
		e.OnDate = datePtr(on)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	if out.Timeline == nil {
		out.Timeline = []ClaimEventDTO{}
	}
	if out.Packs, err = loadPacks(ctx, tx, c.ID, s.now()); err != nil {
		return nil, err
	}
	out.Actions = actions(c.Status, len(items), tot)
	return out, nil
}

// actions lists what may be done with a claim now.
func actions(status string, items int, t claimcalc.Totals) []string {
	out := []string{}
	if status != claimcalc.StatusCancelled {
		out = append(out, ActEdit)
	}
	switch status {
	case claimcalc.StatusDraft:
		out = append(out, ActAddItems)
		if items > 0 {
			out = append(out, ActRemoveItems, ActSubmit)
		}
		out = append(out, ActCancel)
	case claimcalc.StatusSubmitted:
		out = append(out, ActApprove, ActCancel)
	case claimcalc.StatusApproved:
		out = append(out, ActRecordPayment, ActClose)
		if t.Paid == 0 {
			out = append(out, ActCancel)
		}
	case claimcalc.StatusPaid:
		out = append(out, ActClose)
	}
	if items > 0 {
		out = append(out, ActExport)
	}
	return out
}

// ---------------------------------------------------------------- reads

// ClaimListFilter selects claims.
type ClaimListFilter struct {
	View    string `query:"view" enum:"open,submitted,paid,cancelled,all," default:"all" doc:"open: drafts; submitted: submitted and approved (waiting for money); paid: paid and closed; cancelled"`
	PayerID string `query:"payer_id"`
	Cursor  string `query:"cursor" maxLength:"512"`
	Limit   int    `query:"limit" minimum:"1" maximum:"100" default:"50"`
}

type listCursor struct {
	C  time.Time `json:"c"`
	ID uuid.UUID `json:"i"`
}

// viewWhere is the condition of a ClaimListFilter view ("" for all).
func viewWhere(view string) string {
	switch view {
	case "open":
		return "c.status = 'draft'"
	case "submitted":
		return "c.status in ('submitted','approved')"
	case "paid":
		return "c.status in ('paid','closed')"
	case "cancelled":
		return "c.status = 'cancelled'"
	}
	return ""
}

// CountInTx counts the claims GET /claims lists for uid in a view (every
// page, any payer), inside tx (their RLS transaction). The Weekly Review's
// "draft claims" task links to /claims, whose default view is open (drafts).
func CountInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, view string) (int, error) {
	q := `select count(*)` + claimFrom + ` where c.user_id = $1`
	if v := viewWhere(view); v != "" {
		q += " and " + v
	}
	var n int
	err := tx.QueryRow(ctx, q, uid).Scan(&n)
	return n, err
}

// List lists the caller's claims, newest first.
func (s *Service) List(ctx context.Context, f ClaimListFilter) ([]ClaimSummaryDTO, string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, "", err
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"c.user_id = $1"}
	args := []any{uid}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, replaceArg(cond, len(args)))
	}
	if v := viewWhere(f.View); v != "" {
		where = append(where, v)
	}
	if f.PayerID != "" {
		id, err := uuid.Parse(f.PayerID)
		if err != nil {
			return nil, "", apperr.FieldError("query.payer_id", "Invalid payer.")
		}
		add("c.payer_id = $?", id)
	}
	if f.Cursor != "" {
		var cur listCursor
		if err := httpx.DecodeCursor(f.Cursor, &cur); err != nil {
			return nil, "", err
		}
		args = append(args, cur.C, cur.ID)
		where = append(where, "(c.created_at, c.id) < ($"+itoa(len(args)-1)+", $"+itoa(len(args))+")")
	}
	out := []ClaimSummaryDTO{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		args = append(args, f.Limit+1)
		rows, err := tx.Query(ctx, `select `+claimCols+`, `+claimSums+claimFrom+` where `+joinAnd(where)+
			` order by c.created_at desc, c.id desc limit $`+itoa(len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n int
			var sums claimcalc.Sums
			c, err := scanClaim(rows, &n, &sums.Claimed, &sums.Approved, &sums.Rejected, &sums.Paid, &sums.OtherIncome)
			if err != nil {
				return err
			}
			sums.WrittenOff = c.WrittenOff
			t, err := claimcalc.FromSums(c.Status, sums)
			if err != nil {
				return err
			}
			out = append(out, s.summaryDTO(c, n, t, today))
		}
		return rows.Err()
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	if len(out) > f.Limit {
		last := out[f.Limit-1]
		next, _ = httpx.EncodeCursor(listCursor{C: last.CreatedAt, ID: last.ID})
		out = out[:f.Limit]
	}
	return out, next, nil
}

// Get returns one of the caller's claims (404 for anyone else's).
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*ClaimDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *ClaimDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadClaim(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, c)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// change runs a versioned change of one claim and answers its detail.
func (s *Service) change(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error) (*ClaimDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *ClaimDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := lockForChange(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if err := fn(tx, uid, c); err != nil {
			return err
		}
		if err := bump(ctx, tx, id); err != nil {
			return err
		}
		if c, err = loadClaim(ctx, tx, uid, id, false); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, c)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// ---------------------------------------------------------------- create and edit

// ClaimItemInput adds one expense to a claim.
type ClaimItemInput struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	FXRate        string    `json:"fx_rate,omitempty" maxLength:"40" doc:"Claim-currency units per one unit of the expense currency (for example 83.25); required for an expense in another currency, refused in the claim currency"`
}

// ClaimFXRateInput is a rate for every added expense in a currency without its
// own fx_rate.
type ClaimFXRateInput struct {
	Currency string `json:"currency" pattern:"^[A-Z]{3}$"`
	Rate     string `json:"rate" maxLength:"40"`
}

// ClaimRangeInput adds every unclaimed reimbursable expense of the claim's payer
// dated in a range.
type ClaimRangeInput struct {
	From string `json:"from" doc:"YYYY-MM-DD"`
	To   string `json:"to" doc:"YYYY-MM-DD"`
}

// ClaimInput creates a claim (idempotent per key).
type ClaimInput struct {
	Title          string             `json:"title" minLength:"1" maxLength:"120"`
	PayerID        *uuid.UUID         `json:"payer_id,omitempty"`
	PayerName      string             `json:"payer_name,omitempty" maxLength:"80" doc:"Or a payer name: found case-insensitively, or created"`
	Currency       string             `json:"currency" pattern:"^[A-Z]{3}$" doc:"The currency the payer pays the claim in"`
	PeriodFrom     string             `json:"period_from,omitempty"`
	PeriodTo       string             `json:"period_to,omitempty"`
	ReferenceLabel string             `json:"reference_label,omitempty" maxLength:"40"`
	Notes          string             `json:"notes,omitempty" maxLength:"2000"`
	Items          []ClaimItemInput   `json:"items,omitempty" maxItems:"500" doc:"Expenses chosen by hand"`
	Range          *ClaimRangeInput   `json:"range,omitempty" doc:"Also add every unclaimed reimbursable expense for the payer dated in this range"`
	FXRates        []ClaimFXRateInput `json:"fx_rates,omitempty" maxItems:"50"`
}

// ClaimPatch edits a claim (versioned). The payer and currency change only
// in a draft without expenses.
type ClaimPatch struct {
	Version        int32      `json:"version" minimum:"1"`
	Title          *string    `json:"title,omitempty" maxLength:"120"`
	Notes          *string    `json:"notes,omitempty" maxLength:"2000"`
	ReferenceLabel *string    `json:"reference_label,omitempty" maxLength:"40"`
	PeriodFrom     *string    `json:"period_from,omitempty"`
	PeriodTo       *string    `json:"period_to,omitempty"`
	ClearPeriod    bool       `json:"clear_period,omitempty"`
	PayerID        *uuid.UUID `json:"payer_id,omitempty"`
	PayerName      *string    `json:"payer_name,omitempty" maxLength:"80"`
	Currency       *string    `json:"currency,omitempty" pattern:"^[A-Z]{3}$"`
}

// ClaimItemsInput adds expenses to a draft (versioned).
type ClaimItemsInput struct {
	Version int32              `json:"version" minimum:"1"`
	Items   []ClaimItemInput   `json:"items,omitempty" maxItems:"500"`
	Range   *ClaimRangeInput   `json:"range,omitempty"`
	FXRates []ClaimFXRateInput `json:"fx_rates,omitempty" maxItems:"50"`
}

func period(fromS, toS string) (from, to *time.Time, err error) {
	if fromS != "" {
		d, err := parseDate("body.period_from", fromS)
		if err != nil {
			return nil, nil, err
		}
		from = &d
	}
	if toS != "" {
		d, err := parseDate("body.period_to", toS)
		if err != nil {
			return nil, nil, err
		}
		to = &d
	}
	if from != nil && to != nil && to.Before(*from) {
		return nil, nil, apperr.FieldError("body.period_to", "The period ends before it starts.")
	}
	return from, to, nil
}

// Create creates a draft claim, optionally with expenses.
func (s *Service) Create(ctx context.Context, key string, in ClaimInput) (*ClaimDTO, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	title, err := requiredText("body.title", in.Title, 120)
	if err != nil {
		return nil, false, err
	}
	notes, err := cleanText("body.notes", in.Notes, 2000)
	if err != nil {
		return nil, false, err
	}
	ref, err := cleanText("body.reference_label", in.ReferenceLabel, 40)
	if err != nil {
		return nil, false, err
	}
	if !claimcalc.ValidCurrency(in.Currency) {
		return nil, false, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	from, to, err := period(in.PeriodFrom, in.PeriodTo)
	if err != nil {
		return nil, false, err
	}
	rates, err := rateMap(in.FXRates)
	if err != nil {
		return nil, false, err
	}
	var out ClaimDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "claims.create", in, func() (ClaimDTO, error) {
			if err := caps.Check(ctx, tx, uid, "claims", openClaimsQ, caps.OpenClaims); err != nil {
				return ClaimDTO{}, err
			}
			payerID, err := s.resolvePayer(ctx, tx, uid, in.PayerID, in.PayerName, "body.payer_name")
			if err != nil {
				return ClaimDTO{}, err
			}
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `insert into reimbursement_claims (user_id, payer_id, title, currency, period_from, period_to, reference_label, notes)
				values ($1,$2,$3,$4,$5,$6,$7,$8) returning id`, uid, payerID, title, in.Currency, from, to, ref, notes).Scan(&id); err != nil {
				return ClaimDTO{}, err
			}
			if err := event(ctx, tx, uid, id, "created", "", claimcalc.StatusDraft, nil, nil); err != nil {
				return ClaimDTO{}, err
			}
			if err := s.audit(ctx, tx, uid, "reimbursement_claim", id, "created", map[string]any{"payer_id": payerID, "currency": in.Currency}); err != nil {
				return ClaimDTO{}, err
			}
			c, err := loadClaim(ctx, tx, uid, id, true)
			if err != nil {
				return ClaimDTO{}, err
			}
			if len(in.Items) > 0 || in.Range != nil {
				if err := s.addItems(ctx, tx, uid, c, in.Items, in.Range, rates); err != nil {
					return ClaimDTO{}, err
				}
			}
			d, err := s.detail(ctx, tx, uid, c)
			if err != nil {
				return ClaimDTO{}, err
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

func rateMap(in []ClaimFXRateInput) (map[string]string, error) {
	out := map[string]string{}
	for _, r := range in {
		if !currency.Valid(r.Currency) {
			return nil, apperr.FieldError("body.fx_rates", "Unsupported currency.")
		}
		rt, err := money.ParseRate(r.Rate)
		if err != nil {
			return nil, apperr.FieldError("body.fx_rates", "Enter each rate as a positive decimal number.")
		}
		out[r.Currency] = money.FormatRate(rt)
	}
	return out, nil
}

// Update edits a claim's descriptive fields (versioned).
func (s *Service) Update(ctx context.Context, id uuid.UUID, p ClaimPatch) (*ClaimDTO, error) {
	return s.change(ctx, id, p.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if c.Status == claimcalc.StatusCancelled {
			return errTransition(c.Status, "edited")
		}
		title, notes, ref := c.Title, c.Notes, c.Reference
		from, to := c.PeriodFrom, c.PeriodTo
		payerID, cur := c.PayerID, c.Currency
		changes := map[string]any{}
		var err error
		if p.Title != nil {
			if title, err = requiredText("body.title", *p.Title, 120); err != nil {
				return err
			}
			changes["title"] = true
		}
		if p.Notes != nil {
			if notes, err = cleanText("body.notes", *p.Notes, 2000); err != nil {
				return err
			}
			changes["notes"] = true
		}
		if p.ReferenceLabel != nil {
			if ref, err = cleanText("body.reference_label", *p.ReferenceLabel, 40); err != nil {
				return err
			}
			changes["reference_label"] = true
		}
		switch {
		case p.ClearPeriod:
			from, to = nil, nil
			changes["period"] = true
		case p.PeriodFrom != nil || p.PeriodTo != nil:
			fs, ts := "", ""
			if p.PeriodFrom != nil {
				fs = *p.PeriodFrom
			} else if from != nil {
				fs = dateStr(*from)
			}
			if p.PeriodTo != nil {
				ts = *p.PeriodTo
			} else if to != nil {
				ts = dateStr(*to)
			}
			if from, to, err = period(fs, ts); err != nil {
				return err
			}
			changes["period"] = true
		}
		if p.PayerID != nil || p.PayerName != nil || p.Currency != nil {
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from reimbursement_claim_items where claim_id = $1`, c.ID).Scan(&n); err != nil {
				return err
			}
			if c.Status != claimcalc.StatusDraft || n > 0 {
				return apperr.Rule("claim_has_items", "The payer and currency change only in a draft without expenses.", nil)
			}
			if p.PayerID != nil || p.PayerName != nil {
				name := ""
				if p.PayerName != nil {
					name = *p.PayerName
				}
				if payerID, err = s.resolvePayer(ctx, tx, uid, p.PayerID, name, "body.payer_name"); err != nil {
					return err
				}
				changes["payer_id"] = payerID
			}
			if p.Currency != nil {
				if !claimcalc.ValidCurrency(*p.Currency) {
					return apperr.FieldError("body.currency", "Unsupported currency.")
				}
				cur, changes["currency"] = *p.Currency, *p.Currency
			}
		}
		if len(changes) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `update reimbursement_claims set title = $2, notes = $3, reference_label = $4, period_from = $5, period_to = $6,
			payer_id = $7, currency = $8 where id = $1`, c.ID, title, notes, ref, from, to, payerID, cur); err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "edited", "", "", nil, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "updated", changes)
	})
}

// AddItems adds expenses to a draft (versioned): chosen by hand and/or
// every unclaimed reimbursable expense for the payer in a range.
func (s *Service) AddItems(ctx context.Context, id uuid.UUID, in ClaimItemsInput) (*ClaimDTO, error) {
	rates, err := rateMap(in.FXRates)
	if err != nil {
		return nil, err
	}
	if len(in.Items) == 0 && in.Range == nil {
		return nil, apperr.FieldError("body.items", "Choose expenses or a date range.")
	}
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		return s.addItems(ctx, tx, uid, c, in.Items, in.Range, rates)
	})
}

// addItems adds expenses to a draft claim: each must be the caller's
// posted expense with something claimable, marked for the claim's payer or
// not marked yet (it is marked then), and in no other live claim. An
// expense in another currency needs a rate (its own, or the request's for
// that currency): the claim amount is converted and the rate stored.
func (s *Service) addItems(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c *claimRow, items []ClaimItemInput, rng *ClaimRangeInput, rates map[string]string) error {
	if c.Status != claimcalc.StatusDraft {
		return errNotDraft(c.Status)
	}
	type want struct {
		id   uuid.UUID
		rate string
	}
	var list []want
	seen := map[uuid.UUID]bool{}
	for _, it := range items {
		if !seen[it.TransactionID] {
			seen[it.TransactionID] = true
			list = append(list, want{it.TransactionID, strings.TrimSpace(it.FXRate)})
		}
	}
	if rng != nil {
		from, err := parseDate("body.range.from", rng.From)
		if err != nil {
			return err
		}
		to, err := parseDate("body.range.to", rng.To)
		if err != nil {
			return err
		}
		if to.Before(from) {
			return apperr.FieldError("body.range.to", "The range ends before it starts.")
		}
		rows, err := tx.Query(ctx, `select re.transaction_id from reimbursable_expenses re join transactions t on t.id = re.transaction_id
			where re.user_id = $1 and re.payer_id = $2 and re.status = 'open' and t.deleted_at is null and t.status = 'posted' and t.type = 'expense'
			and t.local_date between $3 and $4
			and not exists (select 1 from reimbursement_claim_items ci where ci.transaction_id = re.transaction_id and ci.released_at is null)
			order by t.local_date, t.created_at, t.id limit $5`, uid, c.PayerID, from, to, maxItemsPerClaim+1)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				list = append(list, want{id: id})
			}
		}
	}
	if len(list) == 0 {
		return apperr.Rule("claim_nothing_to_add", "There are no unclaimed reimbursable expenses for this payer in that range.", nil)
	}
	var n, pos int
	if err := tx.QueryRow(ctx, `select count(*), coalesce(max(position), 0) from reimbursement_claim_items where claim_id = $1`, c.ID).Scan(&n, &pos); err != nil {
		return err
	}
	if n+len(list) > maxItemsPerClaim {
		return apperr.Rule("claim_too_many_items", "A claim can hold up to 500 expenses.", map[string]string{"max": itoa(maxItemsPerClaim)})
	}
	for _, w := range list {
		e, err := markable(ctx, tx, uid, w.id)
		if err != nil {
			return err
		}
		claimable, err := claimcalc.Claimable(e.AmountMinor, e.RefundedMinor)
		if err != nil {
			return errNotExpense(w.id)
		}
		live, err := liveItemOf(ctx, tx, w.id)
		if err != nil {
			return err
		}
		if live != nil {
			return errInClaim(w.id)
		}
		var payer uuid.UUID
		err = tx.QueryRow(ctx, `select payer_id from reimbursable_expenses where transaction_id = $1`, w.id).Scan(&payer)
		switch {
		case database.IsNoRows(err):
			if _, err := s.markInTx(ctx, tx, uid, w.id, c.PayerID, SourceClaim, nil); err != nil {
				return err
			}
		case err != nil:
			return err
		case payer != c.PayerID:
			return apperr.Rule("payer_mismatch", "This expense is marked reimbursable for another payer. Change its payer first.",
				map[string]string{"transaction_id": w.id.String()})
		default:
			// A written-off expense is opened again by claiming it.
			if _, err := s.markInTx(ctx, tx, uid, w.id, c.PayerID, SourceClaim, nil); err != nil {
				return err
			}
		}
		rate := w.rate
		if rate == "" && e.Currency != c.Currency {
			rate = rates[e.Currency]
		}
		conv, err := claimcalc.ItemAmount(claimable, e.Currency, c.Currency, rate)
		switch {
		case errors.Is(err, claimcalc.ErrRateRequired):
			return apperr.Rule("fx_rate_required", "An expense in another currency needs the exchange rate the claim uses.",
				map[string]string{"transaction_id": w.id.String(), "currency": e.Currency, "claim_currency": c.Currency})
		case errors.Is(err, claimcalc.ErrRateNotAllowed):
			return apperr.FieldError("body.items", "An expense in the claim's currency takes no exchange rate.")
		case errors.Is(err, claimcalc.ErrRate):
			return apperr.FieldError("body.items", "Enter the exchange rate as a positive decimal number.")
		case err != nil:
			return errNotExpense(w.id)
		}
		pos++
		var rateArg *string
		if conv.Rate != "" {
			rateArg = &conv.Rate
		}
		var itemID uuid.UUID
		err = tx.QueryRow(ctx, `insert into reimbursement_claim_items (claim_id, user_id, transaction_id, position, spent_on, expense_amount_minor,
			expense_currency, fx_rate, claim_amount_minor) values ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9) returning id`,
			c.ID, uid, w.id, pos, claimcalc.Day(e.LocalDate), claimable, e.Currency, rateArg, conv.ClaimMinor).Scan(&itemID)
		if database.IsUniqueViolation(err, "reimbursement_claim_items_live_key") {
			return errInClaim(w.id)
		}
		if err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "item_added", "", "", nil, &itemID); err != nil {
			return err
		}
	}
	return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "items_added", map[string]any{"count": len(list)})
}

// RemoveItem takes an expense out of a draft (versioned). The expense stays
// marked reimbursable, back among the payer's unclaimed expenses.
func (s *Service) RemoveItem(ctx context.Context, id, itemID uuid.UUID, version int32) (*ClaimDTO, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if c.Status != claimcalc.StatusDraft {
			return errNotDraft(c.Status)
		}
		tag, err := tx.Exec(ctx, `delete from reimbursement_claim_items where id = $1 and claim_id = $2`, itemID, c.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("claim item")
		}
		if err := event(ctx, tx, uid, c.ID, "item_removed", "", "", nil, &itemID); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "item_removed", map[string]any{"item_id": itemID})
	})
}

// ---------------------------------------------------------------- status

// ClaimSubmitInput submits a draft (versioned).
type ClaimSubmitInput struct {
	Version     int32  `json:"version" minimum:"1"`
	SubmittedOn string `json:"submitted_on,omitempty" doc:"YYYY-MM-DD (default today); not in the future"`
}

// dayOr parses an optional date (default today), never after today.
func (s *Service) dayOr(ctx context.Context, tx pgx.Tx, uid uuid.UUID, field, v string) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	today := s.today(u.Loc)
	if v == "" {
		return today, nil
	}
	d, err := parseDate(field, v)
	if err != nil {
		return time.Time{}, err
	}
	if d.After(today) {
		return time.Time{}, apperr.FieldError(field, "This date is in the future.")
	}
	return d, nil
}

// Submit moves a draft with expenses to submitted.
func (s *Service) Submit(ctx context.Context, id uuid.UUID, in ClaimSubmitInput) (*ClaimDTO, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if !claimcalc.CanTransition(c.Status, claimcalc.StatusSubmitted) {
			return errTransition(c.Status, claimcalc.StatusSubmitted)
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from reimbursement_claim_items where claim_id = $1`, c.ID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return apperr.Rule("claim_empty", "Add at least one expense before submitting the claim.", nil)
		}
		on, err := s.dayOr(ctx, tx, uid, "body.submitted_on", in.SubmittedOn)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'submitted', submitted_on = $2 where id = $1`, c.ID, on); err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "submitted", c.Status, claimcalc.StatusSubmitted, &on, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "submitted", map[string]any{"submitted_on": dateStr(on)})
	})
}

// ClaimItemDecision approves or rejects one item.
type ClaimItemDecision struct {
	ItemID         uuid.UUID `json:"item_id"`
	Decision       string    `json:"decision" enum:"approved,rejected"`
	ApprovedAmount string    `json:"approved_amount,omitempty" doc:"Approved: the amount approved in the claim currency (default its full claim amount; at most that)"`
	RejectedTo     string    `json:"rejected_to,omitempty" enum:"not_claimed,written_off" doc:"Rejected: back among the payer's unclaimed expenses (default), or written off (it stays personal spending)"`
}

// ClaimApproveInput records the payer's approval (versioned).
type ClaimApproveInput struct {
	Version    int32               `json:"version" minimum:"1"`
	ApprovedOn string              `json:"approved_on,omitempty" doc:"YYYY-MM-DD (default today); not before submission or in the future"`
	Items      []ClaimItemDecision `json:"items,omitempty" maxItems:"500" doc:"Items not listed are approved in full"`
}

// Approve records per-item approved amounts. Rejected items leave the
// claim (back to not claimed, or written off). With nothing approved the
// claim closes at once.
func (s *Service) Approve(ctx context.Context, id uuid.UUID, in ClaimApproveInput) (*ClaimDTO, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if !claimcalc.CanTransition(c.Status, claimcalc.StatusApproved) {
			return errTransition(c.Status, claimcalc.StatusApproved)
		}
		on, err := s.dayOr(ctx, tx, uid, "body.approved_on", in.ApprovedOn)
		if err != nil {
			return err
		}
		if c.SubmittedOn != nil && on.Before(*c.SubmittedOn) {
			return apperr.FieldError("body.approved_on", "The claim was approved before it was submitted.")
		}
		items, err := loadItems(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		byID := map[uuid.UUID]ClaimItemDecision{}
		for _, d := range in.Items {
			byID[d.ItemID] = d
		}
		known := map[uuid.UUID]bool{}
		var approvedTotal int64
		for _, it := range items {
			known[it.ID] = true
			d, ok := byID[it.ID]
			if !ok {
				d = ClaimItemDecision{ItemID: it.ID, Decision: claimcalc.DecisionApproved}
			}
			switch d.Decision {
			case claimcalc.DecisionApproved:
				amt := it.ClaimMinor
				if d.ApprovedAmount != "" {
					if amt, err = money.Parse(d.ApprovedAmount, c.Currency, money.ParseOptions{}); err != nil {
						return apperr.FieldError("body.items", "Enter each approved amount as a positive amount in "+c.Currency+".")
					}
				}
				switch err := claimcalc.CheckApproved(it.ClaimMinor, amt); {
				case errors.Is(err, claimcalc.ErrApprovedTooHigh):
					return apperr.Rule("approved_above_claimed", "An approved amount cannot be more than the item's claim amount.",
						map[string]string{"item_id": it.ID.String(), "max": money.Format(it.ClaimMinor, c.Currency), "currency": c.Currency})
				case err != nil:
					return apperr.FieldError("body.items", "An approved item needs an amount above zero; reject it instead.")
				}
				approvedTotal += amt
				if _, err := tx.Exec(ctx, `update reimbursement_claim_items set decision = 'approved', approved_minor = $2 where id = $1`, it.ID, amt); err != nil {
					return err
				}
			case claimcalc.DecisionRejected:
				to := d.RejectedTo
				if to == "" {
					to = claimcalc.RejectedNotClaimed
				}
				if _, err := tx.Exec(ctx, `update reimbursement_claim_items set decision = 'rejected', approved_minor = null, rejected_to = $2,
					released_at = now() where id = $1`, it.ID, to); err != nil {
					return err
				}
				if to == claimcalc.RejectedWrittenOff && it.TransactionID != nil {
					if _, err := tx.Exec(ctx, `update reimbursable_expenses set status = 'written_off', written_off_at = now(), written_off_claim_id = $2
						where transaction_id = $1`, *it.TransactionID, c.ID); err != nil {
						return err
					}
				}
			default:
				return apperr.FieldError("body.items", "Choose approved or rejected for each item.")
			}
		}
		for itemID := range byID {
			if !known[itemID] {
				return apperr.FieldError("body.items", "Choose items of this claim.")
			}
		}
		next := claimcalc.StatusApproved
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'approved', approved_on = $2 where id = $1`, c.ID, on); err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "approved", c.Status, next, &on, nil); err != nil {
			return err
		}
		if approvedTotal == 0 {
			// Nothing approved: nothing will be paid, so the claim closes.
			if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'closed', closed_on = $2 where id = $1`, c.ID, on); err != nil {
				return err
			}
			if err := event(ctx, tx, uid, c.ID, "closed", next, claimcalc.StatusClosed, &on, nil); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "approved", map[string]any{"approved_on": dateStr(on), "decisions": len(byID)})
	})
}

// ClaimCloseInput closes a claim (versioned).
type ClaimCloseInput struct {
	Version      int32  `json:"version" minimum:"1"`
	WriteOffRest bool   `json:"write_off_rest,omitempty" doc:"An approved claim not fully paid: stop expecting the rest (it is recorded as written off)"`
	ClosedOn     string `json:"closed_on,omitempty" doc:"YYYY-MM-DD (default today)"`
}

// Close closes a paid claim, or an approved one whose rest the person
// writes off (no longer owed).
func (s *Service) Close(ctx context.Context, id uuid.UUID, in ClaimCloseInput) (*ClaimDTO, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if !claimcalc.CanTransition(c.Status, claimcalc.StatusClosed) {
			return errTransition(c.Status, claimcalc.StatusClosed)
		}
		on, err := s.dayOr(ctx, tx, uid, "body.closed_on", in.ClosedOn)
		if err != nil {
			return err
		}
		var writtenOff int64
		if c.Status == claimcalc.StatusApproved {
			t, err := s.totals(ctx, tx, c)
			if err != nil {
				return err
			}
			if t.Outstanding > 0 && !in.WriteOffRest {
				return apperr.Rule("claim_not_fully_paid", "This claim still has money owed. Record the payment, or close it and write off the rest.",
					map[string]string{"outstanding": money.Format(t.Outstanding, c.Currency), "currency": c.Currency})
			}
			writtenOff = t.Outstanding
		}
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'closed', closed_on = $2, written_off_minor = $3 where id = $1`,
			c.ID, on, writtenOff); err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "closed", c.Status, claimcalc.StatusClosed, &on, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "closed", map[string]any{"written_off_minor": writtenOff})
	})
}

// ClaimVersionInput carries a claim's version.
type ClaimVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// Cancel cancels a claim that has no payments: its expenses go back among
// the payer's unclaimed expenses.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID, in ClaimVersionInput) (*ClaimDTO, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if !claimcalc.CanTransition(c.Status, claimcalc.StatusCancelled) {
			return errTransition(c.Status, claimcalc.StatusCancelled)
		}
		var paid bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from reimbursement_claim_payments where claim_id = $1 and removed_at is null)`, c.ID).Scan(&paid); err != nil {
			return err
		}
		if paid {
			return apperr.Rule("claim_has_payments", "Remove this claim's payments before cancelling it.", nil)
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		on := s.today(u.Loc)
		if _, err := tx.Exec(ctx, `update reimbursement_claim_items set released_at = now() where claim_id = $1 and released_at is null`, c.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'cancelled', cancelled_on = $2 where id = $1`, c.ID, on); err != nil {
			return err
		}
		if err := event(ctx, tx, uid, c.ID, "cancelled", c.Status, claimcalc.StatusCancelled, &on, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "cancelled", nil)
	})
}

// totals sums a claim from its stored items and live payments.
func (s *Service) totals(ctx context.Context, tx pgx.Tx, c *claimRow) (claimcalc.Totals, error) {
	items, err := loadItems(ctx, tx, c.ID)
	if err != nil {
		return claimcalc.Totals{}, err
	}
	pays, err := loadPayments(ctx, tx, c.ID)
	if err != nil {
		return claimcalc.Totals{}, err
	}
	return claimcalc.Compute(c.Status, domainItems(items, c.Currency), livePayments(pays), c.WrittenOff)
}

// sync shares a claim's payments between its approved items (claimcalc
// .Reimbursed), writes each item's reimbursed amounts and its expense's
// claim_reimbursed_minor (what leaves spending in the net view), and moves
// an approved claim to paid when payments reach the approved total (and a
// paid one back when they no longer do).
func (s *Service) sync(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
	items, err := loadItems(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	pays, err := loadPayments(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	live := livePayments(pays)
	var paid int64
	var last *time.Time
	for _, p := range pays {
		if p.RemovedAt == nil {
			paid += p.Amount
			if last == nil || p.ReceivedOn.After(*last) {
				d := p.ReceivedOn
				last = &d
			}
		}
	}
	dom := domainItems(items, c.Currency)
	claimShares, expShares, err := claimcalc.Reimbursed(dom, paid)
	if err != nil {
		return apperr.Internal(err)
	}
	for i, it := range items {
		if it.Reimbursed != claimShares[i] || it.ReimbursedExpense != expShares[i] {
			if _, err := tx.Exec(ctx, `update reimbursement_claim_items set reimbursed_minor = $2, reimbursed_expense_minor = $3 where id = $1`,
				it.ID, claimShares[i], expShares[i]); err != nil {
				return err
			}
		}
		if it.TransactionID != nil && it.ReleasedAt == nil {
			if err := finance.SetClaimReimbursedInTx(ctx, tx, uid, *it.TransactionID, expShares[i]); err != nil {
				return err
			}
		}
	}
	t, err := claimcalc.Compute(c.Status, dom, live, c.WrittenOff)
	if err != nil {
		return apperr.Internal(err)
	}
	switch {
	case c.Status == claimcalc.StatusApproved && t.Approved > 0 && t.Outstanding == 0:
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'paid', paid_on = $2 where id = $1`, c.ID, last); err != nil {
			return err
		}
		return event(ctx, tx, uid, c.ID, "paid", c.Status, claimcalc.StatusPaid, last, nil)
	case c.Status == claimcalc.StatusPaid && t.Outstanding > 0:
		if _, err := tx.Exec(ctx, `update reimbursement_claims set status = 'approved', paid_on = null where id = $1`, c.ID); err != nil {
			return err
		}
	}
	return nil
}
