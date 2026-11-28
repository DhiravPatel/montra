package automation

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	auto "montra/backend/internal/domain/automation"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// previewLimit is the most transactions a preview lists.
const previewLimit = 200

// scanBatch is how many transactions a preview or run reads at a time.
const scanBatch = 500

// dateRange resolves from/to in the person's time zone: by default the
// last 90 days ending today. The end may not be after today.
func dateRange(loc *time.Location, now time.Time, from, to string) (time.Time, time.Time, error) {
	l := now.In(loc)
	today := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	end := today
	if to != "" {
		d, err := time.Parse("2006-01-02", to)
		if err != nil {
			return end, end, apperr.FieldError("body.to", "Enter a date as YYYY-MM-DD.")
		}
		end = d
	}
	if end.After(today) {
		return end, end, apperr.FieldError("body.to", "Choose a date that is not after today.")
	}
	start := end.AddDate(0, 0, -(auto.PreviewDays - 1))
	if from != "" {
		d, err := time.Parse("2006-01-02", from)
		if err != nil {
			return start, end, apperr.FieldError("body.from", "Enter a date as YYYY-MM-DD.")
		}
		start = d
	}
	if start.After(end) {
		return start, end, apperr.FieldError("body.from", "The start must not be after the end.")
	}
	return start, end, nil
}

// rangeWhere selects a rule's transactions in a range ($2 sources, $3 from,
// $4 to).
const rangeWhere = `t.source = any($2) and t.local_date between $3 and $4`

// countRange counts the transactions a run over the range would read,
// refusing more than 50,000 (apply_range_too_large: narrow the range).
func countRange(ctx context.Context, tx pgx.Tx, uid uuid.UUID, sources []string, from, to time.Time) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from transactions t where t.user_id = $1 and t.deleted_at is null
		and t.type in ('expense','income','refund','reimbursement') and `+rangeWhere, uid, sources, from, to).Scan(&n); err != nil {
		return 0, err
	}
	if n > caps.AutomationApplyTransactions {
		return n, apperr.Rule("apply_range_too_large", "This date range has more than 50,000 transactions. Choose a shorter range.",
			map[string]string{"limit": strconv.Itoa(caps.AutomationApplyTransactions), "count": strconv.Itoa(n)})
	}
	return n, nil
}

// planOne plans a rule on one loaded transaction exactly as an apply does:
// conditions first, then the extra state the actions need, then the plan.
func (s *Service) planOne(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r auto.Rule, t *auto.Txn, env auto.Env) (auto.Outcome, error) {
	if !r.Matches(t) {
		return auto.Outcome{}, nil
	}
	if err := s.hydrate(ctx, tx, uid, t, r.NeedsReimbursable(), r.NeedsEnvelope()); err != nil {
		return auto.Outcome{}, err
	}
	return auto.Plan(r.Definition, t, env), nil
}

// Preview shows exactly what applying a rule (saved or draft) to past
// transactions in a range would change, without changing anything.
func (s *Service) Preview(ctx context.Context, in AutomationPreviewInput) (*AutomationPreviewDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if (in.RuleID == nil) == (in.Rule == nil) {
		return nil, apperr.FieldError("body.rule_id", "Send either a saved rule's rule_id or a draft rule.")
	}
	var draft *auto.Definition
	if in.Rule != nil {
		d, err := definition("body.rule.", in.Rule.MatchMode, in.Rule.Conditions, in.Rule.Actions, in.Rule.Sources, in.Rule.RunOnEdit,
			in.Rule.OverwriteManual)
		if err != nil {
			return nil, err
		}
		draft = &d
	}
	out := &AutomationPreviewDTO{Items: []AutomationPreviewItemDTO{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var r auto.Rule
		if draft != nil {
			if err := s.checkRefs(ctx, tx, uid, "body.rule.", *draft); err != nil {
				return err
			}
			r = auto.Rule{Name: in.Rule.Name, Definition: *draft}
		} else {
			stored, err := getStored(ctx, tx, uid, *in.RuleID, false)
			if err != nil {
				return err
			}
			r = auto.Rule{ID: stored.ID, Version: stored.Version, Name: stored.Name, Definition: stored.Def}
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		from, to, err := dateRange(u.Loc, s.now(), in.From, in.To)
		if err != nil {
			return err
		}
		out.From, out.To = localDate(from), localDate(to)
		if out.Scanned, err = countRange(ctx, tx, uid, r.Sources, from, to); err != nil {
			return err
		}
		env, err := s.loadEnv(ctx, tx, uid, []auto.Rule{r}, true)
		if err != nil {
			return err
		}
		type hit struct {
			row txRow
			o   auto.Outcome
		}
		var hits []hit
		var curDate *time.Time
		var curID *uuid.UUID
		for {
			rows, err := loadTxns(ctx, tx, uid, rangeWhere+` and ($5::date is null or (t.local_date, t.id) < ($5::date, $6::uuid))
				order by t.local_date desc, t.id desc limit `+strconv.Itoa(scanBatch), r.Sources, from, to, curDate, curID)
			if err != nil {
				return err
			}
			for i := range rows {
				x := rows[i]
				o, err := s.planOne(ctx, tx, uid, r, &x.t, env)
				if err != nil {
					return err
				}
				if !o.Matched {
					continue
				}
				out.Matched++
				if o.Changed() {
					out.Changed++
				}
				out.Changes += len(o.Changes)
				for _, e := range o.Effects {
					if e.Kind == auto.ActProposeGroup {
						out.Proposals++
					}
				}
				if len(hits) < previewLimit {
					hits = append(hits, hit{row: rows[i], o: o})
				} else {
					out.Truncated = true
				}
			}
			if len(rows) < scanBatch {
				break
			}
			last := rows[len(rows)-1].t
			curDate, curID = &last.LocalDate, &last.ID
		}
		refs := newRefSet()
		for _, h := range hits {
			refs.addOutcome(h.o)
		}
		n, err := s.loadNames(ctx, tx, uid, refs)
		if err != nil {
			return err
		}
		for _, h := range hits {
			item := AutomationPreviewItemDTO{Transaction: txRef(h.row), Changes: changeDTOs(h.o.Changes, n), Effects: effectDTOs(h.o.Effects, n),
				Skipped: skipDTOs(h.o.Skips)}
			out.Items = append(out.Items, item)
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func (r refSet) addOutcome(o auto.Outcome) {
	for _, c := range o.Changes {
		r.addChange(c)
	}
	for _, e := range o.Effects {
		r.add("group", e.GroupID)
	}
}

func (r refSet) addChange(c auto.Change) {
	switch c.Field {
	case auto.ChangeCategory:
		r.add("category", c.Old.ID)
		r.add("category", c.New.ID)
	case auto.ChangeMerchant:
		r.add("merchant", c.Old.ID)
		r.add("merchant", c.New.ID)
	case auto.ChangeEnvelope:
		r.add("envelope", c.Old.ID)
		r.add("envelope", c.New.ID)
	case auto.ChangeTag:
		r.add("tag", c.TagID)
	}
}

func txRef(x txRow) AutomationTransactionRefDTO {
	return AutomationTransactionRefDTO{ID: x.t.ID, Type: x.t.Type, Amount: apitypes.M(x.t.Amount, x.t.Currency), LocalDate: localDate(x.t.LocalDate),
		Description: x.desc, AccountID: x.t.AccountID, AccountName: x.accountName}
}

func boolPtr(b bool) *bool { return &b }

// valueDTO shows one side of a change.
func valueDTO(field string, v auto.Value, n names) AutomationValueDTO {
	switch field {
	case auto.ChangeCategory, auto.ChangeMerchant:
		out := AutomationValueDTO{ID: v.ID}
		if v.ID != nil {
			out.Name = n.name(field, *v.ID)
		}
		return out
	case auto.ChangeTag:
		return AutomationValueDTO{Present: boolPtr(v.Present)}
	case auto.ChangeNotes:
		return AutomationValueDTO{Text: v.Text}
	case auto.ChangeReimbursable:
		out := AutomationValueDTO{Marked: boolPtr(v.Marked)}
		if v.Marked {
			p := v.Payer
			out.Payer = &p
		}
		return out
	case auto.ChangeEnvelope:
		out := AutomationValueDTO{Explicit: boolPtr(v.Explicit), ID: v.ID}
		if v.ID != nil {
			out.Name = n.name("envelope", *v.ID)
		}
		return out
	}
	return AutomationValueDTO{}
}

func changeDTO(c auto.Change, n names) AutomationChangeDTO {
	d := AutomationChangeDTO{Field: c.Field, TagID: c.TagID, From: valueDTO(c.Field, c.Old, n), To: valueDTO(c.Field, c.New, n)}
	if c.TagID != nil {
		d.TagName = n.name("tag", *c.TagID)
	}
	return d
}

func changeDTOs(cs []auto.Change, n names) []AutomationChangeDTO {
	out := make([]AutomationChangeDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, changeDTO(c, n))
	}
	return out
}

func effectDTOs(es []auto.Effect, n names) []AutomationEffectDTO {
	out := make([]AutomationEffectDTO, 0, len(es))
	for _, e := range es {
		d := AutomationEffectDTO{Kind: e.Kind, GroupID: e.GroupID}
		if e.GroupID != nil {
			d.GroupName = n.name("group", *e.GroupID)
		}
		out = append(out, d)
	}
	return out
}

func skipDTOs(ss []auto.Skip) []AutomationSkipDTO {
	out := make([]AutomationSkipDTO, 0, len(ss))
	for _, s := range ss {
		out = append(out, AutomationSkipDTO{Action: s.Kind, Reason: s.Reason, TagID: s.TagID})
	}
	return out
}
