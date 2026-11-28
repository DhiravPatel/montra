package healthcheck

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/healthcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// defaultLiquidTypes are the account types that count as liquid until the
// person chooses their own (said on screen): cash, bank, savings and
// wallet accounts that are active (archived and closed ones never count).
var defaultLiquidTypes = map[string]bool{"cash": true, "bank": true, "savings": true, "digital_wallet": true}

// DefaultLiquidTypes lists them for docs and tests.
func DefaultLiquidTypes() []string { return []string{"cash", "bank", "savings", "digital_wallet"} }

// storedThresholds are the person's changes to the rules of thumb (a
// measure not present uses the default).
type storedThresholds struct {
	Ratios  map[string]healthcalc.Ratio `json:"ratios,omitempty"`
	Cover   []string                    `json:"cover_on_record,omitempty"`
	Records *healthcalc.Records         `json:"records_up_to_date,omitempty"`
}

// settings are the stored choices (defaults when none are saved).
type settings struct {
	th           healthcalc.Thresholds
	overridden   map[string]bool
	stored       storedThresholds
	liquidChosen bool
	liquid       map[uuid.UUID]bool
	essential    []uuid.UUID
	hidden       map[string]bool
	notify       bool
	version      int32
}

func (st storedThresholds) apply() (healthcalc.Thresholds, map[string]bool) {
	th := healthcalc.Defaults()
	over := map[string]bool{}
	for k, r := range st.Ratios {
		if _, ok := th.RatioFor(k); ok {
			th.SetRatio(k, r)
			over[k] = true
		}
	}
	if len(st.Cover) > 0 {
		th.CoverRequired = append([]string(nil), st.Cover...)
		over[healthcalc.CoverOnRecord] = true
	}
	if st.Records != nil {
		th.Records = *st.Records
		over[healthcalc.RecordsUpToDate] = true
	}
	return th, over
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (settings, error) {
	st := settings{th: healthcalc.Defaults(), overridden: map[string]bool{}, liquid: map[uuid.UUID]bool{}, hidden: map[string]bool{}}
	var raw []byte
	var source string
	var hidden []string
	err := tx.QueryRow(ctx, `select thresholds, liquid_source, hidden_measures, notify_monthly, version from health_check_settings where user_id = $1`, uid).
		Scan(&raw, &source, &hidden, &st.notify, &st.version)
	if database.IsNoRows(err) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &st.stored); err != nil {
			return st, err
		}
	}
	st.th, st.overridden = st.stored.apply()
	st.liquidChosen = source == "chosen"
	for _, h := range hidden {
		st.hidden[h] = true
	}
	rows, err := tx.Query(ctx, `select account_id from health_check_liquid_accounts where user_id = $1`, uid)
	if err != nil {
		return st, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return st, err
	}
	for _, id := range ids {
		st.liquid[id] = true
	}
	rows, err = tx.Query(ctx, `select category_id from health_check_essential_categories where user_id = $1 order by category_id`, uid)
	if err != nil {
		return st, err
	}
	st.essential, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	return st, err
}

// isLiquid applies the person's choice, or the default account types.
func (st settings) isLiquid(a Account) bool {
	if a.Liability {
		return false
	}
	if st.liquidChosen {
		return st.liquid[a.ID]
	}
	return defaultLiquidTypes[a.Type]
}

func liquidSource(chosen bool) string {
	if chosen {
		return "chosen"
	}
	return "default"
}

// thresholdSet is one measure's boundaries as the API shows them.
func thresholdSet(key string, th healthcalc.Thresholds, isDefault bool) HealthThresholdSet {
	out := HealthThresholdSet{Direction: healthcalc.Direction(key), IsDefault: isDefault}
	switch key {
	case healthcalc.Cushion:
		out.Unit = "months"
		out.GoodMonths, out.AttentionMonths = ptr(healthcalc.MonthsString(th.Cushion.Good)), ptr(healthcalc.MonthsString(th.Cushion.Attention))
	case healthcalc.CoverOnRecord:
		out.Unit = "cover_kinds"
		out.Required = append([]string{}, th.CoverRequired...)
	case healthcalc.RecordsUpToDate:
		out.Unit, out.Direction = "days_and_share", healthcalc.LowerIsBetter
		out.GoodDays, out.GoodUncategorizedBP, out.AttentionDays = ptr(th.Records.GoodDays), ptr(th.Records.GoodUncategorizedBP), ptr(th.Records.AttentionDays)
	default:
		r, _ := th.RatioFor(key)
		out.Unit = "percent_bp"
		out.GoodBP, out.AttentionBP = ptr(r.Good), ptr(r.Attention)
	}
	return out
}

func thresholdsDTO(th healthcalc.Thresholds, over map[string]bool) HealthThresholds {
	set := func(k string) HealthThresholdSet { return thresholdSet(k, th, !over[k]) }
	return HealthThresholds{Cushion: set(healthcalc.Cushion), SavingsRate: set(healthcalc.SavingsRate), DebtLoad: set(healthcalc.DebtLoad),
		CardUtilization: set(healthcalc.CardUtilization), BudgetsKept: set(healthcalc.BudgetsKept), BillsOnTime: set(healthcalc.BillsOnTime),
		CoverOnRecord: set(healthcalc.CoverOnRecord), RecordsUpToDate: set(healthcalc.RecordsUpToDate)}
}

func (s *Service) settingsDTO(ctx context.Context, tx pgx.Tx, uid uuid.UUID, st settings) (*HealthCheckSettings, error) {
	out := &HealthCheckSettings{Thresholds: thresholdsDTO(st.th, st.overridden), Defaults: thresholdsDTO(healthcalc.Defaults(), nil),
		LiquidSource: liquidSource(st.liquidChosen), Accounts: []HealthAccountOption{}, Categories: []HealthCategoryOption{},
		HiddenMeasures: []string{}, NotifyMonthly: st.notify, Version: st.version}
	accounts, err := s.accounts(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, HealthAccountOption{AccountID: a.ID.String(), Name: a.Name, AccountType: a.Type, Currency: a.Currency,
			IsLiability: a.Liability, Liquid: st.isLiquid(a)})
	}
	cats, err := s.categories(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	essential := map[uuid.UUID]bool{}
	for _, id := range st.essential {
		essential[id] = true
	}
	for _, c := range cats {
		o := HealthCategoryOption{CategoryID: c.ID.String(), Name: c.Name, Essential: essential[c.ID]}
		if c.ParentID != nil {
			o.ParentID = ptr(c.ParentID.String())
		}
		out.Categories = append(out.Categories, o)
	}
	for _, k := range healthcalc.Keys {
		if st.hidden[k] {
			out.HiddenMeasures = append(out.HiddenMeasures, k)
		}
	}
	return out, nil
}

func (s *Service) accounts(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Account, error) {
	if s.Sources.Accounts == nil {
		return nil, nil
	}
	return s.Sources.Accounts(ctx, tx, uid)
}

func (s *Service) categories(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Category, error) {
	if s.Sources.Categories == nil {
		return nil, nil
	}
	return s.Sources.Categories(ctx, tx, uid)
}

// GetSettings returns the caller's settings with their active accounts and
// spending categories.
func (s *Service) GetSettings(ctx context.Context) (*HealthCheckSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *HealthCheckSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}

func thresholdError(p *healthcalc.Problem) error {
	field := "body.thresholds." + p.Key + "." + p.Field
	switch p.Code {
	case healthcalc.CodeOrder:
		return apperr.FieldCode(field, p.Code, "The good boundary must be on the good side of the attention boundary.", map[string]string{"measure": p.Key})
	case healthcalc.CodeCoverRequired:
		return apperr.FieldCode(field, p.Code, "Choose health, life or both.", nil)
	}
	return apperr.FieldCode(field, healthcalc.CodeOutOfRange, "This boundary is out of range.", map[string]string{"measure": p.Key})
}

// thresholdsFrom turns the input into stored overrides (a value equal to
// the default is still stored: the person chose it).
func thresholdsFrom(in HealthThresholdsInput) (storedThresholds, error) {
	st := storedThresholds{Ratios: map[string]healthcalc.Ratio{}}
	if in.Cushion != nil {
		g, ok1 := healthcalc.ParseMonths(in.Cushion.GoodMonths)
		a, ok2 := healthcalc.ParseMonths(in.Cushion.AttentionMonths)
		if !ok1 {
			return st, apperr.FieldCode("body.thresholds.cushion.good_months", healthcalc.CodeOutOfRange, "Enter months with at most two decimals.", nil)
		}
		if !ok2 {
			return st, apperr.FieldCode("body.thresholds.cushion.attention_months", healthcalc.CodeOutOfRange, "Enter months with at most two decimals.", nil)
		}
		st.Ratios[healthcalc.Cushion] = healthcalc.Ratio{Good: g, Attention: a}
	}
	for k, r := range map[string]*RatioThresholdInput{healthcalc.SavingsRate: in.SavingsRate, healthcalc.DebtLoad: in.DebtLoad,
		healthcalc.CardUtilization: in.CardUtilization, healthcalc.BudgetsKept: in.BudgetsKept, healthcalc.BillsOnTime: in.BillsOnTime} {
		if r != nil {
			st.Ratios[k] = healthcalc.Ratio{Good: r.GoodBP, Attention: r.AttentionBP}
		}
	}
	if in.CoverOnRecord != nil {
		st.Cover = append([]string{}, in.CoverOnRecord.Required...)
		if len(st.Cover) == 0 {
			return st, thresholdError(&healthcalc.Problem{Key: healthcalc.CoverOnRecord, Field: "required", Code: healthcalc.CodeCoverRequired})
		}
	}
	if in.RecordsUpToDate != nil {
		st.Records = &healthcalc.Records{GoodDays: in.RecordsUpToDate.GoodDays, GoodUncategorizedBP: in.RecordsUpToDate.GoodUncategorizedBP,
			AttentionDays: in.RecordsUpToDate.AttentionDays}
	}
	th, _ := st.apply()
	if p := th.Validate(); p != nil {
		return st, thresholdError(p)
	}
	if len(st.Ratios) == 0 {
		st.Ratios = nil
	}
	return st, nil
}

func parseIDs(field string, ids []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(ids))
	seen := map[uuid.UUID]bool{}
	for i, x := range ids {
		id, err := uuid.Parse(x)
		if err != nil || seen[id] {
			return nil, apperr.FieldError(field+"["+strconv.Itoa(i)+"]", "Choose each one once.")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// SaveSettings saves the settings (optimistic version; 0 before the first
// save). Lists replace the stored ones. Changing a threshold changes only
// the bands: the figures are computed the same way.
func (s *Service) SaveSettings(ctx context.Context, in HealthCheckSettingsInput) (*HealthCheckSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := thresholdsFrom(in.Thresholds)
	if err != nil {
		return nil, err
	}
	if in.LiquidSource != "default" && in.LiquidSource != "chosen" {
		return nil, apperr.FieldError("body.liquid_source", "Choose default or chosen.")
	}
	if in.LiquidSource == "default" && len(in.LiquidAccountIDs) > 0 {
		return nil, apperr.FieldError("body.liquid_account_ids", "Liquid accounts are chosen only with liquid_source chosen.")
	}
	liquidIDs, err := parseIDs("body.liquid_account_ids", in.LiquidAccountIDs)
	if err != nil {
		return nil, err
	}
	essentialIDs, err := parseIDs("body.essential_category_ids", in.EssentialCategoryIDs)
	if err != nil {
		return nil, err
	}
	hidden := []string{}
	seen := map[string]bool{}
	for i, h := range in.HiddenMeasures {
		if !healthcalc.IsKey(h) || seen[h] {
			return nil, apperr.FieldError("body.hidden_measures["+strconv.Itoa(i)+"]", "Choose each measure once.")
		}
		seen[h] = true
	}
	for _, k := range healthcalc.Keys {
		if seen[k] {
			hidden = append(hidden, k)
		}
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return nil, err
	}
	var out *HealthCheckSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.version != in.Version {
			return apperr.VersionConflict()
		}
		accounts, err := s.accounts(ctx, tx, uid)
		if err != nil {
			return err
		}
		byID := make(map[uuid.UUID]Account, len(accounts))
		for _, a := range accounts {
			byID[a.ID] = a
		}
		for i, id := range liquidIDs {
			a, ok := byID[id]
			if !ok {
				// Not yours, archived or closed.
				return apperr.FieldError("body.liquid_account_ids["+strconv.Itoa(i)+"]", "Choose one of your active accounts.")
			}
			if a.Liability {
				return apperr.Rule("liability_not_liquid", "Cards and loans are never liquid.", map[string]string{"account_id": id.String()})
			}
		}
		cats, err := s.categories(ctx, tx, uid)
		if err != nil {
			return err
		}
		ownCat := make(map[uuid.UUID]bool, len(cats))
		for _, c := range cats {
			ownCat[c.ID] = true
		}
		for i, id := range essentialIDs {
			if !ownCat[id] {
				return apperr.FieldError("body.essential_category_ids["+strconv.Itoa(i)+"]", "Choose one of your active spending categories.")
			}
		}
		if in.Version == 0 {
			_, err = tx.Exec(ctx, `insert into health_check_settings (user_id, thresholds, liquid_source, hidden_measures, notify_monthly)
				values ($1,$2,$3,$4,$5)`, uid, raw, in.LiquidSource, hidden, in.NotifyMonthly)
		} else {
			_, err = tx.Exec(ctx, `update health_check_settings set thresholds = $2, liquid_source = $3, hidden_measures = $4, notify_monthly = $5,
				version = version + 1 where user_id = $1`, uid, raw, in.LiquidSource, hidden, in.NotifyMonthly)
		}
		if database.IsUniqueViolation(err, "health_check_settings_pkey") {
			return apperr.VersionConflict()
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from health_check_liquid_accounts where user_id = $1`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from health_check_essential_categories where user_id = $1`, uid); err != nil {
			return err
		}
		if in.LiquidSource == "chosen" {
			sort.Slice(liquidIDs, func(i, j int) bool { return liquidIDs[i].String() < liquidIDs[j].String() })
			for _, id := range liquidIDs {
				if _, err := tx.Exec(ctx, `insert into health_check_liquid_accounts (user_id, account_id) values ($1,$2)`, uid, id); err != nil {
					return err
				}
			}
		}
		sort.Slice(essentialIDs, func(i, j int) bool { return essentialIDs[i].String() < essentialIDs[j].String() })
		for _, id := range essentialIDs {
			if _, err := tx.Exec(ctx, `insert into health_check_essential_categories (user_id, category_id) values ($1,$2)`, uid, id); err != nil {
				return err
			}
		}
		changed := make([]string, 0, len(stored.Ratios)+2)
		for k := range stored.Ratios {
			changed = append(changed, k)
		}
		if stored.Cover != nil {
			changed = append(changed, healthcalc.CoverOnRecord)
		}
		if stored.Records != nil {
			changed = append(changed, healthcalc.RecordsUpToDate)
		}
		sort.Strings(changed)
		if err := record(ctx, tx, uid, "health_check_settings", uid, "updated", map[string]any{"thresholds_changed": changed,
			"liquid_source": in.LiquidSource, "liquid_accounts": len(liquidIDs), "essential_categories": len(essentialIDs), "hidden": hidden,
			"notify_monthly": in.NotifyMonthly}); err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}
