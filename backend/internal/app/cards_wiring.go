package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/cards"
	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/finance"
	"montra/backend/internal/loans"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/recurring"
	"montra/backend/internal/yearreview"
)

// wireCards connects Credit Card Manager (§3.44, ADR-061) to the planning
// calendar (statement dates, kind card_statement; due dates, kind
// card_due) without either depending on the other. Search reads the
// credit_cards table directly; the dashboard widget "cards" is in the
// analytics widget registry and reads GET /cards/summary; export and
// deletion are in internal/privacy.
//
// It also connects Credit Card Manager to Loans & EMI Planner (neither
// package imports the other):
//   - s.Cards.EMI = cardEMI: POST /cards/{id}/emis creates the loan with
//     Loans' own validation, cap, schedule, timeline and audit, inside the
//     card's transaction (GET /cards says emi_available true);
//   - s.Loans.Revolving = cardRevolving: the debt-free planner reads
//     managed cards with the APR and minimum-due rule from card settings,
//     and every other credit-card account as before (the planner leaves the open loans on a card's account, its card
//     EMIs, out of the card's balance: ADR-059, ADR-061);
//   - s.Loans.CardPurchases = cardPurchases: loan detail shows the card
//     purchase a card EMI loan was created from (the card_emis link).
//
// Year in Review's card-interest section reads cardInterest (finance
// charges tagged as card fees); wireYearReview sets it.
func wireCards(s *Services) {
	cs := s.Cards
	if s.Loans != nil {
		cs.EMI = cardEMI{ln: s.Loans}
		s.Loans.Revolving = cardRevolving{}
		s.Loans.CardPurchases = cardPurchases{}
	}
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := cs.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: e.Kind, Title: e.Title, Amount: e.Amount,
				Status: e.Status, EntityType: "credit_card", EntityID: e.CardID})
		}
		return out, nil
	})
}

// cardRevolving is the debt-free planner's card source: every active
// credit-card liability account with money owed, once each. Cards managed
// in Credit Card Manager come with the APR and minimum-due rule from card
// settings (nil terms are entered in the planner); the others, and cards
// no longer managed (archived), come from loans.AccountCards with the
// terms entered in the planner. The planner then leaves the open loans on
// each card's account (its card EMIs) out of the card's balance.
type cardRevolving struct{}

var _ loans.RevolvingSource = cardRevolving{}

// RevolvingDebtsInTx implements loans.RevolvingSource.
func (cardRevolving) RevolvingDebtsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]loans.RevolvingDebt, error) {
	all, err := loans.AccountCards{}.RevolvingDebtsInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	cs, err := cards.RevolvingCardsInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	managed := make(map[uuid.UUID]loans.RevolvingDebt, len(cs))
	for _, c := range cs {
		d := loans.RevolvingDebt{ID: c.AccountID, Label: c.Label, Currency: c.Currency, OwedMinor: c.OwedMinor, APRPPM: c.APRPPM,
			Source: "card_manager"}
		if c.MinDue != nil {
			d.MinDue = &loans.MinDueRule{PercentBP: c.MinDue.PercentBP, FloorMinor: c.MinDue.FloorMinor}
		}
		managed[c.AccountID] = d
	}
	// Both list active credit-card accounts with money owed, in account
	// order: a managed card replaces its plain account entry.
	out := make([]loans.RevolvingDebt, 0, len(all))
	for _, d := range all {
		if m, ok := managed[d.ID]; ok {
			d = m
		}
		out = append(out, d)
	}
	return out, nil
}

// cardInterest is Year in Review's card-interest source: the finance
// charges recorded as card fees in Credit Card Manager.
type cardInterest struct{}

var _ yearreview.CardInterestSource = cardInterest{}

// CardInterestInTx implements yearreview.CardInterestSource.
func (cardInterest) CardInterestInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]yearreview.CardInterest, error) {
	cs, err := cards.InterestChargedInTx(ctx, tx, uid, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]yearreview.CardInterest, 0, len(cs))
	for _, c := range cs {
		out = append(out, yearreview.CardInterest{CardID: c.CardID, Currency: c.Currency, InterestMinor: c.InterestMinor})
	}
	return out, nil
}

// cardEMI creates a card EMI's loan through Loans & EMI Planner.
type cardEMI struct{ ln *loans.Service }

var _ cards.CardEMICreator = cardEMI{}

// cardEMILabel is the lender label when the card's name is not accepted
// as one (it holds something that looks like a card or account number).
const cardEMILabel = "Card EMI"

// CreateCardEMIInTx implements cards.CardEMICreator: a consumer-durable
// loan (a no-cost EMI for a no-cost card EMI) on the card's account, from
// the purchase date, with its first EMI on the date Credit Card Manager
// worked out from the card's cycle.
func (a cardEMI) CreateCardEMIInTx(ctx context.Context, tx pgx.Tx, r cards.CardEMIRequest) (uuid.UUID, error) {
	typ := "consumer_durable"
	if r.Kind == cards.EMINoCost {
		typ = loans.TypeNoCost
	}
	label := strings.TrimSpace(r.Label)
	if !loans.LenderLabelAccepted(label) {
		label = cardEMILabel
	}
	in := loans.LoanInput{LenderLabel: label, LoanType: typ, AccountID: r.AccountID, Principal: apitypes.M(r.Principal, r.Currency).Amount,
		AnnualRate: cardcycle.FormatDecimal(r.AnnualRatePPM, 4), StartOn: finance.LocalDateString(r.StartOn), EMIDay: r.EMIDay,
		FirstDueOn: finance.LocalDateString(r.FirstDueOn), Tenure: r.TenureMonths}
	if r.ProcessingFee != nil {
		in.Fee = apitypes.M(*r.ProcessingFee, r.Currency).Amount
	}
	if r.GST != nil {
		in.GST = apitypes.M(*r.GST, r.Currency).Amount
	}
	id, err := a.ln.CreateInTx(ctx, tx, r.UserID, in)
	if err != nil {
		return uuid.Nil, cardEMIError(err)
	}
	return id, nil
}

// cardEMIError turns Loans' refusals into the card EMI endpoint's coded
// answers: the active-loans cap as card_emi_loan_limit, a field Loans
// cannot use as card_emi_terms_invalid (naming Loans' field), and Loans'
// rule codes (balance_too_large, …) unchanged.
func cardEMIError(err error) error {
	var e *apperr.Error
	if !errors.As(err, &e) || len(e.Details) == 0 {
		return err
	}
	d := e.Details[0]
	switch {
	case d.Code == "record_limit_reached":
		return apperr.Rule("card_emi_loan_limit", "You have as many active loans as Montra keeps. Close or archive one in Loans first.",
			map[string]string{"limit": d.Params["limit"]})
	case e.Code == apperr.CodeValidation:
		return apperr.Rule("card_emi_terms_invalid", "Loans cannot use these EMI terms. Check the tenure, rate and amounts.",
			map[string]string{"field": strings.TrimPrefix(d.Field, "body.")})
	}
	return err
}

// cardPurchases finds a card EMI loan's purchase for loan detail.
type cardPurchases struct{}

var _ loans.CardPurchaseSource = cardPurchases{}

// CardPurchaseInTx implements loans.CardPurchaseSource.
func (cardPurchases) CardPurchaseInTx(ctx context.Context, tx pgx.Tx, uid, loanID uuid.UUID) (*loans.LoanCardPurchase, error) {
	p, err := cards.EMIPurchaseInTx(ctx, tx, uid, loanID)
	if err != nil || p == nil {
		return nil, err
	}
	return &loans.LoanCardPurchase{CardID: p.CardID, CardName: p.CardName, TransactionID: p.TransactionID,
		PurchaseOn: finance.LocalDateString(p.PurchaseOn), Amount: apitypes.M(p.AmountMinor, p.Currency), Description: p.Description, Kind: p.Kind}, nil
}
