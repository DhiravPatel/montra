package loans

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/platform/apperr"
)

// LoanLenderRowInput is one row of the lender's table. Send two of
// installment, interest and principal (the third is derived) or all three
// (installment = interest + principal).
type LoanLenderRowInput struct {
	Number      int    `json:"number" minimum:"1" maximum:"600"`
	DueOn       string `json:"due_on"`
	Installment string `json:"installment,omitempty"`
	Interest    string `json:"interest,omitempty"`
	Principal   string `json:"principal,omitempty"`
}

// LoanLenderSchedule replaces the lender's table and switches the loan to it.
type LoanLenderSchedule struct {
	Version int32                `json:"version" minimum:"1"`
	Rows    []LoanLenderRowInput `json:"rows" minItems:"1" maxItems:"600"`
}

// ReplaceLenderSchedule stores the lender's table as a new revision (the
// previous ones are kept) and uses it as the schedule ("as per lender
// schedule"). Every row must add up; the table opens with the principal
// its rows repay, and a difference from the loan's principal is shown.
// Montra keeps showing its own formula next to it.
func (s *Service) ReplaceLenderSchedule(ctx context.Context, id uuid.UUID, in LoanLenderSchedule) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, in.Version)
		if err != nil {
			return err
		}
		if l.Status == StatusClosed {
			return errClosed()
		}
		rows := make([]loancalc.LenderRow, 0, len(in.Rows))
		for i, r := range in.Rows {
			field := "body.rows[" + itoa(i) + "]"
			lr, err := lenderRowOf(field, r, l.Currency)
			if err != nil {
				return err
			}
			rows = append(rows, lr)
		}
		// Validate before storing (the same rules the schedule uses). Other
		// events stay as history: the lender's table already reflects them.
		if _, err := loancalc.BuildLender(rows, nil); err != nil {
			return ruleError(err)
		}
		rev := l.LenderRevision + 1
		n := len(rows)
		num := make([]int16, n)
		due := make([]time.Time, n)
		inst, intr, prin := make([]int64, n), make([]int64, n), make([]int64, n)
		for i, r := range rows {
			num[i], due[i], inst[i], intr[i], prin[i] = int16(r.N), r.Due, r.Installment, r.Interest, r.Principal
		}
		if _, err := tx.Exec(ctx, `insert into loan_lender_rows (loan_id, user_id, revision, number, due_on, installment_minor, interest_minor, principal_minor)
			select $1, $2, $3, x.* from unnest($4::smallint[], $5::date[], $6::bigint[], $7::bigint[], $8::bigint[]) as x`,
			l.ID, uid, rev, num, due, inst, intr, prin); err != nil {
			return err
		}
		wasLender := l.Method == MethodLender
		if _, err := tx.Exec(ctx, `update loans set method = 'lender_schedule', lender_revision = $2 where id = $1`, l.ID, rev); err != nil {
			return err
		}
		l.Method, l.LenderRevision = MethodLender, rev
		if _, err := rematerialize(ctx, tx, l); err != nil {
			return err
		}
		if !wasLender {
			if err := history(ctx, tx, uid, l.ID, "method_changed", nil, map[string]any{"method": MethodLender}); err != nil {
				return err
			}
		}
		if err := history(ctx, tx, uid, l.ID, "lender_schedule_replaced", nil, map[string]any{"revision": rev, "rows": n}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, l.ID, "lender_schedule_replaced", map[string]any{"revision": rev}); err != nil {
			return err
		}
		return s.settle(ctx, tx, uid, l.ID)
	})
}

// UseFormula switches a loan back to Montra's formula (the lender's tables are kept).
func (s *Service) UseFormula(ctx context.Context, id uuid.UUID, version int32) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if l.Method == MethodFormula {
			return nil
		}
		if _, err := tx.Exec(ctx, `update loans set method = 'formula' where id = $1`, l.ID); err != nil {
			return err
		}
		l.Method = MethodFormula
		if _, err := rematerialize(ctx, tx, l); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "method_changed", nil, map[string]any{"method": MethodFormula}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, l.ID, "method_changed", map[string]any{"method": MethodFormula}); err != nil {
			return err
		}
		return s.settle(ctx, tx, uid, l.ID)
	})
}

func lenderRowOf(field string, r LoanLenderRowInput, cur string) (loancalc.LenderRow, error) {
	due, err := parseDate(field+".due_on", r.DueOn)
	if err != nil {
		return loancalc.LenderRow{}, err
	}
	get := func(name, s string) (*int64, error) { return parseOptAmount(field+"."+name, s, cur) }
	inst, err := get("installment", r.Installment)
	if err != nil {
		return loancalc.LenderRow{}, err
	}
	intr, err := get("interest", r.Interest)
	if err != nil {
		return loancalc.LenderRow{}, err
	}
	prin, err := get("principal", r.Principal)
	if err != nil {
		return loancalc.LenderRow{}, err
	}
	switch {
	case inst != nil && intr != nil && prin != nil:
	case inst != nil && intr != nil:
		prin = ptr(*inst - *intr)
	case inst != nil && prin != nil:
		intr = ptr(*inst - *prin)
	case intr != nil && prin != nil:
		inst = ptr(*intr + *prin)
	default:
		return loancalc.LenderRow{}, apperr.FieldError(field, "Enter two of installment, interest and principal.")
	}
	if *intr < 0 || *prin < 0 || *inst != *intr+*prin {
		return loancalc.LenderRow{}, apperr.FieldError(field, "The installment is the interest plus the principal.")
	}
	return loancalc.LenderRow{N: r.Number, Due: due, Installment: *inst, Interest: *intr, Principal: *prin}, nil
}

// LoanLenderCSVInput is a lender table pasted as CSV.
type LoanLenderCSVInput struct {
	Currency string `json:"currency" doc:"The loan's currency (amounts are read in it)"`
	CSV      string `json:"csv" maxLength:"200000" doc:"Comma, semicolon or tab separated; a header row is optional (see the operation description)"`
}

// LoanLenderParsedRow is a row read from the pasted table.
type LoanLenderParsedRow struct {
	Number      int            `json:"number"`
	DueOn       string         `json:"due_on"`
	Installment apitypes.Money `json:"installment"`
	Interest    apitypes.Money `json:"interest"`
	Principal   apitypes.Money `json:"principal"`
}

// LoanLenderCSVProblem is a line that could not be read.
type LoanLenderCSVProblem struct {
	Line    int    `json:"line"`
	Problem string `json:"problem" enum:"columns,number,date,amount,sum"`
}

// LoanLenderCSVResult is what a pasted table holds, for review before saving.
type LoanLenderCSVResult struct {
	Rows     []LoanLenderParsedRow  `json:"rows"`
	Problems []LoanLenderCSVProblem `json:"problems"`
}

// ParseLenderCSV reads a pasted lender table (nothing is saved).
func (s *Service) ParseLenderCSV(ctx context.Context, in LoanLenderCSVInput) (*LoanLenderCSVResult, error) {
	if _, err := userCtx(ctx); err != nil {
		return nil, err
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if !currency.Valid(cur) {
		return nil, apperr.FieldError("body.currency", "Choose a supported currency.")
	}
	rows, problems := loancalc.ParseLenderCSV(in.CSV, cur)
	out := &LoanLenderCSVResult{Rows: []LoanLenderParsedRow{}, Problems: []LoanLenderCSVProblem{}}
	for _, r := range rows {
		out.Rows = append(out.Rows, LoanLenderParsedRow{Number: r.N, DueOn: dateStr(r.Due), Installment: m(r.Installment, cur), Interest: m(r.Interest, cur),
			Principal: m(r.Principal, cur)})
	}
	for _, p := range problems {
		out.Problems = append(out.Problems, LoanLenderCSVProblem{Line: p.Line, Problem: p.Problem})
	}
	return out, nil
}
