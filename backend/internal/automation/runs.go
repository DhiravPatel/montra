package automation

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auto "montra/backend/internal/domain/automation"
	"montra/backend/internal/finance"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
)

// runBatch is how many transactions a run changes per database
// transaction (progress is saved after each).
const runBatch = 200

const runCols = `r.id, r.rule_id, v.name, r.rule_version, r.from_date, r.to_date, r.status, r.total_count, r.processed_count, r.matched_count,
	r.changed_count, r.error_code, r.undo_status, r.undone_count, r.undo_skipped_count, r.created_at, r.started_at, r.finished_at,
	r.undo_finished_at, r.version`

const runFrom = ` from automation_runs r join automation_rule_versions v on v.rule_id = r.rule_id and v.version = r.rule_version`

func scanRun(row pgx.Row) (*AutomationRunDTO, error) {
	var x AutomationRunDTO
	var from, to time.Time
	if err := row.Scan(&x.ID, &x.RuleID, &x.RuleName, &x.RuleVersion, &from, &to, &x.Status, &x.Total, &x.Processed, &x.Matched, &x.Changed,
		&x.ErrorCode, &x.UndoStatus, &x.Undone, &x.UndoSkipped, &x.CreatedAt, &x.StartedAt, &x.FinishedAt, &x.UndoFinishedAt, &x.Version); err != nil {
		return nil, err
	}
	x.From, x.To = localDate(from), localDate(to)
	return &x, nil
}

func getRun(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*AutomationRunDTO, error) {
	x, err := scanRun(tx.QueryRow(ctx, `select `+runCols+runFrom+` where r.id = $1 and r.user_id = $2`, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("run")
	}
	return x, err
}

// lockRuns serializes starting and undoing apply-to-past runs per person:
// the "one run or undo at a time" check and the insert or queueing that
// follows cannot interleave with another request's.
func lockRuns(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('automation_runs:' || $1::text, 0))`, uid)
	return err
}

type runPayload struct {
	RunID uuid.UUID `json:"run_id"`
}

// StartRun applies a rule's current version to the person's past
// transactions in a range, as a background job (idempotent). version must
// be the version the person previewed.
func (s *Service) StartRun(ctx context.Context, ruleID uuid.UUID, key string, in AutomationRunInput) (*AutomationRunDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out AutomationRunDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "automation.run.create", map[string]any{"rule_id": ruleID, "in": in},
			func() (AutomationRunDTO, error) {
				if err := lockRuns(ctx, tx, uid); err != nil {
					return AutomationRunDTO{}, err
				}
				r, err := getStored(ctx, tx, uid, ruleID, true)
				if err != nil {
					return AutomationRunDTO{}, err
				}
				if r.Version != in.Version {
					return AutomationRunDTO{}, apperr.VersionConflict()
				}
				u, err := finance.LoadUser(ctx, tx, uid)
				if err != nil {
					return AutomationRunDTO{}, err
				}
				if in.From == "" {
					return AutomationRunDTO{}, apperr.FieldError("body.from", "Choose the first date.")
				}
				from, to, err := dateRange(u.Loc, s.now(), in.From, in.To)
				if err != nil {
					return AutomationRunDTO{}, err
				}
				var busy bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from automation_runs where user_id = $1 and (status in ('queued','running')
					or undo_status in ('queued','running')))`, uid).Scan(&busy); err != nil {
					return AutomationRunDTO{}, err
				}
				if busy {
					return AutomationRunDTO{}, apperr.ConflictCode("run_in_progress",
						"Another rule run or undo is in progress. Wait for it to finish, or cancel it.", nil)
				}
				total, err := countRange(ctx, tx, uid, r.Def.Sources, from, to)
				if err != nil {
					return AutomationRunDTO{}, err
				}
				id := uuid.New()
				if _, err := tx.Exec(ctx, `insert into automation_runs (id, user_id, rule_id, rule_version, from_date, to_date, total_count)
					values ($1,$2,$3,$4,$5,$6,$7)`, id, uid, ruleID, r.Version, from, to, total); err != nil {
					if database.IsUniqueViolation(err, "automation_runs_active_key") {
						return AutomationRunDTO{}, apperr.ConflictCode("run_in_progress",
							"Another rule run or undo is in progress. Wait for it to finish, or cancel it.", nil)
					}
					return AutomationRunDTO{}, err
				}
				if _, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobApply, UserID: &uid, Payload: runPayload{RunID: id},
					DedupeKey: JobApply + ":" + id.String(), Priority: 110, MaxAttempts: 5}); err != nil {
					return AutomationRunDTO{}, err
				}
				if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_run", EntityID: &id, Action: "created",
					Changes: map[string]any{"rule_id": ruleID, "rule_version": r.Version, "from": localDate(from), "to": localDate(to), "total": total}}); err != nil {
					return AutomationRunDTO{}, err
				}
				x, err := getRun(ctx, tx, uid, id)
				if err != nil {
					return AutomationRunDTO{}, err
				}
				return *x, nil
			})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// Runs lists the person's latest runs (newest first, at most 50).
func (s *Service) Runs(ctx context.Context) ([]AutomationRunDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []AutomationRunDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+runCols+runFrom+` where r.user_id = $1 order by r.created_at desc, r.id desc limit 50`, uid)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AutomationRunDTO, error) {
			x, err := scanRun(r)
			if err != nil {
				return AutomationRunDTO{}, err
			}
			return *x, nil
		})
		return err
	})
	return out, database.MapError(err)
}

// Run returns one run and its progress.
func (s *Service) Run(ctx context.Context, id uuid.UUID) (*AutomationRunDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *AutomationRunDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = getRun(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// CancelRun stops a queued or running run after its current batch. What
// it already changed stays (and can be undone).
func (s *Service) CancelRun(ctx context.Context, id uuid.UUID, version int32) (*AutomationRunDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *AutomationRunDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var status string
		var v int32
		if err := tx.QueryRow(ctx, `select status, version from automation_runs where id = $1 and user_id = $2 for update`, id, uid).Scan(&status, &v); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("run")
			}
			return err
		}
		if v != version {
			return apperr.VersionConflict()
		}
		switch status {
		case "queued":
			if _, err := tx.Exec(ctx, `update automation_runs set status = 'cancelled', cancel_requested_at = now(), finished_at = now(),
				version = version + 1 where id = $1`, id); err != nil {
				return err
			}
		case "running":
			if _, err := tx.Exec(ctx, `update automation_runs set cancel_requested_at = coalesce(cancel_requested_at, now()), version = version + 1
				where id = $1`, id); err != nil {
				return err
			}
		default:
			return apperr.ConflictCode("run_finished", "This run has already finished.", map[string]string{"status": status})
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_run", EntityID: &id, Action: "cancelled"}); err != nil {
			return err
		}
		out, err = getRun(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// UndoRun queues the undo of a finished (or cancelled) run: every field it
// changed goes back exactly, except fields edited by hand or changed
// since, and its pending group proposals are withdrawn.
func (s *Service) UndoRun(ctx context.Context, id uuid.UUID, version int32) (*AutomationRunDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := lockRuns(ctx, tx, uid); err != nil {
			return err
		}
		var status, undo string
		var v int32
		if err := tx.QueryRow(ctx, `select status, undo_status, version from automation_runs where id = $1 and user_id = $2 for update`, id, uid).
			Scan(&status, &undo, &v); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("run")
			}
			return err
		}
		if v != version {
			return apperr.VersionConflict()
		}
		if status == "queued" || status == "running" {
			return apperr.ConflictCode("run_not_finished", "Wait for the run to finish, or cancel it, before undoing it.", nil)
		}
		if undo == "queued" || undo == "running" || undo == "completed" {
			return apperr.ConflictCode("run_already_undone", "This run is already undone or being undone.", map[string]string{"undo_status": undo})
		}
		var busy bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from automation_runs where user_id = $1 and id <> $2 and (status in ('queued','running')
			or undo_status in ('queued','running')))`, uid, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return apperr.ConflictCode("run_in_progress", "Another rule run or undo is in progress. Wait for it to finish, or cancel it.", nil)
		}
		if _, err := tx.Exec(ctx, `update automation_runs set undo_status = 'queued', undo_requested_at = now(), undone_count = 0, undo_skipped_count = 0,
			version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		if _, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobUndo, UserID: &uid, Payload: runPayload{RunID: id},
			DedupeKey: JobUndo + ":" + id.String() + ":" + strconv.Itoa(int(v)), Priority: 110, MaxAttempts: 5}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_run", EntityID: &id, Action: "undo_requested"})
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return s.Run(ctx, id)
}

// RegisterJobs registers the apply and undo jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	handler := func(run func(context.Context, uuid.UUID) error, fail func(context.Context, uuid.UUID) error) jobs.HandlerFunc {
		return func(ctx context.Context, j jobs.Job) error {
			var p runPayload
			if err := j.Decode(&p); err != nil {
				return err
			}
			err := run(ctx, p.RunID)
			if err != nil && (jobs.IsPermanent(err) || j.Attempt >= j.MaxAttempts) {
				if ferr := fail(context.WithoutCancel(ctx), p.RunID); ferr != nil {
					return ferr
				}
			}
			return err
		}
	}
	reg.Register(JobApply, handler(s.applyRun, func(ctx context.Context, id uuid.UUID) error {
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `update automation_runs set status = 'failed', error_code = 'apply_failed', finished_at = now(), version = version + 1
				where id = $1 and status in ('queued','running')`, id)
			return err
		})
	}), jobs.WithTimeout(15*time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobUndo, handler(s.undoRun, func(ctx context.Context, id uuid.UUID) error {
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `update automation_runs set undo_status = 'failed', undo_finished_at = now(), version = version + 1
				where id = $1 and undo_status in ('queued','running')`, id)
			return err
		})
	}), jobs.WithTimeout(15*time.Minute), jobs.WithConcurrency(2))
}

// runOwner reads a run's owner and states (system scope: the worker).
func (s *Service) runOwner(ctx context.Context, id uuid.UUID) (uid uuid.UUID, status, undo string, err error) {
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select user_id, status, undo_status from automation_runs where id = $1`, id).Scan(&uid, &status, &undo)
	})
	return uid, status, undo, err
}

// applyRun processes a run batch by batch (oldest first), saving progress
// and the cursor after each batch, so a retried job continues where it
// stopped. Each transaction is locked, planned with the run's rule version
// exactly as a preview plans it, and changed exactly as planned.
func (s *Service) applyRun(ctx context.Context, id uuid.UUID) error {
	uid, status, _, err := s.runOwner(ctx, id)
	if database.IsNoRows(err) || (err == nil && status != "queued" && status != "running") {
		return nil
	}
	if err != nil {
		return err
	}
	for {
		done := false
		err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			var ruleID uuid.UUID
			var version int32
			var from, to time.Time
			var curDate *time.Time
			var curID *uuid.UUID
			var cancel *time.Time
			if err := tx.QueryRow(ctx, `select status, rule_id, rule_version, from_date, to_date, cursor_date, cursor_id, cancel_requested_at
				from automation_runs where id = $1 for update`, id).Scan(&status, &ruleID, &version, &from, &to, &curDate, &curID, &cancel); err != nil {
				return err
			}
			if status != "queued" && status != "running" {
				done = true
				return nil
			}
			if cancel != nil {
				done = true
				_, err := tx.Exec(ctx, `update automation_runs set status = 'cancelled', finished_at = now(), version = version + 1 where id = $1`, id)
				return err
			}
			if status == "queued" {
				if _, err := tx.Exec(ctx, `update automation_runs set status = 'running', started_at = now() where id = $1`, id); err != nil {
					return err
				}
			}
			r, err := ruleVersion(ctx, tx, uid, ruleID, version)
			if err != nil {
				return err
			}
			env, err := s.loadEnv(ctx, tx, uid, []auto.Rule{r}, true)
			if err != nil {
				return err
			}
			// The next batch in (local_date, id) order, locked in uuid order
			// like bulk edits and undo, so a run cannot deadlock with them.
			idRows, err := tx.Query(ctx, `select t.id, t.local_date from transactions t where t.user_id = $1 and t.deleted_at is null
				and t.type in ('expense','income','refund','reimbursement') and `+rangeWhere+`
				and ($5::date is null or (t.local_date, t.id) > ($5::date, $6::uuid))
				order by t.local_date, t.id limit `+strconv.Itoa(runBatch), uid, r.Sources, from, to, curDate, curID)
			if err != nil {
				return err
			}
			type key struct {
				id   uuid.UUID
				date time.Time
			}
			keys, err := pgx.CollectRows(idRows, func(r pgx.CollectableRow) (key, error) {
				var k key
				return k, r.Scan(&k.id, &k.date)
			})
			if err != nil {
				return err
			}
			ids := make([]uuid.UUID, 0, len(keys))
			for _, k := range keys {
				ids = append(ids, k.id)
			}
			if err := finance.LockTransactionsInTx(ctx, tx, uid, ids); err != nil {
				return err
			}
			rows, err := loadTxns(ctx, tx, uid, rangeWhere+` and t.id = any($5) order by t.local_date, t.id`, r.Sources, from, to, ids)
			if err != nil {
				return err
			}
			matched, changed := 0, 0
			for i := range rows {
				x := rows[i]
				o, err := s.planOne(ctx, tx, uid, r, &x.t, env)
				if err != nil {
					return err
				}
				if !o.Matched {
					continue
				}
				matched++
				ch, err := s.record(ctx, tx, uid, x.t.ID, auto.Applied{Rule: r, Outcome: o}, auto.TriggerApply, &id)
				if err != nil {
					return err
				}
				if ch {
					changed++
				}
			}
			if len(keys) > 0 {
				last := keys[len(keys)-1]
				curDate, curID = &last.date, &last.id
			}
			finished := len(keys) < runBatch
			if _, err := tx.Exec(ctx, `update automation_runs set processed_count = processed_count + $2, matched_count = matched_count + $3,
				changed_count = changed_count + $4, cursor_date = $5, cursor_id = $6,
				status = case when $7 then 'completed' else status end, finished_at = case when $7 then now() else finished_at end,
				version = version + case when $7 then 1 else 0 end where id = $1`,
				id, len(rows), matched, changed, curDate, curID, finished); err != nil {
				return err
			}
			if !finished {
				return nil
			}
			done = true
			rid := id
			_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
				EventType: "automation_run_finished", Title: "A rule finished applying to past transactions.",
				Body: "See what changed, and undo it if you want.", DeepLink: "/automation/runs/" + id.String(), EntityType: "automation_run",
				EntityID: &rid, DedupeKey: "automation.run_finished:" + id.String()})
			return err
		})
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// undoRun undoes a run's changes transaction by transaction. It is
// idempotent: changes already undone are passed over, and the counts are
// read back from the changes at the end.
func (s *Service) undoRun(ctx context.Context, id uuid.UUID) error {
	uid, _, undo, err := s.runOwner(ctx, id)
	if database.IsNoRows(err) || (err == nil && undo != "queued" && undo != "running") {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update automation_runs set undo_status = 'running' where id = $1 and undo_status = 'queued'`, id)
		return err
	}); err != nil {
		return err
	}
	var cursor *uuid.UUID
	for {
		var batch []struct{ app, txID uuid.UUID }
		err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select a.id, a.transaction_id from automation_applications a where a.run_id = $1
				and ($2::uuid is null or a.id > $2) order by a.id limit `+strconv.Itoa(runBatch), id, cursor)
			if err != nil {
				return err
			}
			for rows.Next() {
				var b struct{ app, txID uuid.UUID }
				if err := rows.Scan(&b.app, &b.txID); err != nil {
					rows.Close()
					return err
				}
				batch = append(batch, b)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			txIDs := make([]uuid.UUID, 0, len(batch))
			for _, b := range batch {
				txIDs = append(txIDs, b.txID)
			}
			if err := finance.LockTransactionsInTx(ctx, tx, uid, txIDs); err != nil {
				return err
			}
			undone, skipped := 0, 0
			for _, b := range batch {
				u, sk, err := s.undoOnTransaction(ctx, tx, uid, b.txID, map[uuid.UUID]bool{b.app: true})
				if err != nil {
					return err
				}
				undone, skipped = undone+u, skipped+sk
			}
			// Progress for the run screen; the final counts are read back
			// from the changes when the undo completes.
			_, err = tx.Exec(ctx, `update automation_runs set undone_count = undone_count + $2, undo_skipped_count = undo_skipped_count + $3
				where id = $1 and undo_status = 'running'`, id, undone, skipped)
			return err
		})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		last := batch[len(batch)-1].app
		cursor = &last
		if len(batch) < runBatch {
			break
		}
	}
	return s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update automation_runs r set undo_status = 'completed', undo_finished_at = now(), version = version + 1,
			undone_count = (select count(*) from automation_changes c join automation_applications a on a.id = c.application_id
				where a.run_id = r.id and c.undone_at is not null)
				+ (select count(*) from automation_suggestions sg join automation_applications a on a.id = sg.application_id
				where a.run_id = r.id and sg.status = 'withdrawn'),
			undo_skipped_count = (select count(*) from automation_changes c join automation_applications a on a.id = c.application_id
				where a.run_id = r.id and c.undone_at is null and c.undo_skipped_reason is not null)
			where r.id = $1 and r.undo_status = 'running'`, id)
		return err
	})
}
