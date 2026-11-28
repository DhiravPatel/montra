package forecast

import (
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/apitypes"
)

// Horizons a person can choose.
var horizons = []int{30, 60, 90}

// DefaultHorizonDays is used until the person chooses one.
const DefaultHorizonDays = 30

// MaxHorizonDays is the longest forecast.
const MaxHorizonDays = 90

// Limits of one what-if request.
const (
	maxWhatIfOff = 500
	maxWhatIfAdd = 20
)

// everydayTypes are the account types treated as spending accounts until
// the person chooses their own (settings never saved).
var everydayTypes = map[string]bool{"cash": true, "bank": true, "debit_card": true, "prepaid_card": true, "digital_wallet": true, "upi": true}

// CashForecastDay is one day of a projected balance.
type CashForecastDay struct {
	Date    string         `json:"date"`
	Balance apitypes.Money `json:"balance" doc:"Projected balance at the end of the day"`
	Change  apitypes.Money `json:"change" doc:"The day's counted items (0 on a day with none)"`
	Low     bool           `json:"low" doc:"Under the account's buffer (never for a card, a loan or a currency total)"`
}

// CashForecastPoint is a dated balance.
type CashForecastPoint struct {
	Date    string         `json:"date"`
	Balance apitypes.Money `json:"balance"`
}

// CashForecastLowStretch is a run of consecutive low days.
type CashForecastLowStretch struct {
	From     string         `json:"from"`
	To       string         `json:"to"`
	Days     int            `json:"days"`
	Lowest   apitypes.Money `json:"lowest"`
	LowestOn string         `json:"lowest_on"`
}

// CashForecastAccount is one account's projection.
type CashForecastAccount struct {
	AccountID      uuid.UUID                `json:"account_id"`
	Name           string                   `json:"name"`
	AccountType    string                   `json:"account_type" enum:"cash,bank,savings,credit_card,debit_card,prepaid_card,digital_wallet,upi,loan,investment,household_ledger,custom"`
	IsLiability    bool                     `json:"is_liability" doc:"Cards and loans: shown, with no buffer and no low days; a negative balance is an amount owed"`
	Currency       string                   `json:"currency"`
	Spending       bool                     `json:"spending" doc:"Counts towards safe to spend"`
	Opening        apitypes.Money           `json:"opening" doc:"Today's tracked balance (pending transactions taken out when include_pending is off)"`
	PendingNet     apitypes.Money           `json:"pending_net" doc:"The net of this account's pending transactions: part of the tracked balance, and of opening unless include_pending is off"`
	Closing        apitypes.Money           `json:"closing" doc:"Projected balance on the last day"`
	Buffer         *apitypes.Money          `json:"buffer,omitempty" doc:"The balance you do not want to go below (absent for cards and loans)"`
	Lowest         CashForecastPoint        `json:"lowest" doc:"The earliest day with the lowest projected balance"`
	LowDays        int                      `json:"low_days"`
	LowStretches   []CashForecastLowStretch `json:"low_stretches"`
	Days           []CashForecastDay        `json:"days" doc:"One entry per day from today to the last day, both included"`
	CountedItems   int                      `json:"counted_items" doc:"Counted items that move this account"`
	DefaultAccount bool                     `json:"default_for_unassigned" doc:"Items that name no account are taken from (or paid into) this account"`
}

// CashForecastCurrency is the daily total of one currency's asset accounts.
type CashForecastCurrency struct {
	Currency string            `json:"currency"`
	Opening  apitypes.Money    `json:"opening"`
	Closing  apitypes.Money    `json:"closing"`
	Lowest   CashForecastPoint `json:"lowest"`
	Days     []CashForecastDay `json:"days" doc:"Cards and loans are not netted in: they are separate lines"`
	Accounts int               `json:"accounts" doc:"Asset accounts added together"`
}

// CashForecastItem is one counted item.
type CashForecastItem struct {
	Key           string         `json:"key" doc:"Stable identity (source kind, record and occurrence). Send it in a what-if's off list to switch the item off"`
	SourceKind    string         `json:"source_kind" enum:"bill,recurring,subscription,loan_emi,card_due,sip,deposit_maturity,insurance_premium,planned,what_if"`
	SourceID      *uuid.UUID     `json:"source_id,omitempty" doc:"The bill, recurring rule, subscription, loan, card, holding, policy or planned item (absent for a what-if item)"`
	Occurrence    string         `json:"occurrence,omitempty" doc:"Which occurrence of the source: its scheduled date"`
	Label         string         `json:"label"`
	Date          string         `json:"date" doc:"The day it counts on: its due date, or today when overdue"`
	DueOn         string         `json:"due_on" doc:"Its own due date"`
	Overdue       bool           `json:"overdue" doc:"Due before today and still unpaid: it counts today"`
	WeekOf        string         `json:"week_of" doc:"First day of the week of date (your week_start preference), for grouping"`
	Direction     string         `json:"direction" enum:"in,out,transfer"`
	Amount        apitypes.Money `json:"amount"`
	AmountBasis   string         `json:"amount_basis" enum:"fixed,estimate_last_amount,estimate_expected" doc:"estimate_last_amount: a varying amount, shown as \"estimate, last amount\"; estimate_expected: a varying amount never paid yet, the expected amount you entered"`
	AccountID     uuid.UUID      `json:"account_id" doc:"The account that pays (out, transfer) or receives (in)"`
	AccountName   string         `json:"account_name"`
	AccountSource string         `json:"account_source" enum:"item,forecast_default,profile_default" doc:"item: the record names the account; forecast_default: it names none, so your forecast default account for that currency is used; profile_default: your profile's default account"`
	ToAccountID   *uuid.UUID     `json:"to_account_id,omitempty" doc:"Transfers: the receiving account, moved on the same day"`
	ToAccountName *string        `json:"to_account_name,omitempty"`
	Link          string         `json:"link,omitempty" doc:"Web path of the source record (IDs only)"`
}

// CashForecastExcludedItem is an item left out of the totals.
type CashForecastExcludedItem struct {
	Key         string          `json:"key"`
	SourceKind  string          `json:"source_kind" enum:"bill,recurring,subscription,loan_emi,card_due,sip,deposit_maturity,insurance_premium,planned,what_if"`
	SourceID    *uuid.UUID      `json:"source_id,omitempty"`
	Occurrence  string          `json:"occurrence,omitempty"`
	Label       string          `json:"label"`
	DueOn       string          `json:"due_on"`
	Direction   string          `json:"direction" enum:"in,out,transfer"`
	Amount      *apitypes.Money `json:"amount,omitempty" doc:"Absent when the amount is unknown"`
	AmountBasis string          `json:"amount_basis,omitempty" enum:"fixed,estimate_last_amount,estimate_expected"`
	AccountID   *uuid.UUID      `json:"account_id,omitempty"`
	AccountName *string         `json:"account_name,omitempty"`
	Reason      string          `json:"reason" enum:"amount_unknown,no_account,account_inactive,currency_mismatch,billed_to_card,switched_off" doc:"amount_unknown: a varying amount with no history, or a card due with no statement recorded; no_account: it names no account and you have no default account in that currency; account_inactive: its account is archived or closed; currency_mismatch: its currency is not its account's; billed_to_card: a loan EMI on a credit card, counted once in that card's due; switched_off: switched off in this what-if"`
	Link        string          `json:"link,omitempty"`
}

// CashForecastExcludedCounts says how many items were excluded and why.
type CashForecastExcludedCounts struct {
	Total            int `json:"total" doc:"Items excluded, not counting ones you switched off"`
	AmountUnknown    int `json:"amount_unknown"`
	NoAccount        int `json:"no_account"`
	AccountInactive  int `json:"account_inactive"`
	CurrencyMismatch int `json:"currency_mismatch"`
	BilledToCard     int `json:"billed_to_card"`
	SwitchedOff      int `json:"switched_off"`
}

// SafeToSpendAccount is a spending account in the safe-to-spend formula.
type SafeToSpendAccount struct {
	AccountID uuid.UUID      `json:"account_id"`
	Name      string         `json:"name"`
	Balance   apitypes.Money `json:"balance"`
	Buffer    apitypes.Money `json:"buffer"`
}

// SafeToSpendItem is one item in the safe-to-spend calculation.
type SafeToSpendItem struct {
	Key        string         `json:"key"`
	SourceKind string         `json:"source_kind" enum:"bill,recurring,subscription,loan_emi,card_due,sip,deposit_maturity,insurance_premium,planned,what_if"`
	Label      string         `json:"label"`
	Date       string         `json:"date"`
	Amount     apitypes.Money `json:"amount" doc:"What it takes out of (or would bring into) the spending accounts"`
	Link       string         `json:"link,omitempty"`
}

// SafeToSpend is R5 for one currency.
type SafeToSpend struct {
	Currency          string               `json:"currency"`
	Amount            apitypes.Money       `json:"amount" doc:"balance − outflows − buffers, never below 0: a shortfall is short_by"`
	Short             bool                 `json:"short" doc:"True when the result is negative: show \"Short by {short_by} before {before}\""`
	ShortBy           *apitypes.Money      `json:"short_by,omitempty"`
	Before            string               `json:"before" doc:"The next income day, or the last forecast day when no income is scheduled"`
	Balance           apitypes.Money       `json:"balance" doc:"Σ today's balances of the spending accounts"`
	Outflows          apitypes.Money       `json:"outflows" doc:"Σ scheduled and planned money leaving the spending accounts from window_from to window_to"`
	Buffers           apitypes.Money       `json:"buffers" doc:"Σ buffers of the spending accounts"`
	WindowFrom        string               `json:"window_from"`
	WindowTo          string               `json:"window_to" doc:"The day before the next income, or the last forecast day"`
	NextIncomeOn      *string              `json:"next_income_on,omitempty" doc:"First day after today with scheduled or planned money coming into the spending accounts"`
	NoIncomeInHorizon bool                 `json:"no_income_in_horizon" doc:"No income is scheduled in the horizon, so the window is the whole horizon"`
	Accounts          []SafeToSpendAccount `json:"accounts"`
	Items             []SafeToSpendItem    `json:"items" doc:"Every outflow counted, in date order"`
	IncomeNotCounted  []SafeToSpendItem    `json:"income_not_counted" doc:"Money expected today or overdue: not in the balance yet, so neither spendable nor the next income"`
	Formula           string               `json:"formula" doc:"English; localize by formula_code"`
	FormulaCode       string               `json:"formula_code" enum:"balance_minus_outflows_minus_buffers"`
}

// Forecast is the computed forecast (never stored).
type CashForecast struct {
	Today              string                     `json:"today" doc:"Your local date"`
	To                 string                     `json:"to" doc:"The last day"`
	HorizonDays        int                        `json:"horizon_days" enum:"30,60,90"`
	IncludePending     bool                       `json:"include_pending"`
	PendingCount       int                        `json:"pending_count" doc:"Pending transactions on the forecast's accounts"`
	WhatIf             bool                       `json:"what_if" doc:"True for a what-if answer: nothing was saved"`
	HasAccounts        bool                       `json:"has_accounts" doc:"False when you have no active account: there is nothing to project"`
	SpendingSource     string                     `json:"spending_source" enum:"chosen,default" doc:"default: you have not chosen spending accounts yet, so your active cash, bank, wallet, UPI, debit and prepaid accounts are used"`
	Accounts           []CashForecastAccount      `json:"accounts"`
	Currencies         []CashForecastCurrency     `json:"currencies"`
	Items              []CashForecastItem         `json:"items" doc:"Every counted item once, in date order"`
	Excluded           []CashForecastExcludedItem `json:"excluded"`
	ExcludedCounts     CashForecastExcludedCounts `json:"excluded_counts"`
	SafeToSpend        []SafeToSpend              `json:"safe_to_spend" doc:"One per currency of your spending accounts"`
	LowDays            int                        `json:"low_days" doc:"Days on which at least one account is under its buffer"`
	FirstLowOn         *string                    `json:"first_low_on,omitempty"`
	Notes              []string                   `json:"notes" doc:"How the forecast is built (English; localize by note_codes)"`
	NoteCodes          []string                   `json:"note_codes" enum:"only_scheduled_counted,currencies_separate,pending_included,pending_excluded,estimates_labelled,overdue_counts_today"`
	GeneratedAt        time.Time                  `json:"generated_at"`
	SettingsVersion    int32                      `json:"settings_version"`
	DefaultAccountNote *string                    `json:"default_account_note,omitempty" enum:"forecast_default,profile_default" doc:"Set when at least one counted item names no account and a default account was used"`
}

// SafeToSpendSummary is the dashboard widget's answer.
type SafeToSpendSummary struct {
	Today          string        `json:"today"`
	To             string        `json:"to"`
	HorizonDays    int           `json:"horizon_days" enum:"30,60,90"`
	HasAccounts    bool          `json:"has_accounts"`
	SpendingSource string        `json:"spending_source" enum:"chosen,default"`
	SafeToSpend    []SafeToSpend `json:"safe_to_spend"`
	LowDays        int           `json:"low_days"`
	FirstLowOn     *string       `json:"first_low_on,omitempty"`
	ExcludedCount  int           `json:"excluded_count"`
}

// CashForecastInput selects a forecast.
type CashForecastInput struct {
	HorizonDays    int    `query:"horizon_days" enum:"0,30,60,90" doc:"Omit (or 0) to use your saved horizon"`
	IncludePending string `query:"include_pending" enum:"true,false," doc:"Omit to use your saved choice"`
}

// CashForecastWhatIfItem is a hypothetical item.
type CashForecastWhatIfItem struct {
	Label     string    `json:"label" minLength:"1" maxLength:"80"`
	Date      string    `json:"date" doc:"YYYY-MM-DD, from today to the last forecast day"`
	Direction string    `json:"direction" enum:"in,out"`
	Amount    string    `json:"amount" doc:"Decimal, greater than 0, in the account's currency"`
	AccountID uuid.UUID `json:"account_id"`
}

// CashForecastWhatIfInput is a what-if: nothing is saved.
type CashForecastWhatIfInput struct {
	HorizonDays    int                      `json:"horizon_days,omitempty" enum:"0,30,60,90" doc:"Omit (or 0) to use your saved horizon"`
	IncludePending *bool                    `json:"include_pending,omitempty"`
	Off            []string                 `json:"off,omitempty" maxItems:"500" doc:"Keys of items to switch off"`
	Add            []CashForecastWhatIfItem `json:"add,omitempty" maxItems:"20" doc:"Hypothetical items"`
}
