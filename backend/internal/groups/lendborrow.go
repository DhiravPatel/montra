package groups

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
)

// Moving a pair's group balance to Lend & Borrow (docs/PENDING_FEATURE.md
// §2.4 H, ADR-052): when the other person accepts, a confirmed settlement
// marked converted_to_iou (settlements.converted_iou_id) is recorded for the
// same amount, so it counts in group balances exactly like a confirmed
// payment, and the debt continues as a shared IOU. These helpers run inside
// the caller's (RLS) transaction; the caller must be an active member.

// PairPosition is two members' current standing in a group.
type PairPosition struct {
	GroupID     uuid.UUID
	GroupName   string
	Currency    string
	Timezone    string
	GroupActive bool
	ActiveA     bool  // a is an active member
	ActiveB     bool  // b is an active member
	NetA        int64 // positive: a is owed; negative: a owes
	NetB        int64
	// Suggested is what a owes b (positive) or b owes a (negative) in the
	// group's own suggestions (simplified when the group simplifies debts).
	Suggested int64
}

// PairPositionInTx derives the pair's balances like GET /groups/{id}/balances.
func (s *Service) PairPositionInTx(ctx context.Context, tx pgx.Tx, groupID, a, b uuid.UUID) (*PairPosition, error) {
	_, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	bal, err := s.balances(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	p := &PairPosition{GroupID: g.ID, GroupName: g.Name, Currency: g.BaseCurrency, Timezone: g.Timezone, GroupActive: g.Status == "active"}
	for _, m := range bal.Balances {
		switch m.UserID {
		case a:
			p.NetA = m.Net.AmountMinor
		case b:
			p.NetB = m.Net.AmountMinor
		}
	}
	if err := tx.QueryRow(ctx, `select exists (select 1 from group_members where group_id = $1 and user_id = $2 and status = 'active'),
		exists (select 1 from group_members where group_id = $1 and user_id = $3 and status = 'active')`, groupID, a, b).Scan(&p.ActiveA, &p.ActiveB); err != nil {
		return nil, err
	}
	list := bal.OriginalDebts
	if bal.SimplifyEnabled {
		list = bal.Simplified
	}
	for _, t := range list {
		switch {
		case t.FromUserID == a && t.ToUserID == b:
			p.Suggested += t.Amount.AmountMinor
		case t.FromUserID == b && t.ToUserID == a:
			p.Suggested -= t.Amount.AmountMinor
		}
	}
	return p, nil
}

// MaxConvertible is the most that may be moved from debtor to creditor
// without overshooting either balance (both move toward zero).
func (p *PairPosition) MaxConvertible(debtorIsA bool) int64 {
	debt, credit := -p.NetA, p.NetB
	if !debtorIsA {
		debt, credit = -p.NetB, p.NetA
	}
	if debt <= 0 || credit <= 0 {
		return 0
	}
	return min(debt, credit)
}

// RecordIOUConversionInTx records the confirmed settlement (payer: the
// debtor, payee: the creditor) that moves the amount out of the group's
// balances, linked to the IOU. It returns the settlement ID.
func (s *Service) RecordIOUConversionInTx(ctx context.Context, tx pgx.Tx, uid, groupID, payer, payee uuid.UUID, amount int64, settledOn time.Time,
	iouID uuid.UUID) (uuid.UUID, error) {
	_, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := requireActive(g); err != nil {
		return uuid.Nil, err
	}
	if uid != payer && uid != payee {
		return uuid.Nil, apperr.Forbidden()
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into settlements (id, group_id, payer_user_id, payee_user_id, amount_minor, currency, method, status,
		proposed_by, confirmed_by, confirmed_at, note, settled_on, converted_iou_id)
		values ($1,$2,$3,$4,$5,$6,'other','confirmed',$7,$7,now(),'Moved to Lend & Borrow',$8,$9)`,
		id, g.ID, payer, payee, amount, g.BaseCurrency, uid, settledOn, iouID); err != nil {
		return uuid.Nil, err
	}
	return id, s.settlementChanged(ctx, tx, uid, g.ID, id, "settlement_converted_to_iou", "converted_to_iou")
}

func settlementConverted() error {
	return apperr.Rule("settlement_converted_to_iou", "This balance was moved to Lend & Borrow; change it there.", nil)
}
