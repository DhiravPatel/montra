package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/quickadd"
)

// wireQuickAdd builds Quick Add (§3.51, ADR-071) and gives it the
// transaction-creation functions of the finance service, so a one-tap use
// is recorded by exactly the code behind POST /transactions and
// POST /transactions/transfers: the same validation, category rules, Cash
// Drawer envelope, Automation Rules (through finance's own hook), ledger
// entries, history, outbox events (budgets, analytics) and duplicate hints.
// Quick Add holds no copy of that logic. The hooks are read at call time
// and an unset one answers 503, so the wiring order never matters.
func wireQuickAdd(s *Services, d Deps) {
	fin := s.Finance
	s.QuickAdd = &quickadd.Service{
		DB: d.DB,
		CreateTransaction: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in finance.TransactionInput) (finance.CreateResult, error) {
			return fin.CreateManualInTx(ctx, tx, uid, in)
		},
		CreateTransfer: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in finance.TransferInput) (finance.TransferDTO, error) {
			return fin.CreateTransferInTx(ctx, tx, uid, in, "manual", nil)
		},
		ResolveMerchant: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name string) (*uuid.UUID, error) {
			return fin.ResolveMerchantName(ctx, tx, uid, name)
		},
	}
}
