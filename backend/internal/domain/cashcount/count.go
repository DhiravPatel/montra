package cashcount

import (
	"errors"
	"math/bits"
)

// Line is one denomination of a count and how many pieces were counted.
type Line struct {
	Denomination
	Quantity int64
}

// Subtotal is value × quantity, exactly, or an error when out of range.
func (l Line) Subtotal() (int64, error) {
	if err := l.Validate(); err != nil {
		return 0, err
	}
	if l.Quantity < 0 || l.Quantity > MaxQuantity {
		return 0, ErrInvalidQuantity
	}
	hi, lo := bits.Mul64(uint64(l.ValueMinor), uint64(l.Quantity))
	if hi != 0 || lo > uint64(MaxTotalMinor) {
		return 0, ErrTotalOutOfRange
	}
	return int64(lo), nil
}

// LineError says which line failed and why.
type LineError struct {
	Index int
	Err   error
}

func (e *LineError) Error() string { return e.Err.Error() }

// Unwrap exposes the cause for errors.Is.
func (e *LineError) Unwrap() error { return e.Err }

// Total is the exact sum of value × quantity over the lines. A
// denomination listed twice, an invalid line or a total above
// MaxTotalMinor is an error (a *LineError naming the line when one is to
// blame).
func Total(lines []Line) (int64, error) {
	if len(lines) > MaxLines {
		return 0, ErrTooMany
	}
	seen := make(map[Key]bool, len(lines))
	var total int64
	for i, l := range lines {
		sub, err := l.Subtotal()
		if err != nil {
			return 0, &LineError{Index: i, Err: err}
		}
		if seen[l.Key()] {
			return 0, &LineError{Index: i, Err: ErrDuplicate}
		}
		seen[l.Key()] = true
		total += sub // both ≤ MaxTotalMinor (10^15): no int64 overflow
		if total > MaxTotalMinor {
			return 0, &LineError{Index: i, Err: ErrTotalOutOfRange}
		}
	}
	return total, nil
}

// NonZero returns the lines with a quantity, in their order.
func NonZero(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		if l.Quantity != 0 {
			out = append(out, l)
		}
	}
	return out
}

// Count statuses.
const (
	StatusMatched  = "matched"  // the count equals the expected balance
	StatusOpen     = "open"     // a difference waits for a decision
	StatusResolved = "resolved" // the difference was explained or recorded; balance equals the count
	StatusLeft     = "left"     // the person left the difference as it is
)

// Comparison is a count compared with what was expected.
type Comparison struct {
	Total      int64
	Expected   int64
	Difference int64 // Total − Expected: negative = less cash than tracked
	Status     string
}

// ErrOverflow is returned when an amount cannot be represented.
var ErrOverflow = errors.New("arithmetic overflow")

// Compare compares a counted total with the expected balance.
func Compare(total, expected int64) (Comparison, error) {
	d, err := sub(total, expected)
	if err != nil {
		return Comparison{}, err
	}
	c := Comparison{Total: total, Expected: expected, Difference: d, Status: StatusOpen}
	if d == 0 {
		c.Status = StatusMatched
	}
	return c, nil
}

// Item is something the person forgot to record: an expense lowers the
// tracked balance, an income raises it.
type Item struct {
	Income      bool
	AmountMinor int64
}

// Remaining is what is still unexplained after recording the items: the
// counted total minus the expected balance once the items are in it. Zero
// means the items explain the difference exactly.
func Remaining(total, expected int64, items []Item) (int64, error) {
	e := expected
	var err error
	for _, it := range items {
		if it.AmountMinor <= 0 {
			return 0, ErrInvalidValue
		}
		if it.Income {
			e, err = add(e, it.AmountMinor)
		} else {
			e, err = sub(e, it.AmountMinor)
		}
		if err != nil {
			return 0, err
		}
	}
	return sub(total, e)
}

func add(a, b int64) (int64, error) {
	c := a + b
	if (c > a) != (b > 0) {
		return 0, ErrOverflow
	}
	return c, nil
}

func sub(a, b int64) (int64, error) {
	c := a - b
	if (c < a) != (b > 0) {
		return 0, ErrOverflow
	}
	return c, nil
}
