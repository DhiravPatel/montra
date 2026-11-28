package quickadd

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
)

// QuickAddUseInput is what the person enters when a template is used.
type QuickAddUseInput struct {
	Amount   string `json:"amount,omitempty" doc:"Required when the template has no amount (needs_input has amount); refused when it has one. Decimal in the (source) account's currency"`
	ToAmount string `json:"to_amount,omitempty" doc:"Transfers between accounts in different currencies: the amount received, in the destination account's currency (needs_input has to_amount)"`
}

// QuickAddUseResult is the transaction a template recorded.
type QuickAddUseResult struct {
	Template           QuickAddTemplate        `json:"template" doc:"The template after the use (usage_count, last_used_at)"`
	Transaction        *finance.TransactionDTO `json:"transaction,omitempty" doc:"Expense and income: the transaction, exactly as POST /transactions returns it. Undo with DELETE /transactions/{id}"`
	PossibleDuplicates []finance.DuplicateHint `json:"possible_duplicates" doc:"As POST /transactions returns them"`
	Transfer           *finance.TransferDTO    `json:"transfer,omitempty" doc:"Transfers: the transfer, exactly as POST /transactions/transfers returns it. Undo with DELETE /transactions/transfers/{id}"`
}

type useRequest struct {
	TemplateID uuid.UUID `json:"template_id"`
	QuickAddUseInput
}

// Use records the template's transaction dated today (idempotent: the same
// Idempotency-Key answers the first result, so a double tap records once).
// The transaction is made by the function behind POST /transactions (or
// POST /transactions/transfers), so it is an ordinary transaction.
func (s *Service) Use(ctx context.Context, key string, id uuid.UUID, in QuickAddUseInput) (*QuickAddUseResult, bool, error) {
	return idem(ctx, s, key, "quick_add.use", useRequest{TemplateID: id, QuickAddUseInput: in}, func(tx pgx.Tx, uid uuid.UUID) (QuickAddUseResult, error) {
		t, err := getTemplate(ctx, tx, uid, id, true)
		if err != nil {
			return QuickAddUseResult{}, err
		}
		if t.dto.State != StateReady {
			codes, fields := make([]string, 0, len(t.dto.Problems)), make([]string, 0, len(t.dto.Problems))
			for _, p := range t.dto.Problems {
				codes, fields = append(codes, p.Code), append(fields, p.Field)
			}
			return QuickAddUseResult{}, apperr.Rule("template_needs_fixing",
				"This template points at something that is archived or deleted. Edit it, or open the full form.",
				map[string]string{"problems": strings.Join(codes, ","), "fields": strings.Join(fields, ",")})
		}
		amount := strings.TrimSpace(in.Amount)
		switch {
		case t.amountMinor != nil && amount != "":
			return QuickAddUseResult{}, apperr.FieldError("body.amount", "This template has its own amount.")
		case t.amountMinor != nil:
			amount = money.Format(*t.amountMinor, t.dto.Currency)
		case amount == "":
			return QuickAddUseResult{}, amountRequired(InputAmount)
		}
		toAmount := strings.TrimSpace(in.ToAmount)
		if t.crossCurrency() && toAmount == "" {
			return QuickAddUseResult{}, amountRequired(InputToAmount)
		}
		if !t.crossCurrency() && toAmount != "" {
			return QuickAddUseResult{}, apperr.FieldError("body.to_amount", "Only a transfer between accounts in different currencies has an amount received.")
		}

		out := QuickAddUseResult{PossibleDuplicates: []finance.DuplicateHint{}}
		changes := map[string]any{}
		if t.dto.Type == TypeTransfer {
			if s.CreateTransfer == nil {
				return QuickAddUseResult{}, notConfigured()
			}
			tr, err := s.CreateTransfer(ctx, tx, uid, finance.TransferInput{FromAccountID: t.dto.Account.ID, ToAccountID: t.dto.ToAccount.ID,
				Amount: amount, ToAmount: toAmount, Description: deref(t.dto.Description), Notes: deref(t.dto.Notes)})
			if err != nil {
				return QuickAddUseResult{}, err
			}
			out.Transfer = &tr
			changes["transfer_id"] = tr.ID
		} else {
			if s.CreateTransaction == nil {
				return QuickAddUseResult{}, notConfigured()
			}
			// The usable references as the template shows them (a merged
			// category or merchant is already resolved to its target).
			txIn := finance.TransactionInput{Type: t.dto.Type, AccountID: t.dto.Account.ID, Amount: amount,
				Description: deref(t.dto.Description), Notes: deref(t.dto.Notes)}
			if t.dto.Category != nil {
				txIn.CategoryID = &t.dto.Category.ID
			}
			if t.dto.Merchant != nil {
				txIn.MerchantID = &t.dto.Merchant.ID
			}
			if t.dto.PaymentMethod != nil {
				txIn.PaymentMethodID = &t.dto.PaymentMethod.ID
			}
			for _, tag := range t.dto.Tags {
				txIn.TagIDs = append(txIn.TagIDs, tag.ID)
			}
			res, err := s.CreateTransaction(ctx, tx, uid, txIn)
			if err != nil {
				return QuickAddUseResult{}, err
			}
			out.Transaction = &res.Transaction
			if res.PossibleDuplicates != nil {
				out.PossibleDuplicates = res.PossibleDuplicates
			}
			changes["transaction_id"] = res.Transaction.ID
		}
		if _, err := tx.Exec(ctx, `update quick_add_templates set usage_count = usage_count + 1, last_used_at = $3 where id = $1 and user_id = $2`,
			id, uid, s.now()); err != nil {
			return QuickAddUseResult{}, err
		}
		if err := record(ctx, tx, uid, id, "used", changes); err != nil {
			return QuickAddUseResult{}, err
		}
		after, err := getTemplate(ctx, tx, uid, id, false)
		if err != nil {
			return QuickAddUseResult{}, err
		}
		out.Template = after.dto
		return out, nil
	})
}

func amountRequired(field string) error {
	return apperr.Rule("template_amount_required", "Enter the amount to use this template.", map[string]string{"field": field})
}
