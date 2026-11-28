package quickadd

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
)

// QuickAddPinsInput replaces the whole pinned list.
type QuickAddPinsInput struct {
	PinsVersion int32       `json:"pins_version" doc:"The version the screen showed"`
	TemplateIDs []uuid.UUID `json:"template_ids" maxItems:"100" doc:"The favourites in order (at most 8, each once); templates left out are unpinned"`
}

// QuickAddPinVersionInput carries the pinned list's version for pin and unpin.
type QuickAddPinVersionInput struct {
	PinsVersion int32 `json:"pins_version" doc:"The version the screen showed"`
}

// closePinGaps renumbers the favourites 1..n in their current order. The
// unique constraint on (user_id, pinned_position) is deferred, so the
// positions may pass through each other inside the transaction.
func closePinGaps(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `update quick_add_templates t set pinned_position = x.rn
		from (select id, row_number() over (order by pinned_position, id) as rn from quick_add_templates
		      where user_id = $1 and pinned_position is not null) x
		where t.id = x.id and t.pinned_position <> x.rn`, uid)
	return err
}

// changePins runs one edit of the pinned list: it takes the list's lock,
// refuses a stale version (409 VERSION_CONFLICT), applies fn, bumps the
// version and answers the whole list. Two competing edits are decided one
// after the other, so exactly one of them wins.
func (s *Service) changePins(ctx context.Context, version int32, id *uuid.UUID, fn func(tx pgx.Tx, uid uuid.UUID) (changed bool, err error)) (*QuickAddTemplateList, error) {
	return write(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplateList, error) {
		current, err := lockPins(ctx, tx, uid)
		if err != nil {
			return QuickAddTemplateList{}, err
		}
		// Not yours (or gone) answers 404 before anything about versions.
		if id != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from quick_add_templates where id = $1 and user_id = $2)`, *id, uid).Scan(&ok); err != nil {
				return QuickAddTemplateList{}, err
			}
			if !ok {
				return QuickAddTemplateList{}, apperr.NotFound("template")
			}
		}
		if version != current {
			return QuickAddTemplateList{}, apperr.VersionConflict()
		}
		changed, err := fn(tx, uid)
		if err != nil {
			return QuickAddTemplateList{}, err
		}
		if changed {
			if err := bumpPins(ctx, tx, uid); err != nil {
				return QuickAddTemplateList{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "quick_add_pins", EntityID: id,
				Action: "updated"}); err != nil {
				return QuickAddTemplateList{}, err
			}
		}
		return listAll(ctx, tx, uid, "")
	})
}

// SetPins replaces the pinned list: pin, unpin and reorder in one edit.
func (s *Service) SetPins(ctx context.Context, in QuickAddPinsInput) (*QuickAddTemplateList, error) {
	ids := in.TemplateIDs
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, apperr.FieldError("body.template_ids", "List each template once.")
		}
	}
	if len(ids) > MaxPins {
		return nil, pinLimit()
	}
	return s.changePins(ctx, in.PinsVersion, nil, func(tx pgx.Tx, uid uuid.UUID) (bool, error) {
		if len(ids) > 0 {
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from quick_add_templates where user_id = $1 and id = any($2)`, uid, ids).Scan(&n); err != nil {
				return false, err
			}
			if n != len(ids) {
				return false, apperr.NotFound("template")
			}
		}
		if ids == nil {
			ids = []uuid.UUID{}
		}
		if _, err := tx.Exec(ctx, `update quick_add_templates set pinned_position = null
			where user_id = $1 and pinned_position is not null and id <> all($2)`, uid, ids); err != nil {
			return false, err
		}
		_, err := tx.Exec(ctx, `update quick_add_templates t set pinned_position = x.pos
			from unnest($2::uuid[]) with ordinality as x(id, pos)
			where t.id = x.id and t.user_id = $1 and t.pinned_position is distinct from x.pos`, uid, ids)
		return true, err
	})
}

// Pin adds a template at the end of the favourites.
func (s *Service) Pin(ctx context.Context, id uuid.UUID, in QuickAddPinVersionInput) (*QuickAddTemplateList, error) {
	return s.changePins(ctx, in.PinsVersion, &id, func(tx pgx.Tx, uid uuid.UUID) (bool, error) {
		var pinned int32
		var already bool
		if err := tx.QueryRow(ctx, `select count(*), coalesce(bool_or(id = $2), false) from quick_add_templates
			where user_id = $1 and pinned_position is not null`, uid, id).Scan(&pinned, &already); err != nil {
			return false, err
		}
		if already {
			return false, nil
		}
		if pinned >= MaxPins {
			return false, pinLimit()
		}
		_, err := tx.Exec(ctx, `update quick_add_templates set pinned_position = $3 where id = $1 and user_id = $2`, id, uid, pinned+1)
		return true, err
	})
}

// Unpin removes a template from the favourites; the ones after it move up.
func (s *Service) Unpin(ctx context.Context, id uuid.UUID, in QuickAddPinVersionInput) (*QuickAddTemplateList, error) {
	return s.changePins(ctx, in.PinsVersion, &id, func(tx pgx.Tx, uid uuid.UUID) (bool, error) {
		tag, err := tx.Exec(ctx, `update quick_add_templates set pinned_position = null
			where id = $1 and user_id = $2 and pinned_position is not null`, id, uid)
		if err != nil || tag.RowsAffected() == 0 {
			return false, err
		}
		return true, closePinGaps(ctx, tx, uid)
	})
}
