package groups

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Automation Rules (docs/WAVE3_FEATURES.md §5, ADR-058) can propose adding
// a transaction to a group. Nothing is shared until the person confirms the
// proposal; confirming records the group expense with CreateExpenseInTx,
// inside the confirmation's transaction. The app wires these methods in;
// groups never depend on automation.

// MemberGroup is a group a person is an active member of.
type MemberGroup struct {
	ID          uuid.UUID
	Name        string
	Currency    string
	MemberCount int // active members
}

// MemberGroupsInTx lists the active groups uid is an active member of. It
// reads by user, so it works for the API (RLS as uid) and the worker.
func (s *Service) MemberGroupsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]MemberGroup, error) {
	rows, err := tx.Query(ctx, `select g.id, g.name, g.base_currency,
		(select count(*) from group_members x where x.group_id = g.id and x.status = 'active')::int
		from groups g join group_members m on m.group_id = g.id
		where m.user_id = $1 and m.status = 'active' and g.status = 'active' order by g.name, g.id`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (MemberGroup, error) {
		var g MemberGroup
		err := r.Scan(&g.ID, &g.Name, &g.Currency, &g.MemberCount)
		return g, err
	})
}

// ActiveMemberIDsInTx lists the active members of a group the caller (RLS
// identity) belongs to, for an equal split.
func (s *Service) ActiveMemberIDsInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]uuid.UUID, error) {
	if _, _, err := requireMember(ctx, tx, groupID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select user_id from group_members where group_id = $1 and status = 'active' order by joined_at, user_id`, groupID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
