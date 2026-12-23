// Package renewals implements Renewals and Documents (docs/FEATURES.md
// §3.55): expiry reminders for a passport, driving licence, vehicle
// registration, PUC certificate, rent agreement, membership and the like.
//
// Montra keeps a label, who the document belongs to and at most the last
// 4 characters of its number: never the number and never a file. Every
// document is private to its owner (anyone else gets 404). Reminders come
// remind_days_before days ahead, 7 days ahead and on the expiry day; the
// expiry date also shows on the planning calendar (CalendarInTx, wired in
// internal/app/renewals_wiring.go).
package renewals

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Service implements Renewals and Documents.
type Service struct {
	DB  *database.DB
	Now func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the person's calendar date at UTC midnight.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

const documentsQ = `select count(*) from renewal_documents where user_id = $1`

// ---------------------------------------------------------------- types

// RenewalDocument is one tracked document with its state today.
type RenewalDocument struct {
	ID               uuid.UUID `json:"id"`
	Kind             string    `json:"kind" enum:"passport,driving_licence,vehicle_registration,puc,rent_agreement,membership,visa,id_card,other"`
	Label            string    `json:"label"`
	HolderLabel      *string   `json:"holder_label,omitempty" doc:"Whose document it is (a label)"`
	RefLast4         *string   `json:"ref_last4,omitempty" doc:"At most the last 4 characters of the document number; never the number"`
	IssuedOn         *string   `json:"issued_on,omitempty"`
	ExpiresOn        string    `json:"expires_on"`
	DaysLeft         int       `json:"days_left" doc:"Days from your today to the expiry date; negative once it has passed"`
	State            string    `json:"state" enum:"valid,due_soon,expired,archived" doc:"due_soon: within remind_days_before of the expiry date"`
	RemindDaysBefore int       `json:"remind_days_before" enum:"7,15,30,60,90,180"`
	RemindersOn      bool      `json:"reminders_on"`
	RenewalNote      *string   `json:"renewal_note,omitempty" doc:"Where or how to renew it"`
	Notes            *string   `json:"notes,omitempty"`
	LastRenewedOn    *string   `json:"last_renewed_on,omitempty" doc:"The day Renew last moved the expiry date"`
	Archived         bool      `json:"archived"`
	Version          int32     `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// RenewalDocumentInput creates a document.
type RenewalDocumentInput struct {
	Kind             string  `json:"kind" enum:"passport,driving_licence,vehicle_registration,puc,rent_agreement,membership,visa,id_card,other"`
	Label            string  `json:"label" minLength:"1" maxLength:"120" doc:"A name such as \"Asha's passport\"; never the document number"`
	HolderLabel      *string `json:"holder_label,omitempty" maxLength:"80"`
	RefLast4         *string `json:"ref_last4,omitempty" maxLength:"40" doc:"Up to the last 4 letters or digits of the number"`
	IssuedOn         *string `json:"issued_on,omitempty" format:"date"`
	ExpiresOn        string  `json:"expires_on" format:"date"`
	RemindDaysBefore *int    `json:"remind_days_before,omitempty" enum:"7,15,30,60,90,180" doc:"Default 30"`
	RemindersOn      *bool   `json:"reminders_on,omitempty" doc:"Default true"`
	RenewalNote      *string `json:"renewal_note,omitempty" maxLength:"500"`
	Notes            *string `json:"notes,omitempty" maxLength:"1000"`
}

// RenewalDocumentPatch changes a document. Absent fields keep their value; an
// empty string clears an optional text or date.
type RenewalDocumentPatch struct {
	Kind             *string `json:"kind,omitempty" enum:"passport,driving_licence,vehicle_registration,puc,rent_agreement,membership,visa,id_card,other"`
	Label            *string `json:"label,omitempty" maxLength:"120"`
	HolderLabel      *string `json:"holder_label,omitempty" maxLength:"80"`
	RefLast4         *string `json:"ref_last4,omitempty" maxLength:"40"`
	IssuedOn         *string `json:"issued_on,omitempty" doc:"YYYY-MM-DD, or \"\" to clear"`
	ExpiresOn        *string `json:"expires_on,omitempty" format:"date"`
	RemindDaysBefore *int    `json:"remind_days_before,omitempty" enum:"7,15,30,60,90,180"`
	RemindersOn      *bool   `json:"reminders_on,omitempty"`
	RenewalNote      *string `json:"renewal_note,omitempty" maxLength:"500"`
	Notes            *string `json:"notes,omitempty" maxLength:"1000"`
	Version          int32   `json:"version" minimum:"1"`
}

// RenewalRenewInput records a renewal: the new expiry date (after the current
// one) and, optionally, the new issue date.
type RenewalRenewInput struct {
	ExpiresOn string  `json:"expires_on" format:"date"`
	IssuedOn  *string `json:"issued_on,omitempty" format:"date"`
	Version   int32   `json:"version" minimum:"1"`
}

// RenewalVersionInput carries the version for archive and restore.
type RenewalVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// ListFilter chooses which documents to list.
type ListFilter struct {
	Show string `query:"show" enum:"current,archived,all," default:"current" doc:"current (default): not archived; archived; or all"`
}

// ---------------------------------------------------------------- text

// CodeMaskedOnly is the detail code for a document number where only a
// label (and at most the last 4 characters) may be kept.
const CodeMaskedOnly = "masked_only"

const (
	msgSecret = "Never store card or account numbers, PINs, OTPs or passwords here."
	msgMasked = "Keep only a label here. Montra never stores a document number; add its last 4 characters instead."
	msgLast4  = "Keep only the last 4 letters or digits of the number. Montra never stores the full number."
)

// cleanText cleans optional free text: nil when empty; contains_secret
// for a card or account number, a PIN, an OTP or a password.
func cleanText(field, s string, maxRunes int) (*string, error) {
	return clean(field, s, maxRunes, false)
}

// labelText is cleanText for labels (the name and the holder), where a
// document number is also refused with masked_only: people type the number
// where the name goes, and only its last 4 characters may be kept.
func labelText(field, s string, maxRunes int) (*string, error) {
	return clean(field, s, maxRunes, true)
}

func clean(field, s string, maxRunes int, label bool) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		return nil, nil
	}
	// In a label a document number is the likelier mistake, so it gets the more specific answer.
	if label && looksLikeNumber(out) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, msgMasked, map[string]string{"max": "4"})
	}
	if textsafe.Secret(out) || mm.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret, msgSecret, nil)
	}
	return &out, nil
}

func requiredText(field, s string, maxRunes int, msg string) (string, error) {
	out, err := labelText(field, s, maxRunes)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", apperr.FieldError(field, msg)
	}
	return *out, nil
}

func cleanRef(field string, s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := normalizeRef(*s)
	if v == "" {
		return nil, nil
	}
	if !refRe.MatchString(v) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, msgLast4, map[string]string{"max": "4"})
	}
	return &v, nil
}

func optText(field string, s *string, maxRunes int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	return cleanText(field, *s, maxRunes)
}

func optLabel(field string, s *string, maxRunes int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	return labelText(field, *s, maxRunes)
}

func parseDate(field, s string) (time.Time, error) {
	return finance.ParseDate(field, s, time.UTC)
}

func optDate(field string, s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	d, err := parseDate(field, strings.TrimSpace(*s))
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func checkKind(field, k string) error {
	if !isKind(k) {
		return apperr.FieldError(field, "Choose a kind of document.")
	}
	return nil
}

func checkRemind(field string, n int) error {
	if !isRemindChoice(n) {
		return apperr.FieldError(field, "Choose 7, 15, 30, 60, 90 or 180 days.")
	}
	return nil
}

func checkDates(issued *time.Time, expires time.Time) error {
	if issued != nil && issued.After(expires) {
		return apperr.FieldError("body.issued_on", "The issue date must be on or before the expiry date.")
	}
	return nil
}

// ---------------------------------------------------------------- rows

type row struct {
	ID            uuid.UUID
	Kind          string
	Label         string
	Holder        *string
	Ref           *string
	Issued        *time.Time
	Expires       time.Time
	RemindDays    int
	RemindersOn   bool
	RenewalNote   *string
	Notes         *string
	LastRenewedOn *time.Time
	ArchivedAt    *time.Time
	Version       int32
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

const cols = `id, kind, label, holder_label, ref_last4, issued_on, expires_on, remind_days_before, reminders_on, renewal_note, notes,
	last_renewed_on, archived_at, version, created_at, updated_at`

func scanRow(r pgx.Row) (row, error) {
	var x row
	err := r.Scan(&x.ID, &x.Kind, &x.Label, &x.Holder, &x.Ref, &x.Issued, &x.Expires, &x.RemindDays, &x.RemindersOn, &x.RenewalNote,
		&x.Notes, &x.LastRenewedOn, &x.ArchivedAt, &x.Version, &x.CreatedAt, &x.UpdatedAt)
	return x, err
}

func dateStr(t time.Time) string { return t.Format("2006-01-02") }

func optDateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func (x *row) dto(today time.Time) RenewalDocument {
	return RenewalDocument{ID: x.ID, Kind: x.Kind, Label: x.Label, HolderLabel: x.Holder, RefLast4: x.Ref, IssuedOn: optDateStr(x.Issued),
		ExpiresOn: dateStr(x.Expires), DaysLeft: DaysBetween(today, x.Expires), State: State(x.Expires, today, x.RemindDays, x.ArchivedAt != nil),
		RemindDaysBefore: x.RemindDays, RemindersOn: x.RemindersOn, RenewalNote: x.RenewalNote, Notes: x.Notes,
		LastRenewedOn: optDateStr(x.LastRenewedOn), Archived: x.ArchivedAt != nil, Version: x.Version, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
}

func (s *Service) userToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	return s.today(u.Loc), nil
}

func load(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (row, error) {
	q := `select ` + cols + ` from renewal_documents where id = $1 and user_id = $2`
	if lock {
		q += ` for update`
	}
	x, err := scanRow(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return x, apperr.NotFound("document")
	}
	return x, err
}

// ---------------------------------------------------------------- reads

// List returns the caller's documents, soonest expiry first.
func (s *Service) List(ctx context.Context, f ListFilter) ([]RenewalDocument, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	where := ` and archived_at is null`
	switch f.Show {
	case "archived":
		where = ` and archived_at is not null`
	case "all":
		where = ``
	}
	out := []RenewalDocument{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+cols+` from renewal_documents where user_id = $1`+where+` order by expires_on, label, id`, uid)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) { return scanRow(r) })
		if err != nil {
			return err
		}
		for i := range list {
			out = append(out, list[i].dto(today))
		}
		return nil
	})
	return out, database.MapError(err)
}

// Get returns one document.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*RenewalDocument, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out RenewalDocument
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		x, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		out = x.dto(today)
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// ---------------------------------------------------------------- writes

// Create adds a document (idempotent; fair-use cap caps.RenewalDocuments).
func (s *Service) Create(ctx context.Context, key string, in RenewalDocumentInput) (*RenewalDocument, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out RenewalDocument
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "renewals.document.create", in, func() (RenewalDocument, error) {
			if err := checkKind("body.kind", in.Kind); err != nil {
				return RenewalDocument{}, err
			}
			label, err := requiredText("body.label", in.Label, 120, "Name the document.")
			if err != nil {
				return RenewalDocument{}, err
			}
			holder, err := optLabel("body.holder_label", in.HolderLabel, 80)
			if err != nil {
				return RenewalDocument{}, err
			}
			ref, err := cleanRef("body.ref_last4", in.RefLast4)
			if err != nil {
				return RenewalDocument{}, err
			}
			issued, err := optDate("body.issued_on", in.IssuedOn)
			if err != nil {
				return RenewalDocument{}, err
			}
			expires, err := parseDate("body.expires_on", in.ExpiresOn)
			if err != nil {
				return RenewalDocument{}, err
			}
			if err := checkDates(issued, expires); err != nil {
				return RenewalDocument{}, err
			}
			remind := 30
			if in.RemindDaysBefore != nil {
				remind = *in.RemindDaysBefore
			}
			if err := checkRemind("body.remind_days_before", remind); err != nil {
				return RenewalDocument{}, err
			}
			on := in.RemindersOn == nil || *in.RemindersOn
			note, err := optText("body.renewal_note", in.RenewalNote, 500)
			if err != nil {
				return RenewalDocument{}, err
			}
			notes, err := optText("body.notes", in.Notes, 1000)
			if err != nil {
				return RenewalDocument{}, err
			}
			// Serializes creates for the person so the cap holds under concurrency.
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('renewal_documents:' || $1::text, 0))`, uid); err != nil {
				return RenewalDocument{}, err
			}
			if err := caps.Check(ctx, tx, uid, "renewal_documents", documentsQ, caps.RenewalDocuments); err != nil {
				return RenewalDocument{}, err
			}
			x, err := scanRow(tx.QueryRow(ctx, `insert into renewal_documents (user_id, kind, label, holder_label, ref_last4, issued_on,
				expires_on, remind_days_before, reminders_on, renewal_note, notes) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) returning `+cols,
				uid, in.Kind, label, holder, ref, issued, expires, remind, on, note, notes))
			if err != nil {
				return RenewalDocument{}, err
			}
			if err := record(ctx, tx, uid, x.ID, "created", map[string]any{"kind": in.Kind}); err != nil {
				return RenewalDocument{}, err
			}
			today, err := s.userToday(ctx, tx, uid)
			if err != nil {
				return RenewalDocument{}, err
			}
			return x.dto(today), nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// mutate loads the document for update, checks its version, applies fn
// and returns the saved document.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, x *row) (string, map[string]any, error)) (
	*RenewalDocument, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out RenewalDocument
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if x.Version != version {
			return apperr.VersionConflict()
		}
		action, changes, err := fn(tx, uid, &x)
		if err != nil {
			return err
		}
		saved, err := scanRow(tx.QueryRow(ctx, `update renewal_documents set kind = $3, label = $4, holder_label = $5, ref_last4 = $6,
			issued_on = $7, expires_on = $8, remind_days_before = $9, reminders_on = $10, renewal_note = $11, notes = $12,
			last_renewed_on = $13, archived_at = $14, version = version + 1
			where id = $1 and user_id = $2 returning `+cols,
			id, uid, x.Kind, x.Label, x.Holder, x.Ref, x.Issued, x.Expires, x.RemindDays, x.RemindersOn, x.RenewalNote, x.Notes,
			x.LastRenewedOn, x.ArchivedAt))
		if err != nil {
			return err
		}
		if err := record(ctx, tx, uid, id, action, changes); err != nil {
			return err
		}
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = saved.dto(today)
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// Update changes a document's details (versioned).
func (s *Service) Update(ctx context.Context, id uuid.UUID, in RenewalDocumentPatch) (*RenewalDocument, error) {
	return s.mutate(ctx, id, in.Version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		changed := []string{}
		if in.Kind != nil {
			if err := checkKind("body.kind", *in.Kind); err != nil {
				return "", nil, err
			}
			x.Kind = *in.Kind
			changed = append(changed, "kind")
		}
		if in.Label != nil {
			l, err := requiredText("body.label", *in.Label, 120, "Name the document.")
			if err != nil {
				return "", nil, err
			}
			x.Label = l
			changed = append(changed, "label")
		}
		if in.HolderLabel != nil {
			h, err := optLabel("body.holder_label", in.HolderLabel, 80)
			if err != nil {
				return "", nil, err
			}
			x.Holder = h
			changed = append(changed, "holder_label")
		}
		if in.RefLast4 != nil {
			r, err := cleanRef("body.ref_last4", in.RefLast4)
			if err != nil {
				return "", nil, err
			}
			x.Ref = r
			changed = append(changed, "ref_last4")
		}
		if in.IssuedOn != nil {
			d, err := optDate("body.issued_on", in.IssuedOn)
			if err != nil {
				return "", nil, err
			}
			x.Issued = d
			changed = append(changed, "issued_on")
		}
		if in.ExpiresOn != nil {
			d, err := parseDate("body.expires_on", *in.ExpiresOn)
			if err != nil {
				return "", nil, err
			}
			x.Expires = d
			changed = append(changed, "expires_on")
		}
		if err := checkDates(x.Issued, x.Expires); err != nil {
			return "", nil, err
		}
		if in.RemindDaysBefore != nil {
			if err := checkRemind("body.remind_days_before", *in.RemindDaysBefore); err != nil {
				return "", nil, err
			}
			x.RemindDays = *in.RemindDaysBefore
			changed = append(changed, "remind_days_before")
		}
		if in.RemindersOn != nil {
			x.RemindersOn = *in.RemindersOn
			changed = append(changed, "reminders_on")
		}
		if in.RenewalNote != nil {
			n, err := optText("body.renewal_note", in.RenewalNote, 500)
			if err != nil {
				return "", nil, err
			}
			x.RenewalNote = n
			changed = append(changed, "renewal_note")
		}
		if in.Notes != nil {
			n, err := optText("body.notes", in.Notes, 1000)
			if err != nil {
				return "", nil, err
			}
			x.Notes = n
			changed = append(changed, "notes")
		}
		return "updated", map[string]any{"fields": changed}, nil
	})
}

// Renew moves the expiry date to the new one (after the current date) and
// sets the issue date when given; the reminders start again for the new
// date. An archived document cannot be renewed (restore it first).
func (s *Service) Renew(ctx context.Context, id uuid.UUID, in RenewalRenewInput) (*RenewalDocument, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, x *row) (string, map[string]any, error) {
		if x.ArchivedAt != nil {
			return "", nil, apperr.Rule("document_archived", "Restore this document before renewing it.", nil)
		}
		expires, err := parseDate("body.expires_on", in.ExpiresOn)
		if err != nil {
			return "", nil, err
		}
		if !expires.After(x.Expires) {
			return "", nil, apperr.FieldError("body.expires_on", "The new expiry date must be after the current one.")
		}
		issued, err := optDate("body.issued_on", in.IssuedOn)
		if err != nil {
			return "", nil, err
		}
		if issued != nil {
			x.Issued = issued
		}
		if err := checkDates(x.Issued, expires); err != nil {
			return "", nil, err
		}
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return "", nil, err
		}
		prev := dateStr(x.Expires)
		x.Expires, x.LastRenewedOn = expires, &today
		return "renewed", map[string]any{"from": prev, "to": dateStr(expires)}, nil
	})
}

// Archive hides a document no longer held (no reminders, not on the
// calendar); Restore brings it back.
func (s *Service) Archive(ctx context.Context, id uuid.UUID, version int32) (*RenewalDocument, error) {
	return s.mutate(ctx, id, version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		if x.ArchivedAt == nil {
			n := s.now()
			x.ArchivedAt = &n
		}
		return "archived", nil, nil
	})
}

// Restore un-archives a document.
func (s *Service) Restore(ctx context.Context, id uuid.UUID, version int32) (*RenewalDocument, error) {
	return s.mutate(ctx, id, version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		x.ArchivedAt = nil
		return "restored", nil, nil
	})
}

// Delete removes a document and its reminder markers (versioned).
func (s *Service) Delete(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if x.Version != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from renewal_documents where id = $1 and user_id = $2`, id, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, id, "deleted", map[string]any{"kind": x.Kind})
	})
	return database.MapError(err)
}

func record(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "renewal_document", EntityID: &id,
		Action: action, Changes: changes})
}

// ---------------------------------------------------------------- hooks

// CalendarEntry is a document's expiry date for the planning calendar.
type CalendarEntry struct {
	Date     time.Time
	Title    string
	Status   string // expected, or overdue once the date has passed
	EntityID uuid.UUID
}

// CalendarInTx lists the expiry dates of documents that are not archived
// within [from, to] (the planning calendar, kind document_expires).
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select id, label, expires_on from renewal_documents
		where user_id = $1 and archived_at is null and expires_on between $2 and $3 order by expires_on, label`, uid, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CalendarEntry, error) {
		var e CalendarEntry
		if err := r.Scan(&e.EntityID, &e.Title, &e.Date); err != nil {
			return e, err
		}
		e.Status = "expected"
		if e.Date.Before(today) {
			e.Status = "overdue"
		}
		return e, nil
	})
}
