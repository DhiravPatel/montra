package cashdrawer

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

// IDPath is the {id} path parameter.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// Routes mounts the Cash Drawer endpoints. Every operation is owner-only:
// another person's account, count or envelope answers 404.
func (s *Service) Routes(api huma.API) {
	const tag = "Cash Drawer"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }

	httpx.Protected(api, describe(httpx.Op("cash-drawer-list", http.MethodGet, "/cash-drawer", "Your cash accounts as drawers", tag),
		"Active cash accounts with balance, last count, reminder and envelopes (the cash_drawer dashboard widget)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]CashDrawerDTO], error) {
			l, err := s.Drawers(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("cash-drawer-get", http.MethodGet, "/cash-drawer/accounts/{id}", "A cash account's drawer", tag),
		"Other account types answer 422 not_cash_account."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[CashDrawerDTO], error) {
			d, err := s.Drawer(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(httpx.Op("cash-drawer-settings-update", http.MethodPatch, "/cash-drawer/accounts/{id}/settings",
		"Set the count reminder (off, weekly, every two weeks, monthly)", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CashDrawerSettingsPatch
		}) (*httpx.Response[CashDrawerDTO], error) {
			d, err := s.UpdateSettings(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})

	// ------------------------------------------------------- denominations
	httpx.Protected(api, describe(httpx.Op("cash-denominations-get", http.MethodGet, "/cash-denominations", "Denominations of the cash counter", tag),
		"The currency's default notes and coins (INR: notes 500, 200, 100, 50, 20, 10; coins 20, 10, 5, 2, 1) with your own additions "+
			"and hidden ones. Currencies without a default set have only what you added."),
		func(ctx context.Context, in *struct {
			Currency string `query:"currency" required:"true" pattern:"^[A-Z]{3}$"`
		}) (*httpx.Response[CashDenominationSetDTO], error) {
			d, err := s.Denominations(ctx, in.Currency)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(httpx.Op("cash-denominations-update", http.MethodPut, "/cash-denominations/{currency}",
		"Save your denominations for a currency (added and hidden ones)", tag)),
		func(ctx context.Context, in *struct {
			Currency string `path:"currency" pattern:"^[A-Z]{3}$"`
			Body     CashDenominationsInput
		}) (*httpx.Response[CashDenominationSetDTO], error) {
			d, err := s.SaveDenominations(ctx, in.Currency, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})

	// -------------------------------------------------------------- counts
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cash-counts-create", http.MethodPost, "/cash-drawer/accounts/{id}/counts",
		"Count the cash (or one envelope) by notes and coins", tag),
		"The total is the exact sum of value × quantity and is compared with the tracked balance as of today (or the envelope's "+
			"balance): matched, or open with the difference until resolved. Cash accounts only (422 not_cash_account)."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashCountInput
		}) (*httpx.ReplayOutput[CashCountDTO], error) {
			c, rep, err := s.CreateCount(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *c, rep), nil
		})
	httpx.Protected(api, describe(httpx.Op("cash-counts-list", http.MethodGet, "/cash-drawer/accounts/{id}/counts", "Count history of a cash account", tag),
		"Newest first, a page at a time (meta.next_cursor / has_more). balance_changed_since flags counts whose balance was changed by back-dated entries."),
		func(ctx context.Context, in *struct {
			IDPath
			Cursor string `query:"cursor" maxLength:"512"`
			Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"20"`
		}) (*httpx.Response[[]CashCountDTO], error) {
			l, next, err := s.ListCounts(ctx, in.ID, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Op("cash-counts-get", http.MethodGet, "/cash-drawer/counts/{id}", "A cash count", tag),
		func(ctx context.Context, in *IDPath) (*httpx.Response[CashCountDTO], error) {
			c, err := s.GetCount(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *c), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("cash-counts-resolve", http.MethodPost, "/cash-drawer/counts/{id}/resolve",
		"Resolve a count's difference", tag),
		"Records forgotten expenses, incomes and ATM withdrawals (dated the count's day by default; an ATM withdrawal is a transfer from "+
			"the bank account into the cash, never income, with its optional fee as the only spending), then records what is still "+
			"unexplained as a balance adjustment with reason cash_count_unexplained (remainder unexplained: the balance then equals the count) "+
			"or leaves it open (remainder leave). Version checked (409 VERSION_CONFLICT); only open counts (422 count_not_open).")),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashResolveInput
		}) (*httpx.ReplayOutput[CashCountDTO], error) {
			c, rep, err := s.ResolveCount(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *c, rep), nil
		})

	// ----------------------------------------------------------- envelopes
	httpx.Protected(api, describe(httpx.Op("cash-envelopes-board", http.MethodGet, "/cash-drawer/accounts/{id}/envelopes", "Envelope board", tag),
		"Envelopes with their balances and Unassigned; they always add up exactly to the account balance."),
		func(ctx context.Context, in *struct {
			IDPath
			IncludeArchived bool `query:"include_archived"`
		}) (*httpx.Response[CashEnvelopeBoardDTO], error) {
			b, err := s.Envelopes(ctx, in.ID, in.IncludeArchived)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *b), nil
		})
	httpx.Protected(api, httpx.Created(write(httpx.Op("cash-envelopes-create", http.MethodPost, "/cash-drawer/accounts/{id}/envelopes",
		"Add an envelope (name, colour, optional monthly target and category)", tag))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashEnvelopeInput
		}) (*httpx.ReplayOutput[CashEnvelopeDTO], error) {
			e, rep, err := s.CreateEnvelope(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *e, rep), nil
		})
	httpx.Protected(api, write(httpx.Op("cash-envelopes-update", http.MethodPatch, "/cash-drawer/envelopes/{id}", "Change an envelope", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CashEnvelopePatch
		}) (*httpx.Response[CashEnvelopeDTO], error) {
			e, err := s.UpdateEnvelope(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *e), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("cash-envelopes-archive", http.MethodPost, "/cash-drawer/envelopes/{id}/archive",
		"Archive an envelope (what it holds returns to Unassigned)", tag), "Returns the board.")),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1" doc:"The envelope's current version; a concurrent change answers 409 VERSION_CONFLICT"`
		}) (*httpx.Response[CashEnvelopeBoardDTO], error) {
			b, err := s.ArchiveEnvelope(ctx, in.ID, in.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *b), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("cash-envelopes-split", http.MethodPost, "/cash-drawer/accounts/{id}/envelopes/split",
		"Fill envelopes: set every envelope's amount and Unassigned", tag),
		"The amounts must add up exactly to the balance (422 envelope_sum_mismatch) and the balance must be the one the split was made "+
			"from (409 envelope_balance_changed). Moves between envelopes are not transactions.")),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashSplitInput
		}) (*httpx.ReplayOutput[CashEnvelopeBoardDTO], error) {
			b, rep, err := s.Split(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *b, rep), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cash-envelope-moves-create", http.MethodPost, "/cash-drawer/accounts/{id}/envelope-moves",
		"Move money between envelopes", tag), "Never more than the source holds (422 envelope_insufficient). Returns the board."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashMoveInput
		}) (*httpx.ReplayOutput[CashEnvelopeBoardDTO], error) {
			b, rep, err := s.Move(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *b, rep), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cash-drawer-expenses-create", http.MethodPost, "/cash-drawer/accounts/{id}/expenses",
		"Record a cash expense paid from an envelope", tag),
		"envelope.mode default pays from the envelope linked to the category, else Unassigned. When the envelope would go below zero "+
			"the request answers 422 envelope_would_go_negative (params available, shortfall) unless cover takes the shortfall from "+
			"another envelope first or allow_negative is set."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashExpenseInput
		}) (*httpx.ReplayOutput[CashEnvelopeSpendDTO], error) {
			r, rep, err := s.CreateExpense(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *r, rep), nil
		})
	httpx.Protected(api, write(httpx.Op("cash-drawer-transaction-envelope", http.MethodPut, "/cash-drawer/transactions/{id}/envelope",
		"Pay a cash transaction from another envelope", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CashEnvelopeAssignInput
		}) (*httpx.Response[CashEnvelopeSpendDTO], error) {
			r, err := s.AssignEnvelope(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *r), nil
		})
	httpx.Protected(api, httpx.Op("cash-drawer-envelope-transactions", http.MethodGet, "/cash-drawer/accounts/{id}/envelope-transactions",
		"Latest cash transactions and their envelopes", tag),
		func(ctx context.Context, in *struct {
			IDPath
			Limit int `query:"limit" minimum:"1" maximum:"100" default:"30"`
		}) (*httpx.Response[[]CashEnvelopeTransactionDTO], error) {
			l, err := s.EnvelopeTransactions(ctx, in.ID, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})

	// ---------------------------------------------------------- shortcuts
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cash-drawer-withdraw", http.MethodPost, "/cash-drawer/accounts/{id}/atm-withdrawals",
		"Withdrew from an ATM: transfer from a bank account into this cash account", tag),
		"Not spending; the optional ATM fee is recorded as an expense on the bank account (the only spending). Same currency only "+
			"(422 atm_currency_mismatch). Montra never moves money: this records what you did."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashWithdrawalInput
		}) (*httpx.ReplayOutput[finance.TransferDTO], error) {
			t, rep, err := s.Withdraw(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *t, rep), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cash-drawer-deposit", http.MethodPost, "/cash-drawer/accounts/{id}/deposits",
		"Deposited cash: transfer from this cash account into a bank account", tag), "Not spending. Same currency only."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CashDepositInput
		}) (*httpx.ReplayOutput[finance.TransferDTO], error) {
			t, rep, err := s.Deposit(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *t, rep), nil
		})

	// ---------------------------------------------------------------- leak
	httpx.Protected(api, describe(httpx.Op("cash-drawer-leak", http.MethodGet, "/cash-drawer/leak", "Cash leak: unexplained cash per month", tag),
		"Per cash account and calendar month: the unexplained cash recorded from counts and the share of cash spending it represents. "+
			"Unexplained cash is never part of spending or of a category."),
		func(ctx context.Context, in *struct {
			Months    int    `query:"months" minimum:"1" maximum:"24" default:"6"`
			AccountID string `query:"account_id" format:"uuid"`
		}) (*httpx.Response[CashLeakReport], error) {
			var id *uuid.UUID
			if in.AccountID != "" {
				u, err := uuid.Parse(in.AccountID)
				if err != nil {
					return nil, huma.Error422UnprocessableEntity("account_id must be a UUID")
				}
				id = &u
			}
			r, err := s.Leak(ctx, in.Months, id)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *r), nil
		})
}
