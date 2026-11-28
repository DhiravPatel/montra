package cashdrawer

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
)

// Automation Rules (docs/WAVE3_FEATURES.md §5, ADR-058) can assign the
// envelope a cash transaction is paid from. These in-transaction methods
// are wired by the app; Cash Drawer never depends on automation. A rule's
// choice is an ordinary envelope choice (cash_envelope_assignments): it
// never blocks a transaction, so an envelope may go below zero, as with
// allow_negative.

// EnvelopeRef is one of a person's envelopes.
type EnvelopeRef struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	Name      string
	Active    bool
}

// EnvelopesInTx lists uid's envelopes, archived ones too.
func (s *Service) EnvelopesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]EnvelopeRef, error) {
	rows, err := tx.Query(ctx, `select id, account_id, name, status = 'active' from cash_envelopes where user_id = $1 order by position, id`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (EnvelopeRef, error) {
		var e EnvelopeRef
		err := r.Scan(&e.ID, &e.AccountID, &e.Name, &e.Active)
		return e, err
	})
}

// EnvelopeChoiceInTx returns the envelope uid chose for a transaction.
// explicit is false when there is no choice (the category's envelope or
// Unassigned applies); a nil envelope with explicit true is Unassigned
// chosen on purpose.
func (s *Service) EnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID) (bool, *uuid.UUID, error) {
	var eid *uuid.UUID
	err := tx.QueryRow(ctx, `select envelope_id from cash_envelope_assignments where transaction_id = $1 and user_id = $2`, transactionID, uid).Scan(&eid)
	if database.IsNoRows(err) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, eid, nil
}

// SetEnvelopeChoiceInTx records an envelope choice for one of uid's cash
// transactions (explicit), or removes a choice an Automation Rule made
// where there was none (explicit false: its undo). The envelope must belong
// to the transaction's cash account.
func (s *Service) SetEnvelopeChoiceInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, explicit bool, envelopeID *uuid.UUID) error {
	var accountID uuid.UUID
	if err := tx.QueryRow(ctx, `select account_id from transactions where id = $1 and user_id = $2`, transactionID, uid).Scan(&accountID); err != nil {
		if database.IsNoRows(err) {
			return apperr.NotFound("transaction")
		}
		return err
	}
	a, err := loadCashAccount(ctx, tx, uid, accountID, false)
	if err != nil {
		return err
	}
	var from *uuid.UUID
	if err := tx.QueryRow(ctx, `select envelope_id from cash_envelope_assignments where transaction_id = $1`, transactionID).Scan(&from); err != nil &&
		!database.IsNoRows(err) {
		return err
	}
	if !explicit {
		var cleared bool
		if err := tx.QueryRow(ctx, `select montra.automation_clear_cash_envelope($1)`, transactionID).Scan(&cleared); err != nil {
			return err
		}
		if !cleared {
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from cash_envelope_assignments where transaction_id = $1)`, transactionID).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return apperr.Rule("envelope_choice_kept", "This envelope choice was not made by a rule, so it stays.", nil)
			}
			return nil
		}
	} else {
		if envelopeID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from cash_envelopes where id = $1 and account_id = $2 and user_id = $3)`,
				*envelopeID, a.ID, uid).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return apperr.Rule("envelope_other_account", "Choose an envelope of this transaction's cash account.", nil)
			}
		}
		if _, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)
			on conflict (transaction_id) do update set account_id = excluded.account_id, envelope_id = excluded.envelope_id`,
			transactionID, uid, a.ID, envelopeID); err != nil {
			return err
		}
	}
	// The rule acts for the person whose request created or edited the
	// transaction (the worker has no identity: imports, recurring).
	var actor *uuid.UUID
	if err := tx.QueryRow(ctx, `select montra.current_user_id()`).Scan(&actor); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: actor, ActorKind: "system", EntityType: "cash_drawer", EntityID: &a.ID,
		Action: "envelope_assigned", Changes: map[string]any{"transaction_id": transactionID, "from": from, "to": envelopeID, "explicit": explicit,
			"by": "automation"}})
}
