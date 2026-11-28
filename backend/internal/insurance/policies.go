package insurance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/inscalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// InsurancePolicyInput adds a policy (idempotent).
type InsurancePolicyInput struct {
	Kind          string     `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	Label         string     `json:"label" maxLength:"200" doc:"A label only. A policy number (8 or more digits) answers 422 masked_only"`
	InsurerLabel  string     `json:"insurer_label,omitempty" maxLength:"200" doc:"The insurer, as a label"`
	RefLast4      string     `json:"ref_last4,omitempty" maxLength:"40" doc:"At most the last 4 letters or digits of the policy number. Anything longer answers 422 masked_only: Montra never stores the full number"`
	Currency      string     `json:"currency" minLength:"3" maxLength:"3" doc:"The currency of the cover and the premium"`
	CoveredPeople []string   `json:"covered_people,omitempty" maxItems:"10" doc:"Who is covered (labels, each up to 80 characters)"`
	Nominees      []string   `json:"nominees,omitempty" maxItems:"10" doc:"Nominees (labels, each up to 80 characters)"`
	AgentLabel    string     `json:"agent_label,omitempty" maxLength:"200" doc:"Agent or helpline (a label)"`
	AgentPhone    string     `json:"agent_phone,omitempty" maxLength:"40" doc:"+ and the country code, 10 digits, a short helpline number or a toll-free 1800 number (422 invalid_phone otherwise)"`
	Notes         string     `json:"notes,omitempty" maxLength:"2000"`
	TopUpNote     string     `json:"top_up_note,omitempty" maxLength:"600" doc:"Health only: the top-up, as text"`
	RoomRentNote  string     `json:"room_rent_note,omitempty" maxLength:"600" doc:"Health only: the room-rent limit, as text"`
	OwnedItemID   *uuid.UUID `json:"owned_item_id,omitempty" doc:"Motor only: one of your Things I Own items (the vehicle)"`
	StartOn       string     `json:"start_on" doc:"YYYY-MM-DD"`
	EndOn         string     `json:"end_on,omitempty" doc:"YYYY-MM-DD; leave out for a policy with no end date (it never ends)"`
	Cover         string     `json:"cover,omitempty" doc:"Cover amount (sum insured) as a decimal string"`
	Premium       string     `json:"premium,omitempty" doc:"Premium amount as a decimal string; leave out when you pay no premium yourself"`
	Frequency     string     `json:"frequency,omitempty" enum:"once,monthly,quarterly,half_yearly,yearly," doc:"Required with premium"`
	FirstDueOn    string     `json:"first_due_on,omitempty" doc:"YYYY-MM-DD: the first premium date (default start_on). It must fall before end_on"`
	GraceDays     *int       `json:"grace_days,omitempty" minimum:"0" maximum:"365" doc:"Days after a due date before the policy counts as lapsed (default 30)"`
}

// InsurancePolicyPatch edits a policy (versioned). Omitted fields stay as
// they are; an empty string clears an optional text, date or amount; a
// list replaces the whole list. The kind and the currency cannot change.
type InsurancePolicyPatch struct {
	Version       int32    `json:"version"`
	Label         *string  `json:"label,omitempty" maxLength:"200"`
	InsurerLabel  *string  `json:"insurer_label,omitempty" maxLength:"200"`
	RefLast4      *string  `json:"ref_last4,omitempty" maxLength:"40"`
	CoveredPeople []string `json:"covered_people,omitempty" maxItems:"10" doc:"Replaces the list ([] empties it)"`
	Nominees      []string `json:"nominees,omitempty" maxItems:"10" doc:"Replaces the list ([] empties it)"`
	AgentLabel    *string  `json:"agent_label,omitempty" maxLength:"200"`
	AgentPhone    *string  `json:"agent_phone,omitempty" maxLength:"40"`
	Notes         *string  `json:"notes,omitempty" maxLength:"2000"`
	TopUpNote     *string  `json:"top_up_note,omitempty" maxLength:"600"`
	RoomRentNote  *string  `json:"room_rent_note,omitempty" maxLength:"600"`
	OwnedItemID   *string  `json:"owned_item_id,omitempty" doc:"Motor: a Things I Own item ID, or \"\" to unlink"`
	StartOn       *string  `json:"start_on,omitempty"`
	EndOn         *string  `json:"end_on,omitempty" doc:"\"\" removes the end date"`
	Cover         *string  `json:"cover,omitempty" doc:"\"\" removes the cover amount"`
	Premium       *string  `json:"premium,omitempty" doc:"\"\" removes the premium schedule (payments stay as history)"`
	Frequency     *string  `json:"frequency,omitempty" enum:"once,monthly,quarterly,half_yearly,yearly" doc:"Changing it keeps paid history and rebuilds the dues from the next premium date"`
	NextDueOn     *string  `json:"next_due_on,omitempty" doc:"The next premium date: the schedule runs from it. Required when the frequency changes and no premium is waiting (422 next_due_required)"`
	GraceDays     *int     `json:"grace_days,omitempty" minimum:"0" maximum:"365"`
}

func (in *InsurancePolicyPatch) touchesTerm() bool {
	return in.StartOn != nil || in.EndOn != nil || in.Cover != nil || in.Premium != nil || in.Frequency != nil || in.NextDueOn != nil ||
		in.GraceDays != nil
}

// InsurancePolicyVersionInput carries the version for state changes.
type InsurancePolicyVersionInput struct {
	Version int32 `json:"version"`
}

// InsurancePolicyEndInput records how a policy ended.
type InsurancePolicyEndInput struct {
	Version int32  `json:"version"`
	Status  string `json:"status" enum:"matured,surrendered,claimed_out,closed"`
	Date    string `json:"date" doc:"YYYY-MM-DD, from the first term's start to today"`
}

// InsurancePolicyRenewInput starts the next term of a yearly-renewed
// policy (R3).
type InsurancePolicyRenewInput struct {
	Version    int32  `json:"version"`
	StartOn    string `json:"start_on" doc:"YYYY-MM-DD, on or after the current term's end date"`
	EndOn      string `json:"end_on" doc:"YYYY-MM-DD"`
	Cover      string `json:"cover,omitempty"`
	Premium    string `json:"premium,omitempty"`
	Frequency  string `json:"frequency,omitempty" enum:"once,monthly,quarterly,half_yearly,yearly,"`
	FirstDueOn string `json:"first_due_on,omitempty" doc:"Default start_on"`
	GraceDays  *int   `json:"grace_days,omitempty" minimum:"0" maximum:"365" doc:"Default: the current term's grace days"`
}

var (
	minDate = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	maxDate = time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
)

func dateField(field, s string) (time.Time, error) {
	d, err := parseDate(field, s)
	if err != nil {
		return d, err
	}
	if d.Before(minDate) || d.After(maxDate) {
		return d, apperr.FieldError(field, "Choose a date between 1900 and 2200.")
	}
	return d, nil
}

func errPolicyEnded() error {
	return apperr.ConflictCode("policy_ended", "This policy has ended. Reopen it before changing its terms or premiums.", nil)
}

// checkTerm validates a term as a whole: the end is not before the start
// and the first premium falls before the end date.
func checkTerm(t *term, dueField string) error {
	if t.EndOn != nil && t.EndOn.Before(t.StartOn) {
		return apperr.FieldError("body.end_on", "The end date must be on or after the start date.")
	}
	if (t.Premium == nil) != (t.Frequency == nil) || (t.Premium == nil) != (t.FirstDue == nil) {
		return apperr.FieldError("body.frequency", "Enter the premium, how often it is paid and its first date together.")
	}
	if t.hasPremium() && !inscalc.InTerm(*t.FirstDue, t.EndOn) {
		return apperr.FieldCode(dueField, "premium_after_end", "The premium date must fall before the end date.", nil)
	}
	return nil
}

// termFromInput builds a term from the create or renew fields.
func termFromInput(cur, start, end, cover, premium, freq, firstDue string, grace *int, defaultGrace int) (term, error) {
	t := term{GraceDays: int16(defaultGrace)}
	var err error
	if t.StartOn, err = dateField("body.start_on", start); err != nil {
		return t, err
	}
	if end != "" {
		e, err := dateField("body.end_on", end)
		if err != nil {
			return t, err
		}
		t.EndOn = &e
	}
	if cover != "" {
		c, err := amount("body.cover", cover, cur)
		if err != nil {
			return t, err
		}
		t.Cover = &c
	}
	if grace != nil {
		if *grace < 0 || *grace > inscalc.MaxGraceDays {
			return t, apperr.FieldError("body.grace_days", "Grace days must be between 0 and 365.")
		}
		t.GraceDays = int16(*grace)
	}
	if premium == "" {
		if freq != "" || firstDue != "" {
			return t, apperr.FieldError("body.premium", "Enter the premium amount.")
		}
		return t, checkTerm(&t, "body.first_due_on")
	}
	p, err := amount("body.premium", premium, cur)
	if err != nil {
		return t, err
	}
	if !inscalc.ValidFrequency(freq) {
		return t, apperr.FieldError("body.frequency", "Choose how often the premium is paid.")
	}
	due := t.StartOn
	if firstDue != "" {
		if due, err = dateField("body.first_due_on", firstDue); err != nil {
			return t, err
		}
	}
	t.Premium, t.Frequency, t.FirstDue = &p, &freq, &due
	return t, checkTerm(&t, "body.first_due_on")
}

// checkVehicle validates a motor policy's Things I Own item: one of the
// caller's items (anyone else's is "not found").
func checkVehicle(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from owned_items where id = $1 and user_id = $2)`, id, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.FieldError("body.owned_item_id", "Choose one of your items in Things I Own.")
	}
	return nil
}

func insertTerm(ctx context.Context, tx pgx.Tx, uid, policyID uuid.UUID, t *term) error {
	_, err := tx.Exec(ctx, `insert into insurance_policy_terms (policy_id, user_id, term_no, start_on, end_on, cover_minor, premium_minor, frequency,
		first_due_on, grace_days) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, policyID, uid, t.TermNo, t.StartOn, t.EndOn, t.Cover, t.Premium,
		t.Frequency, t.FirstDue, t.GraceDays)
	return err
}

// Create adds a policy with its first term (idempotent).
func (s *Service) Create(ctx context.Context, key string, in InsurancePolicyInput) (*InsurancePolicyDetail, bool, error) {
	if !kinds[in.Kind] {
		return nil, false, apperr.FieldError("body.kind", "Choose a kind of policy.")
	}
	if _, err := amount("body.currency", "1", in.Currency); err != nil {
		return nil, false, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	p := &policy{Kind: in.Kind, Currency: in.Currency, Status: StatusActive, CurrentTerm: 1, OwnedItemID: in.OwnedItemID}
	lbl, err := labelText("body.label", in.Label, 120)
	if err != nil {
		return nil, false, err
	}
	if lbl == nil {
		return nil, false, apperr.FieldError("body.label", "Enter a label.")
	}
	p.Label = *lbl
	if p.Insurer, err = labelText("body.insurer_label", in.InsurerLabel, 120); err != nil {
		return nil, false, err
	}
	if p.RefLast4, err = refLast4("body.ref_last4", in.RefLast4); err != nil {
		return nil, false, err
	}
	if p.Covered, err = labelList("body.covered_people", in.CoveredPeople); err != nil {
		return nil, false, err
	}
	if p.Nominees, err = labelList("body.nominees", in.Nominees); err != nil {
		return nil, false, err
	}
	if p.AgentLabel, err = labelText("body.agent_label", in.AgentLabel, 120); err != nil {
		return nil, false, err
	}
	if p.AgentPhone, err = phoneField("body.agent_phone", in.AgentPhone); err != nil {
		return nil, false, err
	}
	if p.Notes, err = cleanText("body.notes", in.Notes, 1000); err != nil {
		return nil, false, err
	}
	if p.TopUp, err = cleanText("body.top_up_note", in.TopUpNote, 300); err != nil {
		return nil, false, err
	}
	if p.RoomRent, err = cleanText("body.room_rent_note", in.RoomRentNote, 300); err != nil {
		return nil, false, err
	}
	if in.Kind != KindHealth && (p.TopUp != nil || p.RoomRent != nil) {
		return nil, false, apperr.FieldError("body.top_up_note", "Top-up and room-rent notes are for health policies.")
	}
	if in.Kind != KindMotor && in.OwnedItemID != nil {
		return nil, false, apperr.FieldError("body.owned_item_id", "Only a motor policy links to a vehicle.")
	}
	if p.Term, err = termFromInput(in.Currency, in.StartOn, in.EndOn, in.Cover, in.Premium, in.Frequency, in.FirstDueOn, in.GraceDays,
		defaultGraceDays); err != nil {
		return nil, false, err
	}
	p.Term.TermNo = 1
	return idemDetail(ctx, s, key, "insurance.policies.create", in, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		if err := checkPolicyCap(ctx, tx, uid); err != nil {
			return uuid.Nil, err
		}
		if p.OwnedItemID != nil {
			if err := checkVehicle(ctx, tx, uid, *p.OwnedItemID); err != nil {
				return uuid.Nil, err
			}
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `insert into insurance_policies (user_id, kind, label, insurer_label, ref_last4, currency, covered_people, nominees,
			agent_label, agent_phone, notes, top_up_note, room_rent_note, owned_item_id)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) returning id`, uid, p.Kind, p.Label, p.Insurer, p.RefLast4, p.Currency,
			p.Covered, p.Nominees, p.AgentLabel, p.AgentPhone, p.Notes, p.TopUp, p.RoomRent, p.OwnedItemID).Scan(&id); err != nil {
			return uuid.Nil, err
		}
		if err := insertTerm(ctx, tx, uid, id, &p.Term); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "insurance_policy", id, "created", map[string]any{"kind": p.Kind, "currency": p.Currency})
	})
}

// Get returns one policy with its schedule, payments, terms, claims and
// documents.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*InsurancePolicyDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsurancePolicyDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) detailInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*InsurancePolicyDetail, error) {
	p, err := loadPolicy(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	pays, err := loadPayments(ctx, tx, uid, []uuid.UUID{id}, false)
	if err != nil {
		return nil, err
	}
	v := viewOf(p, pays[id], today)
	out := &InsurancePolicyDetail{Policy: v.dto(today), AgentLabel: p.AgentLabel, AgentPhone: p.AgentPhone, Notes: p.Notes, TopUpNote: p.TopUp,
		RoomRentNote: p.RoomRent, ReinstatedOn: dateStrP(p.ReinstatedOn), Schedule: v.dues(today), Payments: []InsurancePremiumPayment{},
		Terms: []InsurancePolicyTerm{}, Disclaimer: disclaimer}
	list := pays[id]
	for i := range list {
		out.Payments = append(out.Payments, paymentDTO(p, &list[i]))
	}
	rows, err := tx.Query(ctx, `select term_no, start_on, end_on, cover_minor, premium_minor, frequency, first_due_on, grace_days
		from insurance_policy_terms where policy_id = $1 and user_id = $2 order by term_no`, id, uid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t term
		if err := rows.Scan(&t.TermNo, &t.StartOn, &t.EndOn, &t.Cover, &t.Premium, &t.Frequency, &t.FirstDue, &t.GraceDays); err != nil {
			rows.Close()
			return nil, err
		}
		out.Terms = append(out.Terms, termDTO(&t, p.Currency, t.TermNo == p.CurrentTerm))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out.Claims, err = loadClaims(ctx, tx, uid, p); err != nil {
		return nil, err
	}
	if out.Documents, err = loadDocuments(ctx, tx, uid, "insurance_policy_documents", "policy_id", []uuid.UUID{id}); err != nil {
		return nil, err
	}
	open := v.open()
	out.Actions = InsurancePolicyActions{Edit: true, EditTerms: open, PayPremium: open && p.Term.hasPremium(),
		Reinstate: open && v.Status == inscalc.StatusLapsed, Renew: open && Renewable(p.Kind) && p.CurrentTerm < 200, End: open, Reopen: !open,
		AddClaim: true, Delete: true}
	if out.Actions.Renew && p.Term.EndOn != nil {
		start, end := inscalc.RenewalDefaults(*p.Term.EndOn)
		out.RenewalDefaults = &InsuranceRenewalDefaults{StartOn: dateStr(start), EndOn: dateStr(end)}
	}
	return out, nil
}

// InsurancePolicyListFilter filters the policies list.
type InsurancePolicyListFilter struct {
	Status string `query:"status" enum:"open,ended,all," doc:"open (default): active, in grace or lapsed; ended: matured, surrendered, claimed out or closed; all"`
	Kind   string `query:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other,"`
}

// loadViews reads policies with today's view of each.
func (s *Service) loadViews(ctx context.Context, tx pgx.Tx, uid uuid.UUID, where string, args ...any) ([]*view, time.Time, error) {
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, today, err
	}
	ps, err := loadPolicies(ctx, tx, uid, where, args...)
	if err != nil {
		return nil, today, err
	}
	ids := make([]uuid.UUID, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	pays, err := loadPayments(ctx, tx, uid, ids, true)
	if err != nil {
		return nil, today, err
	}
	out := make([]*view, 0, len(ps))
	for _, p := range ps {
		out = append(out, viewOf(p, pays[p.ID], today))
	}
	return out, today, nil
}

// List returns the caller's policies: lapsed first, then in grace, then
// by next premium date; ended ones last.
func (s *Service) List(ctx context.Context, f InsurancePolicyListFilter) ([]InsurancePolicy, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	where := `p.status = 'active'`
	switch f.Status {
	case "ended":
		where = `p.status <> 'active'`
	case "all":
		where = `true`
	}
	out := []InsurancePolicy{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		vs, today, err := s.loadViews(ctx, tx, uid, where+` and ($2 = '' or p.kind = $2)`, f.Kind)
		if err != nil {
			return err
		}
		sortPolicies(vs)
		for _, v := range vs {
			out = append(out, v.dto(today))
		}
		return nil
	})
	return out, database.MapError(err)
}

// mutate runs a versioned change to one policy and returns its detail.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, p *policy) error) (
	*InsurancePolicyDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsurancePolicyDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPolicy(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if p.Version != version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, p); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// currentView computes a locked policy's view (its live payments, today).
func (s *Service) currentView(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p *policy) (*view, time.Time, error) {
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, today, err
	}
	pays, err := loadPayments(ctx, tx, uid, []uuid.UUID{p.ID}, true)
	if err != nil {
		return nil, today, err
	}
	return viewOf(p, pays[p.ID], today), today, nil
}

// applyTermPatch changes the current term from a patch. Changing the
// frequency (or giving next_due_on) re-anchors the schedule at the next
// premium date: payments already made stay as history and the dues after
// them are rebuilt.
func (s *Service) applyTermPatch(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p *policy, in InsurancePolicyPatch) error {
	if p.Status != StatusActive {
		return errPolicyEnded()
	}
	t := p.Term
	var err error
	if in.StartOn != nil {
		if t.StartOn, err = dateField("body.start_on", *in.StartOn); err != nil {
			return err
		}
	}
	if in.EndOn != nil {
		t.EndOn = nil
		if *in.EndOn != "" {
			e, err := dateField("body.end_on", *in.EndOn)
			if err != nil {
				return err
			}
			t.EndOn = &e
		}
	}
	if in.Cover != nil {
		t.Cover = nil
		if *in.Cover != "" {
			c, err := amount("body.cover", *in.Cover, p.Currency)
			if err != nil {
				return err
			}
			t.Cover = &c
		}
	}
	if in.GraceDays != nil {
		if *in.GraceDays < 0 || *in.GraceDays > inscalc.MaxGraceDays {
			return apperr.FieldError("body.grace_days", "Grace days must be between 0 and 365.")
		}
		t.GraceDays = int16(*in.GraceDays)
	}
	clearing := in.Premium != nil && *in.Premium == ""
	switch {
	case clearing:
		if (in.Frequency != nil && *in.Frequency != "") || (in.NextDueOn != nil && *in.NextDueOn != "") {
			return apperr.FieldError("body.premium", "Enter the premium amount.")
		}
		t.Premium, t.Frequency, t.FirstDue = nil, nil, nil
	default:
		if in.Premium != nil {
			a, err := amount("body.premium", *in.Premium, p.Currency)
			if err != nil {
				return err
			}
			t.Premium = &a
		}
		if t.Premium == nil {
			if in.Frequency != nil || in.NextDueOn != nil {
				return apperr.FieldError("body.premium", "Enter the premium amount.")
			}
			break
		}
		oldFreq := p.Term.Frequency
		if in.Frequency != nil {
			if !inscalc.ValidFrequency(*in.Frequency) {
				return apperr.FieldError("body.frequency", "Choose how often the premium is paid.")
			}
			f := *in.Frequency
			t.Frequency = &f
		}
		if t.Frequency == nil {
			return apperr.FieldError("body.frequency", "Choose how often the premium is paid.")
		}
		switch {
		case in.NextDueOn != nil && *in.NextDueOn != "":
			d, err := dateField("body.next_due_on", *in.NextDueOn)
			if err != nil {
				return err
			}
			t.FirstDue = &d
		case oldFreq != nil && *oldFreq != *t.Frequency:
			// Rebuild from the premium that is waiting now; with none
			// waiting the person says when the next one is due.
			v, _, err := s.currentView(ctx, tx, uid, p)
			if err != nil {
				return err
			}
			if v.Sched.NextDue == nil {
				return apperr.FieldCode("body.next_due_on", "next_due_required",
					"Enter the next premium date: the new schedule runs from it.", nil)
			}
			d := *v.Sched.NextDue
			t.FirstDue = &d
		case t.FirstDue == nil:
			d := t.StartOn
			t.FirstDue = &d
		}
	}
	if err := checkTerm(&t, "body.next_due_on"); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update insurance_policy_terms set start_on = $3, end_on = $4, cover_minor = $5, premium_minor = $6, frequency = $7,
		first_due_on = $8, grace_days = $9 where policy_id = $1 and term_no = $2`, p.ID, p.CurrentTerm, t.StartOn, t.EndOn, t.Cover, t.Premium,
		t.Frequency, t.FirstDue, t.GraceDays)
	p.Term = t
	return err
}

// Update edits a policy (versioned).
func (s *Service) Update(ctx context.Context, id uuid.UUID, in InsurancePolicyPatch) (*InsurancePolicyDetail, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *policy) error {
		var err error
		if in.Label != nil {
			lbl, err := labelText("body.label", *in.Label, 120)
			if err != nil {
				return err
			}
			if lbl == nil {
				return apperr.FieldError("body.label", "Enter a label.")
			}
			p.Label = *lbl
		}
		if in.InsurerLabel != nil {
			if p.Insurer, err = labelText("body.insurer_label", *in.InsurerLabel, 120); err != nil {
				return err
			}
		}
		if in.RefLast4 != nil {
			if p.RefLast4, err = refLast4("body.ref_last4", *in.RefLast4); err != nil {
				return err
			}
		}
		if in.CoveredPeople != nil {
			if p.Covered, err = labelList("body.covered_people", in.CoveredPeople); err != nil {
				return err
			}
		}
		if in.Nominees != nil {
			if p.Nominees, err = labelList("body.nominees", in.Nominees); err != nil {
				return err
			}
		}
		if in.AgentLabel != nil {
			if p.AgentLabel, err = labelText("body.agent_label", *in.AgentLabel, 120); err != nil {
				return err
			}
		}
		if in.AgentPhone != nil {
			if p.AgentPhone, err = phoneField("body.agent_phone", *in.AgentPhone); err != nil {
				return err
			}
		}
		if in.Notes != nil {
			if p.Notes, err = cleanText("body.notes", *in.Notes, 1000); err != nil {
				return err
			}
		}
		if in.TopUpNote != nil {
			if p.TopUp, err = cleanText("body.top_up_note", *in.TopUpNote, 300); err != nil {
				return err
			}
		}
		if in.RoomRentNote != nil {
			if p.RoomRent, err = cleanText("body.room_rent_note", *in.RoomRentNote, 300); err != nil {
				return err
			}
		}
		if p.Kind != KindHealth && (p.TopUp != nil || p.RoomRent != nil) {
			return apperr.FieldError("body.top_up_note", "Top-up and room-rent notes are for health policies.")
		}
		if in.OwnedItemID != nil {
			if *in.OwnedItemID == "" {
				p.OwnedItemID = nil
			} else {
				if p.Kind != KindMotor {
					return apperr.FieldError("body.owned_item_id", "Only a motor policy links to a vehicle.")
				}
				oid, err := uuid.Parse(*in.OwnedItemID)
				if err != nil {
					return apperr.FieldError("body.owned_item_id", "Choose one of your items in Things I Own.")
				}
				if p.OwnedItemID == nil || *p.OwnedItemID != oid {
					if err := checkVehicle(ctx, tx, uid, oid); err != nil {
						return err
					}
				}
				p.OwnedItemID = &oid
			}
		}
		if in.touchesTerm() {
			if err := s.applyTermPatch(ctx, tx, uid, p, in); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update insurance_policies set label = $2, insurer_label = $3, ref_last4 = $4, covered_people = $5, nominees = $6,
			agent_label = $7, agent_phone = $8, notes = $9, top_up_note = $10, room_rent_note = $11, owned_item_id = $12, version = version + 1
			where id = $1`, p.ID, p.Label, p.Insurer, p.RefLast4, p.Covered, p.Nominees, p.AgentLabel, p.AgentPhone, p.Notes, p.TopUp, p.RoomRent,
			p.OwnedItemID); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", p.ID, "updated", map[string]any{"fields": patchedFields(in)})
	})
}

func patchedFields(in InsurancePolicyPatch) []string {
	out := []string{}
	add := func(set bool, name string) {
		if set {
			out = append(out, name)
		}
	}
	add(in.Label != nil, "label")
	add(in.InsurerLabel != nil, "insurer_label")
	add(in.RefLast4 != nil, "ref_last4")
	add(in.CoveredPeople != nil, "covered_people")
	add(in.Nominees != nil, "nominees")
	add(in.AgentLabel != nil, "agent_label")
	add(in.AgentPhone != nil, "agent_phone")
	add(in.Notes != nil, "notes")
	add(in.TopUpNote != nil, "top_up_note")
	add(in.RoomRentNote != nil, "room_rent_note")
	add(in.OwnedItemID != nil, "owned_item_id")
	add(in.StartOn != nil, "start_on")
	add(in.EndOn != nil, "end_on")
	add(in.Cover != nil, "cover")
	add(in.Premium != nil, "premium")
	add(in.Frequency != nil, "frequency")
	add(in.NextDueOn != nil, "next_due_on")
	add(in.GraceDays != nil, "grace_days")
	return out
}

func errTransition(from, to string) error {
	return apperr.Rule("invalid_status_transition", "A policy cannot move from "+from+" to "+to+".", map[string]string{"from": from, "to": to})
}

// Reinstate brings a lapsed policy back to active (R2): premiums left
// unpaid up to today stop lapsing it (they can still be paid), and the
// next premium drives the status again.
func (s *Service) Reinstate(ctx context.Context, id uuid.UUID, in InsurancePolicyVersionInput) (*InsurancePolicyDetail, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *policy) error {
		v, today, err := s.currentView(ctx, tx, uid, p)
		if err != nil {
			return err
		}
		if v.Status != inscalc.StatusLapsed {
			return errTransition(v.Status, StatusActive)
		}
		if _, err := tx.Exec(ctx, `update insurance_policies set reinstated_on = $2, version = version + 1 where id = $1`, id, today); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, "reinstated", map[string]any{"date": dateStr(today)})
	})
}

// End records that a policy matured, was surrendered, was claimed out or
// was closed (its history stays).
func (s *Service) End(ctx context.Context, id uuid.UUID, in InsurancePolicyEndInput) (*InsurancePolicyDetail, error) {
	if !endStatuses[in.Status] {
		return nil, apperr.FieldError("body.status", "Choose matured, surrendered, claimed out or closed.")
	}
	d, err := dateField("body.date", in.Date)
	if err != nil {
		return nil, err
	}
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *policy) error {
		if p.Status != StatusActive {
			return errTransition(p.Status, in.Status)
		}
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		var first time.Time
		if err := tx.QueryRow(ctx, `select min(start_on) from insurance_policy_terms where policy_id = $1`, id).Scan(&first); err != nil {
			return err
		}
		if d.Before(first) || d.After(today) {
			return apperr.FieldError("body.date", "Choose a date from the policy's start to today.")
		}
		if _, err := tx.Exec(ctx, `update insurance_policies set status = $2, ended_on = $3, version = version + 1 where id = $1`, id, in.Status,
			d); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, in.Status, map[string]any{"date": dateStr(d)})
	})
}

// Reopen undoes a recorded end: the policy is active again and its
// premium schedule decides whether it is in grace or lapsed.
func (s *Service) Reopen(ctx context.Context, id uuid.UUID, in InsurancePolicyVersionInput) (*InsurancePolicyDetail, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *policy) error {
		if p.Status == StatusActive {
			return errTransition(StatusActive, StatusActive)
		}
		if _, err := tx.Exec(ctx, `update insurance_policies set status = 'active', ended_on = null, version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, "reopened", map[string]any{"from": p.Status})
	})
}

// Renew rolls a yearly-renewed policy (health, motor, home, travel) to a
// new term (R3): new dates, premium and cover. The earlier term and its
// payments stay as history; the new term starts with a clean schedule.
func (s *Service) Renew(ctx context.Context, key string, id uuid.UUID, in InsurancePolicyRenewInput) (*InsurancePolicyDetail, bool, error) {
	if in.EndOn == "" {
		return nil, false, apperr.FieldError("body.end_on", "Enter the new term's end date.")
	}
	return idemDetail(ctx, s, key, "insurance.policies.renew", struct {
		ID uuid.UUID
		In InsurancePolicyRenewInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		p, err := loadPolicy(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if p.Version != in.Version {
			return uuid.Nil, apperr.VersionConflict()
		}
		if !Renewable(p.Kind) {
			return uuid.Nil, apperr.Rule("renewal_not_supported", "Only health, motor, home and travel policies are renewed for a new term.",
				map[string]string{"kind": p.Kind})
		}
		if p.Status != StatusActive {
			return uuid.Nil, errPolicyEnded()
		}
		if p.CurrentTerm >= 200 {
			return uuid.Nil, limitReached("insurance_terms", 200, "A policy can have up to 200 terms.")
		}
		t, err := termFromInput(p.Currency, in.StartOn, in.EndOn, in.Cover, in.Premium, in.Frequency, in.FirstDueOn, in.GraceDays,
			int(p.Term.GraceDays))
		if err != nil {
			return uuid.Nil, err
		}
		old := p.Term
		if !t.StartOn.After(old.StartOn) || (old.EndOn != nil && t.StartOn.Before(*old.EndOn)) {
			return uuid.Nil, apperr.FieldCode("body.start_on", "renewal_overlaps_term",
				"The new term must start on or after the day the current term ends.", nil)
		}
		if old.EndOn == nil {
			// The earlier term ends the day before the new one starts.
			end := t.StartOn.AddDate(0, 0, -1)
			if _, err := tx.Exec(ctx, `update insurance_policy_terms set end_on = $3 where policy_id = $1 and term_no = $2`, id, old.TermNo,
				end); err != nil {
				return uuid.Nil, err
			}
		}
		t.TermNo = p.CurrentTerm + 1
		if err := insertTerm(ctx, tx, uid, id, &t); err != nil {
			return uuid.Nil, err
		}
		// A new term starts fresh: an earlier reinstatement belongs to the old one.
		if _, err := tx.Exec(ctx, `update insurance_policies set current_term = $2, reinstated_on = null, version = version + 1 where id = $1`, id,
			t.TermNo); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "insurance_policy", id, "renewed", map[string]any{"term_no": t.TermNo})
	})
}

// Delete removes a policy for good with its terms, payments, claims and
// document links. Linked transactions and the attached files are not
// touched.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := userCtx(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPolicy(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if p.Version != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from insurance_policies where id = $1 and user_id = $2`, id, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, "deleted", map[string]any{"kind": p.Kind})
	}))
}
