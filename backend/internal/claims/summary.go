package claims

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
)

// ClaimOwedByPayer is what one payer owes in one currency.
type ClaimOwedByPayer struct {
	PayerID        uuid.UUID      `json:"payer_id"`
	PayerName      string         `json:"payer_name"`
	Currency       string         `json:"currency"`
	ApprovedUnpaid apitypes.Money `json:"approved_unpaid" doc:"Approved − paid of approved claims"`
	Submitted      apitypes.Money `json:"submitted" doc:"Claimed totals of submitted claims (not approved yet)"`
	Total          apitypes.Money `json:"total"`
	Claims         int64          `json:"claims" doc:"Claims counted (submitted, or approved and not fully paid)"`
}

// ClaimOwedTotal is what payers owe in one currency (never added across
// currencies).
type ClaimOwedTotal struct {
	Currency       string         `json:"currency"`
	ApprovedUnpaid apitypes.Money `json:"approved_unpaid"`
	Submitted      apitypes.Money `json:"submitted"`
	Total          apitypes.Money `json:"total"`
}

// ClaimCounts counts claims by status.
type ClaimCounts struct {
	Draft     int64 `json:"draft"`
	Submitted int64 `json:"submitted"`
	Approved  int64 `json:"approved"`
	Paid      int64 `json:"paid"`
	Closed    int64 `json:"closed"`
	Cancelled int64 `json:"cancelled"`
	Open      int64 `json:"open" doc:"Draft, submitted and approved (the fair-use count)"`
}

// ClaimsSummaryDTO is the "Owed by employers" card and the claims dashboard
// widget.
type ClaimsSummaryDTO struct {
	Counts            ClaimCounts        `json:"counts"`
	Owed              []ClaimOwedByPayer `json:"owed" doc:"Per payer and currency, largest first within a currency"`
	Totals            []ClaimOwedTotal   `json:"totals" doc:"Per currency (alphabetical); in net worth as a recorded receivable"`
	UnclaimedCount    int64              `json:"unclaimed_count" doc:"Expenses marked reimbursable that are in no claim"`
	OldestWaitingDays *int               `json:"oldest_waiting_days,omitempty" doc:"Days since the oldest submission still waiting for money"`
	RecordedLabel     string             `json:"recorded_label" doc:"English; localize with recorded_label_code"`
	RecordedCode      string             `json:"recorded_label_code" enum:"recorded_not_guaranteed"`
}

// owedRows sums what each payer owes per currency: approved − paid of
// approved claims (a paid claim owes nothing) plus the claimed totals of
// submitted claims.
func owedRows(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]ClaimOwedByPayer, error) {
	rows, err := tx.Query(ctx, `with c as (
			select c.id, c.payer_id, c.currency, c.status,
				coalesce((select sum(i.claim_amount_minor) from reimbursement_claim_items i where i.claim_id = c.id), 0)::bigint as claimed,
				coalesce((select sum(i.approved_minor) from reimbursement_claim_items i where i.claim_id = c.id and i.decision = 'approved'), 0)::bigint as approved,
				coalesce((select sum(x.amount_minor) from reimbursement_claim_payments x where x.claim_id = c.id and x.removed_at is null), 0)::bigint as paid
			from reimbursement_claims c where c.user_id = $1 and c.status in ('submitted','approved'))
		select c.payer_id, p.name, c.currency,
			coalesce(sum(case when c.status = 'approved' then c.approved - c.paid else 0 end), 0)::bigint,
			coalesce(sum(case when c.status = 'submitted' then c.claimed else 0 end), 0)::bigint, count(*)
		from c join reimbursement_payers p on p.id = c.payer_id group by 1, 2, 3`, uid)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimOwedByPayer, error) {
		var o ClaimOwedByPayer
		var unpaid, submitted int64
		err := r.Scan(&o.PayerID, &o.PayerName, &o.Currency, &unpaid, &submitted, &o.Claims)
		o.ApprovedUnpaid, o.Submitted, o.Total = apitypes.M(unpaid, o.Currency), apitypes.M(submitted, o.Currency), apitypes.M(unpaid+submitted, o.Currency)
		return o, err
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Currency != out[j].Currency {
			return out[i].Currency < out[j].Currency
		}
		if out[i].Total.AmountMinor != out[j].Total.AmountMinor {
			return out[i].Total.AmountMinor > out[j].Total.AmountMinor
		}
		return out[i].PayerName < out[j].PayerName
	})
	return out, err
}

// OwedByEmployersInTx is what payers owe the caller per currency
// (approved and unpaid plus submitted): a recorded receivable in net worth
// (/analytics/accounts; the app wires it).
func OwedByEmployersInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]int64, error) {
	rows, err := owedRows(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Currency] += r.Total.AmountMinor
	}
	return out, nil
}

// Summary returns counts, what is owed and the oldest wait.
func (s *Service) Summary(ctx context.Context) (*ClaimsSummaryDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &ClaimsSummaryDTO{Owed: []ClaimOwedByPayer{}, Totals: []ClaimOwedTotal{}, RecordedLabel: "Recorded, not guaranteed.", RecordedCode: "recorded_not_guaranteed"}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c := &out.Counts
		if err := tx.QueryRow(ctx, `select count(*) filter (where status = 'draft'), count(*) filter (where status = 'submitted'),
			count(*) filter (where status = 'approved'), count(*) filter (where status = 'paid'), count(*) filter (where status = 'closed'),
			count(*) filter (where status = 'cancelled') from reimbursement_claims where user_id = $1`, uid).
			Scan(&c.Draft, &c.Submitted, &c.Approved, &c.Paid, &c.Closed, &c.Cancelled); err != nil {
			return err
		}
		c.Open = c.Draft + c.Submitted + c.Approved
		if out.Owed, err = owedRows(ctx, tx, uid); err != nil {
			return err
		}
		byCur := map[string]*ClaimOwedTotal{}
		for _, o := range out.Owed {
			t := byCur[o.Currency]
			if t == nil {
				t = &ClaimOwedTotal{Currency: o.Currency, ApprovedUnpaid: apitypes.M(0, o.Currency), Submitted: apitypes.M(0, o.Currency),
					Total: apitypes.M(0, o.Currency)}
				byCur[o.Currency] = t
			}
			t.ApprovedUnpaid = apitypes.M(t.ApprovedUnpaid.AmountMinor+o.ApprovedUnpaid.AmountMinor, o.Currency)
			t.Submitted = apitypes.M(t.Submitted.AmountMinor+o.Submitted.AmountMinor, o.Currency)
			t.Total = apitypes.M(t.Total.AmountMinor+o.Total.AmountMinor, o.Currency)
		}
		for _, t := range byCur {
			out.Totals = append(out.Totals, *t)
		}
		sort.Slice(out.Totals, func(i, j int) bool { return out.Totals[i].Currency < out.Totals[j].Currency })
		if err := tx.QueryRow(ctx, `select count(*) from reimbursable_expenses re join transactions t on t.id = re.transaction_id
			where re.user_id = $1 and re.status = 'open' and t.deleted_at is null
			and not exists (select 1 from reimbursement_claim_items ci where ci.transaction_id = re.transaction_id and ci.released_at is null)`,
			uid).Scan(&out.UnclaimedCount); err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		var oldest *time.Time
		if err := tx.QueryRow(ctx, `select min(c.submitted_on) from reimbursement_claims c where c.user_id = $1 and (c.status = 'submitted'
			or (c.status = 'approved' and coalesce((select sum(i.approved_minor) from reimbursement_claim_items i where i.claim_id = c.id
			and i.decision = 'approved'), 0) > coalesce((select sum(x.amount_minor) from reimbursement_claim_payments x where x.claim_id = c.id
			and x.removed_at is null), 0)))`, uid).Scan(&oldest); err != nil {
			return err
		}
		if oldest != nil {
			n := claimcalc.WaitingDays(*oldest, s.today(u.Loc))
			out.OldestWaitingDays = &n
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
