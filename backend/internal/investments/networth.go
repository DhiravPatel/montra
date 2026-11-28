package investments

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// NetWorthParts is one currency's net worth on a date. total always
// equals accounts_assets − accounts_liabilities + holdings +
// recorded_owed_to_me − recorded_i_owe + claims_receivable.
type NetWorthParts struct {
	Currency            string         `json:"currency"`
	AccountsAssets      apitypes.Money `json:"accounts_assets" doc:"Ledger balances of asset accounts that are not closed (investment accounts: the cash part)"`
	AccountsLiabilities apitypes.Money `json:"accounts_liabilities" doc:"Owed on cards and loans (positive)"`
	AccountsNet         apitypes.Money `json:"accounts_net" doc:"assets − liabilities, as /analytics/accounts"`
	Holdings            apitypes.Money `json:"holdings" doc:"Holdings not already counted in an account (the invested part)"`
	RecordedOwedToMe    apitypes.Money `json:"recorded_owed_to_me" doc:"Lend & Borrow: owed to you (recorded, not guaranteed)"`
	RecordedIOwe        apitypes.Money `json:"recorded_i_owe" doc:"Lend & Borrow: what you owe (recorded)"`
	ClaimsReceivable    apitypes.Money `json:"claims_receivable" doc:"Outstanding reimbursement claims (recorded, not guaranteed)"`
	Total               apitypes.Money `json:"total"`
}

// NetWorthPoint is one date of the timeline.
type NetWorthPoint struct {
	Date       string          `json:"date"`
	Live       bool            `json:"live" doc:"Computed now (today); other points are the daily snapshots"`
	Currencies []NetWorthParts `json:"currencies" doc:"Never added together; see converted"`
	Converted  *ConvertedTotal `json:"converted,omitempty" doc:"Only with display_currency: the totals converted at that date's rates"`
}

// NetWorthTimeline is the net-worth timeline.
type NetWorthTimeline struct {
	From          string          `json:"from"`
	To            string          `json:"to"`
	Points        []NetWorthPoint `json:"points" doc:"Oldest first; the last is today (live)"`
	Current       NetWorthPoint   `json:"current"`
	RuleCode      string          `json:"rule_code" enum:"no_double_counting"`
	Rule          string          `json:"rule" doc:"How nothing is counted twice (English; localize with rule_code)"`
	RecordedCode  string          `json:"recorded_label_code" enum:"recorded_not_guaranteed"`
	RecordedLabel string          `json:"recorded_label"`
}

// NetWorthHolding is one holding in a date's breakdown.
type NetWorthHolding struct {
	HoldingID        uuid.UUID      `json:"holding_id"`
	Label            string         `json:"label"`
	HoldingType      string         `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	Value            apitypes.Money `json:"value"`
	Source           string         `json:"source" enum:"recorded,cost"`
	CountedInAccount bool           `json:"counted_in_account" doc:"Already in accounts (the linked account's balance stands for it): not added to holdings"`
}

// NetWorthBreakdown is one date with its parts and holdings.
type NetWorthBreakdown struct {
	NetWorthPoint
	Holdings []NetWorthHolding `json:"holdings"`
	RuleCode string            `json:"rule_code" enum:"no_double_counting"`
	Rule     string            `json:"rule"`
}

// NetWorthInput asks for the timeline.
type NetWorthInput struct {
	Days            int    `query:"days" minimum:"7" maximum:"730" default:"90" doc:"How far back (default 90 days)"`
	DisplayCurrency string `query:"display_currency" doc:"Optional: also convert each date's totals, disclosing the rates"`
}

// NetWorthBreakdownInput asks for one date.
type NetWorthBreakdownInput struct {
	Date            string `query:"date" doc:"YYYY-MM-DD (default today, live)"`
	DisplayCurrency string `query:"display_currency"`
}

const ruleText = "Accounts count their ledger balance once. A holding linked to an investment account adds its value as the invested part while the account's balance is the cash part; a holding marked as already counted in its account adds nothing more. Lend & Borrow and reimbursement claims are recorded, not guaranteed."

// nwHolding is a holding's part of one day's net worth.
type nwHolding struct {
	HoldingID        uuid.UUID `json:"holding_id"`
	HoldingType      string    `json:"holding_type"`
	Currency         string    `json:"currency"`
	ValueMinor       int64     `json:"value_minor"`
	Source           string    `json:"source"`
	CountedInAccount bool      `json:"counted_in_account"`
}

// netWorthDay is one day's net worth per currency with its holdings.
type netWorthDay struct {
	parts    map[string]*invcalc.NetWorth
	present  map[string]bool
	holdings []nwHolding
}

// computeInTx computes today's net worth inside the caller's RLS
// transaction (ADR-062):
//
//	accounts (assets − liabilities, every account that is not closed)
//	+ holdings (not archived, started, not ended; a holding counted in its
//	  account adds nothing — the account already holds it)
//	+ Lend & Borrow recorded (owed to me − I owe)
//	+ outstanding reimbursement claims (recorded).
func (s *Service) computeInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, day time.Time) (*netWorthDay, error) {
	out := &netWorthDay{parts: map[string]*invcalc.NetWorth{}, present: map[string]bool{}, holdings: []nwHolding{}}
	get := func(c string) *invcalc.NetWorth {
		p := out.parts[c]
		if p == nil {
			p = &invcalc.NetWorth{}
			out.parts[c] = p
		}
		return p
	}
	if s.Accounts != nil {
		ts, err := s.Accounts(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			p := get(t.Currency)
			p.AccountsAssets += t.AssetsMinor
			p.AccountsLiabilities += t.LiabilitiesMinor
			out.present[t.Currency] = true
		}
	}
	rows, err := tx.Query(ctx, `select `+holdingCols+holdingFrom+` where h.user_id = $1 and h.archived_at is null and h.started_on <= $2
		and (h.closed_on is null or h.closed_on > $2)`, uid, day)
	if err != nil {
		return nil, err
	}
	hs := []*holding{}
	ids := []uuid.UUID{}
	for rows.Next() {
		h, err := scanHolding(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		hs = append(hs, h)
		ids = append(ids, h.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	b, err := loadBookWith(ctx, tx, uid, ids, bookOpts{valuesAsOf: &day, flowTotalsAsOf: &day})
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		v := b.valueAt(h, day)
		if !v.Counted || v.Source == "closed" {
			continue
		}
		// A holding counted in its account adds nothing: the account's
		// balance already stands for it. Its account must still be open
		// (a closed account is no longer counted, so the holding is).
		inAccount := h.CountedInAccount && h.AccountID != nil && h.AccountStatus != nil && *h.AccountStatus != "closed"
		out.holdings = append(out.holdings, nwHolding{HoldingID: h.ID, HoldingType: h.Type, Currency: h.Currency, ValueMinor: v.Value, Source: v.Source,
			CountedInAccount: inAccount})
		out.present[h.Currency] = true
		if !inAccount {
			get(h.Currency).Holdings += v.Value
		}
	}
	if s.Recorded != nil {
		ps, err := s.Recorded(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			if p.OwedToMeMinor == 0 && p.IOweMinor == 0 {
				continue
			}
			x := get(p.Currency)
			x.OwedToMe += p.OwedToMeMinor
			x.IOwe += p.IOweMinor
			out.present[p.Currency] = true
		}
	}
	if s.ClaimsReceivable != nil {
		m, err := s.ClaimsReceivable(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		for c, v := range m {
			if v <= 0 {
				continue
			}
			get(c).ClaimsReceivable += v
			out.present[c] = true
		}
	}
	for c := range out.parts {
		if !out.present[c] {
			delete(out.parts, c)
		}
	}
	return out, nil
}

func partsDTO(c string, n invcalc.NetWorth) (NetWorthParts, error) {
	total, err := n.Total()
	if err != nil {
		return NetWorthParts{}, err
	}
	return NetWorthParts{Currency: c, AccountsAssets: money(n.AccountsAssets, c), AccountsLiabilities: money(n.AccountsLiabilities, c),
		AccountsNet: money(n.AccountsAssets-n.AccountsLiabilities, c), Holdings: money(n.Holdings, c), RecordedOwedToMe: money(n.OwedToMe, c),
		RecordedIOwe: money(n.IOwe, c), ClaimsReceivable: money(n.ClaimsReceivable, c), Total: money(total, c)}, nil
}

func (d *netWorthDay) point(date time.Time, live bool) (NetWorthPoint, error) {
	p := NetWorthPoint{Date: dateStr(date), Live: live, Currencies: []NetWorthParts{}}
	curs := make([]string, 0, len(d.parts))
	for c := range d.parts {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	for _, c := range curs {
		x, err := partsDTO(c, *d.parts[c])
		if err != nil {
			return p, err
		}
		p.Currencies = append(p.Currencies, x)
	}
	return p, nil
}

func (s *Service) convertPoint(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p *NetWorthPoint, display string) error {
	if display == "" {
		return nil
	}
	date, _ := time.Parse(time.DateOnly, p.Date)
	totals := map[string]int64{}
	for _, c := range p.Currencies {
		totals[c.Currency] = c.Total.AmountMinor
	}
	conv, err := convert(ctx, tx, uid, totals, display, date)
	if err != nil {
		return err
	}
	conv.ByCurrency = nil
	p.Converted = conv
	return nil
}

// NetWorth returns the timeline: the stored daily snapshots in the window
// and today's figures computed now.
func (s *Service) NetWorth(ctx context.Context, in NetWorthInput) (*NetWorthTimeline, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if in.DisplayCurrency != "" && !currency.Valid(in.DisplayCurrency) {
		return nil, apperr.FieldError("query.display_currency", "Unsupported currency.")
	}
	days := in.Days
	if days == 0 {
		days = 90
	}
	if days < 7 || days > 730 {
		return nil, apperr.FieldError("query.days", "Choose 7 to 730 days.")
	}
	out := &NetWorthTimeline{Points: []NetWorthPoint{}, RuleCode: "no_double_counting", Rule: ruleText, RecordedCode: "recorded_not_guaranteed",
		RecordedLabel: "Recorded, not guaranteed."}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		from := today.AddDate(0, 0, -days)
		out.From, out.To = dateStr(from), dateStr(today)
		rows, err := tx.Query(ctx, `select snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor,
			recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor from net_worth_snapshots
			where user_id = $1 and snapshot_date >= $2 and snapshot_date < $3 order by snapshot_date, currency`, uid, from, today)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d time.Time
			var c string
			var n invcalc.NetWorth
			var total int64
			if err := rows.Scan(&d, &c, &n.AccountsAssets, &n.AccountsLiabilities, &n.Holdings, &n.OwedToMe, &n.IOwe, &n.ClaimsReceivable, &total); err != nil {
				rows.Close()
				return err
			}
			x, err := partsDTO(c, n)
			if err != nil {
				rows.Close()
				return err
			}
			ds := dateStr(d)
			if k := len(out.Points); k == 0 || out.Points[k-1].Date != ds {
				out.Points = append(out.Points, NetWorthPoint{Date: ds, Currencies: []NetWorthParts{}})
			}
			out.Points[len(out.Points)-1].Currencies = append(out.Points[len(out.Points)-1].Currencies, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		day, err := s.computeInTx(ctx, tx, uid, today)
		if err != nil {
			return err
		}
		cur, err := day.point(today, true)
		if err != nil {
			return err
		}
		out.Points = append(out.Points, cur)
		for i := range out.Points {
			if err := s.convertPoint(ctx, tx, uid, &out.Points[i], in.DisplayCurrency); err != nil {
				return err
			}
		}
		out.Current = out.Points[len(out.Points)-1]
		return nil
	})
	return out, database.MapError(err)
}

// Breakdown returns one date's parts and the holdings behind them (a
// stored snapshot, or today computed now).
func (s *Service) Breakdown(ctx context.Context, in NetWorthBreakdownInput) (*NetWorthBreakdown, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if in.DisplayCurrency != "" && !currency.Valid(in.DisplayCurrency) {
		return nil, apperr.FieldError("query.display_currency", "Unsupported currency.")
	}
	out := &NetWorthBreakdown{Holdings: []NetWorthHolding{}, RuleCode: "no_double_counting", Rule: ruleText}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		date := today
		if in.Date != "" {
			if date, err = parseDate("query.date", in.Date); err != nil {
				return err
			}
		}
		var day *netWorthDay
		live := !date.Before(today)
		if live {
			if date.After(today) {
				return apperr.FieldError("query.date", "Choose today or an earlier date.")
			}
			if day, err = s.computeInTx(ctx, tx, uid, today); err != nil {
				return err
			}
		} else if day, err = loadSnapshot(ctx, tx, uid, date); err != nil {
			return err
		}
		if out.NetWorthPoint, err = day.point(date, live); err != nil {
			return err
		}
		if err := s.convertPoint(ctx, tx, uid, &out.NetWorthPoint, in.DisplayCurrency); err != nil {
			return err
		}
		labels := map[uuid.UUID]string{}
		ids := []uuid.UUID{}
		for _, h := range day.holdings {
			ids = append(ids, h.HoldingID)
		}
		rows, err := tx.Query(ctx, `select id, label from investment_holdings where user_id = $1 and id = any($2)`, uid, ids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			var l string
			if err := rows.Scan(&id, &l); err != nil {
				rows.Close()
				return err
			}
			labels[id] = l
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, h := range day.holdings {
			lbl, ok := labels[h.HoldingID]
			if !ok {
				continue
			}
			out.Holdings = append(out.Holdings, NetWorthHolding{HoldingID: h.HoldingID, Label: lbl, HoldingType: h.HoldingType,
				Value: money(h.ValueMinor, h.Currency), Source: h.Source, CountedInAccount: h.CountedInAccount})
		}
		return nil
	})
	return out, database.MapError(err)
}

// loadSnapshot reads a stored day (404 when none was taken that day).
func loadSnapshot(ctx context.Context, tx pgx.Tx, uid uuid.UUID, date time.Time) (*netWorthDay, error) {
	day := &netWorthDay{parts: map[string]*invcalc.NetWorth{}, present: map[string]bool{}, holdings: []nwHolding{}}
	rows, err := tx.Query(ctx, `select currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor, recorded_owed_to_me_minor,
		recorded_i_owe_minor, claims_receivable_minor, holdings from net_worth_snapshots where user_id = $1 and snapshot_date = $2`, uid, date)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c string
		var n invcalc.NetWorth
		var raw []byte
		if err := rows.Scan(&c, &n.AccountsAssets, &n.AccountsLiabilities, &n.Holdings, &n.OwedToMe, &n.IOwe, &n.ClaimsReceivable, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		day.parts[c], day.present[c] = &n, true
		var hs []nwHolding
		if err := json.Unmarshal(raw, &hs); err == nil {
			day.holdings = append(day.holdings, hs...)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(day.parts) == 0 {
		return nil, apperr.NotFound("net_worth_snapshot")
	}
	return day, nil
}

// SnapshotUser takes (or re-takes) one person's snapshot for their today,
// inside their RLS transaction: the day's rows are replaced, so running it
// twice is idempotent. It reports how many currencies were written.
func (s *Service) SnapshotUser(ctx context.Context, uid uuid.UUID) (int, error) {
	db := s.ReadDB
	if db == nil {
		db = s.DB
	}
	n := 0
	err := db.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		day, err := s.computeInTx(ctx, tx, uid, today)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from net_worth_snapshots where user_id = $1 and snapshot_date = $2`, uid, today); err != nil {
			return err
		}
		byCur := map[string][]nwHolding{}
		for _, h := range day.holdings {
			byCur[h.Currency] = append(byCur[h.Currency], h)
		}
		for c, p := range day.parts {
			total, err := p.Total()
			if err != nil {
				return err
			}
			hs := byCur[c]
			if hs == nil {
				hs = []nwHolding{}
			}
			raw, err := json.Marshal(hs)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor,
				holdings_minor, recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor, holdings)
				values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, uid, today, c, p.AccountsAssets, p.AccountsLiabilities, p.Holdings, p.OwedToMe, p.IOwe,
				p.ClaimsReceivable, total, raw); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, database.MapError(err)
}
