package loancalc

import (
	"sort"
)

// Planner strategies.
const (
	StrategyAvalanche = "avalanche" // highest rate first
	StrategySnowball  = "snowball"  // smallest balance first
	StrategyCustom    = "custom"    // the person's order
	StrategyMinimum   = "minimum"   // minimum payments only (the baseline)
)

// MinRule is what a debt asks for each month: the larger of a fixed
// amount (a loan's EMI), a percentage of the balance (a card's minimum
// due, in basis points: 500 = 5 %) and a floor, never more than the
// balance.
type MinRule struct {
	Fixed     int64
	PercentBP int64
	Floor     int64
}

// Due is the minimum payment on a balance.
func (m MinRule) Due(balance int64) int64 {
	d := m.Fixed
	if p := mulBP(balance, m.PercentBP); p > d {
		d = p
	}
	if m.Floor > d {
		d = m.Floor
	}
	return min(d, balance)
}

// Debt is one balance in the debt-free planner.
type Debt struct {
	ID      string
	Balance int64 // owed now, > 0
	RatePPM int64 // annual rate (a card's APR)
	Min     MinRule
}

// PlanInput is a planner run.
type PlanInput struct {
	Debts    []Debt
	Strategy string
	// Order is the custom priority (debt IDs); debts it leaves out follow
	// in avalanche order.
	Order []string
	// Extra is paid each month on top of the minimums.
	Extra int64
}

// PlanMonth is one simulated month: totals plus per-debt figures aligned
// with PlanInput.Debts.
type PlanMonth struct {
	N            int
	Opening      int64
	Interest     int64
	Payment      int64
	Closing      int64
	DebtInterest []int64
	DebtPayment  []int64
	DebtClosing  []int64
}

// Plan is the month-by-month result.
type Plan struct {
	Strategy string
	Order    []string // priority order the extra money followed
	// Budget is paid every month: the first month's minimums plus the
	// extra amount. Money a cleared debt (or a falling minimum) frees up
	// rolls over to the next debt in the order. The minimum strategy has
	// no budget: it pays each month's minimums only.
	Budget int64
	// Finished: every debt reaches zero within MaxPeriods months.
	Finished bool
	// Diverging: a balance kept growing (its payments never cover its
	// interest).
	Diverging     bool
	Months        int // months until debt-free (the months simulated when not finished)
	TotalInterest int64
	TotalPaid     int64
	PayoffMonth   []int   // per debt: the month it reaches zero (0 when it does not)
	DebtInterest  []int64 // per debt: Σ interest
	Rows          []PlanMonth
}

// PriorityOrder is the order a strategy pays extra money to.
func PriorityOrder(debts []Debt, strategy string, custom []string) []int {
	idx := make([]int, len(debts))
	for i := range idx {
		idx[i] = i
	}
	avalanche := func(a, b int) bool {
		da, db := debts[a], debts[b]
		if da.RatePPM != db.RatePPM {
			return da.RatePPM > db.RatePPM
		}
		if da.Balance != db.Balance {
			return da.Balance < db.Balance
		}
		return da.ID < db.ID
	}
	switch strategy {
	case StrategySnowball:
		sort.SliceStable(idx, func(i, j int) bool {
			da, db := debts[idx[i]], debts[idx[j]]
			if da.Balance != db.Balance {
				return da.Balance < db.Balance
			}
			if da.RatePPM != db.RatePPM {
				return da.RatePPM > db.RatePPM
			}
			return da.ID < db.ID
		})
	case StrategyCustom:
		pos := map[string]int{}
		for i, id := range custom {
			if _, ok := pos[id]; !ok {
				pos[id] = i
			}
		}
		sort.SliceStable(idx, func(i, j int) bool {
			pa, oka := pos[debts[idx[i]].ID]
			pb, okb := pos[debts[idx[j]].ID]
			switch {
			case oka && okb:
				return pa < pb
			case oka != okb:
				return oka
			}
			return avalanche(idx[i], idx[j])
		})
	default:
		sort.SliceStable(idx, func(i, j int) bool { return avalanche(idx[i], idx[j]) })
	}
	return idx
}

// Simulate runs the debt-free plan month by month: each month every debt
// accrues interest = round(balance × APR ÷ 12) (half away from zero), the
// minimums are paid on everything, and the rest of the budget goes to the
// first debt in the order that still has a balance, then the next. It
// stops when every balance is zero or after MaxPeriods months. The total
// interest is exactly the sum of the monthly interest rows.
func Simulate(in PlanInput) (*Plan, error) {
	n := len(in.Debts)
	if in.Extra < 0 || in.Extra > MaxBalance {
		return nil, fail(CodeInvalid, "field", "extra")
	}
	for _, d := range in.Debts {
		if d.Balance < 0 || d.Balance > MaxBalance || d.RatePPM < 0 || d.RatePPM > MaxRatePPM || d.Min.Fixed < 0 || d.Min.Floor < 0 ||
			d.Min.PercentBP < 0 || d.Min.PercentBP > 10_000 {
			return nil, fail(CodeInvalid, "field", "debt", "id", d.ID)
		}
	}
	p := &Plan{Strategy: in.Strategy, PayoffMonth: make([]int, n), DebtInterest: make([]int64, n)}
	order := PriorityOrder(in.Debts, in.Strategy, in.Order)
	for _, i := range order {
		p.Order = append(p.Order, in.Debts[i].ID)
	}
	bal := make([]int64, n)
	open := 0
	for i, d := range in.Debts {
		bal[i] = d.Balance
		if d.Balance > 0 {
			open++
		}
	}
	if in.Strategy != StrategyMinimum {
		for i, d := range in.Debts {
			if bal[i] > 0 {
				p.Budget += d.Min.Due(bal[i] + Interest(bal[i], d.RatePPM))
			}
		}
		p.Budget += in.Extra
	}
	for m := 1; open > 0 && m <= MaxPeriods; m++ {
		row := PlanMonth{N: m, DebtInterest: make([]int64, n), DebtPayment: make([]int64, n), DebtClosing: make([]int64, n)}
		var mins int64
		for i, d := range in.Debts {
			if bal[i] == 0 {
				continue
			}
			row.Opening += bal[i]
			it := Interest(bal[i], d.RatePPM)
			row.DebtInterest[i] = it
			bal[i] += it
			if bal[i] > MaxBalance {
				p.Diverging = true
			}
			pay := d.Min.Due(bal[i])
			row.DebtPayment[i] = pay
			bal[i] -= pay
			mins += pay
		}
		if p.Diverging {
			break
		}
		left := p.Budget - mins
		for _, i := range order {
			if left <= 0 {
				break
			}
			if bal[i] == 0 {
				continue
			}
			x := min(left, bal[i])
			row.DebtPayment[i] += x
			bal[i] -= x
			left -= x
		}
		for i := range in.Debts {
			if row.DebtInterest[i] == 0 && row.DebtPayment[i] == 0 && bal[i] == 0 {
				continue
			}
			row.Interest += row.DebtInterest[i]
			row.Payment += row.DebtPayment[i]
			p.DebtInterest[i] += row.DebtInterest[i]
			row.DebtClosing[i] = bal[i]
			row.Closing += bal[i]
			if bal[i] == 0 && p.PayoffMonth[i] == 0 {
				p.PayoffMonth[i] = m
				open--
			}
		}
		p.TotalInterest += row.Interest
		p.TotalPaid += row.Payment
		p.Rows = append(p.Rows, row)
		p.Months = m
	}
	p.Finished = open == 0 && !p.Diverging
	return p, nil
}
