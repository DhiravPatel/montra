package loans

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// loanRow is a loans row with its account's name.
type loanRow struct {
	ID              uuid.UUID
	owner           uuid.UUID
	AccountID       uuid.UUID
	AccountName     string
	LenderLabel     string
	LenderRef       *string
	LoanType        string
	Currency        string
	Principal       int64
	RatePPM         int64
	StartOn         time.Time
	FirstDueOn      time.Time
	EMIDay          int
	Tenure          int
	EMIEntered      *int64
	Method          string
	Fee             *int64
	GST             *int64
	PaidThrough     int
	Notes           *string
	Status          string
	ClosedReason    *string
	ClosedAt        *time.Time
	ArchivedAt      *time.Time
	ScheduleVersion int
	LenderRevision  int
	Version         int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const loanCols = `l.id, l.user_id, l.account_id, a.name, l.lender_label, l.lender_ref, l.loan_type, l.currency, l.principal_minor,
	l.annual_rate_ppm, l.start_on, l.first_due_on, l.emi_day, l.tenure_months, l.emi_minor, l.method, l.processing_fee_minor, l.gst_minor,
	l.paid_through, l.notes, l.status, l.closed_reason, l.closed_at, l.archived_at, l.schedule_version, l.lender_revision, l.version,
	l.created_at, l.updated_at`

const loanFrom = ` from loans l join financial_accounts a on a.id = l.account_id`

func scanLoan(r pgx.Row) (*loanRow, error) {
	var x loanRow
	var rate int32
	var day, tenure, paid int16
	if err := r.Scan(&x.ID, &x.owner, &x.AccountID, &x.AccountName, &x.LenderLabel, &x.LenderRef, &x.LoanType, &x.Currency, &x.Principal,
		&rate, &x.StartOn, &x.FirstDueOn, &day, &tenure, &x.EMIEntered, &x.Method, &x.Fee, &x.GST, &paid, &x.Notes, &x.Status,
		&x.ClosedReason, &x.ClosedAt, &x.ArchivedAt, &x.ScheduleVersion, &x.LenderRevision, &x.Version, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return nil, err
	}
	x.RatePPM, x.EMIDay, x.Tenure, x.PaidThrough = int64(rate), int(day), int(tenure), int(paid)
	x.StartOn, x.FirstDueOn = loancalc.Day(x.StartOn), loancalc.Day(x.FirstDueOn)
	return &x, nil
}

// load reads one of the caller's loans (404 for anyone else's).
func load(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*loanRow, error) {
	q := `select ` + loanCols + loanFrom + ` where l.id = $1 and l.user_id = $2`
	if lock {
		q += ` for update of l`
	}
	x, err := scanLoan(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("loan")
	}
	return x, err
}

// lockLoan loads a loan for a change, checks its version and that it may change.
func lockLoan(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (*loanRow, error) {
	l, err := load(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if version != l.Version {
		return nil, apperr.VersionConflict()
	}
	if l.ArchivedAt != nil {
		return nil, errArchived()
	}
	return l, nil
}

func errArchived() error {
	return apperr.Rule("loan_archived", "This loan is archived. Restore it to change it; its history is kept.", nil)
}

func errClosed() error {
	return apperr.Rule("loan_closed", "This loan is closed. Void its foreclosure or restore a payment to change it.", nil)
}

func errNotSupported(reason string) error {
	return apperr.Rule("event_not_supported", "This change cannot be recorded on this loan: the lender's schedule or the no-cost offer decides it.",
		map[string]string{"reason": reason})
}

// bump increments a loan's version (every change to it or its parts).
func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update loans set version = version + 1 where id = $1`, id)
	return err
}

// terms are the loan's formula terms.
func (l *loanRow) terms() loancalc.Terms {
	t := loancalc.Terms{Principal: l.Principal, RatePPM: l.RatePPM, Tenure: l.Tenure, FirstDue: l.FirstDueOn, EMIDay: l.EMIDay}
	if l.EMIEntered != nil {
		t.EMI = *l.EMIEntered
	}
	return t
}

// ---------------------------------------------------------------- events

type eventRow struct {
	ID            uuid.UUID
	Kind          string
	Status        string
	On            *time.Time
	From          *int
	Months        *int
	Amount        *int64
	RatePPM       *int64
	Mode          *string
	InterestPaid  bool
	Monthly       bool
	TransactionID *uuid.UUID
	Note          *string
	ConfirmedAt   *time.Time
	VoidedAt      *time.Time
	VoidReason    *string
	CreatedAt     time.Time
}

const eventCols = `id, kind, status, effective_on, from_installment, months, amount_minor, rate_ppm, mode, interest_paid, monthly, transaction_id,
	note, confirmed_at, voided_at, void_reason, created_at`

func scanEvent(r pgx.Row) (*eventRow, error) {
	var e eventRow
	var from, months *int16
	var rate *int32
	if err := r.Scan(&e.ID, &e.Kind, &e.Status, &e.On, &from, &months, &e.Amount, &rate, &e.Mode, &e.InterestPaid, &e.Monthly, &e.TransactionID,
		&e.Note, &e.ConfirmedAt, &e.VoidedAt, &e.VoidReason, &e.CreatedAt); err != nil {
		return nil, err
	}
	if from != nil {
		e.From = ptr(int(*from))
	}
	if months != nil {
		e.Months = ptr(int(*months))
	}
	if rate != nil {
		e.RatePPM = ptr(int64(*rate))
	}
	if e.On != nil {
		e.On = ptr(loancalc.Day(*e.On))
	}
	return &e, nil
}

// loadEvents reads a loan's events in the order they were recorded.
func loadEvents(ctx context.Context, tx pgx.Tx, loanID uuid.UUID) ([]eventRow, error) {
	rows, err := tx.Query(ctx, `select `+eventCols+` from loan_events where loan_id = $1 order by created_at, id`, loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []eventRow
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// engine turns an event into the calculator's form (dates become the
// installment they follow).
func (e eventRow) engine(l *loanRow) loancalc.Event {
	ev := loancalc.Event{Ref: e.ID.String(), Kind: e.Kind, InterestPaid: e.InterestPaid, Monthly: e.Monthly}
	if e.Mode != nil {
		ev.Mode = *e.Mode
	}
	if e.On != nil {
		ev.On = *e.On
		ev.After = loancalc.DueBy(l.FirstDueOn, l.EMIDay, *e.On, loancalc.MaxPeriods)
	}
	if e.From != nil {
		ev.From = *e.From
	}
	if e.Months != nil {
		ev.Months = *e.Months
	}
	if e.Amount != nil {
		ev.Amount = *e.Amount
	}
	if e.RatePPM != nil {
		ev.RatePPM = *e.RatePPM
	}
	return ev
}

// activeEvents are the events in the schedule (planned and recorded).
func activeEvents(l *loanRow, evs []eventRow) []loancalc.Event {
	out := make([]loancalc.Event, 0, len(evs))
	for _, e := range evs {
		if e.Status != "voided" {
			out = append(out, e.engine(l))
		}
	}
	return out
}

// ---------------------------------------------------------------- lender rows

func loadLenderRows(ctx context.Context, tx pgx.Tx, l *loanRow) ([]loancalc.LenderRow, error) {
	if l.LenderRevision == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select number, due_on, installment_minor, interest_minor, principal_minor from loan_lender_rows
		where loan_id = $1 and revision = $2 order by number`, l.ID, l.LenderRevision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []loancalc.LenderRow
	for rows.Next() {
		var r loancalc.LenderRow
		var n int16
		if err := rows.Scan(&n, &r.Due, &r.Installment, &r.Interest, &r.Principal); err != nil {
			return nil, err
		}
		r.N, r.Due = int(n), loancalc.Day(r.Due)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- computing

// computed is a loan's schedule under its method.
type computed struct {
	sched *loancalc.Schedule
	// formula is Montra's formula on the same terms when the lender's
	// schedule is used (nil otherwise or when the terms cannot be computed).
	formula      *loancalc.Schedule
	diffs        []loancalc.RowDiff
	interestDiff int64
	noCost       *loancalc.NoCost
}

// compute builds the schedule of a loan with the given events (and, in
// lender mode, the lender's rows). In lender mode the lender's table
// decides the schedule: only a foreclosure changes it, and other events
// stay as history (recorded prepayments still count as paid). A no-cost
// EMI accepts only a foreclosure.
func compute(l *loanRow, events []loancalc.Event, lender []loancalc.LenderRow) (*computed, error) {
	var fc *loancalc.Event
	for i := range events {
		if events[i].Kind != loancalc.KindForeclosure {
			if l.Method != MethodLender && l.LoanType == TypeNoCost {
				return nil, errNotSupported(TypeNoCost)
			}
			continue
		}
		if fc != nil {
			return nil, ruleError(&loancalc.Error{Code: loancalc.CodeEventsOverlap, Params: map[string]string{"kind": loancalc.KindForeclosure}})
		}
		ev := events[i]
		fc = &ev
	}
	c := &computed{}
	var err error
	switch {
	case l.Method == MethodLender:
		if c.sched, err = loancalc.BuildLender(lender, fc); err != nil {
			return nil, ruleError(err)
		}
		if l.LoanType == TypeNoCost {
			c.formula, _, err = loancalc.BuildNoCost(l.Principal, l.RatePPM, l.Tenure, l.FirstDueOn, l.EMIDay, nil)
		} else {
			c.formula, err = loancalc.Build(l.terms(), nil)
		}
		if err == nil {
			c.diffs, c.interestDiff = loancalc.Compare(c.sched, c.formula)
		} else {
			c.formula = nil
		}
	case l.LoanType == TypeNoCost:
		if c.sched, c.noCost, err = loancalc.BuildNoCost(l.Principal, l.RatePPM, l.Tenure, l.FirstDueOn, l.EMIDay, fc); err != nil {
			return nil, ruleError(err)
		}
	default:
		if c.sched, err = loancalc.Build(l.terms(), events); err != nil {
			return nil, ruleError(err)
		}
	}
	return c, nil
}

// lenderPrincipal is the principal the lender's table repays (its opening).
func (c *computed) lenderPrincipal() int64 {
	if len(c.sched.Rows) == 0 {
		return 0
	}
	return c.sched.Rows[0].Opening
}

// computeLoan loads what a loan's schedule needs and computes it.
func computeLoan(ctx context.Context, tx pgx.Tx, l *loanRow, extra ...loancalc.Event) (*computed, []eventRow, error) {
	evs, err := loadEvents(ctx, tx, l.ID)
	if err != nil {
		return nil, nil, err
	}
	lender, err := loadLenderRows(ctx, tx, l)
	if err != nil {
		return nil, nil, err
	}
	c, err := compute(l, append(activeEvents(l, evs), extra...), lender)
	return c, evs, err
}

// materialize stores the current schedule (replacing the previous one) and
// refuses a schedule that drops an installment with linked payments.
func materialize(ctx context.Context, tx pgx.Tx, l *loanRow, sched *loancalc.Schedule) error {
	payable := map[int]bool{}
	for _, r := range sched.Rows {
		if r.Kind != loancalc.RowMoratoriumCapitalize && r.Kind != loancalc.RowForeclosure {
			payable[r.N] = true
		}
	}
	rows, err := tx.Query(ctx, `select distinct installment_number from loan_installment_links where loan_id = $1 and removed_at is null
		order by installment_number`, l.ID)
	if err != nil {
		return err
	}
	var lost []int
	for rows.Next() {
		var n int16
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		if !payable[int(n)] {
			lost = append(lost, int(n))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(lost) > 0 {
		return apperr.Rule("linked_installments_removed", "This change removes installments that have linked payments. Unlink them first.",
			map[string]string{"installments": joinInts(lost)})
	}
	if _, err := tx.Exec(ctx, `delete from loan_installments where loan_id = $1`, l.ID); err != nil {
		return err
	}
	n := len(sched.Rows)
	num, rate := make([]int16, n), make([]int32, n)
	due, kind := make([]time.Time, n), make([]string, n)
	emi, open, inst, intr, prin, capz, prep, chg, clos := make([]int64, n), make([]int64, n), make([]int64, n), make([]int64, n),
		make([]int64, n), make([]int64, n), make([]int64, n), make([]int64, n), make([]int64, n)
	for i, r := range sched.Rows {
		num[i], due[i], kind[i], rate[i] = int16(r.N), r.Due, r.Kind, int32(r.RatePPM)
		emi[i], open[i], inst[i], intr[i], prin[i], capz[i], prep[i], chg[i], clos[i] = r.EMI, r.Opening, r.Installment, r.Interest, r.Principal,
			r.Capitalized, r.Prepayment, r.Charge, r.Closing
	}
	_, err = tx.Exec(ctx, `insert into loan_installments (loan_id, user_id, number, due_on, kind, rate_ppm, emi_minor, opening_minor,
		installment_minor, interest_minor, principal_minor, capitalized_minor, prepayment_minor, charge_minor, closing_minor)
		select $1, $2, x.* from unnest($3::smallint[], $4::date[], $5::text[], $6::int[], $7::bigint[], $8::bigint[], $9::bigint[], $10::bigint[],
		$11::bigint[], $12::bigint[], $13::bigint[], $14::bigint[], $15::bigint[]) as x`,
		l.ID, l.owner, num, due, kind, rate, emi, open, inst, intr, prin, capz, prep, chg, clos)
	return err
}

// rematerialize recomputes and stores a loan's schedule after a change,
// bumping its schedule version and its version.
func rematerialize(ctx context.Context, tx pgx.Tx, l *loanRow) (*computed, error) {
	c, _, err := computeLoan(ctx, tx, l)
	if err != nil {
		return nil, err
	}
	if err := materialize(ctx, tx, l, c.sched); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update loans set schedule_version = schedule_version + 1, version = version + 1 where id = $1`, l.ID); err != nil {
		return nil, err
	}
	l.ScheduleVersion++
	l.Version++
	return c, nil
}

func joinInts(v []int) string {
	out := make([]byte, 0, len(v)*4)
	for i, x := range v {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, []byte(itoa(x))...)
	}
	return string(out)
}

// ---------------------------------------------------------------- stored schedule and coverage

// loadInstallments reads the stored schedules of loans.
func loadInstallments(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID][]loancalc.Row, error) {
	out := map[uuid.UUID][]loancalc.Row{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select loan_id, number, due_on, kind, rate_ppm, emi_minor, opening_minor, installment_minor, interest_minor,
		principal_minor, capitalized_minor, prepayment_minor, charge_minor, closing_minor from loan_installments where loan_id = any($1)
		order by loan_id, number`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var r loancalc.Row
		var n int16
		var rate int32
		if err := rows.Scan(&id, &n, &r.Due, &r.Kind, &rate, &r.EMI, &r.Opening, &r.Installment, &r.Interest, &r.Principal, &r.Capitalized,
			&r.Prepayment, &r.Charge, &r.Closing); err != nil {
			return nil, err
		}
		r.N, r.RatePPM, r.Due = int(n), int64(rate), loancalc.Day(r.Due)
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// linkRow is a transaction linked to an installment.
type linkRow struct {
	ID            uuid.UUID
	Installment   int
	TransactionID uuid.UUID
	Amount        int64
	Source        string
	CreatedAt     time.Time
	LocalDate     time.Time
	Description   *string
	Merchant      *string
	Counts        bool // the transaction is posted (not voided or deleted)
}

// cover is what is linked to one installment.
type cover struct {
	paid   int64 // Σ links whose transactions still count
	links  []linkRow
	voided bool // a linked transaction was voided or deleted
}

// loadCoverage reads the active links of loans, per installment.
func loadCoverage(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]map[int]*cover, error) {
	out := map[uuid.UUID]map[int]*cover{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select k.loan_id, k.id, k.installment_number, k.transaction_id, k.amount_minor, k.source, k.created_at, t.local_date,
		t.description, m.name, t.status = 'posted' and t.deleted_at is null
		from loan_installment_links k join transactions t on t.id = k.transaction_id left join merchants m on m.id = t.merchant_id
		where k.loan_id = any($1) and k.removed_at is null order by k.created_at, k.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var k linkRow
		var n int16
		if err := rows.Scan(&id, &k.ID, &n, &k.TransactionID, &k.Amount, &k.Source, &k.CreatedAt, &k.LocalDate, &k.Description, &k.Merchant,
			&k.Counts); err != nil {
			return nil, err
		}
		k.Installment, k.LocalDate = int(n), loancalc.Day(k.LocalDate)
		if out[id] == nil {
			out[id] = map[int]*cover{}
		}
		c := out[id][k.Installment]
		if c == nil {
			c = &cover{}
			out[id][k.Installment] = c
		}
		c.links = append(c.links, k)
		if k.Counts {
			c.paid += k.Amount
		} else {
			c.voided = true
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- views

// view is a loan with its stored schedule and coverage, as of today.
type view struct {
	l     *loanRow
	rows  []loancalc.Row
	cov   map[int]*cover
	today time.Time
}

func (v *view) paid(n int) int64 {
	if c := v.cov[n]; c != nil {
		return c.paid
	}
	return 0
}

// status is an installment's status today (spec §1.4).
func (v *view) status(r loancalc.Row) string {
	paid := v.paid(r.N)
	switch {
	case r.Kind == loancalc.RowMoratoriumCapitalize || (r.Kind == loancalc.RowMoratoriumInterest && r.Installment == 0):
		return InstSkipped
	case r.Kind == loancalc.RowForeclosure:
		return InstPaid
	case r.N <= v.l.PaidThrough || paid >= r.Installment:
		return InstPaid
	case v.today.After(r.Due):
		return InstOverdue
	case paid > 0:
		return InstPartial
	case !r.Due.After(v.today.AddDate(0, 0, dueWindowDays)):
		return InstDue
	}
	return InstUpcoming
}

// payable reports whether an installment asks for a payment.
func payable(r loancalc.Row) bool {
	return r.Kind != loancalc.RowMoratoriumCapitalize && r.Kind != loancalc.RowForeclosure && r.Installment > 0
}

// outstanding is what the schedule says is owed today: the balance after
// every installment due on or before today (prepayments included).
func (v *view) outstanding() int64 {
	if len(v.rows) == 0 {
		return 0
	}
	bal := v.rows[0].Opening
	for _, r := range v.rows {
		if r.Due.After(v.today) {
			break
		}
		bal = r.Closing
	}
	if v.l.Status == StatusClosed {
		return 0
	}
	return bal
}

// next is the earliest installment still to be paid (nil when none).
func (v *view) next() *loancalc.Row {
	if v.l.Status == StatusClosed {
		return nil
	}
	for i, r := range v.rows {
		if !payable(r) {
			continue
		}
		switch v.status(r) {
		case InstOverdue, InstDue, InstPartial, InstUpcoming:
			return &v.rows[i]
		}
	}
	return nil
}

// current is the installment whose terms are in effect today: the first
// one due on or after today (the last one when the schedule has ended).
func (v *view) current() loancalc.Row {
	for _, r := range v.rows {
		if !r.Due.Before(v.today) {
			return r
		}
	}
	return v.rows[len(v.rows)-1]
}

func (v *view) state() string {
	switch {
	case v.l.ArchivedAt != nil:
		return StateArchived
	case v.l.Status == StatusClosed:
		return StateClosed
	}
	if len(v.rows) > 0 {
		if c := v.current(); c.Kind == loancalc.RowMoratoriumCapitalize || c.Kind == loancalc.RowMoratoriumInterest {
			return StatePaused
		}
	}
	return StateActive
}

func (v *view) counts() (paid, overdue, total int) {
	for _, r := range v.rows {
		if !payable(r) {
			continue
		}
		total++
		switch v.status(r) {
		case InstPaid:
			paid++
		case InstOverdue:
			overdue++
		}
	}
	return
}

// allPaid reports whether every payable installment is covered.
func (v *view) allPaid() bool {
	for _, r := range v.rows {
		if payable(r) && v.status(r) != InstPaid {
			return false
		}
	}
	return len(v.rows) > 0
}

// newView loads the stored schedule and coverage of one loan.
func newView(ctx context.Context, tx pgx.Tx, l *loanRow, today time.Time) (*view, error) {
	inst, err := loadInstallments(ctx, tx, []uuid.UUID{l.ID})
	if err != nil {
		return nil, err
	}
	cov, err := loadCoverage(ctx, tx, []uuid.UUID{l.ID})
	if err != nil {
		return nil, err
	}
	return &view{l: l, rows: inst[l.ID], cov: cov[l.ID], today: today}, nil
}

// settleStatus closes a loan whose installments are all paid, and reopens
// one closed as repaid when that is no longer true. Foreclosed loans are
// closed by their foreclosure.
func settleStatus(ctx context.Context, tx pgx.Tx, uid uuid.UUID, v *view) error {
	l := v.l
	switch {
	case l.Status == StatusActive && v.allPaid():
		if _, err := tx.Exec(ctx, `update loans set status = 'closed', closed_reason = 'repaid', closed_at = now() where id = $1`, l.ID); err != nil {
			return err
		}
		l.Status, l.ClosedReason = StatusClosed, ptr("repaid")
		return history(ctx, tx, uid, l.ID, "closed", nil, map[string]any{"reason": "repaid"})
	case l.Status == StatusClosed && l.ClosedReason != nil && *l.ClosedReason == "repaid" && !v.allPaid():
		if _, err := tx.Exec(ctx, `update loans set status = 'active', closed_reason = null, closed_at = null where id = $1`, l.ID); err != nil {
			return err
		}
		l.Status, l.ClosedReason = StatusActive, nil
		return history(ctx, tx, uid, l.ID, "reopened", nil, map[string]any{"reason": "payment_removed"})
	}
	return nil
}

// moneyOf builds money in the loan's currency.
func (l *loanRow) money(minor int64) apitypes.Money { return m(minor, l.Currency) }
