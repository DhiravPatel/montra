package forecast

import (
	"context"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// CashForecastAccountSetting is one account's forecast options.
type CashForecastAccountSetting struct {
	AccountID            uuid.UUID      `json:"account_id"`
	Name                 string         `json:"name"`
	AccountType          string         `json:"account_type" enum:"cash,bank,savings,credit_card,debit_card,prepaid_card,digital_wallet,upi,loan,investment,household_ledger,custom"`
	IsLiability          bool           `json:"is_liability" doc:"Cards and loans cannot be spending accounts and have no buffer"`
	Currency             string         `json:"currency"`
	Spending             bool           `json:"spending" doc:"Counts towards safe to spend. Until you save your own choice this is the default (everyday accounts)"`
	Buffer               apitypes.Money `json:"buffer" doc:"The balance you do not want to go below (0 by default)"`
	DefaultForUnassigned bool           `json:"default_for_unassigned" doc:"Items that name no account (loan EMIs, card dues, and bills or subscriptions without one) are taken from this account; at most one per currency"`
}

// CashForecastSettings are the forecast options.
type CashForecastSettings struct {
	HorizonDays         int                          `json:"horizon_days" enum:"30,60,90"`
	IncludePending      bool                         `json:"include_pending" doc:"Today's balances are your tracked balances, which include pending transactions (on by default); off takes the pending transactions out"`
	AlertLowBalance     bool                         `json:"alert_low_balance" doc:"\"A balance may run low in the coming days.\" (off by default; at most once per account per low stretch)"`
	AlertPlannedOverdue bool                         `json:"alert_planned_overdue" doc:"\"A planned item's date has passed.\" (off by default; once per item)"`
	SpendingSource      string                       `json:"spending_source" enum:"chosen,default"`
	Accounts            []CashForecastAccountSetting `json:"accounts" doc:"Your active accounts"`
	Version             int32                        `json:"version" doc:"0 until you first save the settings"`
}

// CashForecastAccountSettingInput sets one account's options.
type CashForecastAccountSettingInput struct {
	AccountID            uuid.UUID `json:"account_id"`
	Spending             bool      `json:"spending,omitempty"`
	Buffer               string    `json:"buffer,omitempty" doc:"Decimal, 0 or more, in the account's currency; omit for 0"`
	DefaultForUnassigned bool      `json:"default_for_unassigned,omitempty"`
}

// CashForecastSettingsInput saves the settings. accounts replaces the whole
// list: an active account left out is not a spending account and has no
// buffer.
type CashForecastSettingsInput struct {
	HorizonDays         int                               `json:"horizon_days" enum:"30,60,90"`
	IncludePending      bool                              `json:"include_pending"`
	AlertLowBalance     bool                              `json:"alert_low_balance"`
	AlertPlannedOverdue bool                              `json:"alert_planned_overdue"`
	Accounts            []CashForecastAccountSettingInput `json:"accounts" maxItems:"500"`
	Version             int32                             `json:"version" minimum:"0"`
}

// settings is the stored row (defaults when none).
type settings struct {
	Horizon             int
	IncludePending      bool
	AlertLowBalance     bool
	AlertPlannedOverdue bool
	Version             int32
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (settings, error) {
	st := settings{Horizon: DefaultHorizonDays, IncludePending: true}
	err := tx.QueryRow(ctx, `select horizon_days, include_pending, alert_low_balance, alert_planned_overdue, version
		from forecast_settings where user_id = $1`, uid).Scan(&st.Horizon, &st.IncludePending, &st.AlertLowBalance, &st.AlertPlannedOverdue, &st.Version)
	if database.IsNoRows(err) {
		return st, nil
	}
	return st, err
}

// account is one of the caller's active accounts with its forecast options.
type account struct {
	ID           uuid.UUID
	Name         string
	Type         string
	Liability    bool
	Currency     string
	Ledger       int64 // tracked balance: posted and pending transactions
	PendingNet   int64 // the pending part of Ledger
	PendingCount int
	Spending     bool
	Buffer       int64
	Default      bool // default_for_unassigned
}

// loadAccounts reads uid's own active accounts in display order, with
// their tracked balance (the ledger: posted and pending transactions), the
// pending part of it, and their forecast options. Until settings
// are saved (chosen false) the everyday account types are the spending
// accounts.
func loadAccounts(ctx context.Context, tx pgx.Tx, uid uuid.UUID, chosen bool) ([]account, error) {
	rows, err := tx.Query(ctx, `select a.id, a.name, a.account_type, a.is_liability, a.currency,
		coalesce((select sum(l.amount_minor) from account_ledger_entries l where l.account_id = a.id), 0)::bigint,
		coalesce((select sum(case t.direction when 'inflow' then t.amount_minor else -t.amount_minor end) from transactions t
			where t.account_id = a.id and t.status = 'pending' and t.deleted_at is null), 0)::bigint,
		(select count(*) from transactions t where t.account_id = a.id and t.status = 'pending' and t.deleted_at is null)::int,
		coalesce(s.is_spending, false), coalesce(s.buffer_minor, 0), coalesce(s.default_for_unassigned, false)
		from financial_accounts a left join forecast_account_settings s on s.account_id = a.id and s.user_id = a.user_id
		where a.user_id = $1 and a.status = 'active' order by a.display_order, a.created_at, a.id limit 500`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []account{}
	for rows.Next() {
		var a account
		if err := rows.Scan(&a.ID, &a.Name, &a.Type, &a.Liability, &a.Currency, &a.Ledger, &a.PendingNet, &a.PendingCount, &a.Spending, &a.Buffer,
			&a.Default); err != nil {
			return nil, err
		}
		if !chosen {
			a.Spending = everydayTypes[a.Type]
		}
		if a.Liability {
			a.Spending, a.Buffer, a.Default = false, 0, false
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func spendingSource(version int32) string {
	if version > 0 {
		return "chosen"
	}
	return "default"
}

func settingsDTO(st settings, accounts []account) *CashForecastSettings {
	out := &CashForecastSettings{HorizonDays: st.Horizon, IncludePending: st.IncludePending, AlertLowBalance: st.AlertLowBalance,
		AlertPlannedOverdue: st.AlertPlannedOverdue, SpendingSource: spendingSource(st.Version), Version: st.Version,
		Accounts: make([]CashForecastAccountSetting, 0, len(accounts))}
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, CashForecastAccountSetting{AccountID: a.ID, Name: a.Name, AccountType: a.Type, IsLiability: a.Liability,
			Currency: a.Currency, Spending: a.Spending, Buffer: money(a.Buffer, a.Currency), DefaultForUnassigned: a.Default})
	}
	return out
}

// GetSettings returns the caller's forecast settings with their active
// accounts.
func (s *Service) GetSettings(ctx context.Context) (*CashForecastSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *CashForecastSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		accounts, err := loadAccounts(ctx, tx, uid, st.Version > 0)
		if err != nil {
			return err
		}
		out = settingsDTO(st, accounts)
		return nil
	})
	return out, database.MapError(err)
}

func validHorizon(n int) bool {
	for _, h := range horizons {
		if h == n {
			return true
		}
	}
	return false
}

// SaveSettings saves the settings (optimistic version; 0 before the first
// save). The account list replaces the stored one.
func (s *Service) SaveSettings(ctx context.Context, in CashForecastSettingsInput) (*CashForecastSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if !validHorizon(in.HorizonDays) {
		return nil, apperr.FieldError("body.horizon_days", "Choose 30, 60 or 90 days.")
	}
	var out *CashForecastSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return apperr.VersionConflict()
		}
		accounts, err := loadAccounts(ctx, tx, uid, true)
		if err != nil {
			return err
		}
		byID := make(map[uuid.UUID]account, len(accounts))
		for _, a := range accounts {
			byID[a.ID] = a
		}
		type row struct {
			id       uuid.UUID
			spending bool
			buffer   int64
			def      bool
		}
		var rows []row
		seen := map[uuid.UUID]bool{}
		defaults := map[string]bool{}
		for i, x := range in.Accounts {
			field := "body.accounts[" + itoa(i) + "]"
			a, ok := byID[x.AccountID]
			if !ok || seen[x.AccountID] {
				// Not yours, archived, closed or listed twice.
				return apperr.FieldError(field+".account_id", "Choose one of your active accounts, once.")
			}
			seen[x.AccountID] = true
			r := row{id: a.ID, spending: x.Spending, def: x.DefaultForUnassigned}
			if x.Buffer != "" {
				if r.buffer, err = finance.ParseSignedAmount(field+".buffer", x.Buffer, a.Currency); err != nil {
					return err
				}
				if r.buffer < 0 {
					return apperr.FieldError(field+".buffer", "A buffer cannot be negative.")
				}
			}
			if a.Liability && (r.spending || r.buffer != 0 || r.def) {
				return apperr.Rule("liability_account_no_buffer", "Cards and loans are shown in the forecast but cannot be spending accounts and have no buffer.",
					map[string]string{"account_id": a.ID.String()})
			}
			if r.def {
				if defaults[a.Currency] {
					return apperr.Rule("one_default_account_per_currency", "Choose one default account per currency.", map[string]string{"currency": a.Currency})
				}
				defaults[a.Currency] = true
			}
			if r.spending || r.buffer != 0 || r.def {
				rows = append(rows, r)
			}
		}
		if in.Version == 0 {
			_, err = tx.Exec(ctx, `insert into forecast_settings (user_id, horizon_days, include_pending, alert_low_balance, alert_planned_overdue)
				values ($1,$2,$3,$4,$5)`, uid, in.HorizonDays, in.IncludePending, in.AlertLowBalance, in.AlertPlannedOverdue)
		} else {
			_, err = tx.Exec(ctx, `update forecast_settings set horizon_days = $2, include_pending = $3, alert_low_balance = $4,
				alert_planned_overdue = $5, version = version + 1 where user_id = $1`, uid, in.HorizonDays, in.IncludePending, in.AlertLowBalance,
				in.AlertPlannedOverdue)
		}
		if database.IsUniqueViolation(err, "forecast_settings_pkey") {
			return apperr.VersionConflict()
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from forecast_account_settings where user_id = $1`, uid); err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].id.String() < rows[j].id.String() })
		for _, r := range rows {
			if _, err := tx.Exec(ctx, `insert into forecast_account_settings (user_id, account_id, is_spending, buffer_minor, default_for_unassigned)
				values ($1,$2,$3,$4,$5)`, uid, r.id, r.spending, r.buffer, r.def); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, uid, "forecast_settings", uid, "updated", map[string]any{"horizon_days": in.HorizonDays,
			"include_pending": in.IncludePending, "alert_low_balance": in.AlertLowBalance, "alert_planned_overdue": in.AlertPlannedOverdue,
			"accounts": len(rows)}); err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		accounts, err = loadAccounts(ctx, tx, uid, true)
		if err != nil {
			return err
		}
		out = settingsDTO(st, accounts)
		return nil
	})
	return out, database.MapError(err)
}
