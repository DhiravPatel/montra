package shopping

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// ShoppingListInput creates a list, optionally from another one.
type ShoppingListInput struct {
	Name        string     `json:"name,omitempty" maxLength:"120" doc:"Required unless from_list_id is sent (then the source's name is the default)"`
	Store       string     `json:"store,omitempty" maxLength:"120" doc:"Where you plan to shop; becomes the merchant of the recorded purchase"`
	PlannedOn   string     `json:"planned_on,omitempty" doc:"YYYY-MM-DD"`
	Currency    string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default your base currency; a copied list keeps its source's currency"`
	BudgetID    *uuid.UUID `json:"budget_id,omitempty" doc:"A budget you can see: \"left in this budget\" is shown beside the estimated total. Nothing is ever written to it"`
	CategoryID  *uuid.UUID `json:"category_id,omitempty" doc:"One of your expense categories: the recorded purchase starts with it"`
	IsUsuals    bool       `json:"is_usuals,omitempty" doc:"Keep it as a list of usuals to start new lists from"`
	FromListID  *uuid.UUID `json:"from_list_id,omitempty" doc:"Copy the items of a list you can open (unticked, without prices paid)"`
	FromMode    string     `json:"from_mode,omitempty" enum:"duplicate,usuals,carry_over," doc:"duplicate (default): every item; usuals: every item of a usuals list; carry_over: only the unticked items of a done list (once per list)"`
	KeepSharing bool       `json:"keep_sharing,omitempty" doc:"Share the copy with the same friends and group (only for a list you own)"`
}

// ShoppingListPatch changes a list's settings (the owner). Fields left out
// keep their value.
type ShoppingListPatch struct {
	Version    int32      `json:"version" minimum:"1"`
	Name       *string    `json:"name,omitempty" maxLength:"120"`
	Store      *string    `json:"store,omitempty" maxLength:"120" doc:"Empty clears the store"`
	PlannedOn  *string    `json:"planned_on,omitempty" doc:"YYYY-MM-DD"`
	Currency   *string    `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Only while the list has no items (409 currency_locked)"`
	BudgetID   *uuid.UUID `json:"budget_id,omitempty"`
	CategoryID *uuid.UUID `json:"category_id,omitempty"`
	IsUsuals   *bool      `json:"is_usuals,omitempty"`
	Clear      []string   `json:"clear,omitempty" enum:"planned_on,budget_id,category_id" doc:"Optional fields to clear"`
}

// ShoppingVersionInput carries the version a status change was made from.
type ShoppingVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// ShoppingListFilter filters the overview.
type ShoppingListFilter struct {
	Status string `query:"status" enum:"active,done,archived,all," doc:"active (default): open or being shopped"`
	Usuals string `query:"usuals" enum:"true,false," doc:"Only lists of usuals (true) or none (false)"`
}

// checkBudget makes sure the caller can see the budget (RLS).
func checkBudget(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var status string
	err := tx.QueryRow(ctx, `select status from budgets where id = $1`, id).Scan(&status)
	if database.IsNoRows(err) || (err == nil && status == "archived") {
		return apperr.FieldError("body.budget_id", "Choose one of your budgets.")
	}
	return err
}

// checkCategory makes sure the category is one of the caller's active
// expense categories.
func checkCategory(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from categories where id = $1 and user_id = $2 and kind = 'expense'
		and status = 'active')`, id, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.FieldError("body.category_id", "Choose one of your expense categories.")
	}
	return nil
}

func parseDay(field, s string) (*time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := finance.ParseDate(field, s, time.UTC)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Create adds a list (idempotent per key), empty or with the items of
// another list the caller can open.
func (s *Service) Create(ctx context.Context, key string, in ShoppingListInput) (*ShoppingListDetail, bool, error) {
	out, replayed, err := idem(ctx, s, key, "shopping.lists.create", in, func(tx pgx.Tx, me uuid.UUID) (ShoppingListDetail, error) {
		d, err := s.create(ctx, tx, me, in)
		if err != nil {
			return ShoppingListDetail{}, err
		}
		return *d, nil
	})
	if err != nil {
		return nil, false, err
	}
	// A replayed answer is the stored one; read the budget for the list as
	// it is now.
	if out != nil {
		out.budgetID = out.List.BudgetID
		s.attachBudget(ctx, out)
	}
	return out, replayed, nil
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, me uuid.UUID, in ShoppingListInput) (*ShoppingListDetail, error) {
	u, err := finance.LoadUser(ctx, tx, me)
	if err != nil {
		return nil, err
	}
	var src *list
	mode := in.FromMode
	if in.FromListID != nil {
		if src, err = loadList(ctx, tx, *in.FromListID, mode == "carry_over"); err != nil {
			if apperr.From(err).Status == 404 {
				return nil, apperr.FieldError("body.from_list_id", "Choose a list you can open.")
			}
			return nil, err
		}
		if mode == "" {
			mode = "duplicate"
		}
		switch {
		case mode == "usuals" && !src.IsUsuals:
			return nil, apperr.Rule("not_a_usuals_list", "This list is not marked as usuals.", nil)
		case mode == "carry_over" && src.Status != StatusDone:
			return nil, apperr.Rule("list_not_done", "Finish the list before carrying its unticked items over.", map[string]string{"status": src.Status})
		case mode == "carry_over" && src.CarriedTo != nil:
			return nil, apperr.ConflictCode("already_carried_over", "This list's unticked items were already carried to a new list.",
				map[string]string{"list_id": src.CarriedTo.String()})
		}
	} else if mode != "" {
		return nil, apperr.FieldError("body.from_list_id", "Choose the list to copy.")
	}
	if in.KeepSharing && (src == nil || src.Owner != me) {
		return nil, apperr.FieldError("body.keep_sharing", "Only a list you own can be copied with its sharing.")
	}
	name := in.Name
	if strings.TrimSpace(name) == "" && src != nil {
		name = src.Name
	}
	if name, err = requiredText("body.name", name, 120, "Give the list a name."); err != nil {
		return nil, err
	}
	store, err := cleanText("body.store", in.Store, 120)
	if err != nil {
		return nil, err
	}
	planned, err := parseDay("body.planned_on", in.PlannedOn)
	if err != nil {
		return nil, err
	}
	cur := in.Currency
	if cur == "" {
		cur = u.BaseCurrency
	}
	budget, category := in.BudgetID, in.CategoryID
	if src != nil {
		// Typed estimates are amounts in the source's currency.
		if in.Currency != "" && in.Currency != src.Currency {
			return nil, apperr.FieldError("body.currency", "A copied list keeps its currency ("+src.Currency+").")
		}
		cur = src.Currency
		if store == nil {
			store = src.Store
		}
		if src.Owner == me {
			if budget == nil {
				budget = src.BudgetID
			}
			if category == nil {
				category = src.CategoryID
			}
		}
	}
	if !currency.Valid(cur) {
		return nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	if budget != nil {
		if err := checkBudget(ctx, tx, *budget); err != nil {
			if src != nil && in.BudgetID == nil {
				budget = nil // the source's budget is gone: copy without it
			} else {
				return nil, err
			}
		}
	}
	if category != nil {
		if err := checkCategory(ctx, tx, me, *category); err != nil {
			if src != nil && in.CategoryID == nil {
				category = nil
			} else {
				return nil, err
			}
		}
	}
	if err := checkListCap(ctx, tx, me); err != nil {
		return nil, err
	}
	id := uuid.New()
	var srcID *uuid.UUID
	var srcKind *string
	var group *uuid.UUID
	if src != nil {
		srcID, srcKind = &src.ID, &mode
		if in.KeepSharing && src.GroupID != nil {
			var member bool
			if err := tx.QueryRow(ctx, `select montra.is_group_member($1)`, *src.GroupID).Scan(&member); err != nil {
				return nil, err
			}
			if member {
				group = src.GroupID
			}
		}
	}
	if _, err := tx.Exec(ctx, `insert into shopping_lists (id, owner_user_id, name, store_name, planned_on, currency, budget_id, category_id,
		is_usuals, group_id, source_list_id, source_kind) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		id, me, name, store, planned, cur, budget, category, in.IsUsuals, group, srcID, srcKind); err != nil {
		return nil, err
	}
	copied := 0
	if src != nil {
		if copied, err = s.copyItems(ctx, tx, me, src, id, mode == "carry_over"); err != nil {
			return nil, err
		}
		if in.KeepSharing {
			if _, err := tx.Exec(ctx, `insert into shopping_list_members (list_id, user_id, added_by)
				select $1, m.user_id, $3 from shopping_list_members m where m.list_id = $2
				  and montra.are_connected($3, m.user_id) and not montra.is_blocked_between($3, m.user_id)`, id, src.ID, me); err != nil {
				return nil, err
			}
			if err := emitShared(ctx, tx, me, id, nil); err != nil {
				return nil, err
			}
		}
		if mode == "carry_over" {
			if _, err := tx.Exec(ctx, `update shopping_lists set carried_to_list_id = $2, version = version + 1 where id = $1`, src.ID, id); err != nil {
				return nil, err
			}
		}
	}
	changes := map[string]any{"currency": cur, "items": copied}
	if src != nil {
		changes["from_list_id"], changes["from_mode"] = src.ID, mode
	}
	if err := record(ctx, tx, me, me, id, "created", changes); err != nil {
		return nil, err
	}
	return s.detail(ctx, tx, me, id)
}

// copyItems copies a list's items onto a new list of the caller: unticked,
// without prices paid. A link to the caller's own product is kept (its
// estimate is read again); someone else's link is not, but its last price
// stays as a plain estimate.
func (s *Service) copyItems(ctx context.Context, tx pgx.Tx, me uuid.UUID, src *list, to uuid.UUID, untickedOnly bool) (int, error) {
	name, err := myName(ctx, tx, me)
	if err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `insert into shopping_list_items (list_id, name, quantity, unit, note, product_id, product_owner_user_id,
		estimate_minor, added_by, added_by_name, created_at)
		select $2, i.name, i.quantity, i.unit, i.note,
		  case when i.product_owner_user_id = $3 then i.product_id end, case when i.product_owner_user_id = $3 then i.product_owner_user_id end,
		  case when i.product_owner_user_id = $3 then i.estimate_minor else coalesce(i.estimate_minor, i.auto_estimate_minor) end,
		  $3, $4, now() + (row_number() over (order by i.created_at, i.id)) * interval '1 microsecond'
		from shopping_list_items i where i.list_id = $1 and ($5::boolean is false or i.ticked_at is null)
		order by i.created_at, i.id`, src.ID, to, me, name, untickedOnly)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// Get answers one list.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

// List answers the lists the caller owns or that are shared with them.
func (s *Service) List(ctx context.Context, f ShoppingListFilter) ([]ShoppingList, error) {
	out := []ShoppingList{}
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		where := ` and l.status in ('open','shopping')`
		switch f.Status {
		case "done":
			where = ` and l.status = 'done'`
		case "archived":
			where = ` and l.status = 'archived'`
		case "all":
			where = ``
		}
		switch f.Usuals {
		case "true":
			where += ` and l.is_usuals`
		case "false":
			where += ` and not l.is_usuals`
		}
		const candidates = ` from shopping_lists l where (l.owner_user_id = $1 or l.id in (select montra.shopping_lists_shared_with($1)))`
		// Bring my own last-price estimates up to date first, so the totals
		// are the ones the list page shows.
		var active []uuid.UUID
		rows, err := tx.Query(ctx, `select l.id`+candidates+` and l.status in ('open','shopping')`, me)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			active = append(active, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := s.refreshEstimates(ctx, tx, me, active); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `select `+listCols+`, (select g.name from groups g where g.id = l.group_id), t.*
			from shopping_lists l cross join lateral (`+totalsQ+`l.id) t
			where (l.owner_user_id = $1 or l.id in (select montra.shopping_lists_shared_with($1)))`+where+`
			order by array_position(array['shopping','open','done','archived'], l.status), l.planned_on nulls last, l.updated_at desc, l.id
			limit 500`, me)
		if err != nil {
			return err
		}
		type row struct {
			l      list
			group  *string
			totals ShoppingTotals
		}
		var all []row
		for rows.Next() {
			var r row
			var n, tn, noEst, tNoEst int
			var est, tSum int64
			if err := rows.Scan(append(r.l.dest(), &r.group, &n, &tn, &est, &noEst, &tSum, &tNoEst)...); err != nil {
				rows.Close()
				return err
			}
			r.totals = totalsFrom(r.l.Currency, n, tn, est, noEst, tSum, tNoEst)
			all = append(all, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range all {
			ps, err := people(ctx, tx, me, all[i].l.ID)
			if err != nil {
				return err
			}
			out = append(out, listDTO(&all[i].l, me, ps, all[i].group, all[i].totals))
		}
		return nil
	})
	return out, err
}

// Update changes a list's settings (the owner; versioned).
func (s *Service) Update(ctx context.Context, id uuid.UUID, p ShoppingListPatch) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := lockList(ctx, tx, id, p.Version)
		if err != nil {
			return err
		}
		if l.Owner != me {
			return errOwnerOnly()
		}
		if l.Status == StatusArchived {
			return errNotActive(l)
		}
		clear := map[string]bool{}
		for _, c := range p.Clear {
			clear[c] = true
		}
		if (clear["planned_on"] && p.PlannedOn != nil) || (clear["budget_id"] && p.BudgetID != nil) || (clear["category_id"] && p.CategoryID != nil) {
			return apperr.FieldError("body.clear", "Send a value or clear the field, not both.")
		}
		changed := map[string]any{}
		if p.Name != nil {
			if l.Name, err = requiredText("body.name", *p.Name, 120, "Give the list a name."); err != nil {
				return err
			}
			changed["name"] = true
		}
		if p.Store != nil {
			if l.Store, err = cleanText("body.store", *p.Store, 120); err != nil {
				return err
			}
			changed["store"] = true
		}
		if p.PlannedOn != nil {
			if l.PlannedOn, err = parseDay("body.planned_on", *p.PlannedOn); err != nil {
				return err
			}
			if l.PlannedOn == nil {
				return apperr.FieldError("body.planned_on", "Use the date format YYYY-MM-DD.")
			}
			changed["planned_on"] = true
		}
		if clear["planned_on"] {
			l.PlannedOn = nil
			changed["planned_on"] = true
		}
		if p.Currency != nil && *p.Currency != l.Currency {
			if !currency.Valid(*p.Currency) {
				return apperr.FieldError("body.currency", "Unsupported currency.")
			}
			var has bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from shopping_list_items where list_id = $1)`, l.ID).Scan(&has); err != nil {
				return err
			}
			if has {
				return apperr.Rule("currency_locked", "The currency can change only while the list has no items: estimates are amounts in it.",
					map[string]string{"currency": l.Currency})
			}
			l.Currency = *p.Currency
			changed["currency"] = l.Currency
		}
		if p.BudgetID != nil {
			if err := checkBudget(ctx, tx, *p.BudgetID); err != nil {
				return err
			}
			l.BudgetID = p.BudgetID
			changed["budget_id"] = true
		}
		if clear["budget_id"] {
			l.BudgetID = nil
			changed["budget_id"] = true
		}
		if p.CategoryID != nil {
			if err := checkCategory(ctx, tx, me, *p.CategoryID); err != nil {
				return err
			}
			l.CategoryID = p.CategoryID
			changed["category_id"] = true
		}
		if clear["category_id"] {
			l.CategoryID = nil
			changed["category_id"] = true
		}
		if p.IsUsuals != nil {
			l.IsUsuals = *p.IsUsuals
			changed["is_usuals"] = l.IsUsuals
		}
		if len(changed) > 0 {
			if _, err := tx.Exec(ctx, `update shopping_lists set name = $2, store_name = $3, planned_on = $4, currency = $5, budget_id = $6,
				category_id = $7, is_usuals = $8, version = version + 1 where id = $1`,
				l.ID, l.Name, l.Store, l.PlannedOn, l.Currency, l.BudgetID, l.CategoryID, l.IsUsuals); err != nil {
				return err
			}
			if err := record(ctx, tx, l.Owner, me, l.ID, "updated", changed); err != nil {
				return err
			}
		}
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

func errTransition(from, to string) error {
	return apperr.Rule("invalid_status_transition", "This list is "+from+".", map[string]string{"from": from, "to": to})
}

// SetStatus applies start, reopen, archive or restore (versioned).
//
//   - start: open → shopping (anyone on the list).
//   - reopen: shopping → open, or done → open when no purchase was recorded
//     (anyone on the list).
//   - archive: any state → archived (the owner).
//   - restore: archived → the state it was archived from (the owner).
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, action string, in ShoppingVersionInput) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := lockList(ctx, tx, id, in.Version)
		if err != nil {
			return err
		}
		from := l.Status
		switch action {
		case "start":
			if l.Status != StatusOpen {
				return errTransition(from, StatusShopping)
			}
			_, err = tx.Exec(ctx, `update shopping_lists set status = 'shopping', version = version + 1 where id = $1`, l.ID)
		case "reopen":
			switch {
			case l.Status == StatusShopping:
				_, err = tx.Exec(ctx, `update shopping_lists set status = 'open', version = version + 1 where id = $1`, l.ID)
			case l.Status == StatusDone && l.TransactionID == nil && l.GroupExpense == nil:
				// It counts as an open list of its owner again.
				if err := checkOwnerCap(ctx, tx, l.Owner); err != nil {
					return err
				}
				_, err = tx.Exec(ctx, `update shopping_lists set status = 'open', done_at = null, done_by = null, done_by_name = null,
					version = version + 1 where id = $1`, l.ID)
			case l.Status == StatusDone:
				return apperr.ConflictCode("purchase_recorded", "A purchase was recorded for this list. Duplicate it to shop again.", nil)
			default:
				return errTransition(from, StatusOpen)
			}
		case "archive":
			if l.Owner != me {
				return errOwnerOnly()
			}
			if l.Status == StatusArchived {
				return errTransition(from, StatusArchived)
			}
			_, err = tx.Exec(ctx, `update shopping_lists set status = 'archived', status_before_archive = $2, archived_at = now(),
				version = version + 1 where id = $1`, l.ID, l.Status)
		case "restore":
			if l.Owner != me {
				return errOwnerOnly()
			}
			if l.Status != StatusArchived || l.StatusBefore == nil {
				return errTransition(from, StatusOpen)
			}
			if *l.StatusBefore != StatusDone {
				if err := checkListCap(ctx, tx, me); err != nil {
					return err
				}
			}
			_, err = tx.Exec(ctx, `update shopping_lists set status = $2, status_before_archive = null, archived_at = null,
				version = version + 1 where id = $1`, l.ID, *l.StatusBefore)
		default:
			return apperr.NotFound("action")
		}
		if err != nil {
			return err
		}
		if err := record(ctx, tx, l.Owner, me, l.ID, action, map[string]any{"from": from}); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

// checkOwnerCap checks the open-lists cap of a list's owner when someone
// else reopens it. The count runs as the caller, so it only sees the
// owner's lists the caller can open: a best-effort bound, exact for the
// owner themselves.
func checkOwnerCap(ctx context.Context, tx pgx.Tx, owner uuid.UUID) error {
	return checkListCap(ctx, tx, owner)
}

// Delete removes a list for everyone (the owner). The recorded purchase,
// if any, is a transaction of its own and stays.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if l.Owner != me {
			return errOwnerOnly()
		}
		if _, err := tx.Exec(ctx, `delete from shopping_lists where id = $1`, l.ID); err != nil {
			return err
		}
		return record(ctx, tx, me, me, l.ID, "deleted", map[string]any{"status": l.Status})
	})
}
