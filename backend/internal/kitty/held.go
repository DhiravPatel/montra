package kitty

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// KittyHeldDTO is money the caller holds for others, per account they
// chose (spec §1.7): "Held for others: ₹X across N kitties".
type KittyHeldDTO struct {
	AccountID *uuid.UUID       `json:"account_id,omitempty" doc:"null: kitties you hold without choosing an account"`
	Currency  string           `json:"currency"`
	Held      apitypes.Money   `json:"held_for_others" doc:"Σ over the kitties of cash on hand − your own net (never below 0 per kitty): money in your hands that belongs to the other members"`
	CashTotal apitypes.Money   `json:"cash_on_hand" doc:"Σ cash on hand of these kitties"`
	Kitties   []KittyHeldEntry `json:"kitties"`
}

// KittyHeldEntry is one kitty in a held line.
type KittyHeldEntry struct {
	KittyID    uuid.UUID      `json:"kitty_id"`
	GroupID    uuid.UUID      `json:"group_id"`
	Name       string         `json:"name"`
	Held       apitypes.Money `json:"held_for_others"`
	CashOnHand apitypes.Money `json:"cash_on_hand"`
}

// Held lists what the caller holds for others, grouped by account. It is a
// label only: kitty money is never the holder's income or spending.
func (s *Service) Held(ctx context.Context) ([]KittyHeldDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []KittyHeldDTO{}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+kittyCols+`, (select a.account_id from kitty_holder_accounts a where a.kitty_id = k.id and a.user_id = $1)
			from kitties k where k.holder_user_id = $1 and k.state in ('collecting','active','closing') order by k.created_at`, me)
		if err != nil {
			return err
		}
		type held struct {
			k    *kittyRow
			acct *uuid.UUID
		}
		var hs []held
		for rows.Next() {
			var acct *uuid.UUID
			k := &kittyRow{}
			if err := rows.Scan(append(k.dest(), &acct)...); err != nil {
				rows.Close()
				return err
			}
			hs = append(hs, held{k, acct})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		type key struct {
			acct uuid.UUID
			cur  string
		}
		idx := map[key]int{}
		for _, h := range hs {
			l, err := loadLedger(ctx, tx, h.k, nil)
			if err != nil {
				return err
			}
			mine := l.net(me)
			held := max(l.cash-mine, 0)
			kk := key{cur: h.k.Currency}
			if h.acct != nil {
				kk.acct = *h.acct
			}
			i, ok := idx[kk]
			if !ok {
				i = len(out)
				idx[kk] = i
				out = append(out, KittyHeldDTO{AccountID: h.acct, Currency: h.k.Currency, Held: money(0, h.k.Currency), CashTotal: money(0, h.k.Currency),
					Kitties: []KittyHeldEntry{}})
			}
			o := &out[i]
			o.Held = money(o.Held.AmountMinor+held, h.k.Currency)
			o.CashTotal = money(o.CashTotal.AmountMinor+l.cash, h.k.Currency)
			o.Kitties = append(o.Kitties, KittyHeldEntry{KittyID: h.k.ID, GroupID: h.k.GroupID, Name: h.k.Name, Held: money(held, h.k.Currency),
				CashOnHand: money(l.cash, h.k.Currency)})
		}
		return nil
	})
	return out, database.MapError(err)
}
