package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// DB-004: the indexes the hot paths rely on exist in a freshly migrated
// database, with the documented columns, order and partial predicates.
// Indexes are matched by definition, not by name, so renaming one is fine
// but dropping it, or changing its columns or predicate, fails CI.
func TestKeyIndexesExist(t *testing.T) {
	env := dbtest.Setup(t)
	ctx := context.Background()
	defs := map[string][]string{} // table → index definitions
	err := env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select tablename, indexdef from pg_indexes where schemaname = 'montra'`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var table, def string
			if err := rows.Scan(&table, &def); err != nil {
				return err
			}
			defs[table] = append(defs[table], def)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) == 0 {
		t.Fatal("no indexes found in schema montra")
	}

	cases := []struct {
		why, table, columns, where string // where "" = not partial
	}{
		// Personal ledger: lists by owner and date, account history, category
		// and merchant analytics.
		{"owner/date", "transactions", "(user_id, local_date DESC, id DESC)", "(deleted_at IS NULL)"},
		{"account/date", "transactions", "(account_id, local_date DESC, id DESC)", ""},
		{"owner/category", "transactions", "(user_id, category_id, local_date)", "(deleted_at IS NULL)"},
		{"owner/merchant", "transactions", "(user_id, merchant_id, local_date)", "(merchant_id IS NOT NULL)"},
		// Groups: expense list by group and date.
		{"group/date", "group_expenses", "(group_id, expense_date DESC, id DESC)", ""},
		// Scheduler and queue scans.
		{"recurring next run", "recurring_rules", "(next_run_at)", "(status = 'active'::text)"},
		{"unread notifications", "notifications", "(user_id, created_at DESC)", "((read_at IS NULL) AND (archived_at IS NULL))"},
		{"import status", "import_batches", "(status, updated_at)", ""},
		{"jobs ready to run", "jobs", "(queue, priority, run_after)", "(status = 'queued'::text)"},
		{"job leases", "jobs", "(locked_until)", "(status = 'running'::text)"},
		// Round 8 (migration 000029): operator job list paging.
		{"jobs by creation (000029)", "jobs", "(created_at DESC, id DESC)", ""},
		// Round 8 query plan review R1-R3 (migration 000031).
		{"R1 group expense links", "transactions", "(group_expense_id)", "(group_expense_id IS NOT NULL)"},
		{"R2 settlement links", "transactions", "(settlement_id)", "(settlement_id IS NOT NULL)"},
		{"R3 budget membership", "budget_members", "(user_id)", ""},
	}
	for _, c := range cases {
		found := false
		for _, def := range defs[c.table] {
			if !strings.Contains(def, " USING btree "+c.columns) {
				continue
			}
			_, where, partial := strings.Cut(def, " WHERE ")
			if (c.where == "" && !partial) || (partial && where == c.where) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s: no btree index on %s %s where %q; indexes on the table:\n  %s", c.why, c.table, c.columns, c.where,
				strings.Join(defs[c.table], "\n  "))
		}
	}
}
