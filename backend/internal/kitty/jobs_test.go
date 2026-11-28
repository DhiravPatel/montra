package kitty

import (
	"strings"
	"testing"
)

// The notification texts are exactly spec §1.9's (plus the close-plan
// notices of ADR-056), with no amounts.
func TestNoticeTextsAreTheSpecTexts(t *testing.T) {
	want := map[string]string{
		NoticeAdded:           "You've been added to a kitty in %g.",
		NoticeAskedToHold:     "You've been asked to hold a kitty in %g.",
		NoticeContribWaiting:  "A contribution is waiting for your confirmation.",
		NoticeContribOK:       "Your kitty contribution was confirmed.",
		NoticeContribDisputed: "Your kitty contribution was marked not received.",
		NoticeLowBalance:      "%k is running low.",
		NoticeTopUp:           "A top-up was requested for %k.",
		NoticeClosing:         "%k is closing. Check your settle-up.",
		NoticeClosed:          "%k is closed.",
		NoticeTreatDeclined:   "The treat for %k was declined.",
		NoticeRuleNeeded:      "%k needs a close rule.",
		NoticeSettleResolved:  "A settle-up in %k was resolved.",
	}
	texts := Texts()
	if len(texts) != len(want) {
		t.Fatalf("%d notices, want %d", len(texts), len(want))
	}
	for k, title := range want {
		got, ok := texts[k]
		if !ok || got[0] != title {
			t.Errorf("%s: %q, want %q", k, got[0], title)
		}
		if strings.ContainsAny(got[0]+got[1], "0123456789₹$") {
			t.Errorf("%s carries an amount: %v", k, got)
		}
	}
}

func TestSafeNameCleansUserText(t *testing.T) {
	if got := safeName("Goa\u202e trip", "x"); got == "Goa\u202e trip" || !strings.Contains(got, "Goa") {
		t.Fatalf("bidi override kept: %q", got)
	}
	if got := safeName("   ", "A kitty"); got != "A kitty" {
		t.Fatalf("empty name: %q", got)
	}
	if got := safeName("card 4111 1111 1111 1111", "A kitty"); got != "A kitty" {
		t.Fatalf("a secret in a name reached a notification: %q", got)
	}
}

// The holder and admins get the low-balance alert whatever their group
// notification level (spec §1.9): direct and high priority.
func TestLowBalanceReachesEveryLevel(t *testing.T) {
	n := notices[NoticeLowBalance]
	if !n.direct || n.priority != "high" {
		t.Fatalf("low balance: %+v", n)
	}
}
