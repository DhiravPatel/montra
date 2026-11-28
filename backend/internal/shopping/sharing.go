package shopping

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
)

// Sharing (docs/WAVE4_FEATURES.md §4): the owner shares a list with
// friends one by one, or with one group whose current members then have
// access. Members add, change and tick items; only the owner manages who
// is on the list. Access ends in the same request for someone who is
// removed or leaves, and at once for someone who is unfriended, blocked or
// leaves the group (the database decides on every read). Their past ticks
// keep the name label.

// ShoppingGroupInput shares a list with a group.
type ShoppingGroupInput struct {
	GroupID uuid.UUID `json:"group_id" doc:"A group you are in"`
}

// ownedList locks a list the caller owns (404 when they cannot open it,
// list_owner_only when they are only a member).
func ownedList(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*list, error) {
	l, err := loadList(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if l.Owner != me {
		return nil, errOwnerOnly()
	}
	if l.Status == StatusArchived {
		return nil, errNotActive(l)
	}
	return l, nil
}

// AddMember shares the list with one friend (the owner). Adding someone
// who is already on it changes nothing, so a retry is safe.
func (s *Service) AddMember(ctx context.Context, listID, userID uuid.UUID) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := ownedList(ctx, tx, me, listID)
		if err != nil {
			return err
		}
		var friends, already bool
		var n int
		if err := tx.QueryRow(ctx, `select $1::uuid <> $2::uuid and montra.are_connected($1::uuid, $2::uuid)
			and not montra.is_blocked_between($1::uuid, $2::uuid),
			exists (select 1 from shopping_list_members where list_id = $3 and user_id = $2::uuid),
			(select count(*) from shopping_list_members where list_id = $3)`, me, userID, l.ID).Scan(&friends, &already, &n); err != nil {
			return err
		}
		if !friends {
			return apperr.Rule("member_must_be_friend", "Choose one of your friends.", nil)
		}
		if !already {
			if n >= caps.ShoppingListMembers {
				return apperr.Rule("record_limit_reached", "A list can be shared with up to 50 friends.",
					map[string]string{"resource": "shopping_list_members", "limit": "50"})
			}
			if _, err := tx.Exec(ctx, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, l.ID, userID, me); err != nil {
				return err
			}
			if err := emitShared(ctx, tx, me, l.ID, &userID); err != nil {
				return err
			}
			if err := record(ctx, tx, me, me, l.ID, "member_added", map[string]any{"user_id": userID}); err != nil {
				return err
			}
		}
		out, err = s.detail(ctx, tx, me, l.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

// RemoveMember removes a friend from the list (the owner), or lets a
// member leave (their own ID). Access ends in this request. Removing
// someone who is not on the list changes nothing.
func (s *Service) RemoveMember(ctx context.Context, listID, userID uuid.UUID) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, listID, true)
		if err != nil {
			return err
		}
		if l.Owner != me && userID != me {
			return errOwnerOnly()
		}
		if userID == l.Owner {
			return apperr.Rule("owner_cannot_leave", "The owner cannot leave their own list. Delete or archive it instead.", nil)
		}
		tag, err := tx.Exec(ctx, `delete from shopping_list_members where list_id = $1 and user_id = $2`, l.ID, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		// Their Price Book links go with them; the last price stays as a
		// plain estimate (unless the group still gives them access).
		if _, err := tx.Exec(ctx, `update shopping_list_items i set product_id = null, product_owner_user_id = null,
			estimate_minor = coalesce(i.estimate_minor, i.auto_estimate_minor), auto_estimate_minor = null, auto_price_on = null,
			auto_detail = null, auto_reason = null
			where i.list_id = $1 and i.product_owner_user_id = $2 and not montra.shopping_list_access($1, $2)`, l.ID, userID); err != nil {
			return err
		}
		action := "member_removed"
		if userID == me {
			action = "member_left"
		}
		return record(ctx, tx, l.Owner, me, l.ID, action, map[string]any{"user_id": userID})
	})
}

// ShareWithGroup shares the list with one group the owner is in: its
// current members can open it for as long as they are members.
func (s *Service) ShareWithGroup(ctx context.Context, listID uuid.UUID, in ShoppingGroupInput) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := ownedList(ctx, tx, me, listID)
		if err != nil {
			return err
		}
		if l.GroupID == nil || *l.GroupID != in.GroupID {
			var member bool
			if err := tx.QueryRow(ctx, `select montra.is_group_member($1)`, in.GroupID).Scan(&member); err != nil {
				return err
			}
			if !member {
				return apperr.FieldError("body.group_id", "Choose one of your groups.")
			}
			if _, err := tx.Exec(ctx, `update shopping_lists set group_id = $2, version = version + 1 where id = $1`, l.ID, in.GroupID); err != nil {
				return err
			}
			if err := emitShared(ctx, tx, me, l.ID, nil); err != nil {
				return err
			}
			if err := record(ctx, tx, me, me, l.ID, "shared_with_group", map[string]any{"group_id": in.GroupID}); err != nil {
				return err
			}
		}
		out, err = s.detail(ctx, tx, me, l.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

// UnshareGroup stops sharing the list with its group (the owner).
func (s *Service) UnshareGroup(ctx context.Context, listID uuid.UUID) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := ownedList(ctx, tx, me, listID)
		if err != nil {
			return err
		}
		if l.GroupID != nil {
			if _, err := tx.Exec(ctx, `update shopping_lists set group_id = null, version = version + 1 where id = $1`, l.ID); err != nil {
				return err
			}
			if err := record(ctx, tx, me, me, l.ID, "unshared_from_group", map[string]any{"group_id": *l.GroupID}); err != nil {
				return err
			}
		}
		out, err = s.detail(ctx, tx, me, l.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}
