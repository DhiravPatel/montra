package moneymap

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)

func day(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func at(d time.Duration) *time.Time { v := t0.Add(d); return &v }

var on = Rules{Enabled: true, InactivityDays: 90, WaitingDays: 7, Mode: ModeAnyOne}

func TestAdvanceEveryTransition(t *testing.T) {
	act := Activity{LastActive: t0}
	// active_owner: nothing until the inactivity period passes, then check-in 1.
	if s := Advance(Machine{State: ActiveOwner}, on, act, t0.Add(day(89))); s.Kind != StepNone {
		t.Fatalf("before inactivity: %+v", s)
	}
	if s := Advance(Machine{State: ActiveOwner}, on, act, t0.Add(day(90))); s.Kind != StepCheckIn || s.Attempt != 1 {
		t.Fatalf("inactivity passed: %+v", s)
	}
	for _, d := range InactivityOptions {
		r := on
		r.InactivityDays = d
		if s := Advance(Machine{State: ActiveOwner}, r, act, t0.Add(day(d))); s.Kind != StepCheckIn {
			t.Fatalf("%d days: %+v", d, s)
		}
	}
	// check_in_pending: attempts 2 and 3 across the grace period, then contacts may request.
	start := at(day(90))
	m := Machine{State: CheckInPending, CheckInStartedAt: start, CheckInsSent: 1}
	if s := Advance(m, on, act, start.Add(day(4))); s.Kind != StepNone {
		t.Fatalf("attempt 2 too early: %+v", s)
	}
	if s := Advance(m, on, act, start.Add(day(5))); s.Kind != StepCheckIn || s.Attempt != 2 {
		t.Fatalf("attempt 2: %+v", s)
	}
	m.CheckInsSent = 2
	if s := Advance(m, on, act, start.Add(day(10))); s.Kind != StepCheckIn || s.Attempt != 3 {
		t.Fatalf("attempt 3: %+v", s)
	}
	m.CheckInsSent = 3
	if s := Advance(m, on, act, start.Add(day(13))); s.Kind != StepNone {
		t.Fatalf("grace not over: %+v", s)
	}
	if s := Advance(m, on, act, start.Add(day(GraceDays))); s.Kind != StepRequestable {
		t.Fatalf("grace over: %+v", s)
	}
	// contact_may_request waits for requests.
	if s := Advance(Machine{State: ContactMayRequest, CheckInStartedAt: start, CheckInsSent: 3}, on, act, start.Add(day(400))); s.Kind != StepNone {
		t.Fatalf("contact_may_request: %+v", s)
	}
	// waiting_period: released when it ends with no answer.
	w := Machine{State: WaitingPeriod, CheckInStartedAt: start, CheckInsSent: 3, WaitingEndsAt: at(day(120))}
	if s := Advance(w, on, act, t0.Add(day(119))); s.Kind != StepNone {
		t.Fatalf("waiting: %+v", s)
	}
	if s := Advance(w, on, act, t0.Add(day(120))); s.Kind != StepRelease {
		t.Fatalf("release: %+v", s)
	}
	// released stays released.
	if s := Advance(Machine{State: Released}, on, act, t0.Add(day(999))); s.Kind != StepNone {
		t.Fatalf("released: %+v", s)
	}
}

func TestOwnerActivityCancels(t *testing.T) {
	start := at(day(90))
	for _, st := range []string{CheckInPending, ContactMayRequest, WaitingPeriod} {
		m := Machine{State: st, CheckInStartedAt: start, CheckInsSent: 3, WaitingEndsAt: at(day(120))}
		act := Activity{LastActive: start.Add(time.Hour)} // signed in or answered a check-in after the cycle started
		if s := Advance(m, on, act, t0.Add(day(200))); s.Kind != StepCancel || s.Reason != CancelActivity {
			t.Fatalf("%s: activity must cancel, got %+v", st, s)
		}
		if next, cancelled := OnOwnerActive(st); next != ActiveOwner || !cancelled {
			t.Fatalf("%s: sign-in must return to active_owner", st)
		}
		off := on
		off.Enabled = false
		if s := Advance(m, off, Activity{LastActive: t0}, t0.Add(day(200))); s.Kind != StepCancel || s.Reason != CancelRulesOff {
			t.Fatalf("%s: rules off must cancel, got %+v", st, s)
		}
	}
	if next, cancelled := OnOwnerActive(Released); next != Released || cancelled {
		t.Fatal("a released map stays released until the owner revokes")
	}
	if next, cancelled := OnOwnerActive(ActiveOwner); next != ActiveOwner || cancelled {
		t.Fatal("active_owner stays")
	}
	if s := Advance(Machine{State: ActiveOwner}, Rules{InactivityDays: 30}, Activity{LastActive: t0}, t0.Add(day(400))); s.Kind != StepNone {
		t.Fatal("no automatic release when the rules are off")
	}
}

func TestSessionGuard(t *testing.T) {
	w := Machine{State: WaitingPeriod, CheckInStartedAt: at(day(90)), CheckInsSent: 3, WaitingEndsAt: at(day(120))}
	now := t0.Add(day(120))
	recent := now.Add(-23 * time.Hour)
	// The session use is before the cycle started in this case (LastActive
	// is older), so only the 24-hour guard stops the release.
	if s := Advance(w, on, Activity{LastActive: t0, LastSessionSeen: &recent}, now); s.Kind != StepCancel || s.Reason != CancelSessionGuard {
		t.Fatalf("session within 24 hours: %+v", s)
	}
	old := now.Add(-25 * time.Hour)
	if s := Advance(w, on, Activity{LastActive: t0, LastSessionSeen: &old}, now); s.Kind != StepRelease {
		t.Fatalf("session older than 24 hours: %+v", s)
	}
	// Any other activity within 24 hours (a sign-in or check-in answer
	// recorded just before the cycle started) stops it too, even with no
	// session on record.
	started := now.Add(-2 * time.Hour)
	signedIn := now.Add(-3 * time.Hour)
	short := Machine{State: WaitingPeriod, CheckInStartedAt: &started, CheckInsSent: 3, WaitingEndsAt: at(day(120))}
	if s := Advance(short, on, Activity{LastActive: signedIn}, now); s.Kind != StepCancel || s.Reason != CancelSessionGuard {
		t.Fatalf("activity within 24 hours: %+v", s)
	}
}

func TestRequestRules(t *testing.T) {
	ok := RequestCheck{ContactStatus: ContactAccepted, MapState: ContactMayRequest}
	if r := CanRequest(ok, t0); r != "" {
		t.Fatalf("may request: %s", r)
	}
	c := ok
	c.ContactStatus = ContactInvited
	if CanRequest(c, t0) != RefuseNotAccepted {
		t.Fatal("not accepted")
	}
	c = ok
	c.MapState = ActiveOwner
	if CanRequest(c, t0) != RefuseNotRequestable {
		t.Fatal("not requestable")
	}
	c = ok
	c.RequestedThisCycle = true
	if CanRequest(c, t0) != RefuseAlreadyRequested {
		t.Fatal("once per cycle")
	}
	c = ok
	until := DenyBlockUntil(t0)
	c.BlockedUntil = &until
	if CanRequest(c, t0.Add(day(29))) != RefuseBlocked {
		t.Fatal("denied: blocked for 30 days")
	}
	if CanRequest(c, t0.Add(day(30))) != "" {
		t.Fatal("block ends after 30 days")
	}
}

func TestTwoContactRules(t *testing.T) {
	if RequestsNeeded(ModeAnyOne) != 1 || RequestsNeeded(ModeTwoRequired) != 2 {
		t.Fatal("requests needed")
	}
	if !ReadyForWaiting(ModeAnyOne, 1) || ReadyForWaiting(ModeTwoRequired, 1) || !ReadyForWaiting(ModeTwoRequired, 2) {
		t.Fatal("two contacts must both ask")
	}
	if ReadyForWaiting(ModeAnyOne, 0) {
		t.Fatal("nobody asked")
	}
}

func TestContactView(t *testing.T) {
	cases := []struct {
		status, state            string
		snap, requested, blocked bool
		want                     string
	}{
		{ContactInvited, ContactMayRequest, false, false, false, SeeNothing},
		{ContactAccepted, ActiveOwner, false, false, false, SeeNothing},
		{ContactAccepted, CheckInPending, false, false, false, SeeNothing},
		{ContactAccepted, ContactMayRequest, false, false, false, SeeCanRequest},
		{ContactAccepted, ContactMayRequest, false, false, true, SeeNothing},
		{ContactAccepted, ContactMayRequest, false, true, false, SeeWaiting},
		{ContactAccepted, WaitingPeriod, false, false, false, SeeWaiting},
		{ContactAccepted, Released, true, false, false, SeeReleased},
		{ContactAccepted, ActiveOwner, true, false, false, SeeReleased}, // shared now
	}
	for _, c := range cases {
		if got := ContactView(c.status, c.state, c.snap, c.requested, c.blocked); got != c.want {
			t.Errorf("%+v: got %s", c, got)
		}
	}
}

func TestCompleteness(t *testing.T) {
	f, r, p := Completeness([]SectionState{{SecAccounts, true, true}, {SecInsurance, true, false}, {SecInvestments, false, true},
		{SecLetter, true, true}})
	if f != 2 || r != 3 || p != 66 {
		t.Fatalf("got %d/%d %d%%", f, r, p)
	}
	if f, r, p := Completeness(nil); f != 0 || r != 0 || p != 0 {
		t.Fatal("empty")
	}
	if _, _, p := Completeness([]SectionState{{SecPeople, true, true}}); p != 100 {
		t.Fatal("all filled")
	}
}

func TestReview(t *testing.T) {
	due := NextReview(t0)
	if !due.Equal(t0.AddDate(0, 6, 0)) {
		t.Fatal("six months")
	}
	if ReviewDue(t0, nil, due.Add(-time.Hour)) || !ReviewDue(t0, nil, due) {
		t.Fatal("due after six months")
	}
	sent := due.Add(time.Hour)
	if ReviewDue(t0, &sent, due.Add(day(10))) {
		t.Fatal("once per period")
	}
	// Month ends clamp like Postgres `+ interval '6 months'` (never roll over
	// into the next month), in UTC whatever the location of the input.
	for _, c := range []struct{ from, want string }{
		{"2026-08-31T09:00:00Z", "2027-02-28T09:00:00Z"},
		{"2027-08-31T09:00:00Z", "2028-02-29T09:00:00Z"},
		{"2026-12-31T23:30:00Z", "2027-06-30T23:30:00Z"},
		{"2026-03-31T00:00:00Z", "2026-09-30T00:00:00Z"},
		{"2026-05-18T10:00:00+05:30", "2026-11-18T04:30:00Z"},
	} {
		from, _ := time.Parse(time.RFC3339, c.from)
		want, _ := time.Parse(time.RFC3339, c.want)
		if got := NextReview(from); !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("NextReview(%s) = %s, want %s", c.from, got, c.want)
		}
	}
}

func TestSecrets(t *testing.T) {
	for _, s := range []string{
		"4111 1111 1111 1111",      // card number (Luhn)
		"card 4111-1111-1111-1111", // card
		"Account no: 123456789012", // account
		"a/c 50100123456789",       // account
		"50100123456789",           // bare account number
		"Policy number 12345678",   // policy
		"policy# LIC 98765432",     // policy with prefix letters
		"Folio 1234567890",         // folio
		"CVV 123", "OTP: 556677", "my UPI PIN is 4321", "PIN - 9876",
		"password: hunter22", "my password is hunter22", "pwd = s3cret!",
		"net banking id: rk_1234", "login id = ramesh.k", "Customer ID 77889911", "username: priya.s",
		"Aadhaar 2345 6789 0124", "234567890124",
		"PAN ABCPE1234F", "pan: abcpe1234f",
		// 9 or more digits in a run (gap 31): every Indian account number.
		"LIC 123456789",             // 9 digits after a name
		"123456789",                 // 9 digits alone
		"SBI 30012345678901",        // a full account number in a name
		"SBI30012345678901",         // touching letters
		"1234 5678 9",               // spaced
		"12-345-678-90",             // hyphenated
		"ABC123456789XYZ",           // inside a code
		"Call 9876543210",           // a 10-digit number in free text needs + and the country code
		"Call 98765 43210",          // the same, spaced
		"Office 022-2345 6789",      // 11 digits
		"paid 17-11-2026 123456789", // a date next to a long number: the number still counts
		"+91 98765 43210 12345",     // more than 15 digits after a +
		"Sum assured 50 00 00 000",  // a space-grouped figure of 9 digits reads as a number
	} {
		if !Secret(s) {
			t.Errorf("Secret(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"HDFC Bank savings, ends 1234", "Call Ramesh on +91 98765 43210", "Call +91-98765-43210", "+44 20 7946 0958",
		"Locker 214 at SBI MG Road branch", "Sum assured 50 lakh", "Car loan 500000 left", "Home loan EMI 5,00,000",
		"Net banking with HDFC: ask Priya", "Customer name: Ramesh", "PIN code area: Indiranagar", "Renewal on 2026-11-17",
		"IFSC HDFC0001234", "Policy ends 4321", "Keep the papers in the blue file", "Nominee: Asha", "",
		// Amounts with separators, dates and short numbers (gap 31).
		"Sum assured ₹1,00,00,000", "₹12,34,56,789.50 in the FD", "1,000,000,000", "FD of 12.345.678,90 EUR",
		"12345678", "Paid on 17-11-2026 5000", "From 01/04/2026 to 31/03/2027", "2026-11-17 2027-11-17",
		"Renewal 17.11.2026 500000", "Due 11-30-2026 45000", "EMI 45,000 on the 5th", "FD 1,50,000 at 7.1% till 2027",
	} {
		if Secret(s) {
			t.Errorf("Secret(%q) = true, want false", s)
		}
	}
}

func TestMask(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"SBI 30012345678901", "SBI ••••8901"},
		{"SBI30012345678901 salary", "SBI••••8901 salary"},
		{"LIC 123456789", "LIC ••••6789"},
		{"Card 4111 1111 1111 1111", "Card ••••1111"},
		{"Account no: 123456789012", "Account no: ••••9012"},
		{"policy# LIC 98765432", "policy# ••••5432"},
		{"Aadhaar 2345 6789 0124", "Aadhaar ••••0124"},
		{"PAN ABCPE1234F", "PAN ••••234F"},
		{"login id = ramesh.k", "••••"},
		{"Locker, password: hunter22", "Locker, ••••"},
		{"my UPI PIN is 4321 ok", "my •••• ok"},
		{"Paid on 17-11-2026, a/c 50100123456789", "Paid on 17-11-2026, a/c ••••6789"},
		{"Ravi +91 98765 43210, ref 30012345678901", "Ravi +91 98765 43210, ref ••••8901"},
	} {
		got, masked := Mask(c.in)
		if got != c.want || !masked {
			t.Errorf("Mask(%q) = %q, %v; want %q", c.in, got, masked, c.want)
		}
		if Secret(got) {
			t.Errorf("Mask(%q) = %q still holds a secret", c.in, got)
		}
		if again, more := Mask(got); again != got || more {
			t.Errorf("Mask is not idempotent on %q: %q", got, again)
		}
	}
	for _, s := range []string{"HDFC Salary", "Electricity (BESCOM)", "Home loan EMI 5,00,000", "Call +91 98765 43210", "Renewal on 2026-11-17", ""} {
		if got, masked := Mask(s); got != s || masked {
			t.Errorf("Mask(%q) = %q, %v; want it unchanged", s, got, masked)
		}
	}
}

func TestFieldShapes(t *testing.T) {
	for _, s := range []string{"1234", "AB12", "9", "x9Z"} {
		if !Last4(s) {
			t.Errorf("Last4(%q)", s)
		}
	}
	for _, s := range []string{"12345", "", "12 3", "12-4"} {
		if Last4(s) {
			t.Errorf("Last4(%q) must fail", s)
		}
	}
	// A phone field takes a + and the country code, exactly 10 digits, or a
	// short local number; 9 or 11+ digits without a + could be an account
	// number (gap 31).
	for _, s := range []string{"+91 98765 43210", "+91 22 2345 6789", "+44 20 7946 0958", "9876543210", "98765 43210", "(080) 2345678",
		"22-2345-6789", "2345678", "234567"} {
		if !Phone(s) {
			t.Errorf("Phone(%q)", s)
		}
	}
	for _, s := range []string{"234567890124", "4111111111111111", "+12", "call me", "1234", "+91 98765 43210 12345", "022-2345 6789",
		"123456789", "30012345678", "1800 266 7780"} {
		if Phone(s) {
			t.Errorf("Phone(%q) must fail", s)
		}
	}
	if !PhoneSecret("234567890124") || !PhoneSecret("4111 1111 1111 1111") || PhoneSecret("022-2345 6789") || PhoneSecret("123456789") {
		t.Error("PhoneSecret tells identity and card numbers from wrong digit counts")
	}
	if !Email("ca@example.com") || Email("not an email") || Email("a@b") {
		t.Error("Email")
	}
	if !ValidSection(SecLetter) || ValidSection("passwords") {
		t.Error("sections")
	}
	if !ValidInactivity(180) || ValidInactivity(45) || !ValidWaiting(14) || ValidWaiting(10) {
		t.Error("rule options")
	}
	if !AttemptDue(t0, 3).Equal(t0.Add(day(10))) || !AttemptDue(t0, 9).Equal(t0.Add(day(10))) || !GraceEnds(t0).Equal(t0.Add(day(14))) {
		t.Error("schedule")
	}
}

// Review fix: nothing hides a number or a labelled secret from the check —
// digits of another script, no-break or thin spaces, other dashes,
// underscores, dots or slashes between groups, invisible characters,
// combining marks on digits, and Hindi labels — while amounts written
// like amounts stay allowed.
func TestSecretsCannotBeDisguised(t *testing.T) {
	for _, s := range []string{
		"खाता ३००१२३४५६७८९०१",                                           // Devanagari digits
		"SBI ３００１２３４５６７８９０１",                                            // fullwidth digits
		"SBI 3001\u00a02345\u00a06789",                                  // no-break spaces
		"SBI 3001\u20092345\u20096789",                                  // thin spaces
		"SBI 3001\u20132345\u20136789",                                  // en dashes
		"SBI 3001_2345_6789",                                            // underscores
		"SBI 3001.2345.6789",                                            // dots
		"SBI 3001/2345/6789",                                            // slashes
		"4111,1111,1111,1111",                                           // a card number grouped with commas
		"SBI 3001\u200b2345\u200b6789",                                  // zero-width spaces
		"SBI 3\u03000\u03000\u03001\u03002\u03003\u03004\u03005\u03006", // combining marks on digits
		"3001.2345-6789.0123",                                           // mixed separators
		"1,00,00,00,00,00,000",                                          // an "amount" of 15 digits
		"मेरा पिन 4321 है", "ओटीपी: 556677", "सीवीवी 123", "यूपीआई पिन 9876",
		"पासवर्ड: hunter22", "पासवर्ड hunter22",
		"नेट बैंकिंग आईडी: ravi_1234", "लॉगिन आईडी = ramesh.k",
		"खाता संख्या 12345678", "पॉलिसी नंबर 87654321", "PIN\u00a0-\u00a09876",
		"ｐａｓｓｗｏｒｄ: hunter22", // fullwidth label
	} {
		if !Secret(s) {
			t.Errorf("Secret(%q) = false, want true", s)
		}
		got, masked := Mask(s)
		if !masked || Secret(got) {
			t.Errorf("Mask(%q) = %q, %v", s, got, masked)
		}
	}
	for _, s := range []string{
		"₹1,00,00,000", "1,000,000,000.50", "12.345.678,90", "50,000-60,000", "5,00,000 to 10,00,000", "12345678.50",
		"FD of ₹ २,००,००० at SBI", "पासवर्ड बदलें", "पिन कोड इलाका: इंदिरानगर", "लोन 500000 बाकी", "Call +91\u00a098765\u00a043210",
		"नॉमिनी: आशा", "7.1% till 2027", "v1.2.3",
	} {
		if Secret(s) {
			t.Errorf("Secret(%q) = true, want false", s)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"खाता ३००१२३४५६७८९०१", "खाता ••••8901"},
		{"SBI 3001.2345.6789", "SBI ••••6789"},
		{"SBI 3001\u00a02345\u00a06789", "SBI ••••6789"},
		{"मेरा पिन 4321 है", "मेरा •••• है"},
	} {
		if got, _ := Mask(c.in); got != c.want {
			t.Errorf("Mask(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
