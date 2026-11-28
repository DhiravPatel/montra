package cards

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// Fee kinds.
var FeeKinds = []string{"finance_charge", "late_fee", "gst", "annual_fee", "other"}

// CardFeeInput records a card fee: tag an existing transaction on the card
// (transaction_id), or record a new expense on the card (amount and
// local_date).
type CardFeeInput struct {
	Kind          string     `json:"kind" enum:"finance_charge,late_fee,gst,annual_fee,other"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"An existing spend on this card to tag"`
	Amount        string     `json:"amount,omitempty" doc:"A new fee: the amount charged (the card's currency)"`
	LocalDate     string     `json:"local_date,omitempty" doc:"A new fee: the date it was charged (YYYY-MM-DD; default today)"`
	Description   string     `json:"description,omitempty" maxLength:"200" doc:"A new fee: optional text (card numbers are refused: 422 contains_secret)"`
}

var feeLabel = map[string]string{"finance_charge": "Finance charges", "late_fee": "Late fee", "gst": "GST on card charges",
	"annual_fee": "Annual fee", "other": "Card fee"}

// RecordFee tags or records a card fee (idempotent with Idempotency-Key).
// A new fee is an ordinary expense on the card, so balances change exactly
// as for any expense; tagging an existing one changes nothing but the tag.
func (s *Service) RecordFee(ctx context.Context, id uuid.UUID, key string, in CardFeeInput) (*CardDetail, bool, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CardDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cards.fee.record", map[string]any{"card": id, "in": in}, func() (CardDetail, error) {
			c, err := loadCard(ctx, tx, uid, id, true)
			if err != nil {
				return CardDetail{}, err
			}
			if c.archivedAt != nil {
				return CardDetail{}, apperr.Rule("card_archived", "This card is archived. Restore it first.", nil)
			}
			var txID uuid.UUID
			if in.TransactionID != nil {
				if in.Amount != "" || in.LocalDate != "" || in.Description != "" {
					return CardDetail{}, apperr.FieldError("body.transaction_id", "Send either transaction_id or a new fee's amount and date, not both.")
				}
				var typ, dir string
				err := tx.QueryRow(ctx, `select type, direction from transactions where id = $1 and account_id = $2 and user_id = $3
					and deleted_at is null and status in ('posted','pending')`, *in.TransactionID, id, uid).Scan(&typ, &dir)
				if database.IsNoRows(err) {
					return CardDetail{}, apperr.NotFound("transaction")
				}
				if err != nil {
					return CardDetail{}, err
				}
				if cardcycle.Classify(typ, dir) != cardcycle.KindSpend {
					return CardDetail{}, apperr.Rule("card_fee_not_spend", "Only a charge on this card can be tagged as a fee.", nil)
				}
				txID = *in.TransactionID
			} else {
				if in.Amount == "" {
					return CardDetail{}, apperr.FieldError("body.amount", "Enter the fee amount, or choose a transaction to tag.")
				}
				desc, err := cleanText("body.description", in.Description, 200)
				if err != nil {
					return CardDetail{}, err
				}
				text := feeLabel[in.Kind]
				if desc != nil {
					text = *desc
				}
				date := in.LocalDate
				if date == "" {
					today, err := s.today(ctx, tx, uid)
					if err != nil {
						return CardDetail{}, err
					}
					date = dateStr(today)
				}
				if txID, err = s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: ledger.TypeExpense, AccountID: id, Amount: in.Amount,
					LocalDate: date, Description: text}, "manual", nil); err != nil {
					return CardDetail{}, err
				}
			}
			var tagged bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from card_fees where transaction_id = $1 and removed_at is null)`, txID).Scan(&tagged); err != nil {
				return CardDetail{}, err
			}
			if tagged {
				return CardDetail{}, apperr.ConflictCode("card_fee_exists", "This transaction is already tagged as a card fee.", nil)
			}
			fid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into card_fees (id, account_id, user_id, transaction_id, kind) values ($1,$2,$3,$4,$5)`,
				fid, id, uid, txID, in.Kind); err != nil {
				return CardDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, "card_fee", fid, "created", map[string]any{"account_id": id, "kind": in.Kind, "new_transaction": in.TransactionID == nil}); err != nil {
				return CardDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, id)
			if err != nil {
				return CardDetail{}, err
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

// RemoveFee removes a fee tag (kept as history; the transaction stays).
func (s *Service) RemoveFee(ctx context.Context, id, feeID uuid.UUID, version int32) (*CardDetail, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, c *cardRow) error {
		tag, err := tx.Exec(ctx, `update card_fees set removed_at = now() where id = $1 and account_id = $2 and user_id = $3 and removed_at is null`,
			feeID, id, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("fee")
		}
		return s.audit(ctx, tx, uid, "card_fee", feeID, "removed", map[string]any{"account_id": id})
	})
}

// feesByCycle groups the card's fees dated from since by cycle, newest first.
func feesByCycle(ctx context.Context, tx pgx.Tx, c *cardRow, statementDay int, since time.Time) ([]CardCycleFees, error) {
	rows, err := tx.Query(ctx, `select f.id, f.transaction_id, f.kind, t.local_date, t.amount_minor, t.description
		from card_fees f join transactions t on t.id = f.transaction_id
		where f.account_id = $1 and f.removed_at is null and t.deleted_at is null and t.status in ('posted','pending') and t.local_date >= $2
		order by t.local_date desc, f.created_at desc`, c.id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := map[string]*CardCycleFees{}
	sums := map[string]map[string]int64{}
	for rows.Next() {
		var f CardFee
		var d time.Time
		var amt int64
		if err := rows.Scan(&f.ID, &f.TransactionID, &f.Kind, &d, &amt, &f.Description); err != nil {
			return nil, err
		}
		f.LocalDate, f.Amount = dateStr(d), m(amt, c.currency)
		cy := cardcycle.CycleFor(d, statementDay)
		k := dateStr(cy.End)
		g, ok := groups[k]
		if !ok {
			g = &CardCycleFees{CycleStart: dateStr(cy.Start), StatementDate: k, Fees: []CardFee{}, ByKind: []CardFeeKindTotal{}}
			groups[k], sums[k] = g, map[string]int64{}
		}
		g.Fees = append(g.Fees, f)
		sums[k][f.Kind] += amt
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []CardCycleFees{}
	for k, g := range groups {
		var total int64
		for _, kind := range FeeKinds {
			if v, ok := sums[k][kind]; ok {
				g.ByKind = append(g.ByKind, CardFeeKindTotal{Kind: kind, Amount: m(v, c.currency)})
				total += v
			}
		}
		g.Total = m(total, c.currency)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StatementDate > out[j].StatementDate })
	return out, nil
}

// CardInterest is the interest (fees tagged finance_charge) charged on one
// card in a date range, in the card's currency.
type CardInterest struct {
	CardID        uuid.UUID
	Currency      string
	InterestMinor int64
}

// InterestChargedInTx sums the finance charges (card fees of kind
// finance_charge, on live posted or pending transactions) dated from..to
// (inclusive local dates) per card of uid, archived cards included: what
// Credit Card Manager records as interest. Year in Review reads it through
// internal/app. Cards with none are left out.
func InterestChargedInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CardInterest, error) {
	rows, err := tx.Query(ctx, `select f.account_id, t.currency, sum(t.amount_minor)::bigint
		from card_fees f join transactions t on t.id = f.transaction_id
		where f.user_id = $1 and f.kind = 'finance_charge' and f.removed_at is null and t.deleted_at is null
		  and t.status in ('posted','pending') and t.local_date between $2 and $3
		group by f.account_id, t.currency order by f.account_id, t.currency`, uid, cardcycle.Day(from), cardcycle.Day(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CardInterest{}
	for rows.Next() {
		var c CardInterest
		if err := rows.Scan(&c.CardID, &c.Currency, &c.InterestMinor); err != nil {
			return nil, err
		}
		if c.InterestMinor > 0 {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}
