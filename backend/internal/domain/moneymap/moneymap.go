// Package moneymap holds the pure rules of Money Map & Trusted Contact
// (docs/PENDING_FEATURE.md §8, docs/FEATURES.md §3.40): the release state
// machine, check-in schedule, request rules for one or two contacts,
// completeness, review dates and the "never store secrets" text checks.
// Everything here is deterministic and takes the time as an argument.
package moneymap

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"montra/backend/internal/domain/textsafe"
)

// The dedicated, versioned consent recorded when the release rules are
// first saved (and again whenever its wording version changes).
const (
	ConsentType    = "money_map_release"
	ConsentVersion = "2026-11-18"
)

// Sections of a map, in display order.
const (
	SecAccounts    = "accounts"
	SecInsurance   = "insurance"
	SecInvestments = "investments"
	SecLiabilities = "liabilities"
	SecOwedToMe    = "owed_to_me"
	SecRecurring   = "recurring"
	SecValuables   = "valuables"
	SecPeople      = "people"
	SecLetter      = "letter"
)

// Sections lists every section key in display order.
var Sections = []string{SecAccounts, SecInsurance, SecInvestments, SecLiabilities, SecOwedToMe, SecRecurring, SecValuables, SecPeople, SecLetter}

// ValidSection reports whether key is a section.
func ValidSection(key string) bool {
	for _, s := range Sections {
		if s == key {
			return true
		}
	}
	return false
}

// Release states (spec §8.5).
const (
	ActiveOwner       = "active_owner"
	CheckInPending    = "check_in_pending"
	ContactMayRequest = "contact_may_request"
	WaitingPeriod     = "waiting_period"
	Released          = "released"
)

// Pending reports whether a release cycle is under way (the owner's
// sign-in or check-in answer cancels it).
func Pending(state string) bool {
	return state == CheckInPending || state == ContactMayRequest || state == WaitingPeriod
}

// Who can ask.
const (
	ModeAnyOne      = "any_one"
	ModeTwoRequired = "two_required"
)

// Release rule options and fixed parameters (spec §8.4, §8.9).
var (
	InactivityOptions = []int{30, 60, 90, 180}
	WaitingOptions    = []int{3, 7, 14}
)

const (
	DefaultInactivityDays = 90
	DefaultWaitingDays    = 7
	// GraceDays is the check-in grace period after the inactivity period.
	GraceDays = 14
	// CheckInAttempts are sent across the grace period.
	CheckInAttempts = 3
	// SessionGuard: no release while the owner used a session this recently.
	SessionGuard = 24 * time.Hour
	// DenyBlockDays: a denied contact cannot request again for this long.
	DenyBlockDays = 30
	// MaxContacts is the number of trusted contacts a map can have.
	MaxContacts = 3
	// ReviewMonths between "Review your Money Map." reminders.
	ReviewMonths = 6
	// RetentionAfterDeletionDays: a released snapshot stays with its
	// contacts this long after the owner's account is deleted.
	RetentionAfterDeletionDays = 90
)

// attemptOffsets are when check-ins 1, 2 and 3 go out, from the start of
// the grace period.
var attemptOffsets = [CheckInAttempts]time.Duration{0, 5 * 24 * time.Hour, 10 * 24 * time.Hour}

// AttemptDue returns when check-in attempt n (1-based) is due.
func AttemptDue(start time.Time, n int) time.Time {
	if n < 1 {
		n = 1
	}
	if n > CheckInAttempts {
		n = CheckInAttempts
	}
	return start.Add(attemptOffsets[n-1])
}

// GraceEnds is when an unanswered grace period lets contacts request.
func GraceEnds(start time.Time) time.Time { return start.Add(GraceDays * 24 * time.Hour) }

func contains(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// ValidInactivity reports whether days is an allowed inactivity period.
func ValidInactivity(days int) bool { return contains(InactivityOptions, days) }

// ValidWaiting reports whether days is an allowed waiting period.
func ValidWaiting(days int) bool { return contains(WaitingOptions, days) }

// Rules are the owner's release settings.
type Rules struct {
	Enabled        bool
	InactivityDays int
	WaitingDays    int
	Mode           string
}

// Machine is the stored release state.
type Machine struct {
	State string
	// CheckInStartedAt is when the inactivity period passed (the start of
	// the grace period and of the current cycle).
	CheckInStartedAt *time.Time
	CheckInsSent     int
	WaitingEndsAt    *time.Time
}

// Activity is what the owner did most recently.
type Activity struct {
	// LastActive is the latest sign-in, session use, check-in answer or
	// first save of the release rules.
	LastActive time.Time
	// LastSessionSeen is the latest use of any of the owner's sessions.
	LastSessionSeen *time.Time
}

// Step kinds.
const (
	StepNone        = "none"
	StepCheckIn     = "send_check_in" // send attempt Step.Attempt (the first moves to check_in_pending)
	StepRequestable = "contact_may_request"
	StepRelease     = "release"
	StepCancel      = "cancel" // back to active_owner
)

// Cancel reasons.
const (
	CancelActivity     = "owner_active"
	CancelSessionGuard = "session_guard"
	CancelRulesOff     = "rules_off"
)

// Step is the next transition of a map.
type Step struct {
	Kind    string
	Attempt int
	Reason  string
}

// Advance returns the single next transition due at now. A scan applies
// it and calls Advance again on its next run, so a late scan never sends
// several check-ins at once.
func Advance(m Machine, r Rules, a Activity, now time.Time) Step {
	if Pending(m.State) {
		if !r.Enabled {
			return Step{Kind: StepCancel, Reason: CancelRulesOff}
		}
		if m.CheckInStartedAt != nil && a.LastActive.After(*m.CheckInStartedAt) {
			return Step{Kind: StepCancel, Reason: CancelActivity}
		}
	}
	if !r.Enabled {
		return Step{Kind: StepNone}
	}
	switch m.State {
	case ActiveOwner:
		if !now.Before(a.LastActive.Add(time.Duration(r.InactivityDays) * 24 * time.Hour)) {
			return Step{Kind: StepCheckIn, Attempt: 1}
		}
	case CheckInPending:
		if m.CheckInStartedAt == nil {
			return Step{Kind: StepCancel, Reason: CancelActivity}
		}
		next := m.CheckInsSent + 1
		if next <= CheckInAttempts {
			if !now.Before(AttemptDue(*m.CheckInStartedAt, next)) {
				return Step{Kind: StepCheckIn, Attempt: next}
			}
			return Step{Kind: StepNone}
		}
		if !now.Before(GraceEnds(*m.CheckInStartedAt)) {
			return Step{Kind: StepRequestable}
		}
	case WaitingPeriod:
		if m.WaitingEndsAt == nil || now.Before(*m.WaitingEndsAt) {
			return Step{Kind: StepNone}
		}
		// Never within 24 hours of any activity of the owner: a session used,
		// a sign-in, a check-in answer or a rules save.
		if (a.LastSessionSeen != nil && now.Sub(*a.LastSessionSeen) < SessionGuard) || now.Sub(a.LastActive) < SessionGuard {
			return Step{Kind: StepCancel, Reason: CancelSessionGuard}
		}
		return Step{Kind: StepRelease}
	}
	return Step{Kind: StepNone}
}

// OnOwnerActive is the state after the owner signs in or answers a
// check-in: any pending cycle is cancelled; a released map stays released
// (the owner sees the banner and can revoke).
func OnOwnerActive(state string) (next string, cancelled bool) {
	if Pending(state) {
		return ActiveOwner, true
	}
	return state, false
}

// RequestsNeeded is how many different contacts must ask before the
// waiting period starts.
func RequestsNeeded(mode string) int {
	if mode == ModeTwoRequired {
		return 2
	}
	return 1
}

// ReadyForWaiting reports whether the distinct requests of this cycle start
// the waiting period.
func ReadyForWaiting(mode string, distinctRequesters int) bool {
	return distinctRequesters >= RequestsNeeded(mode)
}

// Contact statuses.
const (
	ContactInvited  = "invited"
	ContactAccepted = "accepted"
	ContactDeclined = "declined"
	ContactRemoved  = "removed"
)

// Request refusal reasons.
const (
	RefuseNotAccepted      = "not_accepted"
	RefuseNotRequestable   = "not_requestable"
	RefuseAlreadyRequested = "already_requested"
	RefuseBlocked          = "request_blocked"
)

// RequestCheck is what decides whether a contact may request access.
type RequestCheck struct {
	ContactStatus      string
	MapState           string
	RequestedThisCycle bool
	BlockedUntil       *time.Time
}

// CanRequest returns "" when the contact may request access now, else the
// refusal reason. A contact asks at most once per cycle; a denied contact
// waits DenyBlockDays.
func CanRequest(c RequestCheck, now time.Time) string {
	switch {
	case c.ContactStatus != ContactAccepted:
		return RefuseNotAccepted
	case c.BlockedUntil != nil && now.Before(*c.BlockedUntil):
		return RefuseBlocked
	case c.RequestedThisCycle:
		return RefuseAlreadyRequested
	case c.MapState != ContactMayRequest:
		return RefuseNotRequestable
	}
	return ""
}

// DenyBlockUntil is when a contact denied at now may request again.
func DenyBlockUntil(now time.Time) time.Time { return now.Add(DenyBlockDays * 24 * time.Hour) }

// Contact-side states (spec §8.7). They never depend on what the map
// holds, so a contact cannot tell whether it has entries.
const (
	SeeNothing    = "nothing_visible"
	SeeCanRequest = "can_request"
	SeeWaiting    = "waiting"
	SeeReleased   = "released"
)

// ContactView is the contact-side state of a trusted-contact card.
func ContactView(contactStatus, mapState string, hasSnapshot, requestedThisCycle, blocked bool) string {
	switch {
	case hasSnapshot:
		return SeeReleased
	case contactStatus != ContactAccepted:
		return SeeNothing
	case mapState == WaitingPeriod, mapState == ContactMayRequest && requestedThisCycle:
		return SeeWaiting
	case mapState == ContactMayRequest && !blocked:
		return SeeCanRequest
	}
	return SeeNothing
}

// SectionState is one section's relevance and whether it holds anything.
type SectionState struct {
	Key      string
	Relevant bool
	Filled   bool
}

// Completeness is sections filled out of sections marked relevant (spec
// §8.3). A filled section the owner marked not relevant does not count.
func Completeness(ss []SectionState) (filled, relevant, percent int) {
	for _, s := range ss {
		if !s.Relevant {
			continue
		}
		relevant++
		if s.Filled {
			filled++
		}
	}
	if relevant > 0 {
		percent = filled * 100 / relevant
	}
	return filled, relevant, percent
}

// NextReview is when the next review reminder is due: ReviewMonths
// calendar months after the last review, on the same day of the month or
// on that month's last day (31 August -> 28 or 29 February), in UTC. This
// is exactly what the database computes with `+ interval '6 months'` in a
// UTC session, so the review job (which selects due maps in SQL), the home
// screen and the calendar agree on the date.
func NextReview(lastReviewed time.Time) time.Time { return addMonths(lastReviewed.UTC(), ReviewMonths) }

// addMonths adds n calendar months, clamping the day to the last day of
// the target month (time.AddDate would roll 31 August + 6 months over to
// 3 March).
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	if last := first.AddDate(0, 1, -1).Day(); d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// ReviewDue reports whether "Review your Money Map." is due: six months
// after the last review, once per review period. The review job applies
// the same rule in SQL (last_reviewed_at + interval '6 months' <= now and
// review_reminded_at is null or before that date) so that rows already
// reminded never fill a batch.
func ReviewDue(lastReviewed time.Time, reminded *time.Time, now time.Time) bool {
	due := NextReview(lastReviewed)
	if now.Before(due) {
		return false
	}
	return reminded == nil || reminded.Before(due)
}

// ---------------------------------------------------------------- secrets

// MinSecretDigits is the shortest unlabelled digit run Money Map refuses:
// Indian bank account numbers have 9 to 18 digits.
const MinSecretDigits = 9

// MaskDots replaces a masked secret ("SBI ••••8901").
const MaskDots = "••••"

var (
	// A labelled account, card, policy, folio or customer number (8 or more
	// digits after the label; amounts like "loan 500000" stay allowed).
	// Group 1 is the number.
	labelledNumber = regexp.MustCompile(`(?i)\b(?:a/?c|acct|account|policy|folio|card|loan|customer|cust|client|crn|cif|demat|dp\s*id|uan|pran|ppf|nps)\b(?:\s*(?:no|number|num|id))?\.?\s*(?:is|:|=|-|#)?\s*([A-Z]{0,4}\s?\d[\d -]{6,}\d)`)
	// A labelled net-banking or app login ID.
	loginID = regexp.MustCompile(`(?i)\b(?:net[\s-]*banking|internet[\s-]*banking|mobile[\s-]*banking|login|user|customer|client)[\s-]*(?:id|user[\s-]*name|username)\b\s*(?:is|:|=|-)?\s*[A-Za-z0-9._@-]{3,}` +
		`|(?i)\b(?:user[\s-]*name|login)\b\s*(?:is|:|=|-)\s*[A-Za-z0-9._@-]{3,}`)
	// A password, passcode or PIN given in words ("password is ...").
	passwordWords = regexp.MustCompile(`(?i)\b(?:password|passcode|passwd|pwd|tpin|ipin|m-?pin|pin|otp|cvv2?|cvc)\b\s*(?:is|:|=|-)\s*\S{3,}`)
	// labelledCode and panRe find what textsafe.LabelledSecret and
	// textsafe.PAN detect, so Mask can hide it.
	labelledCode = regexp.MustCompile(`(?i)\b(?:cvv2?|cvc|upi\s*pin|atm\s*pin|mpin|pin|otp|one[- ]time\s+(?:password|code))\b\s*(?:is|:|=|-)?\s*\d{3,8}\b` +
		`|(?i)\b(?:net\s*banking\s+)?password\s*[:=]\s*\S{4,}`)
	panRe = regexp.MustCompile(`(?i)\b[a-z]{3}[abcfghjlpt][a-z][0-9]{4}[a-z]\b`)
	// A run of digits joined by single separators (space, hyphen,
	// underscore, comma, dot or slash): a candidate full account, card,
	// policy or Aadhaar number, judged by secretRun. Group 1 is a leading
	// +: a phone number with its country code (people to contact) is
	// allowed. Dates are blanked out first (dateRe).
	digitRun = regexp.MustCompile(`(\+?)\d(?:[ _\-,./]?\d)*`)
	// Labels in Hindi (the app's second language) for what the English
	// patterns above catch: a PIN, OTP or CVV with its digits, a password
	// or login ID with its value, and a labelled account, policy, card,
	// customer or loan number (group 1 is the number).
	hindiCode     = regexp.MustCompile(`((?:यूपीआई\s*पिन|एटीएम\s*पिन|एम-?पिन|पिन|ओटीपी|सीवीवी)\s*(?:नंबर|कोड|संख्या)?\s*(?:है|:|=|-)?\s*\d{3,8})(?:\D|$)`)
	hindiPassword = regexp.MustCompile(`(?:पासवर्ड|पासकोड)\s*(?:है\s*|[:=-]\s*)\S{3,}|(?:पासवर्ड|पासकोड)\s+[A-Za-z0-9@#$%^&*._!-]{4,}`)
	hindiLogin    = regexp.MustCompile(`(?:नेट\s*बैंकिंग|मोबाइल\s*बैंकिंग|लॉगिन|लोगिन|यूज़र|यूजर)\s*(?:आईडी|आइडी|नेम|नाम|id|ID)?\s*(?:है|:|=|-)\s*[A-Za-z0-9._@-]{3,}`)
	hindiNumber   = regexp.MustCompile(`(?:खाता|खाते|अकाउंट|पॉलिसी|पालिसी|कार्ड|ग्राहक|फोलियो|फ़ोलियो|लोन|ऋण)\s*(?:संख्या|नंबर|नं\.?|क्रमांक|आईडी|आइडी)?\s*(?:है|:|=|-|#)?\s*([A-Z]{0,4}\s?\d[\d -]{6,}\d)`)
	// Dates: 2026-11-17, 17/11/2026, 17.11.2026 and 11-17-2026. They are
	// blanked out before the checks so a date next to a number ("paid on
	// 17-11-2026 5000") is never read as one long number.
	dateRe = regexp.MustCompile(`\b(?:(?:19|20)\d{2}[-/.](?:0?[1-9]|1[0-2])[-/.](?:0?[1-9]|[12]\d|3[01])` +
		`|(?:0?[1-9]|[12]\d|3[01])[-/.](?:0?[1-9]|1[0-2])[-/.](?:19|20)\d{2}` +
		`|(?:0?[1-9]|1[0-2])[-/.](?:0?[1-9]|[12]\d|3[01])[-/.](?:19|20)\d{2})\b`)
)

// undated returns s with every date replaced by as many letters (byte
// offsets are kept, so a match found in it applies to s).
func undated(s string) string {
	return dateRe.ReplaceAllStringFunc(s, func(d string) string { return strings.Repeat("D", len(d)) })
}

func countDigits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// fold returns s with what could hide a number from the checks undone:
// digits of any script (Devanagari ०-९, Bengali, Arabic-Indic, fullwidth
// ０-９ …) become ASCII digits, fullwidth letters and punctuation become
// ASCII, every kind of space (no-break, thin, figure, ideographic)
// becomes a plain space and every dash a hyphen, invisible formatting
// characters are dropped, and so are combining marks put on a digit
// ("3̀0̀0̀1̀…"). The checks and the masking work on the folded text.
func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevDigit := false
	for _, r := range s {
		switch {
		case r < utf8.RuneSelf:
			// ASCII as is.
		case unicode.Is(unicode.Nd, r):
			r = '0' + digitValue(r)
		case r >= 0xFF01 && r <= 0xFF5E:
			r -= 0xFEE0 // fullwidth ASCII
		case unicode.Is(unicode.Zs, r):
			r = ' '
		case unicode.Is(unicode.Pd, r) || r == 0x2212:
			r = '-'
		case unicode.Is(unicode.Cf, r):
			continue
		case prevDigit && (unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)):
			continue
		}
		prevDigit = r >= '0' && r <= '9'
		b.WriteRune(r)
	}
	return b.String()
}

// digitValue is the value of a decimal digit of any script: Unicode keeps
// every script's digits 0-9 contiguous and in order, so it is the distance
// from the start of the run of digits, modulo 10.
func digitValue(r rune) rune {
	n := rune(0)
	for n < 100 && unicode.Is(unicode.Nd, r-n-1) {
		n++
	}
	return n % 10
}

// groupedAmount reports whether p (digits joined by commas, dots or
// slashes) is written like an amount: "5,00,000", "1,000,000.50",
// "12.345.678,90", "12345678.50" — groups of 2 or 3 after a first group
// of 1–3 (or one group of at most 8 digits), with an optional decimal
// part of 1 or 2 digits. intDigits is the number of digits before the
// decimal part.
func groupedAmount(p string) (ok bool, intDigits int) {
	var groups []string
	var seps []rune
	start := 0
	for i, r := range p {
		if r == ',' || r == '.' || r == '/' {
			groups = append(groups, p[start:i])
			seps = append(seps, r)
			start = i + 1
		}
	}
	groups = append(groups, p[start:])
	for _, r := range seps {
		if r == '/' {
			return false, 0
		}
	}
	if n := len(groups); n >= 2 && len(groups[n-1]) <= 2 && (len(seps) == 1 || seps[len(seps)-1] != seps[0]) {
		groups, seps = groups[:n-1], seps[:len(seps)-1]
	}
	for _, g := range groups {
		intDigits += len(g)
	}
	if len(groups) == 1 {
		return len(groups[0]) <= 8, intDigits
	}
	for _, r := range seps {
		if r != seps[0] {
			return false, intDigits
		}
	}
	n := len(groups)
	if len(groups[0]) < 1 || len(groups[0]) > 3 || len(groups[n-1]) != 3 {
		return false, intDigits
	}
	for _, g := range groups[1 : n-1] {
		if len(g) != len(groups[1]) || (len(g) != 2 && len(g) != 3) {
			return false, intDigits
		}
	}
	return true, intDigits
}

// maxAmountDigits: an amount of 13 or more digits before the decimal part
// (one lakh crore or more) is not an amount anyone writes in a Money Map;
// it is read as a number.
const maxAmountDigits = 13

// secretRun reports whether a run of MinSecretDigits or more digits
// (without a leading +) is a number Money Map never stores. Digits joined
// only by spaces, hyphens or underscores always are ("3001 2345 6789",
// "3001_2345_6789"). With commas, dots or slashes the run is an amount
// when it is grouped like one ("5,00,000", "1,000,000.50", a range
// "50,000-60,000") and short of one lakh crore; anything else
// ("3001.2345.6789", "4111,1111,1111,1111", "3001/2345/6789") is a number.
func secretRun(body string) bool {
	if !strings.ContainsAny(body, ",./") {
		return true
	}
	pieces := strings.FieldsFunc(body, func(r rune) bool { return r == ' ' || r == '-' || r == '_' })
	for _, p := range pieces {
		if !strings.ContainsAny(p, ",./") && len(pieces) > 1 {
			return true
		}
		ok, n := groupedAmount(p)
		if !ok || n >= maxAmountDigits {
			return true
		}
	}
	return false
}

// longRuns returns the byte spans in the folded, undated text u of the
// digit runs Secret refuses: MinSecretDigits or more digits that are not
// a phone number written with a leading + (at most 15 digits, E.164,
// spaces or hyphens only) and not an amount (secretRun).
func longRuns(u string) [][2]int {
	var out [][2]int
	for _, m := range digitRun.FindAllStringSubmatchIndex(u, -1) {
		run := u[m[0]:m[1]]
		digits := countDigits(run)
		if digits < MinSecretDigits {
			continue
		}
		plus := m[3] > m[2]
		body := run
		if plus {
			body = run[1:]
			if digits <= 15 && !strings.ContainsAny(body, "_,./") {
				continue // +91 98765 43210
			}
		}
		if secretRun(body) {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	return out
}

// labelled reports whether the folded, undated text u holds a labelled
// secret: a card number or labelled CVV, PIN, OTP or password
// (textsafe), an Aadhaar number or PAN, a labelled account, card, policy
// or customer number or a login ID, in English or Hindi.
func labelled(u string) bool {
	return textsafe.Secret(u) || textsafe.LabelledSecret(u) || textsafe.IdentityNumber(u) || labelledNumber.MatchString(u) ||
		loginID.MatchString(u) || passwordWords.MatchString(u) || hindiCode.MatchString(u) || hindiPassword.MatchString(u) ||
		hindiLogin.MatchString(u) || hindiNumber.MatchString(u)
}

// Secret reports whether text holds anything Money Map never stores: a
// card number or labelled CVV, PIN, OTP or password (textsafe.Secret), an
// Aadhaar number or PAN, a labelled account, card, policy or customer
// number, a net-banking login ID (labels in English or Hindi), or a run
// of 9 or more digits that could be a full account or card number. The
// text is folded first (fold), so digits of any script, no-break spaces,
// dashes and invisible characters hide nothing. Allowed: phone numbers
// with a leading + (a 10-digit number without one only in a phone field,
// see Phone), dates, and amounts grouped like amounts.
func Secret(s string) bool {
	u := undated(fold(s))
	return labelled(u) || len(longRuns(u)) > 0
}

// PhoneSecret reports whether a value refused as a phone number holds an
// identity, card or labelled secret (rather than only the wrong number of
// digits for a phone number).
func PhoneSecret(s string) bool { return labelled(undated(fold(s))) }

// keepLast4 masks a number, keeping its last 4 letters or digits.
func keepLast4(v string) string {
	var alnum []rune
	for _, r := range v {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			alnum = append(alnum, r)
		}
	}
	if len(alnum) > 4 {
		alnum = alnum[len(alnum)-4:]
	}
	return MaskDots + string(alnum)
}

func whole(string) string { return MaskDots }

// maskMatches replaces group g of every match of re in s (found with the
// dates blanked out) with f(match), right to left so offsets stay valid.
func maskMatches(s string, re *regexp.Regexp, g int, f func(string) string) string {
	ms := re.FindAllStringSubmatchIndex(undated(s), -1)
	for i := len(ms) - 1; i >= 0; i-- {
		a, b := ms[i][2*g], ms[i][2*g+1]
		if a < 0 {
			continue
		}
		s = s[:a] + f(s[a:b]) + s[b:]
	}
	return s
}

// Mask returns s with everything Secret refuses hidden, and whether
// anything was: a number keeps its last 4 letters or digits ("SBI
// 30012345678901" -> "SBI ••••8901", "Account no: ••••9012"); a password,
// PIN, OTP, CVV or login ID goes with its label ("••••"). Copies a contact
// sees (previews, snapshots and PDFs) are masked with it, because records
// pulled from Montra (account names, bills, items) are not checked when
// they are saved there. The masked text is folded (fold: digits of any
// script become ASCII digits). The result never matches Secret: as a last
// resort the whole text becomes "••••".
func Mask(s string) (string, bool) {
	if !Secret(s) {
		return s, false
	}
	out := fold(s)
	for _, re := range []*regexp.Regexp{labelledCode, passwordWords, loginID, hindiPassword, hindiLogin} {
		out = maskMatches(out, re, 0, whole)
	}
	out = maskMatches(out, hindiCode, 1, whole)
	out = maskMatches(out, labelledNumber, 1, keepLast4)
	out = maskMatches(out, hindiNumber, 1, keepLast4)
	out = maskMatches(out, panRe, 0, keepLast4)
	runs := longRuns(undated(out))
	for i := len(runs) - 1; i >= 0; i-- {
		a, b := runs[i][0], runs[i][1]
		out = out[:a] + keepLast4(out[a:b]) + out[b:]
	}
	if Secret(out) {
		return MaskDots, true
	}
	return out, true
}

var last4Re = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)

// Last4 reports whether s is an acceptable "last 4 characters" label.
func Last4(s string) bool { return last4Re.MatchString(s) }

var phoneChars = regexp.MustCompile(`^\+?[0-9(][0-9 ()-]{4,22}$`)

// Phone reports whether s is a phone number someone can be reached on (the
// phone field of People to contact): 8–15 digits after a leading + (any
// country, e.g. +91 22 2345 6789), exactly 10 digits (a mobile number, or
// a landline with its area code), or a 6–8 digit local number — never an
// Aadhaar or card number. Other runs of 9 or more digits could be a full
// account number (an SBI account has 11), so they are refused.
func Phone(s string) bool {
	if !phoneChars.MatchString(s) {
		return false
	}
	digits := countDigits(s)
	if strings.HasPrefix(s, "+") {
		if digits < 8 || digits > 15 {
			return false
		}
	} else if digits != 10 && (digits < 6 || digits > 8) {
		return false
	}
	return !textsafe.Aadhaar(s) && !textsafe.Secret(s)
}

var emailRe = regexp.MustCompile(`^[^\s@]{1,64}@[^\s@]+\.[^\s@]{2,}$`)

// Email reports whether s looks like an email address.
func Email(s string) bool { return len(s) <= 254 && emailRe.MatchString(s) }
