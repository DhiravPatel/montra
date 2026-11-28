package goals

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
)

// PlanContributionInTx adds a *planned* contribution of amountMinor in
// currency by uid to goalID inside the caller's transaction, through the
// same rules as POST /goals/{id}/contributions with status planned (access,
// active goal). A planned contribution is an intention: it is never counted
// as saved until the person records it. Another feature (Think Twice "plan
// it into a goal") calls it; the goal must be in the same currency (422
// goal_currency_mismatch), because amounts are never converted silently.
func (s *Service) PlanContributionInTx(ctx context.Context, tx pgx.Tx, uid, goalID uuid.UUID, amountMinor int64, currency, note string) (uuid.UUID, error) {
	var cur string
	err := tx.QueryRow(ctx, `select currency from goals where id = $1 and montra.goal_access(id) is not null`, goalID).Scan(&cur)
	if database.IsNoRows(err) {
		return uuid.Nil, apperr.NotFound("goal")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if cur != currency {
		return uuid.Nil, apperr.Rule("goal_currency_mismatch", "Choose a goal in "+currency+": amounts are never converted between currencies.",
			map[string]string{"goal_currency": cur, "currency": currency})
	}
	return s.addContribution(ctx, tx, uid, goalID, GoalContributionInput{Kind: "contribution", Status: "planned",
		Amount: money.Format(amountMinor, currency), Note: note})
}

// VoidPlannedInTx voids uid's contribution id when it is still planned and
// reports whether it did. A contribution the person has since recorded is a
// real record of money set aside and is left untouched.
func (s *Service) VoidPlannedInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (bool, error) {
	var goalID uuid.UUID
	err := tx.QueryRow(ctx, `update goal_contributions set voided_at = now() where id = $1 and user_id = $2 and status = 'planned'
		and voided_at is null returning goal_id`, id, uid).Scan(&goalID)
	if database.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var owner uuid.UUID
	if err := tx.QueryRow(ctx, `select owner_user_id from goals where id = $1`, goalID).Scan(&owner); err != nil {
		return false, err
	}
	if err := audit.Record(ctx, tx, audit.Event{UserID: &owner, ActorUserID: &uid, EntityType: "goal_contribution", EntityID: &id, Action: "voided"}); err != nil {
		return false, err
	}
	return true, s.evaluate(ctx, tx, goalID)
}
