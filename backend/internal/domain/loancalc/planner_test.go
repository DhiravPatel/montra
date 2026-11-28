package loancalc

import (
	"math/rand"
	"testing"
)

// checkPlan asserts the planner's accounting: totals are the sums of the
// monthly rows, each debt's balance chains from opening through interest
// and payments, and a finished plan ends with every balance at zero.
func checkPlan(t *testing.T, in PlanInput, p *Plan) {
	t.Helper()
	n := len(in.Debts)
	bal := make([]int64, n)
	for i, d := range in.Debts {
		bal[i] = d.Balance
	}
	var interest, paid int64
	perDebt := make([]int64, n)
	for _, m := range p.Rows {
		var mi, mp, mc, mo int64
		for i := 0; i < n; i++ {
			if bal[i] == 0 && m.DebtPayment[i] == 0 {
				continue
			}
			mo += bal[i]
			if m.DebtClosing[i] != bal[i]+m.DebtInterest[i]-m.DebtPayment[i] {
				t.Fatalf("month %d debt %d: closing %d != %d + %d - %d", m.N, i, m.DebtClosing[i], bal[i], m.DebtInterest[i], m.DebtPayment[i])
			}
			if m.DebtInterest[i] != Interest(bal[i], in.Debts[i].RatePPM) {
				t.Fatalf("month %d debt %d: interest %d != round(%d × r)", m.N, i, m.DebtInterest[i], bal[i])
			}
			bal[i] = m.DebtClosing[i]
			mi += m.DebtInterest[i]
			mp += m.DebtPayment[i]
			mc += m.DebtClosing[i]
			perDebt[i] += m.DebtInterest[i]
		}
		if m.Interest != mi || m.Payment != mp || m.Closing != mc || m.Opening != mo {
			t.Fatalf("month %d totals %+v vs %d %d %d %d", m.N, m, mi, mp, mc, mo)
		}
		interest += m.Interest
		paid += m.Payment
	}
	// Acceptance: the planner's total interest equals the sum of its monthly interest rows.
	if p.TotalInterest != interest || p.TotalPaid != paid {
		t.Fatalf("total interest %d vs rows %d; paid %d vs %d", p.TotalInterest, interest, p.TotalPaid, paid)
	}
	for i := range perDebt {
		if perDebt[i] != p.DebtInterest[i] {
			t.Fatalf("debt %d interest %d vs %d", i, p.DebtInterest[i], perDebt[i])
		}
	}
	var owed int64
	for _, d := range in.Debts {
		owed += d.Balance
	}
	if p.Finished {
		for i, b := range bal {
			if b != 0 || p.PayoffMonth[i] == 0 {
				t.Fatalf("finished with debt %d at %d (payoff %d)", i, b, p.PayoffMonth[i])
			}
		}
		if paid != owed+interest {
			t.Fatalf("paid %d != owed %d + interest %d", paid, owed, interest)
		}
	}
}

func TestPlannerStrategiesAndRollover(t *testing.T) {
	debts := []Debt{
		{ID: "home", Balance: 300_000_000, RatePPM: 85_000, Min: MinRule{Fixed: 2_603_470}},
		{ID: "car", Balance: 40_000_000, RatePPM: 95_000, Min: MinRule{Fixed: 1_000_000}},
		{ID: "card", Balance: 8_000_000, RatePPM: 420_000, Min: MinRule{PercentBP: 500, Floor: 20_000}},
		{ID: "personal", Balance: 2_000_000, RatePPM: 140_000, Min: MinRule{Fixed: 100_000}},
	}
	in := PlanInput{Debts: debts, Extra: 1_000_000}
	plans := map[string]*Plan{}
	for _, s := range []string{StrategyAvalanche, StrategySnowball, StrategyMinimum} {
		in.Strategy = s
		p, err := Simulate(in)
		if err != nil {
			t.Fatal(err)
		}
		checkPlan(t, in, p)
		if !p.Finished {
			t.Fatalf("%s did not finish", s)
		}
		plans[s] = p
	}
	if got := plans[StrategyAvalanche].Order; got[0] != "card" || got[1] != "personal" || got[2] != "car" || got[3] != "home" {
		t.Fatalf("avalanche order %v", got)
	}
	if got := plans[StrategySnowball].Order; got[0] != "personal" || got[1] != "card" || got[2] != "car" || got[3] != "home" {
		t.Fatalf("snowball order %v", got)
	}
	// Avalanche never pays more interest than snowball; both beat minimums only.
	av, sb, mn := plans[StrategyAvalanche], plans[StrategySnowball], plans[StrategyMinimum]
	if av.TotalInterest > sb.TotalInterest || sb.TotalInterest >= mn.TotalInterest || av.Months >= mn.Months {
		t.Fatalf("interest av %d sb %d min %d; months %d vs %d", av.TotalInterest, sb.TotalInterest, mn.TotalInterest, av.Months, mn.Months)
	}
	// The budget stays constant: what a cleared debt freed rolls over.
	for _, m := range av.Rows[:av.Months-1] {
		if m.Payment != av.Budget {
			t.Fatalf("month %d paid %d, budget %d", m.N, m.Payment, av.Budget)
		}
	}
	// Custom order: the car first, then the rest by avalanche.
	in.Strategy, in.Order = StrategyCustom, []string{"car"}
	cu, err := Simulate(in)
	if err != nil {
		t.Fatal(err)
	}
	checkPlan(t, in, cu)
	if cu.Order[0] != "car" || cu.Order[1] != "card" {
		t.Fatalf("custom order %v", cu.Order)
	}
}

// A single loan paid at its EMI follows exactly its amortization schedule.
func TestPlannerMatchesLoanSchedule(t *testing.T) {
	tm := Terms{Principal: 100_000_000, RatePPM: 100_000, Tenure: 120, FirstDue: d("2027-01-05"), EMIDay: 5}
	s, _ := Build(tm, nil)
	in := PlanInput{Debts: []Debt{{ID: "l", Balance: tm.Principal, RatePPM: tm.RatePPM, Min: MinRule{Fixed: s.EMI}}}, Strategy: StrategyMinimum}
	p, err := Simulate(in)
	if err != nil {
		t.Fatal(err)
	}
	checkPlan(t, in, p)
	if p.Months != 120 || p.TotalInterest != s.Totals.Interest {
		t.Fatalf("planner %d months interest %d vs schedule %d", p.Months, p.TotalInterest, s.Totals.Interest)
	}
}

// A card whose minimum never covers its interest never finishes: the
// planner says so instead of looping forever.
func TestPlannerNeverFinishes(t *testing.T) {
	in := PlanInput{Debts: []Debt{{ID: "card", Balance: 10_000_000, RatePPM: 480_000, Min: MinRule{PercentBP: 100}}}, Strategy: StrategyMinimum}
	p, err := Simulate(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Finished || (p.Months != MaxPeriods && !p.Diverging) {
		t.Fatalf("finished %v after %d months", p.Finished, p.Months)
	}
	checkPlan(t, in, p)
	if _, err := Simulate(PlanInput{Extra: -1}); code(err) != CodeInvalid {
		t.Fatalf("negative extra: %v", err)
	}
}

func TestPlannerPropertyRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	for i := 0; i < 300; i++ {
		var debts []Debt
		for j := 0; j < 1+rng.Intn(6); j++ {
			b := 10_000 + rng.Int63n(50_000_000)
			dbt := Debt{ID: string(rune('a' + j)), Balance: b, RatePPM: rng.Int63n(450_000)}
			if rng.Intn(2) == 0 {
				dbt.Min = MinRule{Fixed: b/24 + 1}
			} else {
				dbt.Min = MinRule{PercentBP: 200 + rng.Int63n(800), Floor: 10_000}
			}
			debts = append(debts, dbt)
		}
		in := PlanInput{Debts: debts, Strategy: []string{StrategyAvalanche, StrategySnowball, StrategyMinimum}[rng.Intn(3)], Extra: rng.Int63n(500_000)}
		p, err := Simulate(in)
		if err != nil {
			t.Fatal(err)
		}
		checkPlan(t, in, p)
	}
}

func TestMinRule(t *testing.T) {
	r := MinRule{PercentBP: 500, Floor: 20_000}
	if r.Due(1_000_000) != 50_000 || r.Due(100_000) != 20_000 || r.Due(5_000) != 5_000 {
		t.Fatal("card minimum")
	}
	if (MinRule{Fixed: 30_000}).Due(10_000) != 10_000 {
		t.Fatal("fixed minimum capped at the balance")
	}
}
