package giftregister

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
)

// GiftEventRef identifies an event.
type GiftEventRef struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	EventType string    `json:"event_type" enum:"wedding,engagement,housewarming,birthday,festival,naming_ceremony,condolence,other"`
	EventDate string    `json:"event_date"`
	Side      string    `json:"side" enum:"ours,theirs"`
}

// GiftEvent is an occasion.
type GiftEvent struct {
	ID                 uuid.UUID       `json:"id"`
	RegisterID         uuid.UUID       `json:"register_id"`
	Title              string          `json:"title"`
	EventType          string          `json:"event_type" enum:"wedding,engagement,housewarming,birthday,festival,naming_ceremony,condolence,other"`
	EventDate          string          `json:"event_date"`
	Side               string          `json:"side" enum:"ours,theirs" doc:"ours: you are the host (envelope counting); theirs: another family's event"`
	HostFamily         *GiftFamilyRef  `json:"host_family,omitempty"`
	Notes              *string         `json:"notes,omitempty"`
	Planned            *apitypes.Money `json:"planned,omitempty" doc:"Planned amount (their events); counts against a season budget until a gift given is recorded at the event"`
	SuggestionsEnabled bool            `json:"suggestions_enabled" doc:"Off by default for condolence events"`
	Quiet              bool            `json:"quiet" doc:"Condolence: a quiet style with no celebratory icons"`
	RuleOverride       *GiftRule       `json:"rule_override,omitempty" doc:"This event's own rule (otherwise the register's)"`
	When               string          `json:"when" enum:"upcoming,today,past"`
	DaysFromToday      int             `json:"days_from_today" doc:"Negative for past events (your local date)"`
	GivenCount         int             `json:"given_count" doc:"Gifts given at the event (voided ones are left out)"`
	ReceivedCount      int             `json:"received_count" doc:"Gifts received at the event (voided ones are left out)"`
	AddedBy            GiftAddedBy     `json:"added_by"`
	Version            int32           `json:"version"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type eventRow struct {
	GiftEvent
	date      time.Time
	hostID    *uuid.UUID
	hostName  *string
	hostState *string
	planned   *int64
	plannedC  *string
	ruleKind  *string
	rulePct   *int16
	rounding  *bool
	addedBy   *uuid.UUID
}

const eventCols = `e.id, e.register_id, e.title, e.event_type, e.event_date, e.side, e.host_family_id, hf.name, hf.status, e.notes,
	e.planned_amount_minor, e.planned_currency, e.suggestions_enabled, e.rule_kind, e.rule_percent, e.shagun_rounding, e.added_by_user_id,
	e.version, e.created_at, e.updated_at,
	(select count(*) from gifts g where g.event_id = e.id and g.direction = 'given' and g.voided_at is null),
	(select count(*) from gifts g where g.event_id = e.id and g.direction = 'received' and g.voided_at is null)`

const eventFrom = ` from gift_events e left join gift_families hf on hf.id = e.host_family_id`

func scanEvent(row pgx.Row, today time.Time) (*eventRow, error) {
	var x eventRow
	if err := row.Scan(&x.ID, &x.RegisterID, &x.Title, &x.EventType, &x.date, &x.Side, &x.hostID, &x.hostName, &x.hostState, &x.Notes,
		&x.planned, &x.plannedC, &x.SuggestionsEnabled, &x.ruleKind, &x.rulePct, &x.rounding, &x.addedBy, &x.Version, &x.CreatedAt,
		&x.UpdatedAt, &x.GivenCount, &x.ReceivedCount); err != nil {
		return nil, err
	}
	x.EventDate = dateStr(x.date)
	if x.hostID != nil && x.hostName != nil && x.hostState != nil {
		x.HostFamily = &GiftFamilyRef{ID: *x.hostID, Name: *x.hostName, Status: *x.hostState}
	}
	if x.planned != nil && x.plannedC != nil {
		x.Planned = apitypes.MP(x.planned, *x.plannedC)
	}
	if x.ruleKind != nil {
		r := GiftRule{Kind: *x.ruleKind}
		if x.rulePct != nil {
			r.Percent = int(*x.rulePct)
		}
		if x.rounding != nil {
			r.ShagunRounding = *x.rounding
		}
		x.RuleOverride = &r
	}
	x.Quiet = x.EventType == TypeCondolence
	x.DaysFromToday = int(x.date.Sub(today).Hours() / 24)
	switch {
	case x.DaysFromToday > 0:
		x.When = "upcoming"
	case x.DaysFromToday == 0:
		x.When = "today"
	default:
		x.When = "past"
	}
	return &x, nil
}

func (x *eventRow) dto(p *people) GiftEvent {
	e := x.GiftEvent
	e.AddedBy = p.addedBy(x.addedBy)
	return e
}

// rule is the event's rule: its override, else the register's.
func (x *eventRow) rule(r *register) (giftcalc.Rule, string) {
	if x.ruleKind == nil {
		return r.Rule, "register"
	}
	out := giftcalc.Rule{Kind: *x.ruleKind, Rounding: r.Rule.Rounding}
	if x.rulePct != nil {
		out.Percent = int(*x.rulePct)
	}
	if x.rounding != nil {
		out.Rounding = *x.rounding
	}
	return out, "event"
}

// queryEvents runs an event query (where may use $1.. for args).
func (s *Service) queryEventRows(ctx context.Context, tx pgx.Tx, today time.Time, where string, args ...any) ([]*eventRow, error) {
	rows, err := tx.Query(ctx, `select `+eventCols+eventFrom+` where `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*eventRow
	for rows.Next() {
		x, err := scanEvent(rows, today)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) queryEvents(ctx context.Context, tx pgx.Tx, p *people, today time.Time, where string, args ...any) ([]GiftEvent, error) {
	rows, err := s.queryEventRows(ctx, tx, today, where, args...)
	if err != nil {
		return nil, err
	}
	out := make([]GiftEvent, 0, len(rows))
	for _, x := range rows {
		out = append(out, x.dto(p))
	}
	return out, nil
}

func loadEvent(ctx context.Context, tx pgx.Tx, id uuid.UUID, today time.Time, lock bool) (*eventRow, *register, error) {
	q := `select ` + eventCols + eventFrom + ` where e.id = $1`
	if lock {
		q += ` for update of e`
	}
	x, err := scanEvent(tx.QueryRow(ctx, q, id), today)
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("event")
	}
	if err != nil {
		return nil, nil, err
	}
	r, err := loadRegister(ctx, tx, x.RegisterID, false)
	return x, r, err
}

// GiftSuggestionStep is one line of "Why this number".
type GiftSuggestionStep struct {
	Code       string          `json:"code" enum:"last_received,percent_added,average,relation_amount,no_history,shagun_rounding,result"`
	Text       string          `json:"text" doc:"English; clients localize by code and the fields below"`
	Amount     *apitypes.Money `json:"amount,omitempty"`
	Percent    *int            `json:"percent,omitempty"`
	Count      *int            `json:"count,omitempty"`
	Sum        *apitypes.Money `json:"sum,omitempty" doc:"average: the total the average divides"`
	From       *apitypes.Money `json:"from,omitempty" doc:"shagun_rounding: the amount before rounding"`
	RoundedTo  *apitypes.Money `json:"rounded_to,omitempty" doc:"shagun_rounding: rounded to the nearest multiple of this"`
	Relation   *string         `json:"relation,omitempty" enum:"close_family,relative,friend,colleague,neighbour,other"`
	GiftID     *uuid.UUID      `json:"gift_id,omitempty"`
	Date       *string         `json:"date,omitempty"`
	EventTitle *string         `json:"event_title,omitempty"`
}

// GiftSuggestion is a suggested amount with its full working.
type GiftSuggestion struct {
	Available  bool                 `json:"available"`
	Amount     *apitypes.Money      `json:"amount,omitempty"`
	Currency   string               `json:"currency"`
	Rule       GiftRule             `json:"rule"`
	RuleSource string               `json:"rule_source" enum:"register,event,request"`
	Basis      *string              `json:"basis,omitempty" enum:"match_last,last_plus_percent,relation_table,average" doc:"The rule actually used"`
	Fallback   bool                 `json:"fallback" doc:"No history in this currency: the relation table was used"`
	Rounded    bool                 `json:"rounded"`
	ReasonCode *string              `json:"reason_code,omitempty" enum:"no_history_no_relation,no_relation,no_relation_amount,suggestions_off,no_family" doc:"Why there is no suggestion"`
	Steps      []GiftSuggestionStep `json:"steps"`
}

func fmtMoney(m apitypes.Money) string { return m.Currency + " " + m.Amount }

func relationLabel(r string) string {
	switch r {
	case "close_family":
		return "close family"
	}
	return r
}

// suggest computes the suggestion for a family in a currency.
func suggest(ctx context.Context, tx pgx.Tx, r *register, rule giftcalc.Rule, source string, familyID *uuid.UUID, cur string) (*GiftSuggestion, error) {
	out := &GiftSuggestion{Currency: cur, Rule: ruleDTO(rule), RuleSource: source, Steps: []GiftSuggestionStep{}}
	none := func(code string) (*GiftSuggestion, error) {
		out.ReasonCode = &code
		return out, nil
	}
	if familyID == nil {
		return none("no_family")
	}
	var relation *string
	if err := tx.QueryRow(ctx, `select relation from gift_families where id = $1 and register_id = $2`, *familyID, r.ID).Scan(&relation); err != nil {
		if database.IsNoRows(err) {
			return none("no_family")
		}
		return nil, err
	}
	calc, _, err := history(ctx, tx, *familyID)
	if err != nil {
		return nil, err
	}
	amounts := map[string]int64{}
	rows, err := tx.Query(ctx, `select relation, amount_minor from gift_relation_amounts where register_id = $1 and currency = $2`, r.ID, cur)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var rel string
		var m int64
		if err := rows.Scan(&rel, &m); err != nil {
			rows.Close()
			return nil, err
		}
		amounts[rel] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in := giftcalc.Input{Rule: rule, Currency: cur, Exponent: currency.Exponent(cur), History: calc, RelationAmounts: amounts}
	if relation != nil {
		in.Relation = *relation
	}
	sg, reason, err := giftcalc.Suggest(in)
	if err != nil {
		return nil, apperr.FieldError("rule", "Choose a rule and a percent between 0 and 100.")
	}
	if sg == nil {
		return none(reason)
	}
	amt := money(sg.AmountMinor, cur)
	basis := sg.Basis
	out.Available, out.Amount, out.Basis, out.Fallback, out.Rounded = true, &amt, &basis, sg.Fallback, sg.Rounded
	for _, st := range sg.Steps {
		x := GiftSuggestionStep{Code: st.Code}
		a := money(st.AmountMinor, cur)
		switch st.Code {
		case giftcalc.StepLastReceived:
			id, _ := uuid.Parse(st.GiftID)
			d := dateStr(st.Date)
			x.Amount, x.GiftID, x.Date = &a, &id, &d
			x.Text = "They last gave " + fmtMoney(a) + " on " + d + "."
			if st.EventTitle != "" {
				t := st.EventTitle
				x.EventTitle = &t
				x.Text = "They last gave " + fmtMoney(a) + " at " + t + " (" + d + ")."
			}
		case giftcalc.StepPercentAdded:
			p := st.Percent
			x.Amount, x.Percent = &a, &p
			x.Text = "+ " + strconv.Itoa(p) + " % = " + fmtMoney(a)
		case giftcalc.StepAverage:
			c, sum := st.Count, money(st.SumMinor, cur)
			x.Amount, x.Count, x.Sum = &a, &c, &sum
			x.Text = fmt.Sprintf("Average of the %d cash gifts they gave (%s in all) = %s", c, fmtMoney(sum), fmtMoney(a))
		case giftcalc.StepRelation:
			rel := st.Relation
			x.Amount, x.Relation = &a, &rel
			x.Text = "Your amount for " + relationLabel(rel) + ": " + fmtMoney(a)
		case giftcalc.StepNoHistory:
			x.Text = "No cash gift from them in " + cur + " yet, so your relation table is used."
		case giftcalc.StepShagunRounded:
			from, to := money(st.FromMinor, cur), money(st.RoundedTo, cur)
			x.Amount, x.From, x.RoundedTo = &a, &from, &to
			x.Text = "Shagun rounding: " + fmtMoney(from) + " to the nearest " + to.Amount + ", plus 1 = " + fmtMoney(a)
		case giftcalc.StepResult:
			x.Amount = &a
			x.Text = "Suggested: " + fmtMoney(a)
		}
		out.Steps = append(out.Steps, x)
	}
	return out, nil
}

// eventSuggestion is the suggestion on an event page (their events with a
// host family; off when the event turned suggestions off, as condolence
// events do by default).
func eventSuggestion(ctx context.Context, tx pgx.Tx, r *register, x *eventRow) (*GiftSuggestion, error) {
	if x.Side != SideTheirs {
		return nil, nil
	}
	rule, source := x.rule(r)
	cur := r.Currency
	if x.plannedC != nil {
		cur = *x.plannedC
	}
	if !x.SuggestionsEnabled {
		code := "suggestions_off"
		return &GiftSuggestion{Currency: cur, Rule: ruleDTO(rule), RuleSource: source, ReasonCode: &code, Steps: []GiftSuggestionStep{}}, nil
	}
	return suggest(ctx, tx, r, rule, source, x.hostID, cur)
}

// GiftEventDetail is an event page: the reciprocity card with the host
// family, the suggestion, the planned amount, the gifts at the event and,
// for our own events, the envelope counts.
type GiftEventDetail struct {
	GiftEvent
	Gifts       []Gift              `json:"gifts" doc:"Gifts at this event, newest first (up to 500); voided ones are included, marked voided"`
	Totals      []GiftTotals        `json:"totals" doc:"Gifts at this event per currency (voided ones are left out)"`
	Reciprocity *GiftReciprocity    `json:"reciprocity,omitempty" doc:"History both ways with the host family (their events)"`
	Suggestion  *GiftSuggestion     `json:"suggestion,omitempty" doc:"Their events only"`
	Counts      []GiftEnvelopeCount `json:"counts" doc:"Envelope counts (our events), per currency"`
}

func (s *Service) eventDetail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*GiftEventDetail, error) {
	t, _, err := today(ctx, tx, me, s.now())
	if err != nil {
		return nil, err
	}
	x, r, err := loadEvent(ctx, tx, id, t, false)
	if err != nil {
		return nil, err
	}
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	out := &GiftEventDetail{GiftEvent: x.dto(p), Counts: []GiftEnvelopeCount{}}
	gifts, err := queryGifts(ctx, tx, `g.event_id = $1 order by g.created_at desc, g.id desc limit 500`, id)
	if err != nil {
		return nil, err
	}
	out.Gifts = make([]Gift, 0, len(gifts))
	var calc []giftcalc.Gift
	for _, g := range gifts {
		out.Gifts = append(out.Gifts, g.dto(p))
		if g.live() {
			calc = append(calc, g.calc())
		}
	}
	tot, err := giftcalc.Reciprocity(calc)
	if err != nil {
		return nil, err
	}
	out.Totals = totalsDTO(tot)
	if x.Side == SideTheirs && x.hostID != nil {
		rec, _, err := reciprocity(ctx, tx, *x.hostID, *x.hostName)
		if err != nil {
			return nil, err
		}
		out.Reciprocity = rec
	}
	if out.Suggestion, err = eventSuggestion(ctx, tx, r, x); err != nil {
		return nil, err
	}
	if x.Side == SideOurs {
		if out.Counts, err = loadCounts(ctx, tx, p, id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func totalsDTO(tot []giftcalc.Totals) []GiftTotals {
	out := make([]GiftTotals, 0, len(tot))
	for _, t := range tot {
		out = append(out, GiftTotals{Currency: t.Currency,
			Given: GiftSideTotals{Cash: money(t.Given.CashMinor, t.Currency), ItemsEstimated: money(t.Given.ItemsEstimateMinor, t.Currency),
				Count: t.Given.Count},
			Received: GiftSideTotals{Cash: money(t.Received.CashMinor, t.Currency), ItemsEstimated: money(t.Received.ItemsEstimateMinor, t.Currency),
				Count: t.Received.Count}})
	}
	return out
}

// GetEvent returns an event page.
func (s *Service) GetEvent(ctx context.Context, id uuid.UUID) (*GiftEventDetail, error) {
	var out *GiftEventDetail
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.eventDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// GiftEventInput creates an event.
type GiftEventInput struct {
	RegisterID         *uuid.UUID `json:"register_id,omitempty" doc:"Default: your own register"`
	Title              string     `json:"title" minLength:"1" maxLength:"120"`
	EventType          string     `json:"event_type" enum:"wedding,engagement,housewarming,birthday,festival,naming_ceremony,condolence,other"`
	EventDate          string     `json:"event_date" doc:"YYYY-MM-DD"`
	Side               string     `json:"side" enum:"ours,theirs"`
	HostFamilyID       *uuid.UUID `json:"host_family_id,omitempty" doc:"Their events: the host family"`
	HostFamilyName     string     `json:"host_family_name,omitempty" maxLength:"120" doc:"Their events: creates the card on the fly (or uses the one active card with that name)"`
	Notes              string     `json:"notes,omitempty" maxLength:"2000"`
	PlannedAmount      string     `json:"planned_amount,omitempty" doc:"Their events: what you plan to give"`
	PlannedCurrency    string     `json:"planned_currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	SuggestionsEnabled *bool      `json:"suggestions_enabled,omitempty" doc:"Default: on, except for condolence events"`
	RuleOverride       *GiftRule  `json:"rule_override,omitempty"`
}

func ruleOverride(field string, in *GiftRule) (*string, *int16, *bool, error) {
	if in == nil {
		return nil, nil, nil, nil
	}
	r := giftcalc.Rule{Kind: in.Kind, Percent: in.Percent, Rounding: in.ShagunRounding}
	if err := r.Validate(); err != nil {
		return nil, nil, nil, apperr.FieldError(field, "Choose a rule and a percent between 0 and 100.")
	}
	pct := int16(in.Percent)
	return &in.Kind, &pct, &in.ShagunRounding, nil
}

// CreateEvent adds an event (idempotent per key).
func (s *Service) CreateEvent(ctx context.Context, key string, in GiftEventInput) (*GiftEventDetail, bool, error) {
	var out GiftEventDetail
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, in.RegisterID)
		if err != nil {
			return err
		}
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_event.create", in, func() (GiftEventDetail, error) {
			id, err := s.createEvent(ctx, tx, me, r, in)
			if err != nil {
				return GiftEventDetail{}, err
			}
			d, err := s.eventDetail(ctx, tx, me, id)
			if err != nil {
				return GiftEventDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &out, replayed, nil
}

func (s *Service) createEvent(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, in GiftEventInput) (uuid.UUID, error) {
	title := cleanText(in.Title, 120)
	if title == nil {
		return uuid.Nil, apperr.FieldError("body.title", "Enter a name for the event.")
	}
	if !validEventType(in.EventType) {
		return uuid.Nil, apperr.FieldError("body.event_type", "Choose an event type.")
	}
	if in.Side != SideOurs && in.Side != SideTheirs {
		return uuid.Nil, apperr.FieldError("body.side", "Choose ours or theirs.")
	}
	d, err := parseDate("body.event_date", in.EventDate)
	if err != nil {
		return uuid.Nil, err
	}
	var host *uuid.UUID
	if in.Side == SideTheirs && (in.HostFamilyID != nil || in.HostFamilyName != "") {
		fid, _, err := findOrCreateFamily(ctx, tx, me, r, in.HostFamilyID, in.HostFamilyName, "body.host_")
		if err != nil {
			return uuid.Nil, err
		}
		host = &fid
	} else if in.Side == SideOurs && (in.HostFamilyID != nil || in.HostFamilyName != "") {
		return uuid.Nil, apperr.FieldError("body.host_family_id", "You host your own events.")
	}
	planned, plannedC, err := parsePlanned(in.Side, in.PlannedAmount, in.PlannedCurrency, r)
	if err != nil {
		return uuid.Nil, err
	}
	enabled := in.EventType != TypeCondolence
	if in.SuggestionsEnabled != nil {
		enabled = *in.SuggestionsEnabled
	}
	rk, rp, rr, err := ruleOverride("body.rule_override", in.RuleOverride)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into gift_events (id, register_id, title, event_type, event_date, side, host_family_id, notes,
		planned_amount_minor, planned_currency, suggestions_enabled, rule_kind, rule_percent, shagun_rounding, added_by_user_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, id, r.ID, *title, in.EventType, d, in.Side, host,
		cleanText(in.Notes, 2000), planned, plannedC, enabled, rk, rp, rr, me); err != nil {
		return uuid.Nil, err
	}
	if err := record(ctx, tx, me, r, "gift_event", id, "created", map[string]any{"side": in.Side, "event_type": in.EventType}); err != nil {
		return uuid.Nil, err
	}
	if planned != nil {
		return id, changed(ctx, tx, r)
	}
	return id, nil
}

func parsePlanned(side, amount, cur string, r *register) (*int64, *string, error) {
	if amount == "" {
		return nil, nil, nil
	}
	if side != SideTheirs {
		return nil, nil, apperr.FieldError("body.planned_amount", "Plan an amount for someone else's event.")
	}
	c, err := checkCurrency("body.planned_currency", cur, r)
	if err != nil {
		return nil, nil, err
	}
	v, err := finance.ParseAmount("body.planned_amount", amount, c)
	if err != nil {
		return nil, nil, err
	}
	return &v, &c, nil
}

// GiftEventPatch edits an event (only the fields sent change).
type GiftEventPatch struct {
	Version            int32      `json:"version"`
	Title              *string    `json:"title,omitempty" minLength:"1" maxLength:"120"`
	EventType          *string    `json:"event_type,omitempty" enum:"wedding,engagement,housewarming,birthday,festival,naming_ceremony,condolence,other"`
	EventDate          *string    `json:"event_date,omitempty"`
	HostFamilyID       *uuid.UUID `json:"host_family_id,omitempty"`
	Notes              *string    `json:"notes,omitempty" maxLength:"2000"`
	PlannedAmount      *string    `json:"planned_amount,omitempty"`
	PlannedCurrency    *string    `json:"planned_currency,omitempty" pattern:"^[A-Z]{3}$"`
	SuggestionsEnabled *bool      `json:"suggestions_enabled,omitempty"`
	RuleOverride       *GiftRule  `json:"rule_override,omitempty"`
	Clear              []string   `json:"clear,omitempty" enum:"host_family_id,notes,planned_amount,rule_override" maxItems:"4"`
}

// UpdateEvent edits an event. The side (ours or theirs) is fixed.
func (s *Service) UpdateEvent(ctx context.Context, id uuid.UUID, p GiftEventPatch) (*GiftEventDetail, error) {
	var out *GiftEventDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadEvent(ctx, tx, id, time.Time{}, true)
		if err != nil {
			return err
		}
		if p.Version != x.Version {
			return apperr.VersionConflict()
		}
		clear := clearSet(p.Clear)
		for f, sent := range map[string]bool{"host_family_id": p.HostFamilyID != nil, "notes": p.Notes != nil,
			"planned_amount": p.PlannedAmount != nil, "rule_override": p.RuleOverride != nil} {
			if clear[f] && sent {
				return apperr.FieldError("body.clear", "A field cannot be both sent and cleared: "+f+".")
			}
		}
		title, etype, d, host, notes := &x.Title, x.EventType, x.date, x.hostID, x.Notes
		planned, plannedC, enabled := x.planned, x.plannedC, x.SuggestionsEnabled
		rk, rp, rr := x.ruleKind, x.rulePct, x.rounding
		if p.Title != nil {
			if title = cleanText(*p.Title, 120); title == nil {
				return apperr.FieldError("body.title", "Enter a name for the event.")
			}
		}
		if p.EventType != nil {
			if !validEventType(*p.EventType) {
				return apperr.FieldError("body.event_type", "Choose an event type.")
			}
			etype = *p.EventType
		}
		if p.EventDate != nil {
			if d, err = parseDate("body.event_date", *p.EventDate); err != nil {
				return err
			}
		}
		if p.HostFamilyID != nil {
			if x.Side != SideTheirs {
				return apperr.FieldError("body.host_family_id", "You host your own events.")
			}
			if _, _, err := findOrCreateFamily(ctx, tx, me, r, p.HostFamilyID, "", "body.host_"); err != nil {
				return err
			}
			host = p.HostFamilyID
		}
		if p.Notes != nil {
			notes = cleanText(*p.Notes, 2000)
		}
		if p.PlannedAmount != nil {
			c := ""
			if p.PlannedCurrency != nil {
				c = *p.PlannedCurrency
			} else if plannedC != nil {
				c = *plannedC
			}
			if planned, plannedC, err = parsePlanned(x.Side, *p.PlannedAmount, c, r); err != nil {
				return err
			}
		} else if p.PlannedCurrency != nil {
			return apperr.FieldError("body.planned_currency", "Send the planned amount with its currency.")
		}
		if p.SuggestionsEnabled != nil {
			enabled = *p.SuggestionsEnabled
		}
		if p.RuleOverride != nil {
			if rk, rp, rr, err = ruleOverride("body.rule_override", p.RuleOverride); err != nil {
				return err
			}
		}
		if clear["host_family_id"] {
			host = nil
		}
		if clear["notes"] {
			notes = nil
		}
		if clear["planned_amount"] {
			planned, plannedC = nil, nil
		}
		if clear["rule_override"] {
			rk, rp, rr = nil, nil, nil
		}
		if _, err := tx.Exec(ctx, `update gift_events set title = $2, event_type = $3, event_date = $4, host_family_id = $5, notes = $6,
			planned_amount_minor = $7, planned_currency = $8, suggestions_enabled = $9, rule_kind = $10, rule_percent = $11, shagun_rounding = $12,
			reminder_notified_for = case when event_date = $4 then reminder_notified_for end, version = version + 1 where id = $1`,
			id, *title, etype, d, host, notes, planned, plannedC, enabled, rk, rp, rr); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_event", id, "updated", nil); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.eventDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// DeleteEvent deletes an event without gifts (409 event_has_gifts
// otherwise).
func (s *Service) DeleteEvent(ctx context.Context, id uuid.UUID, version int32) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadEvent(ctx, tx, id, time.Time{}, true)
		if err != nil {
			return err
		}
		if version != x.Version {
			return apperr.VersionConflict()
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from gifts where event_id = $1`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return apperr.ConflictCode("event_has_gifts", "This event has gifts recorded (voided ones are kept in its history).",
				map[string]string{"gift_count": strconv.Itoa(n)})
		}
		if _, err := tx.Exec(ctx, `delete from gift_events where id = $1`, id); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_event", id, "deleted", nil); err != nil {
			return err
		}
		return changed(ctx, tx, r)
	})
}

type eventCursor struct {
	Tab  string    `json:"t"`
	Date time.Time `json:"d"`
	ID   uuid.UUID `json:"i"`
}

// ListEvents lists a register's events: upcoming (today onwards, soonest
// first), past (newest first) or all (newest first).
func (s *Service) ListEvents(ctx context.Context, registerID *uuid.UUID, tab, side, cursor string, limit int) ([]GiftEvent, string, error) {
	if limit <= 0 || limit > maxList {
		limit = 50
	}
	if tab == "" {
		tab = "upcoming"
	}
	out := []GiftEvent{}
	next := ""
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, registerID)
		if err != nil {
			return err
		}
		t, _, err := today(ctx, tx, me, s.now())
		if err != nil {
			return err
		}
		p := newPeople(me, r)
		if err := p.load(ctx, tx); err != nil {
			return err
		}
		args := []any{r.ID, limit + 1, t}
		where, op, dir := `e.register_id = $1`, "<", "desc"
		switch tab {
		case "upcoming":
			where += ` and e.event_date >= $3`
			op, dir = ">", "asc"
		case "past":
			where += ` and e.event_date < $3`
		case "all":
			where += ` and $3::date is not null`
		default:
			return apperr.FieldError("query.tab", "Unknown tab.")
		}
		switch side {
		case "":
		case SideOurs, SideTheirs:
			args = append(args, side)
			where += fmt.Sprintf(` and e.side = $%d`, len(args))
		default:
			return apperr.FieldError("query.side", "Choose ours or theirs.")
		}
		if cursor != "" {
			var c eventCursor
			if err := httpx.DecodeCursor(cursor, &c); err != nil || c.Tab != tab {
				return apperr.FieldError("query.cursor", "Invalid cursor.")
			}
			args = append(args, c.Date, c.ID)
			where += fmt.Sprintf(` and (e.event_date, e.id) %s ($%d, $%d)`, op, len(args)-1, len(args))
		}
		rows, err := s.queryEventRows(ctx, tx, t, where+` order by e.event_date `+dir+`, e.id `+dir+` limit $2`, args...)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			last := rows[limit-1]
			if next, err = httpx.EncodeCursor(eventCursor{Tab: tab, Date: last.date, ID: last.ID}); err != nil {
				return err
			}
			rows = rows[:limit]
		}
		for _, x := range rows {
			out = append(out, x.dto(p))
		}
		return nil
	})
	return out, next, err
}

// SuggestionQuery previews a suggestion for a family.
type SuggestionQuery struct {
	FamilyID uuid.UUID `query:"family_id" required:"true"`
	Currency string    `query:"currency" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	Rule     string    `query:"rule" enum:"match_last,last_plus_percent,relation_table,average," doc:"Try another rule (default: the register's)"`
	Percent  string    `query:"percent" pattern:"^[0-9]{1,3}$" doc:"0 to 100, with rule (default: the register's percent)"`
	Rounding string    `query:"shagun_rounding" enum:"true,false," doc:"With rule (default: the register's setting)"`
}

// Suggest previews the suggestion for a family with the register's rule or
// a rule to try.
func (s *Service) Suggest(ctx context.Context, q SuggestionQuery) (*GiftSuggestion, error) {
	var out *GiftSuggestion
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var regID uuid.UUID
		if err := tx.QueryRow(ctx, `select register_id from gift_families where id = $1`, q.FamilyID).Scan(&regID); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("family")
			}
			return err
		}
		r, err := loadRegister(ctx, tx, regID, false)
		if err != nil {
			return err
		}
		cur, err := checkCurrency("query.currency", q.Currency, r)
		if err != nil {
			return err
		}
		rule, source := r.Rule, "register"
		if q.Rule != "" {
			rule.Kind, source = q.Rule, "request"
			if q.Percent != "" {
				p, err := strconv.Atoi(q.Percent)
				if err != nil || p > 100 {
					return apperr.FieldError("query.percent", "Choose a percent between 0 and 100.")
				}
				rule.Percent = p
			}
			if q.Rounding != "" {
				rule.Rounding = q.Rounding == "true"
			}
		}
		fid := q.FamilyID
		out, err = suggest(ctx, tx, r, rule, source, &fid, cur)
		return err
	})
	return out, err
}

// GiftUpcoming is the dashboard's gift_events widget: upcoming events in
// every register you can open.
type GiftUpcoming struct {
	Events  []GiftEvent      `json:"events" doc:"From today, soonest first (up to limit)"`
	Count   int              `json:"count" doc:"All upcoming events within days"`
	Planned []apitypes.Money `json:"planned" doc:"Planned amounts of those events, per currency"`
	Through string           `json:"through" doc:"Last date covered (your local date)"`
}

// Upcoming lists upcoming events in the caller's own register and the one
// they co-edit.
func (s *Service) Upcoming(ctx context.Context, days, limit int) (*GiftUpcoming, error) {
	if days <= 0 || days > 366 {
		days = 30
	}
	if limit <= 0 || limit > 50 {
		limit = 5
	}
	var out *GiftUpcoming
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		t, _, err := today(ctx, tx, me, s.now())
		if err != nil {
			return err
		}
		through := t.AddDate(0, 0, days)
		out = &GiftUpcoming{Events: []GiftEvent{}, Planned: []apitypes.Money{}, Through: dateStr(through)}
		rows, err := s.queryEventRows(ctx, tx, t, `e.event_date between $1 and $2 order by e.event_date, e.id limit 500`, t, through)
		if err != nil {
			return err
		}
		out.Count = len(rows)
		planned := map[string]int64{}
		var curs []string
		cache := map[uuid.UUID]*people{}
		for i, x := range rows {
			if x.planned != nil && x.plannedC != nil && x.GivenCount == 0 {
				if _, ok := planned[*x.plannedC]; !ok {
					curs = append(curs, *x.plannedC)
				}
				planned[*x.plannedC] += *x.planned
			}
			if i >= limit {
				continue
			}
			p := cache[x.RegisterID]
			if p == nil {
				r, err := loadRegister(ctx, tx, x.RegisterID, false)
				if err != nil {
					return err
				}
				p = newPeople(me, r)
				if err := p.load(ctx, tx); err != nil {
					return err
				}
				cache[x.RegisterID] = p
			}
			out.Events = append(out.Events, x.dto(p))
		}
		for _, c := range curs {
			out.Planned = append(out.Planned, money(planned[c], c))
		}
		return nil
	})
	return out, err
}

// CalendarEntry is one gift event for the planning calendar.
type CalendarEntry struct {
	Date     time.Time
	Title    string
	Planned  *apitypes.Money
	EventID  uuid.UUID
	Finished bool // a gift given is already recorded (their events)
}

// CalendarInTx lists gift events between from and to (inclusive) in every
// register the caller can open (RLS), for the planning calendar.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, _ uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	rows, err := tx.Query(ctx, `select e.id, e.title, e.event_date, e.planned_amount_minor, e.planned_currency,
		exists (select 1 from gifts g where g.event_id = e.id and g.direction = 'given' and g.voided_at is null)
		from gift_events e where e.event_date between $1 and $2 order by e.event_date, e.id limit 300`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CalendarEntry, error) {
		var c CalendarEntry
		var m *int64
		var cur *string
		err := row.Scan(&c.EventID, &c.Title, &c.Date, &m, &cur, &c.Finished)
		if m != nil && cur != nil && !c.Finished {
			c.Planned = apitypes.MP(m, *cur)
		}
		return c, err
	})
}
