// Package privacy implements data export, account closure and account
// deletion (spec §4.1, §18 "Account deletion", ADR-021/022). Deletion is a
// durable, resumable job: sessions and integrations are revoked, stored
// objects removed, personal records deleted, shared group records retained
// for other members but anonymized, and completion reported.
package privacy

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/files"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/email"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/observability"
	"montra/backend/internal/platform/ratelimit"
	"montra/backend/internal/platform/storage"
)

// Job types.
const (
	JobExport        = "privacy.export"
	JobDeletionDue   = "privacy.deletion_due"
	JobDeleteAccount = "privacy.delete_account"
)

// Service implements privacy workflows.
type Service struct {
	DB     *database.DB
	Cfg    *config.Config
	Store  storage.Store
	Files  *files.Service
	IPSalt string
	Sender email.Sender
	// Metrics exposes the overdue-deletion backlog (optional).
	Metrics *observability.Metrics
	// Integrations revokes provider access before tokens are deleted
	// (best effort; nil when no integration service is wired).
	Integrations interface {
		RevokeAllForUser(ctx context.Context, uid uuid.UUID) error
	}
	// ExportExtra adds sections a feature builds itself (for example Money
	// Map, whose content is decrypted for its owner's own export).
	ExportExtra []ExportSection
	// DeletionSteps resolve shared records a feature keeps for other people
	// (for example kitty settlements only the deleted person could confirm,
	// ADR-056). They run during account deletion after the group
	// memberships ended ("Deleted member") and before personal records go,
	// each in its own system transaction recorded as a step.
	DeletionSteps []DeletionStep
}

// DeletionStep is one feature's part of account deletion.
type DeletionStep struct {
	Name string
	Run  func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error
}

// ExportSection is one JSON file of the data export built by a feature.
type ExportSection struct {
	Name string
	Rows func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error)
}

// ExportDTO is a data export request.
type ExportDTO struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status" enum:"queued,running,completed,failed,expired"`
	Format      string     `json:"format"`
	FileID      *uuid.UUID `json:"file_id,omitempty" doc:"Download via GET /files/{file_id}/access when completed"`
	ErrorCode   *string    `json:"error_code,omitempty"`
	RequestedAt time.Time  `json:"requested_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// exportCols reads an export; a completed export whose download window
// passed reads as expired.
const exportCols = `id, case when status = 'completed' and expires_at < now() then 'expired' else status end, format, file_id, error_code,
	requested_at, completed_at, expires_at`

func scanExport(r pgx.Row) (*ExportDTO, error) {
	var e ExportDTO
	err := r.Scan(&e.ID, &e.Status, &e.Format, &e.FileID, &e.ErrorCode, &e.RequestedAt, &e.CompletedAt, &e.ExpiresAt)
	return &e, err
}

// RequestExport queues an export (reusing an in-progress one).
func (s *Service) RequestExport(ctx context.Context) (*ExportDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *ExportDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		e, err := scanExport(tx.QueryRow(ctx, `select `+exportCols+` from data_exports where user_id = $1 and status in ('queued','running')
			order by requested_at desc limit 1`, uid))
		if err == nil {
			out = e
			return nil
		}
		if !database.IsNoRows(err) {
			return err
		}
		out, err = scanExport(tx.QueryRow(ctx, `insert into data_exports (user_id) values ($1) returning `+exportCols, uid))
		if err != nil {
			return err
		}
		id, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobExport, UserID: &uid, Payload: map[string]string{"export_id": out.ID.String()},
			DedupeKey: "export:" + out.ID.String(), Priority: 120})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update data_exports set job_id = $2 where id = $1`, out.ID, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "data_export", EntityID: &out.ID, Action: "requested"})
	})
	return out, database.MapError(err)
}

// GetExport returns one export.
func (s *Service) GetExport(ctx context.Context, id uuid.UUID) (*ExportDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *ExportDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = scanExport(tx.QueryRow(ctx, `select `+exportCols+` from data_exports where id = $1 and user_id = $2`, id, uid))
		if database.IsNoRows(err) {
			return apperr.NotFound("export")
		}
		return err
	})
	return out, database.MapError(err)
}

// ListExports lists the caller's exports, newest first.
func (s *Service) ListExports(ctx context.Context) ([]ExportDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []ExportDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+exportCols+` from data_exports where user_id = $1 order by requested_at desc, id desc limit 50`, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e, err := scanExport(rows)
			if err != nil {
				return err
			}
			out = append(out, *e)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

// exportSections lists the user's own data. Secrets (password hashes, MFA
// secrets, session/token hashes, provider tokens, push keys) are excluded.
var exportSections = []struct{ name, sql string }{
	{"account", `select to_jsonb(u) - 'email_normalized' from users u where id = $1`},
	{"profile", `select to_jsonb(p) from profiles p where user_id = $1`},
	{"preferences", `select to_jsonb(p) from user_preferences p where user_id = $1`},
	{"consents", `select to_jsonb(c) from user_consents c where user_id = $1`},
	{"sessions", `select to_jsonb(s) - 'access_token_hash' - 'refresh_token_hash' from user_sessions s where user_id = $1`},
	{"security_events", `select to_jsonb(e) from security_events e where user_id = $1`},
	{"accounts", `select to_jsonb(a) from financial_accounts a where user_id = $1`},
	{"payment_methods", `select to_jsonb(p) from payment_methods p where user_id = $1`},
	{"categories", `select to_jsonb(c) from categories c where user_id = $1`},
	{"category_rules", `select to_jsonb(r) from category_rules r where user_id = $1`},
	{"tags", `select to_jsonb(t) from tags t where user_id = $1`},
	{"merchants", `select to_jsonb(m) from merchants m where user_id = $1`},
	{"merchant_aliases", `select to_jsonb(m) from merchant_aliases m where user_id = $1`},
	{"transactions", `select to_jsonb(t) from transactions t where user_id = $1`},
	{"transaction_tags", `select to_jsonb(t) from transaction_tags t where user_id = $1`},
	{"transaction_splits", `select to_jsonb(s) from transaction_splits s where user_id = $1 order by transaction_id, position`},
	{"transfers", `select to_jsonb(t) from transfers t where user_id = $1`},
	{"transfer_conversions", `select to_jsonb(c) from transfer_conversions c where user_id = $1`},
	{"transfer_pair_dismissals", `select to_jsonb(d) from transfer_pair_dismissals d where user_id = $1`},
	{"ledger_entries", `select to_jsonb(l) from account_ledger_entries l where user_id = $1`},
	{"transaction_audit", `select to_jsonb(a) from transaction_audit_events a where user_id = $1`},
	{"saved_filters", `select to_jsonb(f) from saved_filters f where user_id = $1`},
	{"fx_rates_manual", `select to_jsonb(r) from fx_rates r where user_id = $1`},
	{"files", `select to_jsonb(f) - 'upload_token_hash' - 'bucket' - 'object_key' from files f where owner_user_id = $1`},
	{"receipts", `select to_jsonb(r) from receipts r where user_id = $1`},
	{"receipt_extractions", `select to_jsonb(r) from receipt_extractions r where user_id = $1`},
	{"receipt_line_items", `select to_jsonb(r) from receipt_line_items r where user_id = $1`},
	{"imports", `select to_jsonb(b) from import_batches b where user_id = $1`},
	{"import_rows", `select to_jsonb(r) - 'raw' from import_rows r where user_id = $1`},
	{"reconciliations", `select to_jsonb(r) from account_reconciliations r where user_id = $1`},
	// Cash Drawer: counts with their denomination lines and recorded transactions, envelopes, their moves
	// and the envelope chosen per cash transaction, reminder settings and your own denominations.
	{"cash_counts", `select to_jsonb(c) || jsonb_build_object('lines', coalesce((select jsonb_agg(to_jsonb(l) - 'user_id' order by l.position)
		from cash_count_lines l where l.count_id = c.id), '[]'::jsonb), 'transactions', coalesce((select jsonb_agg(to_jsonb(x) - 'user_id')
		from cash_count_transactions x where x.count_id = c.id), '[]'::jsonb)) from cash_counts c where user_id = $1`},
	{"cash_envelopes", `select to_jsonb(e) from cash_envelopes e where user_id = $1`},
	{"cash_envelope_moves", `select to_jsonb(m) from cash_envelope_moves m where user_id = $1`},
	{"cash_envelope_assignments", `select to_jsonb(a) from cash_envelope_assignments a where user_id = $1`},
	{"cash_drawer_settings", `select to_jsonb(s) from cash_drawer_settings s where user_id = $1`},
	{"cash_denominations", `select to_jsonb(d) from cash_denomination_prefs d where user_id = $1`},
	{"budgets", `select to_jsonb(b) from budgets b where owner_user_id = $1`},
	{"budget_alerts", `select to_jsonb(a) from budget_alerts a where user_id = $1`},
	{"recurring_rules", `select to_jsonb(r) from recurring_rules r where user_id = $1`},
	{"recurring_occurrences", `select to_jsonb(o) from recurring_occurrences o where user_id = $1`},
	{"bills", `select to_jsonb(b) from bills b where user_id = $1`},
	{"subscriptions", `select to_jsonb(s) from subscriptions s where user_id = $1`},
	{"subscription_events", `select to_jsonb(e) from subscription_events e where user_id = $1`},
	{"subscription_payments", `select to_jsonb(p) from subscription_payments p where user_id = $1`},
	{"goals", `select to_jsonb(g) from goals g where owner_user_id = $1`},
	{"goal_contributions", `select to_jsonb(c) from goal_contributions c where user_id = $1`},
	// Think Twice: your wishlist, its price history, the possible purchases
	// found for it, your cooling-off rules, the opinions you asked for (with
	// the answers) and the answers you gave (without the other person's item).
	{"wishlist_items", `select to_jsonb(i) from wishlist_items i where user_id = $1`},
	{"wishlist_price_history", `select to_jsonb(p) from wishlist_price_points p where user_id = $1`},
	{"wishlist_purchase_matches", `select to_jsonb(m) from wishlist_purchase_matches m where user_id = $1`},
	{"wishlist_settings", `select to_jsonb(w) || jsonb_build_object('tiers', coalesce((select jsonb_agg(to_jsonb(t) - 'user_id' order by t.min_amount_minor)
		from wishlist_wait_tiers t where t.user_id = w.user_id), '[]'::jsonb)) from wishlist_settings w where user_id = $1`},
	{"wishlist_category_waits", `select to_jsonb(c) from wishlist_category_waits c where user_id = $1`},
	{"wishlist_buddy_requests", `select to_jsonb(r) from wishlist_buddy_requests r where owner_user_id = $1`},
	{"wishlist_buddy_answers", `select jsonb_build_object('request_id', r.id, 'owner_user_id', r.owner_user_id, 'status', r.status, 'answer', r.answer,
		'comment', r.comment, 'asked_at', r.asked_at, 'answered_at', r.answered_at) from wishlist_buddy_requests r where buddy_user_id = $1`},
	// Lend & Borrow: your IOUs and item loans (your own and those shared with you), with their repayments, proposals,
	// forgiven amounts, reminders and timelines, and your private notes. The other person's notes and their own
	// account links are never included, nor what they did with their own transfer of a declined loan, their Gift
	// Register record of a forgiven amount or their Things I Own item.
	{"lend_borrow_ious", `select to_jsonb(i) - case when (i.direction = 'lent') = (i.owner_user_id = $1) then 'borrower_transaction_id'
		else 'lender_transaction_id' end - case when i.owner_user_id = $1 then '' else 'declined_transfer_kept_at' end from ious i where i.owner_user_id = $1 or (i.visibility = 'shared' and i.status <> 'draft' and i.counterpart_user_id = $1)`},
	{"lend_borrow_repayments", `select to_jsonb(r) - case when (i.direction = 'lent') = (i.owner_user_id = $1) then 'borrower_transaction_id'
		else 'lender_transaction_id' end from iou_repayments r join ious i on i.id = r.iou_id
		where i.owner_user_id = $1 or (i.visibility = 'shared' and i.status <> 'draft' and i.counterpart_user_id = $1)`},
	{"lend_borrow_change_proposals", `select to_jsonb(p) from iou_change_proposals p join ious i on i.id = p.iou_id
		where i.owner_user_id = $1 or (i.visibility = 'shared' and i.status <> 'draft' and i.counterpart_user_id = $1)`},
	{"lend_borrow_forgiven", `select to_jsonb(f) - case when f.forgiven_by = $1 then '' else 'gift_record_id' end from iou_forgivenesses f join ious i on i.id = f.iou_id
		where i.owner_user_id = $1 or (i.visibility = 'shared' and i.status <> 'draft' and i.counterpart_user_id = $1)`},
	{"lend_borrow_reminders", `select to_jsonb(r) from iou_reminders r where r.sender_id = $1 or r.recipient_id = $1`},
	{"lend_borrow_item_loans", `select to_jsonb(l) - case when l.owner_user_id = $1 then '' else 'owned_item_id' end from item_loans l where l.owner_user_id = $1 or (l.visibility = 'shared' and l.counterpart_user_id = $1)`},
	{"lend_borrow_events", `select to_jsonb(e) from lend_borrow_events e where (exists (select 1 from ious i where i.id = e.iou_id
		and (i.owner_user_id = $1 or (i.visibility = 'shared' and i.status <> 'draft' and i.counterpart_user_id = $1)))
		or exists (select 1 from item_loans l where l.id = e.item_loan_id and (l.owner_user_id = $1 or (l.visibility = 'shared' and l.counterpart_user_id = $1))))
		and (e.kind not in ('declined_transfer_voided','declined_transfer_kept') or e.actor_user_id = $1)`},
	{"lend_borrow_notes", `select to_jsonb(n) from lend_borrow_notes n where author_user_id = $1`},
	{"lend_borrow_item_change_proposals", `select to_jsonb(p) from item_loan_change_proposals p join item_loans l on l.id = p.item_loan_id
		where l.owner_user_id = $1 or (l.visibility = 'shared' and l.counterpart_user_id = $1)`},
	// Things I Own: your items with their coverages, documents (the files are listed in files.json), service schedules, services and
	// repairs, readings and check-ins, claims, claim packs, end-of-life records, status history and sent reminders; your settings and
	// the "Track warranty?" prompts you dismissed.
	{"owned_items", `select to_jsonb(i) from owned_items i where user_id = $1`},
	{"owned_item_coverages", `select to_jsonb(c) from owned_item_coverages c where user_id = $1`},
	{"owned_item_documents", `select to_jsonb(d) from owned_item_documents d where user_id = $1`},
	{"owned_item_service_schedules", `select to_jsonb(s) from owned_item_service_schedules s where user_id = $1`},
	{"owned_item_services", `select to_jsonb(s) from owned_item_services s where user_id = $1`},
	{"owned_item_usage", `select to_jsonb(u) from owned_item_usage u where user_id = $1`},
	{"owned_item_claims", `select to_jsonb(c) from owned_item_claims c where user_id = $1`},
	{"owned_item_claim_packs", `select to_jsonb(p) from owned_item_claim_packs p where user_id = $1`},
	{"owned_item_disposals", `select to_jsonb(d) from owned_item_disposals d where user_id = $1`},
	{"owned_item_events", `select to_jsonb(e) from owned_item_events e where user_id = $1`},
	{"owned_item_reminders", `select to_jsonb(r) from owned_item_reminders r where user_id = $1`},
	{"ownership_settings", `select to_jsonb(s) from ownership_settings s where user_id = $1`},
	{"owned_item_prompt_dismissals", `select to_jsonb(d) from owned_item_prompt_dismissals d where user_id = $1`},
	// Credit Card Manager: the cards you manage (settings, APR and minimum-due rule), every statement you recorded (voided ones
	// included) with every revision, fee tags (removed ones included), card EMIs and sent reminders.
	{"credit_cards", `select to_jsonb(c) from credit_cards c where user_id = $1`},
	{"card_statements", `select to_jsonb(s) from card_statements s where user_id = $1`},
	{"card_statement_revisions", `select to_jsonb(r) from card_statement_revisions r where user_id = $1`},
	{"card_fees", `select to_jsonb(f) from card_fees f where user_id = $1`},
	{"card_emis", `select to_jsonb(e) from card_emis e where user_id = $1`},
	{"card_reminders", `select to_jsonb(r) from card_reminders r where user_id = $1`},
	// Loans & EMI Planner: your loans with their events (planned, recorded and voided), the current schedule, the lender tables you
	// entered (every revision), the payments you linked (removed links included), the timeline, sent reminders and planner settings.
	{"loans", `select to_jsonb(l) from loans l where user_id = $1`},
	{"loan_events", `select to_jsonb(e) from loan_events e where user_id = $1`},
	{"loan_installments", `select to_jsonb(i) from loan_installments i where user_id = $1`},
	{"loan_lender_rows", `select to_jsonb(r) from loan_lender_rows r where user_id = $1`},
	{"loan_installment_links", `select to_jsonb(k) from loan_installment_links k where user_id = $1`},
	{"loan_timeline", `select to_jsonb(t) from loan_timeline t where user_id = $1`},
	{"loan_reminders", `select to_jsonb(r) from loan_reminders r where user_id = $1`},
	{"loan_planner_presets", `select to_jsonb(p) from loan_planner_presets p where user_id = $1`},
	// Reimbursement Claims: your claims with their items (and the rates you entered), payments (removed ones included), timeline,
	// claim packs and sent reminders; the expenses you marked reimbursable, your payer labels and your settings.
	{"reimbursement_claims", `select to_jsonb(c) from reimbursement_claims c where user_id = $1`},
	{"reimbursement_claim_items", `select to_jsonb(i) from reimbursement_claim_items i where user_id = $1`},
	{"reimbursement_claim_payments", `select to_jsonb(x) from reimbursement_claim_payments x where user_id = $1`},
	{"reimbursement_claim_events", `select to_jsonb(e) from reimbursement_claim_events e where user_id = $1`},
	{"reimbursement_claim_packs", `select to_jsonb(k) from reimbursement_claim_packs k where user_id = $1`},
	{"reimbursement_claim_reminders", `select to_jsonb(r) from reimbursement_claim_reminders r where user_id = $1`},
	{"reimbursable_expenses", `select to_jsonb(m) from reimbursable_expenses m where user_id = $1`},
	{"reimbursement_payers", `select to_jsonb(p) from reimbursement_payers p where user_id = $1`},
	{"reimbursement_settings", `select to_jsonb(s) from reimbursement_settings s where user_id = $1`},
	// My Price Book: your tracked products with their auto-capture rules, every price point (fuel fill-ups carry their odometer
	// reading and full-tank flag), your settings, the official figures you typed in and the My inflation figures you saved.
	{"price_book_products", `select to_jsonb(p) || jsonb_build_object('capture_rules', coalesce((select jsonb_agg(to_jsonb(r) - 'user_id'
		order by r.position) from price_book_capture_rules r where r.product_id = p.id), '[]'::jsonb)) from price_book_products p where user_id = $1`},
	{"price_book_points", `select to_jsonb(p) || coalesce((select jsonb_build_object('fuel', to_jsonb(f) - 'user_id' - 'point_id')
		from price_book_fuel_fills f where f.point_id = p.id), '{}'::jsonb) from price_book_points p where user_id = $1`},
	{"price_book_settings", `select to_jsonb(s) from price_book_settings s where user_id = $1`},
	{"price_book_benchmarks", `select to_jsonb(b) from price_book_benchmarks b where user_id = $1`},
	{"price_book_inflation_snapshots", `select to_jsonb(x) from price_book_inflation_snapshots x where user_id = $1`},
	// Investments & Net Worth: your holdings (labels and at most the last 4 characters of a number), cash flows and values
	// (voided ones included), settings, sent reminder markers and daily net-worth snapshots.
	{"investment_holdings", `select to_jsonb(h) from investment_holdings h where user_id = $1`},
	{"investment_flows", `select to_jsonb(f) from investment_flows f where user_id = $1`},
	{"investment_values", `select to_jsonb(v) from investment_values v where user_id = $1`},
	{"investment_settings", `select to_jsonb(s) from investment_settings s where user_id = $1`},
	{"investment_reminders", `select to_jsonb(r) from investment_reminders r where user_id = $1`},
	{"net_worth_snapshots", `select to_jsonb(n) from net_worth_snapshots n where user_id = $1`},
	// Insurance Tracker: your policies (labels and at most the last 4 characters of the policy number), their terms, premium
	// payments (removed ones included), document links, claims with their document links, your own cover targets, reminder
	// settings and sent reminder markers.
	{"insurance_policies", `select to_jsonb(p) from insurance_policies p where user_id = $1`},
	{"insurance_policy_terms", `select to_jsonb(t) from insurance_policy_terms t where user_id = $1`},
	{"insurance_premium_payments", `select to_jsonb(p) from insurance_premium_payments p where user_id = $1`},
	{"insurance_policy_documents", `select to_jsonb(d) from insurance_policy_documents d where user_id = $1`},
	{"insurance_claims", `select to_jsonb(c) from insurance_claims c where user_id = $1`},
	{"insurance_claim_documents", `select to_jsonb(d) from insurance_claim_documents d where user_id = $1`},
	{"insurance_cover_targets", `select to_jsonb(t) from insurance_cover_targets t where user_id = $1`},
	{"insurance_settings", `select to_jsonb(s) from insurance_settings s where user_id = $1`},
	{"insurance_reminders", `select to_jsonb(r) from insurance_reminders r where user_id = $1`},
	// Renewals and Documents: your documents (labels and at most the last 4 characters of the number) and the sent
	// reminder markers.
	{"renewal_documents", `select to_jsonb(d) from renewal_documents d where user_id = $1`},
	{"renewal_reminders", `select to_jsonb(r) from renewal_reminders r where user_id = $1`},
	// Household Help and Daily Hisaab: your helpers and daily supplies, their rates, the days you marked and the money
	// entries (advances, bonuses, deductions, payments).
	{"hisaab_items", `select to_jsonb(i) from hisaab_items i where user_id = $1`},
	{"hisaab_rates", `select to_jsonb(r) from hisaab_rates r where user_id = $1`},
	{"hisaab_days", `select to_jsonb(d) from hisaab_days d where user_id = $1`},
	{"hisaab_entries", `select to_jsonb(e) from hisaab_entries e where user_id = $1`},
	// Cash-flow Forecast: your settings (horizon, pending, alerts), per-account options (spending account, buffer, default
	// account), planned items (done and removed ones included), and the low-balance alert markers.
	{"forecast_settings", `select to_jsonb(s) from forecast_settings s where user_id = $1`},
	{"forecast_account_settings", `select to_jsonb(s) from forecast_account_settings s where user_id = $1`},
	{"forecast_planned_items", `select to_jsonb(p) from forecast_planned_items p where user_id = $1`},
	{"forecast_low_alerts", `select to_jsonb(a) from forecast_low_alerts a where user_id = $1`},
	{"forecast_alert_runs", `select to_jsonb(r) from forecast_alert_runs r where user_id = $1`},
	// Money Health Check: your settings (changed thresholds, liquid-account source, hidden measures, the monthly notice), the
	// accounts you chose as liquid, the categories you chose as essential, when you first and last opened it, and every snapshot
	// (figures, bands and thresholds; never the records behind them).
	{"health_check_settings", `select to_jsonb(s) from health_check_settings s where user_id = $1`},
	{"health_check_liquid_accounts", `select to_jsonb(l) from health_check_liquid_accounts l where user_id = $1`},
	{"health_check_essential_categories", `select to_jsonb(e) from health_check_essential_categories e where user_id = $1`},
	{"health_check_activity", `select to_jsonb(a) from health_check_activity a where user_id = $1`},
	{"health_check_snapshots", `select to_jsonb(x) from health_check_snapshots x where user_id = $1`},
	// Tax Saver: your settings, financial years (senior choices, lock and its snapshot), entries (removed ones included, with at
	// most the last 4 characters of a reference), proof attachments (the files are in "files"), decisions on pulled sources,
	// generated rent receipts and proof packs, and sent reminder markers.
	{"tax_saver_settings", `select to_jsonb(x) from tax_saver_settings x where user_id = $1`},
	{"tax_saver_years", `select to_jsonb(y) from tax_saver_years y where user_id = $1`},
	{"tax_saver_entries", `select to_jsonb(e) from tax_saver_entries e where user_id = $1`},
	{"tax_saver_entry_proofs", `select to_jsonb(p) from tax_saver_entry_proofs p where user_id = $1`},
	{"tax_saver_sources", `select to_jsonb(x) from tax_saver_sources x where user_id = $1`},
	{"tax_saver_documents", `select to_jsonb(d) from tax_saver_documents d where user_id = $1`},
	{"tax_saver_reminders", `select to_jsonb(r) from tax_saver_reminders r where user_id = $1`},
	// Year in Review: your settings and the recap notifications already sent. The recaps themselves are computed from your
	// records on request and never stored, so the records above already hold everything they show.
	{"year_review_settings", `select to_jsonb(x) from year_review_settings x where user_id = $1`},
	{"year_review_notifications", `select to_jsonb(n) from year_review_notifications n where user_id = $1`},
	// Quick Add: your templates (their references are IDs of your own accounts, categories, merchants, payment methods and tags,
	// all exported above; the usage count and last-used time), the version of your pinned list and the suggestions you dismissed.
	{"quick_add_templates", `select to_jsonb(t) from quick_add_templates t where user_id = $1`},
	{"quick_add_settings", `select to_jsonb(x) from quick_add_settings x where user_id = $1`},
	{"quick_add_suggestion_dismissals", `select to_jsonb(d) from quick_add_suggestion_dismissals d where user_id = $1`},
	// Gift Register: your own register (settings, relation amounts, co-editor), its family cards, events, gifts, envelope
	// counts and seasons with their budgets and alerts. Entries you added to a register you co-edit belong to its owner.
	{"gift_register", `select to_jsonb(r) || jsonb_build_object('relation_amounts', coalesce((select jsonb_agg(to_jsonb(a) - 'register_id'
		order by a.relation, a.currency) from gift_relation_amounts a where a.register_id = r.id), '[]'::jsonb))
		from gift_registers r where r.owner_user_id = $1`},
	{"gift_families", `select to_jsonb(f) from gift_families f join gift_registers r on r.id = f.register_id where r.owner_user_id = $1`},
	{"gift_events", `select to_jsonb(e) from gift_events e join gift_registers r on r.id = e.register_id where r.owner_user_id = $1`},
	// A co-editor's own links (their transaction, forgiveness or owned item) are theirs, not in the owner's export.
	{"gifts", `select to_jsonb(g)
		- case when g.linked_transaction_id is null or exists (select 1 from transactions t where t.id = g.linked_transaction_id and t.user_id = $1)
		       then '' else 'linked_transaction_id' end
		- case when g.added_by_user_id = $1 then '' else 'iou_forgiveness_id' end
		- case when g.added_by_user_id = $1 then '' else 'owned_item_id' end
		from gifts g join gift_registers r on r.id = g.register_id where r.owner_user_id = $1`},
	{"gift_envelope_counts", `select to_jsonb(c) from gift_event_counts c join gift_registers r on r.id = c.register_id where r.owner_user_id = $1`},
	{"gift_seasons", `select to_jsonb(s) || jsonb_build_object('budgets', coalesce((select jsonb_agg(jsonb_build_object('currency', b.currency,
		'amount_minor', b.amount_minor) order by b.currency) from gift_season_budgets b where b.season_id = s.id), '[]'::jsonb))
		from gift_seasons s join gift_registers r on r.id = s.register_id where r.owner_user_id = $1`},
	// Co-editor invitations you sent (from your register) or received. Season alerts are in budget_alerts.
	{"gift_register_invitations", `select to_jsonb(i) from gift_register_invitations i where i.invitee_user_id = $1
		or i.register_id in (select id from gift_registers where owner_user_id = $1)`},
	// Kitty — Group Pool: kitties you hold, created or are in, your pledges, your contributions (with your own links), close-plan
	// settlements you pay or receive, positions you moved into group balances and your ledger entries.
	{"kitties", `select to_jsonb(k) - 'close_plan' from kitties k where k.holder_user_id = $1 or k.created_by = $1
		or exists (select 1 from kitty_members m where m.kitty_id = k.id and m.user_id = $1)`},
	{"kitty_pledges", `select to_jsonb(p) from kitty_pledges p where user_id = $1`},
	{"kitty_contributions", `select to_jsonb(c) || jsonb_build_object('my_transaction_ids', coalesce((select jsonb_agg(l.transaction_id)
		from kitty_transaction_links l where l.contribution_id = c.id and l.user_id = $1), '[]'::jsonb))
		from kitty_contributions c where c.contributor_user_id = $1 or c.recorded_by = $1`},
	{"kitty_settlements", `select to_jsonb(s) || jsonb_build_object('my_transaction_ids', coalesce((select jsonb_agg(l.transaction_id)
		from kitty_transaction_links l where l.settlement_id = s.id and l.user_id = $1), '[]'::jsonb))
		from kitty_settlements s where s.payer_user_id = $1 or s.payee_user_id = $1`},
	{"kitty_position_moves", `select to_jsonb(m) from kitty_position_moves m where m.user_id = $1 or m.holder_user_id = $1`},
	{"kitty_entries", `select to_jsonb(e) from kitty_entries e where e.user_id = $1`},
	// Your answers to donate/treat closes (approved or declined, every close round).
	{"kitty_close_approvals", `select to_jsonb(a) from kitty_close_approvals a where a.user_id = $1`},
	{"kitty_holder_accounts", `select to_jsonb(a) from kitty_holder_accounts a where a.user_id = $1`},
	// Automation Rules: your rules (deleted ones too, as history names them) with every saved version, apply-to-past runs, each time a
	// rule matched a transaction with the fields it changed (old and new values and undo state), group proposals, and the fields of your
	// transactions you set by hand.
	{"automation_rules", `select to_jsonb(r) || jsonb_build_object('versions', coalesce((select jsonb_agg(to_jsonb(v) - 'user_id' order by v.version)
		from automation_rule_versions v where v.rule_id = r.id), '[]'::jsonb)) from automation_rules r where r.user_id = $1`},
	{"automation_runs", `select to_jsonb(r) from automation_runs r where r.user_id = $1`},
	{"automation_applications", `select to_jsonb(a) || jsonb_build_object('changes', coalesce((select jsonb_agg(to_jsonb(c) - 'user_id' order by c.id)
		from automation_changes c where c.application_id = a.id), '[]'::jsonb)) from automation_applications a where a.user_id = $1`},
	{"automation_suggestions", `select to_jsonb(s) from automation_suggestions s where s.user_id = $1`},
	{"automation_manual_fields", `select to_jsonb(m) from automation_manual_fields m where m.user_id = $1`},
	{"group_memberships", `select jsonb_build_object('group_id', m.group_id, 'group_name', g.name, 'role', m.role, 'status', m.status,
		'joined_at', m.joined_at) from group_members m join groups g on g.id = m.group_id where m.user_id = $1`},
	{"group_expense_shares", `select to_jsonb(s) from group_expense_shares s where user_id = $1`},
	{"group_expense_payments", `select to_jsonb(p) from group_expense_payers p where user_id = $1`},
	// Saved splits you made, with their people and values (members see them in the group).
	{"group_split_presets", `select to_jsonb(p) || jsonb_build_object('members', coalesce((select jsonb_agg(jsonb_build_object('user_id', m.user_id,
		'value', m.value) order by m.position) from group_split_preset_members m where m.preset_id = p.id), '[]'::jsonb))
		from group_split_presets p where p.created_by = $1`},
	{"settlements", `select to_jsonb(s) from settlements s where payer_user_id = $1 or payee_user_id = $1`},
	// Import from Splitwise: imports you started, confirmed or undid (a draft keeps its parsed file). The records they created are
	// group records, exported above with your shares, payments and settlements.
	{"splitwise_imports", `select to_jsonb(b) from splitwise_import_batches b where created_by = $1 or imported_by = $1 or undone_by = $1`},
	{"friends", `select jsonb_build_object('friend_id', friend_id, 'since', created_at) from user_connections where user_id = $1`},
	{"blocks", `select to_jsonb(b) from user_blocks b where blocker_id = $1`},
	// Contact discovery: which of your identifiers are stored as hashes and since when (the phone number itself is in profile.json).
	{"contact_discovery", `select jsonb_build_object('kind', kind, 'created_at', created_at) from user_contact_hashes where user_id = $1`},
	{"community_posts", `select to_jsonb(p) from community_posts p where author_id = $1`},
	{"community_comments", `select to_jsonb(c) from community_comments c where author_id = $1`},
	// Images on your posts: order and alt text; the image files are listed in files.json.
	{"community_post_media", `select to_jsonb(m) from community_post_media m join community_posts p on p.id = m.post_id where p.author_id = $1`},
	{"challenge_participation", `select to_jsonb(c) from challenge_participants c where user_id = $1`},
	{"challenge_progress", `select to_jsonb(c) from challenge_progress_events c where user_id = $1`},
	{"notifications", `select to_jsonb(n) from notifications n where user_id = $1`},
	{"notification_preferences", `select to_jsonb(n) from notification_preferences n where user_id = $1`},
	{"ai_conversations", `select to_jsonb(c) from ai_conversations c where user_id = $1`},
	{"ai_messages", `select to_jsonb(m) from ai_messages m where user_id = $1`},
	{"insights", `select to_jsonb(i) from insights i where user_id = $1`},
	{"reports", `select to_jsonb(r) from reports r where user_id = $1`},
	{"search_history", `select to_jsonb(h) from search_history h where user_id = $1`},
	{"audit_events", `select to_jsonb(a) from audit_events a where user_id = $1`},
	{"integration_connections", `select to_jsonb(c) - 'token_ciphertext' - 'oauth_state_hash' from integration_connections c where user_id = $1`},
}

func (s *Service) runExport(ctx context.Context, exportID uuid.UUID) error {
	var uid uuid.UUID
	var status string
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select user_id, status from data_exports where id = $1`, exportID).Scan(&uid, &status)
	})
	if database.IsNoRows(err) || status == "completed" {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.setExport(ctx, exportID, "running", nil, nil); err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "montra-export-*.zip")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	zw := zip.NewWriter(tmp)
	manifest := map[string]any{"generated_at": time.Now().UTC(), "user_id": uid, "format_version": 1,
		"notes":    "Amounts are integer minor units with ISO 4217 currency codes. Secrets (password hashes, MFA secrets, tokens) are excluded. Stored documents are listed in files.json and can be downloaded from the app.",
		"sections": []string{}}
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		for _, sec := range exportSections {
			rows, err := tx.Query(ctx, sec.sql, uid)
			if err != nil {
				return fmt.Errorf("export %s: %w", sec.name, err)
			}
			var items []json.RawMessage
			for rows.Next() {
				var b json.RawMessage
				if err := rows.Scan(&b); err != nil {
					rows.Close()
					return err
				}
				items = append(items, b)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if items == nil {
				items = []json.RawMessage{}
			}
			w, err := zw.Create(sec.name + ".json")
			if err != nil {
				return err
			}
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			if err := enc.Encode(items); err != nil {
				return err
			}
			manifest["sections"] = append(manifest["sections"].([]string), sec.name)
		}
		for _, sec := range s.ExportExtra {
			items, err := sec.Rows(ctx, tx, uid)
			if err != nil {
				return fmt.Errorf("export %s: %w", sec.Name, err)
			}
			w, err := zw.Create(sec.Name + ".json")
			if err != nil {
				return err
			}
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			if err := enc.Encode(items); err != nil {
				return err
			}
			manifest["sections"] = append(manifest["sections"].([]string), sec.Name)
		}
		return nil
	})
	if err != nil {
		code := "export_failed"
		_ = s.setExport(ctx, exportID, "failed", nil, &code)
		return err
	}
	mw, _ := zw.Create("manifest.json")
	_ = json.NewEncoder(mw).Encode(manifest)
	if err := zw.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	st, _ := os.Stat(tmp.Name())
	key := storage.NewKey()
	if err := s.Store.Put(ctx, storage.AreaExports, key, tmp.Name(), "application/zip"); err != nil {
		return jobs.WithCode("storage_unavailable", err)
	}
	expires := time.Now().Add(s.Cfg.Product.Retention.ExportFiles)
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var fileID uuid.UUID
		if err := tx.QueryRow(ctx, `insert into files (owner_user_id, storage_area, provider, bucket, object_key, purpose, original_filename,
			detected_mime, extension, size_bytes, status, retention_until, scan_status)
			values ($1,'exports',$2,$3,$4,'user_export',$5,'application/zip','zip',$6,'ready',$7,'skipped') returning id`,
			uid, s.Store.Provider(), s.Store.Bucket(storage.AreaExports), key, "montra-export-"+time.Now().UTC().Format("20060102")+".zip",
			st.Size(), expires).Scan(&fileID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update data_exports set status = 'completed', file_id = $2, completed_at = now(), expires_at = $3 where id = $1`,
			exportID, fileID, expires); err != nil {
			return err
		}
		_, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: "export", EventType: "data_export_ready",
			Title: "Your data export is ready", Body: "Download it from Settings → Privacy before it expires.",
			DeepLink: "/settings/privacy?export=" + exportID.String(), EntityType: "data_export", EntityID: &exportID,
			DedupeKey: "export_ready:" + exportID.String()})
		return err
	})
}

func (s *Service) setExport(ctx context.Context, id uuid.UUID, status string, fileID *uuid.UUID, code *string) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update data_exports set status = $2, file_id = coalesce($3, file_id), error_code = $4 where id = $1`, id, status, fileID, code)
		return err
	})
}

// GroupImpactDTO is one group the deletion changes: its code and params
// localize the English text.
type GroupImpactDTO struct {
	Code   string            `json:"code" enum:"ownership_transfer,group_deleted"`
	Params map[string]string `json:"params" doc:"group_id, group_name and outcome (ownership_transfer or deleted)"`
	Text   string            `json:"text" doc:"English"`
}

// DeletionDTO is the deletion request status and disclosure.
type DeletionDTO struct {
	ID               *uuid.UUID       `json:"id,omitempty"`
	Status           string           `json:"status" enum:"none,scheduled,cancelled,processing,completed,failed"`
	RequestedAt      *time.Time       `json:"requested_at,omitempty"`
	ScheduledFor     *time.Time       `json:"scheduled_for,omitempty"`
	CompletedAt      *time.Time       `json:"completed_at,omitempty"`
	Consequences     []string         `json:"consequences" doc:"English; localize with consequence_codes (same order)"`
	ConsequenceCodes []string         `json:"consequence_codes" doc:"Stable codes for consequences, same order: signed_out_and_integrations_revoked, personal_records_deleted, documents_removed, profile_removed_posts_anonymized, irreversible_after_date"`
	Retained         []string         `json:"retained" doc:"Records kept after deletion and why (English; localize with retained_codes, same order)"`
	RetainedCodes    []string         `json:"retained_codes" doc:"Stable codes for retained, same order: shared_group_records_anonymized, security_audit_records_retained"`
	GroupImpact      []string         `json:"group_impact" doc:"English; see group_impact_details"`
	GroupImpactItems []GroupImpactDTO `json:"group_impact_details" doc:"Groups you own, with codes and params (same order as group_impact)"`
}

var consequences = []string{
	"You will be signed out of every device and all active integrations will be revoked.",
	"Your accounts, transactions, budgets, goals, subscriptions, receipts, imports, reports and AI history will be permanently deleted.",
	"Uploaded documents will be removed from storage.",
	"Your profile will be removed; community posts and comments will be anonymized.",
	"This cannot be undone after the scheduled date.",
}

var consequenceCodes = []string{"signed_out_and_integrations_revoked", "personal_records_deleted", "documents_removed",
	"profile_removed_posts_anonymized", "irreversible_after_date"}

var retained = []string{
	"Shared group expense shares and settlements remain so other members' balances stay correct; your name is replaced with \"Deleted member\".",
	"Security and audit records are kept in anonymized form for the documented retention period to meet legal and fraud-prevention obligations.",
}

var retainedCodes = []string{"shared_group_records_anonymized", "security_audit_records_retained"}

// DeletionStatus returns the latest deletion request.
func (s *Service) DeletionStatus(ctx context.Context) (*DeletionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &DeletionDTO{Status: "none", Consequences: consequences, ConsequenceCodes: consequenceCodes, Retained: retained, RetainedCodes: retainedCodes,
		GroupImpact: []string{}, GroupImpactItems: []GroupImpactDTO{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var id uuid.UUID
		var st string
		var req, sch time.Time
		var done *time.Time
		err := tx.QueryRow(ctx, `select id, status, requested_at, scheduled_for, completed_at from account_deletion_requests
			where user_id = $1 order by requested_at desc limit 1`, uid).Scan(&id, &st, &req, &sch, &done)
		if err == nil {
			out.ID, out.Status, out.RequestedAt, out.ScheduledFor, out.CompletedAt = &id, st, &req, &sch, done
		} else if !database.IsNoRows(err) {
			return err
		}
		out.GroupImpactItems, err = groupImpact(ctx, tx, uid)
		for _, g := range out.GroupImpactItems {
			out.GroupImpact = append(out.GroupImpact, g.Text)
		}
		return err
	})
	return out, database.MapError(err)
}

// groupImpact describes ownership transfers deletion would cause.
func groupImpact(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]GroupImpactDTO, error) {
	rows, err := tx.Query(ctx, `select g.id, g.name, (select count(*) from group_members o where o.group_id = g.id and o.status = 'active' and o.user_id <> $1)
		from group_members m join groups g on g.id = m.group_id
		where m.user_id = $1 and m.status = 'active' and m.role = 'owner' and g.status = 'active' order by g.name, g.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupImpactDTO{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		var others int
		if err := rows.Scan(&id, &name, &others); err != nil {
			return nil, err
		}
		g := GroupImpactDTO{Params: map[string]string{"group_id": id.String(), "group_name": name}}
		if others > 0 {
			g.Code, g.Params["outcome"] = "ownership_transfer", "ownership_transfer"
			g.Text = fmt.Sprintf("Ownership of %q will transfer to its longest-standing admin or member.", name)
		} else {
			g.Code, g.Params["outcome"] = "group_deleted", "deleted"
			g.Text = fmt.Sprintf("%q has no other members and will be deleted.", name)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// RequestDeletion schedules account deletion after the grace period.
func (s *Service) RequestDeletion(ctx context.Context, confirm, reason string) (*DeletionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if confirm != "DELETE" {
		return nil, apperr.FieldCode("body.confirm", "confirm_word_mismatch", `Type DELETE to confirm.`, map[string]string{"word": "DELETE"})
	}
	when := time.Now().Add(s.Cfg.Product.Retention.DeletionGrace)
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `insert into account_deletion_requests (user_id, reason, scheduled_for, exceptions)
			values ($1, nullif($2,''), $3, $4) returning id`, uid, strings.TrimSpace(reason), when, mustJSON(retained)).Scan(&id)
		if database.IsUniqueViolation(err, "deletion_one_open") {
			return apperr.ConflictCode("deletion_already_scheduled", "A deletion request is already scheduled.", nil)
		}
		if err != nil {
			return err
		}
		if err := audit.Security(ctx, tx, s.IPSalt, audit.SecurityEvent{UserID: &uid, Type: "account_deletion_requested", Severity: "warning"}); err != nil {
			return err
		}
		_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: "account", EventType: "deletion_scheduled",
			Title: "Account deletion scheduled", Body: "Your account will be deleted on " + when.UTC().Format("2 Jan 2006") + ". You can cancel before then.",
			DeepLink: "/settings/privacy", Priority: "high", DedupeKey: "deletion_scheduled:" + id.String()})
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return s.DeletionStatus(ctx)
}

// CancelDeletion cancels a scheduled deletion.
func (s *Service) CancelDeletion(ctx context.Context) (*DeletionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update account_deletion_requests set status = 'cancelled', cancelled_at = now()
			where user_id = $1 and status = 'scheduled'`, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.ConflictCode("no_deletion_scheduled", "There is no scheduled deletion to cancel.", nil)
		}
		return audit.Security(ctx, tx, s.IPSalt, audit.SecurityEvent{UserID: &uid, Type: "account_deletion_cancelled"})
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return s.DeletionStatus(ctx)
}

// Deactivate closes the account reversibly (signing in again reactivates).
func (s *Service) Deactivate(ctx context.Context) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update users set status = 'deactivated', deactivated_at = now() where id = $1 and status = 'active'`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update user_sessions set revoked_at = now(), revoked_reason = 'logout_all' where user_id = $1 and revoked_at is null`, uid); err != nil {
			return err
		}
		return audit.Security(ctx, tx, s.IPSalt, audit.SecurityEvent{UserID: &uid, Type: "account_deactivated", Severity: "warning"})
	}))
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// RegisterJobs registers worker handlers.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobExport, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			ExportID uuid.UUID `json:"export_id"`
		}
		if err := j.Decode(&p); err != nil {
			return err
		}
		return s.runExport(ctx, p.ExportID)
	}, jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobDeletionDue, func(ctx context.Context, _ jobs.Job) error {
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select id, user_id from account_deletion_requests where status in ('scheduled','processing') and scheduled_for <= now() limit 100`)
			if err != nil {
				return err
			}
			type due struct{ id, user uuid.UUID }
			var list []due
			for rows.Next() {
				var d due
				if err := rows.Scan(&d.id, &d.user); err != nil {
					rows.Close()
					return err
				}
				list = append(list, d)
			}
			rows.Close()
			if s.Metrics != nil {
				var backlog int
				if err := tx.QueryRow(ctx, `select count(*) from account_deletion_requests where status in ('scheduled','processing')
					and scheduled_for <= now() - interval '1 hour'`).Scan(&backlog); err == nil {
					s.Metrics.DeletionBacklog.Set(float64(backlog))
				}
			}
			for _, d := range list {
				uid := d.user
				if _, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobDeleteAccount, UserID: &uid, Payload: map[string]string{"request_id": d.id.String()},
					DedupeKey: "delete_account:" + d.id.String(), MaxAttempts: 20, Priority: 60}); err != nil {
					return err
				}
			}
			return rows.Err()
		})
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobDeleteAccount, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			RequestID uuid.UUID `json:"request_id"`
		}
		if err := j.Decode(&p); err != nil {
			return err
		}
		return s.deleteAccount(ctx, p.RequestID)
	}, jobs.WithTimeout(15*time.Minute), jobs.WithConcurrency(2))
}

// deleteAccount performs the durable deletion workflow. Every step is
// idempotent so retries resume safely.
func (s *Service) deleteAccount(ctx context.Context, requestID uuid.UUID) error {
	var uid uuid.UUID
	var status, addr, locale string
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select r.user_id, r.status, u.email, coalesce(pr.locale, 'en') from account_deletion_requests r
			join users u on u.id = r.user_id left join user_preferences pr on pr.user_id = u.id where r.id = $1`, requestID).Scan(&uid, &status, &addr, &locale)
	})
	if database.IsNoRows(err) || status == "completed" || status == "cancelled" {
		return nil
	}
	if err != nil {
		return err
	}
	step := func(name string, fn func(tx pgx.Tx) error) error {
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			if err := fn(tx); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `update account_deletion_requests set steps = steps || jsonb_build_object($2::text, now()) where id = $1`, requestID, name)
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "account deletion step failed", slog.String("step", name), slog.Any("error", err))
			return jobs.WithCode("deletion_step_"+name, err)
		}
		return nil
	}
	// 1. Revoke provider access while tokens still exist (best effort:
	// local access ends below regardless), then block access.
	if s.Integrations != nil {
		if err := s.Integrations.RevokeAllForUser(ctx, uid); err != nil {
			slog.WarnContext(ctx, "provider revoke during deletion failed", slog.String("error_code", "integration_revoke_failed"))
		}
	}
	if err := step("block_access", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update account_deletion_requests set status = 'processing', started_at = coalesce(started_at, now()) where id = $1`, requestID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update users set status = 'pending_deletion' where id = $1 and status <> 'deleted'`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update user_sessions set revoked_at = now(), revoked_reason = 'account_deleted' where user_id = $1 and revoked_at is null`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from push_endpoints where user_id = $1`, uid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update integration_connections set status = 'revoked', consent_revoked_at = now(), token_ciphertext = null
			where user_id = $1`, uid)
		return err
	}); err != nil {
		return err
	}
	// 2. Remove stored objects (Appwrite in hosted environments).
	if _, err := s.Files.PurgeUserFiles(ctx, uid); err != nil {
		return jobs.WithCode("deletion_files", err)
	}
	// 3. Group ownership transfer / archival (ADR-022).
	if err := step("groups", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select group_id from group_members where user_id = $1 and role = 'owner' and status = 'active'`, uid)
		if err != nil {
			return err
		}
		var owned []uuid.UUID
		for rows.Next() {
			var g uuid.UUID
			if err := rows.Scan(&g); err != nil {
				rows.Close()
				return err
			}
			owned = append(owned, g)
		}
		rows.Close()
		for _, g := range owned {
			var heir *uuid.UUID
			err := tx.QueryRow(ctx, `select user_id from group_members where group_id = $1 and status = 'active' and user_id <> $2
				order by (role = 'admin') desc, joined_at asc limit 1`, g, uid).Scan(&heir)
			if database.IsNoRows(err) {
				if _, err := tx.Exec(ctx, `update groups set status = 'deleted', deleted_at = now() where id = $1`, g); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else {
				if _, err := tx.Exec(ctx, `update group_members set role = 'member', status = 'left', left_at = now() where group_id = $1 and user_id = $2`, g, uid); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `update group_members set role = 'owner' where group_id = $1 and user_id = $2`, g, *heir); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `insert into group_activity_events (group_id, kind, entity_type, summary) values ($1,'ownership_transferred','group',
					jsonb_build_object('reason','account_deleted'))`, g); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `update group_members set status = 'left', left_at = coalesce(left_at, now()), display_name_snapshot = 'Deleted member'
			where user_id = $1`, uid)
		return err
	}); err != nil {
		return err
	}
	// 3b. Shared records other features resolve for the people who stay.
	for _, d := range s.DeletionSteps {
		d := d
		if err := step(d.Name, func(tx pgx.Tx) error { return d.Run(ctx, tx, uid) }); err != nil {
			return err
		}
	}
	// 4. Delete personal records (children cascade) and anonymize community content.
	if err := step("personal_data", func(tx pgx.Tx) error {
		for _, q := range []string{
			// Shared (group-scoped) planning records stay with the group: reassign to its owner.
			`update budgets b set owner_user_id = m.user_id from group_members m where b.owner_user_id = $1 and b.group_id is not null
				and m.group_id = b.group_id and m.role = 'owner' and m.status = 'active' and m.user_id <> $1`,
			`update goals g set owner_user_id = m.user_id from group_members m where g.owner_user_id = $1 and g.group_id is not null
				and m.group_id = g.group_id and m.role = 'owner' and m.status = 'active' and m.user_id <> $1`,
			`update bills b set user_id = m.user_id, payment_account_id = null from group_members m where b.user_id = $1 and b.group_id is not null
				and m.group_id = b.group_id and m.role = 'owner' and m.status = 'active' and m.user_id <> $1`,
			`update recurring_rules r set user_id = m.user_id, account_id = null, to_account_id = null, payment_method_id = null, category_id = null, merchant_id = null
				from group_members m where r.user_id = $1 and r.group_id is not null and m.group_id = r.group_id and m.role = 'owner' and m.status = 'active' and m.user_id <> $1`,
			`update recurring_occurrences o set user_id = r.user_id from recurring_rules r where o.rule_id = r.id and o.user_id = $1 and r.user_id <> $1`,
			`update subscriptions s set user_id = m.user_id, payment_account_id = null, payment_method_id = null, merchant_id = null, category_id = null
				from group_members m where s.user_id = $1 and s.group_id is not null and m.group_id = s.group_id and m.role = 'owner' and m.status = 'active' and m.user_id <> $1`,
			`delete from reconciliation_candidate_sets where user_id = $1`,
			// Cash Drawer is private: counts (lines and links cascade), envelopes, moves, choices and settings go.
			`delete from cash_count_transactions where user_id = $1`,
			`delete from cash_counts where user_id = $1`,
			`delete from cash_envelope_assignments where user_id = $1`,
			`delete from cash_envelope_moves where user_id = $1`,
			`delete from cash_envelopes where user_id = $1`,
			`delete from cash_drawer_settings where user_id = $1`,
			`delete from cash_denomination_prefs where user_id = $1`,
			`delete from reconciliation_matches where user_id = $1`,
			`delete from import_batches where user_id = $1`,
			// Import from Splitwise: drafts you started go; imported batches stay with the group (its records follow the group rules)
			// without your name on them or the file name you uploaded.
			`delete from splitwise_import_batches where created_by = $1 and status in ('draft','discarded')`,
			`update splitwise_import_batches set created_by = null, file_name = null, file_id = null where created_by = $1`,
			`update splitwise_import_batches set imported_by = null where imported_by = $1`,
			`update splitwise_import_batches set undone_by = null where undone_by = $1`,
			`delete from receipts where user_id = $1`,
			// Think Twice is private: items (price history, possible purchases and
			// the requests you made cascade) and rules are deleted. Requests others
			// sent you are closed and your comments cleared; an answer you already
			// gave stays with its owner, shown as from "Deleted member"
			// (buddy_deleted: party_kind deleted); sharing the decision with you ends.
			`update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = coalesce(withdrawn_at, now()) where buddy_user_id = $1 and status = 'pending'`,
			`update wishlist_buddy_requests set comment = null where buddy_user_id = $1 and comment is not null`,
			`update wishlist_buddy_requests set buddy_deleted = true, share_decision = false where buddy_user_id = $1 and (not buddy_deleted or share_decision)`,
			`delete from wishlist_items where user_id = $1`,
			`delete from wishlist_settings where user_id = $1`,
			// My Price Book is private: products go (auto-capture rules, price points and fuel fill-ups cascade), with the settings,
			// official figures and saved inflation figures. Before Things I Own, whose vehicles fuel products link to.
			`delete from price_book_products where user_id = $1`,
			`delete from price_book_settings where user_id = $1`,
			`delete from price_book_benchmarks where user_id = $1`,
			`delete from price_book_inflation_snapshots where user_id = $1`,
			// Investments & Net Worth is private: flows and values, then holdings (renewals cascade), settings, reminder
			// markers and net-worth snapshots. Before transactions and accounts, which flows and holdings link to.
			`delete from investment_flows where user_id = $1`,
			`delete from investment_values where user_id = $1`,
			`delete from investment_holdings where user_id = $1`,
			`delete from investment_settings where user_id = $1`,
			`delete from investment_reminders where user_id = $1`,
			`delete from net_worth_snapshots where user_id = $1`,
			// The Insurance Tracker is private: policies go (terms, premium payments, document links and claims cascade), with the
			// cover targets, settings and reminder markers. Before transactions and Things I Own, which payments, claims and motor
			// policies link to.
			`delete from insurance_policies where user_id = $1`,
			`delete from insurance_cover_targets where user_id = $1`,
			`delete from insurance_settings where user_id = $1`,
			`delete from insurance_reminders where user_id = $1`,
			// Renewals and Documents is private: documents go, with their reminder markers.
			`delete from renewal_reminders where user_id = $1`,
			`delete from renewal_documents where user_id = $1`,
			// Household Help and Daily Hisaab is private. Entries first: they link transactions.
			`delete from hisaab_entries where user_id = $1`,
			`delete from hisaab_days where user_id = $1`,
			`delete from hisaab_rates where user_id = $1`,
			`delete from hisaab_items where user_id = $1`,
			// The Cash-flow Forecast is private: planned items, per-account options, settings and alert markers. Before
			// transactions and accounts, which planned items and options link to.
			`delete from forecast_planned_items where user_id = $1`,
			`delete from forecast_account_settings where user_id = $1`,
			`delete from forecast_settings where user_id = $1`,
			`delete from forecast_low_alerts where user_id = $1`,
			`delete from forecast_alert_runs where user_id = $1`,
			// The Money Health Check is private: snapshots, liquid-account and essential-category choices, settings and the
			// opened marker. Before accounts and categories, which the choices link to.
			`delete from health_check_snapshots where user_id = $1`,
			`delete from health_check_liquid_accounts where user_id = $1`,
			`delete from health_check_essential_categories where user_id = $1`,
			`delete from health_check_settings where user_id = $1`,
			`delete from health_check_activity where user_id = $1`,
			// Things I Own is private: items go (coverages, documents, schedules, services, usage, claims, claim packs, end-of-life
			// records, history and reminder markers cascade; links from item loans and wishlist items are cleared), with the settings
			// and dismissed prompts.
			`delete from owned_items where user_id = $1`,
			`delete from ownership_settings where user_id = $1`,
			`delete from owned_item_prompt_dismissals where user_id = $1`,
			// Tax Saver is private: proofs, entries, years, source decisions, generated documents, reminder markers and settings
			// go. Before transactions and files, which entries and documents link to.
			`delete from tax_saver_entry_proofs where user_id = $1`,
			`delete from tax_saver_entries where user_id = $1`,
			`delete from tax_saver_years where user_id = $1`,
			`delete from tax_saver_sources where user_id = $1`,
			`delete from tax_saver_documents where user_id = $1`,
			`delete from tax_saver_reminders where user_id = $1`,
			`delete from tax_saver_settings where user_id = $1`,
			// Year in Review keeps only settings and notification sent-markers (recaps are never stored).
			`delete from year_review_notifications where user_id = $1`,
			`delete from year_review_settings where user_id = $1`,
			// Quick Add is private: templates, the pinned list's version and dismissed suggestions go. Before accounts, which
			// templates point at.
			`delete from quick_add_templates where user_id = $1`,
			`delete from quick_add_settings where user_id = $1`,
			`delete from quick_add_suggestion_dismissals where user_id = $1`,
			// Credit Card Manager is private: cards go (statements and their revisions, fee tags, card EMIs and reminder markers
			// cascade). Before loans, transactions and accounts, which they link to.
			`delete from credit_cards where user_id = $1`,
			// Loans & EMI Planner is private: loans go (events, schedules, lender tables, links, timeline and reminder markers
			// cascade), with the planner settings. Before transactions and accounts, which loans link to.
			`delete from loans where user_id = $1`,
			`delete from loan_planner_presets where user_id = $1`,
			// Reimbursement Claims is private: claims go (items, payments, timeline, claim packs and reminder markers cascade), then
			// the reimbursable marks, payer labels and settings. Before transactions, which claims link to.
			`delete from reimbursement_claims where user_id = $1`,
			`delete from reimbursable_expenses where user_id = $1`,
			`delete from reimbursement_payers where user_id = $1`,
			`delete from reimbursement_settings where user_id = $1`,
			// Lend & Borrow: private records, drafts and loans still waiting for the other person's answer are deleted.
			// Shared records stay with the other person as their private record, with you shown as "Deleted member"
			// (spec §2.6, §9); your notes go and open proposals close. Your linked transactions go below.
			// Kitty: shared kitty records stay for the other members, with you shown as "Deleted member" (spec §9). Your
			// private links (accounts, transactions) go; contributions you reported that were never confirmed are voided,
			// handovers waiting on you are cancelled and drafts you created that never started are cancelled.
			`delete from kitty_transaction_links where user_id = $1`,
			`delete from kitty_holder_accounts where user_id = $1`,
			`update kitty_contributions set status = 'voided', voided_at = now(), void_reason = 'Account deleted', version = version + 1
				where contributor_user_id = $1 and status in ('reported','disputed')`,
			`update kitty_handovers set status = 'cancelled', decided_at = now(), version = version + 1
				where status = 'pending' and $1 in (from_user_id, to_user_id)`,
			`update kitties set state = 'cancelled', cancelled_at = now(), version = version + 1 where state = 'draft' and (created_by = $1 or holder_user_id = $1)`,
			`delete from lend_borrow_notes where author_user_id = $1`,
			`delete from ious where owner_user_id = $1 and (visibility = 'private' or status in ('draft','pending_confirmation'))`,
			`update ious set owner_user_id = counterpart_user_id, counterpart_user_id = null, counterpart_name = 'Deleted member', counterpart_deleted = true,
				visibility = 'private', direction = case direction when 'lent' then 'borrowed' else 'lent' end, reminders_muted_at = null
				where owner_user_id = $1 and visibility = 'shared'`,
			// A group balance move still waiting for you to confirm is withdrawn, not opened: the group settlement is only
			// recorded on confirmation, so opening it would count the same debt in the group and in Lend & Borrow. The group
			// balance stays as it was; the other person sees the move declined with a conversion_cancelled timeline entry.
			`insert into lend_borrow_events (iou_id, actor_user_id, kind, params)
				select id, null, 'conversion_cancelled', '{"reason":"counterpart_deleted"}'::jsonb from ious
				where counterpart_user_id = $1 and origin = 'group_conversion' and status = 'pending_confirmation'`,
			`update ious set status = 'declined', declined_at = now() where counterpart_user_id = $1 and origin = 'group_conversion'
				and status = 'pending_confirmation'`,
			`update ious set counterpart_user_id = null, counterpart_name = 'Deleted member', counterpart_deleted = true, visibility = 'private',
				status = case when status in ('draft','pending_confirmation') then 'open' else status end, reminders_muted_at = null
				where counterpart_user_id = $1`,
			`update iou_change_proposals p set status = 'withdrawn', decided_at = now() from ious i
				where p.iou_id = i.id and p.status = 'pending' and i.counterpart_deleted and $1::uuid is not null`,
			`update item_loans set photo_file_id = null where photo_file_id in (select id from files where owner_user_id = $1)`,
			`update item_loan_change_proposals set photo_file_id = null where photo_file_id in (select id from files where owner_user_id = $1)`,
			`delete from item_loans where owner_user_id = $1 and visibility = 'private'`,
			`update item_loans set owner_user_id = counterpart_user_id, counterpart_user_id = null, counterpart_name = 'Deleted member', counterpart_deleted = true,
				visibility = 'private', direction = case direction when 'lent' then 'borrowed' else 'lent' end,
				acknowledgement = case when acknowledgement = 'pending' then 'not_needed' else acknowledgement end
				where owner_user_id = $1 and visibility = 'shared'`,
			`update item_loans set counterpart_user_id = null, counterpart_name = 'Deleted member', counterpart_deleted = true, visibility = 'private',
				acknowledgement = case when acknowledgement = 'pending' then 'not_needed' else acknowledgement end where counterpart_user_id = $1`,
			`update item_loan_change_proposals p set status = 'withdrawn', decided_at = now() from item_loans l
				where p.item_loan_id = l.id and p.status = 'pending' and l.counterpart_deleted and $1::uuid is not null`,
			// Gift Register is private: your register (cards, events, gifts, counts and seasons cascade) is deleted. A register
			// you co-edit loses you as co-editor at once; your entries there stay with its owner, shown as added by a former editor.
			`update gift_registers set co_editor_user_id = null, co_editor_since = null, version = version + 1 where co_editor_user_id = $1`,
			`delete from gift_register_invitations where invitee_user_id = $1`,
			`delete from gift_registers where owner_user_id = $1`,
			// Money Map (spec §8.6 F): a map released when the account is deleted stays available to its contacts as the
			// released copies only, for 90 days (purged by money_map.purge); everything else of the map goes. As a contact:
			// your copies go and you are removed from other people's maps.
			`update money_map_snapshots set purge_after = now() + interval '90 days', contact_id = null where owner_user_id = $1
				and kind = 'release' and revoked_at is null and exists (select 1 from money_maps m where m.user_id = $1 and m.state = 'released')`,
			`delete from money_map_snapshots where owner_user_id = $1 and purge_after is null`,
			`delete from money_map_access_log where owner_user_id = $1 and (snapshot_id is null
				or snapshot_id not in (select id from money_map_snapshots where owner_user_id = $1 and purge_after is not null))`,
			`delete from money_maps where user_id = $1`,
			`delete from money_map_snapshots where contact_user_id = $1`,
			`update money_map_requests r set status = 'cancelled', decided_at = now() from money_map_contacts c
				where c.id = r.contact_id and c.contact_user_id = $1 and r.status = 'pending'`,
			`update money_map_contacts set status = 'removed', removed_at = now(), version = version + 1
				where contact_user_id = $1 and status in ('invited','accepted')`,
			// Automation Rules are private: proposals, runs, rules (versions, matches and changes cascade) and the fields set by hand go.
			`delete from automation_suggestions where user_id = $1`,
			`delete from automation_manual_fields where user_id = $1`,
			`delete from automation_runs where user_id = $1`,
			`delete from automation_rules where user_id = $1`,
			`delete from goals where owner_user_id = $1`,
			`delete from budget_alerts where user_id = $1`,
			`delete from budgets where owner_user_id = $1`,
			`delete from bills where user_id = $1`,
			`delete from subscriptions where user_id = $1`,
			`delete from subscription_detection_candidates where user_id = $1`,
			`update transactions set recurring_rule_id = null, recurring_occurrence_id = null where user_id = $1`,
			`delete from recurring_occurrences where user_id = $1`,
			`delete from recurring_rules where user_id = $1`,
			`delete from transfers where user_id = $1`,
			`update financial_accounts set opening_transaction_id = null where user_id = $1`,
			// Split lines go with their transactions (they reference categories, deleted later).
			`delete from transaction_splits where user_id = $1`,
			`delete from transactions where user_id = $1`,
			`delete from category_rules where user_id = $1`,
			`delete from merchant_aliases where user_id = $1`,
			`update categories set merged_into_id = null where user_id = $1`,
			`delete from merchants where user_id = $1`,
			`delete from payment_methods where user_id = $1`,
			`update user_preferences set default_account_id = null where user_id = $1`,
			`delete from financial_accounts where user_id = $1`,
			`delete from categories where user_id = $1 and parent_id is not null`,
			`delete from categories where user_id = $1`,
			`delete from tags where user_id = $1`,
			`delete from saved_filters where user_id = $1`,
			`delete from fx_rates where user_id = $1`,
			`delete from notifications where user_id = $1`,
			`delete from notification_preferences where user_id = $1`,
			`delete from ai_conversations where user_id = $1`,
			`delete from insights where user_id = $1`,
			`delete from insight_mutes where user_id = $1`,
			`delete from reports where user_id = $1`,
			`delete from scheduled_reports where user_id = $1`,
			`delete from search_history where user_id = $1`,
			`delete from data_exports where user_id = $1`,
			`delete from integration_connections where user_id = $1`,
			`delete from user_connections where user_id = $1 or friend_id = $1`,
			`delete from friend_requests where requester_id = $1 or addressee_id = $1`,
			`delete from user_blocks where blocker_id = $1 or blocked_id = $1`,
			`delete from user_mutes where muter_id = $1 or muted_id = $1`,
			`delete from user_contact_hashes where user_id = $1`,
			`delete from community_reactions where user_id = $1`,
			`delete from community_poll_votes where user_id = $1`,
			`delete from challenge_progress_events where user_id = $1`,
			`delete from challenge_participants where user_id = $1`,
			`update community_members set status = 'left' where user_id = $1`,
			// Post images: the files were purged in step 2; the links (alt text) go with the posts.
			`delete from community_post_media m using community_posts p where p.id = m.post_id and p.author_id = $1`,
			`update community_posts set author_id = null, title = '[deleted]', body = '[deleted by user]', link_url = null, status = 'deleted' where author_id = $1`,
			`update community_comments set author_id = null, body = '[deleted by user]', status = 'deleted' where author_id = $1`,
			`delete from mfa_recovery_codes where user_id = $1`,
			`delete from mfa_factors where user_id = $1`,
			`delete from auth_tokens where user_id = $1`,
			`delete from user_credentials where user_id = $1`,
			`delete from dashboard_widgets where user_id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, uid); err != nil {
				return fmt.Errorf("%s: %w", strings.Fields(q)[2], err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	// 5. Notify the original address, then anonymize identity.
	if msg, err := email.Build(email.TplDeletionDone, locale, addr, email.Data{}); err == nil && s.Sender != nil {
		if err := s.Sender.Send(ctx, msg); err != nil && !strings.Contains(err.Error(), "not configured") {
			return jobs.WithCode("deletion_email", err)
		}
	}
	return step("anonymize", func(tx pgx.Tx) error {
		anon := fmt.Sprintf("deleted+%s@deleted.montra.invalid", uid)
		if _, err := tx.Exec(ctx, `update users set email = $2, email_normalized = $2, status = 'deleted', deleted_at = now(), email_verified_at = null
			where id = $1`, uid, anon); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update profiles set display_name = 'Deleted member', username = null, bio = null, interests = '{}',
			coarse_location = null, avatar_file_id = null, phone_number = null, profile_visibility = 'private', discoverable_by_username = false
			where user_id = $1`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from user_consents where user_id = $1`, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update user_sessions set user_agent = null, ip_hash = null, device_name = null where user_id = $1`, uid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update account_deletion_requests set status = 'completed', completed_at = now(), reason = null where id = $1`, requestID)
		return err
	})
}

// Routes mounts privacy endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Privacy"
	httpx.Protected(api, httpx.Accepted(httpx.Reauth(httpx.Rate(httpx.Op("me-export-request", http.MethodPost, "/me/export",
		"Request a full data export", tag), ratelimit.Export.Name))),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[ExportDTO], error) {
			e, err := s.RequestExport(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *e), nil
		})
	httpx.Protected(api, httpx.Op("me-exports-list", http.MethodGet, "/me/exports", "Your data exports, newest first, with status and expiry", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]ExportDTO], error) {
			l, err := s.ListExports(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Op("me-export-get", http.MethodGet, "/me/export/{exportId}", "Get data export status", tag),
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"exportId"`
		}) (*httpx.Response[ExportDTO], error) {
			e, err := s.GetExport(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *e), nil
		})
	httpx.Protected(api, httpx.Reauth(httpx.Op("me-deletion-request", http.MethodPost, "/me/deletion-request",
		"Schedule account deletion (requires recent re-authentication)", tag)),
		func(ctx context.Context, in *struct {
			Body struct {
				Confirm string `json:"confirm" doc:"Must be DELETE"`
				Reason  string `json:"reason,omitempty" maxLength:"1000"`
			}
		}) (*httpx.Response[DeletionDTO], error) {
			d, err := s.RequestDeletion(ctx, in.Body.Confirm, in.Body.Reason)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Op("me-deletion-status", http.MethodGet, "/me/deletion-request", "Deletion status, consequences and retention disclosure", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[DeletionDTO], error) {
			d, err := s.DeletionStatus(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Op("me-deletion-cancel", http.MethodDelete, "/me/deletion-request", "Cancel a scheduled deletion", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[DeletionDTO], error) {
			d, err := s.CancelDeletion(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Reauth(httpx.Op("me-deactivate", http.MethodPost, "/me/deactivate",
		"Close the account (reversible by signing in again)", tag)),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Deactivate(ctx); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}
