package giftregister

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/domain/giftcalc"
	moneyx "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// GiftCountLine is one denomination of a cash count.
type GiftCountLine struct {
	Kind     string         `json:"kind" enum:"note,coin"`
	Value    apitypes.Money `json:"value"`
	Quantity int64          `json:"quantity"`
}

// GiftDepositSplit is one deposit transaction.
type GiftDepositSplit struct {
	Amount        apitypes.Money `json:"amount"`
	AccountID     *uuid.UUID     `json:"account_id,omitempty" doc:"Shown only to the person who deposited"`
	TransactionID *uuid.UUID     `json:"transaction_id,omitempty" doc:"Shown only to the person who deposited"`
}

// GiftEnvelopeCount is the envelope check of one currency at our event.
type GiftEnvelopeCount struct {
	Currency     string             `json:"currency"`
	Entries      apitypes.Money     `json:"entries" doc:"Cash entered (received at this event) when the count was saved"`
	EntriesCount int                `json:"entries_count"`
	Counted      apitypes.Money     `json:"counted" doc:"Cash actually counted"`
	Difference   apitypes.Money     `json:"difference" doc:"counted − entries (negative: less cash than entered)"`
	Status       string             `json:"status" enum:"matched,difference"`
	Lines        []GiftCountLine    `json:"lines" doc:"Denominations, when counted with the denomination counter"`
	CountedAt    time.Time          `json:"counted_at"`
	CountedBy    GiftAddedBy        `json:"counted_by"`
	Deposited    bool               `json:"deposited"`
	DepositedAt  *time.Time         `json:"deposited_at,omitempty"`
	DepositedBy  *GiftAddedBy       `json:"deposited_by,omitempty"`
	Deposit      []GiftDepositSplit `json:"deposit"`
	Version      int32              `json:"version"`
}

type storedLine struct {
	Kind     string `json:"kind"`
	Value    int64  `json:"value_minor"`
	Quantity int64  `json:"quantity"`
}

type storedSplit struct {
	AccountID     uuid.UUID `json:"account_id"`
	TransactionID uuid.UUID `json:"transaction_id"`
	Amount        int64     `json:"amount_minor"`
	By            uuid.UUID `json:"by"`
}

func loadCounts(ctx context.Context, tx pgx.Tx, p *people, eventID uuid.UUID) ([]GiftEnvelopeCount, error) {
	rows, err := tx.Query(ctx, `select currency, entries_minor, entries_count, counted_minor, difference_minor, lines, counted_by, counted_at,
		deposited_at, deposited_by, deposit, version from gift_event_counts where event_id = $1 order by currency`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GiftEnvelopeCount{}
	for rows.Next() {
		var c GiftEnvelopeCount
		var entries, counted, diff int64
		var lines, deposit []byte
		var by, depBy *uuid.UUID
		if err := rows.Scan(&c.Currency, &entries, &c.EntriesCount, &counted, &diff, &lines, &by, &c.CountedAt, &c.DepositedAt, &depBy, &deposit,
			&c.Version); err != nil {
			return nil, err
		}
		c.Entries, c.Counted, c.Difference = money(entries, c.Currency), money(counted, c.Currency), money(diff, c.Currency)
		c.Status = "difference"
		if diff == 0 {
			c.Status = "matched"
		}
		c.CountedBy = p.addedBy(by)
		c.Lines, c.Deposit = []GiftCountLine{}, []GiftDepositSplit{}
		var ls []storedLine
		_ = json.Unmarshal(lines, &ls)
		for _, l := range ls {
			c.Lines = append(c.Lines, GiftCountLine{Kind: l.Kind, Value: money(l.Value, c.Currency), Quantity: l.Quantity})
		}
		if c.DepositedAt != nil {
			c.Deposited = true
			d := p.addedBy(depBy)
			c.DepositedBy = &d
			var ss []storedSplit
			_ = json.Unmarshal(deposit, &ss)
			for _, s := range ss {
				sp := GiftDepositSplit{Amount: money(s.Amount, c.Currency)}
				if s.By == p.me {
					a, t := s.AccountID, s.TransactionID
					sp.AccountID, sp.TransactionID = &a, &t
				}
				c.Deposit = append(c.Deposit, sp)
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GiftEnvelopeTotals are the entries of one currency at our event.
type GiftEnvelopeTotals struct {
	Currency       string         `json:"currency"`
	Cash           apitypes.Money `json:"cash"`
	CashCount      int            `json:"cash_count"`
	ItemsEstimated apitypes.Money `json:"items_estimated"`
	ItemCount      int            `json:"item_count"`
}

// GiftEnvelopeSession is envelope counting mode for our event.
type GiftEnvelopeSession struct {
	Event              GiftEvent            `json:"event"`
	Entries            []Gift               `json:"entries" doc:"Gifts received at this event, newest first; voided ones are included, marked voided"`
	Totals             []GiftEnvelopeTotals `json:"totals" doc:"Running totals per currency (voided entries are left out)"`
	Count              int                  `json:"count" doc:"Entries so far (voided ones are left out)"`
	NextEnvelopeNumber int                  `json:"next_envelope_number" doc:"One more than the highest envelope number entered"`
	Counts             []GiftEnvelopeCount  `json:"counts" doc:"Saved cash counts per currency"`
}

func (s *Service) session(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*GiftEnvelopeSession, error) {
	t, _, err := today(ctx, tx, me, s.now())
	if err != nil {
		return nil, err
	}
	x, r, err := loadEvent(ctx, tx, id, t, false)
	if err != nil {
		return nil, err
	}
	if x.Side != SideOurs {
		return nil, apperr.Rule("event_not_ours", "Envelope counting is for your own events.", nil)
	}
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	out := &GiftEnvelopeSession{Event: x.dto(p), Entries: []Gift{}, Totals: []GiftEnvelopeTotals{}}
	rows, err := queryGifts(ctx, tx, `g.event_id = $1 and g.direction = 'received' order by g.created_at desc, g.id desc limit 5000`, id)
	if err != nil {
		return nil, err
	}
	var calc []giftcalc.Gift
	for _, g := range rows {
		out.Entries = append(out.Entries, g.dto(p))
		if g.live() {
			calc = append(calc, g.calc())
		}
	}
	out.Count = len(calc)
	if out.Totals, err = envelopeTotals(calc); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `select coalesce(max(envelope_number), 0) + 1 from gifts where event_id = $1 and voided_at is null`, id).Scan(&out.NextEnvelopeNumber); err != nil {
		return nil, err
	}
	out.Counts, err = loadCounts(ctx, tx, p, id)
	return out, err
}

func envelopeTotals(calc []giftcalc.Gift) ([]GiftEnvelopeTotals, error) {
	ts, err := giftcalc.Envelopes(calc)
	if err != nil {
		return nil, err
	}
	out := make([]GiftEnvelopeTotals, 0, len(ts))
	for _, t := range ts {
		out = append(out, GiftEnvelopeTotals{Currency: t.Currency, Cash: money(t.CashMinor, t.Currency), CashCount: t.CashCount,
			ItemsEstimated: money(t.ItemsEstimateMinor, t.Currency), ItemCount: t.ItemCount})
	}
	return out, nil
}

// EnvelopeSession returns envelope counting mode for our event.
func (s *Service) EnvelopeSession(ctx context.Context, id uuid.UUID) (*GiftEnvelopeSession, error) {
	var out *GiftEnvelopeSession
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.session(ctx, tx, me, id)
		return err
	})
	return out, err
}

// GiftEnvelopeInput is one envelope (or item) at our event.
type GiftEnvelopeInput struct {
	FamilyID       *uuid.UUID `json:"family_id,omitempty" doc:"Picked from autocomplete"`
	FamilyName     string     `json:"family_name,omitempty" maxLength:"120" doc:"A typed name: the one active card with this name, or a new card created on the fly"`
	Amount         string     `json:"amount" doc:"Cash, or an item's estimated value"`
	Currency       string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	EnvelopeNumber *int32     `json:"envelope_number,omitempty" minimum:"1" maximum:"100000"`
	Kind           string     `json:"kind,omitempty" enum:"cash,item," doc:"Default cash"`
	ItemName       string     `json:"item_name,omitempty" maxLength:"120"`
	PhotoFileID    *uuid.UUID `json:"photo_file_id,omitempty"`
	Note           string     `json:"note,omitempty" maxLength:"500"`
}

// GiftEnvelopeEntryResult is the saved entry with the running totals.
type GiftEnvelopeEntryResult struct {
	Gift               Gift                 `json:"gift"`
	FamilyCreated      bool                 `json:"family_created" doc:"A new card was created for the typed name"`
	Totals             []GiftEnvelopeTotals `json:"totals"`
	Count              int                  `json:"count"`
	NextEnvelopeNumber int                  `json:"next_envelope_number"`
}

// AddEnvelope enters one envelope at our event (idempotent per key; fast
// path for keyboard-first entry).
func (s *Service) AddEnvelope(ctx context.Context, key string, id uuid.UUID, in GiftEnvelopeInput) (*GiftEnvelopeEntryResult, bool, error) {
	var out GiftEnvelopeEntryResult
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_envelope.add:"+id.String(), in, func() (GiftEnvelopeEntryResult, error) {
			x, r, err := loadEvent(ctx, tx, id, time.Time{}, false)
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			if x.Side != SideOurs {
				return GiftEnvelopeEntryResult{}, apperr.Rule("event_not_ours", "Envelope counting is for your own events.", nil)
			}
			cur, err := checkCurrency("body.currency", in.Currency, r)
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			if err := depositedGuard(ctx, tx, id, cur); err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			amt, err := finance.ParseAmount("body.amount", in.Amount, cur)
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			fid, created, err := findOrCreateFamily(ctx, tx, me, r, in.FamilyID, in.FamilyName, "body.")
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			kind := in.Kind
			if kind == "" {
				kind = giftcalc.Cash
			}
			g := giftSpec{FamilyID: fid, EventID: &id, Direction: giftcalc.Received, Kind: kind, Amount: amt, Currency: cur,
				ItemName: cleanText(in.ItemName, 120), Note: cleanText(in.Note, 500), PhotoFileID: in.PhotoFileID, Date: x.date,
				Envelope: in.EnvelopeNumber, Source: SourceEnvelope, field: "body."}
			gid, err := s.createGift(ctx, tx, me, r, g)
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			res := GiftEnvelopeEntryResult{FamilyCreated: created}
			gd, err := s.giftDTO(ctx, tx, me, gid)
			if err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			res.Gift = *gd
			if res.Totals, res.Count, res.NextEnvelopeNumber, err = runningTotals(ctx, tx, id); err != nil {
				return GiftEnvelopeEntryResult{}, err
			}
			return res, nil
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &out, replayed, nil
}

// runningTotals sums the received entries of an event per currency.
func runningTotals(ctx context.Context, tx pgx.Tx, id uuid.UUID) ([]GiftEnvelopeTotals, int, int, error) {
	rows, err := tx.Query(ctx, `select kind, currency, amount_minor from gifts where event_id = $1 and direction = 'received' and voided_at is null`, id)
	if err != nil {
		return nil, 0, 0, err
	}
	calc, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (giftcalc.Gift, error) {
		g := giftcalc.Gift{Direction: giftcalc.Received}
		err := row.Scan(&g.Kind, &g.Currency, &g.AmountMinor)
		return g, err
	})
	if err != nil {
		return nil, 0, 0, err
	}
	tot, err := envelopeTotals(calc)
	if err != nil {
		return nil, 0, 0, err
	}
	var next int
	if err := tx.QueryRow(ctx, `select coalesce(max(envelope_number), 0) + 1 from gifts where event_id = $1 and voided_at is null`, id).Scan(&next); err != nil {
		return nil, 0, 0, err
	}
	return tot, len(calc), next, nil
}

// depositedGuard refuses new cash entries in a currency already deposited.
func depositedGuard(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, cur string) error {
	var deposited bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from gift_event_counts where event_id = $1 and currency = $2 and deposited_at is not null)`,
		eventID, cur).Scan(&deposited); err != nil {
		return err
	}
	if deposited {
		return apperr.ConflictCode("count_deposited", "The cash in this currency was already counted and deposited.", map[string]string{"currency": cur})
	}
	return nil
}

// GiftCountLineInput is one denomination counted.
type GiftCountLineInput struct {
	Kind     string `json:"kind" enum:"note,coin"`
	Value    string `json:"value" doc:"Denomination as a decimal, e.g. 500"`
	Quantity int64  `json:"quantity" minimum:"0" maximum:"1000000"`
}

// GiftCountInput saves the cash actually counted for one currency.
type GiftCountInput struct {
	Version  int32                `json:"version,omitempty" minimum:"0" doc:"Recounting: the saved count's version (counts[].version). Omit (or 0) for the first count of the currency. Stale: 409 VERSION_CONFLICT"`
	Currency string               `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	Counted  string               `json:"counted,omitempty" doc:"The counted total; or send lines from the denomination counter"`
	Lines    []GiftCountLineInput `json:"lines,omitempty" maxItems:"60"`
}

// FinishCount compares the cash entries with the cash actually counted
// (typed, or counted with the denomination counter) and saves the result.
// Recounting replaces it until the cash is deposited.
func (s *Service) FinishCount(ctx context.Context, key string, id uuid.UUID, in GiftCountInput) (*GiftEnvelopeSession, bool, error) {
	var out GiftEnvelopeSession
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_envelope.finish:"+id.String(), in, func() (GiftEnvelopeSession, error) {
			x, r, err := loadEvent(ctx, tx, id, time.Time{}, true)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			if x.Side != SideOurs {
				return GiftEnvelopeSession{}, apperr.Rule("event_not_ours", "Envelope counting is for your own events.", nil)
			}
			cur, err := checkCurrency("body.currency", in.Currency, r)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			if err := depositedGuard(ctx, tx, id, cur); err != nil {
				return GiftEnvelopeSession{}, err
			}
			// A recount replaces the saved count only when the caller saw it
			// (two people counting at once: the last write no longer wins).
			var saved int32
			err = tx.QueryRow(ctx, `select version from gift_event_counts where event_id = $1 and currency = $2 for update`, id, cur).Scan(&saved)
			if err != nil && !database.IsNoRows(err) {
				return GiftEnvelopeSession{}, err
			}
			if in.Version != saved {
				return GiftEnvelopeSession{}, apperr.VersionConflict()
			}
			counted, lines, err := countedTotal(in, cur)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			var entries int64
			var n int
			if err := tx.QueryRow(ctx, `select coalesce(sum(amount_minor), 0), count(*) from gifts where event_id = $1 and direction = 'received'
				and kind = 'cash' and currency = $2 and voided_at is null`, id, cur).Scan(&entries, &n); err != nil {
				return GiftEnvelopeSession{}, err
			}
			cmp, err := cashcount.Compare(counted, entries)
			if err != nil {
				return GiftEnvelopeSession{}, apperr.FieldError("body.counted", "The total is too large.")
			}
			lj, _ := json.Marshal(lines)
			if _, err := tx.Exec(ctx, `insert into gift_event_counts (event_id, register_id, currency, entries_minor, entries_count, counted_minor,
				difference_minor, lines, counted_by, counted_at) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
				on conflict (event_id, currency) do update set entries_minor = excluded.entries_minor, entries_count = excluded.entries_count,
				counted_minor = excluded.counted_minor, difference_minor = excluded.difference_minor, lines = excluded.lines,
				counted_by = excluded.counted_by, counted_at = excluded.counted_at, version = gift_event_counts.version + 1`,
				id, r.ID, cur, entries, n, counted, cmp.Difference, lj, me, s.now()); err != nil {
				return GiftEnvelopeSession{}, err
			}
			if err := record(ctx, tx, me, r, "gift_event", id, "envelopes_counted", map[string]any{"currency": cur, "matched": cmp.Difference == 0,
				"entries_count": n}); err != nil {
				return GiftEnvelopeSession{}, err
			}
			d, err := s.session(ctx, tx, me, id)
			if err != nil {
				return GiftEnvelopeSession{}, err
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

// countedTotal is the typed total or the exact sum of the denominations.
func countedTotal(in GiftCountInput, cur string) (int64, []storedLine, error) {
	lines := []storedLine{}
	if len(in.Lines) == 0 {
		if in.Counted == "" {
			return 0, nil, apperr.FieldError("body.counted", "Enter the cash you counted.")
		}
		v, err := finance.ParseSignedAmount("body.counted", in.Counted, cur)
		if err != nil {
			return 0, nil, err
		}
		if v < 0 {
			return 0, nil, apperr.FieldError("body.counted", "Amount must be positive.")
		}
		return v, lines, nil
	}
	cl := make([]cashcount.Line, 0, len(in.Lines))
	for i, l := range in.Lines {
		field := "body.lines[" + strconv.Itoa(i) + "]"
		v, err := moneyx.Parse(l.Value, cur, moneyx.ParseOptions{})
		if err != nil {
			return 0, nil, apperr.FieldError(field+".value", "Enter a positive denomination in "+cur+".")
		}
		d := cashcount.Denomination{ValueMinor: v, Kind: l.Kind}
		if err := d.Validate(); err != nil {
			return 0, nil, apperr.FieldError(field, "Choose note or coin and a valid denomination.")
		}
		cl = append(cl, cashcount.Line{Denomination: d, Quantity: l.Quantity})
	}
	total, err := cashcount.Total(cl)
	if err != nil {
		var le *cashcount.LineError
		if errors.As(err, &le) {
			return 0, nil, apperr.FieldError("body.lines["+strconv.Itoa(le.Index)+"]", le.Error())
		}
		return 0, nil, apperr.FieldError("body.lines", err.Error())
	}
	if in.Counted != "" {
		v, err := finance.ParseSignedAmount("body.counted", in.Counted, cur)
		if err != nil {
			return 0, nil, err
		}
		if v != total {
			return 0, nil, apperr.FieldError("body.counted", "The total does not match the denominations.")
		}
	}
	for _, l := range cashcount.NonZero(cl) {
		lines = append(lines, storedLine{Kind: l.Kind, Value: l.ValueMinor, Quantity: l.Quantity})
	}
	return total, lines, nil
}

// GiftDepositSplitInput is one deposit into an account.
type GiftDepositSplitInput struct {
	AccountID uuid.UUID `json:"account_id" doc:"One of your accounts in the count's currency"`
	Amount    string    `json:"amount"`
}

// GiftDepositInput deposits the counted cash of one currency.
type GiftDepositInput struct {
	Currency string                  `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	Splits   []GiftDepositSplitInput `json:"splits" minItems:"1" maxItems:"10" doc:"One account, or split across accounts; the amounts add up to the counted cash"`
	Date     string                  `json:"date,omitempty" doc:"YYYY-MM-DD; default: the event date"`
}

// Deposit records the counted cash as income (category "Gifts received")
// into your own accounts: one transaction per split. The splits must add up
// to the cash counted; it can be deposited once.
func (s *Service) Deposit(ctx context.Context, key string, id uuid.UUID, in GiftDepositInput) (*GiftEnvelopeSession, bool, error) {
	var out GiftEnvelopeSession
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_envelope.deposit:"+id.String(), in, func() (GiftEnvelopeSession, error) {
			x, r, err := loadEvent(ctx, tx, id, time.Time{}, true)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			if x.Side != SideOurs {
				return GiftEnvelopeSession{}, apperr.Rule("event_not_ours", "Envelope counting is for your own events.", nil)
			}
			cur, err := checkCurrency("body.currency", in.Currency, r)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			var counted int64
			var deposited *time.Time
			err = tx.QueryRow(ctx, `select counted_minor, deposited_at from gift_event_counts where event_id = $1 and currency = $2 for update`,
				id, cur).Scan(&counted, &deposited)
			if database.IsNoRows(err) {
				return GiftEnvelopeSession{}, apperr.Rule("count_first", "Count the cash first, then deposit it.", map[string]string{"currency": cur})
			}
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			if deposited != nil {
				return GiftEnvelopeSession{}, apperr.ConflictCode("count_deposited", "The cash in this currency was already counted and deposited.",
					map[string]string{"currency": cur})
			}
			if counted <= 0 {
				return GiftEnvelopeSession{}, apperr.Rule("nothing_to_deposit", "No cash was counted.", nil)
			}
			date := x.date
			if in.Date != "" {
				if date, err = parseDate("body.date", in.Date); err != nil {
					return GiftEnvelopeSession{}, err
				}
			}
			if len(in.Splits) == 0 || len(in.Splits) > 10 {
				return GiftEnvelopeSession{}, apperr.FieldError("body.splits", "Choose one to ten accounts.")
			}
			amounts := make([]int64, len(in.Splits))
			var sum int64
			for i, sp := range in.Splits {
				if amounts[i], err = finance.ParseAmount("body.splits["+strconv.Itoa(i)+"].amount", sp.Amount, cur); err != nil {
					return GiftEnvelopeSession{}, err
				}
				if sum, err = moneyx.Add(sum, amounts[i]); err != nil {
					return GiftEnvelopeSession{}, apperr.FieldError("body.splits", "The amounts are too large.")
				}
			}
			if sum != counted {
				return GiftEnvelopeSession{}, apperr.Rule("deposit_total_mismatch", "The deposit must add up to the cash you counted.",
					map[string]string{"counted": money(counted, cur).Amount, "splits": money(sum, cur).Amount})
			}
			cat, err := giftCategory(ctx, tx, me, giftcalc.Received)
			if err != nil {
				return GiftEnvelopeSession{}, err
			}
			splits := make([]storedSplit, 0, len(in.Splits))
			for i, sp := range in.Splits {
				txID, err := s.Finance.CreateInTx(ctx, tx, me, finance.TransactionInput{Type: "income", AccountID: sp.AccountID,
					Amount: money(amounts[i], cur).Amount, Currency: cur, LocalDate: dateStr(date), CategoryID: &cat,
					Description: "Gifts received: " + x.Title}, "manual", nil)
				if err != nil {
					return GiftEnvelopeSession{}, err
				}
				splits = append(splits, storedSplit{AccountID: sp.AccountID, TransactionID: txID, Amount: amounts[i], By: me})
			}
			sj, _ := json.Marshal(splits)
			if _, err := tx.Exec(ctx, `update gift_event_counts set deposited_at = $3, deposited_by = $4, deposit = $5, version = version + 1
				where event_id = $1 and currency = $2`, id, cur, s.now(), me, sj); err != nil {
				return GiftEnvelopeSession{}, err
			}
			if err := record(ctx, tx, me, r, "gift_event", id, "envelopes_deposited", map[string]any{"currency": cur, "splits": len(splits)}); err != nil {
				return GiftEnvelopeSession{}, err
			}
			d, err := s.session(ctx, tx, me, id)
			if err != nil {
				return GiftEnvelopeSession{}, err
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
