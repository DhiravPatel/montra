// Package automation implements Automation Rules (docs/WAVE3_FEATURES.md
// §5, ADR-058, docs/FEATURES.md §3.41): "when a transaction looks like
// this, do that". Rules run inside the database transaction that creates
// a transaction (and, when a rule asks, edits one), after the category
// rules, in the person's order; a change made by a rule never runs the
// rules again. A preview shows exactly what applying a rule to past
// transactions would change, an apply-to-past run does it as a background
// job, and every changed field records the rule version and its old and
// new value so undo is exact and never touches a field edited by hand
// afterwards.
//
// The pure rule shape, matching and planning live in domain/automation;
// this package loads state, applies exactly what the plan says and keeps
// the history. Features it acts on are reached through hooks the app
// wires in: Reimbursement Claims (the reimbursable mark), Cash Drawer
// (envelopes) and Groups (confirmed proposals). Everything is private:
// another person's rules, runs, history and proposals answer 404.
package automation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
)

// Job types.
const (
	JobApply = "automation.apply" // run one rule version over a date range
	JobUndo  = "automation.undo"  // undo an apply-to-past run
)

// NotificationCategory is the notifications.category of rule
// notifications.
const NotificationCategory = "automation"

// ReimbursementMarker marks transactions reimbursable with a payer label
// for Reimbursement Claims (docs/WAVE3_FEATURES.md §4), which owns the
// mark. The app wires it in; while it is nil the mark_reimbursable action
// is unavailable (previews and history say action_unavailable).
type ReimbursementMarker interface {
	// ReimbursableInTx returns whether uid's transaction is marked
	// reimbursable, and for which payer.
	ReimbursableInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID) (marked bool, payer string, err error)
	// SetReimbursableInTx marks the transaction reimbursable for payer
	// (marked true) or removes the mark (marked false: the undo of a mark a
	// rule made). A domain error (for example the expense is already in a
	// claim) is reported as a skipped action, never a failed create.
	SetReimbursableInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, marked bool, payer string) error
}

// Envelope is one of a person's Cash Drawer envelopes.
type Envelope struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	Name      string
	Active    bool
}

// EnvelopeAssigner chooses the Cash Drawer envelope of a cash transaction
// (the app wires Cash Drawer in; nil makes assign_envelope unavailable).
type EnvelopeAssigner interface {
	EnvelopesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Envelope, error)
	// EnvelopeChoiceInTx: explicit false means no choice (the category's
	// envelope or Unassigned applies).
	EnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID) (explicit bool, envelopeID *uuid.UUID, err error)
	// SetEnvelopeChoiceInTx records a choice, or removes one a rule made
	// (explicit false).
	SetEnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, explicit bool, envelopeID *uuid.UUID) error
}

// Group is a group the person is an active member of.
type Group struct {
	ID          uuid.UUID
	Name        string
	Currency    string
	MemberCount int
}

// ProposedExpense is the group expense a confirmed proposal records: the
// person paid all of it, split equally between Participants.
type ProposedExpense struct {
	Description string
	ExpenseDate string // YYYY-MM-DD
	// Amount is a decimal in the group currency; for a transaction in
	// another currency OriginalAmount and OriginalCurrency are set instead
	// and the group converts it at Montra's rate for the date.
	Amount           string
	OriginalAmount   string
	OriginalCurrency string
	CategoryKey      string
	Participants     []uuid.UUID
}

// GroupExpenses records the group expense of a confirmed proposal (the app
// wires Groups in; nil makes propose_group unavailable).
type GroupExpenses interface {
	MemberGroupsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Group, error)
	// ActiveMemberIDsInTx and CreateExpenseInTx act as the RLS identity of
	// tx (the person confirming).
	ActiveMemberIDsInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]uuid.UUID, error)
	CreateExpenseInTx(ctx context.Context, tx pgx.Tx, uid, groupID uuid.UUID, e ProposedExpense) (uuid.UUID, error)
}

// Service is the Automation Rules application service. It implements
// finance.AutomationHook.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	// Reimbursements, Envelopes and Groups are optional hooks set by the
	// app (see the interfaces).
	Reimbursements ReimbursementMarker
	Envelopes      EnvelopeAssigner
	Groups         GroupExpenses
	Now            func() time.Time
}

var _ finance.AutomationHook = (*Service)(nil)

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
