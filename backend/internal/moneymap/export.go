package moneymap

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/database"
)

// ExportInTx returns the owner's own Money Map for the data export
// (decrypted: it is their data, in their export): the map with its rules
// and letter, entries (pulled ones as links), contacts, requests with
// their notes, the access log and which copies exist (never a copy's
// content: a copy belongs to the contact who received it). As a contact:
// the people who named you, the requests for access you made (with your
// own note) and your views and downloads of copies shared with you, never
// anything of the other person's map. Runs in the worker's system
// transaction, so every query is filtered by the user.
func (s *Service) ExportInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	add := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		out = append(out, b)
		return nil
	}
	m, err := scanMap(tx.QueryRow(ctx, `select `+mapCols+` from money_maps where user_id = $1`, uid))
	if err == nil {
		letter, err := s.letterText(uid, m)
		if err != nil {
			return nil, err
		}
		if err := add(map[string]any{"record": "map", "not_relevant": m.NotRelevant, "letter": letter, "rules_enabled": m.RulesEnabled,
			"inactivity_days": m.InactivityDays, "waiting_days": m.WaitingDays, "request_mode": m.RequestMode, "notify_contacts": m.NotifyContacts,
			"rules_saved_at": m.RulesSavedAt, "state": m.State, "cycle": m.Cycle, "released_at": m.ReleasedAt, "last_reviewed_at": m.LastReviewedAt,
			"created_at": m.CreatedAt}); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select id, section, source_type, source_id, content_ciphertext, content_key_id, created_at, updated_at
			from money_map_entries where user_id = $1 order by section, position`, uid)
		if err != nil {
			return nil, err
		}
		type entry struct {
			ID         uuid.UUID      `json:"id"`
			Section    string         `json:"section"`
			SourceType *string        `json:"source_type,omitempty"`
			SourceID   *uuid.UUID     `json:"source_id,omitempty"`
			Fields     MoneyMapFields `json:"fields"`
			CreatedAt  time.Time      `json:"created_at"`
			UpdatedAt  time.Time      `json:"updated_at"`
		}
		var entries []entry
		var cts [][]byte
		var kids []string
		for rows.Next() {
			var e entry
			var ct []byte
			var kid string
			if err := rows.Scan(&e.ID, &e.Section, &e.SourceType, &e.SourceID, &ct, &kid, &e.CreatedAt, &e.UpdatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			entries, cts, kids = append(entries, e), append(cts, ct), append(kids, kid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for i := range entries {
			if err := s.open("entry", entries[i].ID, cts[i], kids[i], &entries[i].Fields); err != nil {
				return nil, err
			}
			if err := add(map[string]any{"record": "entry", "entry": entries[i]}); err != nil {
				return nil, err
			}
		}
	} else if !database.IsNoRows(err) {
		return nil, err
	}
	for _, q := range []struct{ kind, sql string }{
		{"contact", `select jsonb_build_object('id', id, 'contact_user_id', contact_user_id, 'status', status, 'sections', sections,
			'invited_at', invited_at, 'responded_at', responded_at, 'removed_at', removed_at) from money_map_contacts where owner_user_id = $1`},
		{"access_log", `select jsonb_build_object('action', action, 'actor_user_id', actor_user_id, 'contact_id', contact_id, 'attempt', attempt,
			'at', at) from money_map_access_log where owner_user_id = $1 order by at`},
		{"copy", `select jsonb_build_object('id', id, 'contact_user_id', contact_user_id, 'kind', kind, 'sections', sections, 'taken_at', taken_at,
			'revoked_at', revoked_at) from money_map_snapshots where owner_user_id = $1`},
		{"trusted_by", `select jsonb_build_object('owner_user_id', owner_user_id, 'status', status, 'invited_at', invited_at,
			'responded_at', responded_at) from money_map_contacts where contact_user_id = $1`},
		{"access_as_contact", `select jsonb_build_object('owner_user_id', owner_user_id, 'action', action, 'at', at) from money_map_access_log
			where actor_user_id = $1 and owner_user_id <> $1 order by at`},
	} {
		rows, err := tx.Query(ctx, q.sql, uid)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var raw json.RawMessage
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return nil, err
			}
			if err := add(map[string]any{"record": q.kind, q.kind: raw}); err != nil {
				rows.Close()
				return nil, err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	// Requests made to you (with the contact's note), and requests you made
	// as someone else's contact (with your own note only).
	for _, q := range []struct{ kind, sql string }{
		{"request", `select r.id, r.contact_id, null::uuid, r.status, r.requested_at, r.decided_at, r.note_ciphertext, r.note_key_id
			from money_map_requests r where r.owner_user_id = $1 order by r.requested_at`},
		{"request_as_contact", `select r.id, r.contact_id, c.owner_user_id, r.status, r.requested_at, r.decided_at, r.note_ciphertext,
			r.note_key_id from money_map_requests r join money_map_contacts c on c.id = r.contact_id
			where c.contact_user_id = $1 and r.owner_user_id <> $1 order by r.requested_at`},
	} {
		reqs, err := s.exportRequests(ctx, tx, q.sql, uid)
		if err != nil {
			return nil, err
		}
		for _, r := range reqs {
			if err := add(map[string]any{"record": q.kind, q.kind: r}); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// exportRequest is one access request in the data export.
type exportRequest struct {
	ID          uuid.UUID  `json:"id"`
	ContactID   uuid.UUID  `json:"contact_id"`
	OwnerUserID *uuid.UUID `json:"owner_user_id,omitempty" doc:"As a contact: whose map you asked for"`
	Status      string     `json:"status"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	Note        *string    `json:"note,omitempty"`
}

// exportRequests reads requests with their decrypted note (the note was
// written by the contact who asked).
func (s *Service) exportRequests(ctx context.Context, tx pgx.Tx, sql string, uid uuid.UUID) ([]exportRequest, error) {
	rows, err := tx.Query(ctx, sql, uid)
	if err != nil {
		return nil, err
	}
	var reqs []exportRequest
	var cts [][]byte
	var kids []*string
	for rows.Next() {
		var r exportRequest
		var ct []byte
		var kid *string
		if err := rows.Scan(&r.ID, &r.ContactID, &r.OwnerUserID, &r.Status, &r.RequestedAt, &r.DecidedAt, &ct, &kid); err != nil {
			rows.Close()
			return nil, err
		}
		reqs, cts, kids = append(reqs, r), append(cts, ct), append(kids, kid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range reqs {
		if cts[i] != nil && kids[i] != nil {
			var note string
			if err := s.open("request", reqs[i].ID, cts[i], *kids[i], &note); err != nil {
				return nil, err
			}
			reqs[i].Note = &note
		}
	}
	return reqs, nil
}
