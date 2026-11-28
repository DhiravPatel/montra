package jobs

import (
	"testing"
	"time"
)

// JOB-003/JOB-004: retries wait an exponential, fully jittered delay:
// attempt n waits between 1s and 5s·2^(n-1)+1s, capped at an hour (+1s).
// Attempts below 1 count as the first, and huge attempt numbers never
// overflow into a zero or negative delay.
func TestBackoffIsExponentialWithFullJitter(t *testing.T) {
	const samples = 2000
	prevMax := time.Duration(0)
	for attempt := 0; attempt <= 64; attempt++ {
		n := max(attempt, 1)
		ceiling := time.Hour
		if n-1 < 20 && 5*time.Second<<(n-1) < time.Hour {
			ceiling = 5 * time.Second << (n - 1)
		}
		lo, hi := time.Second, ceiling+time.Second
		var maxSeen time.Duration
		distinct := map[time.Duration]bool{}
		for i := 0; i < samples; i++ {
			d := Backoff(attempt)
			if d < lo || d >= hi {
				t.Fatalf("Backoff(%d) = %s, want in [%s, %s)", attempt, d, lo, hi)
			}
			maxSeen = max(maxSeen, d)
			distinct[d] = true
		}
		if len(distinct) < samples/2 {
			t.Fatalf("Backoff(%d) is not jittered: %d distinct values in %d", attempt, len(distinct), samples)
		}
		// The delay grows with each attempt until the cap: the largest of
		// 2000 samples is far above the previous attempt's whole range.
		if attempt >= 2 && ceiling < time.Hour && maxSeen <= prevMax {
			t.Fatalf("Backoff(%d) max %s did not grow past attempt %d's max %s", attempt, maxSeen, attempt-1, prevMax)
		}
		prevMax = maxSeen
	}
}
