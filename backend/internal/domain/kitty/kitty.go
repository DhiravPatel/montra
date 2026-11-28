// Package kitty is the exact arithmetic of a group pool (Kitty, ADR-055):
// member positions, cash on hand and the close plan, in integer minor
// units of the kitty's one currency. It has no I/O.
//
// Every figure is derived from four kinds of records:
//
//   - confirmed contributions (money a member put in),
//   - kitty expense shares (what a member used) and advances (what the
//     holder paid from their own pocket when the kitty ran short),
//   - ledger entries (discrepancies, confirmed refunds and top-ups,
//     waivers, positions moved into group balances, carry-over), each of
//     which keeps cash = position + advance.
//
// From these: position = contributed − share of expenses + adjustments,
// net = position + advances, and cash on hand = Σ net. The close plan
// turns each net into an entitlement by the chosen rule and lists the
// transfers between the holder and each member; it always sums to zero,
// and any remainder minor units go to the holder.
package kitty

import (
	"errors"
	"math/big"
	"sort"

	"github.com/google/uuid"
)

// Close rules.
const (
	RuleByUsage        = "return_by_usage"
	RuleEqually        = "return_equally"
	RuleByContribution = "return_by_contribution"
	RuleRollOver       = "roll_over"
	RuleDonate         = "donate"
)

// Errors.
var (
	ErrNoMembers  = errors.New("a kitty needs at least one member")
	ErrNoHolder   = errors.New("the holder must be a member")
	ErrRule       = errors.New("unknown close rule")
	ErrOverflow   = errors.New("amount out of range")
	ErrUnbalanced = errors.New("the plan does not sum to zero")
)

// maxMinor bounds every amount (the same limit as the database checks).
const maxMinor int64 = 1_000_000_000_000_000

// Member is one person's records in a kitty.
type Member struct {
	UserID      uuid.UUID
	Contributed int64 // confirmed contributions (after voids)
	Shares      int64 // share of kitty expenses
	Adjustments int64 // Σ position_delta of ledger entries (discrepancies, refunds, top-ups, waivers, moves, carry)
	Advances    int64 // advances paid from their own pocket + advance_delta of entries
	// Left is set for someone no longer an active member of the group:
	// they keep their own net, but rules that share the leftover equally,
	// by contribution or as a treat leave them out.
	Left bool
}

// Position is contributed − share of expenses + adjustments: positive, the
// kitty owes them; negative, they owe the kitty.
func (m Member) Position() int64 { return m.Contributed - m.Shares + m.Adjustments }

// Net is position + advances: what the person is owed by the pool overall.
func (m Member) Net() int64 { return m.Position() + m.Advances }

// Cash is cash on hand: the sum of every member's net (Σ positions +
// Σ advances).
func Cash(members []Member) int64 {
	var c int64
	for _, m := range members {
		c += m.Net()
	}
	return c
}

// CashParts is cash on hand worked out from the records rather than the
// positions: confirmed contributions − kitty expenses + advances +
// Σ cash_delta of entries. Cash and CashParts.Total must agree exactly.
type CashParts struct {
	Contributions int64 // confirmed contributions
	Expenses      int64 // kitty expenses (positive)
	Advances      int64 // the parts of expenses paid from the holder's pocket
	Discrepancies int64 // unexplained differences (± )
	Refunds       int64 // confirmed refunds paid out (positive)
	TopUps        int64 // confirmed close top-ups received (positive)
	Carry         int64 // carried in from (or out to, negative) another period or kitty
	Other         int64 // waivers and moved positions (always 0 in total)
}

// Total is the cash on hand these parts describe.
func (p CashParts) Total() int64 {
	return p.Contributions - p.Expenses + p.Advances + p.Discrepancies - p.Refunds + p.TopUps + p.Carry + p.Other
}

// Split divides total across weights in proportion, truncating each part
// toward zero; the remainder (which has the sign of total) goes to the
// index rem. With all-zero weights it splits equally among everyone. The result sums to
// total exactly and depends only on the inputs.
func Split(total int64, weights []int64, rem int) ([]int64, error) {
	out, _, err := splitRem(total, weights, rem)
	return out, err
}

// splitRem is Split that also returns the remainder given to index rem.
func splitRem(total int64, weights []int64, rem int) ([]int64, int64, error) {
	n := len(weights)
	if n == 0 {
		return nil, 0, ErrNoMembers
	}
	if rem < 0 || rem >= n {
		return nil, 0, ErrNoHolder
	}
	if total > maxMinor || total < -maxMinor {
		return nil, 0, ErrOverflow
	}
	var w big.Int
	for _, x := range weights {
		if x < 0 {
			return nil, 0, errors.New("weights must not be negative")
		}
		w.Add(&w, big.NewInt(x))
	}
	out := make([]int64, n)
	if w.Sign() == 0 {
		for i := range out {
			out[i] = total / int64(n)
		}
	} else {
		for i, x := range weights {
			q := new(big.Int).Mul(big.NewInt(total), big.NewInt(x))
			q.Quo(q, &w) // truncates toward zero
			out[i] = q.Int64()
		}
	}
	var sum int64
	for _, x := range out {
		sum += x
	}
	out[rem] += total - sum
	return out, total - sum, nil
}

// PlanLine is one person's line of a close plan, with every step of the
// arithmetic.
type PlanLine struct {
	UserID      uuid.UUID
	Holder      bool
	Contributed int64
	Shares      int64
	Adjustments int64
	Position    int64 // Contributed − Shares + Adjustments
	Advances    int64
	Net         int64 // Position + Advances
	// RuleAdjustment is what the close rule changes: entitlement − net.
	RuleAdjustment int64
	// TreatShare is this person's share of a donate/treat expense (0 for
	// other rules).
	TreatShare int64
	// Entitlement is what the person ends up with out of the pool.
	Entitlement int64
	// Settle is the transfer with the holder: for a member, positive means
	// the holder refunds them, negative that they top up; for the holder it
	// is minus the sum of everyone else's (the plan sums to zero).
	Settle int64
	// Remainder marks the line that received the rounding remainder.
	Remainder int64
}

// Plan is a close plan.
type Plan struct {
	Rule     string
	Cash     int64 // cash on hand when the plan was made
	Advances int64 // Σ advances (paid back first under equal / by contribution)
	Leftover int64 // cash − advances: what the rule shares out
	Treat    int64 // donate: the leftover spent on the treat
	Lines    []PlanLine
}

// Sum is Σ Settle over all lines (always 0 for a valid plan).
func (p Plan) Sum() int64 {
	var s int64
	for _, l := range p.Lines {
		s += l.Settle
	}
	return s
}

// MakePlan builds the close plan for a rule. Members are listed in a
// stable order (by user ID) and the holder must be one of them. roll_over
// has no transfers: each net is carried over as it is.
func MakePlan(rule string, holder uuid.UUID, members []Member) (Plan, error) {
	if len(members) == 0 {
		return Plan{}, ErrNoMembers
	}
	ms := append([]Member(nil), members...)
	sort.Slice(ms, func(i, j int) bool { return ms[i].UserID.String() < ms[j].UserID.String() })
	h := -1
	for i, m := range ms {
		if m.UserID == holder {
			h = i
		}
	}
	if h < 0 {
		return Plan{}, ErrNoHolder
	}
	p := Plan{Rule: rule, Lines: make([]PlanLine, len(ms))}
	for i, m := range ms {
		p.Lines[i] = PlanLine{UserID: m.UserID, Holder: i == h, Contributed: m.Contributed, Shares: m.Shares, Adjustments: m.Adjustments,
			Position: m.Position(), Advances: m.Advances, Net: m.Net()}
		p.Cash += m.Net()
		p.Advances += m.Advances
	}
	if p.Cash > maxMinor || p.Cash < -maxMinor {
		return Plan{}, ErrOverflow
	}
	p.Leftover = p.Cash - p.Advances
	ent := make([]int64, len(ms))
	switch rule {
	case RuleByUsage, RuleRollOver:
		for i := range ms {
			ent[i] = p.Lines[i].Net
		}
	case RuleEqually, RuleByContribution:
		w := make([]int64, len(ms))
		for i, m := range ms {
			switch {
			case m.Left:
			case rule == RuleByContribution:
				w[i] = max(m.Contributed, 0)
			default:
				w[i] = 1
			}
		}
		parts, r, err := splitRem(p.Leftover, w, h)
		if err != nil {
			return Plan{}, err
		}
		for i := range ms {
			ent[i] = parts[i] + p.Lines[i].Advances
		}
		p.Lines[h].Remainder = r
	case RuleDonate:
		p.Treat = max(p.Leftover, 0)
		w := make([]int64, len(ms))
		for i, m := range ms {
			if !m.Left {
				w[i] = 1
			}
		}
		shares, err := Split(p.Treat, w, h)
		if err != nil {
			return Plan{}, err
		}
		for i := range ms {
			p.Lines[i].TreatShare = shares[i]
			ent[i] = p.Lines[i].Net - shares[i]
		}
		// The treat itself is spent, so the transfers settle what is left.
	default:
		return Plan{}, ErrRule
	}
	var others int64
	for i := range ms {
		p.Lines[i].Entitlement = ent[i]
		p.Lines[i].RuleAdjustment = ent[i] - p.Lines[i].Net + p.Lines[i].TreatShare
		if i != h {
			p.Lines[i].Settle = ent[i]
			others += ent[i]
		}
	}
	if rule == RuleRollOver {
		for i := range p.Lines {
			p.Lines[i].Settle = 0
		}
		return p, nil
	}
	p.Lines[h].Settle = -others
	// Holder keeps ent[h]; everything the holder pays out or receives is
	// −others, and Σ entitlements equals the cash (less any treat).
	var sumEnt int64
	for _, e := range ent {
		sumEnt += e
	}
	if sumEnt != p.Cash-p.Treat || p.Sum() != 0 {
		return Plan{}, ErrUnbalanced
	}
	return p, nil
}

// ByWeights splits a positive total by weights for pledges and top-ups,
// largest remainder first, ties by position (the same rule as group
// splits). Zero weights receive nothing.
func ByWeights(total int64, weights []int64) ([]int64, error) {
	if total <= 0 || total > maxMinor {
		return nil, ErrOverflow
	}
	var w big.Int
	for _, x := range weights {
		if x < 0 {
			return nil, errors.New("weights must not be negative")
		}
		w.Add(&w, big.NewInt(x))
	}
	if len(weights) == 0 || w.Sign() == 0 {
		return nil, ErrNoMembers
	}
	out := make([]int64, len(weights))
	type rem struct {
		i int
		r *big.Int
	}
	rs := make([]rem, 0, len(weights))
	var sum int64
	for i, x := range weights {
		q, r := new(big.Int).QuoRem(new(big.Int).Mul(big.NewInt(total), big.NewInt(x)), &w, new(big.Int))
		out[i] = q.Int64()
		sum += out[i]
		if x > 0 {
			rs = append(rs, rem{i, r})
		}
	}
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].r.Cmp(rs[b].r) > 0 })
	for k := 0; sum < total; k++ {
		out[rs[k%len(rs)].i]++
		sum++
	}
	return out, nil
}
