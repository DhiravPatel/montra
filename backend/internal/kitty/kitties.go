package kitty

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/currency"
	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/finance"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KittyMemberInput is one member and their pledge.
type KittyMemberInput struct {
	UserID uuid.UUID `json:"user_id"`
	Amount string    `json:"amount,omitempty" doc:"custom: this member's pledge in the kitty currency (0 allowed)"`
	Shares int32     `json:"shares,omitempty" minimum:"0" maximum:"1000" doc:"shares: this member's weight (default 1)"`
}

// KittyPledgeInput says who is in the kitty and what each should put in.
type KittyPledgeInput struct {
	Method    string             `json:"pledge_method,omitempty" enum:"equal,custom,shares" doc:"Default equal"`
	Total     string             `json:"pledge_total,omitempty" doc:"equal or shares: the total to split (remainder minor units go to the first members listed)"`
	PerPerson string             `json:"pledge_per_person,omitempty" doc:"equal: each member's pledge (instead of a total)"`
	Members   []KittyMemberInput `json:"members,omitempty" maxItems:"100" doc:"Default: every active member of the group, equal pledges. The holder is always included"`
}

// KittyInput creates a kitty.
type KittyInput struct {
	Name         string     `json:"name" minLength:"1" maxLength:"60" doc:"Cleaned with the text-safety rules used for group names (422 detail codes required, too_long, invalid_characters, contains_secret)"`
	Currency     string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the group currency. A kitty never holds two currencies"`
	HolderUserID *uuid.UUID `json:"holder_user_id,omitempty" doc:"Default: you. Someone else must accept holding before collecting starts"`
	KittyPledgeInput
	AlertLevel           string `json:"alert_level,omitempty" doc:"Low-balance alert when cash on hand drops below this"`
	CloseRule            string `json:"close_rule,omitempty" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate" doc:"Default return_by_usage; changeable until closing starts"`
	UnexplainedTreatment string `json:"unexplained_treatment,omitempty" enum:"holder_absorbs,split_equally" doc:"Default holder_absorbs"`
	TopUpBasis           string `json:"top_up_basis,omitempty" enum:"pledge_method,spend_so_far" doc:"How top-up requests are split (default pledge_method)"`
	Repeat               string `json:"repeat,omitempty" enum:"none,monthly" doc:"monthly: each calendar month is a period, closed automatically"`
	RepeatLeftover       string `json:"repeat_leftover,omitempty" enum:"carry_over,return" doc:"Repeating kitties: carry leftover into the next period (default) or return it"`
	Start                bool   `json:"start,omitempty" doc:"Start collecting now (when the holder is someone else, as soon as they accept)"`
}

// KittyPatch edits a kitty (versioned).
type KittyPatch struct {
	Version              int32             `json:"version"`
	Name                 *string           `json:"name,omitempty" maxLength:"60"`
	AlertLevel           *string           `json:"alert_level,omitempty" doc:"Empty string removes the alert"`
	CloseRule            *string           `json:"close_rule,omitempty" enum:"return_by_usage,return_equally,return_by_contribution,roll_over,donate"`
	UnexplainedTreatment *string           `json:"unexplained_treatment,omitempty" enum:"holder_absorbs,split_equally"`
	TopUpBasis           *string           `json:"top_up_basis,omitempty" enum:"pledge_method,spend_so_far"`
	RepeatLeftover       *string           `json:"repeat_leftover,omitempty" enum:"carry_over,return"`
	HolderUserID         *uuid.UUID        `json:"holder_user_id,omitempty" doc:"Draft only: the new holder must accept"`
	Pledges              *KittyPledgeInput `json:"pledges,omitempty" doc:"Draft only: replaces the members and their pledges"`
}

// KittyVersionInput carries the version for a state change.
type KittyVersionInput struct {
	Version int32 `json:"version"`
}

// KittyAddMemberInput adds a group member to a kitty.
type KittyAddMemberInput struct {
	Version int32     `json:"version"`
	UserID  uuid.UUID `json:"user_id"`
	Pledge  string    `json:"pledge,omitempty" doc:"Their initial pledge (default 0)"`
	Shares  int32     `json:"shares,omitempty" minimum:"0" maximum:"1000"`
}

// KittyAccountInput sets the holder's account for "Held for others".
type KittyAccountInput struct {
	AccountID *uuid.UUID `json:"account_id,omitempty" doc:"One of your accounts in the kitty currency; null clears it"`
}

func oneOf(field, v, def string, allowed ...string) (string, error) {
	if v == "" {
		return def, nil
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", apperr.FieldError(field, "Choose one of: "+strings.Join(allowed, ", ")+".")
}

var closeRules = []string{dk.RuleByUsage, dk.RuleEqually, dk.RuleByContribution, dk.RuleRollOver, dk.RuleDonate}

// activeGroupMembers lists the group's active members.
func activeGroupMembers(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (map[uuid.UUID]bool, []uuid.UUID, error) {
	rows, err := tx.Query(ctx, `select user_id from group_members where group_id = $1 and status = 'active' order by joined_at, user_id`, groupID)
	if err != nil {
		return nil, nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, nil, err
	}
	set := map[uuid.UUID]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return set, ids, nil
}

type pledgeLine struct {
	user   uuid.UUID
	amount int64
	shares *int32
}

// pledges validates members and works out each initial pledge exactly.
func pledges(ctx context.Context, tx pgx.Tx, groupID, holder uuid.UUID, cur string, in KittyPledgeInput) (string, []pledgeLine, error) {
	method, err := oneOf("body.pledge_method", in.Method, "equal", "equal", "custom", "shares")
	if err != nil {
		return "", nil, err
	}
	active, all, err := activeGroupMembers(ctx, tx, groupID)
	if err != nil {
		return "", nil, err
	}
	ms := in.Members
	if len(ms) == 0 {
		for _, id := range all {
			ms = append(ms, KittyMemberInput{UserID: id})
		}
	}
	if len(ms) > maxMembers {
		return "", nil, apperr.FieldError("body.members", "A kitty can have up to 100 members.")
	}
	seen := map[uuid.UUID]bool{}
	hasHolder := false
	for i, m := range ms {
		f := "body.members[" + strconv.Itoa(i) + "].user_id"
		if !active[m.UserID] {
			return "", nil, apperr.FieldError(f, "Members must be active members of the group.")
		}
		if seen[m.UserID] {
			return "", nil, apperr.FieldError(f, "Each member can appear once.")
		}
		seen[m.UserID] = true
		hasHolder = hasHolder || m.UserID == holder
	}
	if !hasHolder {
		ms = append(ms, KittyMemberInput{UserID: holder})
	}
	out := make([]pledgeLine, len(ms))
	for i, m := range ms {
		out[i].user = m.UserID
	}
	switch method {
	case "equal":
		switch {
		case in.PerPerson != "":
			pp, err := finance.ParseAmount("body.pledge_per_person", in.PerPerson, cur)
			if err != nil {
				return "", nil, err
			}
			for i := range out {
				out[i].amount = pp
			}
		case in.Total != "":
			total, err := finance.ParseAmount("body.pledge_total", in.Total, cur)
			if err != nil {
				return "", nil, err
			}
			ws := make([]int64, len(out))
			for i := range ws {
				ws[i] = 1
			}
			parts, err := dk.ByWeights(total, ws)
			if err != nil {
				return "", nil, apperr.FieldError("body.pledge_total", "The total is out of range.")
			}
			for i := range out {
				out[i].amount = parts[i]
			}
		default:
			return "", nil, apperr.FieldError("body.pledge_total", "Enter the total or the amount per person.")
		}
	case "custom":
		for i, m := range ms {
			if m.Amount == "" {
				if m.UserID == holder && !hasHolder {
					continue // added automatically, pledges nothing
				}
				return "", nil, apperr.FieldError("body.members["+strconv.Itoa(i)+"].amount", "Enter this member's pledge.")
			}
			a, err := parseAmountZero("body.members["+strconv.Itoa(i)+"].amount", m.Amount, cur)
			if err != nil {
				return "", nil, err
			}
			out[i].amount = a
		}
	case "shares":
		total, err := finance.ParseAmount("body.pledge_total", in.Total, cur)
		if err != nil {
			return "", nil, err
		}
		ws := make([]int64, len(out))
		for i, m := range ms {
			w := m.Shares
			if w == 0 && (m.UserID != holder || hasHolder) {
				w = 1
			}
			sh := w
			out[i].shares = &sh
			ws[i] = int64(w)
		}
		parts, err := dk.ByWeights(total, ws)
		if err != nil {
			return "", nil, apperr.FieldError("body.members", "Give at least one member a share.")
		}
		for i := range out {
			out[i].amount = parts[i]
			if *out[i].shares == 0 {
				out[i].shares = nil
			}
		}
	}
	return method, out, nil
}

func parseAmountZero(field, s, cur string) (int64, error) {
	if strings.TrimSpace(s) == "0" {
		return 0, nil
	}
	return finance.ParseAmount(field, s, cur)
}

func writeMembers(ctx context.Context, tx pgx.Tx, k *kittyRow, lines []pledgeLine) error {
	for _, q := range []string{`delete from kitty_pledges where kitty_id = $1 and kind = 'initial'`, `delete from kitty_members where kitty_id = $1`} {
		if _, err := tx.Exec(ctx, q, k.ID); err != nil {
			return err
		}
	}
	for _, p := range lines {
		if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id, pledge_shares) values ($1,$2,$3,$4)`, k.ID, k.GroupID, p.user,
			p.shares); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into kitty_pledges (kitty_id, group_id, user_id, kind, amount_minor) values ($1,$2,$3,'initial',$4)`,
			k.ID, k.GroupID, p.user, p.amount); err != nil {
			return err
		}
	}
	return nil
}

func lastOfMonth(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
}

// Create starts a kitty in a group (idempotent).
func (s *Service) Create(ctx context.Context, key string, groupID uuid.UUID, in KittyInput) (*KittyDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out KittyDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "kitty.create", struct {
			Group uuid.UUID
			In    KittyInput
		}{groupID, in}, func() (KittyDetailDTO, error) {
			id, err := s.create(ctx, tx, me, groupID, in)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, me, groupID uuid.UUID, in KittyInput) (uuid.UUID, error) {
	g, err := s.Groups.MemberInTx(ctx, tx, groupID)
	if err != nil {
		return uuid.Nil, err
	}
	if !g.Active {
		return uuid.Nil, apperr.ConflictCode("group_archived", "This group is archived; restore it to make changes.", nil)
	}
	if g.Role == "member" && !g.AllowMemberInvites {
		return uuid.Nil, apperr.Forbidden()
	}
	name, err := cleanName("body.name", in.Name, 60)
	if err != nil {
		return uuid.Nil, err
	}
	cur := in.Currency
	if cur == "" {
		cur = g.Currency
	}
	if !currency.Selectable(cur) {
		return uuid.Nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	holder := me
	if in.HolderUserID != nil {
		holder = *in.HolderUserID
	}
	active, _, err := activeGroupMembers(ctx, tx, groupID)
	if err != nil {
		return uuid.Nil, err
	}
	if !active[holder] {
		return uuid.Nil, apperr.FieldError("body.holder_user_id", "The holder must be an active member of the group.")
	}
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from kitties where group_id = $1 and state in ('draft','collecting','active','closing')`, groupID).Scan(&open); err != nil {
		return uuid.Nil, err
	}
	if open >= maxOpenPerGroup {
		return uuid.Nil, apperr.Rule("record_limit_reached", "This group has the most open kitties allowed (20); close one first.", map[string]string{"limit": "20"})
	}
	method, lines, err := pledges(ctx, tx, groupID, holder, cur, in.KittyPledgeInput)
	if err != nil {
		return uuid.Nil, err
	}
	var alert *int64
	if in.AlertLevel != "" {
		a, err := finance.ParseAmount("body.alert_level", in.AlertLevel, cur)
		if err != nil {
			return uuid.Nil, err
		}
		alert = &a
	}
	rule, err := oneOf("body.close_rule", in.CloseRule, dk.RuleByUsage, closeRules...)
	if err != nil {
		return uuid.Nil, err
	}
	treat, err := oneOf("body.unexplained_treatment", in.UnexplainedTreatment, "holder_absorbs", "holder_absorbs", "split_equally")
	if err != nil {
		return uuid.Nil, err
	}
	basis, err := oneOf("body.top_up_basis", in.TopUpBasis, "pledge_method", "pledge_method", "spend_so_far")
	if err != nil {
		return uuid.Nil, err
	}
	repeat, err := oneOf("body.repeat", in.Repeat, "none", "none", "monthly")
	if err != nil {
		return uuid.Nil, err
	}
	leftover, err := oneOf("body.repeat_leftover", in.RepeatLeftover, "carry_over", "carry_over", "return")
	if err != nil {
		return uuid.Nil, err
	}
	var ps, pe *time.Time
	if repeat == "monthly" {
		t := s.today(g.Timezone)
		end := lastOfMonth(t)
		ps, pe = &t, &end
	}
	id := uuid.New()
	var accepted *time.Time
	if holder == me {
		now := s.now()
		accepted = &now
	}
	if _, err := tx.Exec(ctx, `insert into kitties (id, group_id, created_by, name, currency, holder_user_id, holder_accepted_at, pledge_method,
		alert_level_minor, close_rule, unexplained_treatment, top_up_basis, repeat, repeat_leftover, period_start, period_end)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, groupID, me, name, cur, holder, accepted, method, alert, rule, treat,
		basis, repeat, leftover, ps, pe); err != nil {
		return uuid.Nil, err
	}
	k, err := loadKitty(ctx, tx, id, true)
	if err != nil {
		return uuid.Nil, err
	}
	if err := writeMembers(ctx, tx, k, lines); err != nil {
		return uuid.Nil, err
	}
	if err := event(ctx, tx, k, &me, "created", nil, nil, nil, map[string]any{"pledge_method": method, "close_rule": rule}); err != nil {
		return uuid.Nil, err
	}
	if err := record(ctx, tx, &me, k, "kitty", id, "created", map[string]any{"currency": cur, "holder": holder}); err != nil {
		return uuid.Nil, err
	}
	if holder != me {
		if err := event(ctx, tx, k, &me, "holder_asked", &holder, nil, nil, nil); err != nil {
			return uuid.Nil, err
		}
		if err := notify(ctx, tx, k, &me, NoticeAskedToHold, []uuid.UUID{holder}); err != nil {
			return uuid.Nil, err
		}
	}
	if in.Start {
		if err := s.start(ctx, tx, me, k); err != nil {
			return uuid.Nil, err
		}
	}
	return id, nil
}

// start moves a draft to collecting once the holder accepted, or records
// the request until they do.
func (s *Service) start(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow) error {
	active, _, err := activeGroupMembers(ctx, tx, k.GroupID)
	if err != nil {
		return err
	}
	if !active[k.Holder] {
		return apperr.FieldError("body.holder_user_id", "The holder left the group; choose another holder.")
	}
	if k.HolderAcceptedAt == nil {
		k.StartRequested = true
		_, err := tx.Exec(ctx, `update kitties set start_requested = true where id = $1`, k.ID)
		return err
	}
	return s.startCollecting(ctx, tx, &me, k)
}

func (s *Service) startCollecting(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k *kittyRow) error {
	if _, err := tx.Exec(ctx, `update kitties set state = 'collecting', start_requested = false, started_at = now() where id = $1`, k.ID); err != nil {
		return err
	}
	k.State = StateCollecting
	if err := event(ctx, tx, k, by, "collecting_started", nil, nil, nil, nil); err != nil {
		return err
	}
	if err := groups.LogKittyActivityInTx(ctx, tx, k.GroupID, by, groups.KittyActivityStarted, k.ID, k.Name, ""); err != nil {
		return err
	}
	ms, err := memberIDs(ctx, tx, k)
	if err != nil {
		return err
	}
	return notify(ctx, tx, k, by, NoticeAdded, ms)
}

// mutate runs a versioned change on a kitty and returns the new detail.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, fn func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error) (*KittyDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *KittyDetailDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		k, a, err := s.access(ctx, tx, me, id, true)
		if err != nil {
			return err
		}
		if err := fn(tx, me, k, a); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

// Update edits a kitty's settings (creator, holder or admins).
func (s *Service) Update(ctx context.Context, id uuid.UUID, in KittyPatch) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder && !a.Admin && !a.Creator {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if k.final() || k.State == StateClosing {
			return errState(k.State)
		}
		changes := map[string]any{}
		if in.Name != nil {
			n, err := cleanName("body.name", *in.Name, 60)
			if err != nil {
				return err
			}
			k.Name, changes["name"] = n, true
		}
		if in.AlertLevel != nil {
			if *in.AlertLevel == "" {
				k.AlertLevel = nil
			} else {
				v, err := finance.ParseAmount("body.alert_level", *in.AlertLevel, k.Currency)
				if err != nil {
					return err
				}
				k.AlertLevel = &v
			}
			changes["alert_level"] = true
		}
		set := func(field string, dst *string, v *string, allowed ...string) error {
			if v == nil {
				return nil
			}
			x, err := oneOf(field, *v, *dst, allowed...)
			if err != nil {
				return err
			}
			*dst, changes[strings.TrimPrefix(field, "body.")] = x, x
			return nil
		}
		if err := set("body.close_rule", &k.CloseRule, in.CloseRule, closeRules...); err != nil {
			return err
		}
		if err := set("body.unexplained_treatment", &k.UnexplainedTreatment, in.UnexplainedTreatment, "holder_absorbs", "split_equally"); err != nil {
			return err
		}
		if err := set("body.top_up_basis", &k.TopUpBasis, in.TopUpBasis, "pledge_method", "spend_so_far"); err != nil {
			return err
		}
		if err := set("body.repeat_leftover", &k.RepeatLeftover, in.RepeatLeftover, "carry_over", "return"); err != nil {
			return err
		}
		if in.HolderUserID != nil && *in.HolderUserID != k.Holder {
			if k.State != StateDraft {
				return apperr.FieldError("body.holder_user_id", "After collecting starts, hand the kitty over instead.")
			}
			active, _, err := activeGroupMembers(ctx, tx, k.GroupID)
			if err != nil {
				return err
			}
			if !active[*in.HolderUserID] {
				return apperr.FieldError("body.holder_user_id", "The holder must be an active member of the group.")
			}
			k.Holder = *in.HolderUserID
			k.HolderAcceptedAt, k.HolderDeclinedAt = nil, nil
			if k.Holder == me {
				now := s.now()
				k.HolderAcceptedAt = &now
			}
			changes["holder"] = k.Holder
			if _, err := tx.Exec(ctx, `update kitties set holder_user_id = $2, holder_accepted_at = $3, holder_declined_at = null where id = $1`, k.ID,
				k.Holder, k.HolderAcceptedAt); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id) values ($1,$2,$3) on conflict do nothing`, k.ID, k.GroupID,
				k.Holder); err != nil {
				return err
			}
			if k.Holder != me {
				h := k.Holder
				if err := event(ctx, tx, k, &me, "holder_asked", &h, nil, nil, nil); err != nil {
					return err
				}
				if err := notify(ctx, tx, k, &me, NoticeAskedToHold, []uuid.UUID{h}); err != nil {
					return err
				}
			}
		}
		if in.Pledges != nil {
			if k.State != StateDraft {
				return apperr.FieldError("body.pledges", "Pledges are set before collecting starts; request a top-up instead.")
			}
			method, lines, err := pledges(ctx, tx, k.GroupID, k.Holder, k.Currency, *in.Pledges)
			if err != nil {
				return err
			}
			k.PledgeMethod, changes["pledges"] = method, true
			if err := writeMembers(ctx, tx, k, lines); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update kitties set name = $2, alert_level_minor = $3, close_rule = $4, unexplained_treatment = $5, top_up_basis = $6,
			repeat_leftover = $7, pledge_method = $8, version = version + 1 where id = $1`, k.ID, k.Name, k.AlertLevel, k.CloseRule, k.UnexplainedTreatment,
			k.TopUpBasis, k.RepeatLeftover, k.PledgeMethod); err != nil {
			return err
		}
		if err := event(ctx, tx, k, &me, "settings_updated", nil, nil, nil, changes); err != nil {
			return err
		}
		if err := record(ctx, tx, &me, k, "kitty", k.ID, "updated", changes); err != nil {
			return err
		}
		if k.AlertLevel != nil || k.LowAlertedAt != nil {
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			return checkLowBalance(ctx, tx, k, l.cash, &me)
		}
		return nil
	})
}

// Start starts collecting (creator, holder or admins).
func (s *Service) Start(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Creator && !a.Holder && !a.Admin {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if k.State != StateDraft {
			return errState(k.State)
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		return s.start(ctx, tx, me, k)
	})
}

// AcceptHolding is the holder agreeing to hold the money.
func (s *Service) AcceptHolding(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if k.State != StateDraft || k.HolderAcceptedAt != nil {
			return errState(k.State)
		}
		now := s.now()
		k.HolderAcceptedAt = &now
		if _, err := tx.Exec(ctx, `update kitties set holder_accepted_at = $2, holder_declined_at = null, version = version + 1 where id = $1`, k.ID, now); err != nil {
			return err
		}
		if err := event(ctx, tx, k, &me, "holder_accepted", &me, nil, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, &me, k, "kitty", k.ID, "holder_accepted", nil); err != nil {
			return err
		}
		if k.StartRequested {
			return s.startCollecting(ctx, tx, &me, k)
		}
		return nil
	})
}

// DeclineHolding is the holder refusing; the kitty stays a draft until
// someone else is chosen.
func (s *Service) DeclineHolding(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *KittyDetailDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		k, a, err := s.access(ctx, tx, me, id, true)
		if err != nil {
			return err
		}
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder {
			return apperr.Forbidden()
		}
		if k.State != StateDraft || k.HolderAcceptedAt != nil {
			return errState(k.State)
		}
		if _, err := tx.Exec(ctx, `update kitties set holder_declined_at = now(), start_requested = false, version = version + 1 where id = $1`, k.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, k, &me, "holder_declined", &me, nil, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, &me, k, "kitty", k.ID, "holder_declined", nil); err != nil {
			return err
		}
		// A declined draft stays visible to its holder until it changes.
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

// StartSpending moves a collecting kitty to active without an expense.
func (s *Service) StartSpending(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder && !a.Admin {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if k.State != StateCollecting {
			return errState(k.State)
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		return activate(ctx, tx, &me, k)
	})
}

func activate(ctx context.Context, tx pgx.Tx, by *uuid.UUID, k *kittyRow) error {
	if k.State != StateCollecting {
		return nil
	}
	if _, err := tx.Exec(ctx, `update kitties set state = 'active', active_at = now() where id = $1`, k.ID); err != nil {
		return err
	}
	k.State = StateActive
	return event(ctx, tx, k, by, "spending_started", nil, nil, nil, nil)
}

// Cancel cancels a kitty with no confirmed contribution and no expense.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID, in KittyVersionInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Creator && !a.Holder && !a.Admin {
			return apperr.Forbidden()
		}
		if k.State != StateDraft && !k.open() {
			return errState(k.State)
		}
		var used bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_contributions where kitty_id = $1 and status = 'confirmed')
			or exists (select 1 from kitty_expenses ke join group_expenses e on e.id = ke.expense_id and e.payer_kitty_id = ke.kitty_id
				where ke.kitty_id = $1 and e.status <> 'deleted') or exists (select 1 from kitty_entries where kitty_id = $1)`, k.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return apperr.Rule("kitty_in_use", "A kitty with confirmed contributions or expenses can't be cancelled; close it instead.", nil)
		}
		if _, err := tx.Exec(ctx, `update kitty_contributions set status = 'voided', voided_by = $2, voided_at = now(), void_reason = 'Kitty cancelled',
			version = version + 1 where kitty_id = $1 and status in ('reported','disputed')`, k.ID, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update kitty_handovers set status = 'cancelled', decided_at = now(), version = version + 1
			where kitty_id = $1 and status = 'pending'`, k.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update kitties set state = 'cancelled', cancelled_at = now(), version = version + 1 where id = $1`, k.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, k, &me, "cancelled", nil, nil, nil, nil); err != nil {
			return err
		}
		return record(ctx, tx, &me, k, "kitty", k.ID, "cancelled", nil)
	})
}

// AddMember adds an active group member to a kitty (late joiners).
func (s *Service) AddMember(ctx context.Context, id uuid.UUID, in KittyAddMemberInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := checkVersion(k, in.Version); err != nil {
			return err
		}
		if !a.Holder && !a.Admin && !a.Creator {
			return apperr.Forbidden()
		}
		if err := requireGroupActive(a); err != nil {
			return err
		}
		if k.State != StateDraft && !k.open() {
			return errState(k.State)
		}
		active, _, err := activeGroupMembers(ctx, tx, k.GroupID)
		if err != nil {
			return err
		}
		if !active[in.UserID] {
			return apperr.FieldError("body.user_id", "Choose an active member of the group.")
		}
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_members where kitty_id = $1 and user_id = $2)`, k.ID, in.UserID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return apperr.FieldError("body.user_id", "They are already in this kitty.")
		}
		var pledge int64
		if in.Pledge != "" {
			if pledge, err = parseAmountZero("body.pledge", in.Pledge, k.Currency); err != nil {
				return err
			}
		}
		var shares *int32
		if in.Shares > 0 {
			shares = &in.Shares
		}
		if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id, pledge_shares) values ($1,$2,$3,$4)`, k.ID, k.GroupID, in.UserID,
			shares); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into kitty_pledges (kitty_id, group_id, user_id, kind, amount_minor) values ($1,$2,$3,'initial',$4)`, k.ID,
			k.GroupID, in.UserID, pledge); err != nil {
			return err
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		uid := in.UserID
		if err := event(ctx, tx, k, &me, "member_added", &uid, nil, &pledge, nil); err != nil {
			return err
		}
		if k.open() {
			return notify(ctx, tx, k, &me, NoticeAdded, []uuid.UUID{uid})
		}
		return nil
	})
}

// SetHolderAccount chooses (or clears) the account where the holder keeps
// the kitty's money.
func (s *Service) SetHolderAccount(ctx context.Context, id uuid.UUID, in KittyAccountInput) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if !a.Holder {
			return apperr.Forbidden()
		}
		if k.final() {
			return errState(k.State)
		}
		if in.AccountID == nil {
			_, err := tx.Exec(ctx, `delete from kitty_holder_accounts where kitty_id = $1 and user_id = $2`, k.ID, me)
			return err
		}
		cur, err := finance.AccountCurrencyInTx(ctx, tx, me, *in.AccountID, "body.account_id")
		if err != nil {
			return err
		}
		if cur != k.Currency {
			return apperr.FieldError("body.account_id", "Choose an account in "+k.Currency+".")
		}
		_, err = tx.Exec(ctx, `insert into kitty_holder_accounts (kitty_id, user_id, account_id) values ($1,$2,$3)
			on conflict (kitty_id, user_id) do update set account_id = excluded.account_id`, k.ID, me, *in.AccountID)
		return err
	})
}
