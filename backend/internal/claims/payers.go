package claims

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// ClaimPayerDTO is a payer label ("Acme Corp", "Client X").
type ClaimPayerDTO struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Archived       bool      `json:"archived" doc:"Archived labels keep their marks and claims but are not offered for new ones"`
	OpenClaims     int64     `json:"open_claims" doc:"Draft, submitted and approved claims for this payer"`
	UnclaimedCount int64     `json:"unclaimed_count" doc:"Expenses marked reimbursable for this payer that are not in a claim"`
	Version        int32     `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
}

// ClaimPayerInput creates a payer label.
type ClaimPayerInput struct {
	Name string `json:"name" minLength:"1" maxLength:"80"`
}

// ClaimPayerPatch renames or archives a payer label.
type ClaimPayerPatch struct {
	Version  int32   `json:"version" minimum:"1"`
	Name     *string `json:"name,omitempty" maxLength:"80"`
	Archived *bool   `json:"archived,omitempty"`
}

const payerCols = `p.id, p.name, p.archived_at is not null, p.version, p.created_at,
	(select count(*) from reimbursement_claims c where c.payer_id = p.id and c.status in ('draft','submitted','approved')),
	(select count(*) from reimbursable_expenses re where re.payer_id = p.id and re.status = 'open'
	   and not exists (select 1 from reimbursement_claim_items ci where ci.transaction_id = re.transaction_id and ci.released_at is null))`

func scanPayer(r pgx.Row) (ClaimPayerDTO, error) {
	var p ClaimPayerDTO
	err := r.Scan(&p.ID, &p.Name, &p.Archived, &p.Version, &p.CreatedAt, &p.OpenClaims, &p.UnclaimedCount)
	return p, err
}

// Payers lists the caller's payer labels (active first, then by name).
func (s *Service) Payers(ctx context.Context) ([]ClaimPayerDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []ClaimPayerDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+payerCols+` from reimbursement_payers p where p.user_id = $1
			order by p.archived_at is not null, lower(p.name), p.id limit 500`, uid)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimPayerDTO, error) { return scanPayer(r) })
		return err
	})
	if out == nil {
		out = []ClaimPayerDTO{}
	}
	return out, database.MapError(err)
}

func loadPayer(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (ClaimPayerDTO, error) {
	p, err := scanPayer(tx.QueryRow(ctx, `select `+payerCols+` from reimbursement_payers p where p.id = $1 and p.user_id = $2`, id, uid))
	if database.IsNoRows(err) {
		return p, apperr.NotFound("payer")
	}
	return p, err
}

// CreatePayer adds a payer label (idempotent per key). A label with the
// same name answers 409 payer_exists with its ID.
func (s *Service) CreatePayer(ctx context.Context, key string, in ClaimPayerInput) (*ClaimPayerDTO, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	name, err := requiredText("body.name", in.Name, 80)
	if err != nil {
		return nil, false, err
	}
	var out ClaimPayerDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "claims.payer_create", in, func() (ClaimPayerDTO, error) {
			id, created, err := s.payerByName(ctx, tx, uid, name, false)
			if err != nil {
				return ClaimPayerDTO{}, err
			}
			if !created {
				return ClaimPayerDTO{}, apperr.ConflictCode("payer_exists", "You already have a payer with this name.", map[string]string{"payer_id": id.String()})
			}
			return loadPayer(ctx, tx, uid, id)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// payerByName finds the caller's payer label by name (case-insensitive)
// or creates it; an archived label is brought back when reuse is set.
func (s *Service) payerByName(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name string, reuse bool) (uuid.UUID, bool, error) {
	key := nameKey(name)
	var id uuid.UUID
	var archived bool
	err := tx.QueryRow(ctx, `select id, archived_at is not null from reimbursement_payers where user_id = $1 and name_key = $2`, uid, key).Scan(&id, &archived)
	switch {
	case err == nil:
		if archived && reuse {
			if _, err := tx.Exec(ctx, `update reimbursement_payers set archived_at = null, version = version + 1 where id = $1`, id); err != nil {
				return uuid.Nil, false, err
			}
		}
		return id, false, nil
	case !database.IsNoRows(err):
		return uuid.Nil, false, err
	}
	if err := caps.Check(ctx, tx, uid, "reimbursement_payers", payersQ, caps.ReimbursementPayers); err != nil {
		return uuid.Nil, false, err
	}
	if err := tx.QueryRow(ctx, `insert into reimbursement_payers (user_id, name, name_key) values ($1,$2,$3)
		on conflict (user_id, name_key) do update set name_key = excluded.name_key returning id`, uid, name, key).Scan(&id); err != nil {
		return uuid.Nil, false, err
	}
	if err := s.audit(ctx, tx, uid, "reimbursement_payer", id, "created", nil); err != nil {
		return uuid.Nil, false, err
	}
	return id, true, nil
}

// resolvePayer returns the payer of a request: payer_id (one of the
// caller's labels, 404 otherwise) or payer_name (found or created).
func (s *Service) resolvePayer(ctx context.Context, tx pgx.Tx, uid uuid.UUID, id *uuid.UUID, name, field string) (uuid.UUID, error) {
	if id != nil {
		var archived bool
		err := tx.QueryRow(ctx, `select archived_at is not null from reimbursement_payers where id = $1 and user_id = $2`, *id, uid).Scan(&archived)
		if database.IsNoRows(err) {
			return uuid.Nil, apperr.NotFound("payer")
		}
		if err != nil {
			return uuid.Nil, err
		}
		if archived {
			return uuid.Nil, apperr.Rule("payer_archived", "This payer is archived. Restore it or choose another one.", nil)
		}
		return *id, nil
	}
	clean, err := cleanText(field, name, 80)
	if err != nil {
		return uuid.Nil, err
	}
	if clean == nil {
		return uuid.Nil, apperr.FieldError(field, "Choose a payer or type a name.")
	}
	pid, _, err := s.payerByName(ctx, tx, uid, *clean, true)
	return pid, err
}

// UpdatePayer renames or archives a payer label (versioned).
func (s *Service) UpdatePayer(ctx context.Context, id uuid.UUID, p ClaimPayerPatch) (*ClaimPayerDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out ClaimPayerDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var version int32
		var name string
		var archived bool
		err := tx.QueryRow(ctx, `select version, name, archived_at is not null from reimbursement_payers where id = $1 and user_id = $2 for update`, id, uid).
			Scan(&version, &name, &archived)
		if database.IsNoRows(err) {
			return apperr.NotFound("payer")
		}
		if err != nil {
			return err
		}
		if version != p.Version {
			return apperr.VersionConflict()
		}
		changes := map[string]any{}
		if p.Name != nil {
			n, err := requiredText("body.name", *p.Name, 80)
			if err != nil {
				return err
			}
			if n != name {
				var taken bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from reimbursement_payers where user_id = $1 and name_key = $2 and id <> $3)`,
					uid, nameKey(n), id).Scan(&taken); err != nil {
					return err
				}
				if taken {
					return apperr.ConflictCode("payer_exists", "You already have a payer with this name.", nil)
				}
				name, changes["name"] = n, true
			}
		}
		if p.Archived != nil && *p.Archived != archived {
			archived, changes["archived"] = *p.Archived, *p.Archived
		}
		if len(changes) > 0 {
			if _, err := tx.Exec(ctx, `update reimbursement_payers set name = $2, name_key = $3,
				archived_at = case when $4 then coalesce(archived_at, now()) else null end, version = version + 1 where id = $1`,
				id, name, nameKey(name), archived); err != nil {
				return err
			}
			if err := s.audit(ctx, tx, uid, "reimbursement_payer", id, "updated", changes); err != nil {
				return err
			}
		}
		out, err = loadPayer(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// ---------------------------------------------------------------- settings

// ClaimSettingsDTO are the person's Reimbursement Claims settings.
type ClaimSettingsDTO struct {
	NetOfReimbursements bool  `json:"net_of_reimbursements" doc:"Dashboard, Analytics and Reports show spending net of what employers paid back through claims (on by default)"`
	RemindersEnabled    bool  `json:"reminders_enabled" doc:"\"A claim has been waiting for {n} days\" 30 days after submission while unpaid (on by default)"`
	Version             int32 `json:"version" doc:"0 until the settings are first saved"`
}

// ClaimSettingsPatch changes settings (versioned; version 0 the first time).
type ClaimSettingsPatch struct {
	Version             int32 `json:"version" minimum:"0"`
	NetOfReimbursements *bool `json:"net_of_reimbursements,omitempty"`
	RemindersEnabled    *bool `json:"reminders_enabled,omitempty"`
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (ClaimSettingsDTO, error) {
	out := ClaimSettingsDTO{NetOfReimbursements: true, RemindersEnabled: true}
	err := tx.QueryRow(ctx, `select net_of_reimbursements, reminders_enabled, version from reimbursement_settings where user_id = $1`, uid).
		Scan(&out.NetOfReimbursements, &out.RemindersEnabled, &out.Version)
	if database.IsNoRows(err) {
		return out, nil
	}
	return out, err
}

// NetViewInTx is the person's default reimbursement view for analytics:
// true for net (also when they never saved settings).
func NetViewInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (bool, error) {
	st, err := loadSettings(ctx, tx, uid)
	return st.NetOfReimbursements, err
}

// Settings returns the caller's settings.
func (s *Service) Settings(ctx context.Context) (*ClaimSettingsDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out ClaimSettingsDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// UpdateSettings saves settings.
func (s *Service) UpdateSettings(ctx context.Context, p ClaimSettingsPatch) (*ClaimSettingsDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out ClaimSettingsDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.Version != p.Version {
			return apperr.VersionConflict()
		}
		if p.NetOfReimbursements != nil {
			cur.NetOfReimbursements = *p.NetOfReimbursements
		}
		if p.RemindersEnabled != nil {
			cur.RemindersEnabled = *p.RemindersEnabled
		}
		tag, err := tx.Exec(ctx, `insert into reimbursement_settings (user_id, net_of_reimbursements, reminders_enabled) values ($1,$2,$3)
			on conflict (user_id) do update set net_of_reimbursements = excluded.net_of_reimbursements,
			reminders_enabled = excluded.reminders_enabled, version = reimbursement_settings.version + 1
			where reimbursement_settings.version = $4`, uid, cur.NetOfReimbursements, cur.RemindersEnabled, p.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.VersionConflict()
		}
		if err := s.audit(ctx, tx, uid, "reimbursement_settings", uid, "updated", map[string]any{
			"net_of_reimbursements": cur.NetOfReimbursements, "reminders_enabled": cur.RemindersEnabled}); err != nil {
			return err
		}
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}
