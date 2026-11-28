package kitty

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cashcount"
	dk "montra/backend/internal/domain/kitty"
	mon "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KittyCountLineInput is one counted denomination (the Cash Drawer
// denomination counter).
type KittyCountLineInput struct {
	Kind     string `json:"kind" enum:"note,coin"`
	Value    string `json:"value" doc:"Denomination as a decimal in the kitty currency, e.g. 500 or 0.50"`
	Quantity int64  `json:"quantity" minimum:"0" maximum:"1000000"`
}

// KittyCashCountInput records the holder's count of the kitty's cash.
type KittyCashCountInput struct {
	Lines     []KittyCountLineInput `json:"lines,omitempty" maxItems:"60" doc:"Count by notes and coins; the total is their exact sum"`
	Counted   string                `json:"counted,omitempty" doc:"The total counted, when not counting by denomination (money in a bank account)"`
	Reason    string                `json:"reason,omitempty" enum:"missed_expense,missed_contribution,unexplained" doc:"Required when the count differs from cash on hand. missed_expense / missed_contribution: add the missing record now (nothing changes until you do); unexplained: recorded as a discrepancy, visible to every member"`
	Treatment string                `json:"treatment,omitempty" enum:"holder_absorbs,split_equally" doc:"unexplained: default the kitty's unexplained_treatment"`
}

// recordDiscrepancy records an unexplained difference and allocates it:
// holder absorbs (an advance when over, a debt of the holder when short) or
// split equally among the active members, the remainder on the attributed
// person.
func recordDiscrepancy(ctx context.Context, tx pgx.Tx, k *kittyRow, by *uuid.UUID, source string, countID, handoverID *uuid.UUID, d int64, treatment string,
	attributed uuid.UUID) error {
	did := uuid.New()
	if _, err := tx.Exec(ctx, `insert into kitty_discrepancies (id, kitty_id, group_id, source, cash_count_id, handover_id, amount_minor, treatment,
		attributed_user_id, recorded_by) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, did, k.ID, k.GroupID, source, countID, handoverID, d, treatment, attributed,
		by); err != nil {
		return err
	}
	ref := entryRef{discrepancy: &did}
	switch treatment {
	case "split_equally":
		ms, err := memberIDs(ctx, tx, k)
		if err != nil {
			return err
		}
		if len(ms) == 0 {
			ms = []uuid.UUID{attributed}
		}
		rem := 0
		for i, id := range ms {
			if id == attributed {
				rem = i
			}
		}
		parts, err := dk.Split(d, make([]int64, len(ms)), rem)
		if err != nil {
			return err
		}
		for i, id := range ms {
			if err := entry(ctx, tx, k, id, "discrepancy", parts[i], 0, ref, by); err != nil {
				return err
			}
		}
	default:
		if d > 0 {
			if err := entry(ctx, tx, k, attributed, "discrepancy", 0, d, ref, by); err != nil {
				return err
			}
		} else if err := entry(ctx, tx, k, attributed, "discrepancy", d, 0, ref, by); err != nil {
			return err
		}
	}
	return event(ctx, tx, k, by, "discrepancy_recorded", &attributed, &did, &d, map[string]any{"source": source, "treatment": treatment})
}

// CountCash records a cash count (holder; idempotent).
func (s *Service) CountCash(ctx context.Context, key string, id uuid.UUID, in KittyCashCountInput) (*KittyDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out KittyDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "kitty.cash_count.create", struct {
			Kitty uuid.UUID
			In    KittyCashCountInput
		}{id, in}, func() (KittyDetailDTO, error) {
			if err := s.countCash(ctx, tx, me, id, in); err != nil {
				return KittyDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

type storedLine struct {
	Kind     string `json:"kind"`
	Value    int64  `json:"value_minor"`
	Quantity int64  `json:"quantity"`
}

func (s *Service) countCash(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, in KittyCashCountInput) error {
	k, a, err := s.access(ctx, tx, me, id, true)
	if err != nil {
		return err
	}
	if !a.Holder {
		return apperr.Forbidden()
	}
	if err := requireGroupActive(a); err != nil {
		return err
	}
	if err := requireOpen(k); err != nil {
		return err
	}
	var counted int64
	stored := []storedLine{}
	switch {
	case len(in.Lines) > 0 && in.Counted != "":
		return apperr.FieldError("body.counted", "Send the lines or the total, not both.")
	case len(in.Lines) > 0:
		lines := make([]cashcount.Line, 0, len(in.Lines))
		for i, l := range in.Lines {
			f := "body.lines[" + strconv.Itoa(i) + "]"
			v, err := mon.Parse(l.Value, k.Currency, mon.ParseOptions{})
			if err != nil {
				return apperr.FieldError(f+".value", "Enter the denomination in "+k.Currency+".")
			}
			d := cashcount.Denomination{ValueMinor: v, Kind: l.Kind}
			if err := d.Validate(); err != nil {
				return apperr.FieldError(f, "Enter a note or coin and its value.")
			}
			lines = append(lines, cashcount.Line{Denomination: d, Quantity: l.Quantity})
		}
		total, err := cashcount.Total(lines)
		if err != nil {
			var le *cashcount.LineError
			if errors.As(err, &le) {
				return apperr.FieldError("body.lines["+strconv.Itoa(le.Index)+"]", "Check this line: "+le.Err.Error()+".")
			}
			return apperr.FieldError("body.lines", "Check the lines: "+err.Error()+".")
		}
		counted = total
		for _, l := range cashcount.NonZero(lines) {
			stored = append(stored, storedLine{Kind: l.Kind, Value: l.ValueMinor, Quantity: l.Quantity})
		}
	case in.Counted == "0":
		counted = 0
	default:
		if counted, err = finance.ParseAmount("body.counted", in.Counted, k.Currency); err != nil {
			return err
		}
	}
	l, err := loadLedger(ctx, tx, k, nil)
	if err != nil {
		return err
	}
	diff := counted - l.cash
	outcome := "matches"
	if diff != 0 {
		if in.Reason == "" {
			return apperr.Rule("kitty_count_differs", "The count differs from cash on hand; say why.", map[string]string{
				"expected": money(l.cash, k.Currency).Amount, "counted": money(counted, k.Currency).Amount, "difference": money(diff, k.Currency).Amount,
				"currency": k.Currency})
		}
		if outcome, err = oneOf("body.reason", in.Reason, "", "missed_expense", "missed_contribution", "unexplained"); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	cid := uuid.New()
	if _, err := tx.Exec(ctx, `insert into kitty_cash_counts (id, kitty_id, group_id, counted_by, counted_minor, expected_minor, difference_minor, outcome, lines)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, cid, k.ID, k.GroupID, me, counted, l.cash, diff, outcome, raw); err != nil {
		return err
	}
	if err := event(ctx, tx, k, &me, "cash_counted", nil, &cid, &counted, map[string]any{"outcome": outcome, "difference_minor": diff}); err != nil {
		return err
	}
	if outcome == "unexplained" {
		treatment, err := oneOf("body.treatment", in.Treatment, k.UnexplainedTreatment, "holder_absorbs", "split_equally")
		if err != nil {
			return err
		}
		if err := recordDiscrepancy(ctx, tx, k, &me, "cash_count", &cid, nil, diff, treatment, k.Holder); err != nil {
			return err
		}
	}
	if err := record(ctx, tx, &me, k, "kitty_cash_count", cid, outcome, map[string]any{"difference_minor": diff}); err != nil {
		return err
	}
	if err := bump(ctx, tx, k.ID); err != nil {
		return err
	}
	return s.recheck(ctx, tx, k, &me)
}
