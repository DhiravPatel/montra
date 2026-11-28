package lendborrow

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
)

// changeSet is a requested change of an IOU's terms (strings as entered).
type changeSet struct {
	Amount           *string
	GivenOn          *string
	PromiseDate      *string
	ClearPromiseDate bool
	RateBP           *int64
	ClearInterest    bool
	SharedTerms      *string // "" clears
}

// resolved is a parsed, validated change.
type resolved struct {
	Principal    *int64
	GivenOn      *time.Time
	PromiseDate  *time.Time
	ClearPromise bool
	RateBP       *int64
	ClearRate    bool
	SharedTerms  *string
	ClearTerms   bool
}

func (r resolved) empty() bool {
	return r.Principal == nil && r.GivenOn == nil && r.PromiseDate == nil && !r.ClearPromise && r.RateBP == nil && !r.ClearRate &&
		r.SharedTerms == nil && !r.ClearTerms
}

func (s *Service) resolve(x *row, c changeSet, prefix string) (resolved, error) {
	var r resolved
	if c.Amount != nil {
		v, err := finance.ParseAmount(prefix+"amount", *c.Amount, x.Currency)
		if err != nil {
			return r, err
		}
		r.Principal = &v
	}
	if c.GivenOn != nil {
		d, err := parseDate(prefix+"given_on", *c.GivenOn)
		if err != nil {
			return r, err
		}
		if d.After(s.today(x.Timezone)) {
			return r, apperr.FieldError(prefix+"given_on", "The date the money was given cannot be in the future.")
		}
		r.GivenOn = &d
	}
	if c.ClearPromiseDate {
		r.ClearPromise = true
	} else if c.PromiseDate != nil {
		d, err := parseDate(prefix+"promise_date", *c.PromiseDate)
		if err != nil {
			return r, err
		}
		r.PromiseDate = &d
	}
	if c.ClearInterest {
		r.ClearRate = true
	} else if c.RateBP != nil {
		if *c.RateBP < 1 || *c.RateBP > 100000 {
			return r, apperr.FieldError(prefix+"interest_rate_bp", "Enter a rate between 0.01 % and 1000 % a year.")
		}
		v := *c.RateBP
		r.RateBP = &v
	}
	if c.SharedTerms != nil {
		if t := strings.TrimSpace(*c.SharedTerms); t == "" {
			r.ClearTerms = true
		} else {
			t = clip(t, 1000)
			r.SharedTerms = &t
		}
	}
	return r, nil
}

// apply validates a resolved change against the record (dates in order,
// confirmed repayments and forgiveness still fit) and writes it. It
// returns the changed fields.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, x *row, r resolved) (map[string]any, error) {
	next := *x
	ch := map[string]any{}
	if r.Principal != nil && *r.Principal != x.Principal {
		ch["principal_minor"] = map[string]any{"from": x.Principal, "to": *r.Principal}
		next.Principal = *r.Principal
	}
	if r.GivenOn != nil && !r.GivenOn.Equal(x.GivenOn) {
		ch["given_on"] = map[string]any{"from": dateStr(x.GivenOn), "to": dateStr(*r.GivenOn)}
		next.GivenOn = *r.GivenOn
	}
	switch {
	case r.ClearPromise && x.PromiseDate != nil:
		ch["promise_date"] = map[string]any{"from": dateStr(*x.PromiseDate), "to": nil}
		next.PromiseDate = nil
	case r.PromiseDate != nil && (x.PromiseDate == nil || !r.PromiseDate.Equal(*x.PromiseDate)):
		ch["promise_date"] = map[string]any{"from": dateStrP(x.PromiseDate), "to": dateStr(*r.PromiseDate)}
		next.PromiseDate = r.PromiseDate
	}
	switch {
	case r.ClearRate && x.RateBP != nil:
		ch["interest_rate_bp"] = map[string]any{"from": *x.RateBP, "to": nil}
		next.RateBP = nil
	case r.RateBP != nil && (x.RateBP == nil || int64(*x.RateBP) != *r.RateBP):
		v := int32(*r.RateBP)
		ch["interest_rate_bp"] = map[string]any{"from": x.RateBP, "to": v}
		next.RateBP = &v
	}
	switch {
	case r.ClearTerms && x.SharedTerms != nil:
		ch["shared_terms"] = true
		next.SharedTerms = nil
	case r.SharedTerms != nil && (x.SharedTerms == nil || *x.SharedTerms != *r.SharedTerms):
		ch["shared_terms"] = true
		next.SharedTerms = r.SharedTerms
	}
	if len(ch) == 0 {
		return ch, nil
	}
	if next.PromiseDate != nil && next.PromiseDate.Before(next.GivenOn) {
		return nil, apperr.FieldError("body.promise_date", "The promise date must be on or after the date the money was given.")
	}
	evs, err := loadMoneyEvents(ctx, tx, x.ID, false)
	if err != nil {
		return nil, err
	}
	if _, err := iou.Compute(terms(&next), toDomain(evs), s.today(x.Timezone)); err != nil {
		var ex *iou.ExceedsError
		if errors.As(err, &ex) || errors.Is(err, iou.ErrBeforeGiven) {
			return nil, apperr.Rule("change_below_repaid", "Repayments and forgiven amounts already recorded would be more than this loan.", nil)
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update ious set principal_minor = $2, given_on = $3, promise_date = $4, interest_rate_bp = $5, shared_terms = $6
		where id = $1`, x.ID, next.Principal, next.GivenOn, next.PromiseDate, next.RateBP, next.SharedTerms); err != nil {
		return nil, err
	}
	*x = next
	return ch, nil
}

func (s *Service) applyChanges(ctx context.Context, tx pgx.Tx, x *row, c changeSet, prefix string) (map[string]any, error) {
	r, err := s.resolve(x, c, prefix)
	if err != nil {
		return nil, err
	}
	return s.apply(ctx, tx, x, r)
}

// IOUProposalInput proposes a change to a shared IOU.
type IOUProposalInput struct {
	Version          int32   `json:"version" doc:"The IOU's version"`
	Amount           *string `json:"amount,omitempty"`
	GivenOn          *string `json:"given_on,omitempty"`
	PromiseDate      *string `json:"promise_date,omitempty"`
	ClearPromiseDate bool    `json:"clear_promise_date,omitempty"`
	InterestRateBP   *int64  `json:"interest_rate_bp,omitempty" minimum:"1" maximum:"100000"`
	ClearInterest    bool    `json:"clear_interest,omitempty"`
	SharedTerms      *string `json:"shared_terms,omitempty" maxLength:"1000" doc:"Empty clears the shared terms"`
	Message          string  `json:"message,omitempty" maxLength:"500" doc:"Shown to the other person with the proposal"`
}

// IOUProposalChanges are the proposed values.
type IOUProposalChanges struct {
	Amount           *apitypes.Money `json:"amount,omitempty"`
	GivenOn          *string         `json:"given_on,omitempty"`
	PromiseDate      *string         `json:"promise_date,omitempty"`
	ClearPromiseDate bool            `json:"clear_promise_date"`
	InterestRateBP   *int64          `json:"interest_rate_bp,omitempty"`
	ClearInterest    bool            `json:"clear_interest"`
	SharedTerms      *string         `json:"shared_terms,omitempty"`
	ClearSharedTerms bool            `json:"clear_shared_terms"`
}

// IOUProposalDTO is a proposed change.
type IOUProposalDTO struct {
	ID           uuid.UUID          `json:"id"`
	ProposedByMe bool               `json:"proposed_by_me"`
	Status       string             `json:"status" enum:"pending,accepted,rejected,withdrawn"`
	Changes      IOUProposalChanges `json:"changes"`
	Message      *string            `json:"message,omitempty"`
	DecidedAt    *time.Time         `json:"decided_at,omitempty"`
	CreatedAt    time.Time          `json:"created_at"`
}

const proposalCols = `id, proposed_by, status, principal_minor, given_on, promise_date, clear_promise_date, interest_rate_bp, clear_interest,
	shared_terms, clear_shared_terms, message, decided_at, created_at`

type proposalRow struct {
	IOUProposalDTO
	By uuid.UUID
	r  resolved
}

func scanProposal(r pgx.Row, me uuid.UUID, cur string) (*proposalRow, error) {
	var p proposalRow
	var principal *int64
	var given, promise *time.Time
	var rate *int32
	if err := r.Scan(&p.ID, &p.By, &p.Status, &principal, &given, &promise, &p.Changes.ClearPromiseDate, &rate, &p.Changes.ClearInterest,
		&p.Changes.SharedTerms, &p.Changes.ClearSharedTerms, &p.Message, &p.DecidedAt, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.ProposedByMe = p.By == me
	p.Changes.Amount = apitypes.MP(principal, cur)
	p.Changes.GivenOn, p.Changes.PromiseDate = dateStrP(given), dateStrP(promise)
	p.r = resolved{Principal: principal, GivenOn: given, PromiseDate: promise, ClearPromise: p.Changes.ClearPromiseDate,
		ClearRate: p.Changes.ClearInterest, SharedTerms: p.Changes.SharedTerms, ClearTerms: p.Changes.ClearSharedTerms}
	if rate != nil {
		v := int64(*rate)
		p.Changes.InterestRateBP, p.r.RateBP = &v, &v
	}
	return &p, nil
}

func (s *Service) proposals(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row) ([]IOUProposalDTO, error) {
	rows, err := tx.Query(ctx, `select `+proposalCols+` from iou_change_proposals where iou_id = $1
		order by (status = 'pending') desc, created_at desc limit 100`, x.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IOUProposalDTO{}
	for rows.Next() {
		p, err := scanProposal(rows, me, x.Currency)
		if err != nil {
			return nil, err
		}
		out = append(out, p.IOUProposalDTO)
	}
	return out, rows.Err()
}

// Propose records a proposed change; the other person accepts or rejects
// it. While a loan waits for confirmation only the person it was sent to
// can suggest a change.
func (s *Service) Propose(ctx context.Context, id uuid.UUID, in IOUProposalInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if !x.shared() {
			return apperr.Rule("iou_not_shared", "Only shared loans take proposals; edit a private record directly.", nil)
		}
		if x.readOnly() {
			return errReadOnly()
		}
		switch {
		case x.Status == iou.StatusOpen:
		case x.Status == iou.StatusPendingConfirmation && x.Owner != me:
		case x.Status == iou.StatusPendingConfirmation:
			return apperr.Rule("edit_pending_directly", "Edit the loan directly until it is confirmed.", nil)
		default:
			return errFinal(x.Status)
		}
		var pending bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from iou_change_proposals where iou_id = $1 and status = 'pending')`, x.ID).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return apperr.ConflictCode("proposal_pending", "A proposed change is already waiting for an answer.", nil)
		}
		r, err := s.resolve(x, changeSet{Amount: in.Amount, GivenOn: in.GivenOn, PromiseDate: in.PromiseDate, ClearPromiseDate: in.ClearPromiseDate,
			RateBP: in.InterestRateBP, ClearInterest: in.ClearInterest, SharedTerms: in.SharedTerms}, "body.")
		if err != nil {
			return err
		}
		if r.empty() {
			return apperr.Validation("Propose at least one change.")
		}
		pid := uuid.New()
		var rate *int64
		if r.RateBP != nil {
			rate = r.RateBP
		}
		if _, err := tx.Exec(ctx, `insert into iou_change_proposals (id, iou_id, proposed_by, principal_minor, given_on, promise_date, clear_promise_date,
			interest_rate_bp, clear_interest, shared_terms, clear_shared_terms, message) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			pid, x.ID, me, r.Principal, r.GivenOn, r.PromiseDate, r.ClearPromise, rate, r.ClearRate, r.SharedTerms, r.ClearTerms,
			trimOrNil(in.Message, 500)); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, "change_proposed", &pid, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou_change_proposal", pid, "created", map[string]any{"iou_id": x.ID}); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "iou", x.ID)
	})
}

// ProposalAction answers a proposal: accept, reject (the other person) or
// withdraw (the proposer).
func (s *Service) ProposalAction(ctx context.Context, id, pid uuid.UUID, action string, in LendBorrowVersionInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.readOnly() {
			return errReadOnly()
		}
		p, err := scanProposal(tx.QueryRow(ctx, `select `+proposalCols+` from iou_change_proposals where id = $1 and iou_id = $2 for update`, pid, x.ID),
			me, x.Currency)
		if err != nil {
			if isNoRows(err) {
				return apperr.NotFound("proposal")
			}
			return err
		}
		if p.Status != "pending" {
			return apperr.ConflictCode("proposal_not_pending", "This proposal was already answered.", map[string]string{"status": p.Status})
		}
		switch action {
		case "withdraw":
			if p.By != me {
				return apperr.Forbidden()
			}
		default:
			if p.By == me {
				return apperr.Forbidden() // the other person answers
			}
		}
		status := map[string]string{"accept": "accepted", "reject": "rejected", "withdraw": "withdrawn"}[action]
		kind := "change_" + status
		if action == "accept" {
			if iou.IsFinal(x.Status) {
				return errFinal(x.Status)
			}
			ch, err := s.apply(ctx, tx, x, p.r)
			if err != nil {
				return err
			}
			if err := record(ctx, tx, me, "iou", x.ID, "change_accepted", ch); err != nil {
				return err
			}
			if x.Status == iou.StatusPendingConfirmation {
				// The creator accepted the suggestion: both agreed, so it opens.
				if err := s.openShared(ctx, tx, me, x); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `update iou_change_proposals set status = $2, decided_by = $3, decided_at = now() where id = $1`, pid, status, me); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, kind, &pid, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou_change_proposal", pid, status, map[string]any{"iou_id": x.ID}); err != nil {
			return err
		}
		if action == "withdraw" {
			return nil
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "iou", x.ID)
	})
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
