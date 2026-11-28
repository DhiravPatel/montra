package cards

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// CardEMIInput turns a purchase on the card into a card EMI.
type CardEMIInput struct {
	TransactionID uuid.UUID `json:"transaction_id" doc:"A posted purchase (an expense) on this card"`
	Kind          string    `json:"kind" enum:"no_cost,standard" doc:"no_cost: 0 % (the bank's interest is offset by a discount); standard: at annual_rate"`
	TenureMonths  int       `json:"tenure_months" minimum:"1" maximum:"120" doc:"A no-cost EMI: at most 60 (422 card_emi_tenure_too_long)"`
	FirstDueOn    string    `json:"first_due_on,omitempty" doc:"YYYY-MM-DD: the first EMI date. Default: the due date of the statement that includes the purchase (the recorded statement's due date when there is one). Must be after the purchase date and within a year of it (422 card_emi_first_due_invalid)"`
	AnnualRate    string    `json:"annual_rate,omitempty" maxLength:"12" doc:"standard: percent a year, up to 4 decimals (required); no_cost: leave empty"`
	ProcessingFee string    `json:"processing_fee,omitempty" doc:"Optional processing fee (the card's currency)"`
	GST           string    `json:"gst,omitempty" doc:"no_cost only: GST on the interest from your statement"`
}

// CreateEMI turns a purchase into a card EMI: exactly one loan, created by
// the EMI hook in the same transaction, linked to the purchase. No balance
// changes. 503 FEATURE_NOT_CONFIGURED without the hook.
func (s *Service) CreateEMI(ctx context.Context, id uuid.UUID, key string, in CardEMIInput) (*CardDetail, bool, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, false, err
	}
	if s.EMI == nil {
		return nil, false, apperr.Unavailable(apperr.CodeNotConfigured, "Card EMIs are not available on this server.")
	}
	var out CardDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cards.emi.create", map[string]any{"card": id, "in": in}, func() (CardDetail, error) {
			c, err := loadCard(ctx, tx, uid, id, true)
			if err != nil {
				return CardDetail{}, err
			}
			if c.archivedAt != nil {
				return CardDetail{}, apperr.Rule("card_archived", "This card is archived. Restore it first.", nil)
			}
			sd, dd, ok := c.days()
			if !ok {
				return CardDetail{}, apperr.Rule("card_cycle_days_missing", "Enter the card's statement day and payment due day.", nil)
			}
			var typ, dir, status, cur string
			var amount int64
			var date time.Time
			err = tx.QueryRow(ctx, `select type, direction, status, currency, amount_minor, local_date from transactions
				where id = $1 and account_id = $2 and user_id = $3 and deleted_at is null for update`, in.TransactionID, id, uid).
				Scan(&typ, &dir, &status, &cur, &amount, &date)
			if database.IsNoRows(err) {
				return CardDetail{}, apperr.NotFound("transaction")
			}
			if err != nil {
				return CardDetail{}, err
			}
			if typ != "expense" || dir != "outflow" || status != "posted" {
				return CardDetail{}, apperr.Rule("card_emi_not_purchase", "Only a posted purchase on this card can become a card EMI.", nil)
			}
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from card_emis where transaction_id = $1)`, in.TransactionID).Scan(&exists); err != nil {
				return CardDetail{}, err
			}
			if exists {
				return CardDetail{}, apperr.ConflictCode("card_emi_exists", "This purchase is already a card EMI.", nil)
			}
			req := CardEMIRequest{UserID: uid, AccountID: id, TransactionID: in.TransactionID, Kind: in.Kind, Label: c.name, Currency: cur,
				Principal: amount, TenureMonths: in.TenureMonths, EMIDay: dd}
			date = cardcycle.Day(date)
			req.StartOn = date
			if req.FirstDueOn, err = s.emiFirstDue(ctx, tx, c, date, sd, dd, in.FirstDueOn); err != nil {
				return CardDetail{}, err
			}
			if max := maxEMITenure(in.Kind); in.TenureMonths < 1 || in.TenureMonths > max {
				return CardDetail{}, apperr.Rule("card_emi_tenure_too_long", "A no-cost EMI runs for at most 60 months, a standard card EMI for at most 120.",
					map[string]string{"max": strconv.Itoa(max)})
			}
			rate := strings.TrimSpace(in.AnnualRate)
			switch in.Kind {
			case EMINoCost:
				if rate != "" && rate != "0" {
					return CardDetail{}, apperr.Rule("card_emi_rate_not_allowed", "A no-cost EMI has no interest rate. Choose a standard EMI instead.", nil)
				}
			case EMIStandard:
				if rate == "" {
					return CardDetail{}, apperr.FieldError("body.annual_rate", "Enter the EMI's annual rate.")
				}
				if req.AnnualRatePPM, err = parsePercent("body.annual_rate", rate, 4, 999999); err != nil {
					return CardDetail{}, err
				}
				if strings.TrimSpace(in.GST) != "" {
					return CardDetail{}, apperr.FieldError("body.gst", "GST is entered for no-cost EMIs only.")
				}
			}
			if strings.TrimSpace(in.ProcessingFee) != "" {
				v, err := parseNonNeg("body.processing_fee", in.ProcessingFee, cur)
				if err != nil {
					return CardDetail{}, err
				}
				req.ProcessingFee = &v
			}
			if strings.TrimSpace(in.GST) != "" {
				v, err := parseNonNeg("body.gst", in.GST, cur)
				if err != nil {
					return CardDetail{}, err
				}
				req.GST = &v
			}
			loanID, err := s.EMI.CreateCardEMIInTx(ctx, tx, req)
			if err != nil {
				return CardDetail{}, err
			}
			eid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into card_emis (id, account_id, user_id, transaction_id, loan_id, kind, tenure_months)
				values ($1,$2,$3,$4,$5,$6,$7)`, eid, id, uid, in.TransactionID, loanID, in.Kind, in.TenureMonths); err != nil {
				return CardDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, "card_emi", eid, "created", map[string]any{"account_id": id, "loan_id": loanID, "kind": in.Kind}); err != nil {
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

// Card EMI tenures: a no-cost EMI runs for at most loancalc.MaxNoCostTenure
// months (Loans refuses more, and banks do not offer them); a standard card
// EMI for at most 120 (the card_emis check).
const maxStandardEMITenure = 120

func maxEMITenure(kind string) int {
	if kind == EMINoCost {
		return loancalc.MaxNoCostTenure
	}
	return maxStandardEMITenure
}

// emiFirstDue is a card EMI's first EMI date: the date sent, or the due
// date of the statement that includes the purchase (the recorded one's
// when that statement is recorded, otherwise from the card's due day). It
// falls after the purchase and within a year of it, as Loans requires.
func (s *Service) emiFirstDue(ctx context.Context, tx pgx.Tx, c *cardRow, purchase time.Time, sd, dd int, sent string) (time.Time, error) {
	var first time.Time
	if strings.TrimSpace(sent) != "" {
		v, err := parseDate("body.first_due_on", sent)
		if err != nil {
			return time.Time{}, err
		}
		first = v
	} else {
		cy := cardcycle.CycleFor(purchase, sd)
		first = cardcycle.DueDate(cy.End, dd)
		var recorded time.Time
		err := tx.QueryRow(ctx, `select due_date from card_statements where account_id = $1 and statement_date = $2 and voided_at is null`,
			c.id, cy.End).Scan(&recorded)
		switch {
		case err == nil:
			first = cardcycle.Day(recorded)
		case !database.IsNoRows(err):
			return time.Time{}, err
		}
	}
	if !first.After(purchase) || first.After(purchase.AddDate(1, 0, 0)) {
		return time.Time{}, apperr.Rule("card_emi_first_due_invalid", "The first EMI must fall after the purchase date and within a year of it.",
			map[string]string{"purchase_on": dateStr(purchase)})
	}
	return first, nil
}

func listEMIs(ctx context.Context, tx pgx.Tx, c *cardRow) ([]CardEMI, error) {
	rows, err := tx.Query(ctx, `select e.id, e.transaction_id, e.loan_id, e.kind, e.tenure_months, t.amount_minor, t.local_date, t.description, e.created_at
		from card_emis e join transactions t on t.id = e.transaction_id where e.account_id = $1 order by e.created_at desc limit 200`, c.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CardEMI{}
	for rows.Next() {
		var e CardEMI
		var amt int64
		var d time.Time
		if err := rows.Scan(&e.ID, &e.TransactionID, &e.LoanID, &e.Kind, &e.TenureMonths, &amt, &d, &e.Description, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Amount, e.PurchaseOn = m(amt, c.currency), dateStr(d)
		out = append(out, e)
	}
	return out, rows.Err()
}

// EMIPurchase is the card purchase a card EMI's loan was created from.
type EMIPurchase struct {
	CardID        uuid.UUID
	CardName      string
	TransactionID uuid.UUID
	PurchaseOn    time.Time
	AmountMinor   int64
	Currency      string
	Description   *string
	Kind          string // EMINoCost or EMIStandard
}

// EMIPurchaseInTx finds the card purchase uid's loan loanID was created
// from (the card_emis link), or nil. internal/app hands it to Loans for the
// loan detail's "from card purchase".
func EMIPurchaseInTx(ctx context.Context, tx pgx.Tx, uid, loanID uuid.UUID) (*EMIPurchase, error) {
	var p EMIPurchase
	err := tx.QueryRow(ctx, `select e.account_id, a.name, e.transaction_id, t.local_date, t.amount_minor, t.currency, t.description, e.kind
		from card_emis e join financial_accounts a on a.id = e.account_id join transactions t on t.id = e.transaction_id
		where e.loan_id = $1 and e.user_id = $2`, loanID, uid).
		Scan(&p.CardID, &p.CardName, &p.TransactionID, &p.PurchaseOn, &p.AmountMinor, &p.Currency, &p.Description, &p.Kind)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.PurchaseOn = cardcycle.Day(p.PurchaseOn)
	return &p, nil
}
