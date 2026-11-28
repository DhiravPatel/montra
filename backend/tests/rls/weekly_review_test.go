package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Weekly Review records are owner-only: nobody else reads, changes or adds
// to them; the API role never deletes a finished review, a task mark or the
// settings; a finished review is immutable except its note (a trigger, R3),
// and the database keeps one review per person and week.
func TestWeeklyReviewIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Review Owner")
	b := env.CreateUser(t, "Review Stranger")
	review := uuid.New()
	// Monday 2026-11-23 (dow 1).
	env.ExecWorker(t, `insert into weekly_reviews (id, user_id, week_start, week_end, week_starts_on, timezone, tasks, open_tasks, note)
		values ($1,$2,'2026-11-23','2026-11-29',1,'Asia/Kolkata','[{"code":"receipts_to_review","count":2,"status":"open"}]',1,'Private words')`, review, a.ID)
	env.ExecWorker(t, `insert into weekly_review_task_marks (user_id, week_start, task_code, skipped_at) values ($1,'2026-11-23','bills_due',now())`, a.ID)
	env.ExecWorker(t, `insert into weekly_review_settings (user_id, reminder_enabled, reminder_weekday, reminder_minute) values ($1,true,0,1080)`, a.ID)

	tables := []string{"weekly_reviews", "weekly_review_task_marks", "weekly_review_settings"}
	for _, tbl := range tables {
		q := `select count(*) from ` + tbl + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows from %s", n, tbl)
		}
		if n := countAsUser(t, env, b.ID, q, a.ID); n != 0 {
			t.Fatalf("a stranger reads %d rows of %s", n, tbl)
		}
		if n, err := execAsUser(env, b.ID, `update `+tbl+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger updated %s", tbl)
		}
		if n, err := execAsUser(env, b.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger deleted from %s", tbl)
		}
		// History is kept: even the owner never deletes through the API role.
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("the owner deleted %d rows from %s through the API role", n, tbl)
		}
	}
	// Nobody creates records for someone else.
	if _, err := execAsUser(env, b.ID, `insert into weekly_reviews (user_id, week_start, week_end, week_starts_on, timezone)
		values ($1,'2026-11-16','2026-11-22',1,'UTC')`, a.ID); err == nil {
		t.Fatal("a stranger finished a review for the owner")
	}
	if _, err := execAsUser(env, b.ID, `insert into weekly_review_task_marks (user_id, week_start, task_code) values ($1,'2026-11-23','goals_behind')`, a.ID); err == nil {
		t.Fatal("a stranger marked a task for the owner")
	}
	if _, err := execAsUser(env, b.ID, `insert into weekly_review_settings (user_id) values ($1)`, a.ID); err == nil {
		t.Fatal("a stranger saved the owner's settings")
	}
	// Immutable except the note: the snapshot, the week and the finish time never change.
	for _, change := range []string{
		`update weekly_reviews set tasks = '[]' where id = $1`,
		`update weekly_reviews set open_tasks = 0 where id = $1`,
		`update weekly_reviews set week_start = '2026-11-16', week_end = '2026-11-22' where id = $1`,
		`update weekly_reviews set finished_at = now() - interval '3 days' where id = $1`,
		`update weekly_reviews set timezone = 'UTC' where id = $1`,
	} {
		if n, err := execAsUser(env, a.ID, change, review); err == nil && n != 0 {
			t.Fatalf("a finished review changed: %s", change)
		}
	}
	if n, err := execAsUser(env, a.ID, `update weekly_reviews set note = 'Edited', note_updated_at = now(), version = version + 1 where id = $1`, review); err != nil || n != 1 {
		t.Fatalf("the owner could not edit the note: %d, %v", n, err)
	}
	// One review per person and week; the week is seven days starting on the stored weekday.
	if _, err := execAsUser(env, a.ID, `insert into weekly_reviews (user_id, week_start, week_end, week_starts_on, timezone)
		values ($1,'2026-11-23','2026-11-29',1,'UTC')`, a.ID); err == nil {
		t.Fatal("a second review of the same week was stored")
	}
	if _, err := execAsUser(env, a.ID, `insert into weekly_reviews (user_id, week_start, week_end, week_starts_on, timezone)
		values ($1,'2026-11-16','2026-11-23',1,'UTC')`, a.ID); err == nil {
		t.Fatal("an eight-day week was stored")
	}
	if _, err := execAsUser(env, a.ID, `insert into weekly_reviews (user_id, week_start, week_end, week_starts_on, timezone)
		values ($1,'2026-11-16','2026-11-22',0,'UTC')`, a.ID); err == nil {
		t.Fatal("a week starting on a Monday was stored as a Sunday week")
	}
	if _, err := execAsUser(env, a.ID, `update weekly_reviews set note = repeat('x', 1001) where id = $1`, review); err == nil {
		t.Fatal("a note over 1000 characters was stored")
	}
	// Reminder times are quarter hours; the owner's own task marks and settings change.
	if _, err := execAsUser(env, a.ID, `update weekly_review_settings set reminder_minute = 1081 where user_id = $1`, a.ID); err == nil {
		t.Fatal("a reminder at 18:01 was stored")
	}
	if n, err := execAsUser(env, a.ID, `update weekly_review_task_marks set skipped_at = null where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("the owner could not undo a skip: %d, %v", n, err)
	}
	if n, err := execAsUser(env, a.ID, `update weekly_review_settings set reminder_enabled = false, version = version + 1 where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("the owner could not save the settings: %d, %v", n, err)
	}
}
