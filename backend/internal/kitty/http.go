package kitty

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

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

func wrap(ctx context.Context) func(*KittyDetailDTO, error) (*httpx.Response[KittyDetailDTO], error) {
	return func(x *KittyDetailDTO, err error) (*httpx.Response[KittyDetailDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

func replay(ctx context.Context) func(*KittyDetailDTO, bool, error) (*httpx.ReplayOutput[KittyDetailDTO], error) {
	return func(x *KittyDetailDTO, replayed bool, err error) (*httpx.ReplayOutput[KittyDetailDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *x, replayed), nil
	}
}

// Routes mounts the kitty endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Kitty"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const nf = " Kitties you may not see (not a member of the group; someone else's draft) answer 404."
	const v = " 409 VERSION_CONFLICT on a stale version."

	httpx.Protected(api, describe(httpx.Op("kitties-mine", http.MethodGet, "/kitties", "Your open kitties across groups", tag),
		"Kitties you hold or are in (draft to closing), with cash on hand and your position: the dashboard kitty widget."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]KittyDTO], error) {
			l, err := s.ListMine(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("kitties-held", http.MethodGet, "/kitties/held", "Money you hold for others", tag),
		"\"Held for others\" per account you chose (and one line for kitties without an account): a label for your Accounts. Kitty money is "+
			"never your income or spending."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]KittyHeldDTO], error) {
			l, err := s.Held(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("group-kitties-list", http.MethodGet, "/groups/{id}/kitties", "A group's kitties", tag),
		"Cards for every kitty of the group you may see (drafts only for their creator and holder). Non-members get 404."),
		func(ctx context.Context, in *struct {
			IDPath
			ListFilter
		}) (*httpx.Response[[]KittyDTO], error) {
			l, err := s.ListForGroup(ctx, in.ID, in.ListFilter)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("group-kitties-create", http.MethodPost, "/groups/{id}/kitties",
		"Start a kitty in a group (idempotent)", tag),
		"Admins, or any member when the group allows member invites. Starts as a draft; with start=true it starts collecting (when the holder "+
			"is someone else, as soon as they accept). 422 record_limit_reached (20 open kitties per group)."))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body KittyInput
		}) (*httpx.ReplayOutput[KittyDetailDTO], error) {
			return replay(ctx)(s.Create(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("kitties-get", http.MethodGet, "/kitties/{id}", "One kitty", tag),
		"Cash on hand with its breakdown, positions, contributions, kitty expenses, top-ups, counts, discrepancies, handovers, holders, history, "+
			"the close plan and settlements, and what you may do now. Who has not paid is shown to the holder and group admins only."+nf),
		func(ctx context.Context, in *IDPath) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("kitties-update", http.MethodPatch, "/kitties/{id}", "Edit a kitty (versioned)", tag),
		"Creator, holder or group admins, until closing starts. The holder and pledges change only while it is a draft."+v+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyPatch
		}) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	type versioned struct {
		path, op, summary, desc string
		fn                      func(context.Context, uuid.UUID, KittyVersionInput) (*KittyDetailDTO, error)
	}
	for _, x := range []versioned{
		{"start", "start", "Start collecting", "Creator, holder or admins. Waits for the holder's acceptance when needed.", s.Start},
		{"accept-holding", "accept-holding", "Accept holding the money (the holder)", "Nobody becomes a holder without accepting.", s.AcceptHolding},
		{"decline-holding", "decline-holding", "Decline holding the money (the holder)", "The kitty stays a draft until another holder is chosen.", s.DeclineHolding},
		{"start-spending", "start-spending", "Start spending (collecting → active)", "Holder or admins. The first kitty expense does this too.", s.StartSpending},
		{"cancel", "cancel", "Cancel a kitty", "Only while nothing was confirmed and nothing spent (422 kitty_in_use).", s.Cancel},
		{"approve-treat", "approve-treat", "Approve a donate/treat close", "Every member approves before the treat is recorded.", s.ApproveTreat},
		{"decline-treat", "decline-treat", "Decline a donate/treat close",
			"Any kitty member who has not answered. The close plan goes back to rule selection (the kitty stays closing, nothing new is " +
				"spent) and the holder and admins are asked to choose a rule (POST /kitties/{id}/close). 409 kitty_treat_answered.", s.DeclineTreat},
	} {
		x := x
		httpx.Protected(api, write(describe(httpx.Op("kitties-"+x.op, http.MethodPost, "/kitties/{id}/"+x.path, x.summary, tag), x.desc+v+nf)),
			func(ctx context.Context, in *struct {
				IDPath
				Body KittyVersionInput
			}) (*httpx.Response[KittyDetailDTO], error) {
				return wrap(ctx)(x.fn(ctx, in.ID, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("kitties-move-position", http.MethodPost, "/kitties/{id}/move-position",
		"Move your position into group balances", tag),
		"Open kitty: your whole position becomes a debt between you and the holder in the group's \"who owes whom\"; you may then leave the "+
			"group. Closing: your open settlements move instead, so the kitty can close (spec §1.6 F6); 422 kitty_treat_pending while a "+
			"donate/treat waits for answers. A kitty in another currency converts at fx_rate, a rate you confirm (422 kitty_fx_rate_required); "+
			"the move keeps the kitty amount and the rate. 422 kitty_counterparty_deleted when the holder deleted their account."+v+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyMoveInput
		}) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.MovePosition(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("kitties-members-add", http.MethodPost, "/kitties/{id}/members", "Add a group member to a kitty", tag),
		"Creator, holder or admins; a late joiner gets an initial pledge (default 0)."+v+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyAddMemberInput
		}) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.AddMember(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("kitties-holder-account", http.MethodPut, "/kitties/{id}/holder-account",
		"Choose the account where you keep the kitty's money (holder)", tag), "Shown as \"Held for others\" under that account."+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyAccountInput
		}) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.SetHolderAccount(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("kitties-contributions-create", http.MethodPost, "/kitties/{id}/contributions",
		"Report a contribution, or record one you received (holder) (idempotent)", tag),
		"A member's report waits for the holder (it never changes cash on hand until confirmed); the holder's is confirmed at once. "+
			"account_id records a kitty_transfer, never income or spending."+nf))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body KittyContributionInput
		}) (*httpx.ReplayOutput[KittyDetailDTO], error) {
			return replay(ctx)(s.Contribute(ctx, in.Key, in.ID, in.Body))
		})
	for _, action := range []string{"confirm", "dispute", "void"} {
		action := action
		summary := map[string]string{"confirm": "Confirm a contribution was received (holder)", "dispute": "Mark a contribution not received (holder)",
			"void": "Void a contribution (holder, with a reason; a contributor may withdraw an unconfirmed one)"}[action]
		httpx.Protected(api, write(describe(httpx.Op("kitties-contributions-"+action, http.MethodPost, "/kitties/{id}/contributions/{contributionId}/"+action,
			summary, tag), "Voids stay visible in the history. Voiding is refused when cash on hand would go below zero (422 kitty_insufficient_funds)."+v+nf)),
			func(ctx context.Context, in *struct {
				IDPath
				ContributionID uuid.UUID `path:"contributionId"`
				Body           KittyContributionAction
			}) (*httpx.Response[KittyDetailDTO], error) {
				return wrap(ctx)(s.ActOnContribution(ctx, in.ID, in.ContributionID, action, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("kitties-top-ups-preview", http.MethodPost, "/kitties/{id}/top-ups/preview",
		"Preview each member's share of a top-up (kitty members, holder or admins)", tag), "Nothing is saved."+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyTopUpInput
		}) (*httpx.Response[KittyTopUpPreviewDTO], error) {
			x, err := s.PreviewTopUp(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("kitties-top-ups-create", http.MethodPost, "/kitties/{id}/top-ups",
		"Request a top-up (kitty members, holder or admins) (idempotent)", tag), "Each member gets a top-up pledge, split by the pledge method or by spend so far."+nf))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body KittyTopUpInput
		}) (*httpx.ReplayOutput[KittyDetailDTO], error) {
			return replay(ctx)(s.RequestTopUp(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("kitties-cash-counts-create", http.MethodPost, "/kitties/{id}/cash-counts",
		"Count the kitty's cash (holder) (idempotent)", tag),
		"Count by denomination or give the total. A difference needs a reason (422 kitty_count_differs); unexplained differences are "+
			"recorded as discrepancies visible to every member."+nf))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body KittyCashCountInput
		}) (*httpx.ReplayOutput[KittyDetailDTO], error) {
			return replay(ctx)(s.CountCash(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("kitties-handovers-create", http.MethodPost, "/kitties/{id}/handovers",
		"Hand the kitty over to another member (holder) (idempotent)", tag), "The new holder must accept. When the holder deleted their account, "+
		"a group admin asks instead (a replacement, permissions.can_replace_holder), also while the kitty is closing: on accept nothing is "+
		"received and the cash on hand is recorded as a discrepancy attributed to the deleted holder, who absorbs it (closing with settlements "+
		"already made: nothing is expected, those settlements stay with the deleted holder; a donate/treat waiting for approvals goes back to "+
		"rule selection). 403 for anyone else. 409 kitty_handover_pending."+nf))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body KittyHandoverInput
		}) (*httpx.ReplayOutput[KittyDetailDTO], error) {
			return replay(ctx)(s.HandOver(ctx, in.Key, in.ID, in.Body))
		})
	for _, action := range []string{"accept", "decline", "cancel"} {
		action := action
		summary := map[string]string{"accept": "Accept a handover and confirm the amount received (new holder)", "decline": "Decline a handover (new holder)",
			"cancel": "Cancel a handover (outgoing holder; a replacement: a group admin)"}[action]
		httpx.Protected(api, write(describe(httpx.Op("kitties-handovers-"+action, http.MethodPost, "/kitties/{id}/handovers/{handoverId}/"+action, summary, tag),
			"Any difference between cash on hand and the amount received is a discrepancy attributed to the outgoing holder, who absorbs it "+
				"by default (spec §1.6 G3)."+v+nf)),
			func(ctx context.Context, in *struct {
				IDPath
				HandoverID uuid.UUID `path:"handoverId"`
				Body       KittyHandoverAction
			}) (*httpx.Response[KittyDetailDTO], error) {
				return wrap(ctx)(s.ActOnHandover(ctx, in.ID, in.HandoverID, action, in.Body))
			})
	}
	httpx.Protected(api, describe(httpx.Op("kitties-close-plan", http.MethodGet, "/kitties/{id}/close-plan", "The close plan", tag),
		"Before closing: what the rule (query rule, default the kitty's) would give now. After: the frozen plan. Every line expands into its "+
			"arithmetic; the plan always sums to zero and remainder minor units go to the holder."+nf),
		func(ctx context.Context, in *struct {
			IDPath
			Rule string `query:"rule" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate"`
		}) (*httpx.Response[KittyClosePlanDTO], error) {
			x, err := s.PreviewClosePlan(ctx, in.ID, in.Rule)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("kitties-close", http.MethodPost, "/kitties/{id}/close", "Close a kitty (holder or admins)", tag),
		"New expenses stop and the close plan is frozen: refunds and top-ups become kitty settlements; the kitty is closed when all are "+
			"confirmed, waived or moved into group balances. roll_over closes at once (a repeating kitty without a target rolls into its next "+
			"period, which starts collecting now; another kitty must have the same holder, 422 kitty_rollover_holder, and currency, 422 "+
			"kitty_rollover_currency). donate from a kitty in another currency needs fx_rate (422 kitty_fx_rate_required); donate while the "+
			"holder's account is deleted: 422 kitty_holder_deleted (replace the holder first). While closing "+
			"without settlements (a donate/treat waiting for answers, or close_awaiting_rule) the holder or an admin chooses the rule again: "+
			"a new close round. Settlements whose payee deleted their account are resolved by Montra (ADR-056). 422 kitty_contributions_pending."+v+nf)),
		func(ctx context.Context, in *struct {
			IDPath
			Body KittyCloseInput
		}) (*httpx.Response[KittyDetailDTO], error) {
			return wrap(ctx)(s.Close(ctx, in.ID, in.Body))
		})
	for _, action := range []string{"report", "confirm", "dispute", "waive", "move"} {
		action := action
		summary := map[string]string{"report": "Report a kitty settlement paid (payer)", "confirm": "Confirm a kitty settlement received (payee)",
			"dispute": "Dispute a reported kitty settlement (payee)", "waive": "Waive a kitty settlement (payee)",
			"move": "Move a kitty settlement into group balances (the member)"}[action]
		httpx.Protected(api, write(describe(httpx.Op("kitties-settlements-"+action, http.MethodPost, "/kitties/{id}/settlements/{settlementId}/"+action,
			summary, tag), "Kitty settlements follow proposed → user_reported_paid → confirmed. Montra never moves money. move: a kitty in "+
			"another currency needs fx_rate, a rate you confirm (422 kitty_fx_rate_required); 422 kitty_counterparty_deleted when the holder side "+
			"deleted their account."+v+nf)),
			func(ctx context.Context, in *struct {
				IDPath
				SettlementID uuid.UUID `path:"settlementId"`
				Body         KittySettlementAction
			}) (*httpx.Response[KittyDetailDTO], error) {
				return wrap(ctx)(s.ActOnSettlement(ctx, in.ID, in.SettlementID, action, in.Body))
			})
	}
}
