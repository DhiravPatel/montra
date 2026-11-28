package reviewcalc

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}

func starts(ss ...string) []time.Time {
	out := make([]time.Time, 0, len(ss))
	for _, s := range ss {
		out = append(out, d(s))
	}
	return out
}

func mustLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestWeekOfEveryWeekStart(t *testing.T) {
	// Thursday 2026-11-26.
	day := d("2026-11-26")
	for ws, want := range map[time.Weekday]string{
		time.Sunday: "2026-11-22", time.Monday: "2026-11-23", time.Tuesday: "2026-11-24", time.Wednesday: "2026-11-25",
		time.Thursday: "2026-11-26", time.Friday: "2026-11-20", time.Saturday: "2026-11-21",
	} {
		w := WeekOf(day, ws)
		if w.Start.Format(DateLayout) != want || w.Start.Weekday() != ws || w.End.Sub(w.Start) != 6*24*time.Hour || !w.Contains(day) {
			t.Fatalf("week start %v: %v, want start %s", ws, w, want)
		}
	}
	w := WeekOf(d("2026-11-23"), time.Monday)
	if !w.Contains(d("2026-11-29")) || w.Contains(d("2026-11-30")) || w.Contains(d("2026-11-22")) {
		t.Fatalf("boundaries of %v", w)
	}
	if p := w.Previous(); p.String() != "2026-11-16..2026-11-22" {
		t.Fatalf("previous = %v", p)
	}
	// Across a year end.
	if w := WeekOf(d("2027-01-01"), time.Monday); w.String() != "2026-12-28..2027-01-03" {
		t.Fatalf("year end = %v", w)
	}
}

// The week is decided by the local date in the person's time zone: IST
// (UTC+05:30, no daylight saving) is already on Monday while UTC is still
// on Sunday.
func TestCurrentWeekInTheTimeZoneIST(t *testing.T) {
	ist := mustLoad(t, "Asia/Kolkata")
	now := time.Date(2026, 11, 29, 18, 45, 0, 0, time.UTC) // Mon 30 Nov 00:15 in IST
	if w := Current(now, ist, time.Monday); w.String() != "2026-11-30..2026-12-06" {
		t.Fatalf("IST week = %v", w)
	}
	if w := Current(now, time.UTC, time.Monday); w.String() != "2026-11-23..2026-11-29" {
		t.Fatalf("UTC week = %v", w)
	}
	if w := Current(now, nil, time.Monday); w.String() != "2026-11-23..2026-11-29" {
		t.Fatalf("nil location = %v", w)
	}
	// One minute before local midnight it is still the old week.
	if w := Current(time.Date(2026, 11, 29, 18, 29, 0, 0, time.UTC), ist, time.Monday); w.String() != "2026-11-23..2026-11-29" {
		t.Fatalf("IST before midnight = %v", w)
	}
}

// In a zone with daylight saving a week is still seven calendar days and
// begins at local midnight, on both sides of a change.
func TestCurrentWeekAcrossDaylightSaving(t *testing.T) {
	ny := mustLoad(t, "America/New_York")
	// Clocks go forward on Sunday 2026-03-08 at 02:00 local.
	cases := []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 3, 8, 4, 59, 0, 0, time.UTC), "2026-03-01..2026-03-07"},  // Sat 7 Mar 23:59 EST
		{time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), "2026-03-08..2026-03-14"},   // Sun 8 Mar 00:00 EST
		{time.Date(2026, 3, 15, 3, 59, 0, 0, time.UTC), "2026-03-08..2026-03-14"}, // Sat 14 Mar 23:59 EDT
		{time.Date(2026, 3, 15, 4, 0, 0, 0, time.UTC), "2026-03-15..2026-03-21"},  // Sun 15 Mar 00:00 EDT
		// Clocks go back on Sunday 2026-11-01.
		{time.Date(2026, 11, 1, 3, 59, 0, 0, time.UTC), "2026-10-25..2026-10-31"}, // Sat 31 Oct 23:59 EDT
		{time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), "2026-11-01..2026-11-07"},  // Sun 1 Nov 00:00 EDT
		{time.Date(2026, 11, 8, 4, 59, 0, 0, time.UTC), "2026-11-01..2026-11-07"}, // Sat 7 Nov 23:59 EST
	}
	for _, c := range cases {
		if w := Current(c.now, ny, time.Sunday); w.String() != c.want {
			t.Fatalf("%v: week %v, want %s", c.now, w, c.want)
		}
	}
	london := mustLoad(t, "Europe/London")
	// Sunday 2026-03-29 01:00 UTC clocks go forward; Monday weeks.
	if w := Current(time.Date(2026, 3, 29, 23, 30, 0, 0, time.UTC), london, time.Monday); w.String() != "2026-03-30..2026-04-05" {
		t.Fatalf("London after the change = %v", w)
	}
}

func TestStreakConsecutiveWeeks(t *testing.T) {
	cur := WeekOf(d("2026-11-26"), time.Monday) // 23–29 Nov
	// Nothing finished.
	if s := ComputeStreak(nil, cur, time.Monday); s.Weeks != 0 || s.FinishedThisWeek || s.Since != nil || s.Longest != 0 {
		t.Fatalf("empty = %+v", s)
	}
	// This week and the two before.
	s := ComputeStreak(starts("2026-11-09", "2026-11-16", "2026-11-23"), cur, time.Monday)
	if s.Weeks != 3 || !s.FinishedThisWeek || s.Since.Start != d("2026-11-09") || s.Longest != 3 {
		t.Fatalf("three weeks = %+v", s)
	}
	// This week still open: the run ending last week counts.
	s = ComputeStreak(starts("2026-11-09", "2026-11-16"), cur, time.Monday)
	if s.Weeks != 2 || s.FinishedThisWeek || s.Since.Start != d("2026-11-09") {
		t.Fatalf("open week = %+v", s)
	}
	// Duplicates and order do not matter.
	s = ComputeStreak(starts("2026-11-16", "2026-11-09", "2026-11-16"), cur, time.Monday)
	if s.Weeks != 2 {
		t.Fatalf("duplicates = %+v", s)
	}
}

func TestStreakResetsAfterAMissedWeek(t *testing.T) {
	cur := WeekOf(d("2026-11-26"), time.Monday) // 23–29 Nov
	// Last week (16–22) missed: the earlier run no longer counts.
	s := ComputeStreak(starts("2026-10-26", "2026-11-02", "2026-11-09"), cur, time.Monday)
	if s.Weeks != 0 || s.Since != nil || s.Longest != 3 {
		t.Fatalf("missed last week = %+v", s)
	}
	// Finishing this week starts a new run of one.
	s = ComputeStreak(starts("2026-10-26", "2026-11-02", "2026-11-09", "2026-11-23"), cur, time.Monday)
	if s.Weeks != 1 || !s.FinishedThisWeek || s.Longest != 3 {
		t.Fatalf("new run = %+v", s)
	}
	// A gap in the middle splits the runs.
	s = ComputeStreak(starts("2026-11-02", "2026-11-16", "2026-11-23"), cur, time.Monday)
	if s.Weeks != 2 || s.Longest != 2 {
		t.Fatalf("gap = %+v", s)
	}
	// Next week, with this week finished, the run still counts until next week ends.
	next := cur.Previous()
	next = WeekStarting(next.Start.AddDate(0, 0, 14)) // 30 Nov – 6 Dec
	if s := ComputeStreak(starts("2026-11-16", "2026-11-23"), next, time.Monday); s.Weeks != 2 || s.FinishedThisWeek {
		t.Fatalf("next week = %+v", s)
	}
	// Two weeks later with nothing new: reset.
	later := WeekStarting(d("2026-12-07"))
	if s := ComputeStreak(starts("2026-11-16", "2026-11-23"), later, time.Monday); s.Weeks != 0 {
		t.Fatalf("two weeks later = %+v", s)
	}
}

// A week-start change: reviews stored for Monday weeks count, under Sunday
// weeks, for the week that shares at least four days with them, so the run
// continues and the current week is not finished twice.
func TestStreakAcrossAWeekStartChange(t *testing.T) {
	finished := starts("2026-11-02", "2026-11-09", "2026-11-16") // Monday weeks
	// Monday 23 Nov: the person switches to Sunday weeks. Current week: Sun 22 – Sat 28.
	cur := WeekOf(d("2026-11-23"), time.Sunday)
	if cur.String() != "2026-11-22..2026-11-28" {
		t.Fatalf("current = %v", cur)
	}
	for _, c := range []struct{ finished, want string }{
		{"2026-11-02", "2026-11-01"}, {"2026-11-09", "2026-11-08"}, {"2026-11-16", "2026-11-15"},
	} {
		if got := CountsFor(d(c.finished), time.Sunday).Start.Format(DateLayout); got != c.want {
			t.Fatalf("Monday week %s counts for the Sunday week of %s, want %s", c.finished, got, c.want)
		}
	}
	s := ComputeStreak(finished, cur, time.Sunday)
	if s.Weeks != 3 || s.FinishedThisWeek || s.Since.Start != d("2026-11-01") {
		t.Fatalf("after the change = %+v", s)
	}
	if IsFinished(finished, cur, time.Sunday) {
		t.Fatal("the current Sunday week is not finished yet")
	}
	// Finishing the Sunday week continues the run.
	s = ComputeStreak(append(finished, d("2026-11-22")), cur, time.Sunday)
	if s.Weeks != 4 || !s.FinishedThisWeek {
		t.Fatalf("continued = %+v", s)
	}
	// Switching back to Monday weeks keeps the run: the Sunday week 22–28
	// counts for the Monday week 23–29.
	curMon := WeekOf(d("2026-11-24"), time.Monday)
	s = ComputeStreak(append(finished, d("2026-11-22")), curMon, time.Monday)
	if s.Weeks != 4 || !s.FinishedThisWeek {
		t.Fatalf("back to Monday = %+v", s)
	}
	if !IsFinished(append(finished, d("2026-11-22")), curMon, time.Monday) {
		t.Fatal("the Monday week sharing six days with the finished Sunday week is finished")
	}
	// A change mid-week to a start that leaves the finished week's middle
	// in the coming week: the finished review counts for that week, and
	// the current one (which shares only two days with it) is open.
	mon := starts("2026-11-23") // finished on Tue 24 Nov for Mon 23 – Sun 29
	wed := WeekOf(d("2026-11-24"), time.Wednesday)
	if wed.String() != "2026-11-18..2026-11-24" || IsFinished(mon, wed, time.Wednesday) {
		t.Fatalf("Wednesday weeks: current %v finished %v", wed, IsFinished(mon, wed, time.Wednesday))
	}
	if !IsFinished(mon, WeekStarting(d("2026-11-25")), time.Wednesday) {
		t.Fatal("the Wednesday week sharing five days with the finished week counts it")
	}
}

func TestReminderTimeAndDue(t *testing.T) {
	for in, want := range map[string]int{"00:00": 0, "09:15": 555, "23:45": 1425, "18:30": 1110} {
		got, err := ParseTime(in)
		if err != nil || got != want || FormatTime(got) != in {
			t.Fatalf("ParseTime(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "9:00", "09:10", "24:00", "09:00:00", "ab:cd", "-1:00"} {
		if _, err := ParseTime(bad); err == nil {
			t.Fatalf("ParseTime(%q) accepted", bad)
		}
	}
	ist := mustLoad(t, "Asia/Kolkata")
	r := Reminder{Weekday: time.Sunday, Minute: 18 * 60}
	// Sunday 29 Nov 2026, 17:59 / 18:00 / 23:59 IST and Monday 00:00 IST.
	for _, c := range []struct {
		utc  time.Time
		want bool
	}{
		{time.Date(2026, 11, 29, 12, 29, 0, 0, time.UTC), false},
		{time.Date(2026, 11, 29, 12, 30, 0, 0, time.UTC), true},
		{time.Date(2026, 11, 29, 18, 29, 0, 0, time.UTC), true},
		{time.Date(2026, 11, 29, 18, 30, 0, 0, time.UTC), false},
		{time.Date(2026, 11, 28, 12, 30, 0, 0, time.UTC), false}, // Saturday
	} {
		if got := ReminderDue(c.utc, ist, r); got != c.want {
			t.Fatalf("due at %v = %v, want %v", c.utc, got, c.want)
		}
	}
	// A daylight-saving zone: the local time decides, not the UTC offset.
	ny := mustLoad(t, "America/New_York")
	r = Reminder{Weekday: time.Sunday, Minute: 9 * 60}
	if !ReminderDue(time.Date(2026, 3, 8, 13, 0, 0, 0, time.UTC), ny, r) || ReminderDue(time.Date(2026, 3, 8, 12, 59, 0, 0, time.UTC), ny, r) {
		t.Fatal("09:00 EDT on the day clocks go forward")
	}
	if !ReminderDue(time.Date(2026, 3, 1, 14, 0, 0, 0, time.UTC), ny, r) || ReminderDue(time.Date(2026, 3, 1, 13, 59, 0, 0, time.UTC), ny, r) {
		t.Fatal("09:00 EST the week before")
	}
	if ReminderDue(time.Date(2026, 3, 1, 14, 0, 0, 0, time.UTC), nil, r) != true {
		t.Fatal("nil location is UTC")
	}
}

func TestLocalDateAndParse(t *testing.T) {
	if _, err := ParseDate("2026-13-01"); err == nil {
		t.Fatal("bad date accepted")
	}
	got := LocalDate(time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC), mustLoad(t, "Asia/Kolkata"))
	if !got.Equal(d("2026-11-30")) || got.Location() != time.UTC {
		t.Fatalf("LocalDate = %v", got)
	}
	if m := WeekStarting(d("2026-11-23")).Middle(); !m.Equal(d("2026-11-26")) {
		t.Fatalf("middle = %v", m)
	}
}
