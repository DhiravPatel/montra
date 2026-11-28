package shopping

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The data export (docs/WAVE4_FEATURES.md §4 R5). The owner's export holds
// their lists with every item, who they are shared with and the purchase
// link. A member's export holds the lists shared with them under "shared
// with me": the list and its items as they see them, without anyone else's
// Price Book links or transaction. Account deletion removes the owner's
// lists for everyone and removes the person from other people's lists.

// itemExport renders one item for uid: links and price points only when
// they are uid's own.
const itemExport = `jsonb_build_object('id', i.id, 'name', i.name, 'quantity', i.quantity, 'unit', i.unit, 'note', i.note,
	'estimate_minor', i.estimate_minor, 'last_price_estimate_minor', i.auto_estimate_minor, 'last_price_date', i.auto_price_on,
	'ticked_at', i.ticked_at, 'ticked_by_me', i.ticked_by = $1, 'ticked_by_name', i.ticked_by_name,
	'added_by_me', i.added_by = $1, 'added_by_name', i.added_by_name, 'paid_minor', i.paid_minor,
	'product_id', case when i.product_owner_user_id = $1 then i.product_id end,
	'price_point_id', case when i.product_owner_user_id = $1 then i.price_point_id end,
	'created_at', i.created_at, 'updated_at', i.updated_at)`

const itemsExport = `coalesce((select jsonb_agg(` + itemExport + ` order by i.created_at, i.id) from shopping_list_items i
	where i.list_id = l.id), '[]'::jsonb)`

func exportRows(ctx context.Context, tx pgx.Tx, q string, uid uuid.UUID) ([]json.RawMessage, error) {
	rows, err := tx.Query(ctx, q, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(b))
	}
	return out, rows.Err()
}

// ExportOwnInTx is the "shopping_lists" section: the lists uid owns.
func ExportOwnInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
	return exportRows(ctx, tx, `select to_jsonb(l) - 'transaction_id'
		|| jsonb_build_object('transaction_id', case when l.done_by = $1 then l.transaction_id end,
		  'member_user_ids', coalesce((select jsonb_agg(m.user_id order by m.created_at) from shopping_list_members m where m.list_id = l.id), '[]'::jsonb),
		  'items', `+itemsExport+`)
		from shopping_lists l where l.owner_user_id = $1 order by l.created_at, l.id`, uid)
}

// ExportSharedInTx is the "shopping_lists_shared_with_me" section: lists
// of other people that uid can open now.
func ExportSharedInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
	return exportRows(ctx, tx, `select jsonb_build_object('shared_with_me', true, 'id', l.id, 'name', l.name, 'store_name', l.store_name,
		  'planned_on', l.planned_on, 'currency', l.currency, 'status', l.status, 'is_usuals', l.is_usuals, 'group_id', l.group_id,
		  'done_at', l.done_at, 'done_by_me', l.done_by = $1, 'transaction_id', case when l.done_by = $1 then l.transaction_id end,
		  'group_expense_id', l.group_expense_id, 'created_at', l.created_at, 'updated_at', l.updated_at, 'items', `+itemsExport+`)
		from shopping_lists l where l.id in (select montra.shopping_lists_shared_with($1)) order by l.created_at, l.id`, uid)
}

// ExportNoticesInTx is the "shopping_list_change_notices" section: when
// uid was last told that a shared list changed.
func ExportNoticesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
	return exportRows(ctx, tx, `select to_jsonb(n) from shopping_list_change_notices n where n.user_id = $1 order by n.notified_at`, uid)
}

// DeleteForAccountInTx is Shopping Lists' part of account deletion, run in
// a system transaction: uid's own lists go for everyone (items, members
// and notices cascade); uid is removed from other people's lists, their
// Price Book links there are dropped (the last price stays as a plain
// estimate), and their ticks and additions lose the name label.
func DeleteForAccountInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	for _, q := range []string{
		`delete from shopping_lists where owner_user_id = $1`,
		`delete from shopping_list_members where user_id = $1`,
		`delete from shopping_list_change_notices where user_id = $1`,
		`update shopping_list_items set product_id = null, product_owner_user_id = null,
			estimate_minor = coalesce(estimate_minor, auto_estimate_minor), auto_estimate_minor = null, auto_price_on = null,
			auto_detail = null, auto_reason = null where product_owner_user_id = $1`,
		`update shopping_list_items set ticked_by = null, ticked_by_name = null where ticked_by = $1`,
		`update shopping_list_items set added_by = null, added_by_name = null where added_by = $1`,
		`update shopping_lists set done_by = null, done_by_name = null, transaction_id = null where done_by = $1`,
		`update shopping_list_members set added_by = null where added_by = $1`,
	} {
		if _, err := tx.Exec(ctx, q, uid); err != nil {
			return err
		}
	}
	return nil
}
