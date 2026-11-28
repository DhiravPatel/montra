package lendborrow

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

// Routes mounts Lend & Borrow endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Lend & Borrow"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	social := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Social.Name) }
	const notFound = " Records you may not see answer 404."

	httpx.Protected(api, describe(httpx.Op("lend-borrow-summary", http.MethodGet, "/lend-borrow/summary",
		"Owed to me and I owe per currency, the next promise date and what waits for you", tag),
		"Totals never add currencies together and are recorded by the people involved, not guaranteed (label)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[LendBorrowSummaryDTO], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("lend-borrow-ious-list", http.MethodGet, "/lend-borrow/ious", "Your money IOUs", tag),
		"Your own records and those shared with you (drafts stay private until sent). Remaining amounts are computed as of today: "+
			"principal + accrued simple interest − confirmed repayments − forgiven. Up to 500, open ones by promise date first."),
		func(ctx context.Context, in *ListFilter) (*httpx.Response[[]IOUDTO], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("lend-borrow-ious-create", http.MethodPost, "/lend-borrow/ious",
		"Record money lent or borrowed (idempotent)", tag),
		"With a friend (counterpart_user_id) the record is shared and waits for their confirmation (or stays a draft with send=false); "+
			"with a typed name, or keep_private, it is private and open at once. account_id records a lending transfer that changes the "+
			"account balance and is never income or spending. 422 DOMAIN_RULE_VIOLATION record_limit_reached (500 open IOUs). "+
			"A friend you may not share with answers 404."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body IOUInput
		}) (*httpx.ReplayOutput[IOUDetailDTO], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("lend-borrow-ious-get", http.MethodGet, "/lend-borrow/ious/{id}", "One IOU with its calculation and timeline", tag),
		"The full interest calculation (segments, exact and rounded interest, rounding difference), repayments with their interest-first "+
			"allocation, forgiven amounts, proposals, the timeline, your private note and what you may do now."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[IOUDetailDTO], error) {
			x, err := s.Get(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-update", http.MethodPatch, "/lend-borrow/ious/{id}",
		"Edit a private IOU, or a shared one before it is confirmed (versioned)", tag),
		"422 terms_need_acceptance for a confirmed shared IOU (propose the change instead); change_below_repaid when recorded "+
			"repayments would exceed it. 409 VERSION_CONFLICT on a stale version."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUPatch
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	versioned := []struct{ path, op, summary string }{
		{"send", "send", "Send a draft to your friend for confirmation"},
		{"keep-private", "keep-private", "Keep a draft private (your friend never sees it)"},
	}
	for _, v := range versioned {
		v := v
		httpx.Protected(api, write(httpx.Op("lend-borrow-ious-"+v.op, http.MethodPost, "/lend-borrow/ious/{id}/"+v.path, v.summary, tag)),
			func(ctx context.Context, in *struct {
				IDPath
				Body LendBorrowVersionInput
			}) (*httpx.Response[IOUDetailDTO], error) {
				if v.op == "send" {
					return wrap(ctx)(s.Send(ctx, in.ID, in.Body))
				}
				return wrap(ctx)(s.KeepPrivate(ctx, in.ID, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-confirm", http.MethodPost, "/lend-borrow/ious/{id}/confirm",
		"Confirm a loan recorded with you", tag),
		"Only the person it was sent to. A moved group balance records its converted_to_iou settlement now (409 group_balance_changed when "+
			"the group balance no longer covers it)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUConfirmInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.Confirm(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-decline", http.MethodPost, "/lend-borrow/ious/{id}/decline", "Decline a loan recorded with you", tag),
		"Only the person it was sent to. A lending transfer the creator recorded while it waited stays in their account until they void or "+
			"keep it (their detail warns declined_transfer_open)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUDeclineInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.Decline(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-declined-transfer", http.MethodPost, "/lend-borrow/ious/{id}/declined-transfer",
		"Void or keep the lending transfer of a loan the other person declined (the creator)", tag),
		"void: the money never moved; the transfer is voided and the balance goes back. keep: it moved; it stays a lending transfer (never income "+
			"or spending) and the warning stops. A declined loan never counts in Owed to me or I owe. 409 no_declined_transfer when there is "+
			"nothing to resolve, iou_not_declined when the loan is not declined."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUDeclinedTransferInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.ResolveDeclinedTransfer(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("lend-borrow-ious-link-candidates", http.MethodGet, "/lend-borrow/ious/{id}/link-candidates",
		"Your transactions that could stand for your side of the loan or a repayment", tag),
		"Posted expenses (money out) or incomes (money in) of exactly the amount (a repayment's original amount counts too), within 30 days of "+
			"its date, that are not part of a transfer, a group record, a refund, a subscription, goal or recurring payment; closest first, at "+
			"most 20. Linking one re-types it to a lending transfer."+notFound),
		func(ctx context.Context, in *LendBorrowLinkCandidatesInput) (*httpx.Response[[]finance.LendingCandidate], error) {
			l, err := s.LinkCandidates(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-proposals-create", http.MethodPost, "/lend-borrow/ious/{id}/proposals",
		"Propose (or suggest) a change to a shared IOU", tag),
		"The amount, dates, interest and shared terms of a shared IOU change only when the other person accepts. While it waits for "+
			"confirmation only the person it was sent to can suggest a change. 409 proposal_pending when one already waits.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUProposalInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.Propose(ctx, in.ID, in.Body))
		})
	for _, action := range []string{"accept", "reject", "withdraw"} {
		action := action
		summary := map[string]string{"accept": "Accept a proposed change (the other person)", "reject": "Reject a proposed change (the other person)",
			"withdraw": "Withdraw your proposed change"}[action]
		httpx.Protected(api, write(httpx.Op("lend-borrow-ious-proposals-"+action, http.MethodPost, "/lend-borrow/ious/{id}/proposals/{proposalId}/"+action,
			summary, tag)),
			func(ctx context.Context, in *struct {
				IDPath
				ProposalID uuid.UUID `path:"proposalId"`
				Body       LendBorrowVersionInput
			}) (*httpx.Response[IOUDetailDTO], error) {
				return wrap(ctx)(s.ProposalAction(ctx, in.ID, in.ProposalID, action, in.Body))
			})
	}
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("lend-borrow-repayments-create", http.MethodPost, "/lend-borrow/ious/{id}/repayments",
		"Record a repayment, partial or full (idempotent)", tag),
		"The lender's record is confirmed at once; the borrower's is reported until the lender confirms. Repayments go to interest first. "+
			"422 repayment_exceeds_remaining when it is more than what remains (with interest) on its date. A repayment in another currency "+
			"stores the amount actually paid and the disclosed rate."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body IOURepaymentInput
		}) (*httpx.ReplayOutput[IOUDetailDTO], error) {
			x, replayed, err := s.RecordRepayment(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	for _, action := range []string{"confirm", "reject"} {
		action := action
		httpx.Protected(api, write(httpx.Op("lend-borrow-repayments-"+action, http.MethodPost, "/lend-borrow/ious/{id}/repayments/{repaymentId}/"+action,
			map[string]string{"confirm": "Confirm a reported repayment (the lender)", "reject": "Reject a reported repayment (the lender)"}[action], tag)),
			func(ctx context.Context, in *struct {
				IDPath
				RepaymentID uuid.UUID `path:"repaymentId"`
				Body        IOURepaymentActionInput
			}) (*httpx.Response[IOUDetailDTO], error) {
				return wrap(ctx)(s.RepaymentAction(ctx, in.ID, in.RepaymentID, action, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-repayments-link-account", http.MethodPost, "/lend-borrow/ious/{id}/repayments/{repaymentId}/link-account",
		"Record a repayment in one of your accounts (a lending transfer)", tag),
		"account_id records a new lending transfer; transaction_id links one of your existing transactions instead (it becomes a lending "+
			"transfer). "+linkErrors)),
		func(ctx context.Context, in *struct {
			IDPath
			RepaymentID uuid.UUID `path:"repaymentId"`
			Body        LendBorrowLinkAccountInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.LinkRepayment(ctx, in.ID, in.RepaymentID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-link-account", http.MethodPost, "/lend-borrow/ious/{id}/link-account",
		"Record the money given in one of your accounts (a lending transfer)", tag),
		"Lender: money out; borrower: money in. Never income or spending. Allowed again after the earlier transaction was voided. "+
			"account_id records a new lending transfer; transaction_id links one of your existing transactions instead (for example an imported "+
			"bank transfer, see link-candidates): it is re-typed to a lending transfer, so the balance is unchanged and it leaves income and "+
			"spending. "+linkErrors)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LendBorrowLinkAccountInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.LinkAccount(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-forgive", http.MethodPost, "/lend-borrow/ious/{id}/forgive",
		"Forgive all or part of what remains (the lender)", tag),
		"The forgiven part is recorded as a gift given and shown in the history; forgiving everything that remains closes the IOU as forgiven.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUForgiveInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.Forgive(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, social(describe(httpx.Op("lend-borrow-ious-remind", http.MethodPost, "/lend-borrow/ious/{id}/reminders",
		"Send one polite reminder to the borrower", tag),
		"The lender of a shared open loan, at most once every 7 days per loan (422 reminder_too_soon with next_allowed_at). "+
			"422 reminders_muted when the borrower muted reminders for this loan; iou_read_only between people who blocked each other.")),
		func(ctx context.Context, in *IDPath) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.SendReminder(ctx, in.ID))
		})
	httpx.Protected(api, write(httpx.Op("lend-borrow-ious-mute", http.MethodPut, "/lend-borrow/ious/{id}/reminder-mute",
		"Mute or unmute reminders for this loan (the borrower)", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body IOUMuteInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.MuteReminders(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-ious-note", http.MethodPut, "/lend-borrow/ious/{id}/note",
		"Set your private note (empty removes it)", tag), "Notes are private to their author: never shown to the other person or in notifications.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body LendBorrowNoteInput
		}) (*httpx.Response[IOUDetailDTO], error) {
			return wrap(ctx)(s.SetNote(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("lend-borrow-group-conversions-create", http.MethodPost, "/lend-borrow/group-conversions",
		"Move a pair's group balance to Lend & Borrow (idempotent)", tag),
		"Either member of the pair asks; nothing changes in the group until the other person confirms the IOU. Then a confirmed "+
			"settlement marked converted_to_iou is recorded for the same amount (it counts in group balances) and the shared IOU opens. "+
			"422 no_balance_to_move, amount_exceeds_group_balance; 409 conversion_pending."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body LendBorrowGroupConversionInput
		}) (*httpx.ReplayOutput[IOUDetailDTO], error) {
			x, replayed, err := s.ConvertGroupBalance(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("lend-borrow-person", http.MethodGet, "/lend-borrow/person", "Everything with one person", tag),
		"Money and things with one person (user_id for a Montra member, name for someone you typed), with open amounts per currency. "+
			"404 when you have nothing with them."),
		func(ctx context.Context, in *LendBorrowPersonInput) (*httpx.Response[LendBorrowPersonDTO], error) {
			x, err := s.Person(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})

	// Item loans.
	httpx.Protected(api, httpx.Op("lend-borrow-items-list", http.MethodGet, "/lend-borrow/items", "Things you lent or borrowed", tag),
		func(ctx context.Context, in *ItemListFilter) (*httpx.Response[[]ItemLoanDTO], error) {
			l, err := s.ListItems(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("lend-borrow-items-create", http.MethodPost, "/lend-borrow/items",
		"Record a thing lent or borrowed (idempotent)", tag),
		"With a friend it is shared and they confirm they have it. The photo is an upload with purpose item_loan_photo (location data "+
			"refused). 422 record_limit_reached (500 open item loans)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body ItemLoanInput
		}) (*httpx.ReplayOutput[ItemLoanDTO], error) {
			x, replayed, err := s.CreateItem(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("lend-borrow-items-get", http.MethodGet, "/lend-borrow/items/{id}", "One item loan with its timeline", tag), notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.GetItem(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-items-update", http.MethodPatch, "/lend-borrow/items/{id}", "Edit an item loan (versioned)", tag),
		"A private record (its owner), or a shared one the other person has not confirmed yet (the person who recorded it). 422 "+
			"terms_need_acceptance once the other person confirmed it: propose the change instead."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanPatch
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.UpdateItem(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-items-acknowledge", http.MethodPost, "/lend-borrow/items/{id}/acknowledge",
		"Confirm a shared item loan recorded with you (or say it is wrong)", tag),
		"The other person answers, never the one who recorded it: the borrower confirms they have it; when the borrower recorded it, the "+
			"lender confirms they lent it."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanAcknowledgeInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.AcknowledgeItem(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(httpx.Op("lend-borrow-items-return", http.MethodPost, "/lend-borrow/items/{id}/return",
		"Mark the item returned (the lender confirms)", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanReturnInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.ReturnItem(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(httpx.Op("lend-borrow-items-close", http.MethodPost, "/lend-borrow/items/{id}/close",
		"Record the item lost or damaged, optionally asking for compensation", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanCloseInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.CloseItem(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(httpx.Op("lend-borrow-items-give-away", http.MethodPost, "/lend-borrow/items/{id}/give-away",
		"Let them keep it (given away)", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanGiveAwayInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.GiveAwayItem(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("lend-borrow-items-proposals-create", http.MethodPost, "/lend-borrow/items/{id}/proposals",
		"Propose a change to a confirmed shared item loan", tag),
		"Its name, photo, condition note and due-back date change only when the other person accepts. 422 edit_pending_directly before it is "+
			"confirmed, item_loan_not_shared for a private record; 409 proposal_pending when one already waits."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ItemLoanProposalInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.ProposeItemChange(ctx, in.ID, in.Body))
		})
	for _, action := range []string{"accept", "reject", "withdraw"} {
		action := action
		summary := map[string]string{"accept": "Accept a proposed item loan change (the other person)",
			"reject": "Reject a proposed item loan change (the other person)", "withdraw": "Withdraw your proposed item loan change"}[action]
		httpx.Protected(api, write(httpx.Op("lend-borrow-items-proposals-"+action, http.MethodPost,
			"/lend-borrow/items/{id}/proposals/{proposalId}/"+action, summary, tag)),
			func(ctx context.Context, in *struct {
				IDPath
				ProposalID uuid.UUID `path:"proposalId"`
				Body       LendBorrowVersionInput
			}) (*httpx.Response[ItemLoanDTO], error) {
				return wrapItem(ctx)(s.ItemProposalAction(ctx, in.ID, in.ProposalID, action, in.Body))
			})
	}
	httpx.Protected(api, write(httpx.Op("lend-borrow-items-note", http.MethodPut, "/lend-borrow/items/{id}/note", "Set your private note on an item loan", tag)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LendBorrowNoteInput
		}) (*httpx.Response[ItemLoanDTO], error) {
			return wrapItem(ctx)(s.SetItemNote(ctx, in.ID, in.Body))
		})
}

// linkErrors lists the refusals of linking an existing transaction.
const linkErrors = "422 lending_link_ineligible (params.reason as for transfer conversions), lending_link_amount_mismatch; " +
	"409 transaction_already_linked when it already stands for a loan or repayment, account_already_linked when one is linked already."

func wrap(ctx context.Context) func(*IOUDetailDTO, error) (*httpx.Response[IOUDetailDTO], error) {
	return func(x *IOUDetailDTO, err error) (*httpx.Response[IOUDetailDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

func wrapItem(ctx context.Context) func(*ItemLoanDTO, error) (*httpx.Response[ItemLoanDTO], error) {
	return func(x *ItemLoanDTO, err error) (*httpx.Response[ItemLoanDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}
