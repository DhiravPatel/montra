package claimcalc

import (
	"errors"
	"testing"
	"time"
)

func TestTransitions(t *testing.T) {
	allowed := map[[2]string]bool{
		{StatusDraft, StatusSubmitted}: true, {StatusDraft, StatusCancelled}: true,
		{StatusSubmitted, StatusApproved}: true, {StatusSubmitted, StatusCancelled}: true,
		{StatusApproved, StatusPaid}: true, {StatusApproved, StatusClosed}: true, {StatusApproved, StatusCancelled}: true,
		{StatusPaid, StatusApproved}: true, {StatusPaid, StatusClosed}: true,
	}
	for _, from := range Statuses() {
		for _, to := range Statuses() {
			if got := CanTransition(from, to); got != allowed[[2]string{from, to}] {
				t.Errorf("%s → %s = %v", from, to, got)
			}
		}
	}
	for _, s := range []string{StatusDraft, StatusSubmitted, StatusApproved} {
		if !Open(s) || !Live(s) {
			t.Errorf("%s should be open and live", s)
		}
	}
	for _, s := range []string{StatusPaid, StatusClosed} {
		if Open(s) || !Live(s) {
			t.Errorf("%s should be live and not open", s)
		}
	}
	if Open(StatusCancelled) || Live(StatusCancelled) {
		t.Error("a cancelled claim holds nothing")
	}
}

func TestClaimable(t *testing.T) {
	if v, err := Claimable(10000, 2500); err != nil || v != 7500 {
		t.Fatalf("claimable = %d %v", v, err)
	}
	if _, err := Claimable(10000, 10000); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("fully refunded: %v", err)
	}
	if _, err := Claimable(-1, 0); !errors.Is(err, ErrNegative) {
		t.Fatal("negative amount accepted")
	}
}

func TestItemAmountSameCurrencyAndFX(t *testing.T) {
	c, err := ItemAmount(125050, "INR", "INR", "")
	if err != nil || c.ClaimMinor != 125050 || c.Rate != "" {
		t.Fatalf("same currency: %+v %v", c, err)
	}
	if _, err := ItemAmount(100, "INR", "INR", "1.5"); !errors.Is(err, ErrRateNotAllowed) {
		t.Fatalf("a rate in the claim currency: %v", err)
	}
	if _, err := ItemAmount(100, "USD", "INR", ""); !errors.Is(err, ErrRateRequired) {
		t.Fatalf("another currency without a rate: %v", err)
	}
	for _, bad := range []string{"0", "-2", "abc", "1e3", "1/3"} {
		if _, err := ItemAmount(100, "USD", "INR", bad); !errors.Is(err, ErrRate) {
			t.Fatalf("rate %q: %v", bad, err)
		}
	}
	// $12.35 at ₹83.255 = ₹1,028.19925 → ₹1,028.20 (half away from zero).
	c, err = ItemAmount(1235, "USD", "INR", "83.2550")
	if err != nil || c.ClaimMinor != 102820 || c.Rate != "83.255" || c.RoundingDelta != "-0.075" {
		t.Fatalf("usd→inr: %+v %v", c, err)
	}
	// Exponents differ: ¥1,000 at 0.5543 INR per yen = ₹554.30; $10.00 at 150.125 JPY = ¥1,501 (1,501.25).
	if c, _ := ItemAmount(1000, "JPY", "INR", "0.5543"); c.ClaimMinor != 55430 {
		t.Fatalf("jpy→inr = %d", c.ClaimMinor)
	}
	if c, _ := ItemAmount(1000, "USD", "JPY", "150.125"); c.ClaimMinor != 1501 {
		t.Fatalf("usd→jpy = %d", c.ClaimMinor)
	}
	// Three-decimal currency: 1.000 BHD at 220.5 INR.
	if c, _ := ItemAmount(1000, "BHD", "INR", "220.5"); c.ClaimMinor != 22050 {
		t.Fatalf("bhd→inr = %d", c.ClaimMinor)
	}
}

func TestApprovedLimits(t *testing.T) {
	if err := CheckApproved(5000, 5000); err != nil {
		t.Fatal(err)
	}
	if err := CheckApproved(5000, 1); err != nil {
		t.Fatal(err)
	}
	if err := CheckApproved(5000, 5001); !errors.Is(err, ErrApprovedTooHigh) {
		t.Fatalf("above the claim amount: %v", err)
	}
	if err := CheckApproved(5000, 0); !errors.Is(err, ErrApprovedNotZero) {
		t.Fatalf("zero approval: %v", err)
	}
}

func TestComputeOutstandingRejectedNeverCount(t *testing.T) {
	items := []Item{
		{ClaimMinor: 10000, Decision: DecisionApproved, ApprovedMinor: 8000},
		{ClaimMinor: 5000, Decision: DecisionRejected},
		{ClaimMinor: 2500, Decision: DecisionApproved, ApprovedMinor: 2500},
	}
	tot, err := Compute(StatusApproved, items, []Payment{{AmountMinor: 3000}, {AmountMinor: 1500}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tot.Claimed != 17500 || tot.Approved != 10500 || tot.Rejected != 5000 || tot.Paid != 4500 || tot.Outstanding != 6000 {
		t.Fatalf("totals = %+v", tot)
	}
	if tot.Outstanding != tot.Approved-tot.Paid {
		t.Fatal("outstanding is not approved − paid")
	}
	tot, _ = Compute(StatusSubmitted, []Item{{ClaimMinor: 700}, {ClaimMinor: 300}}, nil, 0)
	if tot.AwaitingApproval != 1000 || tot.Outstanding != 0 {
		t.Fatalf("submitted = %+v", tot)
	}
	tot, _ = Compute(StatusClosed, items, []Payment{{AmountMinor: 4500}}, 6000)
	if tot.Outstanding != 0 || tot.WrittenOff != 6000 {
		t.Fatalf("closed short = %+v", tot)
	}
	if _, err := Compute(StatusApproved, items, []Payment{{AmountMinor: 10501}}, 0); !errors.Is(err, ErrPaidAboveApprove) {
		t.Fatalf("paid above approved: %v", err)
	}
}

func TestApplyPaymentAndOverpay(t *testing.T) {
	if a, o, err := ApplyPayment(6000, 2000, false); err != nil || a != 2000 || o != 0 {
		t.Fatalf("partial: %d %d %v", a, o, err)
	}
	if a, o, err := ApplyPayment(6000, 6000, false); err != nil || a != 6000 || o != 0 {
		t.Fatalf("exact: %d %d %v", a, o, err)
	}
	if _, _, err := ApplyPayment(6000, 6001, false); !errors.Is(err, ErrOverpaid) {
		t.Fatalf("overpaid: %v", err)
	}
	if a, o, err := ApplyPayment(6000, 6500, true); err != nil || a != 6000 || o != 500 {
		t.Fatalf("extra as other income: %d %d %v", a, o, err)
	}
	if _, _, err := ApplyPayment(0, 100, true); !errors.Is(err, ErrNothingOwed) {
		t.Fatalf("nothing owed: %v", err)
	}
	if _, _, err := ApplyPayment(100, 0, false); !errors.Is(err, ErrNegative) {
		t.Fatalf("zero payment: %v", err)
	}
}

func TestAllocate(t *testing.T) {
	cases := []struct {
		paid     int64
		approved []int64
		want     []int64
	}{
		{0, []int64{100, 200}, []int64{0, 0}},
		{300, []int64{100, 200}, []int64{100, 200}},
		{150, []int64{100, 200}, []int64{50, 100}},
		{100, []int64{1, 1, 1}, nil}, // above the approved total
		{2, []int64{1, 1, 1}, []int64{1, 1, 0}},
		{10, []int64{3, 3, 3, 0}, []int64{3, 3, 3, 0}}, // paid > total
		{7, []int64{3, 3, 3}, []int64{3, 2, 2}},
		{1000, []int64{333, 333, 334, 0}, nil},
	}
	for _, c := range cases {
		got, err := Allocate(c.paid, c.approved)
		var total int64
		for _, a := range c.approved {
			total += a
		}
		if c.paid > total {
			if !errors.Is(err, ErrPaidAboveApprove) {
				t.Fatalf("Allocate(%d, %v) error = %v", c.paid, c.approved, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for i, g := range got {
			sum += g
			if g < 0 || g > c.approved[i] {
				t.Fatalf("Allocate(%d, %v) = %v: item %d out of range", c.paid, c.approved, got, i)
			}
		}
		if sum != c.paid {
			t.Fatalf("Allocate(%d, %v) = %v adds up to %d", c.paid, c.approved, got, sum)
		}
		if c.want != nil {
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("Allocate(%d, %v) = %v, want %v", c.paid, c.approved, got, c.want)
				}
			}
		}
	}
	// Exhaustive small check: shares always add up and stay within approval.
	for paid := int64(0); paid <= 20; paid++ {
		got, err := Allocate(paid, []int64{7, 0, 5, 8})
		if err != nil {
			t.Fatal(err)
		}
		if got[1] != 0 || got[0]+got[2]+got[3] != paid {
			t.Fatalf("paid %d → %v", paid, got)
		}
	}
}

func TestReimbursedFXItemsExact(t *testing.T) {
	usd := Item{ExpenseMinor: 1235, ExpenseCurrency: "USD", ClaimCurrency: "INR", Rate: "83.255", ClaimMinor: 102820,
		Decision: DecisionApproved, ApprovedMinor: 102820}
	inr := Item{ExpenseMinor: 50000, ExpenseCurrency: "INR", ClaimCurrency: "INR", ClaimMinor: 50000,
		Decision: DecisionApproved, ApprovedMinor: 40000}
	rej := Item{ExpenseMinor: 9900, ExpenseCurrency: "INR", ClaimCurrency: "INR", ClaimMinor: 9900, Decision: DecisionRejected}
	items := []Item{usd, inr, rej}
	// Paid in full: every approved item comes back exactly; the USD expense
	// leaves spending in full (not a rounded conversion).
	claim, exp, err := Reimbursed(items, 142820)
	if err != nil {
		t.Fatal(err)
	}
	if claim[0] != 102820 || claim[1] != 40000 || claim[2] != 0 || exp[0] != 1235 || exp[1] != 40000 || exp[2] != 0 {
		t.Fatalf("paid in full: claim %v expense %v", claim, exp)
	}
	// Half paid: shares in proportion; the USD share goes back at the item's rate.
	claim, exp, err = Reimbursed(items, 71410)
	if err != nil {
		t.Fatal(err)
	}
	if claim[0]+claim[1] != 71410 || claim[0] != 51410 || claim[1] != 20000 {
		t.Fatalf("half paid: claim %v", claim)
	}
	// ₹514.10 / 83.255 = $6.1750… → $6.18.
	if exp[0] != 618 || exp[1] != 20000 {
		t.Fatalf("half paid: expense %v", exp)
	}
	if v, _ := Back(usd, 102819); v > usd.ExpenseMinor {
		t.Fatalf("back conversion above the expense: %d", v)
	}
}

func TestReminderDue(t *testing.T) {
	sub := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if ReminderDue(StatusSubmitted, sub, sub.AddDate(0, 0, 29), true) {
		t.Fatal("due before 30 days")
	}
	if !ReminderDue(StatusSubmitted, sub, sub.AddDate(0, 0, 30), true) || !ReminderDue(StatusApproved, sub, sub.AddDate(0, 0, 45), true) {
		t.Fatal("not due at 30 days")
	}
	if ReminderDue(StatusSubmitted, sub, sub.AddDate(0, 0, 40), false) {
		t.Fatal("due although turned off")
	}
	for _, s := range []string{StatusDraft, StatusPaid, StatusClosed, StatusCancelled} {
		if ReminderDue(s, sub, sub.AddDate(0, 1, 0), true) {
			t.Fatalf("due for a %s claim", s)
		}
	}
	if n := WaitingDays(sub, sub.AddDate(0, 0, 31).Add(23*time.Hour)); n != 31 {
		t.Fatalf("waiting days = %d", n)
	}
}
