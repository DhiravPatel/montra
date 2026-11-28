package cashdrawer

import (
	"testing"
	"time"
)

func TestNextReminder(t *testing.T) {
	set := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	counted := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	cases := []struct {
		freq    string
		counted *time.Time
		setAt   *time.Time
		want    *time.Time
	}{
		{FrequencyOff, nil, &set, nil},
		{FrequencyWeekly, nil, nil, nil},
		{FrequencyWeekly, nil, &set, ptr(set.AddDate(0, 0, 7))},
		{FrequencyBiweekly, &counted, &set, ptr(counted.AddDate(0, 0, 14))},
		{FrequencyMonthly, &counted, &set, ptr(time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC))},
		// A count before the reminder was set does not move it earlier.
		{FrequencyWeekly, ptr(set.AddDate(0, 0, -3)), &set, ptr(set.AddDate(0, 0, 7))},
	}
	for i, c := range cases {
		got := NextReminder(c.freq, c.counted, c.setAt)
		if (got == nil) != (c.want == nil) || (got != nil && !got.Equal(*c.want)) {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}

func TestMonthKeyFollowsMonthStartDay(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	cases := []struct {
		now   time.Time
		start int
		want  string
	}{
		{time.Date(2026, 11, 17, 12, 0, 0, 0, ist), 1, "2026-11"},
		{time.Date(2026, 11, 17, 12, 0, 0, 0, ist), 25, "2026-10"},
		{time.Date(2026, 1, 3, 12, 0, 0, 0, ist), 5, "2025-12"},
		// 20:00 UTC on Oct 31 is already Nov 1 in India.
		{time.Date(2026, 10, 31, 20, 0, 0, 0, time.UTC), 1, "2026-11"},
	}
	for _, c := range cases {
		if got := monthKey(c.now, ist, c.start); got != c.want {
			t.Errorf("monthKey(%v, %d) = %s, want %s", c.now, c.start, got, c.want)
		}
	}
}

func ptr(t time.Time) *time.Time { return &t }
