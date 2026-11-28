package automation

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// suggestionSelect reads proposals with their transaction ($1 owner).
const suggestionSelect = `select s.id, s.status, s.group_id, s.split_method, s.rule_id, s.group_expense_id, s.created_at, s.decided_at, s.version,
	t.id, t.type, t.amount_minor, t.currency, t.local_date, t.description, t.account_id, a.name,
	(select v.name from automation_rule_versions v join automation_rules r on r.id = v.rule_id where v.rule_id = s.rule_id and v.version = r.version)
	from automation_suggestions s join transactions t on t.id = s.transaction_id join financial_accounts a on a.id = t.account_id
	where s.user_id = $1`

func (s *Service) scanSuggestions(ctx context.Context, tx pgx.Tx, uid uuid.UUID, rows pgx.Rows) ([]AutomationSuggestionDTO, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AutomationSuggestionDTO, error) {
		var x AutomationSuggestionDTO
		var amount int64
		var cur string
		var d time.Time
		err := r.Scan(&x.ID, &x.Status, &x.GroupID, &x.Split, &x.RuleID, &x.GroupExpenseID, &x.CreatedAt, &x.DecidedAt, &x.Version,
			&x.Transaction.ID, &x.Transaction.Type, &amount, &cur, &d, &x.Transaction.Description, &x.Transaction.AccountID, &x.Transaction.AccountName,
			&x.RuleName)
		x.Transaction.Amount, x.Transaction.LocalDate = apitypes.M(amount, cur), localDate(d)
		return x, err
	})
	if err != nil || len(out) == 0 || s.Groups == nil {
		return out, err
	}
	gs, err := s.Groups.MemberGroupsInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]Group{}
	for _, g := range gs {
		byID[g.ID] = g
	}
	for i := range out {
		g, ok := byID[out[i].GroupID]
		if !ok {
			continue
		}
		name, cur := g.Name, g.Currency
		out[i].GroupName, out[i].GroupCurrency = &name, &cur
		out[i].Converted = cur != out[i].Transaction.Amount.Currency
		out[i].MemberCount = g.MemberCount
	}
	return out, nil
}

// Suggestions lists the person's group proposals: pending ones (the
// inbox, for transactions that still exist) or all, newest first, at most
// 200.
func (s *Service) Suggestions(ctx context.Context, status string) ([]AutomationSuggestionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []AutomationSuggestionDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		where := ` and s.status = 'pending' and t.deleted_at is null`
		if status == "all" {
			where = ``
		}
		rows, err := tx.Query(ctx, suggestionSelect+where+` order by s.created_at desc, s.id desc limit 200`, uid)
		if err != nil {
			return err
		}
		out, err = s.scanSuggestions(ctx, tx, uid, rows)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) suggestion(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*AutomationSuggestionDTO, error) {
	rows, err := tx.Query(ctx, suggestionSelect+` and s.id = $2`, uid, id)
	if err != nil {
		return nil, err
	}
	l, err := s.scanSuggestions(ctx, tx, uid, rows)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, apperr.NotFound("suggestion")
	}
	return &l[0], nil
}

// lockPending locks one of the person's proposals and checks it is still
// pending at the version the person saw.
func lockPending(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (txID, groupID uuid.UUID, err error) {
	var status string
	var v int32
	if err := tx.QueryRow(ctx, `select transaction_id, group_id, status, version from automation_suggestions where id = $1 and user_id = $2 for update`,
		id, uid).Scan(&txID, &groupID, &status, &v); err != nil {
		if database.IsNoRows(err) {
			return txID, groupID, apperr.NotFound("suggestion")
		}
		return txID, groupID, err
	}
	if v != version {
		return txID, groupID, apperr.VersionConflict()
	}
	if status != "pending" {
		return txID, groupID, apperr.ConflictCode("suggestion_not_pending", "This proposal was already confirmed, dismissed or undone.",
			map[string]string{"status": status})
	}
	return txID, groupID, nil
}

// ConfirmSuggestion records the proposed group expense: the person paid
// it, split equally between the group's active members. Only now is
// anything shared with the group. The transaction itself does not change.
func (s *Service) ConfirmSuggestion(ctx context.Context, id uuid.UUID, version int32) (*AutomationSuggestionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if s.Groups == nil {
		return nil, apperr.Rule("action_unavailable", "Group proposals are not available here.", nil)
	}
	var out *AutomationSuggestionDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		txID, groupID, err := lockPending(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		var typ, cur string
		var amount int64
		var date time.Time
		var desc, merchant, catKey *string
		var deleted *time.Time
		if err := tx.QueryRow(ctx, `select t.type, t.amount_minor, t.currency, t.local_date, t.description, m.name, c.system_key, t.deleted_at
			from transactions t left join merchants m on m.id = t.merchant_id left join categories c on c.id = t.category_id
			where t.id = $1 and t.user_id = $2 for update of t`, txID, uid).Scan(&typ, &amount, &cur, &date, &desc, &merchant, &catKey, &deleted); err != nil {
			return err
		}
		if deleted != nil || typ != "expense" {
			return apperr.Rule("transaction_not_active", "This transaction was deleted or is no longer an expense, so it cannot be added to a group.", nil)
		}
		// An expense in a reimbursement claim is paid back by the payer; it is
		// not shared with a group as well (ADR-060): 422 claim_linked.
		if err := finance.RefuseClaimLinkedInTx(ctx, tx, txID); err != nil {
			return err
		}
		var group *Group
		gs, err := s.Groups.MemberGroupsInTx(ctx, tx, uid)
		if err != nil {
			return err
		}
		for i := range gs {
			if gs[i].ID == groupID {
				group = &gs[i]
			}
		}
		if group == nil {
			return apperr.Rule("group_unavailable", "You are no longer an active member of this group, or it is archived.", nil)
		}
		members, err := s.Groups.ActiveMemberIDsInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		e := ProposedExpense{Description: "Expense", ExpenseDate: localDate(date), Participants: members}
		switch {
		case desc != nil && strings.TrimSpace(*desc) != "":
			e.Description = strings.TrimSpace(*desc)
		case merchant != nil && strings.TrimSpace(*merchant) != "":
			e.Description = strings.TrimSpace(*merchant)
		}
		if r := []rune(e.Description); len(r) > 200 {
			e.Description = string(r[:200])
		}
		if catKey != nil {
			e.CategoryKey = *catKey
		}
		value := apitypes.M(amount, cur).Amount
		if cur == group.Currency {
			e.Amount = value
		} else {
			e.OriginalAmount, e.OriginalCurrency = value, cur
		}
		expenseID, err := s.Groups.CreateExpenseInTx(ctx, tx, uid, groupID, e)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update automation_suggestions set status = 'confirmed', group_expense_id = $2, decided_at = now(), version = version + 1
			where id = $1`, id, expenseID); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &groupID, EntityType: "automation_suggestion", EntityID: &id,
			Action: "confirmed", Changes: map[string]any{"group_expense_id": expenseID, "transaction_id": txID}}); err != nil {
			return err
		}
		out, err = s.suggestion(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// DismissSuggestion declines a proposal; the same transaction is never
// proposed to that group again.
func (s *Service) DismissSuggestion(ctx context.Context, id uuid.UUID, version int32) (*AutomationSuggestionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *AutomationSuggestionDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, _, err := lockPending(ctx, tx, uid, id, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update automation_suggestions set status = 'dismissed', decided_at = now(), version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_suggestion", EntityID: &id,
			Action: "dismissed"}); err != nil {
			return err
		}
		var err error
		out, err = s.suggestion(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
