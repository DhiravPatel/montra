package healthcheck

import (
	"montra/backend/internal/apitypes"
)

// HealthHeadline is the headline: Good of Shown measures are in the good
// band. There is no score.
type HealthHeadline struct {
	Good          int `json:"good" doc:"Measures in the good band"`
	Shown         int `json:"shown" doc:"Measures that are not hidden (the y of \"x of y in the good band\")"`
	Watch         int `json:"watch"`
	Attention     int `json:"attention"`
	NotEnoughData int `json:"not_enough_data"`
}

// HealthThresholdSet is the band boundaries of one measure. Ratio measures
// use good_bp and attention_bp (basis points, 10000 = 100 %); the Cushion
// uses good_months and attention_months (decimal months, two places);
// Records up to date uses good_days, good_uncategorized_bp and
// attention_days; Cover on record uses required.
type HealthThresholdSet struct {
	Unit                string   `json:"unit" enum:"percent_bp,months,days_and_share,cover_kinds"`
	Direction           string   `json:"direction" enum:"higher_is_better,lower_is_better"`
	GoodBP              *int64   `json:"good_bp,omitempty"`
	AttentionBP         *int64   `json:"attention_bp,omitempty"`
	GoodMonths          *string  `json:"good_months,omitempty"`
	AttentionMonths     *string  `json:"attention_months,omitempty"`
	GoodDays            *int     `json:"good_days,omitempty"`
	GoodUncategorizedBP *int64   `json:"good_uncategorized_bp,omitempty"`
	AttentionDays       *int     `json:"attention_days,omitempty"`
	Required            []string `json:"required,omitempty" enum:"health,life" doc:"Cover on record: the kinds of active policy you want on record (good when all are, attention when none is)"`
	IsDefault           bool     `json:"is_default" doc:"The common rule of thumb (you have not changed it)"`
}

// HealthInput is one input of a measure: a stable label code, its exact
// figure (an amount, a count or a date) and where it lives.
type HealthInput struct {
	LabelCode string          `json:"label_code" enum:"liquid_balance,essential_spending,income,spending,months_recorded,months_counted,monthly_emis,card_minimum_dues,cards_outstanding,cards_limits,cards_without_limit,budget_periods_kept,budget_periods,bills_paid_on_time,bills_due,bills_payment_date_unknown,health_cover_recorded,life_cover_recorded,days_since_last_transaction,last_transaction_on,transactions_30_days,uncategorized_30_days"`
	Amount    *apitypes.Money `json:"amount,omitempty"`
	Count     *int64          `json:"count,omitempty"`
	Date      *string         `json:"date,omitempty" doc:"YYYY-MM-DD"`
	Link      string          `json:"link" doc:"Web path where this input lives (IDs only); mobile resolves the same paths"`
}

// HealthPart is one record that makes up an input (live figures only;
// snapshots never store records).
type HealthPart struct {
	Kind     string          `json:"kind" enum:"account,loan,card"`
	ID       string          `json:"id"`
	Label    string          `json:"label" doc:"The account's, loan's or card's own name (shown in the app only)"`
	Amount   *apitypes.Money `json:"amount,omitempty" doc:"Account: tracked balance. Loan: current EMI. Card: utilization uses the outstanding, debt load the minimum due"`
	Limit    *apitypes.Money `json:"limit,omitempty" doc:"Card: credit limit"`
	NoteCode *string         `json:"note_code,omitempty" enum:"no_limit_recorded,statement_not_recorded,billed_to_card,moratorium" doc:"Why the part is shown but not counted, or counted with a caveat"`
	Link     string          `json:"link"`
}

// HealthPeriod is the span a measure covers.
type HealthPeriod struct {
	Code string `json:"code" enum:"last_3_full_months,last_3_closed_periods,today,last_30_days"`
	From string `json:"from" doc:"YYYY-MM-DD"`
	To   string `json:"to" doc:"YYYY-MM-DD"`
}

// HealthMeasure is one measure: its figure, band, thresholds, formula,
// inputs and period.
type HealthMeasure struct {
	Key  string `json:"key" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
	Band string `json:"band" enum:"good,watch,attention,not_enough_data,hidden"`
	// Reason names the missing input when band is not_enough_data.
	Reason *string `json:"reason,omitempty" enum:"essential_categories_not_chosen,no_liquid_accounts,no_essential_spending,months_not_recorded,no_income,card_statement_missing,no_cards,no_card_limits,no_closed_budget_periods,no_bills_due,no_transactions,source_unavailable"`
	// Figures (only the ones the measure uses are present).
	ValueBP         *int64             `json:"value_bp,omitempty" doc:"Ratio measures: basis points (10000 = 100 %)"`
	ValueMonths     *string            `json:"value_months,omitempty" doc:"Cushion: months as a decimal with two places"`
	ValueDays       *int64             `json:"value_days,omitempty" doc:"Records up to date: days since the last transaction"`
	UncategorizedBP *int64             `json:"uncategorized_bp,omitempty" doc:"Records up to date: share of the last 30 days' transactions without a category"`
	ValueCount      *int64             `json:"value_count,omitempty" doc:"Cover on record: required kinds recorded"`
	ValueOf         *int64             `json:"value_of,omitempty" doc:"Cover on record: required kinds"`
	Rounding        string             `json:"rounding" enum:"down,up,none" doc:"down: rounded down to the last place shown (higher is better); up: rounded up (lower is better). Never rounded in your favour, so the band of the figure shown is the band of the exact value"`
	Thresholds      HealthThresholdSet `json:"thresholds"`
	FormulaCode     string             `json:"formula_code" enum:"cushion_v1,savings_rate_v1,debt_load_v1,card_utilization_v1,budgets_kept_v1,bills_on_time_v1,cover_on_record_v1,records_up_to_date_v1"`
	Formula         string             `json:"formula" doc:"The formula in English (localize by formula_code)"`
	Inputs          []HealthInput      `json:"inputs"`
	Parts           []HealthPart       `json:"parts,omitempty" doc:"The records behind the inputs (live figures only)"`
	Period          HealthPeriod       `json:"period"`
	NotIncluded     []string           `json:"not_included" doc:"Currencies with figures that are left out (only your base currency is counted; nothing is converted)"`
	Link            string             `json:"link" doc:"Where this measure's inputs live"`
}

// HealthSnapshotStatus says what saving a snapshot would do today.
type HealthSnapshotStatus struct {
	SavedToday    bool    `json:"saved_today" doc:"You saved a snapshot today (at most one a day)"`
	LastSnapshot  *string `json:"last_snapshot_on,omitempty" doc:"Date of the newest snapshot"`
	NextMonthlyOn string  `json:"next_monthly_on" doc:"The 1st of next month: a snapshot is saved for you then"`
	Count         int     `json:"count" doc:"Snapshots kept"`
}

// HealthCheck is the Money Health Check.
type HealthCheck struct {
	AsOf              string               `json:"as_of" doc:"Today in your time zone"`
	BaseCurrency      string               `json:"base_currency" doc:"Only figures in this currency are counted"`
	Headline          HealthHeadline       `json:"headline"`
	Measures          []HealthMeasure      `json:"measures"`
	ReimbursementView string               `json:"reimbursement_view" enum:"net,gross" doc:"The view of spending the income and spending figures use (your setting)"`
	LiquidSource      string               `json:"liquid_source" enum:"default,chosen" doc:"default: your active cash, bank, savings and wallet accounts count as liquid until you choose"`
	SettingsVersion   int32                `json:"settings_version"`
	Snapshots         HealthSnapshotStatus `json:"snapshots"`
	NoteCodes         []string             `json:"note_codes" enum:"rules_of_thumb,not_advice,base_currency_only" doc:"Notes the screen shows"`
}

// HealthCheckSummary feeds the dashboard widget health_check.
type HealthCheckSummary struct {
	AsOf     string         `json:"as_of"`
	Headline HealthHeadline `json:"headline"`
	// Attention lists the keys of the measures in the attention band.
	Attention []string `json:"attention" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
}

// HealthThresholds are the boundaries of every measure.
type HealthThresholds struct {
	Cushion         HealthThresholdSet `json:"cushion"`
	SavingsRate     HealthThresholdSet `json:"savings_rate"`
	DebtLoad        HealthThresholdSet `json:"debt_load"`
	CardUtilization HealthThresholdSet `json:"card_utilization"`
	BudgetsKept     HealthThresholdSet `json:"budgets_kept"`
	BillsOnTime     HealthThresholdSet `json:"bills_on_time"`
	CoverOnRecord   HealthThresholdSet `json:"cover_on_record"`
	RecordsUpToDate HealthThresholdSet `json:"records_up_to_date"`
}

// HealthAccountOption is one active account and whether it is liquid.
type HealthAccountOption struct {
	AccountID   string `json:"account_id"`
	Name        string `json:"name"`
	AccountType string `json:"account_type" enum:"cash,bank,savings,credit_card,debit_card,prepaid_card,digital_wallet,upi,loan,investment,household_ledger,custom"`
	Currency    string `json:"currency"`
	IsLiability bool   `json:"is_liability" doc:"Cards and loans are never liquid"`
	Liquid      bool   `json:"liquid"`
}

// HealthCategoryOption is one spending category and whether it is essential.
type HealthCategoryOption struct {
	CategoryID string  `json:"category_id"`
	ParentID   *string `json:"parent_id,omitempty"`
	Name       string  `json:"name"`
	Essential  bool    `json:"essential" doc:"Counts as essential spending for the Cushion (a parent includes its subcategories)"`
}

// HealthCheckSettings are the person's choices.
type HealthCheckSettings struct {
	Thresholds     HealthThresholds       `json:"thresholds"`
	Defaults       HealthThresholds       `json:"defaults" doc:"The common rules of thumb"`
	LiquidSource   string                 `json:"liquid_source" enum:"default,chosen"`
	Accounts       []HealthAccountOption  `json:"accounts" doc:"Your active accounts"`
	Categories     []HealthCategoryOption `json:"categories" doc:"Your active spending categories"`
	HiddenMeasures []string               `json:"hidden_measures" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
	NotifyMonthly  bool                   `json:"notify_monthly" doc:"\"Your monthly health check is ready.\" (off by default)"`
	Version        int32                  `json:"version" doc:"0 until you first save"`
}

// RatioThresholdInput sets a ratio measure's boundaries in basis points.
type RatioThresholdInput struct {
	GoodBP      int64 `json:"good_bp" minimum:"-10000" maximum:"10000"`
	AttentionBP int64 `json:"attention_bp" minimum:"-10000" maximum:"10000"`
}

// MonthsThresholdInput sets the Cushion's boundaries in months.
type MonthsThresholdInput struct {
	GoodMonths      string `json:"good_months" doc:"Decimal months, up to two places (0 to 120)" maxLength:"8"`
	AttentionMonths string `json:"attention_months" maxLength:"8"`
}

// CoverThresholdInput chooses the kinds of cover you want on record.
type CoverThresholdInput struct {
	Required []string `json:"required" enum:"health,life" minItems:"1" maxItems:"2"`
}

// RecordsThresholdInput sets Records up to date's boundaries.
type RecordsThresholdInput struct {
	GoodDays            int   `json:"good_days" minimum:"0" maximum:"365"`
	GoodUncategorizedBP int64 `json:"good_uncategorized_bp" minimum:"0" maximum:"10000"`
	AttentionDays       int   `json:"attention_days" minimum:"0" maximum:"365"`
}

// HealthThresholdsInput sets thresholds; a measure left out keeps (or
// returns to) the common rule of thumb.
type HealthThresholdsInput struct {
	Cushion         *MonthsThresholdInput  `json:"cushion,omitempty"`
	SavingsRate     *RatioThresholdInput   `json:"savings_rate,omitempty"`
	DebtLoad        *RatioThresholdInput   `json:"debt_load,omitempty"`
	CardUtilization *RatioThresholdInput   `json:"card_utilization,omitempty"`
	BudgetsKept     *RatioThresholdInput   `json:"budgets_kept,omitempty"`
	BillsOnTime     *RatioThresholdInput   `json:"bills_on_time,omitempty"`
	CoverOnRecord   *CoverThresholdInput   `json:"cover_on_record,omitempty"`
	RecordsUpToDate *RecordsThresholdInput `json:"records_up_to_date,omitempty"`
}

// HealthCheckSettingsInput saves the settings (versioned). Lists replace
// the stored ones.
type HealthCheckSettingsInput struct {
	Thresholds           HealthThresholdsInput `json:"thresholds"`
	LiquidSource         string                `json:"liquid_source" enum:"default,chosen" doc:"default ignores liquid_account_ids"`
	LiquidAccountIDs     []string              `json:"liquid_account_ids" maxItems:"500" doc:"With liquid_source chosen: your active asset accounts that count as liquid"`
	EssentialCategoryIDs []string              `json:"essential_category_ids" maxItems:"500" doc:"Your active spending categories that count as essential"`
	HiddenMeasures       []string              `json:"hidden_measures" maxItems:"8" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
	NotifyMonthly        bool                  `json:"notify_monthly"`
	Version              int32                 `json:"version" minimum:"0"`
}

// HealthSnapshot is one saved snapshot: the figures, bands and thresholds
// of every measure on that day. Snapshots never change.
type HealthSnapshot struct {
	ID              string          `json:"id"`
	TakenOn         string          `json:"taken_on" doc:"YYYY-MM-DD in your time zone"`
	Kind            string          `json:"kind" enum:"monthly,manual" doc:"monthly: saved for you on the 1st; manual: saved by you (at most one a day)"`
	BaseCurrency    string          `json:"base_currency"`
	SettingsVersion int32           `json:"settings_version"`
	Headline        HealthHeadline  `json:"headline"`
	Measures        []HealthMeasure `json:"measures" doc:"Figures, bands, thresholds, formulas, aggregate inputs and periods; never the records (no parts)"`
	CreatedAt       string          `json:"created_at"`
}

// HealthSnapshotListItem is one snapshot in the list.
type HealthSnapshotListItem struct {
	ID       string         `json:"id"`
	TakenOn  string         `json:"taken_on"`
	Kind     string         `json:"kind" enum:"monthly,manual"`
	Headline HealthHeadline `json:"headline"`
}

// HealthHistoryPoint is one measure in one snapshot.
type HealthHistoryPoint struct {
	SnapshotID      string             `json:"snapshot_id"`
	TakenOn         string             `json:"taken_on"`
	Kind            string             `json:"kind" enum:"monthly,manual"`
	Band            string             `json:"band" enum:"good,watch,attention,not_enough_data,hidden"`
	Reason          *string            `json:"reason,omitempty"`
	ValueBP         *int64             `json:"value_bp,omitempty"`
	ValueMonths     *string            `json:"value_months,omitempty"`
	ValueDays       *int64             `json:"value_days,omitempty"`
	UncategorizedBP *int64             `json:"uncategorized_bp,omitempty"`
	ValueCount      *int64             `json:"value_count,omitempty"`
	ValueOf         *int64             `json:"value_of,omitempty"`
	Thresholds      HealthThresholdSet `json:"thresholds"`
}

// HealthMeasureHistory is one measure today and in every snapshot.
type HealthMeasureHistory struct {
	Key     string               `json:"key" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
	Current HealthMeasure        `json:"current"`
	Points  []HealthHistoryPoint `json:"points" doc:"Oldest first (at most 200, the newest)"`
}
