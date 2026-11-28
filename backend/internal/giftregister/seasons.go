package giftregister

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// GiftSeasonUsage is a season's use in one currency.
type GiftSeasonUsage struct {
	Currency  string          `json:"currency"`
	Budget    *apitypes.Money `json:"budget,omitempty" doc:"Omitted when the season has no budget in this currency"`
	Given     apitypes.Money  `json:"given" doc:"Gifts given dated in the season (items at their estimated value)"`
	Planned   apitypes.Money  `json:"planned" doc:"Planned amounts of their events in the season with no gift given recorded yet"`
	Used      apitypes.Money  `json:"used" doc:"given + planned"`
	Remaining *apitypes.Money `json:"remaining,omitempty" doc:"budget − used (negative: over budget)"`
	PercentBP *int64          `json:"percent_bp,omitempty" doc:"used / budget in basis points (8000 = 80 %)"`
	Reached   []int16         `json:"reached" doc:"Alert levels reached: 80 and 100"`
}

// GiftSeasonAlert is an 80 % or 100 % alert raised for a season: your own
// budget alert (GET /budget-alerts), snoozed or dismissed with PATCH
// /budget-alerts/{id}.
type GiftSeasonAlert struct {
	ID           uuid.UUID  `json:"id" doc:"The budget alert (PATCH /budget-alerts/{id} snoozes or dismisses it)"`
	Currency     string     `json:"currency"`
	Threshold    int16      `json:"threshold" enum:"80,100"`
	ReachedAt    time.Time  `json:"reached_at"`
	Status       string     `json:"status" enum:"active,dismissed,snoozed" doc:"A snooze that has ended is active again"`
	SnoozedUntil *time.Time `json:"snoozed_until,omitempty"`
}

// GiftSeason is a gifting season with its budget per currency.
type GiftSeason struct {
	ID         uuid.UUID         `json:"id"`
	RegisterID uuid.UUID         `json:"register_id"`
	Name       string            `json:"name"`
	StartsOn   string            `json:"starts_on"`
	EndsOn     string            `json:"ends_on"`
	Current    bool              `json:"current" doc:"Today (your local date) is within the season"`
	Budgets    []apitypes.Money  `json:"budgets"`
	Usage      []GiftSeasonUsage `json:"usage" doc:"Per currency; currencies with a budget first"`
	Alerts     []GiftSeasonAlert `json:"alerts" doc:"Your alerts for the levels the season reaches now, oldest first"`
	AddedBy    GiftAddedBy       `json:"added_by"`
	Version    int32             `json:"version"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type seasonRow struct {
	GiftSeason
	start, end time.Time
	addedBy    *uuid.UUID
}

const seasonCols = `s.id, s.register_id, s.name, s.starts_on, s.ends_on, s.added_by_user_id, s.version, s.created_at, s.updated_at`

func scanSeason(row pgx.Row) (*seasonRow, error) {
	var x seasonRow
	if err := row.Scan(&x.ID, &x.RegisterID, &x.Name, &x.start, &x.end, &x.addedBy, &x.Version, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return nil, err
	}
	x.StartsOn, x.EndsOn = dateStr(x.start), dateStr(x.end)
	return &x, nil
}

// usage computes a season's use per currency.
func usage(ctx context.Context, tx pgx.Tx, registerID, seasonID uuid.UUID, start, end time.Time) ([]giftcalc.Usage, map[string]int64, error) {
	sum := func(q string, args ...any) (map[string]int64, error) {
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var c string
			var m int64
			if err := rows.Scan(&c, &m); err != nil {
				return nil, err
			}
			out[c] = m
		}
		return out, rows.Err()
	}
	budgets, err := sum(`select currency, amount_minor from gift_season_budgets where season_id = $1`, seasonID)
	if err != nil {
		return nil, nil, err
	}
	given, err := sum(`select currency, sum(amount_minor)::bigint from gifts where register_id = $1 and direction = 'given'
		and voided_at is null and gift_date between $2 and $3 group by currency`, registerID, start, end)
	if err != nil {
		return nil, nil, err
	}
	planned, err := sum(`select e.planned_currency, sum(e.planned_amount_minor)::bigint from gift_events e where e.register_id = $1
		and e.side = 'theirs' and e.planned_amount_minor is not null and e.event_date between $2 and $3
		and not exists (select 1 from gifts g where g.event_id = e.id and g.direction = 'given' and g.voided_at is null) group by e.planned_currency`, registerID, start, end)
	if err != nil {
		return nil, nil, err
	}
	u, err := giftcalc.SeasonUsage(budgets, given, planned)
	return u, budgets, err
}

func (s *Service) seasonDTO(ctx context.Context, tx pgx.Tx, p *people, x *seasonRow, today time.Time) (GiftSeason, error) {
	out := x.GiftSeason
	out.AddedBy = p.addedBy(x.addedBy)
	out.Current = !today.Before(x.start) && !today.After(x.end)
	out.Budgets, out.Usage, out.Alerts = []apitypes.Money{}, []GiftSeasonUsage{}, []GiftSeasonAlert{}
	us, budgets, err := usage(ctx, tx, x.RegisterID, x.ID, x.start, x.end)
	if err != nil {
		return out, err
	}
	for _, u := range us {
		if u.BudgetMinor > 0 {
			out.Budgets = append(out.Budgets, money(budgets[u.Currency], u.Currency))
		}
		d := GiftSeasonUsage{Currency: u.Currency, Given: money(u.GivenMinor, u.Currency), Planned: money(u.PlannedMinor, u.Currency),
			Used: money(u.UsedMinor, u.Currency), Reached: []int16{}}
		if u.BudgetMinor > 0 {
			b, rem, pct := money(u.BudgetMinor, u.Currency), money(u.RemainingMinor, u.Currency), u.PercentBP
			d.Budget, d.Remaining, d.PercentBP = &b, &rem, &pct
			d.Reached = append(d.Reached, u.Reached...)
		}
		out.Usage = append(out.Usage, d)
	}
	// Your own alerts, for the levels reached now (another person's stale
	// rows wait for the worker; yours are cleared by the write itself).
	reached := map[string]bool{}
	for _, u := range us {
		for _, t := range u.Reached {
			reached[u.Currency+":"+strconv.Itoa(int(t))] = true
		}
	}
	rows, err := tx.Query(ctx, `select id, currency, threshold, triggered_at,
		case when status = 'snoozed' and snoozed_until <= $3 then 'active' else status end, snoozed_until
		from budget_alerts where gift_season_id = $1 and user_id = $2 order by triggered_at, threshold`, x.ID, p.me, s.now())
	if err != nil {
		return out, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GiftSeasonAlert, error) {
		var a GiftSeasonAlert
		err := row.Scan(&a.ID, &a.Currency, &a.Threshold, &a.ReachedAt, &a.Status, &a.SnoozedUntil)
		return a, err
	})
	for _, a := range all {
		if reached[a.Currency+":"+strconv.Itoa(int(a.Threshold))] {
			out.Alerts = append(out.Alerts, a)
		}
	}
	return out, err
}

func (s *Service) seasonDetail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*GiftSeason, error) {
	x, r, err := loadSeason(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	t, _, err := today(ctx, tx, me, s.now())
	if err != nil {
		return nil, err
	}
	d, err := s.seasonDTO(ctx, tx, p, x, t)
	return &d, err
}

func loadSeason(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*seasonRow, *register, error) {
	q := `select ` + seasonCols + ` from gift_seasons s where s.id = $1`
	if lock {
		q += ` for update`
	}
	x, err := scanSeason(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("season")
	}
	if err != nil {
		return nil, nil, err
	}
	r, err := loadRegister(ctx, tx, x.RegisterID, false)
	return x, r, err
}

// ListSeasons lists a register's seasons, the latest first.
func (s *Service) ListSeasons(ctx context.Context, registerID *uuid.UUID) ([]GiftSeason, error) {
	out := []GiftSeason{}
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, registerID)
		if err != nil {
			return err
		}
		p := newPeople(me, r)
		if err := p.load(ctx, tx); err != nil {
			return err
		}
		t, _, err := today(ctx, tx, me, s.now())
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+seasonCols+` from gift_seasons s where s.register_id = $1 order by s.starts_on desc, s.id limit 50`, r.ID)
		if err != nil {
			return err
		}
		var list []*seasonRow
		for rows.Next() {
			x, err := scanSeason(rows)
			if err != nil {
				rows.Close()
				return err
			}
			list = append(list, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, x := range list {
			d, err := s.seasonDTO(ctx, tx, p, x, t)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return nil
	})
	return out, err
}

// GetSeason returns one season with its usage.
func (s *Service) GetSeason(ctx context.Context, id uuid.UUID) (*GiftSeason, error) {
	var out *GiftSeason
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.seasonDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// GiftSeasonBudgetInput is one budget amount.
type GiftSeasonBudgetInput struct {
	Currency string `json:"currency" pattern:"^[A-Z]{3}$"`
	Amount   string `json:"amount"`
}

// GiftSeasonInput creates a season.
type GiftSeasonInput struct {
	RegisterID *uuid.UUID              `json:"register_id,omitempty" doc:"Default: your own register"`
	Name       string                  `json:"name" minLength:"1" maxLength:"80"`
	StartsOn   string                  `json:"starts_on"`
	EndsOn     string                  `json:"ends_on" doc:"At most two years after starts_on"`
	Budgets    []GiftSeasonBudgetInput `json:"budgets" maxItems:"10" doc:"One amount per currency (never added across currencies)"`
}

func seasonRange(start, end string) (time.Time, time.Time, error) {
	a, err := parseDate("body.starts_on", start)
	if err != nil {
		return a, a, err
	}
	b, err := parseDate("body.ends_on", end)
	if err != nil {
		return a, b, err
	}
	if b.Before(a) || b.After(a.AddDate(0, 0, 731)) {
		return a, b, apperr.FieldError("body.ends_on", "End the season on or after its start, within two years.")
	}
	return a, b, nil
}

func writeBudgets(ctx context.Context, tx pgx.Tx, r *register, seasonID uuid.UUID, in []GiftSeasonBudgetInput) error {
	if len(in) > 10 {
		return apperr.FieldError("body.budgets", "Up to 10 currencies.")
	}
	if _, err := tx.Exec(ctx, `delete from gift_season_budgets where season_id = $1`, seasonID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, b := range in {
		field := "body.budgets[" + strconv.Itoa(i) + "]"
		c, err := checkCurrency(field+".currency", b.Currency, r)
		if err != nil {
			return err
		}
		if seen[c] {
			return apperr.FieldError(field+".currency", "One budget per currency.")
		}
		seen[c] = true
		v, err := finance.ParseAmount(field+".amount", b.Amount, c)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into gift_season_budgets (season_id, register_id, currency, amount_minor) values ($1,$2,$3,$4)`,
			seasonID, r.ID, c, v); err != nil {
			return err
		}
	}
	return nil
}

// CreateSeason adds a season (idempotent per key).
func (s *Service) CreateSeason(ctx context.Context, key string, in GiftSeasonInput) (*GiftSeason, bool, error) {
	var out GiftSeason
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, in.RegisterID)
		if err != nil {
			return err
		}
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_season.create", in, func() (GiftSeason, error) {
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from gift_seasons where register_id = $1`, r.ID).Scan(&n); err != nil {
				return GiftSeason{}, err
			}
			if n >= maxSeasons {
				return GiftSeason{}, apperr.Rule("record_limit_reached", "You can keep up to 50 of these. End, archive or delete ones you no longer need.",
					map[string]string{"resource": "gift_seasons", "limit": strconv.Itoa(maxSeasons)})
			}
			name := cleanText(in.Name, 80)
			if name == nil {
				return GiftSeason{}, apperr.FieldError("body.name", "Name the season.")
			}
			a, b, err := seasonRange(in.StartsOn, in.EndsOn)
			if err != nil {
				return GiftSeason{}, err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into gift_seasons (id, register_id, name, starts_on, ends_on, added_by_user_id) values ($1,$2,$3,$4,$5,$6)`,
				id, r.ID, *name, a, b, me); err != nil {
				return GiftSeason{}, err
			}
			if err := writeBudgets(ctx, tx, r, id, in.Budgets); err != nil {
				return GiftSeason{}, err
			}
			if err := record(ctx, tx, me, r, "gift_season", id, "created", nil); err != nil {
				return GiftSeason{}, err
			}
			if err := changed(ctx, tx, r); err != nil {
				return GiftSeason{}, err
			}
			d, err := s.seasonDetail(ctx, tx, me, id)
			if err != nil {
				return GiftSeason{}, err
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

// GiftSeasonPatch edits a season (only the fields sent change).
type GiftSeasonPatch struct {
	Version  int32                    `json:"version"`
	Name     *string                  `json:"name,omitempty" minLength:"1" maxLength:"80"`
	StartsOn *string                  `json:"starts_on,omitempty"`
	EndsOn   *string                  `json:"ends_on,omitempty"`
	Budgets  *[]GiftSeasonBudgetInput `json:"budgets,omitempty" maxItems:"10" doc:"Replaces the budgets"`
}

// UpdateSeason edits a season. Changing its range or budgets clears the
// alerts it no longer reaches, so they can be raised again.
func (s *Service) UpdateSeason(ctx context.Context, id uuid.UUID, p GiftSeasonPatch) (*GiftSeason, error) {
	var out *GiftSeason
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadSeason(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if p.Version != x.Version {
			return apperr.VersionConflict()
		}
		name := &x.Name
		if p.Name != nil {
			if name = cleanText(*p.Name, 80); name == nil {
				return apperr.FieldError("body.name", "Name the season.")
			}
		}
		start, end := x.StartsOn, x.EndsOn
		if p.StartsOn != nil {
			start = *p.StartsOn
		}
		if p.EndsOn != nil {
			end = *p.EndsOn
		}
		a, b, err := seasonRange(start, end)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update gift_seasons set name = $2, starts_on = $3, ends_on = $4, version = version + 1 where id = $1`,
			id, *name, a, b); err != nil {
			return err
		}
		if p.Budgets != nil {
			if err := writeBudgets(ctx, tx, r, id, *p.Budgets); err != nil {
				return err
			}
		}
		// Alerts the season no longer reaches are cleared (yours now,
		// everyone's at the worker's evaluation).
		us, _, err := usage(ctx, tx, r.ID, id, a, b)
		if err != nil {
			return err
		}
		if err := clearStaleAlerts(ctx, tx, id, us); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_season", id, "updated", nil); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.seasonDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// DeleteSeason deletes a season (its budgets and alerts go with it; gifts
// and events stay).
func (s *Service) DeleteSeason(ctx context.Context, id uuid.UUID, version int32) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadSeason(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if version != x.Version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from gift_seasons where id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, me, r, "gift_season", id, "deleted", nil)
	})
}
