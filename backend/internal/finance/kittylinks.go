package finance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// KittyLink describes a person's own kitty transfer (Kitty, ADR-055): a
// contribution paid into a kitty or received by its holder, or a close
// refund or top-up. It moves the account balance and is never income or
// spending (ledger.TypeKittyTransfer).
type KittyLink struct {
	AccountID   uuid.UUID
	Direction   string // outflow | inflow
	AmountMinor int64
	Currency    string // must be the account currency
	LocalDate   time.Time
	Description string
}

// CreateKittyLinkedInTx records the caller's kitty transfer in one of
// their own active accounts and returns its ID. The account must be in
// k.Currency (money is never converted silently).
func (s *Service) CreateKittyLinkedInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, k KittyLink, field string) (uuid.UUID, error) {
	if k.Direction != ledger.Inflow && k.Direction != ledger.Outflow || k.AmountMinor <= 0 {
		return uuid.Nil, apperr.Internal(nil)
	}
	var acctCur, status string
	if err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, k.AccountID, uid).Scan(&acctCur, &status); err != nil {
		if database.IsNoRows(err) {
			return uuid.Nil, apperr.FieldError(field, "Choose one of your accounts.")
		}
		return uuid.Nil, err
	}
	if status != "active" {
		return uuid.Nil, apperr.Rule("account_inactive", "The account is not active.", nil)
	}
	if acctCur != k.Currency {
		return uuid.Nil, apperr.FieldError(field, "Choose an account in "+k.Currency+".")
	}
	u, err := LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	desc := trimPtr(&k.Description, 500)
	occurred := time.Date(k.LocalDate.Year(), k.LocalDate.Month(), k.LocalDate.Day(), 12, 0, 0, 0, u.Loc)
	if _, err := tx.Exec(ctx, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency,
		occurred_at, local_date, timezone, posted_at, description, source)
		values ($1,$2,$3,$4,$5,'posted',$6,$7,$8,$9,$10,now(),$11,'manual')`,
		id, uid, k.AccountID, ledger.TypeKittyTransfer, k.Direction, k.AmountMinor, acctCur, occurred, k.LocalDate, u.Timezone, desc); err != nil {
		return uuid.Nil, err
	}
	if err := postLedger(ctx, tx, uid, id, k.AccountID, 1, k.Direction, k.AmountMinor, acctCur, k.LocalDate); err != nil {
		return uuid.Nil, err
	}
	if err := txAudit(ctx, tx, uid, id, "user", "created", 1, map[string]any{"type": ledger.TypeKittyTransfer}); err != nil {
		return uuid.Nil, err
	}
	return id, outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.created", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"local_date": LocalDateString(k.LocalDate)}})
}

// AccountCurrencyInTx returns one of the caller's own active accounts'
// currency, or a field error naming field.
func AccountCurrencyInTx(ctx context.Context, tx pgx.Tx, uid, accountID uuid.UUID, field string) (string, error) {
	var cur, status string
	if err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, accountID, uid).Scan(&cur, &status); err != nil {
		if database.IsNoRows(err) {
			return "", apperr.FieldError(field, "Choose one of your accounts.")
		}
		return "", err
	}
	if status != "active" {
		return "", apperr.Rule("account_inactive", "The account is not active.", nil)
	}
	return cur, nil
}
