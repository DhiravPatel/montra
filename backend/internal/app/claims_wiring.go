package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/automation"
	"montra/backend/internal/claims"
)

// wireClaims connects Reimbursement Claims (§3.43, ADR-060) to the features
// that show its figures without depending on it: the reimbursement view of
// spending (Dashboard, Analytics and, through the report readers, Reports
// use the person's setting when a request does not choose net or gross)
// and "Owed by employers" as a recorded receivable in net worth
// (/analytics/accounts). Finance keeps the claim figures on the
// transactions themselves (claimlinks.go), so the analytics SQL and the
// rollups read them without a join. Search reads the claims tables
// directly; export and deletion are in internal/privacy. Run it after the
// report readers exist.
func wireClaims(s *Services) {
	view := func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (bool, error) {
		return claims.NetViewInTx(ctx, tx, uid)
	}
	owed := func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]int64, error) {
		return claims.OwedByEmployersInTx(ctx, tx, uid)
	}
	targets := []*analytics.Service{s.Analytics}
	if s.Reports != nil && s.Reports.Readers != nil && s.Reports.Readers.Analytics != nil {
		targets = append(targets, s.Reports.Readers.Analytics)
	}
	for _, a := range targets {
		a.ReimbursementView = view
		a.OwedByEmployers = owed
	}
	// Automation Rules' "mark reimbursable" action (§3.41, ADR-058): Claims
	// owns the mark (a payer label found or created; refusals such as an
	// expense already in a claim are reported as a skipped action).
	if s.Automation != nil && s.Claims != nil {
		s.Automation.Reimbursements = s.Claims
	}
}

var _ automation.ReimbursementMarker = (*claims.Service)(nil)
