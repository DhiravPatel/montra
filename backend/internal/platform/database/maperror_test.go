package database

import (
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"montra/backend/internal/platform/apperr"
)

func TestMapErrorReportsPermissionDenials(t *testing.T) {
	var n atomic.Int32
	OnPermissionDenied(func() { n.Add(1) })
	t.Cleanup(func() { OnPermissionDenied(func() {}) })

	rls := fmt.Errorf("insert: %w", &pgconn.PgError{Code: SQLStateInsufficientPriv, Message: "new row violates row-level security policy"})
	var ae *apperr.Error
	if !errors.As(MapError(rls), &ae) || ae.Status != http.StatusForbidden {
		t.Fatalf("RLS denial must map to 403, got %v", MapError(rls))
	}
	if n.Load() != 1 {
		t.Fatalf("denial callback calls = %d", n.Load())
	}
	_ = MapError(&pgconn.PgError{Code: "23505"})
	if n.Load() != 1 {
		t.Fatal("other errors must not count as denials")
	}
}

// The Reimbursement Claims guard trigger (ADR-060) answers 422
// claim_linked on any path that did not check first; other check
// violations stay internal errors.
func TestMapErrorClaimLinkGuard(t *testing.T) {
	guard := fmt.Errorf("update: %w", &pgconn.PgError{Code: SQLStateCheckViolation, ConstraintName: "transactions_claim_link",
		Message: "this transaction is linked to a reimbursement claim"})
	var ae *apperr.Error
	if !errors.As(MapError(guard), &ae) || ae.Status != http.StatusUnprocessableEntity || len(ae.Details) != 1 || ae.Details[0].Code != "claim_linked" {
		t.Fatalf("guard = %v", MapError(guard))
	}
	other := &pgconn.PgError{Code: SQLStateCheckViolation, ConstraintName: "transactions_amount_check"}
	if !errors.As(MapError(other), &ae) || ae.Status != http.StatusInternalServerError {
		t.Fatalf("other check violation = %v", MapError(other))
	}
}
