package cashdrawer

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// CashWithdrawalInput records cash taken out of a bank account at an ATM.
type CashWithdrawalInput struct {
	BankAccountID uuid.UUID `json:"bank_account_id" doc:"The account the cash came from (not a cash account), same currency"`
	Amount        string    `json:"amount" doc:"Cash received (positive decimal)"`
	Fee           string    `json:"fee,omitempty" doc:"Optional ATM fee charged to the bank account: the only part that counts as spending"`
	LocalDate     string    `json:"local_date,omitempty" doc:"YYYY-MM-DD; defaults to today"`
	Note          string    `json:"note,omitempty" maxLength:"500"`
}

// CashDepositInput records cash paid into a bank account.
type CashDepositInput struct {
	BankAccountID uuid.UUID `json:"bank_account_id" doc:"The account the cash went into (not a cash account), same currency"`
	Amount        string    `json:"amount" doc:"Cash deposited (positive decimal)"`
	LocalDate     string    `json:"local_date,omitempty" doc:"YYYY-MM-DD; defaults to today"`
	Note          string    `json:"note,omitempty" maxLength:"500"`
}

// counterpart checks the bank side of an ATM shortcut.
func counterpart(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cash *cashAccount, id uuid.UUID) error {
	if id == cash.ID {
		return apperr.FieldError("body.bank_account_id", "Choose a bank account, not this cash account.")
	}
	var typ, cur, status string
	err := tx.QueryRow(ctx, `select account_type, currency, status from financial_accounts where id = $1 and user_id = $2`, id, uid).Scan(&typ, &cur, &status)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.bank_account_id", "Choose one of your accounts.")
	}
	if err != nil {
		return err
	}
	if typ == "cash" {
		return apperr.FieldError("body.bank_account_id", "Choose a bank or card account, not a cash account.")
	}
	if status != "active" {
		return apperr.Rule("account_inactive", "This account is archived or closed. Restore it to add transactions.", nil)
	}
	if cur != cash.Currency {
		return apperr.Rule("atm_currency_mismatch", "The bank account and the cash account must use the same currency.",
			map[string]string{"cash_currency": cash.Currency, "bank_currency": cur})
	}
	return nil
}

// Withdraw records an ATM withdrawal: a transfer from the bank account to
// the cash account, plus the optional fee as an expense on the bank
// account. Neither leg counts as spending; the fee does.
func (s *Service) Withdraw(ctx context.Context, accountID uuid.UUID, key string, in CashWithdrawalInput) (*finance.TransferDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out finance.TransferDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_drawer.withdraw:"+accountID.String(), in, func() (finance.TransferDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return finance.TransferDTO{}, err
			}
			return s.withdrawInTx(ctx, tx, uid, a, in)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// withdrawInTx records an ATM withdrawal into the (locked) cash account a:
// the bank side is checked, then the transfer and its optional fee are
// recorded. The ATM shortcut and a count's forgotten ATM withdrawal both
// use it.
func (s *Service) withdrawInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, a *cashAccount, in CashWithdrawalInput) (finance.TransferDTO, error) {
	if err := counterpart(ctx, tx, uid, a, in.BankAccountID); err != nil {
		return finance.TransferDTO{}, err
	}
	return s.Finance.CreateTransferInTx(ctx, tx, uid, finance.TransferInput{FromAccountID: in.BankAccountID, ToAccountID: a.ID,
		Amount: in.Amount, Fee: in.Fee, LocalDate: in.LocalDate, Description: in.Note,
		DescriptionCode: finance.DescATMWithdrawal, FeeDescriptionCode: finance.DescATMFee}, "manual", nil)
}

// Deposit records cash paid into a bank account: a transfer from the cash
// account to the bank account (not spending).
func (s *Service) Deposit(ctx context.Context, accountID uuid.UUID, key string, in CashDepositInput) (*finance.TransferDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out finance.TransferDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_drawer.deposit:"+accountID.String(), in, func() (finance.TransferDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return finance.TransferDTO{}, err
			}
			if err := counterpart(ctx, tx, uid, a, in.BankAccountID); err != nil {
				return finance.TransferDTO{}, err
			}
			return s.Finance.CreateTransferInTx(ctx, tx, uid, finance.TransferInput{FromAccountID: a.ID, ToAccountID: in.BankAccountID,
				Amount: in.Amount, LocalDate: in.LocalDate, Description: in.Note, DescriptionCode: finance.DescCashDeposit}, "manual", nil)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}
