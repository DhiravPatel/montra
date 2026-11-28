package reconciliation

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reconcile"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// JobCandidates computes and stores reconciliation candidates (JOB-001
// "reconciliation candidates", spec §11). Payload: {user_id, account_id}
// refreshes one account, {user_id} every account of the user with
// something to reconcile, {} is the hourly sweep. Every run is a
// recomputation from the records (never an increment), skipped per scope
// when the stored set's input hash still equals the current one, so
// re-runs are idempotent.
const JobCandidates = "reconciliation.candidates"

// EventChanged is emitted when a match is confirmed or undone.
const EventChanged = "reconciliation.changed"

// EventImportRowsChanged is imports.EventRowsChanged (preview ready, a row
// edited, an import finished or rolled back); repeated here because
// feature packages do not import each other (ARCH-004). Both packages'
// unit tests pin the name.
const EventImportRowsChanged = "import.rows_changed"

// Bounds.
const (
	candidatesDebounce = 30 * time.Second
	// maxBatchScopes is how many recent imports per account get their own
	// stored statement_to_ledger set (GET ...?batch_id=); older imports are
	// answered live.
	maxBatchScopes = 5
	// maxUserAccounts bounds one user-scoped run.
	maxUserAccounts = 100
	// Sweep: accounts per query, and per run (the next run continues).
	sweepBatch       = 100
	sweepMaxAccounts = 2000
	// sweepMargin covers writers whose transaction started before a set
	// was checked and committed after it (updated_at is their start time).
	sweepMargin = "5 minutes"
	// insertChunk bounds one insert of stored candidates.
	insertChunk = 500
)

// candidateEvents are the events after which an owner's candidates are
// recomputed: anything that adds, changes, voids, restores or matches a
// statement row or a transaction.
var candidateEvents = []string{"transaction.created", "transaction.updated", "transaction.voided", "transaction.restored",
	"transfer.created", "transactions.bulk_updated", EventImportRowsChanged, EventChanged}

type candidatesPayload struct {
	UserID    *uuid.UUID `json:"user_id,omitempty"`
	AccountID *uuid.UUID `json:"account_id,omitempty"`
}

// RegisterJobs registers the candidates handler (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobCandidates, s.candidatesJob, jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(2))
}

// OutboxRoutes maps record changes to candidate jobs.
func OutboxRoutes(relay *outbox.Relay) {
	for _, ev := range candidateEvents {
		relay.On(ev, CandidateSpecs)
	}
}

// CandidateSpecs is the outbox route (exported for tests): one debounced
// run per user and scope (the account the event names, or all the user's
// accounts when it names none or the record may have moved between
// accounts). CoalesceQueued keys on type, user and payload, so a burst of
// changes to one account shares one queued run; changes that arrive after
// it started get a new one.
func CandidateSpecs(e outbox.Stored) []jobs.Spec {
	if e.UserID == nil {
		return nil
	}
	uid := *e.UserID
	p := candidatesPayload{UserID: &uid}
	if e.Type != "transaction.updated" {
		var ev struct {
			AccountID *uuid.UUID `json:"account_id"`
		}
		if json.Unmarshal(e.Payload, &ev) == nil && ev.AccountID != nil {
			p.AccountID = ev.AccountID
		}
	}
	return []jobs.Spec{{Type: JobCandidates, UserID: &uid, Payload: p, RunAfter: time.Now().Add(candidatesDebounce),
		CoalesceQueued: true, Priority: 160}}
}

func (s *Service) candidatesJob(ctx context.Context, j jobs.Job) error {
	var p candidatesPayload
	if err := j.Decode(&p); err != nil {
		return err
	}
	switch {
	case p.UserID == nil:
		return s.CandidatesSweep(ctx)
	case p.AccountID != nil:
		_, err := s.RefreshAccount(ctx, *p.UserID, *p.AccountID)
		return err
	}
	return s.RefreshUser(ctx, *p.UserID)
}

// relevantAccount selects accounts with something to reconcile: statement
// imports, pending transactions, or a stored set to keep current.
const relevantAccount = `(exists (select 1 from import_batches b where b.account_id = a.id)
	or exists (select 1 from transactions t where t.user_id = a.user_id and t.account_id = a.id and t.status = 'pending' and t.deleted_at is null)
	or exists (select 1 from reconciliation_candidate_sets cs where cs.account_id = a.id))`

// RefreshUser refreshes every relevant account of the user (bounded).
func (s *Service) RefreshUser(ctx context.Context, uid uuid.UUID) error {
	var accts []uuid.UUID
	if err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select a.id from financial_accounts a where a.user_id = $1 and `+relevantAccount+`
			order by a.id limit $2`, uid, maxUserAccounts)
		if err != nil {
			return err
		}
		accts, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	}); err != nil {
		return err
	}
	for _, a := range accts {
		if _, err := s.RefreshAccount(ctx, uid, a); err != nil {
			return err
		}
	}
	return nil
}

// RefreshReport is what one account refresh did.
type RefreshReport struct {
	Computed  int // scopes recomputed and stored
	Unchanged int // scopes whose stored set still matched the records
	Removed   int // stored sets of scopes that no longer exist
}

type candidateScope struct {
	kind  string
	batch *uuid.UUID
}

// RefreshAccount recomputes the account's stored candidate sets whose
// inputs changed: the whole-account set of each kind, and the
// statement_to_ledger set of each of the latest imports with unmatched
// lines. Sets of other imports are removed (those requests are answered
// live).
func (s *Service) RefreshAccount(ctx context.Context, uid, acct uuid.UUID) (RefreshReport, error) {
	var r RefreshReport
	var cur string
	var batches []uuid.UUID
	found := true
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select currency from financial_accounts where id = $1 and user_id = $2`, acct, uid).Scan(&cur); err != nil {
			if database.IsNoRows(err) {
				found = false
				return nil
			}
			return err
		}
		rows, err := tx.Query(ctx, `select b.id from import_batches b where b.account_id = $1 and b.user_id = $2
			and exists (select 1 from import_rows r where r.batch_id = b.id and `+unmatchedLine+`)
			order by b.created_at desc, b.id limit $3`, acct, uid, maxBatchScopes)
		if err != nil {
			return err
		}
		if batches, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			return err
		}
		if batches == nil {
			batches = []uuid.UUID{} // <> all('{}') removes every import set; NULL would remove none
		}
		tag, err := tx.Exec(ctx, `delete from reconciliation_candidate_sets where account_id = $1
			and batch_id is not null and batch_id <> all($2::uuid[])`, acct, batches)
		r.Removed = int(tag.RowsAffected())
		return err
	})
	if err != nil || !found {
		return r, err
	}
	scopes := []candidateScope{{KindStatementToLedger, nil}, {KindPendingToPosted, nil}, {KindManualToImported, nil}}
	for i := range batches {
		scopes = append(scopes, candidateScope{KindStatementToLedger, &batches[i]})
	}
	for _, sc := range scopes {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		changed, err := s.refreshScope(ctx, uid, acct, cur, sc)
		if err != nil {
			return r, err
		}
		if changed {
			r.Computed++
		} else {
			r.Unchanged++
		}
	}
	return r, nil
}

// refreshScope recomputes one scope under a per-account advisory lock, so
// concurrent runs for the same account queue up and the later one always
// reads the newer records. Unchanged inputs only advance checked_at.
func (s *Service) refreshScope(ctx context.Context, uid, acct uuid.UUID, cur string, sc candidateScope) (changed bool, err error) {
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('reconciliation.candidates:' || $1::text, 0))`, acct); err != nil {
			return err
		}
		in, err := loadKindInput(ctx, tx, acct, cur, sc.kind, sc.batch)
		if err != nil {
			return err
		}
		fp := in.fingerprint()
		tag, err := tx.Exec(ctx, `update reconciliation_candidate_sets set checked_at = now() where account_id = $1 and kind = $2
			and batch_id is not distinct from $3 and algo_version = $4 and input_hash = $5`, acct, sc.kind, sc.batch, candidateAlgoVersion, fp)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		start := time.Now()
		cs := matchKind(in)
		changed = true
		return storeSet(ctx, tx, uid, acct, in, sc.batch, fp, cs, time.Since(start))
	})
	return changed, err
}

// storeSet replaces the scope's stored set with cs (computed from in).
func storeSet(ctx context.Context, tx pgx.Tx, uid, acct uuid.UUID, in kindInput, batch *uuid.UUID, fp string, cs []reconcile.Candidate, took time.Duration) error {
	if _, err := tx.Exec(ctx, `delete from reconciliation_candidate_sets where account_id = $1 and kind = $2 and batch_id is not distinct from $3`,
		acct, in.kind, batch); err != nil {
		return err
	}
	params, err := json.Marshal(candidateParams(in.kind))
	if err != nil {
		return err
	}
	var setID uuid.UUID
	if err := tx.QueryRow(ctx, `insert into reconciliation_candidate_sets (user_id, account_id, batch_id, kind, algo_version, input_hash, params,
		left_count, right_count, candidate_count, duration_ms) values ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11) returning id`,
		uid, acct, batch, in.kind, candidateAlgoVersion, fp, params, len(in.left), len(in.right), len(cs), took.Milliseconds()).Scan(&setID); err != nil {
		return err
	}
	if len(cs) == 0 {
		return nil
	}
	leftSide := "ledger"
	if in.kind == KindStatementToLedger {
		leftSide = "statement"
	}
	type row struct {
		Position     int               `json:"position"`
		Cardinality  string            `json:"cardinality"`
		LeftID       string            `json:"left_id"`
		RightIDs     []string          `json:"right_ids"`
		Confidence   int               `json:"confidence_milli"`
		DaysApart    int               `json:"days_apart"`
		ReasonCodes  []string          `json:"reason_codes"`
		Reasons      []string          `json:"reasons"`
		ReasonParams map[string]string `json:"reason_params"`
	}
	// COPY is not available under row level security; insert in chunks.
	for from := 0; from < len(cs); from += insertChunk {
		chunk := cs[from:min(from+insertChunk, len(cs))]
		rows := make([]row, 0, len(chunk))
		for i, c := range chunk {
			r := row{Position: from + i, Cardinality: "one_to_one", LeftID: c.Left.ID, Confidence: c.ConfidenceMilli, DaysApart: c.DaysApart,
				ReasonCodes: reconcile.Codes(c.Reasons), Reasons: reconcile.Texts(c.Reasons),
				ReasonParams: map[string]string{"days_apart": strconv.Itoa(c.DaysApart)}}
			for _, x := range c.Right {
				r.RightIDs = append(r.RightIDs, x.ID)
			}
			if len(c.Right) > 1 {
				r.Cardinality = "one_to_many"
			}
			rows = append(rows, r)
		}
		js, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into reconciliation_candidates (set_id, position, user_id, account_id, kind, cardinality, left_side, left_id,
			right_ids, confidence_milli, days_apart, reason_codes, reasons, reason_params)
			select $1, x.position, $2, $3, $4, x.cardinality, $5, x.left_id,
				array(select e::uuid from jsonb_array_elements_text(x.right_ids) with ordinality a(e, n) order by n),
				x.confidence_milli, x.days_apart,
				array(select e from jsonb_array_elements_text(x.reason_codes) with ordinality a(e, n) order by n),
				x.reasons, x.reason_params
			from jsonb_to_recordset($6::jsonb) as x(position int, cardinality text, left_id uuid, right_ids jsonb, confidence_milli int,
				days_apart int, reason_codes jsonb, reasons jsonb, reason_params jsonb)`,
			setID, uid, acct, in.kind, leftSide, js); err != nil {
			return err
		}
	}
	return nil
}

// CandidatesSweep refreshes accounts whose stored sets are missing, from
// an older matcher, or older than a change to their records (statement
// rows, transactions, their merchants' names, matches), in bounded batches.
// It is the safety net behind the outbox route.
func (s *Service) CandidatesSweep(ctx context.Context) error {
	done := 0
	var after uuid.UUID
	for done < sweepMaxAccounts {
		type acct struct{ id, user uuid.UUID }
		var list []acct
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `with a as (select a.id, a.user_id,
					(select min(cs.checked_at) - interval '`+sweepMargin+`' from reconciliation_candidate_sets cs
						where cs.account_id = a.id and cs.algo_version = $3) as since,
					(select count(*) from reconciliation_candidate_sets cs where cs.account_id = a.id and cs.batch_id is null and cs.algo_version = $3) as sets
				from financial_accounts a where a.id > $1 and `+relevantAccount+`)
				select a.id, a.user_id from a where a.sets < 3 or a.since is null
					or exists (select 1 from reconciliation_candidate_sets cs where cs.account_id = a.id and cs.algo_version <> $3)
					or exists (select 1 from transactions t where t.user_id = a.user_id and t.updated_at >= a.since and t.account_id = a.id)
					or exists (select 1 from import_rows r join import_batches b on b.id = r.batch_id
						where r.user_id = a.user_id and r.updated_at >= a.since and b.account_id = a.id)
					or exists (select 1 from reconciliation_matches m where m.account_id = a.id and m.updated_at >= a.since)
					or exists (select 1 from merchants m where m.user_id = a.user_id and m.updated_at >= a.since
						and exists (select 1 from transactions t where t.merchant_id = m.id and t.account_id = a.id))
				order by a.id limit $2`, after, sweepBatch, candidateAlgoVersion)
			if err != nil {
				return err
			}
			list, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (acct, error) {
				var x acct
				err := r.Scan(&x.id, &x.user)
				return x, err
			})
			return err
		})
		if err != nil {
			return err
		}
		for _, a := range list {
			if _, err := s.RefreshAccount(ctx, a.user, a.id); err != nil {
				return err
			}
			after = a.id
		}
		done += len(list)
		if len(list) < sweepBatch {
			return nil
		}
	}
	slog.WarnContext(ctx, "reconciliation candidates sweep stopped at its batch limit; the next run continues", slog.Int("accounts", done))
	return nil
}
