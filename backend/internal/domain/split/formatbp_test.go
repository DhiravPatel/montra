package split

import "testing"

func TestFormatBP(t *testing.T) {
	for bp, want := range map[int64]string{0: "0.00", 5: "0.05", 3333: "33.33", 10000: "100.00", -150: "-1.50"} {
		if got := FormatBP(bp); got != want {
			t.Errorf("FormatBP(%d) = %q, want %q", bp, got, want)
		}
		if bp >= 0 {
			if back, err := ParsePercent(want); err != nil || back != bp {
				t.Errorf("ParsePercent(%q) = %d, %v", want, back, err)
			}
		}
	}
}
