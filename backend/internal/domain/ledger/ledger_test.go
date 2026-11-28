package ledger

import (
	"errors"
	"testing"
)

func TestClassifyExcludesTransfersAndCountsGroupShare(t *testing.T) {
	share := int64(1000)
	if c := Classify(TypeGroupExpense, 3000, &share); c.ExpenseMinor != 1000 {
		t.Fatalf("group expense should count only the payer's share, got %d", c.ExpenseMinor)
	}
	for _, typ := range []string{TypeTransfer, TypeAdjustment, TypeOpeningBalance, TypeSettlement, TypeLendingTransfer, TypeKittyTransfer} {
		if c := Classify(typ, 500, nil); !c.Excluded || c.ExpenseMinor != 0 || c.IncomeMinor != 0 {
			t.Errorf("%s must be excluded from income/expense", typ)
		}
	}
	if c := Classify(TypeRefund, 200, nil); c.RefundMinor != 200 || c.IncomeMinor != 0 {
		t.Fatal("refund must be contra-expense, not income")
	}
}

func TestDirectionAndTransitions(t *testing.T) {
	if err := ValidateDirection(TypeExpense, Inflow); !errors.Is(err, ErrDirection) {
		t.Fatal("expense inflow accepted")
	}
	if err := ValidateDirection(TypeAdjustment, Inflow); err != nil {
		t.Fatal(err)
	}
	if !CanTransition(StatusPosted, StatusVoided) || !CanTransition(StatusVoided, StatusPosted) {
		t.Fatal("void/restore transitions must be allowed")
	}
	if CanTransition(StatusPosted, StatusDraft) {
		t.Fatal("posted → draft must be rejected")
	}
	if SignedAmount(Outflow, 100) != -100 || SignedAmount(Inflow, 100) != 100 {
		t.Fatal("sign convention")
	}
}

func TestRefundCap(t *testing.T) {
	if err := CheckRefundCap(1000, 600, 400, false); err != nil {
		t.Fatal("exact cap must be allowed")
	}
	if err := CheckRefundCap(1000, 600, 401, false); !errors.Is(err, ErrRefundCap) {
		t.Fatal("over-refund accepted")
	}
	if err := CheckRefundCap(1000, 600, 401, true); err != nil {
		t.Fatal("explicit correction must bypass the cap")
	}
}

func TestClassifyClaimsCountsEmployerMoneyOnce(t *testing.T) {
	// A payment settling claims in full is neither income nor spending.
	if c := ClassifyClaims(TypeReimbursement, 10000, nil, ClaimFigures{Settled: 10000}, true); !c.Excluded || c.IncomeMinor != 0 || c.RefundMinor != 0 {
		t.Fatalf("settled payment = %+v", c)
	}
	// The part above the claims is other income, in both views.
	for _, net := range []bool{true, false} {
		if c := ClassifyClaims(TypeReimbursement, 10500, nil, ClaimFigures{Settled: 10000}, net); c.IncomeMinor != 500 || c.RefundMinor != 0 {
			t.Fatalf("payment with extra (net %v) = %+v", net, c)
		}
	}
	// A reimbursement linked to its original expense (no claim) still reduces spending.
	if c := ClassifyClaims(TypeReimbursement, 700, nil, ClaimFigures{}, true); c.RefundMinor != 700 || c.IncomeMinor != 0 {
		t.Fatalf("plain reimbursement = %+v", c)
	}
	// The reimbursed part of an expense leaves spending only in the net view.
	if c := ClassifyClaims(TypeExpense, 4000, nil, ClaimFigures{Reimbursed: 2500}, true); c.ExpenseMinor != 4000 || c.RefundMinor != 2500 {
		t.Fatalf("net expense = %+v", c)
	}
	if c := ClassifyClaims(TypeExpense, 4000, nil, ClaimFigures{Reimbursed: 2500}, false); c.ExpenseMinor != 4000 || c.RefundMinor != 0 {
		t.Fatalf("gross expense = %+v", c)
	}
}
