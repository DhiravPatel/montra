package investments

import (
	"context"
	"math/big"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/invcalc"
)

// flowRow is one live or voided flow.
type flowRow struct {
	ID        uuid.UUID
	HoldingID uuid.UUID
	Kind      string
	Date      time.Time
	Amount    int64
	Units     *string
	TxID      *uuid.UUID
	SIPDueOn  *time.Time
	Source    string
	Note      *string
	VoidedAt  *time.Time
	CreatedAt time.Time
}

// valueRow is one live or voided value.
type valueRow struct {
	ID        uuid.UUID
	HoldingID uuid.UUID
	Date      time.Time
	Method    string
	Value     int64
	Quantity  *string
	UnitPrice *string
	Note      *string
	VoidedAt  *time.Time
	CreatedAt time.Time
}

// book is the flows and values of a set of holdings.
type book struct {
	flows  map[uuid.UUID][]flowRow  // by holding, date order
	values map[uuid.UUID][]valueRow // by holding, newest first
}

// loadBook reads the flows and values of the caller's holdings (all, or
// those in ids). Voided rows are included only when withVoided.
func loadBook(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID, withVoided bool) (*book, error) {
	return loadBookWith(ctx, tx, uid, ids, bookOpts{withVoided: withVoided})
}

// bookOpts bound what loadBookWith reads. valuesAsOf keeps only the latest
// live value on or before that date per holding (what valueAt and XIRR use
// for that date); flowTotalsAsOf replaces the live flows up to that date by
// one money-in and one money-out row per holding (what totalsAt uses). So
// lists, the portfolio and net worth read a bounded number of rows however
// long a holding's history is (ADR-062).
type bookOpts struct {
	withVoided     bool
	valuesAsOf     *time.Time
	flowTotalsAsOf *time.Time
}

func loadBookWith(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID, o bookOpts) (*book, error) {
	b := &book{flows: map[uuid.UUID][]flowRow{}, values: map[uuid.UUID][]valueRow{}}
	filter := ` and ($2::uuid[] is null or holding_id = any($2)) and ($3 or voided_at is null)`
	var idArg any
	if ids != nil {
		idArg = ids
	}
	if o.flowTotalsAsOf != nil {
		rows, err := tx.Query(ctx, `select holding_id, coalesce(sum(amount_minor) filter (where kind in ('invest','sip','fee')), 0)::bigint,
			coalesce(sum(amount_minor) filter (where kind in ('redeem','payout')), 0)::bigint from investment_flows
			where user_id = $1 and ($2::uuid[] is null or holding_id = any($2)) and voided_at is null and flow_date <= $3 group by holding_id`,
			uid, idArg, *o.flowTotalsAsOf)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id uuid.UUID
			var in, out int64
			if err := rows.Scan(&id, &in, &out); err != nil {
				rows.Close()
				return nil, err
			}
			b.flows[id] = []flowRow{{HoldingID: id, Kind: invcalc.FlowInvest, Date: *o.flowTotalsAsOf, Amount: in},
				{HoldingID: id, Kind: invcalc.FlowRedeem, Date: *o.flowTotalsAsOf, Amount: out}}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		rows, err := tx.Query(ctx, `select id, holding_id, kind, flow_date, amount_minor, units::text, transaction_id, sip_due_on, source, note,
			voided_at, created_at from investment_flows where user_id = $1`+filter+` order by flow_date, created_at`, uid, idArg, o.withVoided)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var f flowRow
			if err := rows.Scan(&f.ID, &f.HoldingID, &f.Kind, &f.Date, &f.Amount, &f.Units, &f.TxID, &f.SIPDueOn, &f.Source, &f.Note, &f.VoidedAt,
				&f.CreatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			b.flows[f.HoldingID] = append(b.flows[f.HoldingID], f)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	cols := `id, holding_id, value_date, method, value_minor, quantity::text, unit_price::text, note, voided_at, created_at`
	q := `select ` + cols + ` from investment_values where user_id = $1` + filter + ` order by value_date desc, created_at desc`
	args := []any{uid, idArg, o.withVoided}
	if o.valuesAsOf != nil {
		q = `select distinct on (holding_id) ` + cols + ` from investment_values where user_id = $1 and ($2::uuid[] is null or holding_id = any($2))
			and voided_at is null and value_date <= $3 order by holding_id, value_date desc, created_at desc`
		args = []any{uid, idArg, *o.valuesAsOf}
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v valueRow
		if err := rows.Scan(&v.ID, &v.HoldingID, &v.Date, &v.Method, &v.Value, &v.Quantity, &v.UnitPrice, &v.Note, &v.VoidedAt, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		b.values[v.HoldingID] = append(b.values[v.HoldingID], v)
	}
	rows.Close()
	return b, rows.Err()
}

// valuation is a holding's value on a date.
type valuation struct {
	Counted bool // false before the start date
	Value   int64
	Source  string // recorded | cost | closed
	AsOf    *time.Time
}

// totalsAt sums the live flows on or before d.
func (b *book) totalsAt(id uuid.UUID, d time.Time) invcalc.Totals {
	var t invcalc.Totals
	for _, f := range b.flows[id] {
		if f.VoidedAt != nil || f.Date.After(d) {
			continue
		}
		if invcalc.MoneyIn(f.Kind) {
			t.PutIn += f.Amount
		} else {
			t.TakenOut += f.Amount
		}
	}
	return t
}

// valueAt values a holding on d: 0 once it ended (closed, matured or
// renewed on or before d); else the latest live value on or before d;
// else its net invested amount (at cost, not below 0).
func (b *book) valueAt(h *holding, d time.Time) valuation {
	if d.Before(h.StartedOn) {
		return valuation{}
	}
	if h.ClosedOn != nil && !d.Before(*h.ClosedOn) {
		return valuation{Counted: true, Source: "closed"}
	}
	for _, v := range b.values[h.ID] {
		if v.VoidedAt == nil && !v.Date.After(d) {
			at := v.Date
			return valuation{Counted: true, Value: v.Value, Source: "recorded", AsOf: &at}
		}
	}
	net := b.totalsAt(h.ID, d).NetInvested()
	if net < 0 {
		net = 0
	}
	return valuation{Counted: true, Value: net, Source: "cost"}
}

func valueDTO(v valuation, cur string, today time.Time) HoldingValueDTO {
	out := HoldingValueDTO{Amount: money(v.Value, cur), Source: v.Source, AsOf: dateStrP(v.AsOf)}
	if out.Source == "" {
		out.Source = "cost"
	}
	if v.AsOf != nil {
		n := invcalc.DaysBetween(*v.AsOf, today)
		out.DaysOld = &n
		out.Stale = invcalc.Stale(*v.AsOf, today)
	}
	return out
}

// ---------------------------------------------------------------- XIRR

// InvestmentXIRRFlow is one flow XIRR used.
type InvestmentXIRRFlow struct {
	Date      string         `json:"date"`
	Amount    apitypes.Money `json:"amount" doc:"Signed: money put in negative, money back and the value positive"`
	Kind      string         `json:"kind" enum:"invest,sip,redeem,payout,fee,value" doc:"value: the recorded value, as the final inflow on its date"`
	HoldingID uuid.UUID      `json:"holding_id"`
}

// InvestmentXIRR is an annual return from the person's own cash flows.
type InvestmentXIRR struct {
	Available     bool                 `json:"available" doc:"False: show \"not enough data\" (reason says why)"`
	RatePercent   *string              `json:"rate_percent,omitempty" doc:"Annual rate in percent to 2 decimals, e.g. \"12.34\" (precision 0.01 %)"`
	BasisPoints   *int64               `json:"basis_points,omitempty"`
	Method        *string              `json:"method,omitempty" enum:"newton,bisection" doc:"Newton–Raphson, or bisection when Newton does not converge"`
	Reason        *string              `json:"reason,omitempty" enum:"too_few_flows,no_sign_change,no_solution,no_value" doc:"too_few_flows: fewer than 2 flows; no_sign_change: only money in or only money out; no_solution: no rate makes the flows net to zero; no_value: no value recorded yet (a value at cost says nothing about the return)"`
	Formula       string               `json:"formula"`
	Flows         []InvestmentXIRRFlow `json:"flows" doc:"Every flow used, so the rate can be reproduced"`
	ExcludedAfter int                  `json:"excluded_after_value" doc:"Live flows dated after the value date (left out: the value does not include them yet)"`
	WithoutValue  int                  `json:"holdings_without_value" doc:"Portfolio XIRR: active holdings left out because no value is recorded yet"`
}

const xirrFormula = "Σ CFᵢ ÷ (1 + x)^((dᵢ − d₀) ÷ 365) = 0, with the value as the final inflow on its date"

// xirrFlows lists the flows XIRR uses for one holding as of today:
// a holding that ended uses its live flows only; an active holding needs
// a recorded value and uses the live flows up to that value's date plus
// the value as the final inflow. ok is false when it has no value yet.
func (b *book) xirrFlows(h *holding, today time.Time) (flows []InvestmentXIRRFlow, excluded int, ok bool) {
	ended := h.ClosedOn != nil && !today.Before(*h.ClosedOn)
	var until time.Time
	var final *valuation
	if !ended {
		v := b.valueAt(h, today)
		if v.Source != "recorded" {
			return nil, 0, false
		}
		until, final = *v.AsOf, &v
	}
	for _, f := range b.flows[h.ID] {
		if f.VoidedAt != nil {
			continue
		}
		if final != nil && f.Date.After(until) {
			excluded++
			continue
		}
		flows = append(flows, InvestmentXIRRFlow{Date: dateStr(f.Date), Amount: money(invcalc.Signed(f.Kind, f.Amount), h.Currency), Kind: f.Kind,
			HoldingID: h.ID})
	}
	if final != nil {
		flows = append(flows, InvestmentXIRRFlow{Date: dateStr(*final.AsOf), Amount: money(final.Value, h.Currency), Kind: "value", HoldingID: h.ID})
	}
	return flows, excluded, true
}

// solve runs XIRR over the listed flows.
func solve(flows []InvestmentXIRRFlow) InvestmentXIRR {
	out := InvestmentXIRR{Formula: xirrFormula, Flows: flows}
	if out.Flows == nil {
		out.Flows = []InvestmentXIRRFlow{}
	}
	sort.SliceStable(out.Flows, func(i, j int) bool { return out.Flows[i].Date < out.Flows[j].Date })
	cfs := make([]invcalc.CashFlow, 0, len(flows))
	for _, f := range out.Flows {
		d, _ := time.Parse(time.DateOnly, f.Date)
		cfs = append(cfs, invcalc.CashFlow{Date: d, Amount: f.Amount.AmountMinor})
	}
	r, why := invcalc.SolveXIRR(cfs)
	if r == nil {
		out.Reason = &why
		return out
	}
	pct := big.NewRat(r.BP, 100).FloatString(2)
	bp, method := r.BP, r.Method
	out.Available, out.RatePercent, out.BasisPoints, out.Method = true, &pct, &bp, &method
	return out
}

// holdingXIRR is one holding's XIRR as of today.
func (b *book) holdingXIRR(h *holding, today time.Time) InvestmentXIRR {
	flows, excluded, ok := b.xirrFlows(h, today)
	if !ok {
		why := "no_value"
		return InvestmentXIRR{Formula: xirrFormula, Flows: []InvestmentXIRRFlow{}, Reason: &why}
	}
	out := solve(flows)
	out.ExcludedAfter = excluded
	return out
}

// toDTO builds the list view of a holding.
func (b *book) toDTO(h *holding, today time.Time) HoldingDTO {
	v := b.valueAt(h, today)
	t := b.totalsAt(h.ID, today)
	out := HoldingDTO{ID: h.ID, HoldingType: h.Type, GoldForm: h.GoldForm, Label: h.Label, InstitutionLabel: h.Institution, RefLast4: h.RefLast4,
		Currency: h.Currency, CountedInAccount: h.CountedInAccount, StartedOn: dateStr(h.StartedOn), Status: h.Status,
		ClosedOn: dateStrP(h.ClosedOn), Archived: h.ArchivedAt != nil, RenewedFromID: h.RenewedFromID, RenewedToID: h.RenewedToID,
		Value: valueDTO(v, h.Currency, today), NetInvested: money(t.NetInvested(), h.Currency), Gain: money(v.Value-t.NetInvested(), h.Currency),
		Maturity: maturitySummary(h, today), SIP: sipDTO(h), Version: h.Version, CreatedAt: h.CreatedAt}
	if h.AccountID != nil && h.AccountName != nil {
		out.LinkedAccount = &HoldingAccountRef{ID: *h.AccountID, Name: *h.AccountName, AccountType: deref(h.AccountType), Status: deref(h.AccountStatus)}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sipDTO(h *holding) *HoldingSIPDTO {
	amt, day, start := h.SIPAmount, h.SIPDay, h.SIPStart
	if h.Type == invcalc.TypeRD && h.Installment != nil {
		d := int16(h.StartedOn.Day())
		if d > 28 {
			d = 28
		}
		amt, day, start = h.Installment, &d, &h.StartedOn
	}
	if amt == nil || day == nil || start == nil {
		return nil
	}
	end := h.SIPEnd
	if h.Type == invcalc.TypeRD && h.TenureMonths != nil {
		e := invcalc.AddMonths(h.StartedOn, int(*h.TenureMonths)-1)
		end = &e
	}
	return &HoldingSIPDTO{Amount: money(*amt, h.Currency), Day: *day, Start: dateStr(*start), End: dateStrP(end)}
}
