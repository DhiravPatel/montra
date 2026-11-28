package moneymap

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	mm "montra/backend/internal/domain/moneymap"
)

// MoneyMapLive is a Montra record a map entry pulls, read live until
// release (a renamed account or a new IOU shows at once); the snapshot
// copies it at release.
type MoneyMapLive struct {
	Kind        string          `json:"kind" enum:"account,bill,subscription,recurring_rule,owned_item,iou,loan,holding,policy"`
	ID          uuid.UUID       `json:"id"`
	Available   bool            `json:"available" doc:"False when the record was deleted, archived, closed, cancelled or ended: it is left out of snapshots"`
	Name        string          `json:"name"`
	Detail      *string         `json:"detail,omitempty" doc:"Institution label, provider, plan or room (holdings: the institution or platform label; policies: the insurer label)"`
	AccountType *string         `json:"account_type,omitempty"`
	LastDigits  *string         `json:"last_digits,omitempty" doc:"Last 2-4 digits as stored on the account"`
	LoanType    *string         `json:"loan_type,omitempty" enum:"home,car,two_wheeler,education,personal,gold,consumer_durable,no_cost_emi,loan_against_property,other" doc:"Loans: the loan's type"`
	HoldingType *string         `json:"holding_type,omitempty" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other" doc:"Holdings: the holding's type"`
	PolicyKind  *string         `json:"policy_kind,omitempty" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other" doc:"Policies: the kind of policy"`
	Amount      *apitypes.Money `json:"amount,omitempty" doc:"Bills, subscriptions and recurring rules: the usual amount; IOUs: what remains; loans: what the schedule says is owed today; holdings: the latest recorded value, or the net invested amount when none is recorded (value_basis cost)"`
	ValueBasis  *string         `json:"value_basis,omitempty" enum:"recorded,cost" doc:"Holdings: recorded (the latest value entered, on value_as_of) or cost (no value entered yet: shown \"at cost\")"`
	ValueAsOf   *string         `json:"value_as_of,omitempty" doc:"Holdings: the date of the recorded value"`
	ValueStale  bool            `json:"value_stale,omitempty" doc:"Holdings: the recorded value is older than 90 days (shown with a stale badge)"`
	MaturesOn   *string         `json:"matures_on,omitempty" doc:"Holdings: the maturity date of a deposit (FD, RD, PPF)"`
	Frequency   *string         `json:"frequency,omitempty"`
	NextDate    *string         `json:"next_date,omitempty" doc:"Next due or renewal date (loans: the next EMI); IOUs: the promise date"`
	Direction   *string         `json:"direction,omitempty" enum:"owed_to_me,i_owe" doc:"IOUs"`
	Status      *string         `json:"status,omitempty"`
}

type sourceKey struct {
	kind string
	id   uuid.UUID
}

// liveRecords resolves pulled records of the caller by kind and ID.
// Missing ones (deleted, or not the caller's) come back unavailable.
func liveRecords(ctx context.Context, tx pgx.Tx, uid uuid.UUID, want []sourceKey) (map[sourceKey]MoneyMapLive, error) {
	ids := map[string][]uuid.UUID{}
	for _, k := range want {
		ids[k.kind] = append(ids[k.kind], k.id)
	}
	out := map[sourceKey]MoneyMapLive{}
	for kind, list := range ids {
		recs, err := queryLive(ctx, tx, uid, kind, list, false)
		if err != nil {
			return nil, err
		}
		for _, r := range recs {
			out[sourceKey{kind, r.ID}] = r
		}
	}
	for _, k := range want {
		if _, ok := out[k]; !ok {
			out[k] = MoneyMapLive{Kind: k.kind, ID: k.id, Available: false, Name: ""}
		}
	}
	return out, nil
}

// queryLive reads records of one kind: by ID (ids non-nil) or, for the
// pickers, every record that can be pulled (pick true, liabilities picks
// credit cards and loans).
func queryLive(ctx context.Context, tx pgx.Tx, uid uuid.UUID, kind string, ids []uuid.UUID, pick bool, liabilities ...bool) ([]MoneyMapLive, error) {
	byID := ids != nil
	var q string
	args := []any{uid}
	filter := ""
	if byID {
		args = append(args, ids)
		filter = " and x.id = any($2)"
	}
	switch kind {
	case SrcAccount:
		q = `select x.id, x.name, x.institution_label, x.account_type, x.masked_number, null::bigint, null::text, null::text, null::date,
			x.status, x.status = 'active' from financial_accounts x where x.user_id = $1` + filter
		if pick {
			liab := len(liabilities) > 0 && liabilities[0]
			args = append(args, liab)
			q += ` and x.status = 'active' and (x.account_type in ('credit_card','loan')) = $2 order by x.display_order, x.name`
		}
	case SrcBill:
		q = `select x.id, x.name, x.provider_name, null::text, null::text, x.expected_amount_minor, x.currency, r.frequency,
			r.next_occurrence_date, x.status, x.status <> 'archived' from bills x join recurring_rules r on r.id = x.recurring_rule_id
			where x.user_id = $1 and x.group_id is null` + filter
		if pick {
			q += ` and x.status <> 'archived' order by x.name`
		}
	case SrcSubscription:
		q = `select x.id, x.name, x.plan_name, null::text, null::text, x.amount_minor, x.currency, x.billing_frequency, x.next_renewal_date,
			x.status, x.status <> 'cancelled' from subscriptions x where x.user_id = $1 and x.group_id is null` + filter
		if pick {
			q += ` and x.status <> 'cancelled' order by x.name`
		}
	case SrcRecurringRule:
		q = `select x.id, x.name, null::text, null::text, null::text, x.amount_minor, x.currency, x.frequency, x.next_occurrence_date,
			x.status, x.status <> 'ended' from recurring_rules x where x.user_id = $1 and x.group_id is null
			and x.kind in ('expense','income','transfer') and not exists (select 1 from bills b where b.recurring_rule_id = x.id)` + filter
		if pick {
			q += ` and x.status <> 'ended' order by x.name`
		}
	case SrcOwnedItem:
		q = `select x.id, x.name, x.room, null::text, null::text, null::bigint, null::text, null::text, null::date, x.status,
			x.status in ('owned','lent','in_repair') from owned_items x where x.user_id = $1` + filter
		if pick {
			q += ` and x.status in ('owned','lent','in_repair') order by x.name`
		}
	default:
		return nil, nil
	}
	if pick {
		q += ` limit 500`
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyMapLive{}
	for rows.Next() {
		var r MoneyMapLive
		var amount *int64
		var cur *string
		var next *time.Time
		var status string
		if err := rows.Scan(&r.ID, &r.Name, &r.Detail, &r.AccountType, &r.LastDigits, &amount, &cur, &r.Frequency, &next, &status,
			&r.Available); err != nil {
			return nil, err
		}
		r.Kind, r.Status, r.NextDate = kind, &status, dateStrP(next)
		if amount != nil && cur != nil {
			m := apitypes.M(*amount, *cur)
			r.Amount = &m
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ious returns the caller's open IOUs as live records: owed to me, or
// what I owe (informal debts in Loans and liabilities).
func (s *Service) ious(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (owed, owe []MoneyMapLive, err error) {
	owed, owe = []MoneyMapLive{}, []MoneyMapLive{}
	if s.Sources.OpenIOUs == nil {
		return owed, owe, nil
	}
	list, err := s.Sources.OpenIOUs(ctx, tx, uid)
	if err != nil {
		return nil, nil, err
	}
	for _, x := range list {
		amt := x.Remaining
		r := MoneyMapLive{Kind: "iou", ID: x.ID, Available: true, Name: x.PersonName, Amount: &amt, NextDate: dateStrP(x.PromiseDate),
			Status: ptr("open")}
		if x.OwedToMe {
			r.Direction = ptr("owed_to_me")
			owed = append(owed, r)
		} else {
			r.Direction = ptr("i_owe")
			owe = append(owe, r)
		}
	}
	return owed, owe, nil
}

// loans returns the caller's open loans (Loans & EMI Planner) as live
// records: the lender label, type, what the schedule says is owed and the
// next EMI date. No loan or account number is read (the 4-character
// reference stays in Loans).
func (s *Service) loans(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]MoneyMapLive, error) {
	out := []MoneyMapLive{}
	if s.Sources.OpenLoans == nil {
		return out, nil
	}
	list, err := s.Sources.OpenLoans(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		amt, typ, status := x.Outstanding, x.LoanType, "active"
		if x.Paused {
			status = "paused"
		}
		out = append(out, MoneyMapLive{Kind: SrcLoan, ID: x.ID, Available: true, Name: x.Label, LoanType: &typ, Amount: &amt,
			Frequency: ptr("monthly"), NextDate: dateStrP(x.NextDueOn), Status: &status})
	}
	return out, nil
}

// holdings returns the caller's active holdings (Investments & Net Worth)
// as live records: the label, the institution label, the type, the latest
// value with its date (or the net invested amount, "at cost") and a
// deposit's maturity date. No account or folio reference is read (the
// last 4 characters stay in Investments).
func (s *Service) holdings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]MoneyMapLive, error) {
	out := []MoneyMapLive{}
	if s.Sources.OpenHoldings == nil {
		return out, nil
	}
	list, err := s.Sources.OpenHoldings(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		amt, typ, basis := x.Value, x.HoldingType, "recorded"
		if x.AtCost {
			basis = "cost"
		}
		r := MoneyMapLive{Kind: SrcHolding, ID: x.ID, Available: true, Name: x.Label, HoldingType: &typ, Amount: &amt, ValueBasis: &basis,
			MaturesOn: dateStrP(x.MaturesOn), Status: ptr("active")}
		if x.Institution != nil && *x.Institution != "" {
			d := *x.Institution
			r.Detail = &d
		}
		if !x.AtCost {
			r.ValueAsOf, r.ValueStale = dateStrP(x.ValueAsOf), x.Stale
		}
		out = append(out, r)
	}
	return out, nil
}

// policies returns the caller's policies that have not ended (Insurance
// Tracker) as live records: the label, the kind and the insurer label.
// Nothing else is read: the policy number's last 4 characters, the
// nominees, the agent and notes stay in Insurance.
func (s *Service) policies(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]MoneyMapLive, error) {
	out := []MoneyMapLive{}
	if s.Sources.OpenPolicies == nil {
		return out, nil
	}
	list, err := s.Sources.OpenPolicies(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		kind, status := x.PolicyKind, x.Status
		r := MoneyMapLive{Kind: SrcPolicy, ID: x.ID, Available: true, Name: x.Label, PolicyKind: &kind, Status: &status}
		if x.Insurer != nil && *x.Insurer != "" {
			d := *x.Insurer
			r.Detail = &d
		}
		out = append(out, r)
	}
	return out, nil
}

// automatic lists a section's live records that need no entry: policies
// that have not ended (insurance), active holdings (investments), open
// IOUs owed to the owner (owed_to_me), and informal debts and open loans
// (liabilities).
func (s *Service) automatic(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string][]MoneyMapLive, error) {
	owed, owe, err := s.ious(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	ls, err := s.loans(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	hs, err := s.holdings(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	ps, err := s.policies(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	return map[string][]MoneyMapLive{mm.SecInsurance: ps, mm.SecInvestments: hs, mm.SecOwedToMe: owed, mm.SecLiabilities: append(ls, owe...)}, nil
}

// MoneyMapSourceOption is a Montra record a section can pull ("Include
// these 4 accounts?").
type MoneyMapSourceOption struct {
	Record  MoneyMapLive `json:"record"`
	EntryID *uuid.UUID   `json:"entry_id,omitempty" doc:"Set when it is already in this section"`
}

// Sources lists what a section can pull from Montra.
func (s *Service) SourcesFor(ctx context.Context, section string) ([]MoneyMapSourceOption, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []MoneyMapSourceOption{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadMap(ctx, tx, uid, false); err != nil {
			return err
		}
		included := map[sourceKey]uuid.UUID{}
		rows, err := tx.Query(ctx, `select id, source_type, source_id from money_map_entries where user_id = $1 and section = $2
			and source_id is not null`, uid, section)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, sid uuid.UUID
			var st string
			if err := rows.Scan(&id, &st, &sid); err != nil {
				rows.Close()
				return err
			}
			included[sourceKey{st, sid}] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, kind := range sectionSources[section] {
			recs, err := queryLive(ctx, tx, uid, kind, nil, true, section == mm.SecLiabilities)
			if err != nil {
				return err
			}
			for _, r := range recs {
				o := MoneyMapSourceOption{Record: r}
				if id, ok := included[sourceKey{kind, r.ID}]; ok {
					v := id
					o.EntryID = &v
				}
				out = append(out, o)
			}
		}
		return nil
	})
	return out, err
}
