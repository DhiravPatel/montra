package cashcount

import (
	"errors"
	"sort"
)

// Envelopes split one balance into named parts plus Unassigned. Named
// envelopes hold what was moved into them less what was spent from them;
// Unassigned is the rest, so the parts always add up exactly to the
// balance. Moves between envelopes are not transactions: they never change
// the balance.

// Errors.
var (
	ErrSumMismatch   = errors.New("the envelopes do not add up to the balance")
	ErrNegativeShare = errors.New("an envelope cannot be filled with a negative amount")
	ErrInsufficient  = errors.New("the envelope does not hold that much")
	ErrSameEnvelope  = errors.New("choose two different envelopes")
	ErrNotPositive   = errors.New("amount must be positive")
)

// Unassigned is the balance minus every named envelope's balance.
func Unassigned(balance int64, envelopes []int64) (int64, error) {
	u := balance
	var err error
	for _, e := range envelopes {
		if u, err = sub(u, e); err != nil {
			return 0, err
		}
	}
	return u, nil
}

// CheckSplit verifies a proposed split: no negative share, and the named
// shares plus Unassigned equal the balance exactly.
func CheckSplit(balance int64, shares []int64, unassigned int64) error {
	total := unassigned
	var err error
	for _, s := range shares {
		if s < 0 {
			return ErrNegativeShare
		}
		if total, err = add(total, s); err != nil {
			return err
		}
	}
	if total != balance {
		return ErrSumMismatch
	}
	return nil
}

// Move is money moved between two envelopes; an empty ID is Unassigned.
type Move struct {
	From, To    string
	AmountMinor int64
}

// PlanFill returns the moves that take envelopes from their current
// balances to the target ones, each through Unassigned: an envelope that
// grows is filled from Unassigned, one that shrinks returns the difference
// to Unassigned. Envelopes are taken in ID order (deterministic); targets
// for unknown envelopes are ignored by the caller's validation.
func PlanFill(current, target map[string]int64) ([]Move, error) {
	ids := make([]string, 0, len(target))
	for id := range target {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []Move
	for _, id := range ids {
		if id == "" {
			continue
		}
		d, err := sub(target[id], current[id])
		if err != nil {
			return nil, err
		}
		switch {
		case d > 0:
			out = append(out, Move{From: "", To: id, AmountMinor: d})
		case d < 0:
			out = append(out, Move{From: id, To: "", AmountMinor: -d})
		}
	}
	return out, nil
}

// CheckMove validates a move from an envelope holding available: positive,
// two different envelopes, and never more than the source holds (a source
// already at or below zero can give nothing).
func CheckMove(from, to string, amount, available int64) error {
	if amount <= 0 {
		return ErrNotPositive
	}
	if from == to {
		return ErrSameEnvelope
	}
	if amount > available {
		return ErrInsufficient
	}
	return nil
}

// Shortfall is how far an envelope holding available would go below zero
// after spending amount (0 when it would not).
func Shortfall(available, amount int64) int64 {
	if amount <= available {
		return 0
	}
	if available < 0 {
		return amount
	}
	return amount - available
}

// Leftover policies of a monthly reset.
const (
	LeftoverKeep   = "keep"   // the leftover stays; the target is added on top
	LeftoverReturn = "return" // the leftover returns to Unassigned; the envelope is filled to its target
)

// Reset is what a monthly reset moves: Return goes back to Unassigned,
// Fill comes from Unassigned.
type Reset struct {
	Return int64
	Fill   int64
}

// PlanReset works out an envelope's monthly reset. With LeftoverReturn a
// positive balance returns to Unassigned and the envelope is then filled
// to its target; with LeftoverKeep the target is added to what is left.
// A fill never takes more than Unassigned holds at that point (it never
// pushes Unassigned below zero), and nothing is filled without a target.
func PlanReset(balance, target, unassigned int64, leftover string) (Reset, error) {
	var r Reset
	if leftover == LeftoverReturn && balance > 0 {
		r.Return = balance
		var err error
		if unassigned, err = add(unassigned, balance); err != nil {
			return Reset{}, err
		}
		balance = 0
	}
	if target <= 0 {
		return r, nil
	}
	want := target
	if leftover == LeftoverReturn && balance < 0 {
		// An overspent envelope starts the month at its target.
		var err error
		if want, err = sub(target, balance); err != nil {
			return Reset{}, err
		}
	}
	if unassigned <= 0 {
		return r, nil
	}
	if want > unassigned {
		want = unassigned
	}
	r.Fill = want
	return r, nil
}
