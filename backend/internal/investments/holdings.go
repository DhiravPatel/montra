package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/invcalc"
	moneyfmt "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// HoldingSIPInput is a monthly schedule (not for FD or RD: an RD's
// installments come from its terms).
type HoldingSIPInput struct {
	Amount string `json:"amount" doc:"Decimal string"`
	Day    int16  `json:"day" minimum:"1" maximum:"28" doc:"Day of the month"`
	Start  string `json:"start" doc:"YYYY-MM-DD: the first due date is the first such day on or after it"`
	End    string `json:"end,omitempty" doc:"YYYY-MM-DD, optional"`
}

// HoldingInput adds a holding.
type HoldingInput struct {
	HoldingType      string     `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	GoldForm         string     `json:"gold_form,omitempty" enum:"physical,digital,sgb," doc:"Gold only (required for gold)"`
	Label            string     `json:"label" maxLength:"200" doc:"A label only. Account, folio or certificate numbers (8 or more digits) answer 422 masked_only"`
	InstitutionLabel string     `json:"institution_label,omitempty" maxLength:"200"`
	RefLast4         string     `json:"ref_last4,omitempty" maxLength:"40" doc:"At most the last 4 letters or digits of an account or folio number (422 masked_only otherwise)"`
	Currency         string     `json:"currency" minLength:"3" maxLength:"3"`
	LinkedAccountID  *uuid.UUID `json:"linked_account_id,omitempty" doc:"One of your asset accounts in the same currency that is not closed. Its balance is the cash part; the holding's value the invested part"`
	CountedInAccount bool       `json:"counted_in_account,omitempty" doc:"The linked account's balance already stands for this holding: net worth counts the account and leaves the holding out (ADR-062)"`
	StartedOn        string     `json:"started_on" doc:"YYYY-MM-DD"`
	MaturityDate     string     `json:"maturity_date,omitempty" doc:"Not for FD or RD (computed from the tenure)"`
	// Deposit terms (FD, RD).
	Amount       string `json:"amount,omitempty" doc:"FD: the principal; RD: the monthly installment"`
	RatePercent  string `json:"rate_percent,omitempty" doc:"FD/RD: annual rate in percent, up to 4 decimals"`
	Compounding  string `json:"compounding,omitempty" enum:"monthly,quarterly,half_yearly,yearly,simple," doc:"FD (default quarterly); an RD compounds quarterly"`
	TenureMonths int    `json:"tenure_months,omitempty" minimum:"0" maximum:"1200"`
	TenureDays   int    `json:"tenure_days,omitempty" minimum:"0" maximum:"365" doc:"FD only"`
	BankMaturity string `json:"bank_maturity,omitempty" doc:"FD/RD: the bank's maturity figure, shown \"as per bank\""`
	// PPF / EPF estimate.
	ProjectionRatePercent  string `json:"projection_rate_percent,omitempty" doc:"PPF/EPF: the stated rate for the estimate"`
	ProjectionContribution string `json:"projection_contribution,omitempty" doc:"PPF/EPF: the amount added each year in the estimate"`
	// SIP.
	SIP *HoldingSIPInput `json:"sip,omitempty"`
	// Opening flow.
	OpeningAmount        string     `json:"opening_amount,omitempty" doc:"Not FD: an opening invest flow on started_on (an FD always opens with its principal)"`
	OpeningUnits         string     `json:"opening_units,omitempty" doc:"Units bought in the opening flow (up to 4 decimals)"`
	OpeningTransactionID *uuid.UUID `json:"opening_transaction_id,omitempty" doc:"Your transaction (money out, same amount and currency) behind the opening flow"`
	Notes                string     `json:"notes,omitempty" maxLength:"2000"`
}

// HoldingPatch edits a holding (versioned). Omitted fields stay as they
// are; an empty string clears an optional text, date or amount. The type,
// currency, start date and an FD's principal or an RD's installment cannot
// change (archive it and add it again).
type HoldingPatch struct {
	Version                int32            `json:"version"`
	Label                  *string          `json:"label,omitempty" maxLength:"200"`
	GoldForm               *string          `json:"gold_form,omitempty" enum:"physical,digital,sgb"`
	InstitutionLabel       *string          `json:"institution_label,omitempty" maxLength:"200"`
	RefLast4               *string          `json:"ref_last4,omitempty" maxLength:"40"`
	LinkedAccountID        *string          `json:"linked_account_id,omitempty" doc:"An account ID, or \"\" to unlink"`
	CountedInAccount       *bool            `json:"counted_in_account,omitempty"`
	MaturityDate           *string          `json:"maturity_date,omitempty" doc:"Not FD/RD"`
	RatePercent            *string          `json:"rate_percent,omitempty"`
	Compounding            *string          `json:"compounding,omitempty" enum:"monthly,quarterly,half_yearly,yearly,simple"`
	TenureMonths           *int             `json:"tenure_months,omitempty" minimum:"0" maximum:"1200"`
	TenureDays             *int             `json:"tenure_days,omitempty" minimum:"0" maximum:"365"`
	BankMaturity           *string          `json:"bank_maturity,omitempty" doc:"\"\" removes the bank's figure"`
	ProjectionRatePercent  *string          `json:"projection_rate_percent,omitempty" doc:"\"\" removes the estimate"`
	ProjectionContribution *string          `json:"projection_contribution,omitempty"`
	SIP                    *HoldingSIPInput `json:"sip,omitempty"`
	ClearSIP               bool             `json:"clear_sip,omitempty"`
	Notes                  *string          `json:"notes,omitempty" maxLength:"2000"`
}

// HoldingVersionInput carries the version for state changes.
type HoldingVersionInput struct {
	Version int32 `json:"version"`
}

// HoldingCloseInput closes a holding that was redeemed or sold.
type HoldingCloseInput struct {
	Version int32  `json:"version"`
	Date    string `json:"date" doc:"YYYY-MM-DD, not before the start date and not in the future"`
}

// HoldingTermsDTO are the stored terms, for editing.
type HoldingTermsDTO struct {
	Amount                 *apitypes.Money `json:"amount,omitempty" doc:"FD principal or RD installment"`
	RatePercent            *string         `json:"rate_percent,omitempty"`
	Compounding            *string         `json:"compounding,omitempty" enum:"monthly,quarterly,half_yearly,yearly,simple"`
	TenureMonths           *int16          `json:"tenure_months,omitempty"`
	TenureDays             *int16          `json:"tenure_days,omitempty"`
	BankMaturity           *apitypes.Money `json:"bank_maturity,omitempty"`
	ProjectionRatePercent  *string         `json:"projection_rate_percent,omitempty"`
	ProjectionContribution *apitypes.Money `json:"projection_contribution,omitempty"`
	MaturityDate           *string         `json:"maturity_date,omitempty"`
}

// HoldingChainLink is one deposit in a renewal chain.
type HoldingChainLink struct {
	ID           uuid.UUID `json:"id"`
	Label        string    `json:"label"`
	StartedOn    string    `json:"started_on"`
	MaturityDate *string   `json:"maturity_date,omitempty"`
	Status       string    `json:"status" enum:"active,matured,closed,renewed"`
	Current      bool      `json:"current" doc:"The holding being viewed"`
}

// HoldingValuePoint is one point of the values chart.
type HoldingValuePoint struct {
	Date  string         `json:"date"`
	Value apitypes.Money `json:"value"`
}

// HoldingActions says what the caller may do now.
type HoldingActions struct {
	Edit           bool `json:"edit"`
	AddFlow        bool `json:"add_flow"`
	AddValue       bool `json:"add_value"`
	RecordMaturity bool `json:"record_maturity" doc:"Record the payout or a renewal (active holdings with a maturity date)"`
	Renew          bool `json:"renew" doc:"FD and RD can be renewed"`
	Close          bool `json:"close"`
	Archive        bool `json:"archive"`
	Restore        bool `json:"restore"`
}

// HoldingDetailDTO is one holding with everything computed from it.
type HoldingDetailDTO struct {
	Holding     HoldingDTO              `json:"holding"`
	Notes       *string                 `json:"notes,omitempty"`
	Terms       HoldingTermsDTO         `json:"terms"`
	Maturity    *InvestmentMaturity     `json:"maturity,omitempty" doc:"FD/RD: as per these terms, and as per bank when entered"`
	Schedule    []InvestmentScheduleRow `json:"schedule" doc:"FD/RD maturity schedule"`
	Projection  *InvestmentProjection   `json:"projection,omitempty" doc:"PPF/EPF estimate at the stated rate"`
	Flows       []InvestmentFlowDTO     `json:"flows" doc:"Newest first, voided ones included"`
	Values      []InvestmentValueDTO    `json:"values" doc:"Newest first, voided ones included"`
	ValueSeries []HoldingValuePoint     `json:"value_series" doc:"Live values, oldest first (the values chart; one point per date: the latest entered that day)"`
	XIRR        InvestmentXIRR          `json:"xirr"`
	PutIn       apitypes.Money          `json:"put_in" doc:"invest + SIP + fees"`
	TakenOut    apitypes.Money          `json:"taken_out" doc:"redeem + payouts"`
	Chain       []HoldingChainLink      `json:"renewal_chain" doc:"Oldest first; one entry when it was never renewed"`
	Actions     HoldingActions          `json:"actions"`
	NotAdvice   string                  `json:"not_advice"`
}

const notAdvice = "Montra shows what the numbers are. It does not advise what to buy or sell."

// checkAccount validates a linked account: the caller's, an asset (not a
// card or loan), not closed, in the holding's currency.
func checkAccount(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, cur string) error {
	var acur, status string
	var liability bool
	err := tx.QueryRow(ctx, `select currency, status, is_liability from financial_accounts where id = $1 and user_id = $2`, id, uid).
		Scan(&acur, &status, &liability)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.linked_account_id", "Choose one of your accounts.")
	}
	if err != nil {
		return err
	}
	if liability || status == "closed" || acur != cur {
		return apperr.Rule("account_not_eligible", "Link an asset account in the holding's currency that is not closed.",
			map[string]string{"account_currency": acur})
	}
	return nil
}

func sipFromInput(h *holding, in *HoldingSIPInput) error {
	if in == nil {
		h.SIPAmount, h.SIPDay, h.SIPStart, h.SIPEnd = nil, nil, nil, nil
		return nil
	}
	if invcalc.IsDeposit(h.Type) {
		return apperr.FieldError("body.sip", "An FD has no SIP and an RD's installments come from its terms.")
	}
	a, err := amount("body.sip.amount", in.Amount, h.Currency)
	if err != nil {
		return err
	}
	if in.Day < 1 || in.Day > 28 {
		return apperr.FieldError("body.sip.day", "Choose a day from 1 to 28.")
	}
	start, err := parseDate("body.sip.start", in.Start)
	if err != nil {
		return err
	}
	var end *time.Time
	if in.End != "" {
		e, err := parseDate("body.sip.end", in.End)
		if err != nil {
			return err
		}
		if e.Before(start) {
			return apperr.FieldError("body.sip.end", "The end must be on or after the start.")
		}
		end = &e
	}
	day := in.Day
	h.SIPAmount, h.SIPDay, h.SIPStart, h.SIPEnd = &a, &day, &start, end
	return nil
}

func projectionFromInput(h *holding, rate, contrib string) error {
	if rate == "" {
		if contrib != "" {
			return apperr.FieldError("body.projection_rate_percent", "Enter the stated rate for the estimate.")
		}
		h.ProjectionRatePPM, h.ProjectionContrib = nil, nil
		return nil
	}
	if !invcalc.Projectable(h.Type) {
		return apperr.FieldError("body.projection_rate_percent", "Estimates are for PPF and EPF.")
	}
	ppm, err := rateField("body.projection_rate_percent", rate)
	if err != nil {
		return err
	}
	h.ProjectionRatePPM, h.ProjectionContrib = &ppm, nil
	if contrib != "" {
		c, err := finance.ParseSignedAmount("body.projection_contribution", contrib, h.Currency)
		if err != nil {
			return err
		}
		if c < 0 {
			return apperr.FieldError("body.projection_contribution", "Amount must be positive.")
		}
		h.ProjectionContrib = &c
	}
	return nil
}

func bankFromInput(h *holding, s string) error {
	if s == "" {
		h.BankMaturity = nil
		return nil
	}
	if !invcalc.IsDeposit(h.Type) {
		return apperr.FieldError("body.bank_maturity", "The bank's figure is for FD and RD.")
	}
	b, err := amount("body.bank_maturity", s, h.Currency)
	if err != nil {
		return err
	}
	h.BankMaturity = &b
	return nil
}

func maturityFromInput(h *holding, s string) error {
	if s == "" {
		if !invcalc.IsDeposit(h.Type) {
			h.MaturityDate = nil
		}
		return nil
	}
	if invcalc.IsDeposit(h.Type) {
		return apperr.FieldError("body.maturity_date", "An FD's or RD's maturity date follows from its tenure.")
	}
	d, err := parseDate("body.maturity_date", s)
	if err != nil {
		return err
	}
	if d.Before(h.StartedOn) {
		return apperr.FieldError("body.maturity_date", "The maturity date must be on or after the start date.")
	}
	h.MaturityDate = &d
	return nil
}

// insertHolding stores a validated holding and returns its ID.
func insertHolding(ctx context.Context, tx pgx.Tx, h *holding) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `insert into investment_holdings (user_id, holding_type, gold_form, label, institution_label, ref_last4, currency,
		linked_account_id, counted_in_account, started_on, maturity_date, principal_minor, installment_minor, rate_ppm, compounding, tenure_months,
		tenure_days, bank_maturity_minor, projection_rate_ppm, projection_contribution_minor, sip_amount_minor, sip_day, sip_start, sip_end,
		renewed_from_id, notes)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26) returning id`,
		h.UserID, h.Type, h.GoldForm, h.Label, h.Institution, h.RefLast4, h.Currency, h.AccountID, h.CountedInAccount, h.StartedOn, h.MaturityDate,
		h.Principal, h.Installment, h.RatePPM, h.Compounding, h.TenureMonths, h.TenureDays, h.BankMaturity, h.ProjectionRatePPM, h.ProjectionContrib,
		h.SIPAmount, h.SIPDay, h.SIPStart, h.SIPEnd, h.RenewedFromID, h.Notes).Scan(&id)
	return id, err
}

// Create adds a holding (idempotent). An FD opens with an invest flow of
// its principal on its start date; other types may give an opening
// amount.
func (s *Service) Create(ctx context.Context, key string, in HoldingInput) (*HoldingDetailDTO, bool, error) {
	if !invcalc.ValidType(in.HoldingType) {
		return nil, false, apperr.FieldError("body.holding_type", "Choose a holding type.")
	}
	h := &holding{Type: in.HoldingType, Currency: in.Currency, Status: StatusActive, CountedInAccount: in.CountedInAccount}
	if _, err := amount("body.currency", "1", in.Currency); err != nil {
		return nil, false, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	var err error
	lbl, err := labelText("body.label", in.Label, 120)
	if err != nil {
		return nil, false, err
	}
	if lbl == nil {
		return nil, false, apperr.FieldError("body.label", "Enter a label.")
	}
	h.Label = *lbl
	if h.Institution, err = labelText("body.institution_label", in.InstitutionLabel, 120); err != nil {
		return nil, false, err
	}
	if h.RefLast4, err = refLast4("body.ref_last4", in.RefLast4); err != nil {
		return nil, false, err
	}
	if h.Notes, err = cleanText("body.notes", in.Notes, 1000); err != nil {
		return nil, false, err
	}
	switch {
	case in.HoldingType == invcalc.TypeGold && in.GoldForm == "":
		return nil, false, apperr.FieldError("body.gold_form", "Choose physical, digital or sovereign gold bonds.")
	case in.HoldingType != invcalc.TypeGold && in.GoldForm != "":
		return nil, false, apperr.FieldError("body.gold_form", "Only gold has a form.")
	case in.GoldForm != "":
		g := in.GoldForm
		h.GoldForm = &g
	}
	if h.StartedOn, err = parseDate("body.started_on", in.StartedOn); err != nil {
		return nil, false, err
	}
	if in.CountedInAccount && in.LinkedAccountID == nil {
		return nil, false, apperr.FieldError("body.counted_in_account", "Link the account whose balance stands for this holding.")
	}
	h.AccountID = in.LinkedAccountID
	if invcalc.IsDeposit(h.Type) {
		if err := termsFromInput(h, in.Amount, in.RatePercent, in.Compounding, in.TenureMonths, in.TenureDays); err != nil {
			return nil, false, err
		}
		if err := bankFromInput(h, in.BankMaturity); err != nil {
			return nil, false, err
		}
		if in.MaturityDate != "" {
			return nil, false, apperr.FieldError("body.maturity_date", "An FD's or RD's maturity date follows from its tenure.")
		}
	} else {
		if in.Amount != "" || in.RatePercent != "" || in.BankMaturity != "" || in.Compounding != "" || in.TenureMonths != 0 || in.TenureDays != 0 {
			return nil, false, apperr.FieldError("body.rate_percent", "Deposit terms are for FD and RD.")
		}
		if err := maturityFromInput(h, in.MaturityDate); err != nil {
			return nil, false, err
		}
	}
	if err := projectionFromInput(h, in.ProjectionRatePercent, in.ProjectionContribution); err != nil {
		return nil, false, err
	}
	if err := sipFromInput(h, in.SIP); err != nil {
		return nil, false, err
	}
	var opening int64
	var openingUnits *string
	switch {
	case h.Type == invcalc.TypeFD:
		opening = *h.Principal
		if in.OpeningAmount != "" {
			return nil, false, apperr.FieldError("body.opening_amount", "An FD opens with its principal.")
		}
	case in.OpeningAmount != "":
		if h.Type == invcalc.TypeRD {
			return nil, false, apperr.FieldError("body.opening_amount", "Record an RD's installments as they are paid.")
		}
		if opening, err = amount("body.opening_amount", in.OpeningAmount, h.Currency); err != nil {
			return nil, false, err
		}
	case in.OpeningTransactionID != nil || in.OpeningUnits != "":
		return nil, false, apperr.FieldError("body.opening_amount", "Enter the opening amount.")
	}
	if in.OpeningUnits != "" {
		u, err := decimalField("body.opening_units", in.OpeningUnits, invcalc.MaxUnitPlaces, "units")
		if err != nil {
			return nil, false, err
		}
		us := invcalc.TrimDecimal(u, invcalc.MaxUnitPlaces)
		openingUnits = &us
	}
	return idemDetail(ctx, s, key, "investments.holdings.create", in, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		h.UserID = uid
		if err := checkHoldingCap(ctx, tx, uid); err != nil {
			return uuid.Nil, err
		}
		if h.AccountID != nil {
			if err := checkAccount(ctx, tx, uid, *h.AccountID, h.Currency); err != nil {
				return uuid.Nil, err
			}
		}
		id, err := insertHolding(ctx, tx, h)
		if err != nil {
			return uuid.Nil, err
		}
		h.ID = id
		if opening > 0 {
			f := flowRow{HoldingID: id, Kind: invcalc.FlowInvest, Date: h.StartedOn, Amount: opening, Units: openingUnits, TxID: in.OpeningTransactionID,
				Source: "opening"}
			if err := insertFlow(ctx, tx, uid, h, &f, "body.opening_transaction_id"); err != nil {
				return uuid.Nil, err
			}
		}
		return id, record(ctx, tx, uid, "investment_holding", id, "created", map[string]any{"holding_type": h.Type, "currency": h.Currency})
	})
}

// idemDetail runs an idempotent create that returns a holding ID and
// answers with the holding's detail (read after the create, so a replay
// shows the current state).
func idemDetail(ctx context.Context, s *Service, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error)) (*HoldingDetailDTO,
	bool, error) {
	id, replayed, err := idem(ctx, s, key, op, req, fn)
	if err != nil {
		return nil, false, err
	}
	d, err := s.Get(ctx, *id)
	return d, replayed, err
}

// Get returns one holding with its maths, flows, values and XIRR.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*HoldingDetailDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *HoldingDetailDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) detailInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*HoldingDetailDTO, error) {
	h, err := loadHolding(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	b, err := loadBook(ctx, tx, uid, []uuid.UUID{id}, true)
	if err != nil {
		return nil, err
	}
	dto := b.toDTO(h, today)
	t := b.totalsAt(h.ID, today)
	out := &HoldingDetailDTO{Holding: dto, Notes: h.Notes, Maturity: maturityOf(h), Schedule: schedule(h), XIRR: b.holdingXIRR(h, today),
		PutIn: money(t.PutIn, h.Currency), TakenOut: money(t.TakenOut, h.Currency), NotAdvice: notAdvice,
		Projection: projectionOf(h, dto.Value.Amount.AmountMinor, today)}
	out.Terms = HoldingTermsDTO{TenureMonths: h.TenureMonths, TenureDays: h.TenureDays, Compounding: h.Compounding,
		BankMaturity: moneyP(h.BankMaturity, h.Currency), ProjectionContribution: moneyP(h.ProjectionContrib, h.Currency), MaturityDate: dateStrP(h.MaturityDate)}
	if h.Principal != nil {
		out.Terms.Amount = moneyP(h.Principal, h.Currency)
	} else if h.Installment != nil {
		out.Terms.Amount = moneyP(h.Installment, h.Currency)
	}
	if h.RatePPM != nil {
		r := invcalc.RatePercent(*h.RatePPM)
		out.Terms.RatePercent = &r
	}
	if h.ProjectionRatePPM != nil {
		r := invcalc.RatePercent(*h.ProjectionRatePPM)
		out.Terms.ProjectionRatePercent = &r
	}
	if out.Flows, err = flowDTOs(ctx, tx, uid, h, b.flows[h.ID]); err != nil {
		return nil, err
	}
	out.Values = valueDTOs(h, b.values[h.ID])
	out.ValueSeries = []HoldingValuePoint{}
	vs := b.values[h.ID]
	for i := len(vs) - 1; i >= 0; i-- {
		v := vs[i]
		if v.VoidedAt != nil {
			continue
		}
		p := HoldingValuePoint{Date: dateStr(v.Date), Value: money(v.Value, h.Currency)}
		if n := len(out.ValueSeries); n > 0 && out.ValueSeries[n-1].Date == p.Date {
			out.ValueSeries[n-1] = p
		} else {
			out.ValueSeries = append(out.ValueSeries, p)
		}
	}
	if out.Chain, err = renewalChain(ctx, tx, uid, h); err != nil {
		return nil, err
	}
	active, archived := h.Status == StatusActive && h.ArchivedAt == nil, h.ArchivedAt != nil
	out.Actions = HoldingActions{Edit: !archived, AddFlow: !archived, AddValue: active, RecordMaturity: active && h.MaturityDate != nil,
		Renew: active && h.MaturityDate != nil && invcalc.IsDeposit(h.Type), Close: active, Archive: !archived, Restore: archived}
	return out, nil
}

// renewalChain walks renewed_from_id back to the first deposit and the
// renewals forward from it (bounded).
func renewalChain(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding) ([]HoldingChainLink, error) {
	rows, err := tx.Query(ctx, `with recursive back as (
			select id, renewed_from_id, 0 as depth from investment_holdings where id = $1 and user_id = $2
			union all select p.id, p.renewed_from_id, b.depth + 1 from investment_holdings p join back b on p.id = b.renewed_from_id
			where b.depth < 200),
		root as (select id from back order by depth desc limit 1),
		fwd as (
			select h.id, 0 as n from investment_holdings h where h.id = (select id from root)
			union all select c.id, f.n + 1 from investment_holdings c join fwd f on c.renewed_from_id = f.id where f.n < 400)
		select h.id, h.label, h.started_on, h.maturity_date, h.status from fwd join investment_holdings h on h.id = fwd.id order by fwd.n`, h.ID, uid)
	if err != nil {
		return nil, err
	}
	out := []HoldingChainLink{}
	for rows.Next() {
		var l HoldingChainLink
		var start time.Time
		var mat *time.Time
		if err := rows.Scan(&l.ID, &l.Label, &start, &mat, &l.Status); err != nil {
			rows.Close()
			return nil, err
		}
		l.StartedOn, l.MaturityDate, l.Current = dateStr(start), dateStrP(mat), l.ID == h.ID
		out = append(out, l)
	}
	rows.Close()
	return out, rows.Err()
}

// HoldingListFilter filters the holdings list.
type HoldingListFilter struct {
	Status string `query:"status" enum:"open,ended,archived,all," doc:"open (default): active; ended: matured, closed or renewed; archived; all"`
	Type   string `query:"type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other,"`
}

// List returns the caller's holdings (at most 500 per status filter).
func (s *Service) List(ctx context.Context, f HoldingListFilter) ([]HoldingDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []HoldingDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		hs, today, b, err := s.loadAll(ctx, tx, uid, f.Status, f.Type)
		if err != nil {
			return err
		}
		for _, h := range hs {
			out = append(out, b.toDTO(h, today))
		}
		return nil
	})
	return out, database.MapError(err)
}

// loadAll reads the caller's holdings for a status filter with their book.
func (s *Service) loadAll(ctx context.Context, tx pgx.Tx, uid uuid.UUID, status, typ string) ([]*holding, time.Time, *book, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, time.Time{}, nil, err
	}
	where := `h.archived_at is null and h.status = 'active'`
	switch status {
	case "ended":
		where = `h.archived_at is null and h.status <> 'active'`
	case "archived":
		where = `h.archived_at is not null`
	case "all":
		where = `true`
	case "nonarchived":
		where = `h.archived_at is null`
	}
	rows, err := tx.Query(ctx, `select `+holdingCols+holdingFrom+` where h.user_id = $1 and `+where+` and ($2 = '' or h.holding_type = $2)
		order by h.maturity_date nulls last, h.created_at desc limit 500`, uid, typ)
	if err != nil {
		return nil, time.Time{}, nil, err
	}
	hs := []*holding{}
	ids := []uuid.UUID{}
	for rows.Next() {
		h, err := scanHolding(rows)
		if err != nil {
			rows.Close()
			return nil, time.Time{}, nil, err
		}
		hs = append(hs, h)
		ids = append(ids, h.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, nil, err
	}
	// Lists and the portfolio value as of today: the latest value on or
	// before today is all they read (XIRR needs every live flow).
	today := s.today(u.Loc)
	b, err := loadBookWith(ctx, tx, uid, ids, bookOpts{valuesAsOf: &today})
	return hs, today, b, err
}

// mutate runs a versioned change to one holding and returns its detail.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, h *holding) error) (*HoldingDetailDTO,
	error) {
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
		if h.Version != version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, h); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update investment_holdings set version = version + 1 where id = $1`, id)
	return err
}

// Update edits a holding (versioned).
func (s *Service) Update(ctx context.Context, id uuid.UUID, in HoldingPatch) (*HoldingDetailDTO, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, h *holding) error {
		if h.ArchivedAt != nil {
			return apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
		}
		var err error
		if in.Label != nil {
			lbl, err := labelText("body.label", *in.Label, 120)
			if err != nil {
				return err
			}
			if lbl == nil {
				return apperr.FieldError("body.label", "Enter a label.")
			}
			h.Label = *lbl
		}
		if in.GoldForm != nil {
			if h.Type != invcalc.TypeGold {
				return apperr.FieldError("body.gold_form", "Only gold has a form.")
			}
			g := *in.GoldForm
			h.GoldForm = &g
		}
		if in.InstitutionLabel != nil {
			if h.Institution, err = labelText("body.institution_label", *in.InstitutionLabel, 120); err != nil {
				return err
			}
		}
		if in.RefLast4 != nil {
			if h.RefLast4, err = refLast4("body.ref_last4", *in.RefLast4); err != nil {
				return err
			}
		}
		if in.Notes != nil {
			if h.Notes, err = cleanText("body.notes", *in.Notes, 1000); err != nil {
				return err
			}
		}
		if in.LinkedAccountID != nil {
			if *in.LinkedAccountID == "" {
				h.AccountID = nil
			} else {
				aid, err := uuid.Parse(*in.LinkedAccountID)
				if err != nil {
					return apperr.FieldError("body.linked_account_id", "Choose one of your accounts.")
				}
				if h.AccountID == nil || *h.AccountID != aid {
					if err := checkAccount(ctx, tx, uid, aid, h.Currency); err != nil {
						return err
					}
				}
				h.AccountID = &aid
			}
		}
		if in.CountedInAccount != nil {
			h.CountedInAccount = *in.CountedInAccount
		}
		if h.AccountID == nil {
			if in.CountedInAccount != nil && *in.CountedInAccount {
				return apperr.FieldError("body.counted_in_account", "Link the account whose balance stands for this holding.")
			}
			h.CountedInAccount = false
		}
		if in.MaturityDate != nil {
			if err := maturityFromInput(h, *in.MaturityDate); err != nil {
				return err
			}
		}
		if invcalc.IsDeposit(h.Type) {
			if in.RatePercent != nil || in.Compounding != nil || in.TenureMonths != nil || in.TenureDays != nil {
				if h.Status != StatusActive {
					return apperr.ConflictCode("holding_ended", "This holding has ended; its terms stay as they were.", nil)
				}
				rate, comp := invcalc.RatePercent(*h.RatePPM), deref(h.Compounding)
				months, days := int(*h.TenureMonths), int(*h.TenureDays)
				if in.RatePercent != nil {
					rate = *in.RatePercent
				}
				if in.Compounding != nil {
					if h.Type == invcalc.TypeRD {
						return apperr.FieldError("body.compounding", "An RD compounds quarterly.")
					}
					comp = *in.Compounding
				}
				if in.TenureMonths != nil {
					months = *in.TenureMonths
				}
				if in.TenureDays != nil {
					if h.Type == invcalc.TypeRD && *in.TenureDays != 0 {
						return apperr.FieldError("body.tenure_days", "An RD's tenure is in months.")
					}
					days = *in.TenureDays
				}
				amt := ""
				if h.Principal != nil {
					amt = moneyfmt.Format(*h.Principal, h.Currency)
				} else if h.Installment != nil {
					amt = moneyfmt.Format(*h.Installment, h.Currency)
				}
				if err := termsFromInput(h, amt, rate, comp, months, days); err != nil {
					return err
				}
			}
		} else if in.RatePercent != nil || in.Compounding != nil || in.TenureMonths != nil || in.TenureDays != nil {
			return apperr.FieldError("body.rate_percent", "Deposit terms are for FD and RD.")
		}
		if in.BankMaturity != nil {
			if err := bankFromInput(h, *in.BankMaturity); err != nil {
				return err
			}
		}
		if in.ProjectionRatePercent != nil || in.ProjectionContribution != nil {
			rate, contrib := "", ""
			if h.ProjectionRatePPM != nil {
				rate = invcalc.RatePercent(*h.ProjectionRatePPM)
			}
			if h.ProjectionContrib != nil {
				contrib = moneyfmt.Format(*h.ProjectionContrib, h.Currency)
			}
			if in.ProjectionRatePercent != nil {
				rate = *in.ProjectionRatePercent
			}
			if in.ProjectionContribution != nil {
				contrib = *in.ProjectionContribution
			}
			if err := projectionFromInput(h, rate, contrib); err != nil {
				return err
			}
		}
		if in.ClearSIP {
			_ = sipFromInput(h, nil)
		} else if in.SIP != nil {
			if err := sipFromInput(h, in.SIP); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `update investment_holdings set label = $2, gold_form = $3, institution_label = $4, ref_last4 = $5, notes = $6,
			linked_account_id = $7, counted_in_account = $8, maturity_date = $9, rate_ppm = $10, compounding = $11, tenure_months = $12,
			tenure_days = $13, bank_maturity_minor = $14, projection_rate_ppm = $15, projection_contribution_minor = $16, sip_amount_minor = $17,
			sip_day = $18, sip_start = $19, sip_end = $20, version = version + 1 where id = $1`,
			h.ID, h.Label, h.GoldForm, h.Institution, h.RefLast4, h.Notes, h.AccountID, h.CountedInAccount, h.MaturityDate, h.RatePPM, h.Compounding,
			h.TenureMonths, h.TenureDays, h.BankMaturity, h.ProjectionRatePPM, h.ProjectionContrib, h.SIPAmount, h.SIPDay, h.SIPStart, h.SIPEnd)
		if err != nil {
			return err
		}
		return record(ctx, tx, uid, "investment_holding", h.ID, "updated", map[string]any{"fields": patchedFields(in)})
	})
}

func patchedFields(in HoldingPatch) []string {
	out := []string{}
	add := func(set bool, name string) {
		if set {
			out = append(out, name)
		}
	}
	add(in.Label != nil, "label")
	add(in.GoldForm != nil, "gold_form")
	add(in.InstitutionLabel != nil, "institution_label")
	add(in.RefLast4 != nil, "ref_last4")
	add(in.LinkedAccountID != nil, "linked_account_id")
	add(in.CountedInAccount != nil, "counted_in_account")
	add(in.MaturityDate != nil, "maturity_date")
	add(in.RatePercent != nil, "rate_percent")
	add(in.Compounding != nil, "compounding")
	add(in.TenureMonths != nil, "tenure_months")
	add(in.TenureDays != nil, "tenure_days")
	add(in.BankMaturity != nil, "bank_maturity")
	add(in.ProjectionRatePercent != nil || in.ProjectionContribution != nil, "projection")
	add(in.SIP != nil || in.ClearSIP, "sip")
	add(in.Notes != nil, "notes")
	return out
}

// Archive hides a holding from lists and totals (history is kept).
func (s *Service) Archive(ctx context.Context, id uuid.UUID, in HoldingVersionInput) (*HoldingDetailDTO, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, h *holding) error {
		if h.ArchivedAt != nil {
			return apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
		}
		if _, err := tx.Exec(ctx, `update investment_holdings set archived_at = now(), version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, uid, "investment_holding", id, "archived", nil)
	})
}

// Restore brings an archived holding back (it counts toward the cap again).
func (s *Service) Restore(ctx context.Context, id uuid.UUID, in HoldingVersionInput) (*HoldingDetailDTO, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, h *holding) error {
		if h.ArchivedAt == nil {
			return apperr.ConflictCode("holding_not_archived", "This holding is not archived.", nil)
		}
		if err := checkHoldingCap(ctx, tx, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update investment_holdings set archived_at = null, version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, uid, "investment_holding", id, "restored", nil)
	})
}

// Close marks a holding redeemed or sold on a date (it counts 0 from then).
func (s *Service) Close(ctx context.Context, id uuid.UUID, in HoldingCloseInput) (*HoldingDetailDTO, error) {
	d, err := parseDate("body.date", in.Date)
	if err != nil {
		return nil, err
	}
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, h *holding) error {
		if err := s.checkEndDate(ctx, tx, uid, h, d); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update investment_holdings set status = 'closed', closed_on = $2, version = version + 1 where id = $1`, id, d); err != nil {
			return err
		}
		return record(ctx, tx, uid, "investment_holding", id, "closed", map[string]any{"date": dateStr(d)})
	})
}

func (s *Service) checkEndDate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, h *holding, d time.Time) error {
	if h.ArchivedAt != nil {
		return apperr.ConflictCode("holding_archived", "Restore this holding before changing it.", nil)
	}
	if h.Status != StatusActive {
		return apperr.ConflictCode("holding_ended", "This holding has ended; its terms stay as they were.", nil)
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return err
	}
	if d.Before(h.StartedOn) || d.After(s.today(u.Loc)) {
		return apperr.FieldError("body.date", "Choose a date from the start date to today.")
	}
	return nil
}
