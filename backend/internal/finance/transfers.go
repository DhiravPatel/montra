package finance

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/transfer"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// TransferInput moves money between two of the caller's accounts.
type TransferInput struct {
	FromAccountID uuid.UUID `json:"from_account_id"`
	ToAccountID   uuid.UUID `json:"to_account_id"`
	Amount        string    `json:"amount" doc:"Amount leaving the source account (source currency)"`
	ToAmount      string    `json:"to_amount,omitempty" doc:"Amount arriving (destination currency); required for cross-currency unless fx_rate is given"`
	FXRate        string    `json:"fx_rate,omitempty" doc:"Destination units per source unit (exact decimal)"`
	Fee           string    `json:"fee,omitempty" doc:"Fee charged to the source account (recorded as a separate expense)"`
	LocalDate     string    `json:"local_date,omitempty"`
	Description   string    `json:"description,omitempty" maxLength:"500"`
	Notes         string    `json:"notes,omitempty" maxLength:"4000"`
	// DescriptionCode names a transfer Montra records for the person
	// (Cash Drawer's ATM withdrawal or cash deposit) on both legs; Description
	// then holds only text the person typed. FeeDescriptionCode does the same
	// for the fee leg (instead of the English "Transfer fee"). Never from the
	// request body.
	DescriptionCode    string `json:"-"`
	FeeDescriptionCode string `json:"-"`
}

// TransferDTO describes a transfer and its legs.
type TransferDTO struct {
	ID                uuid.UUID       `json:"id"`
	FromAccountID     uuid.UUID       `json:"from_account_id"`
	ToAccountID       uuid.UUID       `json:"to_account_id"`
	FromTransactionID uuid.UUID       `json:"from_transaction_id"`
	ToTransactionID   uuid.UUID       `json:"to_transaction_id"`
	FeeTransactionID  *uuid.UUID      `json:"fee_transaction_id,omitempty"`
	FromAmount        apitypes.Money  `json:"from_amount"`
	ToAmount          apitypes.Money  `json:"to_amount"`
	FXRate            *string         `json:"fx_rate,omitempty"`
	FXRateSource      *string         `json:"fx_rate_source,omitempty"`
	Fee               *apitypes.Money `json:"fee,omitempty"`
	Status            string          `json:"status" enum:"posted,voided,unconverted" doc:"unconverted: a conversion that was undone (its transactions are an expense and an income again)"`
	LocalDate         string          `json:"local_date" doc:"YYYY-MM-DD (from the outgoing leg)"`
	Description       *string         `json:"description,omitempty"`
	DescriptionCode   *string         `json:"description_code,omitempty" enum:"atm_withdrawal,cash_deposit" doc:"A transfer Montra recorded for you (Cash Drawer ATM withdrawal or cash deposit): show its label in your language when there is no description"`
	Notes             *string         `json:"notes,omitempty"`
	ConversionID      *uuid.UUID      `json:"conversion_id,omitempty" doc:"Set when the transfer was converted from an existing expense and income (undo with POST /transactions/transfers/{id}/undo-conversion)"`
	CreatedAt         time.Time       `json:"created_at"`
}

const transferSelect = `select tr.id, tr.from_account_id, tr.to_account_id, tr.from_transaction_id, tr.to_transaction_id, tr.fee_transaction_id,
	tr.from_amount_minor, tr.from_currency, tr.to_amount_minor, tr.to_currency, tr.fx_rate::text, tr.fx_rate_source, tr.fee_minor, tr.status,
	ft.local_date, ft.description, ft.notes, tr.created_at, (select c.id from transfer_conversions c where c.transfer_id = tr.id), ft.description_code
	from transfers tr join transactions ft on ft.id = tr.from_transaction_id`

func scanTransfer(r pgx.Row) (*TransferDTO, error) {
	var t TransferDTO
	var fa, ta, fee int64
	var fc, tc string
	var d time.Time
	if err := r.Scan(&t.ID, &t.FromAccountID, &t.ToAccountID, &t.FromTransactionID, &t.ToTransactionID, &t.FeeTransactionID,
		&fa, &fc, &ta, &tc, &t.FXRate, &t.FXRateSource, &fee, &t.Status, &d, &t.Description, &t.Notes, &t.CreatedAt, &t.ConversionID, &t.DescriptionCode); err != nil {
		return nil, err
	}
	t.LocalDate = LocalDateString(d)
	t.FromAmount, t.ToAmount = m(fa, fc), m(ta, tc)
	if fee > 0 {
		f := m(fee, fc)
		t.Fee = &f
	}
	return &t, nil
}

// CreateTransfer records a transfer atomically (spec §18 "Transfer").
func (s *Service) CreateTransfer(ctx context.Context, key string, in TransferInput) (*TransferDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	if in.FromAccountID == in.ToAccountID {
		return nil, false, apperr.FieldError("body.to_account_id", "Choose two different accounts.")
	}
	var out TransferDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "transfer.create", in, func() (TransferDTO, error) {
			return s.createTransfer(ctx, tx, uid, in, "manual", nil)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// CreateTransferInTx records a transfer inside an existing transaction
// (recurring generation). The caller provides idempotency (occurrence key).
func (s *Service) CreateTransferInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in TransferInput, source string, prov *Provenance) (TransferDTO, error) {
	return s.createTransfer(ctx, tx, uid, in, source, prov)
}

func (s *Service) createTransfer(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in TransferInput, source string, prov *Provenance) (TransferDTO, error) {
	if in.FromAccountID == in.ToAccountID {
		return TransferDTO{}, apperr.FieldError("body.to_account_id", "Choose two different accounts.")
	}
	u, err := LoadUser(ctx, tx, uid)
	if err != nil {
		return TransferDTO{}, err
	}
	accounts := map[uuid.UUID]string{}
	rows, err := tx.Query(ctx, `select id, currency, status from financial_accounts where id = any($1) and user_id = $2 for update`,
		[]uuid.UUID{in.FromAccountID, in.ToAccountID}, uid)
	if err != nil {
		return TransferDTO{}, err
	}
	for rows.Next() {
		var id uuid.UUID
		var cur, status string
		if err := rows.Scan(&id, &cur, &status); err != nil {
			rows.Close()
			return TransferDTO{}, err
		}
		if status != "active" {
			rows.Close()
			return TransferDTO{}, apperr.Rule("accounts_inactive", "Both accounts must be active.", nil)
		}
		accounts[id] = cur
	}
	rows.Close()
	fromCur, ok1 := accounts[in.FromAccountID]
	toCur, ok2 := accounts[in.ToAccountID]
	if !ok1 || !ok2 {
		return TransferDTO{}, apperr.FieldError("body.from_account_id", "Both accounts must be yours.")
	}
	amount, err := ParseAmount("body.amount", in.Amount, fromCur)
	if err != nil {
		return TransferDTO{}, err
	}
	// The pairing rules (two legs, currencies, rate, fee) are domain/transfer;
	// this layer parses the decimal strings and maps rule failures to field errors.
	spec := transfer.Spec{FromAccount: in.FromAccountID.String(), ToAccount: in.ToAccountID.String(),
		FromCurrency: fromCur, ToCurrency: toCur, AmountMinor: amount}
	if in.ToAmount != "" {
		v, err := ParseAmount("body.to_amount", in.ToAmount, toCur)
		if err != nil {
			if fromCur == toCur {
				return TransferDTO{}, transferError(transfer.ErrReceivedMismatch)
			}
			return TransferDTO{}, err
		}
		spec.ToAmountMinor = &v
	} else if in.FXRate != "" && fromCur != toCur {
		if spec.Rate, err = money.ParseRate(in.FXRate); err != nil {
			return TransferDTO{}, transferError(transfer.ErrInvalidRate)
		}
	}
	if in.Fee != "" {
		if spec.FeeMinor, err = ParseSignedAmount("body.fee", in.Fee, fromCur); err != nil {
			spec.FeeMinor = -1 // reported after the currency rules, as a negative fee
		}
	}
	pair, err := transfer.Build(spec)
	if err != nil {
		return TransferDTO{}, transferError(err)
	}
	toAmount, fee := pair.To.AmountMinor, spec.FeeMinor
	var rate, rateSrc *string
	changes := map[string]any{}
	if pair.Rate != nil {
		r, src := money.FormatRate(pair.Rate), "manual"
		rate, rateSrc = &r, &src
		if !pair.RateDerived {
			changes["rounding_delta_minor_units"] = pair.RoundingDelta
		}
	}
	date := todayIn(s.now(), u.Loc)
	if in.LocalDate != "" {
		if date, err = ParseDate("body.local_date", in.LocalDate, u.Loc); err != nil {
			return TransferDTO{}, err
		}
	}
	occurred := time.Date(date.Year(), date.Month(), date.Day(), 12, 0, 0, 0, u.Loc)
	if in.LocalDate == "" {
		occurred = s.now()
	}
	if source == "manual" {
		if err := rejectSensitiveText(in.Description, in.Notes); err != nil {
			return TransferDTO{}, err
		}
	}
	actor := "user"
	var recRule, occ *uuid.UUID
	if prov != nil {
		recRule, occ = prov.RecurringRule, prov.Occurrence
		if prov.ActorKind != "" {
			actor = prov.ActorKind
		}
	}
	desc := trimPtr(&in.Description, 500)
	notes := trimPtr(&in.Notes, 4000)
	transferID, fromTx, toTx := uuid.New(), uuid.New(), uuid.New()
	insertLeg := func(id, acct uuid.UUID, typ, dir string, amt int64, cur string, category *uuid.UUID, d, code *string) error {
		if _, err := tx.Exec(ctx, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency,
			occurred_at, local_date, timezone, posted_at, description, notes, transfer_id, category_id, source, recurring_rule_id, recurring_occurrence_id,
			description_code)
			values ($1,$2,$3,$4,$5,'posted',$6,$7,$8,$9,$10,now(),$11,$12,$13,$14,$15,$16,$17,$18)`,
			id, uid, acct, typ, dir, amt, cur, occurred, date, u.Timezone, d, notes, transferID, category, source, recRule, occ, code); err != nil {
			return err
		}
		if err := postLedger(ctx, tx, uid, id, acct, 1, dir, amt, cur, date); err != nil {
			return err
		}
		return txAudit(ctx, tx, uid, id, actor, "created", 1, map[string]any{"type": typ, "transfer_id": transferID, "source": source})
	}
	code := trimPtr(&in.DescriptionCode, 40)
	if err := insertLeg(fromTx, in.FromAccountID, ledger.TypeTransfer, ledger.Outflow, amount, fromCur, nil, desc, code); err != nil {
		return TransferDTO{}, err
	}
	if err := insertLeg(toTx, in.ToAccountID, ledger.TypeTransfer, ledger.Inflow, toAmount, toCur, nil, desc, code); err != nil {
		return TransferDTO{}, err
	}
	var feeTx *uuid.UUID
	if fee > 0 {
		var feeCat *uuid.UUID
		_ = tx.QueryRow(ctx, `select id from categories where user_id = $1 and system_key = 'taxes_fees' and status = 'active'`, uid).Scan(&feeCat)
		fid := uuid.New()
		var feeDesc *string
		feeCode := trimPtr(&in.FeeDescriptionCode, 40)
		if feeCode == nil {
			d := "Transfer fee"
			feeDesc = &d
		}
		if err := insertLeg(fid, in.FromAccountID, ledger.TypeExpense, ledger.Outflow, fee, fromCur, feeCat, feeDesc, feeCode); err != nil {
			return TransferDTO{}, err
		}
		feeTx = &fid
	}
	var fxAt *time.Time
	if rate != nil {
		n := s.now()
		fxAt = &n
	}
	if _, err := tx.Exec(ctx, `insert into transfers (id, user_id, from_account_id, to_account_id, from_transaction_id, to_transaction_id,
		fee_transaction_id, from_amount_minor, from_currency, to_amount_minor, to_currency, fx_rate, fx_rate_source, fx_rate_at, fee_minor)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::numeric,$13,$14,$15)`, transferID, uid, in.FromAccountID, in.ToAccountID, fromTx, toTx,
		feeTx, amount, fromCur, toAmount, toCur, rate, rateSrc, fxAt, fee); err != nil {
		return TransferDTO{}, err
	}
	if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "transfer", EntityID: &transferID, Action: "created", Changes: changes}); err != nil {
		return TransferDTO{}, err
	}
	if err := outbox.Emit(ctx, tx, outbox.Event{Type: "transfer.created", AggregateType: "transfer", AggregateID: transferID, UserID: &uid,
		Payload: map[string]any{"local_date": LocalDateString(date)}}); err != nil {
		return TransferDTO{}, err
	}
	t, err := scanTransfer(tx.QueryRow(ctx, transferSelect+` where tr.id = $1`, transferID))
	if err != nil {
		return TransferDTO{}, err
	}
	return *t, nil
}

// transferError maps a domain/transfer rule failure to the API's field errors.
func transferError(err error) error {
	var e *transfer.Error
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case errors.Is(err, transfer.ErrSameAccount):
		return apperr.FieldError("body.to_account_id", "Choose two different accounts.")
	case errors.Is(err, transfer.ErrRateRequired):
		return apperr.FieldError("body.to_amount", "Cross-currency transfers need the received amount or an exchange rate.")
	case errors.Is(err, transfer.ErrReceivedMismatch):
		return apperr.FieldError("body.to_amount", "Same-currency transfers move the same amount; record fees with the fee field.")
	case errors.Is(err, transfer.ErrInvalidRate):
		return apperr.FieldError("body.fx_rate", "Enter a positive exact rate such as 83.1234.")
	case errors.Is(err, transfer.ErrConvertedOutOfRange):
		return apperr.FieldError("body.fx_rate", "The converted amount is out of range.")
	case errors.Is(err, transfer.ErrConvertedZero):
		return apperr.FieldError("body.fx_rate", "The converted amount rounds to zero.")
	case errors.Is(err, transfer.ErrNegativeFee):
		return apperr.FieldError("body.fee", "Fee must be zero or positive.")
	}
	return apperr.FieldError("body."+e.Field, e.Message)
}

// GetTransfer returns a transfer.
func (s *Service) GetTransfer(ctx context.Context, id uuid.UUID) (*TransferDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *TransferDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = scanTransfer(tx.QueryRow(ctx, transferSelect+` where tr.id = $1 and tr.user_id = $2`, id, uid))
		if database.IsNoRows(err) {
			return apperr.NotFound("transfer")
		}
		return err
	})
	return out, database.MapError(err)
}

// setTransferVoided voids or restores every leg of a transfer together.
func (s *Service) setTransferVoided(ctx context.Context, tx pgx.Tx, uid, transferID uuid.UUID, void bool) error {
	var fromTx, toTx uuid.UUID
	var feeTx *uuid.UUID
	var current string
	if err := tx.QueryRow(ctx, `select from_transaction_id, to_transaction_id, fee_transaction_id, status from transfers where id = $1 and user_id = $2 for update`,
		transferID, uid).Scan(&fromTx, &toTx, &feeTx, &current); err != nil {
		if database.IsNoRows(err) {
			return apperr.NotFound("transfer")
		}
		return err
	}
	if current == "unconverted" { // its former legs are an expense and an income again
		return errUnconverted()
	}
	legs := []uuid.UUID{fromTx, toTx}
	if feeTx != nil {
		legs = append(legs, *feeTx)
	}
	for _, id := range legs {
		t, err := lockTx(ctx, tx, id, uid)
		if err != nil {
			return err
		}
		if void {
			err = voidRow(ctx, tx, uid, t)
		} else if t.Status == ledger.StatusVoided {
			err = restoreRow(ctx, tx, uid, t)
		}
		if err != nil {
			return err
		}
	}
	status := "posted"
	if void {
		status = "voided"
	}
	if _, err := tx.Exec(ctx, `update transfers set status = $2 where id = $1`, transferID, status); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "transfer", EntityID: &transferID, Action: map[bool]string{true: "voided", false: "restored"}[void]})
}

// VoidTransfer deletes a transfer: every leg (and the fee) is voided as a
// unit with reversing ledger entries. It is idempotent and restorable.
func (s *Service) VoidTransfer(ctx context.Context, id uuid.UUID) (*TransferDTO, error) {
	return s.setTransferState(ctx, id, true)
}

// RestoreTransfer restores a voided transfer as a unit.
func (s *Service) RestoreTransfer(ctx context.Context, id uuid.UUID) (*TransferDTO, error) {
	return s.setTransferState(ctx, id, false)
}

func (s *Service) setTransferState(ctx context.Context, id uuid.UUID, void bool) (*TransferDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *TransferDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `select status from transfers where id = $1 and user_id = $2`, id, uid).Scan(&status); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("transfer")
			}
			return err
		}
		if status == "unconverted" {
			return errUnconverted()
		}
		if (void && status != "voided") || (!void && status == "voided") {
			if err := s.setTransferVoided(ctx, tx, uid, id, void); err != nil {
				return err
			}
		}
		var err error
		out, err = scanTransfer(tx.QueryRow(ctx, transferSelect+` where tr.id = $1 and tr.user_id = $2`, id, uid))
		return err
	})
	return out, database.MapError(err)
}

// errUnconverted refuses voiding or restoring a transfer whose conversion
// was undone: it no longer has legs.
func errUnconverted() error {
	return apperr.Rule("transfer_unconverted", "This transfer's conversion was undone; its transactions are an expense and an income again.", nil)
}
