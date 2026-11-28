package iou

import (
	"errors"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// The spec's worked example: ₹10,000 at 12 % for 45 days is ₹147.9452…,
// shown as ₹147.95 with the rounding difference disclosed.
func TestInterestActual365SpecExample(t *testing.T) {
	r, err := Compute(Terms{PrincipalMinor: 1_000_000, GivenOn: d("2026-01-01"), RateBP: 1200}, nil, d("2026-02-15"))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Segments) != 1 || r.Segments[0].Days != 45 || r.Segments[0].PrincipalMinor != 1_000_000 {
		t.Fatalf("segments: %+v", r.Segments)
	}
	if got := FormatExact(r.AccruedExact, 6); got != "14794.520548" {
		t.Fatalf("exact interest %s", got)
	}
	if r.Accrued != 14795 || r.Remaining != 1_014_795 || r.InterestOutstanding != 14795 {
		t.Fatalf("rounded %d remaining %d", r.Accrued, r.Remaining)
	}
	// rounding difference = exact − rounded = −0.479452 paise
	if got := FormatExact(r.RoundingDelta(), 6); got != "-0.479452" {
		t.Fatalf("rounding delta %s", got)
	}
}

func TestRoundHalfAwayFromZero(t *testing.T) {
	// 365 minor at 10000 bp (100 %) for 1 day = exactly 1 minor; 182.5 → half.
	// principal 73 at 25000 bp for 1 day = 73*25000/3650000 = 0.5 → rounds to 1.
	r, err := Compute(Terms{PrincipalMinor: 73, GivenOn: d("2026-01-01"), RateBP: 25000}, nil, d("2026-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if FormatExact(r.AccruedExact, 6) != "0.5" || r.Accrued != 1 {
		t.Fatalf("half must round away from zero: exact %s rounded %d", FormatExact(r.AccruedExact, 6), r.Accrued)
	}
	// 0.4999… rounds down.
	r, _ = Compute(Terms{PrincipalMinor: 72, GivenOn: d("2026-01-01"), RateBP: 25000}, nil, d("2026-01-02"))
	if r.Accrued != 0 {
		t.Fatalf("below half rounds down, got %d", r.Accrued)
	}
}

func TestNoInterestIsExactPrincipal(t *testing.T) {
	r, err := Compute(Terms{PrincipalMinor: 50_000, GivenOn: d("2026-01-01")}, []Event{
		{Kind: EventRepayment, Date: d("2026-02-01"), Amount: 20_000},
		{Kind: EventForgiveness, Date: d("2026-03-01"), Amount: 5_000},
	}, d("2026-12-31"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Remaining != 25_000 || r.Accrued != 0 || len(r.Segments) != 0 || r.Repaid != 20_000 || r.Forgiven != 5_000 {
		t.Fatalf("%+v", r)
	}
	if r.Applied[0].RemainingAfter != 30_000 || r.Applied[1].RemainingAfter != 25_000 {
		t.Fatalf("remaining after: %+v", r.Applied)
	}
}

// Repayments go to the interest outstanding at their date first, and
// principal paid down stops accruing interest from that date.
func TestInterestFirstAllocation(t *testing.T) {
	terms := Terms{PrincipalMinor: 3_650_000, GivenOn: d("2026-01-01"), RateBP: 1000} // 10 %: 1,000 minor a day
	r, err := Compute(terms, []Event{
		{Ref: "a", Kind: EventRepayment, Date: d("2026-01-11"), Amount: 4_000},     // 10 days: 10,000 interest due → all interest
		{Ref: "b", Kind: EventRepayment, Date: d("2026-01-21"), Amount: 1_016_000}, // +10,000 → 16,000 interest, 1,000,000 principal
	}, d("2026-01-31"))
	if err != nil {
		t.Fatal(err)
	}
	a, b := r.Applied[0], r.Applied[1]
	if a.Interest != 4_000 || a.Principal != 0 || a.AccruedRounded != 10_000 {
		t.Fatalf("first: %+v", a)
	}
	if b.Interest != 16_000 || b.Principal != 1_000_000 || b.AccruedRounded != 20_000 {
		t.Fatalf("second: %+v", b)
	}
	// Last 10 days on 2,650,000: 726.027… a day → 7,260.27… → 7,260.
	if r.PrincipalRemaining != 2_650_000 || r.Accrued != 27_260 || r.InterestOutstanding != 7_260 || r.Remaining != 2_657_260 {
		t.Fatalf("result: %+v", r)
	}
	if len(r.Segments) != 3 || r.Segments[2].PrincipalMinor != 2_650_000 {
		t.Fatalf("segments: %+v", r.Segments)
	}
}

func TestExceedsRemainingIncludingInterest(t *testing.T) {
	terms := Terms{PrincipalMinor: 3_650_000, GivenOn: d("2026-01-01"), RateBP: 1000}
	// 10 days later 3,660,000 is due: exactly that settles, one more is refused.
	r, err := Compute(terms, []Event{{Kind: EventRepayment, Date: d("2026-01-11"), Amount: 3_660_000}}, d("2026-06-01"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Remaining != 0 || r.ClosedOn == nil || !r.ClosedOn.Equal(d("2026-01-11")) || r.ClosedBy != EventRepayment {
		t.Fatalf("must settle on the repayment date and stop accruing: %+v", r)
	}
	if r.Accrued != 10_000 || !r.AccrualEnd.Equal(d("2026-01-11")) {
		t.Fatalf("interest must stop at the closing date: accrued %d end %s", r.Accrued, r.AccrualEnd)
	}
	_, err = Compute(terms, []Event{{Kind: EventRepayment, Date: d("2026-01-11"), Amount: 3_660_001}}, d("2026-06-01"))
	var ex *ExceedsError
	if !errors.As(err, &ex) || ex.Remaining != 3_660_000 || ex.Index != 0 {
		t.Fatalf("expected ExceedsError(3660000), got %v", err)
	}
	// Anything after closing exceeds.
	_, err = Compute(terms, []Event{{Kind: EventRepayment, Date: d("2026-01-11"), Amount: 3_660_000},
		{Kind: EventRepayment, Date: d("2026-01-12"), Amount: 1}}, d("2026-06-01"))
	if !errors.As(err, &ex) || ex.Index != 1 || ex.Remaining != 0 {
		t.Fatalf("event after close: %v", err)
	}
}

func TestEventBeforeGivenRejected(t *testing.T) {
	_, err := Compute(Terms{PrincipalMinor: 100, GivenOn: d("2026-05-01")}, []Event{{Kind: EventRepayment, Date: d("2026-04-30"), Amount: 1}}, d("2026-06-01"))
	if !errors.Is(err, ErrBeforeGiven) {
		t.Fatalf("got %v", err)
	}
	if _, err := Compute(Terms{PrincipalMinor: 0, GivenOn: d("2026-05-01")}, nil, d("2026-06-01")); !errors.Is(err, ErrInvalidTerms) {
		t.Fatalf("zero principal: %v", err)
	}
}

func TestForgiveWholeRemainingCloses(t *testing.T) {
	terms := Terms{PrincipalMinor: 100_000, GivenOn: d("2026-01-01"), RateBP: 1200}
	before, _ := Compute(terms, nil, d("2026-03-01"))
	r, err := Compute(terms, []Event{{Kind: EventForgiveness, Date: d("2026-03-01"), Amount: before.Remaining}}, d("2026-09-01"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Remaining != 0 || r.ClosedBy != EventForgiveness || r.Forgiven != before.Remaining {
		t.Fatalf("%+v", r)
	}
}

// Property: at every point of the timeline remaining equals principal +
// rounded accrued interest − repayments − forgiven, never goes negative,
// and the allocation parts add up.
func TestRemainingInvariantRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for n := 0; n < 3000; n++ {
		principal := int64(rng.Intn(5_000_000) + 1)
		rate := int64(0)
		if rng.Intn(3) > 0 {
			rate = int64(rng.Intn(5000) + 1)
		}
		given := d("2025-01-01").AddDate(0, 0, rng.Intn(300))
		terms := Terms{PrincipalMinor: principal, GivenOn: given, RateBP: rate}
		var events []Event
		day := given
		for k := 0; k < rng.Intn(8); k++ {
			day = day.AddDate(0, 0, rng.Intn(60))
			probe, err := Compute(terms, events, day)
			if err != nil {
				t.Fatal(err)
			}
			if probe.Remaining == 0 {
				break
			}
			amt := int64(rng.Intn(int(probe.Remaining))) + 1
			kind := EventRepayment
			if rng.Intn(4) == 0 {
				kind = EventForgiveness
			}
			events = append(events, Event{Kind: kind, Date: day, Amount: amt})
		}
		r, err := Compute(terms, events, day.AddDate(0, 0, rng.Intn(400)))
		if err != nil {
			t.Fatalf("case %d: %v", n, err)
		}
		var paid int64
		for i, a := range r.Applied {
			paid += a.Amount
			if a.Interest+a.Principal != a.Amount || a.Interest < 0 || a.Principal < 0 {
				t.Fatalf("case %d: allocation %+v", n, a)
			}
			if want := principal + a.AccruedRounded - paid; a.RemainingAfter != want || a.RemainingAfter < 0 {
				t.Fatalf("case %d event %d: remaining %d want %d", n, i, a.RemainingAfter, want)
			}
		}
		if want := principal + r.Accrued - r.Repaid - r.Forgiven; r.Remaining != want || r.Remaining < 0 {
			t.Fatalf("case %d: remaining %d want %d", n, r.Remaining, want)
		}
		if r.InterestPaid+r.PrincipalPaid != r.Repaid+r.Forgiven || r.PrincipalRemaining != principal-r.PrincipalPaid {
			t.Fatalf("case %d: parts %+v", n, r)
		}
		sum := new(big.Rat)
		for _, s := range r.Segments {
			sum.Add(sum, s.Exact)
		}
		if sum.Cmp(r.AccruedExact) != 0 {
			t.Fatalf("case %d: segments do not add up to the accrued interest", n)
		}
	}
}

func TestStateMachines(t *testing.T) {
	ok := [][2]string{{StatusDraft, StatusPendingConfirmation}, {StatusDraft, StatusOpen}, {StatusPendingConfirmation, StatusOpen},
		{StatusPendingConfirmation, StatusDeclined}, {StatusOpen, StatusSettled}, {StatusOpen, StatusForgiven}}
	for _, p := range ok {
		if !CanTransition(p[0], p[1]) {
			t.Errorf("%s → %s must be allowed", p[0], p[1])
		}
	}
	bad := [][2]string{{StatusDraft, StatusSettled}, {StatusPendingConfirmation, StatusSettled}, {StatusOpen, StatusDeclined},
		{StatusSettled, StatusOpen}, {StatusDeclined, StatusOpen}, {StatusForgiven, StatusOpen}, {StatusOpen, StatusPendingConfirmation}}
	for _, p := range bad {
		if CanTransition(p[0], p[1]) {
			t.Errorf("%s → %s must be refused", p[0], p[1])
		}
	}
	for _, s := range []string{StatusSettled, StatusDeclined, StatusForgiven} {
		if !IsFinal(s) {
			t.Errorf("%s is final", s)
		}
	}
	if !CanTransitionItem(ItemLent, ItemReturned) || !CanTransitionItem(ItemLent, ItemGivenAway) || !CanTransitionItem(ItemLent, ItemClosedWithNote) {
		t.Error("lent items can be returned, closed or given away")
	}
	if CanTransitionItem(ItemReturned, ItemLent) || CanTransitionItem(ItemGivenAway, ItemReturned) {
		t.Error("final item states do not change")
	}
}

func TestOverdue(t *testing.T) {
	p := d("2026-03-10")
	if IsOverdue(StatusOpen, &p, d("2026-03-10")) {
		t.Error("due today is not overdue")
	}
	if !IsOverdue(StatusOpen, &p, d("2026-03-11")) {
		t.Error("the day after is overdue")
	}
	if IsOverdue(StatusSettled, &p, d("2026-04-01")) || IsOverdue(StatusOpen, nil, d("2026-04-01")) {
		t.Error("settled or undated IOUs are never overdue")
	}
}

func TestFormatExact(t *testing.T) {
	cases := map[string]string{"1/3": "0.333333", "-1/2": "-0.5", "10": "10", "2/3": "0.666667", "-1/3000000": "0"}
	for in, want := range cases {
		r, _ := new(big.Rat).SetString(in)
		if got := FormatExact(r, 6); got != want {
			t.Errorf("FormatExact(%s) = %s, want %s", in, got, want)
		}
	}
}
