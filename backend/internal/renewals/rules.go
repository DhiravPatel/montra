package renewals

import (
	"regexp"
	"strings"
	"time"
)

// Document kinds.
var Kinds = []string{"passport", "driving_licence", "vehicle_registration", "puc", "rent_agreement", "membership", "visa", "id_card", "other"}

// RemindChoices are the allowed remind_days_before values.
var RemindChoices = []int{7, 15, 30, 60, 90, 180}

// States of a document, computed from its expiry date and today.
const (
	StateValid    = "valid"
	StateDueSoon  = "due_soon"
	StateExpired  = "expired"
	StateArchived = "archived"
)

// Reminder kinds: the notification event types and the sent-marker kinds.
const (
	RemindSoon    = "expires_soon"
	Remind7       = "expires_7"
	RemindExpired = "expired"
)

// expiredGraceDays bounds how late an "expired" reminder may still go out
// (a worker outage of up to a week is caught up; older dates are not).
const expiredGraceDays = 7

// DaysBetween is the number of calendar days from a to b (both dates at
// midnight UTC); negative when b is before a.
func DaysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

// State is a document's state on `today`.
func State(expires, today time.Time, remindDays int, archived bool) string {
	switch left := DaysBetween(today, expires); {
	case archived:
		return StateArchived
	case left < 0:
		return StateExpired
	case left <= remindDays:
		return StateDueSoon
	default:
		return StateValid
	}
}

// DueReminder is the reminder that is due on `today`, or "" for none. The
// windows do not overlap and each kind is sent at most once per expiry
// date (the caller keeps the marker), so a missed run is caught up on the
// next one without repeating anything:
//
//   - expires_soon: from remind_days_before days ahead until 8 days ahead
//     (when remind_days_before is 7, the 7-day reminder covers it);
//   - expires_7: from 7 days ahead until the day before;
//   - expired: from the expiry day until a week after it.
func DueReminder(expires, today time.Time, remindDays int) string {
	left := DaysBetween(today, expires)
	switch {
	case left < -expiredGraceDays:
		return ""
	case left <= 0:
		return RemindExpired
	case left <= 7:
		return Remind7
	case left <= remindDays:
		return RemindSoon
	}
	return ""
}

var (
	refRe = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)
	// passportRe is an Indian passport number (a letter and 7 digits).
	passportRe = regexp.MustCompile(`(?i)\b[a-z][0-9]{7}\b`)
	// groupedRe is a 12-digit number written in groups of 4 (an ID number).
	groupedRe = regexp.MustCompile(`\b\d{4}[ -]\d{4}[ -]\d{4}\b`)
)

// looksLikeNumber reports whether text holds a document number: one word
// with 6 or more digits (a licence or registration number such as
// MH1220110012345 or MH12AB1234), a passport number, or a 12-digit number
// in groups of 4. Years and short numbers ("Gym 2024 2025") pass.
func looksLikeNumber(s string) bool {
	if passportRe.MatchString(s) || groupedRe.MatchString(s) {
		return true
	}
	for _, word := range strings.Fields(s) {
		digits := 0
		for _, r := range word {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 6 {
			return true
		}
	}
	return false
}

func isKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

func isRemindChoice(n int) bool {
	for _, x := range RemindChoices {
		if x == n {
			return true
		}
	}
	return false
}

func normalizeRef(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
