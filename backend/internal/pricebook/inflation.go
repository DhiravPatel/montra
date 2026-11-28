package pricebook

import (
	"context"
	"encoding/json"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
)

// PriceBookPeriod is a date range (both days included).
type PriceBookPeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// InflationRow is one product of the basket.
type InflationRow struct {
	ProductID     uuid.UUID        `json:"product_id"`
	Name          string           `json:"name"`
	Group         *string          `json:"group,omitempty"`
	Unit          string           `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	EarlierSpend  apitypes.Money   `json:"earlier_spend" doc:"Paid for it in the earlier 12 months (bought points only)"`
	RecentSpend   apitypes.Money   `json:"recent_spend" doc:"Paid for it in the last 12 months"`
	Weight        PriceRatio       `json:"weight" doc:"earlier_spend ÷ the basket's earlier_total"`
	OldAverage    PriceExactAmount `json:"old_average" doc:"Average per-unit price of its bought points in the earlier 12 months"`
	NewAverage    PriceExactAmount `json:"new_average" doc:"Average per-unit price of its bought points in the last 12 months"`
	Change        PriceRatio       `json:"change" doc:"new_average ÷ old_average − 1"`
	Contribution  PriceRatio       `json:"contribution" doc:"weight × change; the contributions add up to the rate"`
	EarlierPoints int              `json:"earlier_points"`
	RecentPoints  int              `json:"recent_points"`
}

// InflationBenchmark is an official figure you typed in for comparison.
type InflationBenchmark struct {
	Currency string     `json:"currency"`
	Rate     PriceRatio `json:"rate" doc:"As you entered it (e.g. 5.40 %)"`
	Label    string     `json:"label" doc:"e.g. Official CPI"`
	NotedOn  *string    `json:"noted_on,omitempty"`
	Version  int32      `json:"version"`
}

// InflationCurrency is My inflation in one currency (currencies are never
// mixed).
type InflationCurrency struct {
	Currency     string              `json:"currency"`
	Rate         *PriceRatio         `json:"rate,omitempty" doc:"Σ weight × change over the basket; absent when the basket is empty"`
	ProductCount int                 `json:"product_count" doc:"Products in the basket (\"Based on {n} products you track\")"`
	EarlierTotal apitypes.Money      `json:"earlier_total" doc:"What the basket cost in the earlier 12 months (the weights' denominator)"`
	RecentTotal  apitypes.Money      `json:"recent_total" doc:"What the basket cost in the last 12 months"`
	Spending     apitypes.Money      `json:"spending" doc:"All your spending in this currency in the last 12 months (posted expenses, your share of group expenses, less refunds)"`
	Coverage     *PriceRatio         `json:"coverage,omitempty" doc:"recent_total ÷ spending (at most 100 %); absent without spending"`
	LowCoverage  bool                `json:"low_coverage" doc:"Coverage under 10 %: the figure covers a small part of your spending (false when there is no coverage figure)"`
	Rows         []InflationRow      `json:"rows" doc:"The full table, largest weight first"`
	Benchmark    *InflationBenchmark `json:"benchmark,omitempty"`
}

// InflationNotInBasket is a tracked product left out of My inflation, and why.
type InflationNotInBasket struct {
	ProductID uuid.UUID `json:"product_id"`
	Name      string    `json:"name"`
	Reason    string    `json:"reason" enum:"no_recent_purchase,no_earlier_purchase,no_purchases" doc:"A product needs a bought point in both the last 12 months and the 12 months before (price checks never count)"`
}

// MyInflation is the My inflation page.
type MyInflation struct {
	AsOf        string                 `json:"as_of"`
	Recent      PriceBookPeriod        `json:"recent" doc:"The last 12 months"`
	Earlier     PriceBookPeriod        `json:"earlier" doc:"The 12 months before"`
	Currencies  []InflationCurrency    `json:"currencies"`
	NotInBasket []InflationNotInBasket `json:"not_in_basket"`
	Benchmarks  []InflationBenchmark   `json:"benchmarks"`
}

func spending(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, from, to time.Time) (int64, error) {
	var v int64
	err := tx.QueryRow(ctx, `select coalesce(sum(`+finance.SQLNetSpending("t")+`), 0)::bigint
		from transactions t where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.currency = $2
		and t.local_date >= $3 and t.local_date <= $4`, uid, cur, from, to).Scan(&v)
	return v, err
}

func loadBenchmarks(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]InflationBenchmark, error) {
	rows, err := tx.Query(ctx, `select currency, rate_bp, label, noted_on, version from price_book_benchmarks where user_id = $1 order by currency`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InflationBenchmark{}
	for rows.Next() {
		var b InflationBenchmark
		var bp int64
		var on *time.Time
		if err := rows.Scan(&b.Currency, &bp, &b.Label, &on, &b.Version); err != nil {
			return nil, err
		}
		b.Rate = ratio(big.NewRat(bp, 10000))
		if on != nil {
			d := dateStr(*on)
			b.NotedOn = &d
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) inflation(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*MyInflation, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	recentFrom, earlierFrom := today.AddDate(-1, 0, 1), today.AddDate(-2, 0, 1)
	out := &MyInflation{AsOf: dateStr(today), Recent: PriceBookPeriod{dateStr(recentFrom), dateStr(today)},
		Earlier: PriceBookPeriod{dateStr(earlierFrom), dateStr(recentFrom.AddDate(0, 0, -1))}, Currencies: []InflationCurrency{}, NotInBasket: []InflationNotInBasket{}}
	if out.Benchmarks, err = loadBenchmarks(ctx, tx, uid); err != nil {
		return nil, err
	}
	products, err := s.products(ctx, tx, uid, TrackedProductFilter{Status: "all"})
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]*productRow{}
	ids := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	pts, err := loadPoints(ctx, tx, `p.product_id = any($1) and p.kind = 'bought' and p.observed_on >= $2 and p.observed_on <= $3`, ids, earlierFrom, today)
	if err != nil {
		return nil, err
	}
	// Per currency, per product.
	inputs := map[string]map[uuid.UUID][]pricecalc.Point{}
	for _, x := range pts {
		x.compute(byID[x.productID].Unit)
		if inputs[x.cur] == nil {
			inputs[x.cur] = map[uuid.UUID][]pricecalc.Point{}
		}
		inputs[x.cur][x.productID] = append(inputs[x.cur][x.productID], x.domain())
	}
	curs := make([]string, 0, len(inputs))
	for c := range inputs {
		curs = append(curs, c)
	}
	for _, b := range out.Benchmarks {
		if inputs[b.Currency] == nil {
			curs = append(curs, b.Currency)
		}
	}
	sort.Strings(curs)
	inBasket := map[uuid.UUID]bool{}
	for _, cur := range curs {
		var in []pricecalc.BasketInput
		for _, id := range ids {
			if ps := inputs[cur][id]; len(ps) > 0 {
				in = append(in, pricecalc.BasketInput{ProductID: id, Points: ps})
			}
		}
		b := pricecalc.Inflation(in, today)
		ic := InflationCurrency{Currency: cur, ProductCount: len(b.Rows), EarlierTotal: apitypes.M(b.EarlierTotal, cur),
			RecentTotal: apitypes.M(b.RecentTotal, cur), Rows: []InflationRow{}, Rate: ratioP(b.Rate)}
		for _, r := range b.Rows {
			p := byID[r.ProductID]
			inBasket[r.ProductID] = true
			ic.Rows = append(ic.Rows, InflationRow{ProductID: p.ID, Name: p.Name, Group: p.Group, Unit: p.Unit, EarlierSpend: apitypes.M(r.EarlierSpend, cur),
				RecentSpend: apitypes.M(r.RecentSpend, cur), Weight: ratio(r.Weight), OldAverage: exactAmount(r.OldAvg, cur),
				NewAverage: exactAmount(r.NewAvg, cur), Change: ratio(r.Change), Contribution: ratio(r.Contribution), EarlierPoints: r.EarlierPoints,
				RecentPoints: r.RecentPoints})
		}
		total, err := spending(ctx, tx, uid, cur, recentFrom, today)
		if err != nil {
			return nil, err
		}
		ic.Spending = apitypes.M(total, cur)
		if c := pricecalc.Coverage(b.RecentTotal, total); c != nil {
			ic.Coverage = ratioP(c)
			ic.LowCoverage = pricecalc.BasisPoints(c) < pricecalc.LowCoverageBP
		}
		for i := range out.Benchmarks {
			if out.Benchmarks[i].Currency == cur {
				bm := out.Benchmarks[i]
				ic.Benchmark = &bm
			}
		}
		out.Currencies = append(out.Currencies, ic)
	}
	for _, p := range products {
		if inBasket[p.ID] || p.Archived {
			continue
		}
		recent, earlier := false, false
		for _, cur := range curs {
			r, e := pricecalc.Periods(inputs[cur][p.ID], today)
			recent, earlier = recent || len(r) > 0, earlier || len(e) > 0
		}
		reason := "no_purchases"
		switch {
		case recent && !earlier:
			reason = "no_earlier_purchase"
		case earlier && !recent:
			reason = "no_recent_purchase"
		case recent && earlier:
			reason = "no_earlier_purchase" // only in different currencies
		}
		out.NotInBasket = append(out.NotInBasket, InflationNotInBasket{ProductID: p.ID, Name: p.Name, Reason: reason})
	}
	return out, nil
}

// GetInflation computes My inflation, per currency, with the full table.
func (s *Service) GetInflation(ctx context.Context) (*MyInflation, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MyInflation
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.inflation(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

// InflationBenchmarkInput sets an official figure for one currency.
type InflationBenchmarkInput struct {
	Rate    string `json:"rate" pattern:"^-?[0-9]{1,4}(\\.[0-9]{1,2})?$" doc:"Percent, e.g. 5.4"`
	Label   string `json:"label" minLength:"1" maxLength:"60" doc:"e.g. Official CPI"`
	NotedOn string `json:"noted_on,omitempty" doc:"YYYY-MM-DD: when the figure was published or noted"`
	Version int32  `json:"version" minimum:"0" doc:"The benchmark's version; 0 to add one"`
}

var rateRe = regexp.MustCompile(`^-?[0-9]{1,4}(\.[0-9]{1,2})?$`)

func parseRateBP(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !rateRe.MatchString(s) {
		return 0, apperr.FieldError("body.rate", "Enter a percentage with at most 2 decimals, e.g. 5.4.")
	}
	r, _ := new(big.Rat).SetString(s)
	bp := pricecalc.Round(r.Mul(r, big.NewRat(100, 1)))
	if bp < -10000 || bp > 100000 {
		return 0, apperr.FieldError("body.rate", "Enter a percentage from -100 to 1000.")
	}
	return bp, nil
}

// SetBenchmark saves the official figure you typed in for a currency
// (Montra never fetches one).
func (s *Service) SetBenchmark(ctx context.Context, cur string, in InflationBenchmarkInput) (*InflationBenchmark, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if !currency.Valid(cur) {
		return nil, apperr.FieldError("path.currency", "Unsupported currency.")
	}
	bp, err := parseRateBP(in.Rate)
	if err != nil {
		return nil, err
	}
	label, err := requiredText("body.label", in.Label, 60, "Name the figure, e.g. Official CPI.")
	if err != nil {
		return nil, err
	}
	var on *time.Time
	if in.NotedOn != "" {
		d, err := parseDate("body.noted_on", in.NotedOn)
		if err != nil {
			return nil, err
		}
		on = &d
	}
	var out *InflationBenchmark
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var ver int32
		err := tx.QueryRow(ctx, `select version from price_book_benchmarks where user_id = $1 and currency = $2 for update`, uid, cur).Scan(&ver)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		if ver != in.Version {
			return apperr.VersionConflict()
		}
		if ver == 0 {
			_, err = tx.Exec(ctx, `insert into price_book_benchmarks (user_id, currency, rate_bp, label, noted_on) values ($1,$2,$3,$4,$5)`,
				uid, cur, bp, label, on)
		} else {
			_, err = tx.Exec(ctx, `update price_book_benchmarks set rate_bp = $3, label = $4, noted_on = $5, version = version + 1
				where user_id = $1 and currency = $2`, uid, cur, bp, label, on)
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "price_book_benchmark", EntityID: &uid,
			Action: "saved", Changes: map[string]any{"currency": cur, "rate_bp": bp}}); err != nil {
			return err
		}
		bs, err := loadBenchmarks(ctx, tx, uid)
		for i := range bs {
			if bs[i].Currency == cur {
				out = &bs[i]
			}
		}
		return err
	})
	return out, database.MapError(err)
}

// DeleteBenchmark removes the official figure for a currency.
func (s *Service) DeleteBenchmark(ctx context.Context, cur string, version int32) error {
	uid, err := userCtx(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var ver int32
		err := tx.QueryRow(ctx, `select version from price_book_benchmarks where user_id = $1 and currency = $2 for update`, uid, cur).Scan(&ver)
		if database.IsNoRows(err) {
			return apperr.NotFound("benchmark")
		}
		if err != nil {
			return err
		}
		if ver != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from price_book_benchmarks where user_id = $1 and currency = $2`, uid, cur); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "price_book_benchmark", EntityID: &uid,
			Action: "deleted", Changes: map[string]any{"currency": cur}})
	})
	return database.MapError(err)
}

// InflationSnapshot is My inflation saved on a day.
type InflationSnapshot struct {
	ID           uuid.UUID         `json:"id"`
	Currency     string            `json:"currency"`
	AsOf         string            `json:"as_of"`
	RateBP       int64             `json:"rate_basis_points"`
	CoverageBP   *int64            `json:"coverage_basis_points,omitempty"`
	ProductCount int               `json:"product_count"`
	Result       InflationCurrency `json:"result" doc:"The table as it was shown"`
	CreatedAt    time.Time         `json:"created_at"`
}

// InflationSnapshotInput saves today's My inflation for a currency.
type InflationSnapshotInput struct {
	Currency string `json:"currency" pattern:"^[A-Z]{3}$"`
}

func scanSnapshots(rows pgx.Rows) ([]InflationSnapshot, error) {
	defer rows.Close()
	out := []InflationSnapshot{}
	for rows.Next() {
		var x InflationSnapshot
		var on time.Time
		var raw []byte
		if err := rows.Scan(&x.ID, &x.Currency, &on, &x.RateBP, &x.CoverageBP, &x.ProductCount, &raw, &x.CreatedAt); err != nil {
			return nil, err
		}
		x.AsOf = dateStr(on)
		if err := json.Unmarshal(raw, &x.Result); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

const snapshotCols = `id, currency, as_of, rate_bp, coverage_bp, product_count, result, created_at`

// SaveSnapshot saves today's My inflation for a currency (idempotent per
// key; one per currency per day).
func (s *Service) SaveSnapshot(ctx context.Context, key string, in InflationSnapshotInput) (*InflationSnapshot, bool, error) {
	return idem(ctx, s, key, "price_book.inflation_snapshots.create", in, func(tx pgx.Tx, uid uuid.UUID) (InflationSnapshot, error) {
		inf, err := s.inflation(ctx, tx, uid)
		if err != nil {
			return InflationSnapshot{}, err
		}
		var ic *InflationCurrency
		for i := range inf.Currencies {
			if inf.Currencies[i].Currency == in.Currency {
				ic = &inf.Currencies[i]
			}
		}
		if ic == nil || ic.Rate == nil {
			return InflationSnapshot{}, apperr.Rule("basket_empty", "There is no My inflation figure in this currency yet.", nil)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from price_book_inflation_snapshots where user_id = $1 and currency = $2 and as_of = $3)`,
			uid, in.Currency, inf.AsOf).Scan(&exists); err != nil {
			return InflationSnapshot{}, err
		}
		if exists {
			return InflationSnapshot{}, apperr.ConflictCode("snapshot_exists", "You already saved My inflation in this currency today.", nil)
		}
		raw, err := json.Marshal(ic)
		if err != nil {
			return InflationSnapshot{}, err
		}
		var cov *int64
		if ic.Coverage != nil {
			cov = &ic.Coverage.BasisPoints
		}
		rows, err := tx.Query(ctx, `insert into price_book_inflation_snapshots (user_id, currency, as_of, rate_bp, coverage_bp, product_count, result)
			values ($1,$2,$3,$4,$5,$6,$7) returning `+snapshotCols, uid, in.Currency, inf.AsOf, ic.Rate.BasisPoints, cov, ic.ProductCount, raw)
		if err != nil {
			return InflationSnapshot{}, err
		}
		l, err := scanSnapshots(rows)
		if err != nil {
			return InflationSnapshot{}, err
		}
		return l[0], nil
	})
}

// ListSnapshots lists saved snapshots, newest first (at most 100).
func (s *Service) ListSnapshots(ctx context.Context, cur string) ([]InflationSnapshot, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out []InflationSnapshot
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+snapshotCols+` from price_book_inflation_snapshots where user_id = $1 and ($2 = '' or currency = $2)
			order by as_of desc, created_at desc limit 100`, uid, cur)
		if err != nil {
			return err
		}
		out, err = scanSnapshots(rows)
		return err
	})
	return out, database.MapError(err)
}
