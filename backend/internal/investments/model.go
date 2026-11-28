package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Holding statuses.
const (
	StatusActive  = "active"
	StatusMatured = "matured" // paid out at maturity
	StatusClosed  = "closed"  // redeemed or sold
	StatusRenewed = "renewed" // continued by a renewal holding
)

// holding is one investment_holdings row.
type holding struct {
	ID                 uuid.UUID
	UserID             uuid.UUID
	Type               string
	GoldForm           *string
	Label              string
	Institution        *string
	RefLast4           *string
	Currency           string
	AccountID          *uuid.UUID
	CountedInAccount   bool
	StartedOn          time.Time
	MaturityDate       *time.Time
	Principal          *int64
	Installment        *int64
	RatePPM            *int64
	Compounding        *string
	TenureMonths       *int16
	TenureDays         *int16
	BankMaturity       *int64
	ProjectionRatePPM  *int64
	ProjectionContrib  *int64
	SIPAmount          *int64
	SIPDay             *int16
	SIPStart           *time.Time
	SIPEnd             *time.Time
	Status             string
	ArchivedAt         *time.Time
	ClosedOn           *time.Time
	MaturityAction     *string
	RenewedFromID      *uuid.UUID
	Notes              *string
	Version            int32
	CreatedAt          time.Time
	UpdatedAt          time.Time
	RenewedToID        *uuid.UUID // derived: the renewal that continues it
	AccountName        *string    // derived: the linked account's name
	AccountType        *string
	AccountStatus      *string
	AccountIsLiability *bool
}

const holdingCols = `h.id, h.user_id, h.holding_type, h.gold_form, h.label, h.institution_label, h.ref_last4, h.currency, h.linked_account_id,
	h.counted_in_account, h.started_on, h.maturity_date, h.principal_minor, h.installment_minor, h.rate_ppm, h.compounding, h.tenure_months,
	h.tenure_days, h.bank_maturity_minor, h.projection_rate_ppm, h.projection_contribution_minor, h.sip_amount_minor, h.sip_day, h.sip_start,
	h.sip_end, h.status, h.archived_at, h.closed_on, h.maturity_action, h.renewed_from_id, h.notes, h.version, h.created_at, h.updated_at,
	(select r.id from investment_holdings r where r.renewed_from_id = h.id), a.name, a.account_type, a.status, a.is_liability`

const holdingFrom = ` from investment_holdings h left join financial_accounts a on a.id = h.linked_account_id`

func scanHolding(r pgx.Row) (*holding, error) {
	var h holding
	var rate, prate *int32
	if err := r.Scan(&h.ID, &h.UserID, &h.Type, &h.GoldForm, &h.Label, &h.Institution, &h.RefLast4, &h.Currency, &h.AccountID,
		&h.CountedInAccount, &h.StartedOn, &h.MaturityDate, &h.Principal, &h.Installment, &rate, &h.Compounding, &h.TenureMonths,
		&h.TenureDays, &h.BankMaturity, &prate, &h.ProjectionContrib, &h.SIPAmount, &h.SIPDay, &h.SIPStart,
		&h.SIPEnd, &h.Status, &h.ArchivedAt, &h.ClosedOn, &h.MaturityAction, &h.RenewedFromID, &h.Notes, &h.Version, &h.CreatedAt, &h.UpdatedAt,
		&h.RenewedToID, &h.AccountName, &h.AccountType, &h.AccountStatus, &h.AccountIsLiability); err != nil {
		return nil, err
	}
	if rate != nil {
		v := int64(*rate)
		h.RatePPM = &v
	}
	if prate != nil {
		v := int64(*prate)
		h.ProjectionRatePPM = &v
	}
	return &h, nil
}

// loadHolding reads one of the caller's holdings (RLS), optionally
// locking it. Anything else answers 404.
func loadHolding(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*holding, error) {
	q := `select ` + holdingCols + holdingFrom + ` where h.id = $1 and h.user_id = $2`
	if lock {
		q += ` for update of h`
	}
	h, err := scanHolding(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("holding")
	}
	return h, err
}

// ---------------------------------------------------------------- DTOs

// HoldingAccountRef is the linked account.
type HoldingAccountRef struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	AccountType string    `json:"account_type"`
	Status      string    `json:"status" enum:"active,archived,closed"`
}

// HoldingValueDTO is a holding's value on a date and where it comes from.
type HoldingValueDTO struct {
	Amount  apitypes.Money `json:"amount"`
	Source  string         `json:"source" enum:"recorded,cost,closed" doc:"recorded: the latest value you entered on or before the date; cost: no value entered yet, so the net invested amount (money put in − money taken out, not below 0); closed: the holding ended on or before the date (0)"`
	AsOf    *string        `json:"as_of,omitempty" doc:"The date of the recorded value"`
	DaysOld *int           `json:"days_old,omitempty"`
	Stale   bool           `json:"stale" doc:"The recorded value is older than 90 days (shown with its date and a stale badge)"`
}

// HoldingSIPDTO is a monthly schedule (a SIP, or an RD's installments).
type HoldingSIPDTO struct {
	Amount apitypes.Money `json:"amount"`
	Day    int16          `json:"day" doc:"Day of the month (1-28)"`
	Start  string         `json:"start"`
	End    *string        `json:"end,omitempty"`
}

// HoldingMaturitySummary is the maturity shown in lists.
type HoldingMaturitySummary struct {
	Date      string          `json:"date"`
	Value     *apitypes.Money `json:"value,omitempty" doc:"FD/RD: the bank's figure when entered, else as per these terms"`
	Basis     string          `json:"basis" enum:"terms,bank,none" doc:"terms: computed as per these terms; bank: the bank's figure (as per bank); none: a date only"`
	DaysLeft  int             `json:"days_left" doc:"Negative after the maturity date"`
	Due       bool            `json:"due" doc:"The maturity date has come and no payout or renewal is recorded yet"`
	Reminders []int           `json:"reminders" doc:"Days before the date a reminder is sent (30 and 7) for deposits"`
}

// HoldingDTO is a holding as listed.
type HoldingDTO struct {
	ID               uuid.UUID               `json:"id"`
	HoldingType      string                  `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	GoldForm         *string                 `json:"gold_form,omitempty" enum:"physical,digital,sgb"`
	Label            string                  `json:"label"`
	InstitutionLabel *string                 `json:"institution_label,omitempty"`
	RefLast4         *string                 `json:"ref_last4,omitempty" doc:"At most the last 4 characters of an account or folio number"`
	Currency         string                  `json:"currency"`
	LinkedAccount    *HoldingAccountRef      `json:"linked_account,omitempty"`
	CountedInAccount bool                    `json:"counted_in_account" doc:"The linked account's balance already stands for this holding: net worth counts the account, not the holding (ADR-062)"`
	StartedOn        string                  `json:"started_on"`
	Status           string                  `json:"status" enum:"active,matured,closed,renewed"`
	ClosedOn         *string                 `json:"closed_on,omitempty"`
	Archived         bool                    `json:"archived"`
	RenewedFromID    *uuid.UUID              `json:"renewed_from_id,omitempty"`
	RenewedToID      *uuid.UUID              `json:"renewed_to_id,omitempty"`
	Value            HoldingValueDTO         `json:"value" doc:"As of today in your time zone"`
	NetInvested      apitypes.Money          `json:"net_invested" doc:"Money put in (invest, SIP, fees) − money taken out (redeem, payouts), from live flows up to today"`
	Gain             apitypes.Money          `json:"gain" doc:"value − net invested"`
	Maturity         *HoldingMaturitySummary `json:"maturity,omitempty"`
	SIP              *HoldingSIPDTO          `json:"sip,omitempty"`
	Version          int32                   `json:"version"`
	CreatedAt        time.Time               `json:"created_at"`
}

// InvestmentFlowTxRef is the transaction a flow is linked to.
type InvestmentFlowTxRef struct {
	ID          uuid.UUID      `json:"id"`
	LocalDate   string         `json:"local_date"`
	Amount      apitypes.Money `json:"amount"`
	Description *string        `json:"description,omitempty"`
	AccountID   uuid.UUID      `json:"account_id"`
	Status      string         `json:"status" doc:"The transaction's status (a voided or deleted transaction keeps the flow; unlink by voiding the flow)"`
	Deleted     bool           `json:"deleted"`
}

// InvestmentFlowDTO is one cash flow.
type InvestmentFlowDTO struct {
	ID          uuid.UUID            `json:"id"`
	Kind        string               `json:"kind" enum:"invest,sip,redeem,payout,fee"`
	Date        string               `json:"date"`
	Amount      apitypes.Money       `json:"amount" doc:"Always positive; kind says the direction"`
	Signed      apitypes.Money       `json:"signed" doc:"From your side, as XIRR uses it: money put in negative, money back positive"`
	Units       *string              `json:"units,omitempty" doc:"Units bought or sold (up to 4 decimals)"`
	Transaction *InvestmentFlowTxRef `json:"transaction,omitempty"`
	SIPDueOn    *string              `json:"sip_due_on,omitempty" doc:"The SIP or RD installment due date this flow stands for"`
	Source      string               `json:"source" enum:"manual,sip_suggestion,maturity,opening"`
	Note        *string              `json:"note,omitempty"`
	Voided      bool                 `json:"voided"`
	VoidedAt    *time.Time           `json:"voided_at,omitempty"`
	CreatedAt   time.Time            `json:"created_at"`
}

// InvestmentValueDTO is one recorded value.
type InvestmentValueDTO struct {
	ID        uuid.UUID        `json:"id"`
	Date      string           `json:"date"`
	Method    string           `json:"method" enum:"amount,units_price,grams_price"`
	Value     apitypes.Money   `json:"value"`
	Quantity  *string          `json:"quantity,omitempty" doc:"Units (units_price) or grams (grams_price), up to 4 decimals"`
	UnitPrice *string          `json:"unit_price,omitempty" doc:"NAV or price per unit, or price per gram, in major units (up to 6 decimals)"`
	Exact     *InvestmentExact `json:"exact,omitempty" doc:"quantity × unit price before rounding"`
	Note      *string          `json:"note,omitempty"`
	Voided    bool             `json:"voided"`
	VoidedAt  *time.Time       `json:"voided_at,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}
