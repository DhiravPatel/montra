package cards

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// CardStatementInput records a statement from the bank's PDF or SMS.
type CardStatementInput struct {
	StatementDate   string `json:"statement_date" doc:"YYYY-MM-DD: a statement date of the card (its statement day, clamped to the month's last day), not in the future"`
	StatementAmount string `json:"statement_amount" doc:"Total amount due on the statement (0 or more)"`
	MinimumDue      string `json:"minimum_due" doc:"Minimum amount due (at most the statement amount)"`
	DueDate         string `json:"due_date" doc:"Payment due date on the statement (after the statement date, within 90 days)"`
	RewardPoints    *int64 `json:"reward_points,omitempty" minimum:"0" maximum:"1000000000" doc:"Optional reward points shown on the statement"`
}

// CardStatementEdit changes a recorded statement (a new revision; the
// earlier ones are kept). Send only what changes.
type CardStatementEdit struct {
	Version           int32   `json:"version" minimum:"1" doc:"The statement's current version (409 VERSION_CONFLICT when stale)"`
	StatementAmount   *string `json:"statement_amount,omitempty"`
	MinimumDue        *string `json:"minimum_due,omitempty"`
	DueDate           *string `json:"due_date,omitempty"`
	RewardPoints      *int64  `json:"reward_points,omitempty" minimum:"0" maximum:"1000000000"`
	ClearRewardPoints bool    `json:"clear_reward_points,omitempty"`
}

// StatementVersion carries a statement's version for an action.
type StatementVersion struct {
	Version int32 `json:"version" minimum:"1" doc:"The statement's current version (409 VERSION_CONFLICT when stale)"`
}

// CardStatementRevision is one version of a recorded statement.
type CardStatementRevision struct {
	Revision        int32          `json:"revision"`
	Change          string         `json:"change" enum:"recorded,edited,voided"`
	StatementAmount apitypes.Money `json:"statement_amount"`
	MinimumDue      apitypes.Money `json:"minimum_due"`
	DueDate         string         `json:"due_date"`
	RewardPoints    *int64         `json:"reward_points,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

// CardStatementHistory is a statement's history, newest first.
type CardStatementHistory struct {
	StatementID   uuid.UUID               `json:"statement_id"`
	StatementDate string                  `json:"statement_date"`
	Voided        bool                    `json:"voided"`
	Revisions     []CardStatementRevision `json:"revisions"`
}

type stmtValues struct {
	amount, minDue int64
	due            time.Time
	points         *int64
}

func validateStatement(v stmtValues, statementDate time.Time) error {
	if v.minDue > v.amount {
		return apperr.Rule("card_minimum_above_amount", "The minimum due cannot be more than the statement amount.", nil)
	}
	if !v.due.After(statementDate) || v.due.After(statementDate.AddDate(0, 0, 90)) {
		return apperr.Rule("card_due_date_invalid", "The due date must be after the statement date and within 90 days of it.", nil)
	}
	return nil
}

func insertRevision(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, rev int32, change string, v stmtValues) error {
	_, err := tx.Exec(ctx, `insert into card_statement_revisions (statement_id, user_id, revision, change, statement_amount_minor,
		minimum_due_minor, due_date, reward_points) values ($1,$2,$3,$4,$5,$6,$7,$8)`, id, uid, rev, change, v.amount, v.minDue, v.due, v.points)
	return err
}

// RecordStatement records a statement for one cycle (idempotent with
// Idempotency-Key). One live statement per statement date.
func (s *Service) RecordStatement(ctx context.Context, id uuid.UUID, key string, in CardStatementInput) (*CardDetail, bool, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CardDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cards.statement.record", map[string]any{"card": id, "in": in}, func() (CardDetail, error) {
			c, err := loadCard(ctx, tx, uid, id, true)
			if err != nil {
				return CardDetail{}, err
			}
			if c.archivedAt != nil {
				return CardDetail{}, apperr.Rule("card_archived", "This card is archived. Restore it first.", nil)
			}
			sd, _, ok := c.days()
			if !ok {
				return CardDetail{}, apperr.Rule("card_cycle_days_missing", "Enter the card's statement day and payment due day.", nil)
			}
			date, err := parseDate("body.statement_date", in.StatementDate)
			if err != nil {
				return CardDetail{}, err
			}
			if !cardcycle.IsStatementDate(date, sd) {
				near := cardcycle.CycleFor(date, sd)
				return CardDetail{}, apperr.Rule("card_not_statement_date", "This is not one of the card's statement dates. Check the statement day in card settings.",
					map[string]string{"nearest": dateStr(cardcycle.Previous(near, sd).End) + "," + dateStr(near.End)})
			}
			today, err := s.today(ctx, tx, uid)
			if err != nil {
				return CardDetail{}, err
			}
			if date.After(today) {
				return CardDetail{}, apperr.Rule("card_statement_in_future", "This statement has not been generated yet.", nil)
			}
			var v stmtValues
			if v.amount, err = parseNonNeg("body.statement_amount", in.StatementAmount, c.currency); err != nil {
				return CardDetail{}, err
			}
			if v.minDue, err = parseNonNeg("body.minimum_due", in.MinimumDue, c.currency); err != nil {
				return CardDetail{}, err
			}
			if v.due, err = parseDate("body.due_date", in.DueDate); err != nil {
				return CardDetail{}, err
			}
			v.points = in.RewardPoints
			if err := validateStatement(v, date); err != nil {
				return CardDetail{}, err
			}
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from card_statements where account_id = $1 and statement_date = $2 and voided_at is null)`,
				id, date).Scan(&exists); err != nil {
				return CardDetail{}, err
			}
			if exists {
				return CardDetail{}, apperr.ConflictCode("card_statement_exists", "A statement is already recorded for this date. Edit it instead.", nil)
			}
			cy := cardcycle.CycleFor(date, sd)
			sid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into card_statements (id, account_id, user_id, cycle_start, statement_date, statement_amount_minor,
				minimum_due_minor, due_date, reward_points) values ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				sid, id, uid, cy.Start, date, v.amount, v.minDue, v.due, v.points); err != nil {
				return CardDetail{}, err
			}
			if err := insertRevision(ctx, tx, uid, sid, 1, "recorded", v); err != nil {
				return CardDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, "card_statement", sid, "created", map[string]any{"account_id": id, "statement_date": dateStr(date)}); err != nil {
				return CardDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, id)
			if err != nil {
				return CardDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func lockStatement(ctx context.Context, tx pgx.Tx, uid, cardID, sid uuid.UUID) (*stmtRow, *time.Time, error) {
	var st stmtRow
	var voided *time.Time
	err := tx.QueryRow(ctx, `select id, cycle_start, statement_date, statement_amount_minor, minimum_due_minor, due_date, reward_points,
		revision, version, voided_at from card_statements where id = $1 and account_id = $2 and user_id = $3 for update`, sid, cardID, uid).
		Scan(&st.id, &st.cycleStart, &st.date, &st.amount, &st.minDue, &st.dueDate, &st.points, &st.revision, &st.version, &voided)
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("statement")
	}
	st.cycleStart, st.date, st.dueDate = cardcycle.Day(st.cycleStart), cardcycle.Day(st.date), cardcycle.Day(st.dueDate)
	return &st, voided, err
}

// statementChange locks the card and the statement and checks its version.
func (s *Service) statementChange(ctx context.Context, cardID, sid uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, c *cardRow, st *stmtRow) error) (*CardDetail, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	var d *CardDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadCard(ctx, tx, uid, cardID, true)
		if err != nil {
			return err
		}
		st, voided, err := lockStatement(ctx, tx, uid, cardID, sid)
		if err != nil {
			return err
		}
		if st.version != version {
			return apperr.VersionConflict()
		}
		if voided != nil {
			return apperr.Rule("card_statement_voided", "This statement was voided. Record the statement again instead.", nil)
		}
		if err := fn(tx, uid, c, st); err != nil {
			return err
		}
		d, err = s.detail(ctx, tx, uid, cardID)
		return err
	})
	return d, database.MapError(err)
}

// EditStatement saves a new revision of a statement.
func (s *Service) EditStatement(ctx context.Context, cardID, sid uuid.UUID, in CardStatementEdit) (*CardDetail, error) {
	return s.statementChange(ctx, cardID, sid, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *cardRow, st *stmtRow) error {
		v := stmtValues{amount: st.amount, minDue: st.minDue, due: st.dueDate, points: st.points}
		var err error
		if in.StatementAmount != nil {
			if v.amount, err = parseNonNeg("body.statement_amount", *in.StatementAmount, c.currency); err != nil {
				return err
			}
		}
		if in.MinimumDue != nil {
			if v.minDue, err = parseNonNeg("body.minimum_due", *in.MinimumDue, c.currency); err != nil {
				return err
			}
		}
		if in.DueDate != nil {
			if v.due, err = parseDate("body.due_date", *in.DueDate); err != nil {
				return err
			}
		}
		if in.ClearRewardPoints {
			v.points = nil
		} else if in.RewardPoints != nil {
			v.points = in.RewardPoints
		}
		if err := validateStatement(v, st.date); err != nil {
			return err
		}
		rev := st.revision + 1
		if _, err := tx.Exec(ctx, `update card_statements set statement_amount_minor = $2, minimum_due_minor = $3, due_date = $4, reward_points = $5,
			revision = $6, version = version + 1 where id = $1`, sid, v.amount, v.minDue, v.due, v.points, rev); err != nil {
			return err
		}
		if err := insertRevision(ctx, tx, uid, sid, rev, "edited", v); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "card_statement", sid, "updated", map[string]any{"revision": rev})
	})
}

// VoidStatement voids a statement (kept as history); the cycle shows the
// estimate again until another statement is recorded.
func (s *Service) VoidStatement(ctx context.Context, cardID, sid uuid.UUID, version int32) (*CardDetail, error) {
	return s.statementChange(ctx, cardID, sid, version, func(tx pgx.Tx, uid uuid.UUID, _ *cardRow, st *stmtRow) error {
		rev := st.revision + 1
		if _, err := tx.Exec(ctx, `update card_statements set voided_at = now(), revision = $2, version = version + 1 where id = $1`, sid, rev); err != nil {
			return err
		}
		if err := insertRevision(ctx, tx, uid, sid, rev, "voided", stmtValues{amount: st.amount, minDue: st.minDue, due: st.dueDate, points: st.points}); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "card_statement", sid, "voided", nil)
	})
}

// StatementHistory lists a statement's revisions, newest first.
func (s *Service) StatementHistory(ctx context.Context, cardID, sid uuid.UUID) (*CardStatementHistory, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	out := &CardStatementHistory{StatementID: sid, Revisions: []CardStatementRevision{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadCard(ctx, tx, uid, cardID, false)
		if err != nil {
			return err
		}
		var date time.Time
		if err := tx.QueryRow(ctx, `select statement_date, voided_at is not null from card_statements where id = $1 and account_id = $2`, sid, cardID).
			Scan(&date, &out.Voided); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("statement")
			}
			return err
		}
		out.StatementDate = dateStr(date)
		rows, err := tx.Query(ctx, `select revision, change, statement_amount_minor, minimum_due_minor, due_date, reward_points, created_at
			from card_statement_revisions where statement_id = $1 order by revision desc`, sid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r CardStatementRevision
			var amt, min int64
			var due time.Time
			if err := rows.Scan(&r.Revision, &r.Change, &amt, &min, &due, &r.RewardPoints, &r.CreatedAt); err != nil {
				return err
			}
			r.StatementAmount, r.MinimumDue, r.DueDate = m(amt, c.currency), m(min, c.currency), dateStr(due)
			out.Revisions = append(out.Revisions, r)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

// ---------------------------------------------------------------- comparison

// boundaryDays: transactions this close to either end of a cycle are
// listed beside it, because a bank bills by its own posting date.
const boundaryDays = 5

// CardBoundaryTxn is a transaction just outside the cycle.
type CardBoundaryTxn struct {
	CardTxn
	ExplainsDifference bool `json:"explains_difference" doc:"Its counted amount alone equals the difference"`
}

// CardCycleComparison is a cycle's statement next to Montra's total, with
// the transactions on each side.
type CardCycleComparison struct {
	Cycle CardStatementView `json:"cycle"`
	// The Montra side.
	InCycle  []CardTxn `json:"in_cycle" doc:"Montra's side: every transaction counted in the cycle total (its total equals montra.total exactly)"`
	Payments []CardTxn `json:"payments" doc:"Payments and corrections dated in the cycle: never counted as spend"`
	// The bank's side of each boundary.
	BeforeStart         []CardBoundaryTxn `json:"before_start" doc:"Counted transactions in the 5 days before the cycle start: your bank may have billed them in this statement (missing from Montra's total)"`
	AfterEnd            []CardBoundaryTxn `json:"after_end" doc:"Counted transactions in the 5 days after the statement date: your bank may have billed them in this statement (missing from Montra's total)"`
	CarriedFromPrevious *apitypes.Money   `json:"carried_from_previous,omitempty" doc:"What was left unpaid of the previous recorded statement by this statement date; banks include it in the statement amount"`
	Explanation         []string          `json:"explanation" enum:"matches,difference_shown,carried_balance_possible,boundary_transaction_matches,not_recorded" doc:"Fixed reasons, in order"`
}

// Compare returns a cycle's comparison. statementDate must be one of the
// card's statement dates (or a recorded statement's date).
func (s *Service) Compare(ctx context.Context, cardID uuid.UUID, statementDate string) (*CardCycleComparison, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	var out *CardCycleComparison
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadCard(ctx, tx, uid, cardID, false)
		if err != nil {
			return err
		}
		sd, dd, ok := c.days()
		if !ok {
			return apperr.Rule("card_cycle_days_missing", "Enter the card's statement day and payment due day.", nil)
		}
		date, err := parseDate("path.statement_date", statementDate)
		if err != nil {
			return err
		}
		today, err := s.today(ctx, tx, uid)
		if err != nil {
			return err
		}
		sts, err := loadStatements(ctx, tx, cardID, date.AddDate(0, -2, 0))
		if err != nil {
			return err
		}
		var st *stmtRow
		if x, ok := sts[dateStr(date)]; ok {
			st = &x
		} else if !cardcycle.IsStatementDate(date, sd) {
			near := cardcycle.CycleFor(date, sd)
			return apperr.Rule("card_not_statement_date", "This is not one of the card's statement dates. Check the statement day in card settings.",
				map[string]string{"nearest": dateStr(cardcycle.Previous(near, sd).End) + "," + dateStr(near.End)})
		}
		cy := cardcycle.CycleFor(date, sd)
		if st != nil {
			cy = cardcycle.Cycle{Start: st.cycleStart, End: st.date}
		}
		prevCy := cardcycle.Previous(cy, sd)
		from := prevCy.Start
		if from.After(cy.Start.AddDate(0, 0, -boundaryDays)) {
			from = cy.Start.AddDate(0, 0, -boundaryDays)
		}
		txns, err := loadTxns(ctx, tx, cardID, c.currency, from, cardcycle.Next(cy, sd).End.AddDate(0, 0, 31))
		if err != nil {
			return err
		}
		v := view(c, cy, st, txns, today, dd, sd)
		out = &CardCycleComparison{Cycle: v, InCycle: []CardTxn{}, Payments: []CardTxn{}, BeforeStart: []CardBoundaryTxn{}, AfterEnd: []CardBoundaryTxn{},
			Explanation: []string{}}
		for _, t := range within(txns, cy.Start, cy.End) {
			if t.kind == cardcycle.KindSpend || t.kind == cardcycle.KindCredit {
				out.InCycle = append(out.InCycle, t.CardTxn)
			} else {
				out.Payments = append(out.Payments, t.CardTxn)
			}
		}
		var diff int64
		if v.Difference != nil {
			diff = v.Difference.AmountMinor
		}
		matched := false
		side := func(list []txnRow) []CardBoundaryTxn {
			out := []CardBoundaryTxn{}
			for _, t := range list {
				if t.kind != cardcycle.KindSpend && t.kind != cardcycle.KindCredit {
					continue
				}
				x := CardBoundaryTxn{CardTxn: t.CardTxn}
				if diff != 0 && t.Counted.AmountMinor == diff {
					x.ExplainsDifference, matched = true, true
				}
				out = append(out, x)
			}
			return out
		}
		out.BeforeStart = side(within(txns, cy.Start.AddDate(0, 0, -boundaryDays), cy.Start.AddDate(0, 0, -1)))
		out.AfterEnd = side(within(txns, cy.End.AddDate(0, 0, 1), cy.End.AddDate(0, 0, boundaryDays)))
		if prev, ok := sts[dateStr(prevCy.End)]; ok && st != nil {
			carried := prev.amount - payments(txns, prev.date, cy.End)
			if carried > 0 {
				out.CarriedFromPrevious = ptr(m(carried, c.currency))
			}
		}
		switch {
		case st == nil:
			out.Explanation = append(out.Explanation, "not_recorded")
		case diff == 0:
			out.Explanation = append(out.Explanation, "matches")
		default:
			out.Explanation = append(out.Explanation, "difference_shown")
			if out.CarriedFromPrevious != nil {
				out.Explanation = append(out.Explanation, "carried_balance_possible")
			}
			if matched {
				out.Explanation = append(out.Explanation, "boundary_transaction_matches")
			}
		}
		return nil
	})
	return out, database.MapError(err)
}
