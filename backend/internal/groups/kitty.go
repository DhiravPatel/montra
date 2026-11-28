package groups

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/apperr"
)

// Kitty — Group Pool (docs/PENDING_FEATURE.md §1, ADR-055) plugs into
// groups through KittyHooks, so this package never imports the kitty
// package. A group expense whose payer is a kitty (group_expenses.
// payer_kitty_id) has no payer rows and is left out of group balances:
// the members' shares reduce their kitty positions instead. A member's
// kitty position moved into group balances (kitty_position_moves) counts
// as a debt between the member and the holder, so "who owes whom",
// simplified debts and Lend & Borrow conversions see it like any other
// balance.

// KittyExpense is a kitty-paid group expense as written (amounts in the
// group currency, shares by participant position).
type KittyExpense struct {
	ExpenseID        uuid.UUID
	GroupID          uuid.UUID
	KittyID          uuid.UUID
	GroupCurrency    string
	Amount           int64
	OriginalAmount   *int64
	OriginalCurrency *string
	Participants     []uuid.UUID
	Shares           []int64
	// Advance is the person adding it confirming they paid what the kitty
	// was short from their own pocket (only the holder may).
	Advance bool
	// Created is false for an edit.
	Created bool
}

// KittyHooks is implemented by the kitty package (wired in internal/app).
type KittyHooks interface {
	// KittyExpenseWritten validates and records a kitty-paid expense after
	// the group expense rows were written (same transaction).
	KittyExpenseWritten(ctx context.Context, tx pgx.Tx, uid uuid.UUID, e KittyExpense) error
	// KittyExpenseRemoving refuses to delete an expense of a kitty that is
	// closing or closed.
	KittyExpenseRemoving(ctx context.Context, tx pgx.Tx, uid uuid.UUID, groupID, kittyID, expenseID uuid.UUID) error
	// KittyHolder returns the kitty's current holder.
	KittyHolder(ctx context.Context, tx pgx.Tx, kittyID uuid.UUID) (uuid.UUID, error)
	// LeaveGuard refuses to let userID leave (or be removed from) the
	// group while they hold a kitty (hand_over_first) or have an open
	// kitty position (kitty_position_open).
	LeaveGuard(ctx context.Context, tx pgx.Tx, groupID, userID uuid.UUID) error
	// ArchiveGuard refuses to archive or delete a group with an active
	// kitty (kitty_active).
	ArchiveGuard(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) error
}

// GroupInfo is what the kitty package needs to know about a group.
type GroupInfo struct {
	ID                 uuid.UUID
	Name               string
	Currency           string
	Timezone           string
	Active             bool
	Role               string // owner, admin or member
	AllowMemberInvites bool
}

// MemberInTx returns the group as the caller (an active member) sees it,
// or NotFound.
func (s *Service) MemberInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (*GroupInfo, error) {
	role, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	return &GroupInfo{ID: g.ID, Name: g.Name, Currency: g.BaseCurrency, Timezone: g.Timezone, Active: g.Status == "active", Role: role,
		AllowMemberInvites: g.AllowMemberInvites}, nil
}

// Kitty activity kinds in the group feed.
const (
	KittyActivityStarted = "kitty_started"
	KittyActivityClosed  = "kitty_closed"
	KittyActivityMoved   = "kitty_position_moved"
)

// LogKittyActivityInTx appends a kitty event to the group feed: a kitty
// started collecting, closed (the summary card) or a member's position was
// moved into group balances. The summary carries the kitty name and, for a
// close, its rule.
func LogKittyActivityInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, actor *uuid.UUID, kind string, kittyID uuid.UUID, name, rule string) error {
	id := kittyID
	switch kind {
	case KittyActivityStarted:
		return activity(ctx, tx, groupID, actor, "kitty_started", "kitty", &id, map[string]any{"kitty_name": name})
	case KittyActivityClosed:
		return activity(ctx, tx, groupID, actor, "kitty_closed", "kitty", &id, map[string]any{"kitty_name": name, "close_rule": rule})
	case KittyActivityMoved:
		return activity(ctx, tx, groupID, actor, "kitty_position_moved", "kitty", &id, map[string]any{"kitty_name": name})
	}
	return apperr.Internal(nil)
}

// KittyPayerDTO marks an expense paid by a kitty.
type KittyPayerDTO struct {
	KittyID uuid.UUID      `json:"kitty_id"`
	Name    string         `json:"name"`
	Amount  apitypes.Money `json:"amount" doc:"In the kitty currency (the original amount when the kitty is in another currency)"`
	Advance apitypes.Money `json:"advance" doc:"The part the holder paid from their own pocket because the kitty was short (the kitty owes it to them)"`
}

// kittyPayerSQL reads an expense's kitty payer as JSON (null for a person).
const kittyPayerSQL = `(select jsonb_build_object('k', k.id, 'n', k.name, 'c', k.currency, 'a', ke.amount_minor, 'v', ke.advance_minor)
	from kitty_expenses ke join kitties k on k.id = ke.kitty_id where ke.expense_id = e.id and ke.kitty_id = e.payer_kitty_id)`

func errKittyPayerFixed() error {
	return apperr.Rule("kitty_payer_fixed", "Who paid cannot change between a kitty and people; delete the expense and add it again.", nil)
}

// CreateExpenseInTx records a group expense for uid inside the caller's
// transaction (used by a closing kitty for its donate/treat expense).
func (s *Service) CreateExpenseInTx(ctx context.Context, tx pgx.Tx, uid, groupID uuid.UUID, in GroupExpenseInput) (uuid.UUID, error) {
	_, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := requireActive(g); err != nil {
		return uuid.Nil, err
	}
	return s.createExpenseInTx(ctx, tx, uid, g, in, nil)
}
