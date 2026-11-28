package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/automation"
	"montra/backend/internal/cashdrawer"
	"montra/backend/internal/groups"
)

// wireAutomation connects Automation Rules (§3.41, ADR-058) without the
// features depending on each other: finance runs the rules inside the
// database transaction that creates or edits a transaction (and never for
// the rules' own changes); "assign envelope" goes through Cash Drawer and
// a confirmed "propose a group split" through Groups; "mark reimbursable"
// through Reimbursement Claims (wired at the end of wireClaims, once Claims
// exists).
// Export and deletion are in internal/privacy.
func wireAutomation(s *Services) {
	a := s.Automation
	s.Finance.Automation = a
	if s.CashDrawer != nil {
		a.Envelopes = envelopeLink{cd: s.CashDrawer}
	}
	if s.Groups != nil {
		a.Groups = groupLink{g: s.Groups}
	}
}

// envelopeLink adapts Cash Drawer to automation.EnvelopeAssigner.
type envelopeLink struct{ cd *cashdrawer.Service }

func (l envelopeLink) EnvelopesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]automation.Envelope, error) {
	es, err := l.cd.EnvelopesInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]automation.Envelope, 0, len(es))
	for _, e := range es {
		out = append(out, automation.Envelope{ID: e.ID, AccountID: e.AccountID, Name: e.Name, Active: e.Active})
	}
	return out, nil
}

func (l envelopeLink) EnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID) (bool, *uuid.UUID, error) {
	return l.cd.EnvelopeChoiceInTx(ctx, tx, uid, transactionID)
}

func (l envelopeLink) SetEnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, explicit bool, envelopeID *uuid.UUID) error {
	return l.cd.SetEnvelopeChoiceInTx(ctx, tx, uid, transactionID, explicit, envelopeID)
}

// groupLink adapts Groups to automation.GroupExpenses.
type groupLink struct{ g *groups.Service }

func (l groupLink) MemberGroupsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]automation.Group, error) {
	gs, err := l.g.MemberGroupsInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]automation.Group, 0, len(gs))
	for _, g := range gs {
		out = append(out, automation.Group{ID: g.ID, Name: g.Name, Currency: g.Currency, MemberCount: g.MemberCount})
	}
	return out, nil
}

func (l groupLink) ActiveMemberIDsInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]uuid.UUID, error) {
	return l.g.ActiveMemberIDsInTx(ctx, tx, groupID)
}

// CreateExpenseInTx records the confirmed proposal: the person paid all of
// it, split equally; another currency is converted at Montra's rate for
// the date (fx_rate_source lookup).
func (l groupLink) CreateExpenseInTx(ctx context.Context, tx pgx.Tx, uid, groupID uuid.UUID, e automation.ProposedExpense) (uuid.UUID, error) {
	in := groups.GroupExpenseInput{Description: e.Description, Amount: e.Amount, ExpenseDate: e.ExpenseDate, CategoryKey: e.CategoryKey,
		SplitMethod: "equal", OriginalAmount: e.OriginalAmount, OriginalCurrency: e.OriginalCurrency}
	if e.OriginalCurrency != "" {
		in.FXRateSource = "lookup"
	}
	for _, p := range e.Participants {
		in.Participants = append(in.Participants, groups.ExpenseParticipantInput{UserID: p})
	}
	return l.g.CreateExpenseInTx(ctx, tx, uid, groupID, in)
}
