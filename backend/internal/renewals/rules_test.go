package renewals

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestState(t *testing.T) {
	today := day("2026-12-22")
	for _, c := range []struct {
		expires  string
		archived bool
		want     string
	}{
		{"2027-03-01", false, StateValid},
		{"2027-01-21", false, StateDueSoon}, // 30 days
		{"2026-12-22", false, StateDueSoon}, // today is the last valid day
		{"2026-12-21", false, StateExpired},
		{"2026-12-21", true, StateArchived},
	} {
		if got := State(day(c.expires), today, 30, c.archived); got != c.want {
			t.Errorf("State(%s, archived=%v) = %s, want %s", c.expires, c.archived, got, c.want)
		}
	}
}

func TestDueReminderWindows(t *testing.T) {
	expires := day("2027-01-31")
	for _, c := range []struct {
		today  string
		remind int
		want   string
	}{
		{"2026-12-01", 30, ""},            // 61 days ahead
		{"2027-01-01", 30, RemindSoon},    // 30 days ahead
		{"2027-01-20", 30, RemindSoon},    // a late run still catches up
		{"2027-01-23", 30, RemindSoon},    // 8 days ahead: still the soon window
		{"2027-01-24", 30, Remind7},       // 7 days ahead
		{"2027-01-30", 30, Remind7},       // tomorrow
		{"2027-01-31", 30, RemindExpired}, // the expiry day
		{"2027-02-07", 30, RemindExpired}, // a week late is still caught up
		{"2027-02-08", 30, ""},            // older ones are not
		{"2027-01-20", 7, ""},             // with 7 days ahead, only the 7-day and expiry reminders
		{"2026-08-04", 180, RemindSoon},   // 180 days ahead
	} {
		if got := DueReminder(expires, day(c.today), c.remind); got != c.want {
			t.Errorf("DueReminder(today %s, remind %d) = %q, want %q", c.today, c.remind, got, c.want)
		}
	}
}

func TestLooksLikeNumber(t *testing.T) {
	for s, want := range map[string]bool{
		"Asha's passport":       false,
		"Gym 2024 2025":         false,
		"Flat 402 rent":         false,
		"K1234567":              true, // passport
		"DL MH12 20110012345":   true, // licence
		"Car MH12AB1234":        true, // registration (6 digits in one word)
		"ID 1234 5678 9012":     true, // 12 digits in groups of 4
		"Society membership 21": false,
	} {
		if got := looksLikeNumber(s); got != want {
			t.Errorf("looksLikeNumber(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestReminderTitleNeverNamesTheDocument(t *testing.T) {
	for _, c := range []struct {
		kind string
		left int
		want string
	}{
		{RemindSoon, 30, "A document expires in 30 days."},
		{Remind7, 1, "A document expires tomorrow."},
		{RemindExpired, 0, "A document expires today."},
		{RemindExpired, -3, "A document has expired."},
	} {
		if got := reminderTitle(c.kind, c.left); got != c.want {
			t.Errorf("reminderTitle(%s, %d) = %q, want %q", c.kind, c.left, got, c.want)
		}
	}
}
