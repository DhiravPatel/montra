package moneymap

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// MaxEntries bounds one map (fair use, the same for everyone).
const MaxEntries = 500

// MoneyMapEntry is one entry: typed by the person, or pulled from a live
// Montra record (Live) with the person's own fields on top.
type MoneyMapEntry struct {
	ID         uuid.UUID      `json:"id"`
	Section    string         `json:"section" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people"`
	SourceType *string        `json:"source_type,omitempty" enum:"account,bill,subscription,recurring_rule,owned_item"`
	SourceID   *uuid.UUID     `json:"source_id,omitempty"`
	Fields     MoneyMapFields `json:"fields"`
	Live       *MoneyMapLive  `json:"live,omitempty" doc:"The pulled record as it is now"`
	Version    int32          `json:"version"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// MoneyMapSection is one section with its entries.
type MoneyMapSection struct {
	Key       string          `json:"key" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
	Relevant  bool            `json:"relevant"`
	Filled    bool            `json:"filled"`
	Entries   []MoneyMapEntry `json:"entries"`
	Automatic []MoneyMapLive  `json:"automatic" doc:"Included automatically and kept live: policies that have not ended (insurance), active holdings (investments), open IOUs owed to you (owed_to_me), and open loans and IOUs you owe (liabilities)"`
	Version   int32           `json:"version" doc:"The map's version"`
}

// MoneyMapEntryInput adds an entry. Send fields for a typed entry, or
// source_type + source_id to pull a Montra record (with optional fields
// such as a nominee, a decision or a note).
type MoneyMapEntryInput struct {
	Section    string         `json:"section" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people"`
	SourceType string         `json:"source_type,omitempty" enum:"account,bill,subscription,recurring_rule,owned_item," doc:"Pull this kind of record"`
	SourceID   *uuid.UUID     `json:"source_id,omitempty" doc:"The record to pull (yours, 404 otherwise)"`
	Fields     MoneyMapFields `json:"fields"`
}

// MoneyMapEntryPatch replaces an entry's fields.
type MoneyMapEntryPatch struct {
	Version int32          `json:"version" minimum:"1"`
	Fields  MoneyMapFields `json:"fields"`
}

type entryRow struct {
	MoneyMapEntry
	ct  []byte
	kid string
}

func (s *Service) loadEntries(ctx context.Context, tx pgx.Tx, uid uuid.UUID, section string) ([]MoneyMapEntry, error) {
	q := `select id, section, source_type, source_id, content_ciphertext, content_key_id, version, created_at, updated_at
		from money_map_entries where user_id = $1`
	args := []any{uid}
	if section != "" {
		q += ` and section = $2`
		args = append(args, section)
	}
	rows, err := tx.Query(ctx, q+` order by section, position, created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	var list []entryRow
	for rows.Next() {
		var e entryRow
		if err := rows.Scan(&e.ID, &e.Section, &e.SourceType, &e.SourceID, &e.ct, &e.kid, &e.Version, &e.CreatedAt, &e.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var keys []sourceKey
	for _, e := range list {
		if e.SourceID != nil {
			keys = append(keys, sourceKey{*e.SourceType, *e.SourceID})
		}
	}
	live, err := liveRecords(ctx, tx, uid, keys)
	if err != nil {
		return nil, err
	}
	out := make([]MoneyMapEntry, 0, len(list))
	for _, e := range list {
		if err := s.open("entry", e.ID, e.ct, e.kid, &e.Fields); err != nil {
			return nil, apperr.Internal(err)
		}
		if e.SourceID != nil {
			l := live[sourceKey{*e.SourceType, *e.SourceID}]
			e.Live = &l
		}
		out = append(out, e.MoneyMapEntry)
	}
	return out, nil
}

// Section returns one section with its entries and live records.
func (s *Service) Section(ctx context.Context, section string) (*MoneyMapSection, error) {
	if !mm.ValidSection(section) {
		return nil, notFound()
	}
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapSection
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, false)
		if err != nil {
			return err
		}
		out, err = s.section(ctx, tx, uid, m, section)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) section(ctx context.Context, tx pgx.Tx, uid uuid.UUID, m *mapRow, section string) (*MoneyMapSection, error) {
	out := &MoneyMapSection{Key: section, Relevant: m.relevant(section), Entries: []MoneyMapEntry{}, Automatic: []MoneyMapLive{}, Version: m.Version}
	if section == mm.SecLetter {
		out.Filled = m.LetterCT != nil
		return out, nil
	}
	entries, err := s.loadEntries(ctx, tx, uid, section)
	if err != nil {
		return nil, err
	}
	out.Entries = entries
	auto, err := s.automatic(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	if a := auto[section]; a != nil {
		out.Automatic = a
	}
	for _, e := range entries {
		if e.Live == nil || e.Live.Available {
			out.Filled = true
		}
	}
	out.Filled = out.Filled || len(out.Automatic) > 0
	return out, nil
}

func (s *Service) entry(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*MoneyMapEntry, error) {
	var section string
	if err := tx.QueryRow(ctx, `select section from money_map_entries where id = $1 and user_id = $2`, id, uid).Scan(&section); err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.NotFound("entry")
		}
		return nil, err
	}
	list, err := s.loadEntries(ctx, tx, uid, section)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, apperr.NotFound("entry")
}

// checkPullable requires a record of the caller's that the section can
// pull now (404 for anyone else's).
func checkPullable(ctx context.Context, tx pgx.Tx, uid uuid.UUID, section, kind string, id uuid.UUID) error {
	recs, err := queryLive(ctx, tx, uid, kind, []uuid.UUID{id}, false)
	if err != nil {
		return err
	}
	if len(recs) == 0 {
		return apperr.NotFound("record")
	}
	r := recs[0]
	if !r.Available {
		return apperr.Rule("source_not_available", "This record is archived, closed, cancelled or ended, so it cannot be added.", nil)
	}
	if kind == SrcAccount && r.AccountType != nil {
		liab := *r.AccountType == "credit_card" || *r.AccountType == "loan"
		if liab != (section == mm.SecLiabilities) {
			return apperr.FieldCode("body.source_id", "invalid_type",
				"Credit cards and loans go in Loans and liabilities; other accounts go in Accounts.", nil)
		}
	}
	return nil
}

// CreateEntry adds an entry (idempotent with Idempotency-Key).
func (s *Service) CreateEntry(ctx context.Context, key string, in MoneyMapEntryInput) (*MoneyMapEntry, bool, error) {
	if !mm.ValidSection(in.Section) || in.Section == mm.SecLetter {
		return nil, false, apperr.FieldError("body.section", "Choose a section.")
	}
	if err := checkSource(in.Section, in.SourceType, in.SourceID); err != nil {
		return nil, false, err
	}
	fields, err := validate(in.Section, in.SourceType, in.Fields)
	if err != nil {
		return nil, false, err
	}
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out *MoneyMapEntry
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var id uuid.UUID
		id, replayed, err = s.idem(ctx, tx, uid, key, "money_map.entries.create", in, func() (uuid.UUID, error) {
			if _, err := loadMap(ctx, tx, uid, true); err != nil {
				return uuid.Nil, err
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from money_map_entries where user_id = $1`, uid).Scan(&n); err != nil {
				return uuid.Nil, err
			}
			if n >= MaxEntries {
				return uuid.Nil, apperr.Rule("record_limit_reached", "A Money Map holds up to 500 entries.", map[string]string{"max": strconv.Itoa(MaxEntries)})
			}
			var st *string
			if in.SourceID != nil {
				if err := checkPullable(ctx, tx, uid, in.Section, in.SourceType, *in.SourceID); err != nil {
					return uuid.Nil, err
				}
				st = &in.SourceType
			}
			id := uuid.New()
			ct, kid, err := s.seal("entry", id, fields)
			if err != nil {
				return uuid.Nil, err
			}
			_, err = tx.Exec(ctx, `insert into money_map_entries (id, user_id, section, source_type, source_id, content_ciphertext, content_key_id,
				position) values ($1,$2,$3,$4,$5,$6,$7, (select coalesce(max(position), 0) + 1 from money_map_entries where user_id = $2 and section = $3))`,
				id, uid, in.Section, st, in.SourceID, ct, kid)
			if database.IsUniqueViolation(err, "money_map_entries_source_key") {
				return uuid.Nil, apperr.ConflictCode("already_in_map", "This record is already in this section.", nil)
			}
			if err != nil {
				return uuid.Nil, err
			}
			return id, record(ctx, tx, uid, uid, "money_map_entry", &id, "created", map[string]any{"section": in.Section, "pulled": st != nil})
		})
		if err != nil {
			return err
		}
		out, err = s.entry(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return out, replayed, nil
}

// UpdateEntry replaces an entry's fields.
func (s *Service) UpdateEntry(ctx context.Context, id uuid.UUID, in MoneyMapEntryPatch) (*MoneyMapEntry, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapEntry
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var section string
		var st *string
		var version int32
		err := tx.QueryRow(ctx, `select section, source_type, version from money_map_entries where id = $1 and user_id = $2 for update`, id, uid).
			Scan(&section, &st, &version)
		if database.IsNoRows(err) {
			return apperr.NotFound("entry")
		}
		if err != nil {
			return err
		}
		if version != in.Version {
			return apperr.VersionConflict()
		}
		kind := ""
		if st != nil {
			kind = *st
		}
		fields, err := validate(section, kind, in.Fields)
		if err != nil {
			return err
		}
		ct, kid, err := s.seal("entry", id, fields)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_map_entries set content_ciphertext = $3, content_key_id = $4, version = version + 1
			where id = $1 and user_id = $2`, id, uid, ct, kid); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_entry", &id, "updated", map[string]any{"section": section}); err != nil {
			return err
		}
		out, err = s.entry(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// DeleteEntry removes an entry for good (its content is gone; the audit
// keeps that an entry of the section was removed).
func (s *Service) DeleteEntry(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := userCtx(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var section string
		var v int32
		err := tx.QueryRow(ctx, `select section, version from money_map_entries where id = $1 and user_id = $2 for update`, id, uid).Scan(&section, &v)
		if database.IsNoRows(err) {
			return apperr.NotFound("entry")
		}
		if err != nil {
			return err
		}
		if v != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from money_map_entries where id = $1 and user_id = $2`, id, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, uid, "money_map_entry", &id, "deleted", map[string]any{"section": section})
	}))
}
