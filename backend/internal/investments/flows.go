package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
)

// InvestmentFlowInput records a cash flow (idempotent).
type InvestmentFlowInput struct {
	Kind          string     `json:"kind" enum:"invest,sip,redeem,payout,fee"`
	Date          string     `json:"date" doc:"YYYY-MM-DD, not before the holding's start"`
	Amount        string     `json:"amount" doc:"Decimal string, in the holding's currency"`
	Units         string     `json:"units,omitempty" doc:"Units bought or sold (up to 4 decimals)"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Your transaction behind it: same amount and currency, money out for invest/SIP/fee, money in for redeem/payout; at most one live flow per transaction. Linking never changes the transaction"`
	SIPDueOn      string     `json:"sip_due_on,omitempty" doc:"SIP only: the due date it stands for (from the suggestions)"`
	Note          string     `json:"note,omitempty" maxLength:"1000"`
}

// InvestmentValueInput records a value (idempotent). Give amount, or
// quantity and unit_price (units × NAV/price; gold: grams × price per
// gram).
type InvestmentValueInput struct {
	Date      string `json:"date" doc:"YYYY-MM-DD, not in the future"`
	Amount    string `json:"amount,omitempty" doc:"The value, as a decimal string"`
	Quantity  string `json:"quantity,omitempty" doc:"Units, or grams for gold (up to 4 decimals)"`
	UnitPrice string `json:"unit_price,omitempty" doc:"NAV or price per unit, or price per gram, in major units (up to 6 decimals)"`
	Note      string `json:"note,omitempty" maxLength:"1000"`
}

// errTxMismatch is the 422 for a transaction that cannot back a flow.
func errTxMismatch(field, reason string) error {
	return apperr.Rule("transaction_mismatch", "This transaction does not match the flow (amount, currency, direction or status).",
		map[string]string{"reason": reason, "field": field})
}

// checkFlowTx validates a linked transaction for a flow.
func checkFlowTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, f *flowRow, field string) error {
	var amt int64
	var tcur, dir, status, typ string
	var deleted bool
	err := tx.QueryRow(ctx, `select amount_minor, currency, direction, status, type, deleted_at is not null from transactions where id = $1 and user_id = $2`,
		*f.TxID, uid).Scan(&amt, &tcur, &dir, &status, &typ, &deleted)
	if database.IsNoRows(err) {
		return apperr.FieldError(field, "Choose one of your transactions.")
	}
	if err != nil {
		return err
	}
	want := "inflow"
	if invcalc.MoneyIn(f.Kind) {
		want = "outflow"
	}
	switch {
	case deleted || status != "posted":
		return errTxMismatch(field, "status")
	case tcur != cur:
		return errTxMismatch(field, "currency")
	case dir != want || (typ != "expense" && typ != "income" && typ != "transfer"):
		return errTxMismatch(field, "direction")
	case amt != f.Amount:
		return errTxMismatch(field, "amount")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from investment_flows where transaction_id = $1 and voided_at is null)`, *f.TxID).
		Scan(&taken); err != nil {
		return err
	}
	if taken {
		return apperr.ConflictCode("transaction_already_linked", "This transaction already backs another investment flow.", nil)
	}
	return nil
}

// insertFlow validates and stores a flow.
func insertFlow(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding, f *flowRow, txField string) error {
	if err := checkChildCap(ctx, tx, h.ID, "investment_flows", "investment_flows", caps.HoldingFlows); err != nil {
		return err
	}
	if f.TxID != nil {
		if err := checkFlowTx(ctx, tx, uid, h.Currency, f, txField); err != nil {
			return err
		}
	}
	err := tx.QueryRow(ctx, `insert into investment_flows (holding_id, user_id, kind, flow_date, amount_minor, units, transaction_id, sip_due_on, source, note)
		values ($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10) returning id, created_at`, h.ID, uid, f.Kind, f.Date, f.Amount, f.Units, f.TxID, f.SIPDueOn,
		f.Source, f.Note).Scan(&f.ID, &f.CreatedAt)
	if database.IsUniqueViolation(err, "investment_flows_transaction_key") {
		return apperr.ConflictCode("transaction_already_linked", "This transaction already backs another investment flow.", nil)
	}
	if database.IsUniqueViolation(err, "investment_flows_sip_due_key") {
		return apperr.ConflictCode("sip_installment_recorded", "This installment is already recorded.", nil)
	}
	return err
}

// AddFlow records a cash flow (idempotent).
func (s *Service) AddFlow(ctx context.Context, key string, id uuid.UUID, in InvestmentFlowInput) (*HoldingDetailDTO, bool, error) {
	if !invcalc.ValidFlowKind(in.Kind) {
		return nil, false, apperr.FieldError("body.kind", "Choose invest, SIP, redeem, payout or fee.")
	}
	date, err := parseDate("body.date", in.Date)
	if err != nil {
		return nil, false, err
	}
	note, err := cleanText("body.note", in.Note, 500)
	if err != nil {
		return nil, false, err
	}
	var units *string
	if in.Units != "" {
		u, err := decimalField("body.units", in.Units, invcalc.MaxUnitPlaces, "units")
		if err != nil {
			return nil, false, err
		}
		us := invcalc.TrimDecimal(u, invcalc.MaxUnitPlaces)
		units = &us
	}
	var due *time.Time
	if in.SIPDueOn != "" {
		if in.Kind != invcalc.FlowSIP {
			return nil, false, apperr.FieldError("body.sip_due_on", "Only a SIP installment has a due date.")
		}
		d, err := parseDate("body.sip_due_on", in.SIPDueOn)
		if err != nil {
			return nil, false, err
		}
		due = &d
	}
	return idemDetail(ctx, s, key, "investments.flows.create", struct {
		ID uuid.UUID
		In InvestmentFlowInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		h, err := loadHolding(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if h.ArchivedAt != nil {
			return uuid.Nil, apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
		}
		if date.Before(h.StartedOn) {
			return uuid.Nil, apperr.FieldError("body.date", "The date must be on or after the holding's start date.")
		}
		amt, err := amount("body.amount", in.Amount, h.Currency)
		if err != nil {
			return uuid.Nil, err
		}
		src := "manual"
		if due != nil {
			src = "sip_suggestion"
		}
		f := flowRow{HoldingID: id, Kind: in.Kind, Date: date, Amount: amt, Units: units, TxID: in.TransactionID, SIPDueOn: due, Source: src, Note: note}
		if err := insertFlow(ctx, tx, uid, h, &f, "body.transaction_id"); err != nil {
			return uuid.Nil, err
		}
		if err := bump(ctx, tx, id); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "investment_flow", f.ID, "created", map[string]any{"holding_id": id, "kind": f.Kind,
			"linked": f.TxID != nil})
	})
}

// VoidFlow voids a flow (it stays as history; a linked transaction is
// freed for another flow).
func (s *Service) VoidFlow(ctx context.Context, id, flowID uuid.UUID) (*HoldingDetailDTO, error) {
	return s.voidChild(ctx, id, flowID, "investment_flows", "investment_flow", "flow")
}

// VoidValue voids a value (it stays as history).
func (s *Service) VoidValue(ctx context.Context, id, valueID uuid.UUID) (*HoldingDetailDTO, error) {
	return s.voidChild(ctx, id, valueID, "investment_values", "investment_value", "value")
}

func (s *Service) voidChild(ctx context.Context, id, childID uuid.UUID, table, entity, resource string) (*HoldingDetailDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *HoldingDetailDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		h, err := loadHolding(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if h.ArchivedAt != nil {
			return apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
		}
		var voided bool
		err = tx.QueryRow(ctx, `select voided_at is not null from `+table+` where id = $1 and holding_id = $2 and user_id = $3 for update`, childID, id, uid).
			Scan(&voided)
		if database.IsNoRows(err) {
			return apperr.NotFound(resource)
		}
		if err != nil {
			return err
		}
		if voided {
			return apperr.ConflictCode("already_voided", "This was already voided.", nil)
		}
		if _, err := tx.Exec(ctx, `update `+table+` set voided_at = now() where id = $1`, childID); err != nil {
			return err
		}
		if err := bump(ctx, tx, id); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, entity, childID, "voided", map[string]any{"holding_id": id}); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// AddValue records a value (idempotent).
func (s *Service) AddValue(ctx context.Context, key string, id uuid.UUID, in InvestmentValueInput) (*HoldingDetailDTO, bool, error) {
	date, err := parseDate("body.date", in.Date)
	if err != nil {
		return nil, false, err
	}
	note, err := cleanText("body.note", in.Note, 500)
	if err != nil {
		return nil, false, err
	}
	byQty := in.Quantity != "" || in.UnitPrice != ""
	if byQty == (in.Amount != "") {
		return nil, false, apperr.FieldError("body.amount", "Enter the value, or the units (or grams) and the price.")
	}
	return idemDetail(ctx, s, key, "investments.values.create", struct {
		ID uuid.UUID
		In InvestmentValueInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		h, err := loadHolding(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if h.ArchivedAt != nil {
			return uuid.Nil, apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
		}
		if h.Status != StatusActive {
			return uuid.Nil, apperr.ConflictCode("holding_ended", "This holding has ended; its terms stay as they were.", nil)
		}
		if err := s.checkValueDate(ctx, tx, uid, h, date); err != nil {
			return uuid.Nil, err
		}
		if err := checkChildCap(ctx, tx, h.ID, "investment_values", "investment_values", caps.HoldingValues); err != nil {
			return uuid.Nil, err
		}
		method := "amount"
		var value int64
		var qty, price *string
		if byQty {
			method = "units_price"
			if h.Type == invcalc.TypeGold {
				method = "grams_price"
			}
			q, err := decimalField("body.quantity", in.Quantity, invcalc.MaxUnitPlaces, "the units or grams")
			if err != nil {
				return uuid.Nil, err
			}
			p, err := invcalc.ParseDecimal(in.UnitPrice, invcalc.MaxPricePlaces)
			if err != nil {
				return uuid.Nil, apperr.FieldError("body.unit_price", "Enter the price with at most 6 decimals.")
			}
			_, value = invcalc.MinorFromQuantity(q, p, exponent(h.Currency))
			if value > invcalc.MaxMinor {
				return uuid.Nil, apperr.FieldError("body.quantity", "Amount is too large.")
			}
			qs, ps := invcalc.TrimDecimal(q, invcalc.MaxUnitPlaces), invcalc.TrimDecimal(p, invcalc.MaxPricePlaces)
			qty, price = &qs, &ps
		} else {
			v, err := finance.ParseSignedAmount("body.amount", in.Amount, h.Currency)
			if err != nil {
				return uuid.Nil, err
			}
			if v < 0 {
				return uuid.Nil, apperr.FieldError("body.amount", "A value cannot be negative.")
			}
			value = v
		}
		var vid uuid.UUID
		if err := tx.QueryRow(ctx, `insert into investment_values (holding_id, user_id, value_date, method, value_minor, quantity, unit_price, note)
			values ($1,$2,$3,$4,$5,$6::numeric,$7::numeric,$8) returning id`, id, uid, date, method, value, qty, price, note).Scan(&vid); err != nil {
			return uuid.Nil, err
		}
		if err := bump(ctx, tx, id); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "investment_value", vid, "created", map[string]any{"holding_id": id, "method": method})
	})
}

func (s *Service) checkValueDate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding, d time.Time) error {
	u, err := loadUserLoc(ctx, tx, uid)
	if err != nil {
		return err
	}
	if d.Before(h.StartedOn) || d.After(s.today(u)) {
		return apperr.FieldError("body.date", "Choose a date from the start date to today.")
	}
	return nil
}

// ---------------------------------------------------------------- DTO builders

func flowDTOs(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding, flows []flowRow) ([]InvestmentFlowDTO, error) {
	txIDs := []uuid.UUID{}
	for _, f := range flows {
		if f.TxID != nil {
			txIDs = append(txIDs, *f.TxID)
		}
	}
	refs := map[uuid.UUID]InvestmentFlowTxRef{}
	if len(txIDs) > 0 {
		rows, err := tx.Query(ctx, `select id, local_date, amount_minor, currency, description, account_id, status, deleted_at is not null
			from transactions where user_id = $1 and id = any($2)`, uid, txIDs)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r InvestmentFlowTxRef
			var d time.Time
			var amt int64
			var cur string
			if err := rows.Scan(&r.ID, &d, &amt, &cur, &r.Description, &r.AccountID, &r.Status, &r.Deleted); err != nil {
				rows.Close()
				return nil, err
			}
			r.LocalDate, r.Amount = dateStr(d), money(amt, cur)
			refs[r.ID] = r
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]InvestmentFlowDTO, 0, len(flows))
	for i := len(flows) - 1; i >= 0; i-- {
		f := flows[i]
		d := InvestmentFlowDTO{ID: f.ID, Kind: f.Kind, Date: dateStr(f.Date), Amount: money(f.Amount, h.Currency),
			Signed: money(invcalc.Signed(f.Kind, f.Amount), h.Currency), Units: trimNumeric(f.Units, invcalc.MaxUnitPlaces), SIPDueOn: dateStrP(f.SIPDueOn),
			Source: f.Source, Note: f.Note, Voided: f.VoidedAt != nil, VoidedAt: f.VoidedAt, CreatedAt: f.CreatedAt}
		if f.TxID != nil {
			if r, ok := refs[*f.TxID]; ok {
				d.Transaction = &r
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func trimNumeric(s *string, places int) *string {
	if s == nil {
		return nil
	}
	r, err := invcalc.ParseDecimal(*s, places)
	if err != nil {
		return s
	}
	t := invcalc.TrimDecimal(r, places)
	return &t
}

func valueDTOs(h *holding, values []valueRow) []InvestmentValueDTO {
	out := make([]InvestmentValueDTO, 0, len(values))
	for _, v := range values {
		d := InvestmentValueDTO{ID: v.ID, Date: dateStr(v.Date), Method: v.Method, Value: money(v.Value, h.Currency),
			Quantity: trimNumeric(v.Quantity, invcalc.MaxUnitPlaces), UnitPrice: trimNumeric(v.UnitPrice, invcalc.MaxPricePlaces), Note: v.Note,
			Voided: v.VoidedAt != nil, VoidedAt: v.VoidedAt, CreatedAt: v.CreatedAt}
		if v.Quantity != nil && v.UnitPrice != nil {
			q, err1 := invcalc.ParseDecimal(*v.Quantity, invcalc.MaxUnitPlaces)
			p, err2 := invcalc.ParseDecimal(*v.UnitPrice, invcalc.MaxPricePlaces)
			if err1 == nil && err2 == nil {
				exact, _ := invcalc.MinorFromQuantity(q, p, exponent(h.Currency))
				e := exactOf(exact, h.Currency)
				d.Exact = &e
			}
		}
		out = append(out, d)
	}
	return out
}

// ---------------------------------------------------------------- matching transactions

// InvestmentLinkCandidate is a transaction that could back a flow.
type InvestmentLinkCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Type          string         `json:"type" enum:"expense,income,transfer"`
	Amount        apitypes.Money `json:"amount"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	InLinkedAcct  bool           `json:"in_linked_account" doc:"From the holding's linked account (listed first)"`
}

// InvestmentLinkCandidatesInput asks for transactions to link.
type InvestmentLinkCandidatesInput struct {
	ID     uuid.UUID `path:"id"`
	Kind   string    `query:"kind" enum:"invest,sip,redeem,payout,fee" required:"true"`
	Amount string    `query:"amount" required:"true" doc:"Decimal string in the holding's currency"`
	Date   string    `query:"date" required:"true" doc:"YYYY-MM-DD"`
}

const linkWindowDays = 30

// candidates lists posted, unlinked transactions of exactly amount in the
// holding's currency and the flow's direction, within window days of
// around: the linked account's first, then the closest dates (at most 20).
func candidates(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding, kind string, amt int64, around time.Time, window int) (
	[]InvestmentLinkCandidate, error) {
	dir := "inflow"
	if invcalc.MoneyIn(kind) {
		dir = "outflow"
	}
	rows, err := tx.Query(ctx, `select t.id, t.account_id, a.name, t.type, t.amount_minor, t.local_date, t.description
		from transactions t join financial_accounts a on a.id = t.account_id
		where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.type in ('expense','income','transfer')
		and t.direction = $2 and t.amount_minor = $3 and t.currency = $4 and t.local_date between $5::date - $6::int and $5::date + $6::int
		and not exists (select 1 from investment_flows f where f.transaction_id = t.id and f.voided_at is null)
		order by (t.account_id is not distinct from $7) desc, abs(t.local_date - $5::date), t.occurred_at desc limit 20`,
		uid, dir, amt, h.Currency, around, window, h.AccountID)
	if err != nil {
		return nil, err
	}
	out := []InvestmentLinkCandidate{}
	for rows.Next() {
		var c InvestmentLinkCandidate
		var d time.Time
		var a int64
		if err := rows.Scan(&c.TransactionID, &c.AccountID, &c.AccountName, &c.Type, &a, &d, &c.Description); err != nil {
			rows.Close()
			return nil, err
		}
		c.Amount, c.LocalDate = money(a, h.Currency), dateStr(d)
		c.InLinkedAcct = h.AccountID != nil && *h.AccountID == c.AccountID
		out = append(out, c)
	}
	rows.Close()
	return out, rows.Err()
}

// LinkCandidates lists transactions that could back a flow.
func (s *Service) LinkCandidates(ctx context.Context, in InvestmentLinkCandidatesInput) ([]InvestmentLinkCandidate, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	date, err := parseDate("query.date", in.Date)
	if err != nil {
		return nil, err
	}
	var out []InvestmentLinkCandidate
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		h, err := loadHolding(ctx, tx, uid, in.ID, false)
		if err != nil {
			return err
		}
		amt, err := amount("query.amount", in.Amount, h.Currency)
		if err != nil {
			return err
		}
		out, err = candidates(ctx, tx, uid, h, in.Kind, amt, date, linkWindowDays)
		return err
	})
	return out, database.MapError(err)
}

// InvestmentSIPDue is one due installment of a SIP or RD.
type InvestmentSIPDue struct {
	DueOn      string                    `json:"due_on"`
	Amount     apitypes.Money            `json:"amount"`
	Recorded   bool                      `json:"recorded" doc:"A live SIP flow stands for it"`
	FlowID     *uuid.UUID                `json:"flow_id,omitempty"`
	Candidates []InvestmentLinkCandidate `json:"candidates" doc:"Unrecorded only: posted money-out transactions of exactly the amount within 5 days of the due date, the linked account's first"`
}

// InvestmentSIPSuggestions are the schedule's due installments.
type InvestmentSIPSuggestions struct {
	Schedule *HoldingSIPDTO     `json:"schedule,omitempty"`
	Due      []InvestmentSIPDue `json:"due" doc:"The last 12 due dates up to today, newest first"`
	Rule     string             `json:"rule" doc:"Why these are suggested (English)"`
}

const sipWindowDays = 5

// SIPSuggestions lists a SIP's (or RD's) due installments up to today and
// the transactions that match each unrecorded one. Accept one by recording
// a sip flow with its transaction_id and sip_due_on.
func (s *Service) SIPSuggestions(ctx context.Context, id uuid.UUID) (*InvestmentSIPSuggestions, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &InvestmentSIPSuggestions{Due: []InvestmentSIPDue{},
		Rule: "Each due date is matched to your posted money-out transactions of exactly the installment amount, in the holding's currency, within 5 days of it, that do not back another flow."}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		h, err := loadHolding(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		loc, err := loadUserLoc(ctx, tx, uid)
		if err != nil {
			return err
		}
		out.Schedule = sipDTO(h)
		if out.Schedule == nil || h.ArchivedAt != nil {
			return nil
		}
		today := s.today(loc)
		dues := dueDates(h, today)
		if len(dues) > 12 {
			dues = dues[len(dues)-12:]
		}
		amt := out.Schedule.Amount.AmountMinor
		recorded := map[string]uuid.UUID{}
		rows, err := tx.Query(ctx, `select id, sip_due_on from investment_flows where holding_id = $1 and sip_due_on is not null and voided_at is null`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var fid uuid.UUID
			var d time.Time
			if err := rows.Scan(&fid, &d); err != nil {
				rows.Close()
				return err
			}
			recorded[dateStr(d)] = fid
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := len(dues) - 1; i >= 0; i-- {
			d := InvestmentSIPDue{DueOn: dateStr(dues[i]), Amount: money(amt, h.Currency), Candidates: []InvestmentLinkCandidate{}}
			if fid, ok := recorded[d.DueOn]; ok {
				f := fid
				d.Recorded, d.FlowID = true, &f
			} else if h.Status == StatusActive {
				if d.Candidates, err = candidates(ctx, tx, uid, h, invcalc.FlowSIP, amt, dues[i], sipWindowDays); err != nil {
					return err
				}
			}
			out.Due = append(out.Due, d)
		}
		return nil
	})
	return out, database.MapError(err)
}

// dueDates lists a SIP's or RD's due dates up to through.
func dueDates(h *holding, through time.Time) []time.Time {
	if h.Type == invcalc.TypeRD {
		if h.TenureMonths == nil {
			return nil
		}
		var out []time.Time
		for k := 0; k < int(*h.TenureMonths); k++ {
			d := invcalc.AddMonths(h.StartedOn, k)
			if d.After(through) {
				break
			}
			out = append(out, d)
		}
		return out
	}
	if h.SIPStart == nil || h.SIPDay == nil {
		return nil
	}
	return invcalc.SIPDueDates(*h.SIPStart, h.SIPEnd, int(*h.SIPDay), through)
}
