package kitty

import (
	"errors"
	"math/rand"
	"testing"

	"github.com/google/uuid"
)

func ids(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.MustParse("00000000-0000-0000-0000-00000000000" + string(rune('1'+i)))
	}
	return out
}

func line(p Plan, id uuid.UUID) PlanLine {
	for _, l := range p.Lines {
		if l.UserID == id {
			return l
		}
	}
	return PlanLine{}
}

// The trip example: 3 friends put in 5,000 each; expenses of 9,000 split
// equally (3,000 each) and one of 2,000 used by A only; the holder (A) paid
// 0 from their pocket.
func trip() (uuid.UUID, []Member) {
	u := ids(3)
	return u[0], []Member{
		{UserID: u[0], Contributed: 500000, Shares: 500000},
		{UserID: u[1], Contributed: 500000, Shares: 300000},
		{UserID: u[2], Contributed: 500000, Shares: 300000},
	}
}

func TestPositionsAndCash(t *testing.T) {
	h, ms := trip()
	if ms[0].Position() != 0 || ms[1].Position() != 200000 || ms[2].Net() != 200000 {
		t.Fatalf("positions: %d %d %d", ms[0].Position(), ms[1].Position(), ms[2].Position())
	}
	if Cash(ms) != 400000 {
		t.Fatalf("cash = %d", Cash(ms))
	}
	parts := CashParts{Contributions: 1500000, Expenses: 1100000}
	if parts.Total() != Cash(ms) {
		t.Fatalf("parts %d != cash %d", parts.Total(), Cash(ms))
	}
	// An advance: the holder paid 80,000 of a 200,000 expense from their
	// pocket. Their position falls by their share, the advance is theirs.
	ms[0].Shares += 100000
	ms[1].Shares += 100000
	ms[0].Advances += 80000
	parts.Expenses += 200000
	parts.Advances += 80000
	if parts.Total() != Cash(ms) || Cash(ms) != 280000 {
		t.Fatalf("with advance: parts %d cash %d", parts.Total(), Cash(ms))
	}
	_ = h
}

func TestPlanByUsage(t *testing.T) {
	h, ms := trip()
	p, err := MakePlan(RuleByUsage, h, ms)
	if err != nil {
		t.Fatal(err)
	}
	if p.Sum() != 0 || p.Cash != 400000 || p.Leftover != 400000 {
		t.Fatalf("plan: %+v", p)
	}
	if l := line(p, ms[1].UserID); l.Settle != 200000 || l.Entitlement != 200000 || l.RuleAdjustment != 0 {
		t.Fatalf("member line: %+v", l)
	}
	if l := line(p, h); l.Settle != -400000 || l.Entitlement != 0 || !l.Holder {
		t.Fatalf("holder line: %+v", l)
	}
}

func TestPlanByUsageWithTopUpAndAdvance(t *testing.T) {
	u := ids(3)
	// B never paid; A (holder) advanced the 70,000 the kitty was short.
	ms := []Member{
		{UserID: u[0], Contributed: 100000, Shares: 90000, Advances: 70000},
		{UserID: u[1], Contributed: 0, Shares: 90000},
		{UserID: u[2], Contributed: 100000, Shares: 90000},
	}
	p, err := MakePlan(RuleByUsage, u[0], ms)
	if err != nil {
		t.Fatal(err)
	}
	if line(p, u[1]).Settle != -90000 || line(p, u[2]).Settle != 10000 || line(p, u[0]).Entitlement != 80000 || line(p, u[0]).Settle != 80000 || p.Sum() != 0 {
		t.Fatalf("plan: %+v", p.Lines)
	}
	if p.Cash != 0 {
		t.Fatalf("cash %d", p.Cash)
	}
}

func TestPlanEquallyRemainderToHolder(t *testing.T) {
	u := ids(3)
	ms := []Member{
		{UserID: u[0], Contributed: 100000, Shares: 0, Advances: 500},
		{UserID: u[1], Contributed: 100000, Shares: 99999},
		{UserID: u[2], Contributed: 0, Shares: 0},
	}
	// cash = 100500 + 1 + 0 = 100501; leftover after the advance = 100001.
	p, err := MakePlan(RuleEqually, u[2], ms)
	if err != nil {
		t.Fatal(err)
	}
	if p.Leftover != 100001 || p.Sum() != 0 {
		t.Fatalf("plan: %+v", p)
	}
	if line(p, u[0]).Entitlement != 33333+500 || line(p, u[1]).Entitlement != 33333 || line(p, u[2]).Entitlement != 33335 {
		t.Fatalf("entitlements: %+v", p.Lines)
	}
	if line(p, u[2]).Remainder != 2 {
		t.Fatalf("remainder on the holder: %+v", line(p, u[2]))
	}
	// A shortfall is shared equally too, the remainder again on the holder.
	ms = []Member{{UserID: u[0], Shares: 100}, {UserID: u[1], Shares: 100}, {UserID: u[2], Contributed: 0, Shares: 0}}
	p, err = MakePlan(RuleEqually, u[0], ms)
	if err != nil {
		t.Fatal(err)
	}
	if line(p, u[1]).Entitlement != -66 || line(p, u[2]).Entitlement != -66 || line(p, u[0]).Entitlement != -68 || p.Sum() != 0 {
		t.Fatalf("shortfall: %+v", p.Lines)
	}
}

func TestPlanByContribution(t *testing.T) {
	u := ids(3)
	ms := []Member{
		{UserID: u[0], Contributed: 300000, Shares: 200000},
		{UserID: u[1], Contributed: 100000, Shares: 100000},
		{UserID: u[2], Contributed: 200000, Shares: 0},
	}
	p, err := MakePlan(RuleByContribution, u[0], ms)
	if err != nil {
		t.Fatal(err)
	}
	// leftover 300000 shared 3:1:2.
	if line(p, u[0]).Entitlement != 150000 || line(p, u[1]).Entitlement != 50000 || line(p, u[2]).Entitlement != 100000 || p.Sum() != 0 {
		t.Fatalf("by contribution: %+v", p.Lines)
	}
	if line(p, u[2]).RuleAdjustment != 100000-200000 {
		t.Fatalf("rule adjustment: %+v", line(p, u[2]))
	}
	// Nobody contributed (all carried): falls back to equal.
	ms = []Member{{UserID: u[0], Adjustments: 10}, {UserID: u[1]}, {UserID: u[2]}}
	if p, err = MakePlan(RuleByContribution, u[1], ms); err != nil || line(p, u[1]).Entitlement != 4 || line(p, u[0]).Entitlement != 3 {
		t.Fatalf("no contributions: %v %+v", err, p.Lines)
	}
}

func TestPlanRollOverAndDonate(t *testing.T) {
	h, ms := trip()
	p, err := MakePlan(RuleRollOver, h, ms)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range p.Lines {
		if l.Settle != 0 || l.Entitlement != l.Net {
			t.Fatalf("roll over line: %+v", l)
		}
	}
	p, err = MakePlan(RuleDonate, h, ms)
	if err != nil {
		t.Fatal(err)
	}
	// The 400000 leftover is the treat: 133333 + 133333 + 133334 (holder).
	if p.Treat != 400000 || line(p, h).TreatShare != 133334 || line(p, ms[1].UserID).Settle != 200000-133333 || p.Sum() != 0 {
		t.Fatalf("donate: %+v", p)
	}
}

func TestPlanErrors(t *testing.T) {
	u := ids(2)
	if _, err := MakePlan(RuleByUsage, u[0], nil); !errors.Is(err, ErrNoMembers) {
		t.Fatal(err)
	}
	if _, err := MakePlan(RuleByUsage, u[1], []Member{{UserID: u[0]}}); !errors.Is(err, ErrNoHolder) {
		t.Fatal(err)
	}
	if _, err := MakePlan("bogus", u[0], []Member{{UserID: u[0]}}); !errors.Is(err, ErrRule) {
		t.Fatal(err)
	}
}

// The order members are listed in never changes a plan.
func TestPlanDeterministic(t *testing.T) {
	u := ids(5)
	ms := []Member{}
	for i, id := range u {
		ms = append(ms, Member{UserID: id, Contributed: int64(1000 + 7*i), Shares: int64(333 * i), Advances: int64(i % 2)})
	}
	for _, rule := range []string{RuleByUsage, RuleEqually, RuleByContribution, RuleDonate} {
		a, err := MakePlan(rule, u[2], ms)
		if err != nil {
			t.Fatal(err)
		}
		rev := append([]Member(nil), ms...)
		for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
			rev[i], rev[j] = rev[j], rev[i]
		}
		b, err := MakePlan(rule, u[2], rev)
		if err != nil {
			t.Fatal(err)
		}
		for i := range a.Lines {
			if a.Lines[i] != b.Lines[i] {
				t.Fatalf("%s: order changed the plan: %+v vs %+v", rule, a.Lines[i], b.Lines[i])
			}
		}
	}
}

// Randomized invariant: for every rule, Σ settle = 0, Σ entitlements =
// cash (− treat), and cash = Σ positions + Σ advances.
func TestPlanZeroSumRandomized(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for iter := 0; iter < 5000; iter++ {
		n := 1 + r.Intn(9)
		ms := make([]Member, n)
		for i := range ms {
			ms[i] = Member{UserID: uuid.New(), Contributed: r.Int63n(10_000_000), Shares: r.Int63n(10_000_000),
				Adjustments: r.Int63n(200_000) - 100_000, Advances: r.Int63n(3) * r.Int63n(500_000)}
		}
		holder := ms[r.Intn(n)].UserID
		for _, rule := range []string{RuleByUsage, RuleEqually, RuleByContribution, RuleRollOver, RuleDonate} {
			p, err := MakePlan(rule, holder, ms)
			if err != nil {
				t.Fatalf("%s: %v", rule, err)
			}
			if p.Sum() != 0 {
				t.Fatalf("%s: plan sums to %d", rule, p.Sum())
			}
			var pos, adv, ent int64
			for _, l := range p.Lines {
				pos += l.Position
				adv += l.Advances
				ent += l.Entitlement
				if l.Position != l.Contributed-l.Shares+l.Adjustments || l.Net != l.Position+l.Advances {
					t.Fatalf("line arithmetic: %+v", l)
				}
				if l.Entitlement != l.Net+l.RuleAdjustment-l.TreatShare {
					t.Fatalf("%s: entitlement does not expand: %+v", rule, l)
				}
			}
			if pos+adv != p.Cash || ent != p.Cash-p.Treat || p.Cash != Cash(ms) {
				t.Fatalf("%s: cash %d, positions+advances %d, entitlements %d", rule, p.Cash, pos+adv, ent)
			}
		}
	}
}

func TestSplitAndByWeights(t *testing.T) {
	got, err := Split(10, []int64{1, 1, 1}, 1)
	if err != nil || got[0] != 3 || got[1] != 4 || got[2] != 3 {
		t.Fatalf("split: %v %v", got, err)
	}
	got, err = Split(-10, []int64{1, 1, 1}, 0)
	if err != nil || got[0] != -4 || got[1] != -3 {
		t.Fatalf("negative split: %v %v", got, err)
	}
	if _, err := Split(1, nil, 0); err == nil {
		t.Fatal("empty split")
	}
	if _, err := Split(1, []int64{1}, 3); err == nil {
		t.Fatal("bad remainder index")
	}
	w, err := ByWeights(1000, []int64{1, 1, 1})
	if err != nil || w[0]+w[1]+w[2] != 1000 || w[0] != 334 {
		t.Fatalf("by weights: %v %v", w, err)
	}
	if w, err = ByWeights(5, []int64{0, 2, 1}); err != nil || w[0] != 0 || w[1]+w[2] != 5 {
		t.Fatalf("zero weight: %v %v", w, err)
	}
	if _, err = ByWeights(5, []int64{0, 0}); err == nil {
		t.Fatal("all-zero weights")
	}
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 2000; i++ {
		n := 1 + r.Intn(10)
		ws := make([]int64, n)
		for j := range ws {
			ws[j] = r.Int63n(50)
		}
		ws[r.Intn(n)]++
		total := 1 + r.Int63n(1_000_000_000)
		out, err := ByWeights(total, ws)
		if err != nil {
			t.Fatal(err)
		}
		var s int64
		for j, x := range out {
			s += x
			if ws[j] == 0 && x != 0 {
				t.Fatalf("zero weight got %d", x)
			}
		}
		if s != total {
			t.Fatalf("sum %d != %d", s, total)
		}
	}
}

// Members who left the group keep their own net but get no part of an
// equal, by-contribution or treat split.
func TestPlanLeftMembersAreLeftOut(t *testing.T) {
	u := ids(3)
	ms := []Member{
		{UserID: u[0], Contributed: 300},
		{UserID: u[1], Contributed: 300},
		{UserID: u[2], Left: true},
	}
	for _, rule := range []string{RuleEqually, RuleByContribution, RuleDonate} {
		p, err := MakePlan(rule, u[0], ms)
		if err != nil {
			t.Fatal(err)
		}
		if l := line(p, u[2]); l.Entitlement != 0 || l.TreatShare != 0 || p.Sum() != 0 {
			t.Fatalf("%s: left member line %+v", rule, l)
		}
	}
}
