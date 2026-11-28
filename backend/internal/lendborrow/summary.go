package lendborrow

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// LendBorrowTotalsDTO are the open amounts in one currency (never added across
// currencies).
type LendBorrowTotalsDTO struct {
	Currency     string         `json:"currency"`
	OwedToMe     apitypes.Money `json:"owed_to_me" doc:"Recorded, not guaranteed"`
	IOwe         apitypes.Money `json:"i_owe" doc:"Recorded, not guaranteed"`
	Net          apitypes.Money `json:"net" doc:"owed_to_me − i_owe"`
	OpenCount    int            `json:"open_count"`
	OverdueCount int            `json:"overdue_count"`
}

// IOUNextPromiseDTO is the soonest promise date of an open IOU.
type IOUNextPromiseDTO struct {
	IOUID     uuid.UUID           `json:"iou_id"`
	Date      string              `json:"date"`
	Person    LendBorrowPersonRef `json:"person"`
	MyRole    string              `json:"my_role" enum:"lender,borrower"`
	Remaining apitypes.Money      `json:"remaining"`
	Overdue   bool                `json:"overdue"`
}

// LendBorrowSummaryDTO is the Lend & Borrow home and dashboard widget.
type LendBorrowSummaryDTO struct {
	Totals        []LendBorrowTotalsDTO `json:"totals" doc:"One entry per currency"`
	NextPromise   *IOUNextPromiseDTO    `json:"next_promise,omitempty" doc:"The soonest promise date (overdue ones first)"`
	WaitingForMe  int                   `json:"waiting_for_me" doc:"Loans, changes, repayments and items waiting for your answer"`
	ItemsLentOut  int                   `json:"items_lent_out"`
	ItemsBorrowed int                   `json:"items_borrowed"`
	ItemsOverdue  int                   `json:"items_overdue"`
	Label         string                `json:"label" doc:"Amounts are recorded by the people involved, not guaranteed"`
}

const recordedLabel = "Recorded, not guaranteed."

type totalsAcc map[string]*LendBorrowTotalsDTO

func (t totalsAcc) add(cur, role string, remaining int64, overdue bool) {
	x, ok := t[cur]
	if !ok {
		x = &LendBorrowTotalsDTO{Currency: cur}
		t[cur] = x
	}
	if role == RoleLender {
		x.OwedToMe.AmountMinor += remaining
	} else {
		x.IOwe.AmountMinor += remaining
	}
	x.OpenCount++
	if overdue {
		x.OverdueCount++
	}
}

func (t totalsAcc) list() []LendBorrowTotalsDTO {
	out := make([]LendBorrowTotalsDTO, 0, len(t))
	for cur, x := range t {
		owed, owe := x.OwedToMe.AmountMinor, x.IOwe.AmountMinor
		out = append(out, LendBorrowTotalsDTO{Currency: cur, OwedToMe: money(owed, cur), IOwe: money(owe, cur), Net: money(owed-owe, cur),
			OpenCount: x.OpenCount, OverdueCount: x.OverdueCount})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// openIOUs returns the caller's open IOUs with their figures.
func (s *Service) openIOUs(ctx context.Context, tx pgx.Tx, me uuid.UUID, f ListFilter) ([]listed, map[uuid.UUID]*iou.Result, error) {
	f.Tab = "money"
	list, err := s.listRows(ctx, tx, me, f)
	if err != nil {
		return nil, nil, err
	}
	res, err := s.remainingAll(ctx, tx, list)
	return list, res, err
}

// Summary returns totals per currency, the next promise date and counts.
func (s *Service) Summary(ctx context.Context) (*LendBorrowSummaryDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *LendBorrowSummaryDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		out, err = s.summaryInTx(ctx, tx, me)
		return err
	})
	return out, database.MapError(err)
}

// WaitingForMeInTx is the summary's waiting_for_me for me (loans, changes,
// repayments and items waiting for my answer, as GET /lend-borrow/summary
// and the Lend & Borrow home show it), inside tx (their RLS transaction).
// The Weekly Review's "IOUs waiting for you" task links to /lend-borrow.
func (s *Service) WaitingForMeInTx(ctx context.Context, tx pgx.Tx, me uuid.UUID) (int, error) {
	x, err := s.summaryInTx(ctx, tx, me)
	if err != nil {
		return 0, err
	}
	return x.WaitingForMe, nil
}

func (s *Service) summaryInTx(ctx context.Context, tx pgx.Tx, me uuid.UUID) (*LendBorrowSummaryDTO, error) {
	out := &LendBorrowSummaryDTO{Totals: []LendBorrowTotalsDTO{}, Label: recordedLabel}
	list, res, err := s.openIOUs(ctx, tx, me, ListFilter{})
	if err != nil {
		return nil, err
	}
	acc := totalsAcc{}
	for _, l := range list {
		out.WaitingForMe += len(l.waiting)
		if l.r.Status != iou.StatusOpen {
			continue
		}
		x, r := l.r, res[l.r.ID]
		overdue := iou.IsOverdue(x.Status, x.PromiseDate, s.today(x.Timezone))
		acc.add(x.Currency, x.roleOf(me), r.Remaining, overdue)
		if x.PromiseDate != nil {
			np := &IOUNextPromiseDTO{IOUID: x.ID, Date: dateStr(*x.PromiseDate), Person: x.person(me), MyRole: x.roleOf(me),
				Remaining: money(r.Remaining, x.Currency), Overdue: overdue}
			if out.NextPromise == nil || np.Date < out.NextPromise.Date {
				out.NextPromise = np
			}
		}
	}
	out.Totals = acc.list()
	items, err := s.itemRows(ctx, tx, ItemListFilter{Tab: "open"})
	if err != nil {
		return nil, err
	}
	for _, x := range items {
		if x.role(me) == RoleLender {
			out.ItemsLentOut++
		} else {
			out.ItemsBorrowed++
		}
		if x.Due != nil && s.today(x.Timezone).After(*x.Due) {
			out.ItemsOverdue++
		}
		if x.awaitsMyAcknowledgement(me) {
			out.WaitingForMe++
		}
	}
	// Item changes waiting for my answer, and declined loans whose
	// lending transfer I still have to void or keep.
	var more int
	if err := tx.QueryRow(ctx, `select
		(select count(*) from item_loan_change_proposals p join item_loans l on l.id = p.item_loan_id
		  where p.status = 'pending' and p.proposed_by <> $1 and l.status = 'lent'
		    and not montra.is_blocked_between(l.owner_user_id, l.counterpart_user_id))
		+ (select count(*) from ious i where `+declinedTransferOpen+`)`, me).Scan(&more); err != nil {
		return nil, err
	}
	out.WaitingForMe += more
	return out, nil
}

// LendBorrowPersonDTO is everything with one person on one page.
type LendBorrowPersonDTO struct {
	Person LendBorrowPersonRef   `json:"person"`
	Totals []LendBorrowTotalsDTO `json:"totals" doc:"Open amounts per currency with this person"`
	IOUs   []IOUDTO              `json:"ious" doc:"Every money record with this person, open first"`
	Items  []ItemLoanDTO         `json:"items" doc:"Every item loan with this person"`
	Label  string                `json:"label"`
}

// LendBorrowPersonInput selects the person: a Montra member, or a typed name.
type LendBorrowPersonInput struct {
	UserID uuid.UUID `query:"user_id" doc:"A Montra member"`
	Name   string    `query:"name" maxLength:"80"`
}

// Person returns the person view.
func (s *Service) Person(ctx context.Context, in LendBorrowPersonInput) (*LendBorrowPersonDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if in.UserID == uuid.Nil && strings.TrimSpace(in.Name) == "" {
		return nil, apperr.Validation("Choose a person.")
	}
	out := &LendBorrowPersonDTO{Totals: []LendBorrowTotalsDTO{}, IOUs: []IOUDTO{}, Items: []ItemLoanDTO{}, Label: recordedLabel}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		f := ListFilter{Tab: "all", PersonUserID: in.UserID, PersonName: in.Name}
		list, err := s.listRows(ctx, tx, me, f)
		if err != nil {
			return err
		}
		res, err := s.remainingAll(ctx, tx, list)
		if err != nil {
			return err
		}
		acc := totalsAcc{}
		for _, l := range list {
			x, r := l.r, res[l.r.ID]
			out.IOUs = append(out.IOUs, s.summaryDTO(me, x, r, l.waiting))
			if x.Status == iou.StatusOpen {
				acc.add(x.Currency, x.roleOf(me), r.Remaining, iou.IsOverdue(x.Status, x.PromiseDate, s.today(x.Timezone)))
			}
			if out.Person.PartyKind == "" {
				out.Person = x.person(me)
			}
		}
		out.Totals = acc.list()
		items, err := s.itemRows(ctx, tx, ItemListFilter{Tab: "all", PersonUserID: in.UserID, PersonName: in.Name})
		if err != nil {
			return err
		}
		for _, x := range items {
			d := s.finishItem(me, x)
			out.Items = append(out.Items, d)
			if out.Person.PartyKind == "" {
				out.Person = d.Person
			}
		}
		if len(out.IOUs) == 0 && len(out.Items) == 0 {
			return apperr.NotFound("person")
		}
		return nil
	})
	return out, database.MapError(err)
}

// Position is the caller's open amounts in one currency, for net worth
// (Accounts analytics): owed to them is an asset, owed by them a
// liability; both recorded, not guaranteed.
type Position struct {
	Currency      string
	OwedToMeMinor int64
	IOweMinor     int64
}

// PositionsInTx computes the caller's positions inside an RLS transaction.
func (s *Service) PositionsInTx(ctx context.Context, tx pgx.Tx, me uuid.UUID) ([]Position, error) {
	list, res, err := s.openIOUs(ctx, tx, me, ListFilter{})
	if err != nil {
		return nil, err
	}
	acc := totalsAcc{}
	for _, l := range list {
		if l.r.Status == iou.StatusOpen {
			acc.add(l.r.Currency, l.r.roleOf(me), res[l.r.ID].Remaining, false)
		}
	}
	out := []Position{}
	for _, t := range acc.list() {
		out = append(out, Position{Currency: t.Currency, OwedToMeMinor: t.OwedToMe.AmountMinor, IOweMinor: t.IOwe.AmountMinor})
	}
	return out, nil
}

// CalendarEntry is a dated Lend & Borrow item for the planning calendar.
type CalendarEntry struct {
	Date       time.Time
	Kind       string // iou_promise | item_due_back
	Title      string // iou_promise: the other person's name when PartyKind is named, else empty; item_due_back: the item name (in-app only)
	PartyKind  string // iou_promise: named, deleted or montra_user (clients translate the last two)
	Amount     *apitypes.Money
	Status     string // expected | overdue
	EntityType string // iou | item_loan
	EntityID   uuid.UUID
}

// CalendarInTx lists promise dates of open IOUs and due-back dates of lent
// items between from and to (inclusive), visible to the caller.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, me uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	list, res, err := s.openIOUs(ctx, tx, me, ListFilter{})
	if err != nil {
		return nil, err
	}
	out := []CalendarEntry{}
	for _, l := range list {
		x := l.r
		if x.Status != iou.StatusOpen || x.PromiseDate == nil || x.PromiseDate.Before(from) || x.PromiseDate.After(to) {
			continue
		}
		m := money(res[x.ID].Remaining, x.Currency)
		status := "expected"
		if iou.IsOverdue(x.Status, x.PromiseDate, s.today(x.Timezone)) {
			status = "overdue"
		}
		ref, title := x.person(me), ""
		if ref.Name != nil {
			title = *ref.Name
		}
		out = append(out, CalendarEntry{Date: *x.PromiseDate, Kind: "iou_promise", Title: title, PartyKind: ref.PartyKind, Amount: &m, Status: status,
			EntityType: "iou", EntityID: x.ID})
	}
	items, err := s.itemRows(ctx, tx, ItemListFilter{Tab: "open"})
	if err != nil {
		return nil, err
	}
	for _, x := range items {
		if x.Due == nil || x.Due.Before(from) || x.Due.After(to) {
			continue
		}
		status := "expected"
		if s.today(x.Timezone).After(*x.Due) {
			status = "overdue"
		}
		out = append(out, CalendarEntry{Date: *x.Due, Kind: "item_due_back", Title: x.ItemName, Status: status, EntityType: "item_loan", EntityID: x.ID})
	}
	return out, nil
}

// OpenIOU is one open money IOU as Money Map shows it (live until release).
type OpenIOU struct {
	ID          uuid.UUID
	PersonName  string
	OwedToMe    bool // the caller is the lender
	Remaining   apitypes.Money
	PromiseDate *time.Time
}

// OpenIOUsInTx lists the caller's open IOUs with what remains, inside an
// RLS transaction (Money Map: "Money owed to me" and informal debts).
func (s *Service) OpenIOUsInTx(ctx context.Context, tx pgx.Tx, me uuid.UUID) ([]OpenIOU, error) {
	list, res, err := s.openIOUs(ctx, tx, me, ListFilter{})
	if err != nil {
		return nil, err
	}
	out := []OpenIOU{}
	for _, l := range list {
		x := l.r
		if x.Status != iou.StatusOpen || res[x.ID] == nil || res[x.ID].Remaining <= 0 {
			continue
		}
		// listRows leaves PersonName unset, and actsAsLender is true for every
		// private record its owner keeps (both sides): the direction is the role.
		out = append(out, OpenIOU{ID: x.ID, PersonName: fallbackName(x.ShownName, x.CounterpartDeleted), OwedToMe: x.roleOf(me) == RoleLender,
			Remaining: money(res[x.ID].Remaining, x.Currency), PromiseDate: x.PromiseDate})
	}
	return out, nil
}
