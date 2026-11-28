package rls_test

import (
	"testing"

	"montra/backend/internal/testutil/dbtest"
)

// Year in Review tables are owner-only (ADR-065): another user reads,
// forges and changes nothing; the API role never deletes settings (they go
// with the account) and never writes sent-markers (only the notification
// job does).
func TestYearReviewTablesAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Recap A")
	b := env.CreateUser(t, "Recap B")
	env.ExecWorker(t, `insert into year_review_settings (user_id, monthly_notification) values ($1, true)`, a.ID)
	env.ExecWorker(t, `insert into year_review_notifications (user_id, period_key) values ($1, '2025')`, a.ID)

	for _, table := range []string{"year_review_settings", "year_review_notifications"} {
		if n := countAsUser(t, env, a.ID, `select count(*) from `+table+` where user_id = $1`, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows of %s", n, table)
		}
		if n := countAsUser(t, env, b.ID, `select count(*) from `+table); n != 0 {
			t.Fatalf("another user reads %d rows of %s", n, table)
		}
		if n, err := execAsUser(env, b.ID, `update `+table+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("another user updated %d rows of %s", n, table)
		}
		if _, err := execAsUser(env, a.ID, `delete from `+table+` where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner delete from %s: %v (must be denied)", table, err)
		}
	}
	// The owner changes their own settings; nobody else's.
	if n, err := execAsUser(env, a.ID, `update year_review_settings set dashboard_pinned = true, version = version + 1 where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("owner update: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, b.ID, `insert into year_review_settings (user_id) values ($1)`, a.ID); pgCode(err) != "42501" && pgCode(err) != "23505" {
		t.Errorf("forged settings for another user: %v", err)
	}
	// Sent-markers are the job's: the API role cannot insert, change or remove one, even its own.
	for _, q := range []string{`insert into year_review_notifications (user_id, period_key) values ($1, '2026')`,
		`update year_review_notifications set sent_at = now() where user_id = $1`} {
		if _, err := execAsUser(env, a.ID, q, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner wrote a sent-marker (%s): %v", q, err)
		}
	}
}
