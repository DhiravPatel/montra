package cards

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cardcycle"
)

// HealthCard is one managed, active card as the Money Health Check reads
// it (Card utilization and Debt load, §3.53).
type HealthCard struct {
	AccountID   uuid.UUID
	Name        string
	Currency    string
	Outstanding int64  // what is owed on the card today (0 when in credit)
	Limit       *int64 // nil when no credit limit is recorded
	// LatestStatement is the newest recorded statement that is not voided
	// (nil when none is recorded).
	LatestStatement *HealthStatement
}

// HealthStatement is a recorded statement's minimum due.
type HealthStatement struct {
	StatementDate time.Time
	DueDate       time.Time
	MinimumDue    int64
}

// HealthCardsInTx lists uid's managed cards that are not archived and
// whose account is active, in display order, inside tx. Read-only.
func HealthCardsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]HealthCard, error) {
	list, err := listCards(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select distinct on (s.account_id) s.account_id, s.statement_date, s.due_date, s.minimum_due_minor
		from card_statements s where s.user_id = $1 and s.voided_at is null order by s.account_id, s.statement_date desc`, uid)
	if err != nil {
		return nil, err
	}
	latest := map[uuid.UUID]HealthStatement{}
	for rows.Next() {
		var id uuid.UUID
		var st HealthStatement
		if err := rows.Scan(&id, &st.StatementDate, &st.DueDate, &st.MinimumDue); err != nil {
			rows.Close()
			return nil, err
		}
		st.StatementDate, st.DueDate = cardcycle.Day(st.StatementDate), cardcycle.Day(st.DueDate)
		latest[id] = st
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []HealthCard{}
	for _, c := range list {
		if c.archivedAt != nil || c.status != "active" {
			continue
		}
		h := HealthCard{AccountID: c.id, Name: c.name, Currency: c.currency, Outstanding: c.outstanding(), Limit: c.limit}
		if st, ok := latest[c.id]; ok {
			st := st
			h.LatestStatement = &st
		}
		out = append(out, h)
	}
	return out, nil
}
