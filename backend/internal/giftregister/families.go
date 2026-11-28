package giftregister

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
)

// GiftFamilyMember is one person listed under a family card.
type GiftFamilyMember struct {
	Name string  `json:"name" minLength:"1" maxLength:"80"`
	Note *string `json:"note,omitempty" maxLength:"200"`
}

// GiftFamilyRef identifies a family card.
type GiftFamilyRef struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status" enum:"active,archived"`
}

// GiftFamily is a private family / person card (never a Montra user).
type GiftFamily struct {
	ID           uuid.UUID          `json:"id"`
	RegisterID   uuid.UUID          `json:"register_id"`
	Name         string             `json:"name"`
	Relation     *string            `json:"relation,omitempty" enum:"close_family,relative,friend,colleague,neighbour,other"`
	City         *string            `json:"city,omitempty" doc:"A city label you typed"`
	Notes        *string            `json:"notes,omitempty"`
	Members      []GiftFamilyMember `json:"members"`
	Status       string             `json:"status" enum:"active,archived"`
	ArchivedAt   *time.Time         `json:"archived_at,omitempty"`
	GiftCount    int                `json:"gift_count" doc:"Gifts that count (voided ones are left out)"`
	LastGiftDate *string            `json:"last_gift_date,omitempty"`
	AddedBy      GiftAddedBy        `json:"added_by"`
	Version      int32              `json:"version"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

type familyRow struct {
	GiftFamily
	addedBy *uuid.UUID
	members []byte
	last    *time.Time
	stored  int // every gift with the family, voided ones included (they keep the card)
}

const familyCols = `f.id, f.register_id, f.name, f.relation, f.city, f.notes, f.members, f.status, f.archived_at, f.added_by_user_id, f.version,
	f.created_at, f.updated_at, (select count(*) from gifts g where g.family_id = f.id and g.voided_at is null),
	(select max(g.gift_date) from gifts g where g.family_id = f.id and g.voided_at is null),
	(select count(*) from gifts g where g.family_id = f.id)`

func scanFamily(row pgx.Row) (*familyRow, error) {
	var x familyRow
	if err := row.Scan(&x.ID, &x.RegisterID, &x.Name, &x.Relation, &x.City, &x.Notes, &x.members, &x.Status, &x.ArchivedAt, &x.addedBy,
		&x.Version, &x.CreatedAt, &x.UpdatedAt, &x.GiftCount, &x.last, &x.stored); err != nil {
		return nil, err
	}
	x.Members = []GiftFamilyMember{}
	if len(x.members) > 0 {
		_ = json.Unmarshal(x.members, &x.Members)
	}
	if x.last != nil {
		d := dateStr(*x.last)
		x.LastGiftDate = &d
	}
	return &x, nil
}

func (x *familyRow) dto(p *people) GiftFamily {
	f := x.GiftFamily
	f.AddedBy = p.addedBy(x.addedBy)
	return f
}

// loadFamily reads a family card the caller may see (404 otherwise) and its
// register.
func loadFamily(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*familyRow, *register, error) {
	q := `select ` + familyCols + ` from gift_families f where f.id = $1`
	if lock {
		q += ` for update of f`
	}
	x, err := scanFamily(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("family")
	}
	if err != nil {
		return nil, nil, err
	}
	r, err := loadRegister(ctx, tx, x.RegisterID, false)
	return x, r, err
}

// familyCount is the fair-use count of a register's cards.
const familyCountQ = `select count(*) from gift_families where register_id = $1`

// GiftFamilyInput creates a family card.
type GiftFamilyInput struct {
	RegisterID *uuid.UUID         `json:"register_id,omitempty" doc:"Default: your own register"`
	Name       string             `json:"name" minLength:"1" maxLength:"120"`
	Relation   string             `json:"relation,omitempty" enum:"close_family,relative,friend,colleague,neighbour,other,"`
	City       string             `json:"city,omitempty" maxLength:"80"`
	Notes      string             `json:"notes,omitempty" maxLength:"2000"`
	Members    []GiftFamilyMember `json:"members,omitempty" maxItems:"50"`
}

func cleanMembers(field string, in []GiftFamilyMember) ([]byte, error) {
	if len(in) > 50 {
		return nil, apperr.FieldError(field, "List up to 50 people.")
	}
	out := make([]GiftFamilyMember, 0, len(in))
	for i, m := range in {
		n := cleanText(m.Name, 80)
		if n == nil {
			return nil, apperr.FieldError(field+"["+strconv.Itoa(i)+"].name", "Enter a name.")
		}
		var note *string
		if m.Note != nil {
			note = cleanText(*m.Note, 200)
		}
		out = append(out, GiftFamilyMember{Name: *n, Note: note})
	}
	return json.Marshal(out)
}

// createFamily inserts a card (fair-use cap applies).
func createFamily(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, name string, rel, city, notes *string, members []byte) (uuid.UUID, error) {
	if err := caps.Check(ctx, tx, r.ID, "gift_families", familyCountQ, MaxFamilies); err != nil {
		return uuid.Nil, err
	}
	n := cleanText(name, 120)
	if n == nil {
		return uuid.Nil, apperr.FieldError("body.name", "Enter a name.")
	}
	if rel != nil && !validRelation(*rel) {
		return uuid.Nil, apperr.FieldError("body.relation", "Unknown relation.")
	}
	if members == nil {
		members = []byte("[]")
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into gift_families (id, register_id, name, relation, city, notes, members, added_by_user_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`, id, r.ID, *n, rel, city, notes, members, me); err != nil {
		return uuid.Nil, err
	}
	return id, record(ctx, tx, me, r, "gift_family", id, "created", nil)
}

// findOrCreateFamily picks the family a quick entry names: the given card,
// or the one active card with exactly that name (ignoring case), or a new
// card created on the fly.
func findOrCreateFamily(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, id *uuid.UUID, name, field string) (uuid.UUID, bool, error) {
	if id != nil && *id != uuid.Nil {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from gift_families where id = $1 and register_id = $2)`, *id, r.ID).Scan(&ok); err != nil {
			return uuid.Nil, false, err
		}
		if !ok {
			return uuid.Nil, false, apperr.FieldError(field+"family_id", "Choose a family from this register.")
		}
		return *id, false, nil
	}
	n := cleanText(name, 120)
	if n == nil {
		return uuid.Nil, false, apperr.FieldError(field+"family_name", "Choose a family or type a name.")
	}
	rows, err := tx.Query(ctx, `select id from gift_families where register_id = $1 and status = 'active' and lower(name) = lower($2) limit 2`, r.ID, *n)
	if err != nil {
		return uuid.Nil, false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return uuid.Nil, false, err
	}
	if len(ids) == 1 {
		return ids[0], false, nil
	}
	fid, err := createFamily(ctx, tx, me, r, *n, nil, nil, nil, nil)
	return fid, true, err
}

// CreateFamily adds a family card (idempotent per key).
func (s *Service) CreateFamily(ctx context.Context, key string, in GiftFamilyInput) (*GiftFamilyDetail, bool, error) {
	var out GiftFamilyDetail
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, in.RegisterID)
		if err != nil {
			return err
		}
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_family.create", in, func() (GiftFamilyDetail, error) {
			members, err := cleanMembers("body.members", in.Members)
			if err != nil {
				return GiftFamilyDetail{}, err
			}
			var rel *string
			if in.Relation != "" {
				rel = &in.Relation
			}
			id, err := createFamily(ctx, tx, me, r, in.Name, rel, cleanText(in.City, 80), cleanText(in.Notes, 2000), members)
			if err != nil {
				return GiftFamilyDetail{}, err
			}
			d, err := s.familyDetail(ctx, tx, me, id)
			if err != nil {
				return GiftFamilyDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &out, replayed, nil
}

// GiftHistoryEntry is one gift on a family's timeline.
type GiftHistoryEntry struct {
	GiftID     uuid.UUID      `json:"gift_id"`
	Direction  string         `json:"direction" enum:"given,received" doc:"given: you gave them; received: they gave you"`
	Kind       string         `json:"kind" enum:"cash,item"`
	Amount     apitypes.Money `json:"amount"`
	Estimated  bool           `json:"estimated" doc:"An item's estimated value (always labelled \"estimated\")"`
	ItemName   *string        `json:"item_name,omitempty"`
	Date       string         `json:"date"`
	EventID    *uuid.UUID     `json:"event_id,omitempty"`
	EventTitle *string        `json:"event_title,omitempty"`
	EventType  *string        `json:"event_type,omitempty" enum:"wedding,engagement,housewarming,birthday,festival,naming_ceremony,condolence,other"`
	EventSide  *string        `json:"event_side,omitempty" enum:"ours,theirs"`
}

// GiftSideTotals are totals of one direction in one currency.
type GiftSideTotals struct {
	Cash           apitypes.Money `json:"cash"`
	ItemsEstimated apitypes.Money `json:"items_estimated" doc:"Estimated value of items"`
	Count          int            `json:"count"`
}

// GiftTotals are reciprocity totals in one currency (never added across
// currencies).
type GiftTotals struct {
	Currency string         `json:"currency"`
	Given    GiftSideTotals `json:"given" doc:"What you gave them"`
	Received GiftSideTotals `json:"received" doc:"What they gave you"`
}

// GiftReciprocity is the history both ways with one family: a record, not
// money owed.
type GiftReciprocity struct {
	FamilyID   uuid.UUID          `json:"family_id"`
	FamilyName string             `json:"family_name"`
	Received   []GiftHistoryEntry `json:"received" doc:"What they gave you, newest first"`
	Given      []GiftHistoryEntry `json:"given" doc:"What you gave them, newest first"`
	Totals     []GiftTotals       `json:"totals" doc:"Per currency"`
	Notice     string             `json:"notice" doc:"\"This is a record, not money owed.\""`
	NoticeCode string             `json:"notice_code" enum:"record_not_money_owed"`
}

// history loads every gift with a family, newest first, as calculation
// input and as timeline entries.
func history(ctx context.Context, tx pgx.Tx, familyID uuid.UUID) ([]giftcalc.Gift, []GiftHistoryEntry, error) {
	rows, err := tx.Query(ctx, `select g.id, g.direction, g.kind, g.amount_minor, g.currency, g.item_name, g.gift_date, g.event_id, e.title, e.event_type, e.side, g.created_at
		from gifts g left join gift_events e on e.id = g.event_id where g.family_id = $1 and g.voided_at is null
		order by g.gift_date desc, g.created_at desc limit 2000`, familyID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var calc []giftcalc.Gift
	entries := []GiftHistoryEntry{}
	for rows.Next() {
		var e GiftHistoryEntry
		var amt int64
		var cur string
		var d, created time.Time
		if err := rows.Scan(&e.GiftID, &e.Direction, &e.Kind, &amt, &cur, &e.ItemName, &d, &e.EventID, &e.EventTitle, &e.EventType, &e.EventSide,
			&created); err != nil {
			return nil, nil, err
		}
		e.Amount, e.Date, e.Estimated = money(amt, cur), dateStr(d), e.Kind == giftcalc.Item
		title := ""
		if e.EventTitle != nil {
			title = *e.EventTitle
		}
		calc = append(calc, giftcalc.Gift{ID: e.GiftID.String(), Direction: e.Direction, Kind: e.Kind, AmountMinor: amt, Currency: cur, Date: d,
			Seq: created.UnixMicro(), EventTitle: title})
		entries = append(entries, e)
	}
	return calc, entries, rows.Err()
}

func reciprocity(ctx context.Context, tx pgx.Tx, familyID uuid.UUID, name string) (*GiftReciprocity, []giftcalc.Gift, error) {
	calc, entries, err := history(ctx, tx, familyID)
	if err != nil {
		return nil, nil, err
	}
	out := &GiftReciprocity{FamilyID: familyID, FamilyName: name, Received: []GiftHistoryEntry{}, Given: []GiftHistoryEntry{},
		Totals: []GiftTotals{}, Notice: Notice, NoticeCode: NoticeCode}
	for _, e := range entries {
		if e.Direction == giftcalc.Received {
			out.Received = append(out.Received, e)
		} else {
			out.Given = append(out.Given, e)
		}
	}
	tot, err := giftcalc.Reciprocity(calc)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range tot {
		out.Totals = append(out.Totals, GiftTotals{Currency: t.Currency,
			Given: GiftSideTotals{Cash: money(t.Given.CashMinor, t.Currency), ItemsEstimated: money(t.Given.ItemsEstimateMinor, t.Currency),
				Count: t.Given.Count},
			Received: GiftSideTotals{Cash: money(t.Received.CashMinor, t.Currency), ItemsEstimated: money(t.Received.ItemsEstimateMinor, t.Currency),
				Count: t.Received.Count}})
	}
	return out, calc, nil
}

// GiftFamilyDetail is a family card with its timeline both ways.
type GiftFamilyDetail struct {
	GiftFamily
	Reciprocity GiftReciprocity `json:"reciprocity"`
	Events      []GiftEvent     `json:"events" doc:"Events they host, newest first (up to 100)"`
	CanDelete   bool            `json:"can_delete" doc:"Only a card with no gifts (voided ones included: history is kept) can be deleted; otherwise archive it"`
}

func (s *Service) familyDetail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*GiftFamilyDetail, error) {
	x, r, err := loadFamily(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	rec, _, err := reciprocity(ctx, tx, id, x.Name)
	if err != nil {
		return nil, err
	}
	out := &GiftFamilyDetail{GiftFamily: x.dto(p), Reciprocity: *rec, CanDelete: x.stored == 0}
	t, _, err := today(ctx, tx, me, s.now())
	if err != nil {
		return nil, err
	}
	out.Events, err = s.queryEvents(ctx, tx, p, t, `e.host_family_id = $1 order by e.event_date desc, e.id desc limit 100`, id)
	return out, err
}

// GetFamily returns a family card with its reciprocity history.
func (s *Service) GetFamily(ctx context.Context, id uuid.UUID) (*GiftFamilyDetail, error) {
	var out *GiftFamilyDetail
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.familyDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

type familyCursor struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

// ListFamilies lists a register's cards by name (q matches the name, city
// or a member's name), a page at a time.
func (s *Service) ListFamilies(ctx context.Context, registerID *uuid.UUID, q, status, cursor string, limit int) ([]GiftFamily, string, error) {
	if limit <= 0 || limit > maxList {
		limit = 50
	}
	out := []GiftFamily{}
	next := ""
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, registerID)
		if err != nil {
			return err
		}
		p := newPeople(me, r)
		if err := p.load(ctx, tx); err != nil {
			return err
		}
		args := []any{r.ID, limit + 1}
		where := `f.register_id = $1`
		switch status {
		case "", "active":
			where += ` and f.status = 'active'`
		case "archived":
			where += ` and f.status = 'archived'`
		case "all":
		default:
			return apperr.FieldError("query.status", "Unknown status.")
		}
		if q = strings.TrimSpace(q); q != "" {
			args = append(args, "%"+likeEscape(q)+"%")
			n := len(args)
			where += fmt.Sprintf(` and (f.name ilike $%d escape '\' or f.city ilike $%d escape '\'
				or exists (select 1 from jsonb_array_elements(f.members) m where m->>'name' ilike $%d escape '\'))`, n, n, n)
		}
		if cursor != "" {
			var c familyCursor
			if err := httpx.DecodeCursor(cursor, &c); err != nil {
				return apperr.FieldError("query.cursor", "Invalid cursor.")
			}
			args = append(args, strings.ToLower(c.Name), c.ID)
			where += fmt.Sprintf(` and (lower(f.name), f.id) > ($%d, $%d)`, len(args)-1, len(args))
		}
		rows, err := tx.Query(ctx, `select `+familyCols+` from gift_families f where `+where+` order by lower(f.name), f.id limit $2`, args...)
		if err != nil {
			return err
		}
		var list []*familyRow
		for rows.Next() {
			x, err := scanFamily(rows)
			if err != nil {
				rows.Close()
				return err
			}
			list = append(list, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(list) > limit {
			last := list[limit-1]
			if next, err = httpx.EncodeCursor(familyCursor{Name: last.Name, ID: last.ID}); err != nil {
				return err
			}
			list = list[:limit]
		}
		for _, x := range list {
			out = append(out, x.dto(p))
		}
		return nil
	})
	return out, next, err
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// GiftFamilyPatch edits a card (only the fields sent change).
type GiftFamilyPatch struct {
	Version  int32               `json:"version"`
	Name     *string             `json:"name,omitempty" minLength:"1" maxLength:"120"`
	Relation *string             `json:"relation,omitempty" enum:"close_family,relative,friend,colleague,neighbour,other"`
	City     *string             `json:"city,omitempty" maxLength:"80"`
	Notes    *string             `json:"notes,omitempty" maxLength:"2000"`
	Members  *[]GiftFamilyMember `json:"members,omitempty" maxItems:"50" doc:"Replaces the list"`
	Clear    []string            `json:"clear,omitempty" enum:"relation,city,notes" maxItems:"3"`
}

// lockFamily loads a card for a change and checks its version.
func lockFamily(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32) (*familyRow, *register, error) {
	x, r, err := loadFamily(ctx, tx, id, true)
	if err != nil {
		return nil, nil, err
	}
	if version != x.Version {
		return nil, nil, apperr.VersionConflict()
	}
	return x, r, nil
}

// UpdateFamily edits a card.
func (s *Service) UpdateFamily(ctx context.Context, id uuid.UUID, p GiftFamilyPatch) (*GiftFamilyDetail, error) {
	var out *GiftFamilyDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := lockFamily(ctx, tx, id, p.Version)
		if err != nil {
			return err
		}
		clear := clearSet(p.Clear)
		name, rel, city, notes, members := &x.Name, x.Relation, x.City, x.Notes, x.members
		if p.Name != nil {
			if name = cleanText(*p.Name, 120); name == nil {
				return apperr.FieldError("body.name", "Enter a name.")
			}
		}
		if p.Relation != nil {
			if !validRelation(*p.Relation) {
				return apperr.FieldError("body.relation", "Unknown relation.")
			}
			rel = p.Relation
		}
		if p.City != nil {
			city = cleanText(*p.City, 80)
		}
		if p.Notes != nil {
			notes = cleanText(*p.Notes, 2000)
		}
		if p.Members != nil {
			if members, err = cleanMembers("body.members", *p.Members); err != nil {
				return err
			}
		}
		for f, sent := range map[string]bool{"relation": p.Relation != nil, "city": p.City != nil, "notes": p.Notes != nil} {
			if clear[f] && sent {
				return apperr.FieldError("body.clear", "A field cannot be both sent and cleared: "+f+".")
			}
		}
		if clear["relation"] {
			rel = nil
		}
		if clear["city"] {
			city = nil
		}
		if clear["notes"] {
			notes = nil
		}
		if _, err := tx.Exec(ctx, `update gift_families set name = $2, relation = $3, city = $4, notes = $5, members = $6, version = version + 1
			where id = $1`, id, *name, rel, city, notes, members); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_family", id, "updated", nil); err != nil {
			return err
		}
		out, err = s.familyDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// SetFamilyArchived archives or restores a card. An archived card keeps its
// history and is left out of the family list and quick entry.
func (s *Service) SetFamilyArchived(ctx context.Context, id uuid.UUID, version int32, archived bool) (*GiftFamilyDetail, error) {
	var out *GiftFamilyDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := lockFamily(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if (x.Status == "archived") != archived {
			status, action := "active", "unarchived"
			var at *time.Time
			if archived {
				n := s.now()
				status, action, at = "archived", "archived", &n
			}
			if _, err := tx.Exec(ctx, `update gift_families set status = $2, archived_at = $3, version = version + 1 where id = $1`, id, status, at); err != nil {
				return err
			}
			if err := record(ctx, tx, me, r, "gift_family", id, action, nil); err != nil {
				return err
			}
		}
		out, err = s.familyDetail(ctx, tx, me, id)
		return err
	})
	return out, err
}

// DeleteFamily deletes a card that has no gifts (409 family_has_gifts
// otherwise: archive it instead). Events it hosted keep their history
// without a host.
func (s *Service) DeleteFamily(ctx context.Context, id uuid.UUID, version int32) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := lockFamily(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if x.stored > 0 {
			return apperr.ConflictCode("family_has_gifts", "This family has gifts recorded. Archive the card instead.",
				map[string]string{"gift_count": strconv.Itoa(x.stored)})
		}
		if _, err := tx.Exec(ctx, `update gift_events set host_family_id = null, version = version + 1 where host_family_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from gift_families where id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, me, r, "gift_family", id, "deleted", nil)
	})
}
