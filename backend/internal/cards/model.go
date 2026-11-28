package cards

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
)

// ---------------------------------------------------------------- DTOs

// CardReminders are a card's reminder preferences.
type CardReminders struct {
	Due       bool `json:"due" doc:"\"A card payment is due in 3 days.\""`
	Statement bool `json:"statement" doc:"\"A card statement is ready to record.\""`
	Overdue   bool `json:"overdue" doc:"\"A card payment is overdue.\""`
}

// CardUtilization is outstanding ÷ credit limit.
type CardUtilization struct {
	Outstanding apitypes.Money `json:"outstanding" doc:"What the card account owes today (0 when nothing is owed)"`
	Limit       apitypes.Money `json:"limit"`
	BasisPoints int64          `json:"basis_points" doc:"outstanding × 10000 ÷ limit, rounded half up"`
	Percent     string         `json:"percent" doc:"basis_points as a percent with up to 2 decimals"`
	AboveNote   bool           `json:"above_note" doc:"Above 30 % (compared exactly): show the gentle note"`
	Formula     string         `json:"formula" doc:"How it is calculated"`
}

// CardInterestFree is "Spend today, pay by {date} — {n} days".
type CardInterestFree struct {
	PurchaseOn string `json:"purchase_on" doc:"Today in your time zone"`
	PayBy      string `json:"pay_by" doc:"The due date of the statement that will include a purchase made today (from the card's due day)"`
	Days       int    `json:"days"`
}

// CardNextDue is the next payment date to watch.
type CardNextDue struct {
	DueDate       string `json:"due_date"`
	StatementDate string `json:"statement_date" doc:"The statement it belongs to"`
	Status        string `json:"status" enum:"paid_in_full,minimum_paid,partially_paid,unpaid,overdue,paid_late,not_recorded"`
	Estimated     bool   `json:"estimated" doc:"True when no statement is recorded: the date comes from the card's due day"`
}

// Card is a managed card in the overview.
type Card struct {
	ID               uuid.UUID         `json:"id" doc:"The card's account ID"`
	Name             string            `json:"name"`
	Last4            *string           `json:"last4,omitempty" doc:"The last 4 digits, as a label only (the full number is never stored)"`
	InstitutionLabel *string           `json:"institution_label,omitempty"`
	Currency         string            `json:"currency"`
	AccountStatus    string            `json:"account_status" enum:"active,archived,closed"`
	StatementDay     *int16            `json:"statement_day,omitempty" doc:"Absent when the account has none: cycles cannot be computed (needs_cycle_days)"`
	PaymentDueDay    *int16            `json:"payment_due_day,omitempty"`
	NeedsCycleDays   bool              `json:"needs_cycle_days" doc:"Set the statement day and due day in card settings"`
	CreditLimit      *apitypes.Money   `json:"credit_limit,omitempty"`
	Balance          apitypes.Money    `json:"balance" doc:"The account's tracked balance (negative when money is owed)"`
	Utilization      *CardUtilization  `json:"utilization,omitempty" doc:"Absent without a credit limit"`
	NextDue          *CardNextDue      `json:"next_due,omitempty"`
	InterestFree     *CardInterestFree `json:"interest_free,omitempty"`
	APR              *string           `json:"apr,omitempty" doc:"Annual percentage rate as you entered it (for the debt-free planner)"`
	MinDuePercent    *string           `json:"min_due_percent,omitempty" doc:"Minimum-due rule: this percent of the balance… (for the debt-free planner; never used to estimate a statement)"`
	MinDueFloor      *apitypes.Money   `json:"min_due_floor,omitempty" doc:"…and at least this much"`
	Reminders        CardReminders     `json:"reminders"`
	Archived         bool              `json:"archived" doc:"No longer managed here (history kept)"`
	Version          int32             `json:"version"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// CardTxn is a transaction on the card, with how it counts.
type CardTxn struct {
	ID          uuid.UUID      `json:"id"`
	LocalDate   string         `json:"local_date"`
	Type        string         `json:"type"`
	Direction   string         `json:"direction" enum:"inflow,outflow"`
	Kind        string         `json:"kind" enum:"spend,credit,payment,not_counted" doc:"spend adds to the cycle total, credit subtracts, payment and not_counted never count"`
	Amount      apitypes.Money `json:"amount" doc:"As recorded (positive)"`
	Counted     apitypes.Money `json:"counted" doc:"What it adds to the cycle total: +amount, -amount or 0"`
	Description *string        `json:"description,omitempty"`
	Merchant    *string        `json:"merchant,omitempty"`
	FeeKind     *string        `json:"fee_kind,omitempty" enum:"finance_charge,late_fee,gst,annual_fee,other"`
	Status      string         `json:"status" enum:"posted,pending"`
}

// CardCycleTotals are Montra's figures for a cycle.
type CardCycleTotals struct {
	Spends   apitypes.Money `json:"spends"`
	Credits  apitypes.Money `json:"credits" doc:"Refunds and credits"`
	Total    apitypes.Money `json:"total" doc:"Montra's cycle total = spends - credits (payments are never counted)"`
	Payments apitypes.Money `json:"payments" doc:"Payments made to the card in the cycle (shown, not counted)"`
	Count    int            `json:"count" doc:"Transactions in the total"`
}

// CardCurrentCycle is the open (unbilled) cycle.
type CardCurrentCycle struct {
	Start        string          `json:"start"`
	End          string          `json:"end" doc:"The next statement date"`
	DueDate      string          `json:"due_date" doc:"Its due date, from the card's due day (an estimate until the statement is recorded)"`
	Unbilled     CardCycleTotals `json:"unbilled"`
	Transactions []CardTxn       `json:"transactions" doc:"Every transaction in the cycle so far, oldest first"`
}

// CardStatementView is a closed cycle: the recorded statement, or Montra's
// estimate when none is recorded.
type CardStatementView struct {
	CycleStart      string          `json:"cycle_start"`
	StatementDate   string          `json:"statement_date"`
	DueDate         string          `json:"due_date" doc:"From the statement; an estimate from the due day when not recorded"`
	Recorded        bool            `json:"recorded"`
	Estimated       bool            `json:"estimated" doc:"No statement recorded: the amount is Montra's cycle total (estimate — record your statement for exact figures); there is no minimum due and no status"`
	StatementID     *uuid.UUID      `json:"statement_id,omitempty"`
	StatementAmount *apitypes.Money `json:"statement_amount,omitempty"`
	MinimumDue      *apitypes.Money `json:"minimum_due,omitempty" doc:"Only as recorded from the statement; never estimated"`
	RewardPoints    *int64          `json:"reward_points,omitempty"`
	EstimateAmount  *apitypes.Money `json:"estimate_amount,omitempty" doc:"Not recorded: Montra's cycle total, labelled estimate"`
	Montra          CardCycleTotals `json:"montra"`
	Difference      *apitypes.Money `json:"difference,omitempty" doc:"statement_amount - Montra's total (recorded only); open the cycle comparison to see the transactions on each side"`
	PaidOnTime      apitypes.Money  `json:"paid_on_time" doc:"Payments after the statement date through the due date (what the status uses)"`
	PaidAfterDue    apitypes.Money  `json:"paid_after_due" doc:"Payments after the due date until the next statement date (late: they never make a statement paid in full or minimum paid, but once on-time and late payments reach the minimum due an overdue statement becomes paid_late)"`
	Remaining       *apitypes.Money `json:"remaining,omitempty" doc:"statement_amount - paid_on_time - paid_after_due, at least 0 (recorded only)"`
	Status          string          `json:"status" enum:"paid_in_full,minimum_paid,partially_paid,unpaid,overdue,paid_late,not_recorded"`
	Revision        *int32          `json:"revision,omitempty"`
	Version         *int32          `json:"version,omitempty"`
}

// CardFee is a transaction tagged as a card fee.
type CardFee struct {
	ID            uuid.UUID      `json:"id"`
	TransactionID uuid.UUID      `json:"transaction_id"`
	Kind          string         `json:"kind" enum:"finance_charge,late_fee,gst,annual_fee,other"`
	LocalDate     string         `json:"local_date"`
	Amount        apitypes.Money `json:"amount"`
	Description   *string        `json:"description,omitempty"`
}

// CardFeeKindTotal is one kind's total in a cycle.
type CardFeeKindTotal struct {
	Kind   string         `json:"kind" enum:"finance_charge,late_fee,gst,annual_fee,other"`
	Amount apitypes.Money `json:"amount"`
}

// CardCycleFees are the fees charged in one cycle.
type CardCycleFees struct {
	CycleStart    string             `json:"cycle_start"`
	StatementDate string             `json:"statement_date"`
	Total         apitypes.Money     `json:"total"`
	ByKind        []CardFeeKindTotal `json:"by_kind"`
	Fees          []CardFee          `json:"fees"`
}

// CardEMI is a purchase turned into a card EMI.
type CardEMI struct {
	ID            uuid.UUID      `json:"id"`
	TransactionID uuid.UUID      `json:"transaction_id"`
	LoanID        *uuid.UUID     `json:"loan_id,omitempty" doc:"The linked loan in Loans & EMI Planner"`
	Kind          string         `json:"kind" enum:"no_cost,standard"`
	TenureMonths  int16          `json:"tenure_months"`
	Amount        apitypes.Money `json:"amount" doc:"The purchase amount"`
	PurchaseOn    string         `json:"purchase_on"`
	Description   *string        `json:"description,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

// CardVoidedStatement is a voided statement, kept as history.
type CardVoidedStatement struct {
	ID            uuid.UUID `json:"id"`
	StatementDate string    `json:"statement_date"`
	VoidedAt      time.Time `json:"voided_at"`
}

// CardDetail is one card with its cycles.
type CardDetail struct {
	Card
	CurrentCycle  *CardCurrentCycle     `json:"current_cycle,omitempty" doc:"Absent until the statement and due days are set"`
	LastStatement *CardStatementView    `json:"last_statement,omitempty" doc:"The latest closed cycle (billed)"`
	Statements    []CardStatementView   `json:"statements" doc:"The last 12 closed cycles since the account opened, newest first (recorded or estimated), plus older recorded statements"`
	Fees          []CardCycleFees       `json:"fees" doc:"Fees per cycle (cycles with fees in the last 12 months), newest first"`
	EMIs          []CardEMI             `json:"emis"`
	Voided        []CardVoidedStatement `json:"voided_statements" doc:"Voided statements (newest first, at most 50); their history stays readable"`
	EMIAvailable  bool                  `json:"emi_available" doc:"False when card EMIs are not available on this server (hide the button)"`
}

// ---------------------------------------------------------------- rows

type cardRow struct {
	id           uuid.UUID
	name         string
	last4        *string
	institution  *string
	currency     string
	status       string
	statementDay *int16
	dueDay       *int16
	opened       time.Time
	limit        *int64
	balance      int64
	apr          *int32
	minPct       *int32
	minFloor     *int64
	remindDue    bool
	remindStmt   bool
	remindOver   bool
	archivedAt   *time.Time
	version      int32
	createdAt    time.Time
	updatedAt    time.Time
}

const cardSelect = `select a.id, a.name, a.masked_number, a.institution_label, a.currency, a.status, a.statement_day, a.payment_due_day, a.opening_date,
	a.credit_limit_minor, coalesce((select sum(l.amount_minor) from account_ledger_entries l where l.account_id = a.id), 0)::bigint,
	c.apr_ppm, c.min_due_percent_bp, c.min_due_floor_minor, c.remind_due, c.remind_statement, c.remind_overdue, c.archived_at,
	c.version, c.created_at, c.updated_at
	from credit_cards c join financial_accounts a on a.id = c.account_id`

func scanCard(r pgx.Row) (*cardRow, error) {
	var c cardRow
	err := r.Scan(&c.id, &c.name, &c.last4, &c.institution, &c.currency, &c.status, &c.statementDay, &c.dueDay, &c.opened, &c.limit, &c.balance,
		&c.apr, &c.minPct, &c.minFloor, &c.remindDue, &c.remindStmt, &c.remindOver, &c.archivedAt, &c.version, &c.createdAt, &c.updatedAt)
	return &c, err
}

func loadCard(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*cardRow, error) {
	q := cardSelect + ` where c.account_id = $1 and c.user_id = $2`
	if lock {
		q += ` for update of c`
	}
	c, err := scanCard(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("card")
	}
	return c, err
}

func (c *cardRow) days() (sd, dd int, ok bool) {
	if c.statementDay == nil || c.dueDay == nil {
		return 0, 0, false
	}
	return int(*c.statementDay), int(*c.dueDay), true
}

func (c *cardRow) outstanding() int64 {
	if c.balance < 0 {
		return -c.balance
	}
	return 0
}

type stmtRow struct {
	id         uuid.UUID
	cycleStart time.Time
	date       time.Time
	amount     int64
	minDue     int64
	dueDate    time.Time
	points     *int64
	revision   int32
	version    int32
}

func loadStatements(ctx context.Context, tx pgx.Tx, cardID uuid.UUID, from time.Time) (map[string]stmtRow, error) {
	rows, err := tx.Query(ctx, `select id, cycle_start, statement_date, statement_amount_minor, minimum_due_minor, due_date, reward_points,
		revision, version from card_statements where account_id = $1 and voided_at is null and statement_date >= $2`, cardID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]stmtRow{}
	for rows.Next() {
		var s stmtRow
		if err := rows.Scan(&s.id, &s.cycleStart, &s.date, &s.amount, &s.minDue, &s.dueDate, &s.points, &s.revision, &s.version); err != nil {
			return nil, err
		}
		s.cycleStart, s.date, s.dueDate = cardcycle.Day(s.cycleStart), cardcycle.Day(s.date), cardcycle.Day(s.dueDate)
		out[dateStr(s.date)] = s
	}
	return out, rows.Err()
}

type txnRow struct {
	CardTxn
	date   time.Time
	amount int64
	kind   string
}

// loadTxns reads the card's posted and pending transactions dated from..to.
func loadTxns(ctx context.Context, tx pgx.Tx, cardID uuid.UUID, cur string, from, to time.Time) ([]txnRow, error) {
	rows, err := tx.Query(ctx, `select t.id, t.local_date, t.type, t.direction, t.amount_minor, t.status, t.description, mer.name, f.kind
		from transactions t left join merchants mer on mer.id = t.merchant_id
		left join card_fees f on f.transaction_id = t.id and f.removed_at is null
		where t.account_id = $1 and t.deleted_at is null and t.status in ('posted','pending') and t.local_date between $2 and $3
		order by t.local_date, t.created_at, t.id`, cardID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []txnRow{}
	for rows.Next() {
		var r txnRow
		if err := rows.Scan(&r.ID, &r.date, &r.Type, &r.Direction, &r.amount, &r.Status, &r.Description, &r.Merchant, &r.FeeKind); err != nil {
			return nil, err
		}
		r.date = cardcycle.Day(r.date)
		r.LocalDate = dateStr(r.date)
		r.kind = cardcycle.Classify(r.Type, r.Direction)
		r.Kind = r.kind
		r.Amount = m(r.amount, cur)
		r.Counted = m(cardcycle.Signed(r.kind, r.amount), cur)
		out = append(out, r)
	}
	return out, rows.Err()
}

// within returns the transactions dated from..to (inclusive).
func within(txns []txnRow, from, to time.Time) []txnRow {
	var out []txnRow
	for _, t := range txns {
		if !t.date.Before(from) && !t.date.After(to) {
			out = append(out, t)
		}
	}
	return out
}

func totals(txns []txnRow, cur string) CardCycleTotals {
	items := make([]cardcycle.Item, len(txns))
	for i, t := range txns {
		items[i] = cardcycle.Item{Type: t.Type, Direction: t.Direction, Amount: t.amount}
	}
	s := cardcycle.Sum(items)
	return CardCycleTotals{Spends: m(s.Spends, cur), Credits: m(s.Credits, cur), Total: m(s.Total, cur), Payments: m(s.Payments, cur), Count: s.Counted}
}

func payments(txns []txnRow, after, through time.Time) int64 {
	var n int64
	for _, t := range txns {
		if t.kind == cardcycle.KindPayment && t.date.After(after) && !t.date.After(through) {
			n += t.amount
		}
	}
	return n
}

func dtos(txns []txnRow) []CardTxn {
	out := make([]CardTxn, 0, len(txns))
	for _, t := range txns {
		out = append(out, t.CardTxn)
	}
	return out
}

// view computes a closed cycle's view. txns must cover the cycle, and the
// days up to the next statement date for payments.
func view(c *cardRow, cy cardcycle.Cycle, st *stmtRow, txns []txnRow, today time.Time, dueDay, statementDay int) CardStatementView {
	cur := c.currency
	if st != nil {
		cy = cardcycle.Cycle{Start: st.cycleStart, End: st.date}
	}
	in := within(txns, cy.Start, cy.End)
	t := totals(in, cur)
	next := cardcycle.Next(cy, statementDay).End
	v := CardStatementView{CycleStart: dateStr(cy.Start), StatementDate: dateStr(cy.End), Montra: t}
	due := cardcycle.DueDate(cy.End, dueDay)
	if st != nil {
		due = st.dueDate
	}
	v.DueDate = dateStr(due)
	paid := payments(txns, cy.End, due)
	lateTo := next
	if lateTo.Before(due) {
		lateTo = due
	}
	late := payments(txns, due, lateTo)
	v.PaidOnTime = m(paid, cur)
	v.PaidAfterDue = m(late, cur)
	if st == nil {
		v.Estimated, v.Status = true, cardcycle.StatusNotRecorded
		v.EstimateAmount = ptr(t.Total)
		return v
	}
	v.Recorded = true
	v.StatementID, v.Revision, v.Version, v.RewardPoints = &st.id, &st.revision, &st.version, st.points
	v.StatementAmount, v.MinimumDue = ptr(m(st.amount, cur)), ptr(m(st.minDue, cur))
	v.Difference = ptr(m(st.amount-t.Total.AmountMinor, cur))
	rem := st.amount - paid - late
	if rem < 0 {
		rem = 0
	}
	v.Remaining = ptr(m(rem, cur))
	v.Status = cardcycle.Status(cardcycle.StatusInput{StatementAmount: st.amount, MinimumDue: st.minDue, DueDate: st.dueDate, Paid: paid,
		PaidLate: late, Today: today})
	return v
}

// ---------------------------------------------------------------- the card

func (s *Service) today(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (time.Time, error) {
	var tz string
	if err := tx.QueryRow(ctx, `select timezone from user_preferences where user_id = $1`, uid).Scan(&tz); err != nil {
		return time.Time{}, database.MapError(err)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return cardcycle.Today(s.now(), loc), nil
}

// cardDTO builds a card's overview, with its latest closed cycle when
// the statement and due days are set.
func (s *Service) cardDTO(ctx context.Context, tx pgx.Tx, c *cardRow, today time.Time) (Card, *CardStatementView, error) {
	cur := c.currency
	out := Card{ID: c.id, Name: c.name, Last4: c.last4, InstitutionLabel: c.institution, Currency: cur, AccountStatus: c.status,
		StatementDay: c.statementDay, PaymentDueDay: c.dueDay, CreditLimit: apitypes.MP(c.limit, cur), Balance: m(c.balance, cur),
		Reminders: CardReminders{Due: c.remindDue, Statement: c.remindStmt, Overdue: c.remindOver}, Archived: c.archivedAt != nil,
		Version: c.version, CreatedAt: c.createdAt, UpdatedAt: c.updatedAt}
	if c.apr != nil {
		out.APR = ptr(cardcycle.FormatDecimal(int64(*c.apr), 4))
	}
	if c.minPct != nil && c.minFloor != nil {
		out.MinDuePercent = ptr(cardcycle.FormatDecimal(int64(*c.minPct), 2))
		out.MinDueFloor = ptr(m(*c.minFloor, cur))
	}
	if c.limit != nil {
		bp, above, ok := cardcycle.Utilization(c.outstanding(), *c.limit)
		if ok {
			out.Utilization = &CardUtilization{Outstanding: m(c.outstanding(), cur), Limit: m(*c.limit, cur), BasisPoints: bp,
				Percent: cardcycle.PercentText(bp), AboveNote: above,
				Formula: "outstanding ÷ credit limit × 100 = " + m(c.outstanding(), cur).Amount + " ÷ " + m(*c.limit, cur).Amount +
					" × 100 = " + cardcycle.PercentText(bp) + " % (rounded half up to 2 decimals)"}
		}
	}
	sd, dd, ok := c.days()
	if !ok {
		out.NeedsCycleDays = true
		return out, nil, nil
	}
	payBy, n := cardcycle.InterestFree(today, sd, dd)
	out.InterestFree = &CardInterestFree{PurchaseOn: dateStr(today), PayBy: dateStr(payBy), Days: n}
	closed, open := cardcycle.LastClosed(today, sd)
	sts, err := loadStatements(ctx, tx, c.id, closed.End)
	if err != nil {
		return out, nil, err
	}
	txns, err := loadTxns(ctx, tx, c.id, cur, closed.Start, open.End.AddDate(0, 0, 31))
	if err != nil {
		return out, nil, err
	}
	var st *stmtRow
	if x, ok := sts[dateStr(closed.End)]; ok {
		st = &x
	}
	last := view(c, closed, st, txns, today, dd, sd)
	nothingBilled := last.Estimated && last.EstimateAmount != nil && last.EstimateAmount.AmountMinor <= 0
	if (last.Status != cardcycle.StatusPaidInFull && !nothingBilled && !mustDate(last.DueDate).Before(today)) || last.Status == cardcycle.StatusOverdue {
		out.NextDue = &CardNextDue{DueDate: last.DueDate, StatementDate: last.StatementDate, Status: last.Status, Estimated: last.Estimated}
	} else {
		out.NextDue = &CardNextDue{DueDate: dateStr(cardcycle.DueDate(open.End, dd)), StatementDate: dateStr(open.End),
			Status: cardcycle.StatusNotRecorded, Estimated: true}
	}
	return out, &last, nil
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// detail builds the card detail.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*CardDetail, error) {
	c, err := loadCard(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	today, err := s.today(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	card, last, err := s.cardDTO(ctx, tx, c, today)
	if err != nil {
		return nil, err
	}
	d := &CardDetail{Card: card, LastStatement: last, Statements: []CardStatementView{}, Fees: []CardCycleFees{}, EMIs: []CardEMI{},
		Voided:       []CardVoidedStatement{},
		EMIAvailable: s.EMI != nil}
	if sd, dd, ok := c.days(); ok {
		_, open := cardcycle.LastClosed(today, sd)
		cycles := []cardcycle.Cycle{}
		cy := open
		// The last 12 closed cycles, from the one the account opened in.
		opened := cardcycle.Day(c.opened)
		for i := 0; i < 12; i++ {
			cy = cardcycle.Previous(cy, sd)
			if cy.End.Before(opened) {
				break
			}
			cycles = append(cycles, cy)
		}
		oldest := cardcycle.Previous(open, sd)
		if len(cycles) > 0 {
			oldest = cycles[len(cycles)-1]
		}
		sts, err := loadStatements(ctx, tx, c.id, oldest.Start)
		if err != nil {
			return nil, err
		}
		from := oldest.Start
		for _, st := range sts {
			if st.cycleStart.Before(from) {
				from = st.cycleStart
			}
		}
		txns, err := loadTxns(ctx, tx, c.id, c.currency, from, open.End.AddDate(0, 0, 31))
		if err != nil {
			return nil, err
		}
		inOpen := within(txns, open.Start, open.End)
		d.CurrentCycle = &CardCurrentCycle{Start: dateStr(open.Start), End: dateStr(open.End), DueDate: dateStr(cardcycle.DueDate(open.End, dd)),
			Unbilled: totals(inOpen, c.currency), Transactions: dtos(inOpen)}
		seen := map[string]bool{}
		for _, cy := range cycles {
			key := dateStr(cy.End)
			var st *stmtRow
			if x, ok := sts[key]; ok {
				st = &x
			}
			seen[key] = true
			d.Statements = append(d.Statements, view(c, cy, st, txns, today, dd, sd))
		}
		for key, st := range sts {
			if !seen[key] && st.date.Before(open.Start) {
				x := st
				d.Statements = append(d.Statements, view(c, cardcycle.Cycle{Start: st.cycleStart, End: st.date}, &x, txns, today, dd, sd))
			}
		}
		sort.SliceStable(d.Statements, func(i, j int) bool { return d.Statements[i].StatementDate > d.Statements[j].StatementDate })
		if d.Fees, err = feesByCycle(ctx, tx, c, sd, today.AddDate(-1, 0, 0)); err != nil {
			return nil, err
		}
	}
	if d.EMIs, err = listEMIs(ctx, tx, c); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select id, statement_date, voided_at from card_statements where account_id = $1 and voided_at is not null
		order by voided_at desc limit 50`, c.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v CardVoidedStatement
		var date time.Time
		if err := rows.Scan(&v.ID, &date, &v.VoidedAt); err != nil {
			return nil, err
		}
		v.StatementDate = dateStr(date)
		d.Voided = append(d.Voided, v)
	}
	return d, rows.Err()
}

// ---------------------------------------------------------------- overview

// CardAccountOption is a credit-card account not managed here yet.
type CardAccountOption struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Last4         *string   `json:"last4,omitempty"`
	Currency      string    `json:"currency"`
	StatementDay  *int16    `json:"statement_day,omitempty"`
	PaymentDueDay *int16    `json:"payment_due_day,omitempty"`
}

// CardsOverview is the cards overview.
type CardsOverview struct {
	Cards             []Card              `json:"cards" doc:"Managed cards, in account order"`
	ArchivedCards     []Card              `json:"archived_cards" doc:"Cards no longer managed (history kept); restore with unarchive"`
	AvailableAccounts []CardAccountOption `json:"available_accounts" doc:"Your active credit-card accounts not managed here yet"`
	EMIAvailable      bool                `json:"emi_available" doc:"False when card EMIs are not available on this server (hide the button)"`
	MaxCards          int                 `json:"max_cards" doc:"Fair use: managed cards that are not archived"`
}

// Overview lists the caller's cards.
func (s *Service) Overview(ctx context.Context) (*CardsOverview, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	out := &CardsOverview{Cards: []Card{}, ArchivedCards: []Card{}, AvailableAccounts: []CardAccountOption{}, EMIAvailable: s.EMI != nil,
		MaxCards: caps.Cards}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.today(ctx, tx, uid)
		if err != nil {
			return err
		}
		list, err := listCards(ctx, tx, uid)
		if err != nil {
			return err
		}
		for _, c := range list {
			card, _, err := s.cardDTO(ctx, tx, c, today)
			if err != nil {
				return err
			}
			if card.Archived {
				out.ArchivedCards = append(out.ArchivedCards, card)
			} else {
				out.Cards = append(out.Cards, card)
			}
		}
		rows, err := tx.Query(ctx, `select a.id, a.name, a.masked_number, a.currency, a.statement_day, a.payment_due_day from financial_accounts a
			where a.user_id = $1 and a.account_type = 'credit_card' and a.status = 'active'
			  and not exists (select 1 from credit_cards c where c.account_id = a.id) order by a.display_order, a.created_at`, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o CardAccountOption
			if err := rows.Scan(&o.ID, &o.Name, &o.Last4, &o.Currency, &o.StatementDay, &o.PaymentDueDay); err != nil {
				return err
			}
			out.AvailableAccounts = append(out.AvailableAccounts, o)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

func listCards(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]*cardRow, error) {
	rows, err := tx.Query(ctx, cardSelect+` where c.user_id = $1 order by a.display_order, a.created_at`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*cardRow
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Get returns one card's detail.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*CardDetail, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	var d *CardDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		d, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return d, database.MapError(err)
}
