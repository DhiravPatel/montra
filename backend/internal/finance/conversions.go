package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/transfer"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// Convert to transfer (spec §20B.11, ADR-051): an expense in one of the
// caller's accounts and an income of the same amount in another — usually
// imported from two statements — are re-linked into one transfer. The two
// rows keep their ids, accounts, amounts, dates, statuses, ledger entries,
// import links and fingerprints; they become transfer legs (uncategorized)
// and a transfers row links them. Balances are unchanged, income and
// spending stop counting the pair, and undo restores both exactly. This is
// bookkeeping only: no money moves and no payment is initiated.

// TransferPairLeg is one side of a suggested or chosen pair.
type TransferPairLeg struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Type          string         `json:"type" enum:"expense,income"`
	Direction     string         `json:"direction" enum:"inflow,outflow"`
	Amount        apitypes.Money `json:"amount"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	Source        string         `json:"source" enum:"manual,import,receipt,recurring,integration,correction,group,system"`
	Version       int32          `json:"version" doc:"Send as from_version / to_version when converting"`
}

// TransferPairSuggestion is an explainable pair that could be one transfer.
type TransferPairSuggestion struct {
	From        TransferPairLeg `json:"from" doc:"The outflow (an expense): becomes the source leg"`
	To          TransferPairLeg `json:"to" doc:"The inflow (an income): becomes the destination leg"`
	Amount      apitypes.Money  `json:"amount"`
	DaysApart   int             `json:"days_apart" minimum:"0"`
	Confidence  string          `json:"confidence" doc:"0–1 (three decimals); the user always confirms"`
	ReasonCodes []string        `json:"reason_codes" enum:"same_amount_and_currency,same_date,one_day_apart,within_3_days,within_a_week,transfer_wording,counterpart_account_named,both_imported,only_candidate" doc:"Why the pair matched, in the order of reasons"`
	Reasons     []string        `json:"reasons" doc:"English; localize by reason_codes"`
}

// ConvertTransferInput confirms a pair. Both versions are checked
// (optimistic concurrency): a change since they were read answers 409.
type ConvertTransferInput struct {
	FromTransactionID uuid.UUID `json:"from_transaction_id" doc:"The expense (outflow) that becomes the source leg"`
	FromVersion       int32     `json:"from_version" minimum:"1"`
	ToTransactionID   uuid.UUID `json:"to_transaction_id" doc:"The income (inflow) that becomes the destination leg"`
	ToVersion         int32     `json:"to_version" minimum:"1"`
	Origin            string    `json:"origin,omitempty" enum:"suggestion,manual" default:"manual" doc:"Where the pair came from (audit only)"`
}

// TransferConversionDTO is a conversion and the transfer it produced.
type TransferConversionDTO struct {
	ID                uuid.UUID   `json:"id"`
	TransferID        uuid.UUID   `json:"transfer_id"`
	FromTransactionID uuid.UUID   `json:"from_transaction_id"`
	ToTransactionID   uuid.UUID   `json:"to_transaction_id"`
	Origin            string      `json:"origin" enum:"suggestion,manual"`
	Status            string      `json:"status" enum:"active,undone" doc:"undone: both transactions are an expense and an income again"`
	Transfer          TransferDTO `json:"transfer"`
	CreatedAt         time.Time   `json:"created_at"`
	UndoneAt          *time.Time  `json:"undone_at,omitempty"`
}

// DismissTransferPairInput hides a suggested pair for good.
type DismissTransferPairInput struct {
	FromTransactionID uuid.UUID `json:"from_transaction_id"`
	ToTransactionID   uuid.UUID `json:"to_transaction_id"`
}

// TransferPairDismissalDTO is a dismissed suggestion.
type TransferPairDismissalDTO struct {
	FromTransactionID uuid.UUID `json:"from_transaction_id"`
	ToTransactionID   uuid.UUID `json:"to_transaction_id"`
	DismissedAt       time.Time `json:"dismissed_at"`
}

// pairReasons are the English explanations of the reason codes.
var pairReasons = map[string]string{
	transfer.ReasonSameAmount:      "Same amount and currency on two of your accounts",
	transfer.ReasonSameDate:        "Same date",
	transfer.ReasonOneDayApart:     "One day apart",
	transfer.ReasonWithin3Days:     "Within 3 days",
	transfer.ReasonWithinAWeek:     "Within a week",
	transfer.ReasonTransferWording: "The description reads like a transfer",
	transfer.ReasonAccountNamed:    "The description names the other account",
	transfer.ReasonBothImported:    "Both were imported from statements",
	transfer.ReasonOnlyCandidate:   "No other transaction matches either side",
}

// ineligibleMessages explain transfer_pair_ineligible reasons.
var ineligibleMessages = map[string]string{
	transfer.IneligibleVoided:             "a transaction is deleted.",
	transfer.IneligibleNotPosted:          "a transaction is still pending or a draft.",
	transfer.IneligibleAlreadyTransfer:    "a transaction is already part of a transfer.",
	transfer.IneligibleType:               "only an expense and an income can become a transfer.",
	transfer.IneligibleDirection:          "the source must be an expense and the destination an income.",
	transfer.IneligibleGroupLinked:        "a transaction is linked to a group expense or settlement.",
	transfer.IneligibleHasRefunds:         "a transaction has refunds or reimbursements linked to it.",
	transfer.IneligibleSubscriptionLinked: "a transaction is recorded as a subscription payment.",
	transfer.IneligibleGoalLinked:         "a transaction is recorded as a goal contribution.",
	transfer.IneligibleRecurringLinked:    "a transaction was generated by a recurring rule.",
	transfer.IneligibleAccountInactive:    "an account is archived or closed.",
	transfer.IneligibleDatesApart:         "the dates are more than 7 days apart.",
}

// pairError maps a domain pair failure to a coded API error.
func pairError(err error, out, in *convRow) error {
	var pe *transfer.PairError
	if !errors.As(err, &pe) {
		return err
	}
	switch pe.Code {
	case transfer.CodeSameAccount:
		return apperr.Rule("same_account", "Choose an expense and an income in two different accounts.", nil)
	case transfer.CodePairCurrencyMismatch:
		return apperr.Rule("transfer_pair_currency_mismatch", "Both transactions must be in the same currency.",
			map[string]string{"from_currency": out.leg.Currency, "to_currency": in.leg.Currency})
	case transfer.CodePairAmountMismatch:
		return apperr.Rule("transfer_pair_amount_mismatch", "Both transactions must have exactly the same amount.",
			map[string]string{"from_amount": money.Format(out.leg.AmountMinor, out.leg.Currency),
				"to_amount": money.Format(in.leg.AmountMinor, in.leg.Currency), "currency": out.leg.Currency})
	}
	params := map[string]string{"reason": pe.Reason}
	if pe.Side != "" {
		params["side"] = pe.Side
	}
	if pe.Reason == transfer.IneligibleDatesApart {
		params["max_days_apart"] = strconv.Itoa(transfer.ConvertMaxDaysApart)
	}
	return apperr.Rule("transfer_pair_ineligible", "These transactions cannot become a transfer: "+ineligibleMessages[pe.Reason], params)
}

// convRow is a transaction loaded for pairing.
type convRow struct {
	leg         transfer.ConvLeg
	id, account uuid.UUID
	description *string
	merchant    *string
	source      string
	version     int32
	categoryID  *uuid.UUID
	// claimLinked: an expense in a live reimbursement claim item or an
	// incoming claim payment; it keeps its type (ADR-060, claim_linked).
	claimLinked bool
}

// convSelect loads transactions with the links that make them ineligible
// (domain/transfer.Ineligibility). Callers add the where clause.
// claimLinkedSQL is true for a transaction tied to a live reimbursement
// claim (refuseClaimLinked): never suggested, never offered as a counterpart.
const claimLinkedSQL = `(exists (select 1 from reimbursement_claim_items ci where ci.transaction_id = t.id and ci.released_at is null)
	   or exists (select 1 from reimbursement_claim_payments cp where cp.transaction_id = t.id and cp.removed_at is null))`

const convSelect = `select t.id, t.account_id, a.name, t.type, t.direction, t.status, t.amount_minor, t.currency, t.local_date,
	t.description, mer.name, t.source, t.version, t.category_id, a.status = 'active', t.transfer_id is not null,
	(t.group_expense_id is not null or t.settlement_id is not null),
	exists (select 1 from transactions r where r.original_transaction_id = t.id and r.deleted_at is null),
	(exists (select 1 from subscription_payments sp where sp.transaction_id = t.id)
	   or exists (select 1 from subscription_events se where se.transaction_id = t.id)),
	exists (select 1 from goal_contributions gc where gc.transaction_id = t.id and gc.voided_at is null),
	(t.recurring_rule_id is not null or exists (select 1 from recurring_occurrences ro where ro.transaction_id = t.id)),
	` + claimLinkedSQL + `
	from transactions t join financial_accounts a on a.id = t.account_id
	left join merchants mer on mer.id = t.merchant_id`

func loadConvRows(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]*convRow, error) {
	rows, err := tx.Query(ctx, convSelect+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*convRow
	for rows.Next() {
		r := &convRow{}
		l := &r.leg
		if err := rows.Scan(&r.id, &r.account, &l.AccountName, &l.Type, &l.Direction, &l.Status, &l.AmountMinor, &l.Currency, &l.Date,
			&r.description, &r.merchant, &r.source, &r.version, &r.categoryID, &l.AccountActive, &l.InTransfer, &l.GroupLinked,
			&l.HasRefunds, &l.SubscriptionLinked, &l.GoalLinked, &l.RecurringLinked, &r.claimLinked); err != nil {
			return nil, err
		}
		l.ID, l.AccountID = r.id.String(), r.account.String()
		l.Description = strings.TrimSpace(strOr(r.description) + " " + strOr(r.merchant))
		l.Imported = r.source == "import"
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r *convRow) dto() TransferPairLeg {
	return TransferPairLeg{TransactionID: r.id, AccountID: r.account, AccountName: r.leg.AccountName, Type: r.leg.Type,
		Direction: r.leg.Direction, Amount: m(r.leg.AmountMinor, r.leg.Currency), LocalDate: LocalDateString(r.leg.Date),
		Description: r.description, MerchantName: r.merchant, Source: r.source, Version: r.version}
}

func suggestionDTO(s transfer.Suggestion, byID map[string]*convRow) TransferPairSuggestion {
	out, in := byID[s.OutID], byID[s.InID]
	d := TransferPairSuggestion{From: out.dto(), To: in.dto(), Amount: m(out.leg.AmountMinor, out.leg.Currency), DaysApart: s.DaysApart,
		Confidence: fmt.Sprintf("%d.%03d", s.Confidence/1000, s.Confidence%1000), ReasonCodes: s.ReasonCodes, Reasons: make([]string, len(s.ReasonCodes))}
	for k, c := range s.ReasonCodes {
		d.Reasons[k] = pairReasons[c]
	}
	return d
}

// maxSuggestionPairs bounds the candidate pairs one request scores.
const maxSuggestionPairs = 4000

type suggestionCursor struct {
	Confidence int       `json:"c"`
	Days       int       `json:"d"`
	OutDate    time.Time `json:"t"`
	OutID      string    `json:"o"`
	InID       string    `json:"i"`
}

// TransferSuggestions lists explainable expense + income pairs that look
// like transfers between the caller's accounts, best first, each
// transaction in at most one suggestion, without dismissed pairs.
func (s *Service) TransferSuggestions(ctx context.Context, accountID *uuid.UUID, cursor string, limit int) ([]TransferPairSuggestion, string, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var after *transfer.Suggestion
	if cursor != "" {
		var c suggestionCursor
		if err := httpx.DecodeCursor(cursor, &c); err != nil {
			return nil, "", err
		}
		after = &transfer.Suggestion{Confidence: c.Confidence, DaysApart: c.Days, OutDate: c.OutDate, OutID: c.OutID, InID: c.InID}
	}
	out := []TransferPairSuggestion{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		all, byID, err := transferSuggestionsInTx(ctx, tx, uid, accountID)
		if err != nil || len(all) == 0 {
			return err
		}
		start := 0
		if after != nil {
			start = sort.Search(len(all), func(k int) bool { return transfer.Less(*after, all[k]) })
		}
		page := all[start:]
		if len(page) > limit {
			page = page[:limit]
			last := page[len(page)-1]
			if next, err = httpx.EncodeCursor(suggestionCursor{Confidence: last.Confidence, Days: last.DaysApart, OutDate: last.OutDate,
				OutID: last.OutID, InID: last.InID}); err != nil {
				return err
			}
		}
		for _, sg := range page {
			out = append(out, suggestionDTO(sg, byID))
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return out, next, nil
}

// transferSuggestionsInTx computes every transfer suggestion of uid (only
// pairs touching accountID when it is set), best first, with the loaded
// legs by transaction ID: the list GET /transactions/transfer-suggestions
// pages through.
func transferSuggestionsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, accountID *uuid.UUID) ([]transfer.Suggestion, map[string]*convRow, error) {
	if accountID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from financial_accounts where id = $1 and user_id = $2)`, *accountID, uid).Scan(&ok); err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, apperr.NotFound("account")
		}
	}
	// Candidate pairs by the cheap column rules; the links that make a
	// transaction ineligible are checked on the much smaller result.
	rows, err := tx.Query(ctx, `with c as (
			select t.id, t.account_id, t.direction, t.amount_minor, t.currency, t.local_date
			from transactions t join financial_accounts a on a.id = t.account_id
			where t.user_id = $1 and a.user_id = $1 and a.status = 'active' and t.deleted_at is null and t.status = 'posted'
			  and t.type in ('expense','income') and t.transfer_id is null and t.group_expense_id is null
			  and t.settlement_id is null and t.recurring_rule_id is null and not t.is_split and not `+claimLinkedSQL+`)
		select distinct x.id from (
			select o.id as oid, i.id as iid from c o join c i on o.direction = 'outflow' and i.direction = 'inflow'
			  and i.currency = o.currency and i.amount_minor = o.amount_minor and i.account_id <> o.account_id
			  and i.local_date between o.local_date - $2::int and o.local_date + $2::int
			where ($3::uuid is null or o.account_id = $3 or i.account_id = $3)
			order by o.local_date desc, o.id, i.id limit $4) p
		cross join lateral (values (p.oid), (p.iid)) x(id)`, uid, transfer.SuggestMaxDaysApart, accountID, maxSuggestionPairs)
	if err != nil {
		return nil, nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return nil, nil, err
	}
	legs, err := loadConvRows(ctx, tx, `t.id = any($1) and t.user_id = $2`, ids, uid)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]*convRow, len(legs))
	convLegs := make([]transfer.ConvLeg, 0, len(legs))
	for _, l := range legs {
		if l.claimLinked { // linked to a claim since the candidate query
			continue
		}
		byID[l.leg.ID] = l
		convLegs = append(convLegs, l.leg)
	}
	dismissed := map[transfer.PairKey]bool{}
	drows, err := tx.Query(ctx, `select from_transaction_id, to_transaction_id from transfer_pair_dismissals
		where user_id = $1 and from_transaction_id = any($2)`, uid, ids)
	if err != nil {
		return nil, nil, err
	}
	for drows.Next() {
		var f, t uuid.UUID
		if err := drows.Scan(&f, &t); err != nil {
			drows.Close()
			return nil, nil, err
		}
		dismissed[transfer.PairKey{OutID: f.String(), InID: t.String()}] = true
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return nil, nil, err
	}
	all := transfer.Suggest(convLegs, dismissed)
	if accountID != nil { // only pairs touching the account
		acct := accountID.String()
		kept := all[:0]
		for _, sg := range all {
			if byID[sg.OutID].leg.AccountID == acct || byID[sg.InID].leg.AccountID == acct {
				kept = append(kept, sg)
			}
		}
		all = kept
	}
	return all, byID, nil
}

// TransferSuggestionCountInTx is how many suggestions GET
// /transactions/transfer-suggestions lists for uid (every page, no account
// filter), inside tx (their RLS transaction). The Weekly Review's
// "possible transfers" task links to that list.
func TransferSuggestionCountInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int, error) {
	all, _, err := transferSuggestionsInTx(ctx, tx, uid, nil)
	return len(all), err
}

// TransferCounterparts lists the transactions one of the caller's
// expenses or incomes could be converted into a transfer with (picked by
// hand): the opposite side on another account, same currency and amount,
// at most transfer.ConvertMaxDaysApart days apart, best first. Dismissed
// pairs are included. An ineligible transaction answers
// transfer_pair_ineligible with the reason.
func (s *Service) TransferCounterparts(ctx context.Context, id uuid.UUID) ([]TransferPairSuggestion, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []TransferPairSuggestion{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		self, err := loadConvRows(ctx, tx, `t.id = $1 and t.user_id = $2`, id, uid)
		if err != nil {
			return err
		}
		if len(self) == 0 {
			return apperr.NotFound("transaction")
		}
		me := self[0]
		dir, wantType := ledger.Outflow, ledger.TypeIncome
		if me.leg.Type == ledger.TypeIncome {
			dir, wantType = ledger.Inflow, ledger.TypeExpense
		}
		if r := transfer.Ineligibility(me.leg, dir); r != "" {
			side := "from"
			if dir == ledger.Inflow {
				side = "to"
			}
			return pairError(&transfer.PairError{Code: transfer.CodePairIneligible, Reason: r, Side: side}, me, me)
		}
		// A claimed expense or a claim payment cannot be converted (422 claim_linked).
		if me.claimLinked {
			return refuseClaimLinked(ctx, tx, me.id)
		}
		others, err := loadConvRows(ctx, tx, `t.user_id = $1 and t.id <> $2 and t.type = $3 and t.currency = $4 and t.amount_minor = $5
			and t.account_id <> $6 and t.deleted_at is null and not t.is_split and t.local_date between $7::date - $8::int and $7::date + $8::int
			order by t.local_date desc, t.id limit 200`,
			uid, id, wantType, me.leg.Currency, me.leg.AmountMinor, me.account, me.leg.Date, transfer.ConvertMaxDaysApart)
		if err != nil {
			return err
		}
		byID := map[string]*convRow{me.leg.ID: me}
		legs := make([]transfer.ConvLeg, 0, len(others))
		for _, o := range others {
			if o.claimLinked {
				continue
			}
			byID[o.leg.ID] = o
			legs = append(legs, o.leg)
		}
		for _, sg := range transfer.Counterparts(me.leg, legs) {
			out = append(out, suggestionDTO(sg, byID))
		}
		return nil
	})
	return out, database.MapError(err)
}

// ConvertToTransfer re-links an expense and an income into one transfer
// (idempotent with the key; both versions checked; audited on both legs).
func (s *Service) ConvertToTransfer(ctx context.Context, key string, in ConvertTransferInput) (*TransferConversionDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	if in.Origin == "" {
		in.Origin = "manual"
	}
	var out TransferConversionDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "transfer.convert", in, func() (TransferConversionDTO, error) {
			return s.convert(ctx, tx, uid, in)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// lockPair locks two of the caller's transactions in id order (so two
// concurrent requests over the same rows cannot deadlock).
func lockPair(ctx context.Context, tx pgx.Tx, uid, a, b uuid.UUID) (map[uuid.UUID]*lockedTx, error) {
	ids := []uuid.UUID{a, b}
	sort.Slice(ids, func(x, y int) bool { return ids[x].String() < ids[y].String() })
	out := map[uuid.UUID]*lockedTx{}
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		t, err := lockTx(ctx, tx, id, uid)
		if err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, nil
}

func (s *Service) convert(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in ConvertTransferInput) (TransferConversionDTO, error) {
	locked, err := lockPair(ctx, tx, uid, in.FromTransactionID, in.ToTransactionID)
	if err != nil {
		return TransferConversionDTO{}, err
	}
	if locked[in.FromTransactionID].Version != in.FromVersion || locked[in.ToTransactionID].Version != in.ToVersion {
		return TransferConversionDTO{}, apperr.VersionConflict()
	}
	// A transfer has no categories: remove the split first.
	if locked[in.FromTransactionID].IsSplit || locked[in.ToTransactionID].IsSplit {
		return TransferConversionDTO{}, errTransactionSplit()
	}
	rows, err := loadConvRows(ctx, tx, `t.id = any($1) and t.user_id = $2`, []uuid.UUID{in.FromTransactionID, in.ToTransactionID}, uid)
	if err != nil {
		return TransferConversionDTO{}, err
	}
	byID := map[uuid.UUID]*convRow{}
	for _, r := range rows {
		byID[r.id] = r
	}
	from, to := byID[in.FromTransactionID], byID[in.ToTransactionID]
	if from == nil || to == nil {
		return TransferConversionDTO{}, apperr.NotFound("transaction")
	}
	if err := transfer.CheckPair(from.leg, to.leg, transfer.ConvertMaxDaysApart); err != nil {
		return TransferConversionDTO{}, pairError(err, from, to)
	}
	// An expense in a reimbursement claim, or an incoming claim payment,
	// keeps its type (ADR-060): 422 claim_linked.
	for _, id := range []uuid.UUID{from.id, to.id} {
		if err := refuseClaimLinked(ctx, tx, id); err != nil {
			return TransferConversionDTO{}, err
		}
	}
	transferID, conversionID := uuid.New(), uuid.New()
	if _, err := tx.Exec(ctx, `insert into transfers (id, user_id, from_account_id, to_account_id, from_transaction_id, to_transaction_id,
		from_amount_minor, from_currency, to_amount_minor, to_currency, fee_minor) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,0)`,
		transferID, uid, from.account, to.account, from.id, to.id, from.leg.AmountMinor, from.leg.Currency, to.leg.AmountMinor, to.leg.Currency); err != nil {
		return TransferConversionDTO{}, err
	}
	if _, err := tx.Exec(ctx, `insert into transfer_conversions (id, user_id, transfer_id, from_transaction_id, to_transaction_id,
		from_previous_type, to_previous_type, from_previous_category_id, to_previous_category_id, origin) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		conversionID, uid, transferID, from.id, to.id, from.leg.Type, to.leg.Type, from.categoryID, to.categoryID, in.Origin); err != nil {
		if database.IsUniqueViolation(err, "") {
			return TransferConversionDTO{}, apperr.Rule("transfer_pair_ineligible", "These transactions cannot become a transfer: "+
				ineligibleMessages[transfer.IneligibleAlreadyTransfer], map[string]string{"reason": transfer.IneligibleAlreadyTransfer})
		}
		return TransferConversionDTO{}, err
	}
	for _, leg := range []struct {
		r, other *convRow
	}{{from, to}, {to, from}} {
		nv := locked[leg.r.id].Version + 1
		if _, err := tx.Exec(ctx, `update transactions set type = 'transfer', transfer_id = $2, category_id = null, version = $3 where id = $1`,
			leg.r.id, transferID, nv); err != nil {
			return TransferConversionDTO{}, err
		}
		changes := diff{}
		changes.add("type", leg.r.leg.Type, ledger.TypeTransfer)
		changes.add("category_id", deref(leg.r.categoryID), nil)
		ch := map[string]any{"type": changes["type"], "transfer_id": transferID, "conversion_id": conversionID,
			"counterpart_transaction_id": leg.other.id, "origin": in.Origin}
		if c, ok := changes["category_id"]; ok {
			ch["category_id"] = c
		}
		if err := txAudit(ctx, tx, uid, leg.r.id, "user", "converted_to_transfer", nv, ch); err != nil {
			return TransferConversionDTO{}, err
		}
		if err := emitLegUpdated(ctx, tx, uid, leg.r); err != nil {
			return TransferConversionDTO{}, err
		}
	}
	if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "transfer", EntityID: &transferID, Action: "converted",
		Changes: map[string]any{"conversion_id": conversionID, "from_transaction_id": from.id, "to_transaction_id": to.id, "origin": in.Origin}}); err != nil {
		return TransferConversionDTO{}, err
	}
	return loadConversion(ctx, tx, uid, transferID)
}

// emitLegUpdated tells rollups, budgets and the other ledger followers that
// a leg changed classification (date and account are unchanged).
func emitLegUpdated(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r *convRow) error {
	d := LocalDateString(r.leg.Date)
	return outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: r.id, UserID: &uid,
		Payload: map[string]any{"account_id": r.account, "local_date": d, "previous_local_date": d}})
}

func loadConversion(ctx context.Context, tx pgx.Tx, uid, transferID uuid.UUID) (TransferConversionDTO, error) {
	var c TransferConversionDTO
	err := tx.QueryRow(ctx, `select id, transfer_id, from_transaction_id, to_transaction_id, origin, status, created_at, undone_at
		from transfer_conversions where transfer_id = $1 and user_id = $2`, transferID, uid).
		Scan(&c.ID, &c.TransferID, &c.FromTransactionID, &c.ToTransactionID, &c.Origin, &c.Status, &c.CreatedAt, &c.UndoneAt)
	if err != nil {
		return c, err
	}
	t, err := scanTransfer(tx.QueryRow(ctx, transferSelect+` where tr.id = $1 and tr.user_id = $2`, transferID, uid))
	if err != nil {
		return c, err
	}
	c.Transfer = *t
	return c, nil
}

// UndoTransferConversion turns a converted transfer back into the expense
// and income it was made from (types and categories as they were), keeping
// any description, note, merchant or tag edits made since. Undoing again
// changes nothing.
func (s *Service) UndoTransferConversion(ctx context.Context, transferID uuid.UUID) (*TransferConversionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out TransferConversionDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var convID, fromID, toID uuid.UUID
		var fromType, toType, status string
		var fromCat, toCat *uuid.UUID
		err := tx.QueryRow(ctx, `select id, from_transaction_id, to_transaction_id, from_previous_type, to_previous_type,
			from_previous_category_id, to_previous_category_id, status from transfer_conversions where transfer_id = $1 and user_id = $2 for update`,
			transferID, uid).Scan(&convID, &fromID, &toID, &fromType, &toType, &fromCat, &toCat, &status)
		if database.IsNoRows(err) {
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from transfers where id = $1 and user_id = $2)`, transferID, uid).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return apperr.NotFound("transfer")
			}
			return apperr.Rule("transfer_not_converted", "Only a transfer converted from an expense and an income can be undone; delete this transfer instead.", nil)
		}
		if err != nil {
			return err
		}
		if status == "undone" {
			out, err = loadConversion(ctx, tx, uid, transferID)
			return err
		}
		var trStatus string
		if err := tx.QueryRow(ctx, `select status from transfers where id = $1 and user_id = $2 for update`, transferID, uid).Scan(&trStatus); err != nil {
			return err
		}
		if trStatus == "voided" {
			return apperr.Rule("transfer_voided", "Restore the deleted transfer before undoing the conversion.", nil)
		}
		locked, err := lockPair(ctx, tx, uid, fromID, toID)
		if err != nil {
			return err
		}
		for _, leg := range []struct {
			id, other uuid.UUID
			typ       string
			cat       *uuid.UUID
		}{{fromID, toID, fromType, fromCat}, {toID, fromID, toType, toCat}} {
			t := locked[leg.id]
			if t.TransferID == nil || *t.TransferID != transferID || t.Type != ledger.TypeTransfer {
				return apperr.Conflict("The transfer's transactions changed; reload and try again.")
			}
			cat, err := restorableCategory(ctx, tx, uid, leg.cat)
			if err != nil {
				return err
			}
			nv := t.Version + 1
			if _, err := tx.Exec(ctx, `update transactions set type = $2, transfer_id = null, category_id = $3, version = $4 where id = $1`,
				leg.id, leg.typ, cat, nv); err != nil {
				return err
			}
			changes := diff{}
			changes.add("type", ledger.TypeTransfer, leg.typ)
			changes.add("category_id", nil, deref(cat))
			ch := map[string]any{"type": changes["type"], "transfer_id": transferID, "conversion_id": convID, "counterpart_transaction_id": leg.other}
			if c, ok := changes["category_id"]; ok {
				ch["category_id"] = c
			}
			if leg.cat != nil && (cat == nil || *cat != *leg.cat) {
				ch["previous_category_unavailable"] = true // deleted or merged since the conversion
			}
			if err := txAudit(ctx, tx, uid, leg.id, "user", "conversion_undone", nv, ch); err != nil {
				return err
			}
			d := LocalDateString(t.LocalDate)
			if err := outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: leg.id, UserID: &uid,
				Payload: map[string]any{"account_id": t.AccountID, "local_date": d, "previous_local_date": d}}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update transfers set status = 'unconverted' where id = $1`, transferID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update transfer_conversions set status = 'undone', undone_at = now() where id = $1`, convID); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "transfer", EntityID: &transferID, Action: "conversion_undone",
			Changes: map[string]any{"conversion_id": convID, "from_transaction_id": fromID, "to_transaction_id": toID}}); err != nil {
			return err
		}
		out, err = loadConversion(ctx, tx, uid, transferID)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// restorableCategory is the category a leg had before its conversion: the
// same one, the category it was merged into since, or none when it was
// deleted (the foreign key cleared it).
func restorableCategory(ctx context.Context, tx pgx.Tx, uid uuid.UUID, id *uuid.UUID) (*uuid.UUID, error) {
	if id == nil {
		return nil, nil
	}
	var status string
	var merged *uuid.UUID
	err := tx.QueryRow(ctx, `select status, merged_into_id from categories where id = $1 and user_id = $2`, *id, uid).Scan(&status, &merged)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if status == "merged" {
		return merged, nil
	}
	return id, nil
}

// DismissTransferPair records that a suggested pair is not a transfer, so
// it is never suggested again (it can still be converted by hand).
// Dismissing again changes nothing.
func (s *Service) DismissTransferPair(ctx context.Context, in DismissTransferPairInput) (*TransferPairDismissalDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if in.FromTransactionID == in.ToTransactionID {
		return nil, apperr.FieldError("body.to_transaction_id", "Choose two different transactions.")
	}
	out := TransferPairDismissalDTO{FromTransactionID: in.FromTransactionID, ToTransactionID: in.ToTransactionID}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from transactions where id = any($1) and user_id = $2`,
			[]uuid.UUID{in.FromTransactionID, in.ToTransactionID}, uid).Scan(&n); err != nil {
			return err
		}
		if n != 2 {
			return apperr.NotFound("transaction")
		}
		if _, err := tx.Exec(ctx, `insert into transfer_pair_dismissals (user_id, from_transaction_id, to_transaction_id) values ($1,$2,$3)
			on conflict do nothing`, uid, in.FromTransactionID, in.ToTransactionID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select created_at from transfer_pair_dismissals where user_id = $1 and from_transaction_id = $2 and to_transaction_id = $3`,
			uid, in.FromTransactionID, in.ToTransactionID).Scan(&out.DismissedAt)
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// conversionRoutes mounts the convert-to-transfer endpoints.
func (s *Service) conversionRoutes(api huma.API, write func(huma.Operation) huma.Operation) {
	const tt = "Transactions"
	describe := func(op huma.Operation, d string) huma.Operation { op.Description = d; return op }
	httpx.Protected(api, describe(httpx.Op("transfer-suggestions-list", http.MethodGet, "/transactions/transfer-suggestions",
		"Expense and income pairs that look like transfers between your accounts", tt),
		"Each pair is an expense and an income on two of your accounts with the same currency and amount, at most 3 days apart, "+
			"neither already a transfer, deleted, pending or linked to refunds, groups, subscriptions, goals, recurring rules or reimbursement claims. "+
			"Best first, each transaction in at most one pair; dismissed pairs are left out. A page at a time (meta.next_cursor)."),
		func(ctx context.Context, in *struct {
			AccountID string `query:"account_id" format:"uuid" doc:"Only pairs with a leg in this account"`
			Cursor    string `query:"cursor" maxLength:"512"`
			Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*httpx.Response[[]TransferPairSuggestion], error) {
			var acct *uuid.UUID
			if in.AccountID != "" {
				id, err := uuid.Parse(in.AccountID)
				if err != nil {
					return nil, apperr.FieldError("query.account_id", "account_id must be a UUID.")
				}
				acct = &id
			}
			l, next, err := s.TransferSuggestions(ctx, acct, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("transfer-suggestions-dismiss", http.MethodPost, "/transactions/transfer-suggestions/dismissals",
		"Dismiss a suggested pair (it is not suggested again)", tt),
		"Durable and idempotent. The pair can still be converted by hand."))),
		func(ctx context.Context, in *struct{ Body DismissTransferPairInput }) (*httpx.Response[TransferPairDismissalDTO], error) {
			d, err := s.DismissTransferPair(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, describe(httpx.Op("transactions-transfer-counterparts", http.MethodGet, "/transactions/{id}/transfer-counterparts",
		"Transactions this expense or income could be converted into a transfer with", tt),
		"The opposite side on another of your accounts with the same currency and amount, at most 7 days apart, best first "+
			"(dismissed pairs included; transactions in a reimbursement claim or paying one are left out). An ineligible transaction "+
			"answers 422 transfer_pair_ineligible with the reason; an expense in a reimbursement claim or a claim payment answers 422 claim_linked."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]TransferPairSuggestion], error) {
			l, err := s.TransferCounterparts(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("transfers-convert", http.MethodPost, "/transactions/transfers/convert",
		"Convert an expense and an income into one transfer (bookkeeping only; no money moves)", tt),
		"Re-links the two existing transactions as the legs of a new transfer: ids, accounts, amounts, dates, ledger entries and import "+
			"links stay, so balances do not change and re-importing either statement creates nothing new. Income and spending stop "+
			"counting them. Both versions are checked (409 VERSION_CONFLICT); audited on both transactions; undo with "+
			"POST /transactions/transfers/{id}/undo-conversion. Errors: transfer_pair_ineligible (params.reason, params.side), "+
			"transfer_pair_currency_mismatch, transfer_pair_amount_mismatch, same_account, claim_linked (an expense in a reimbursement claim or a claim payment)."))),
		func(ctx context.Context, in *struct {
			IdemHeader
			Body ConvertTransferInput
		}) (*httpx.ReplayOutput[TransferConversionDTO], error) {
			c, rep, err := s.ConvertToTransfer(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *c, rep), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("transfers-undo-conversion", http.MethodPost, "/transactions/transfers/{id}/undo-conversion",
		"Undo a conversion: the expense and the income come back exactly as they were", tt),
		"Restores both transactions' type and category (edits to description, notes, merchant and tags made since are kept); the "+
			"transfer becomes status unconverted. Idempotent; audited. A deleted transfer must be restored first (transfer_voided); "+
			"a transfer that was not converted answers transfer_not_converted.")),
		func(ctx context.Context, in *IDPath) (*httpx.Response[TransferConversionDTO], error) {
			c, err := s.UndoTransferConversion(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *c), nil
		})
}
