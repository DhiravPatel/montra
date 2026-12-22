package groups

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/split"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// MaxSplitPresets is the fair-use cap on split presets per group.
const MaxSplitPresets = 20

// SplitPresetMemberInput is one person in a saved split.
type SplitPresetMemberInput struct {
	UserID uuid.UUID `json:"user_id" doc:"A current member of the group"`
	Value  string    `json:"value" maxLength:"10" doc:"percentage: a percent with up to 2 decimals (the values add up to exactly 100); shares: a whole-number weight from 1 to 1000000"`
}

// SplitPresetInput creates a split preset.
type SplitPresetInput struct {
	Name        string                   `json:"name" minLength:"1" maxLength:"60"`
	SplitMethod string                   `json:"split_method" enum:"percentage,shares"`
	Members     []SplitPresetMemberInput `json:"members" minItems:"1" maxItems:"100" doc:"In display order; each person once"`
}

// SplitPresetUpdate changes a split preset (only the fields sent).
type SplitPresetUpdate struct {
	Name        *string                  `json:"name,omitempty" minLength:"1" maxLength:"60"`
	SplitMethod *string                  `json:"split_method,omitempty" enum:"percentage,shares" doc:"Send with members"`
	Members     []SplitPresetMemberInput `json:"members,omitempty" minItems:"1" maxItems:"100" doc:"Replaces the whole list"`
	Version     int32                    `json:"version" minimum:"1"`
}

// SplitPresetMemberDTO is one person in a saved split.
type SplitPresetMemberDTO struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Value       string    `json:"value" doc:"percentage: \"33.33\"; shares: \"2\" (the form of SplitPresetMemberInput.value)"`
	Active      bool      `json:"active" doc:"Still a member of the group"`
}

// SplitPresetDTO is a saved way to split a group expense.
type SplitPresetDTO struct {
	ID             uuid.UUID              `json:"id"`
	GroupID        uuid.UUID              `json:"group_id"`
	Name           string                 `json:"name"`
	SplitMethod    string                 `json:"split_method" enum:"percentage,shares"`
	Members        []SplitPresetMemberDTO `json:"members"`
	Usable         bool                   `json:"usable" doc:"It can fill in an expense as saved: every person in a percentage split is still a member (a shares split needs one)"`
	UnusableReason *string                `json:"unusable_reason,omitempty" enum:"member_left" doc:"Why usable is false: someone in it left the group or deleted their account (edit the preset)"`
	CreatedBy      *uuid.UUID             `json:"created_by,omitempty" doc:"Absent when its creator deleted their account"`
	CanManage      bool                   `json:"can_manage" doc:"You may edit and delete it: its creator or a group admin"`
	Version        int32                  `json:"version"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type presetMember struct {
	user  uuid.UUID
	value int64
}

// checkPresetMembers validates the people and values of a preset against
// the group's current members: percentages add up to exactly 100.00 %.
func checkPresetMembers(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, method string, in []SplitPresetMemberInput) ([]presetMember, error) {
	if len(in) == 0 {
		return nil, apperr.FieldError("body.members", "Add the people in the split.")
	}
	out := make([]presetMember, len(in))
	seen := map[uuid.UUID]bool{}
	ids := make([]uuid.UUID, len(in))
	var total int64
	for i, m := range in {
		field := fmt.Sprintf("body.members[%d].value", i)
		if seen[m.UserID] {
			return nil, apperr.FieldError(fmt.Sprintf("body.members[%d].user_id", i), "Each person can be in the split once.")
		}
		seen[m.UserID] = true
		v := strings.TrimSpace(m.Value)
		var n int64
		switch method {
		case "percentage":
			bp, err := split.ParsePercent(v)
			if err != nil || bp <= 0 || bp > 10000 {
				return nil, apperr.FieldError(field, "Enter a percentage above 0 with up to 2 decimals.")
			}
			n = bp
		default:
			w, err := strconv.ParseInt(v, 10, 64)
			if err != nil || w < 1 || w > 1_000_000 {
				return nil, apperr.FieldError(field, "Enter a whole-number share from 1 to 1000000.")
			}
			n = w
		}
		out[i], ids[i] = presetMember{user: m.UserID, value: n}, m.UserID
		total += n
	}
	if method == "percentage" && total != 10000 {
		return nil, apperr.Rule("percentages_must_total_100", "The percentages must add up to exactly 100.",
			map[string]string{"total": split.FormatBP(total)})
	}
	var active int
	if err := tx.QueryRow(ctx, `select count(*) from group_members where group_id = $1 and status = 'active' and user_id = any($2)`,
		groupID, ids).Scan(&active); err != nil {
		return nil, err
	}
	if active != len(ids) {
		return nil, apperr.FieldError("body.members", "Everyone in the split must be a current member of the group.")
	}
	return out, nil
}

func writePresetMembers(ctx context.Context, tx pgx.Tx, groupID, presetID uuid.UUID, members []presetMember) error {
	if _, err := tx.Exec(ctx, `delete from group_split_preset_members where preset_id = $1`, presetID); err != nil {
		return err
	}
	for i, m := range members {
		if _, err := tx.Exec(ctx, `insert into group_split_preset_members (preset_id, group_id, user_id, value, position) values ($1,$2,$3,$4,$5)`,
			presetID, groupID, m.user, m.value, i+1); err != nil {
			return err
		}
	}
	return nil
}

// presetDTOs lists a group's presets (one when id is set), by name.
func presetDTOs(ctx context.Context, tx pgx.Tx, me uuid.UUID, role string, groupID uuid.UUID, id *uuid.UUID) ([]SplitPresetDTO, error) {
	rows, err := tx.Query(ctx, `select p.id, p.name, p.split_method, p.created_by, p.version, p.created_at, p.updated_at,
		  coalesce((select jsonb_agg(jsonb_build_object('user_id', m.user_id, 'value', m.value,
		      'name', coalesce((select mp.display_name from montra.minimal_profile(m.user_id) mp), 'Montra user'),
		      'active', exists (select 1 from group_members gm where gm.group_id = p.group_id and gm.user_id = m.user_id and gm.status = 'active'))
		    order by m.position) from group_split_preset_members m where m.preset_id = p.id), '[]'::jsonb)
		from group_split_presets p where p.group_id = $1 and ($2::uuid is null or p.id = $2)
		order by lower(p.name), p.id`, groupID, id)
	if err != nil {
		return nil, err
	}
	type rawMember struct {
		UserID uuid.UUID `json:"user_id"`
		Value  int64     `json:"value"`
		Name   string    `json:"name"`
		Active bool      `json:"active"`
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SplitPresetDTO, error) {
		var d SplitPresetDTO
		var members []rawMember
		if err := r.Scan(&d.ID, &d.Name, &d.SplitMethod, &d.CreatedBy, &d.Version, &d.CreatedAt, &d.UpdatedAt, &members); err != nil {
			return d, err
		}
		d.GroupID = groupID
		d.Members = make([]SplitPresetMemberDTO, len(members))
		var total int64
		allActive, anyActive := true, false
		for i, m := range members {
			v := strconv.FormatInt(m.Value, 10)
			if d.SplitMethod == "percentage" {
				v = split.FormatBP(m.Value)
			}
			d.Members[i] = SplitPresetMemberDTO{UserID: m.UserID, DisplayName: m.Name, Value: v, Active: m.Active}
			total += m.Value
			allActive, anyActive = allActive && m.Active, anyActive || m.Active
		}
		// A deleted account removes its row, so a percentage split may no
		// longer add up even when everyone left in it is still a member.
		d.Usable = anyActive && (d.SplitMethod == "shares" || (allActive && total == 10000))
		if !d.Usable {
			reason := "member_left"
			d.UnusableReason = &reason
		}
		d.CanManage = role == "owner" || role == "admin" || (d.CreatedBy != nil && *d.CreatedBy == me)
		return d, nil
	})
	if out == nil {
		out = []SplitPresetDTO{}
	}
	return out, err
}

// ListSplitPresets lists a group's split presets (any member).
func (s *Service) ListSplitPresets(ctx context.Context, groupID uuid.UUID) ([]SplitPresetDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out []SplitPresetDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		role, _, err := requireMember(ctx, tx, groupID)
		if err != nil {
			return err
		}
		out, err = presetDTOs(ctx, tx, uid, role, groupID, nil)
		return err
	})
	return out, database.MapError(err)
}

func presetNameTaken(err error) error {
	if database.IsUniqueViolation(err, "group_split_presets_name_key") {
		return apperr.FieldError("body.name", "This group already has a split with this name.")
	}
	return err
}

// CreateSplitPreset saves a split for the group (any member; idempotent).
func (s *Service) CreateSplitPreset(ctx context.Context, key string, groupID uuid.UUID, in SplitPresetInput) (*SplitPresetDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out SplitPresetDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "group.split_preset.create", struct {
			G  uuid.UUID
			In SplitPresetInput
		}{groupID, in}, func() (SplitPresetDTO, error) {
			role, g, err := requireMember(ctx, tx, groupID)
			if err != nil {
				return SplitPresetDTO{}, err
			}
			if err := requireActive(g); err != nil {
				return SplitPresetDTO{}, err
			}
			// Serializes creates in the group so the cap holds under concurrency.
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('group_split_presets:' || $1::text, 0))`, groupID); err != nil {
				return SplitPresetDTO{}, err
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from group_split_presets where group_id = $1`, groupID).Scan(&n); err != nil {
				return SplitPresetDTO{}, err
			}
			if n >= MaxSplitPresets {
				return SplitPresetDTO{}, apperr.Rule("record_limit_reached",
					fmt.Sprintf("This group has the most saved splits allowed (%d); delete one first.", MaxSplitPresets),
					map[string]string{"limit": strconv.Itoa(MaxSplitPresets)})
			}
			if strings.TrimSpace(in.Name) == "" {
				return SplitPresetDTO{}, apperr.FieldError("body.name", "Name the split.")
			}
			members, err := checkPresetMembers(ctx, tx, groupID, in.SplitMethod, in.Members)
			if err != nil {
				return SplitPresetDTO{}, err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into group_split_presets (id, group_id, created_by, name, split_method) values ($1,$2,$3,$4,$5)`,
				id, groupID, uid, strings.TrimSpace(in.Name), in.SplitMethod); err != nil {
				return SplitPresetDTO{}, presetNameTaken(err)
			}
			if err := writePresetMembers(ctx, tx, groupID, id, members); err != nil {
				return SplitPresetDTO{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &groupID, EntityType: "group_split_preset",
				EntityID: &id, Action: "created", Changes: map[string]any{"split_method": in.SplitMethod, "members": len(members)}}); err != nil {
				return SplitPresetDTO{}, err
			}
			list, err := presetDTOs(ctx, tx, uid, role, groupID, &id)
			if err != nil {
				return SplitPresetDTO{}, err
			}
			return list[0], nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// managePreset authorizes a change: the preset's creator or a group admin.
// Anyone else in the group gets 403; outside the group, 404.
func managePreset(ctx context.Context, tx pgx.Tx, uid, groupID, presetID uuid.UUID, version int32) (string, *GroupDTO, string, error) {
	role, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return "", nil, "", err
	}
	var createdBy *uuid.UUID
	var method string
	var current int32
	if err := tx.QueryRow(ctx, `select created_by, split_method, version from group_split_presets where id = $1 and group_id = $2`,
		presetID, groupID).Scan(&createdBy, &method, &current); err != nil {
		if database.IsNoRows(err) {
			return "", nil, "", apperr.NotFound("split preset")
		}
		return "", nil, "", err
	}
	if role == "member" && (createdBy == nil || *createdBy != uid) {
		return "", nil, "", apperr.Forbidden()
	}
	// Locked only after authorization: RLS limits row locks to its managers.
	if err := tx.QueryRow(ctx, `select version from group_split_presets where id = $1 for update`, presetID).Scan(&current); err != nil {
		return "", nil, "", err
	}
	if current != version {
		return "", nil, "", apperr.VersionConflict()
	}
	return role, g, method, nil
}

// UpdateSplitPreset renames a preset or replaces its split (versioned).
func (s *Service) UpdateSplitPreset(ctx context.Context, groupID, presetID uuid.UUID, in SplitPresetUpdate) (*SplitPresetDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, apperr.FieldError("body.name", "Name the split.")
	}
	if in.SplitMethod != nil && in.Members == nil {
		return nil, apperr.FieldError("body.members", "Send the people in the split with a new split method.")
	}
	var out *SplitPresetDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		role, g, method, err := managePreset(ctx, tx, uid, groupID, presetID, in.Version)
		if err != nil {
			return err
		}
		if err := requireActive(g); err != nil {
			return err
		}
		changes := map[string]any{}
		if in.SplitMethod != nil {
			method = *in.SplitMethod
			changes["split_method"] = method
		}
		if in.Members != nil {
			members, err := checkPresetMembers(ctx, tx, groupID, method, in.Members)
			if err != nil {
				return err
			}
			if err := writePresetMembers(ctx, tx, groupID, presetID, members); err != nil {
				return err
			}
			changes["members"] = len(members)
		}
		if in.Name != nil {
			changes["name"] = true
		}
		if _, err := tx.Exec(ctx, `update group_split_presets set name = coalesce($2, name), split_method = $3, version = version + 1 where id = $1`,
			presetID, trimmedOrNil(in.Name), method); err != nil {
			return presetNameTaken(err)
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &groupID, EntityType: "group_split_preset",
			EntityID: &presetID, Action: "updated", Changes: changes}); err != nil {
			return err
		}
		list, err := presetDTOs(ctx, tx, uid, role, groupID, &presetID)
		if err != nil {
			return err
		}
		out = &list[0]
		return nil
	})
	return out, database.MapError(err)
}

// DeleteSplitPreset deletes a preset (versioned). Expenses split with it
// keep their shares: a preset only ever filled in a form.
func (s *Service) DeleteSplitPreset(ctx context.Context, groupID, presetID uuid.UUID, version int32) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, _, _, err := managePreset(ctx, tx, uid, groupID, presetID, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from group_split_presets where id = $1`, presetID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &groupID, EntityType: "group_split_preset",
			EntityID: &presetID, Action: "deleted"})
	})
	return database.MapError(err)
}

func trimmedOrNil(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}
