package weeklyreview

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// exportQueries are the person's Weekly Review records for the data export
// (R4): finished reviews with their task snapshots and notes, the task
// marks ("not this week") and the reminder settings.
var exportQueries = map[string]string{
	"weekly_reviews":           `select to_jsonb(r) from weekly_reviews r where user_id = $1 order by week_start`,
	"weekly_review_task_marks": `select to_jsonb(m) from weekly_review_task_marks m where user_id = $1 order by week_start, task_code`,
	"weekly_review_settings":   `select to_jsonb(s) from weekly_review_settings s where user_id = $1`,
}

// ExportTables lists the export sections in a fixed order.
var ExportTables = []string{"weekly_reviews", "weekly_review_task_marks", "weekly_review_settings"}

// ExportInTx returns one export section's rows for uid.
func ExportInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, table string) ([]json.RawMessage, error) {
	rows, err := tx.Query(ctx, exportQueries[table], uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}

// DeleteForAccountInTx removes the person's reviews, notes, task marks and
// settings during account deletion (R4).
func DeleteForAccountInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	for _, q := range []string{
		`delete from weekly_review_task_marks where user_id = $1`,
		`delete from weekly_reviews where user_id = $1`,
		`delete from weekly_review_settings where user_id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, uid); err != nil {
			return err
		}
	}
	return nil
}
