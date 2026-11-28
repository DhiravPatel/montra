package api_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/breaker"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/testutil/dbtest"
)

// JOB-004: leases and visibility timeout, per-type concurrency limits,
// cancellation and backoff of the durable job queue, against the test
// database with the worker role. Every test uses its own job types, so
// the API tests' workers (which only claim the types they register) never
// touch these jobs and these workers never touch theirs.

type hjRow struct {
	Status      string
	Attempts    int
	LockedBy    *string
	RunAfter    time.Time
	LastCode    *string
	CancelReq   bool
	AttemptRows int
}

func hjType(name string) string { return "test." + name + "." + uuid.NewString()[:8] }

func hjEnqueue(t *testing.T, env *dbtest.Env, s jobs.Spec) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		var err error
		id, _, err = jobs.Enqueue(context.Background(), tx, s)
		return err
	})
	if err != nil || id == uuid.Nil {
		t.Fatalf("enqueue %s: %v", s.Type, err)
	}
	return id
}

func hjGet(t *testing.T, env *dbtest.Env, id uuid.UUID) hjRow {
	t.Helper()
	var r hjRow
	err := env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select status, attempts, locked_by, run_after, last_error_code, cancel_requested,
			(select count(*) from job_attempts a where a.job_id = j.id) from jobs j where id = $1`, id).
			Scan(&r.Status, &r.Attempts, &r.LockedBy, &r.RunAfter, &r.LastCode, &r.CancelReq, &r.AttemptRows)
	})
	if err != nil {
		t.Fatalf("read job: %v", err)
	}
	return r
}

func hjCleanup(t *testing.T, env *dbtest.Env, types ...string) {
	t.Cleanup(func() {
		env.ExecWorker(t, `delete from jobs where type = any($1)`, types)
	})
}

func hjWaitStatus(t *testing.T, env *dbtest.Env, id uuid.UUID, status string) hjRow {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		r := hjGet(t, env, id)
		if r.Status == status {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s: status %s, want %s", id, r.Status, status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A worker that dies holding a job leaves it running until its lease
// ends; then any worker's lease sweep re-queues it (recording a
// lease_expired attempt for the dead worker), and another worker runs it.
// A live lease is never taken over, and the dead worker's late result
// cannot overwrite the new owner's.
func TestJobLeaseExpiryReclaimsJobsFromDeadWorkers(t *testing.T) {
	env := dbtest.Setup(t)
	ctx := context.Background()
	typ := hjType("lease")
	hjCleanup(t, env, typ)

	release := make(chan struct{})
	started := make(chan struct{}, 4)
	var deadRuns, liveRuns atomic.Int32
	deadReg := jobs.NewRegistry()
	deadReg.Register(typ, func(context.Context, jobs.Job) error {
		deadRuns.Add(1)
		started <- struct{}{}
		<-release // the "dead" worker hangs (no result) until the test ends
		return errors.New("late result from a worker whose lease expired")
	})
	liveReg := jobs.NewRegistry()
	liveReg.Register(typ, func(context.Context, jobs.Job) error { liveRuns.Add(1); return nil })
	// A long lease: the heartbeat (every lease/3) must not fire during the
	// test, so the expiry below is the only change to locked_until.
	dead := jobs.NewWorker(env.Worker, deadReg, jobs.WorkerOptions{Concurrency: 1, Lease: time.Minute})
	live := jobs.NewWorker(env.Worker, liveReg, jobs.WorkerOptions{Concurrency: 1, Lease: time.Minute})

	id := hjEnqueue(t, env, jobs.Spec{Type: typ, MaxAttempts: 3})
	deadDone := make(chan struct{})
	go func() { defer close(deadDone); _, _ = dead.Drain(ctx, 1) }()
	t.Cleanup(func() { close(release); <-deadDone })
	<-started
	r := hjGet(t, env, id)
	if r.Status != "running" || r.LockedBy == nil || *r.LockedBy != dead.ID() || r.Attempts != 1 {
		t.Fatalf("claimed job = %+v", r)
	}

	// While the lease is live, nobody else can claim or recover it.
	if n, err := live.Drain(ctx, 1); err != nil || n != 0 {
		t.Fatalf("a running job was claimed by another worker: n=%d err=%v", n, err)
	}
	if err := live.RecoverExpiredLeases(ctx); err != nil {
		t.Fatal(err)
	}
	if r := hjGet(t, env, id); r.Status != "running" || *r.LockedBy != dead.ID() {
		t.Fatalf("a live lease was recovered: %+v", r)
	}

	// The lease runs out (the worker stopped heart-beating).
	env.ExecWorker(t, `update jobs set locked_until = now() - interval '1 second' where id = $1`, id)
	if err := live.RecoverExpiredLeases(ctx); err != nil {
		t.Fatal(err)
	}
	r = hjGet(t, env, id)
	if r.Status != "queued" || r.LockedBy != nil || r.LastCode == nil || *r.LastCode != "lease_expired" || r.AttemptRows != 1 {
		t.Fatalf("expired lease not re-queued: %+v", r)
	}
	var outcome, worker string
	if err := env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select outcome, worker_id from job_attempts where job_id = $1`, id).Scan(&outcome, &worker)
	}); err != nil || outcome != "lease_expired" || worker != dead.ID() {
		t.Fatalf("lease_expired attempt = %q by %q (%v)", outcome, worker, err)
	}
	if n, err := live.Drain(ctx, 5); err != nil || n != 1 || liveRuns.Load() != 1 {
		t.Fatalf("reclaimed job ran %d times (n=%d err=%v)", liveRuns.Load(), n, err)
	}
	r = hjGet(t, env, id)
	if r.Status != "succeeded" || r.Attempts != 2 {
		t.Fatalf("reclaimed job = %+v", r)
	}

	// The dead worker wakes up and reports a failure: the job keeps the
	// new owner's result (results are written only by the lease holder).
	release <- struct{}{}
	<-deadDone
	release = make(chan struct{}) // cleanup closes a fresh channel
	if r := hjGet(t, env, id); r.Status != "succeeded" || deadRuns.Load() != 1 {
		t.Fatalf("a stale worker overwrote the result: %+v (dead runs %d)", r, deadRuns.Load())
	}

	// A lease that expires on the last attempt dead-letters the job.
	last := hjEnqueue(t, env, jobs.Spec{Type: typ, MaxAttempts: 1})
	env.ExecWorker(t, `update jobs set status = 'running', attempts = 1, locked_by = 'gone-worker',
		locked_until = now() - interval '1 second' where id = $1`, last)
	if err := live.RecoverExpiredLeases(ctx); err != nil {
		t.Fatal(err)
	}
	if r := hjGet(t, env, last); r.Status != "dead" || *r.LastCode != "lease_expired" {
		t.Fatalf("expired lease on the last attempt = %+v", r)
	}
}

// WithConcurrency(n) caps how many jobs of one type a worker runs at once,
// even when more of them are ready and the worker has free slots; other
// types still use the free slots.
func TestJobPerTypeConcurrencyLimit(t *testing.T) {
	env := dbtest.Setup(t)
	limited, open := hjType("limited"), hjType("open")
	hjCleanup(t, env, limited, open)

	var mu sync.Mutex
	running := map[string]int{}
	peak := map[string]int{}
	handler := func(_ context.Context, j jobs.Job) error {
		mu.Lock()
		running[j.Type]++
		peak[j.Type] = max(peak[j.Type], running[j.Type])
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		running[j.Type]--
		mu.Unlock()
		return nil
	}
	reg := jobs.NewRegistry()
	reg.Register(limited, handler, jobs.WithConcurrency(1))
	reg.Register(open, handler)
	w := jobs.NewWorker(env.Worker, reg, jobs.WorkerOptions{Concurrency: 6, PollInterval: 20 * time.Millisecond, Lease: time.Minute})

	var ids []uuid.UUID
	for i := 0; i < 3; i++ {
		ids = append(ids, hjEnqueue(t, env, jobs.Spec{Type: limited}), hjEnqueue(t, env, jobs.Spec{Type: open}))
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	for _, id := range ids {
		hjWaitStatus(t, env, id, "succeeded")
	}
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if peak[limited] != 1 {
		t.Errorf("type limited to 1 ran %d at once", peak[limited])
	}
	if peak[open] < 2 {
		t.Errorf("an unlimited type ran at most %d at once with 6 free slots", peak[open])
	}
}

// Cancelling a queued job stops it from ever running; cancelling a
// running job lets the current attempt finish, and a retry is not run.
// An operator retry re-queues a cancelled job.
func TestJobCancellation(t *testing.T) {
	env := dbtest.Setup(t)
	ctx := context.Background()
	typ := hjType("cancel")
	hjCleanup(t, env, typ)

	var runs atomic.Int32
	var block atomic.Bool
	inHandler := make(chan struct{})
	proceed := make(chan struct{})
	reg := jobs.NewRegistry()
	reg.Register(typ, func(context.Context, jobs.Job) error {
		runs.Add(1)
		if block.Load() {
			inHandler <- struct{}{}
			<-proceed
			return errors.New("transient")
		}
		return nil
	})
	w := jobs.NewWorker(env.Worker, reg, jobs.WorkerOptions{Concurrency: 1, Lease: time.Minute})
	cancelJob := func(id uuid.UUID) bool {
		var ok bool
		if err := env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
			var err error
			ok, err = jobs.Cancel(ctx, tx, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// Queued: cancelled at once, never runs.
	queued := hjEnqueue(t, env, jobs.Spec{Type: typ})
	if !cancelJob(queued) {
		t.Fatal("cancel of a queued job reported nothing to cancel")
	}
	if r := hjGet(t, env, queued); r.Status != "cancelled" {
		t.Fatalf("cancelled queued job = %+v", r)
	}
	if n, _ := w.Drain(ctx, 5); n != 0 || runs.Load() != 0 {
		t.Fatalf("a cancelled job ran (n=%d, runs=%d)", n, runs.Load())
	}
	if cancelJob(queued) {
		t.Fatal("cancelling a finished job must report nothing to cancel")
	}

	// Running: the request is recorded; the attempt's retryable failure is
	// not retried: the next claim marks the job cancelled.
	running := hjEnqueue(t, env, jobs.Spec{Type: typ, MaxAttempts: 5})
	block.Store(true)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = w.Drain(ctx, 1) }()
	<-inHandler
	if !cancelJob(running) {
		t.Fatal("cancel of a running job reported nothing to cancel")
	}
	if r := hjGet(t, env, running); r.Status != "running" || !r.CancelReq {
		t.Fatalf("running job after cancel = %+v", r)
	}
	proceed <- struct{}{}
	<-done
	block.Store(false)
	env.ExecWorker(t, `update jobs set run_after = now() where id = $1`, running)
	before := runs.Load()
	if _, err := w.Drain(ctx, 5); err != nil {
		t.Fatal(err)
	}
	r := hjGet(t, env, running)
	if r.Status != "cancelled" || runs.Load() != before {
		t.Fatalf("cancelled running job was retried: %+v (runs %d → %d)", r, before, runs.Load())
	}

	// Operator retry clears the cancellation and the job runs once more.
	var ok bool
	if err := env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var err error
		ok, err = jobs.Retry(ctx, tx, running)
		return err
	}); err != nil || !ok {
		t.Fatalf("retry of a cancelled job: ok=%v err=%v", ok, err)
	}
	if n, err := w.Drain(ctx, 5); err != nil || n != 1 {
		t.Fatalf("retried job ran %d times: %v", n, err)
	}
	if r := hjGet(t, env, running); r.Status != "succeeded" || r.CancelReq {
		t.Fatalf("retried job = %+v", r)
	}
}

// A retryable failure re-queues the job with exponential backoff and
// jitter (attempt n waits between 1s and 5s·2^(n-1)+1s); an explicit
// RetryAfter and an open circuit breaker's cool-down set the delay; a
// permanent error and the last attempt stop retries.
func TestJobBackoffOnFailure(t *testing.T) {
	env := dbtest.Setup(t)
	ctx := context.Background()
	typ := hjType("backoff")
	hjCleanup(t, env, typ)

	var mode atomic.Value
	mode.Store("plain")
	reg := jobs.NewRegistry()
	reg.Register(typ, func(context.Context, jobs.Job) error {
		switch mode.Load().(string) {
		case "after":
			return jobs.RetryAfter(errors.New("throttled"), 90*time.Second)
		case "open":
			return jobs.WithCode("provider_error", &breaker.OpenError{Name: "test", RetryAfter: 10 * time.Minute})
		case "permanent":
			return jobs.Permanent(errors.New("bad input"))
		}
		return errors.New("transient")
	})
	w := jobs.NewWorker(env.Worker, reg, jobs.WorkerOptions{Concurrency: 1, Lease: time.Minute})
	runOnce := func(id uuid.UUID) (hjRow, time.Duration) {
		t.Helper()
		env.ExecWorker(t, `update jobs set run_after = now() where id = $1`, id)
		start := time.Now()
		if n, err := w.Drain(ctx, 1); err != nil || n != 1 {
			t.Fatalf("drain: n=%d err=%v", n, err)
		}
		r := hjGet(t, env, id)
		return r, r.RunAfter.Sub(start)
	}

	id := hjEnqueue(t, env, jobs.Spec{Type: typ, MaxAttempts: 5})
	for attempt := 1; attempt <= 4; attempt++ {
		r, delay := runOnce(id)
		upper := 5*time.Second<<(attempt-1) + time.Second
		if r.Status != "queued" || r.Attempts != attempt || r.LastCode == nil || *r.LastCode != "error" {
			t.Fatalf("attempt %d: %+v", attempt, r)
		}
		// Generous slack for the database clock and the round trip.
		if delay < 900*time.Millisecond || delay > upper+2*time.Second {
			t.Fatalf("attempt %d: retry in %s, want between 1s and %s", attempt, delay, upper)
		}
		if n, _ := w.Drain(ctx, 1); n != 0 {
			t.Fatalf("attempt %d: job retried before its backoff", attempt)
		}
	}
	if r, _ := runOnce(id); r.Status != "dead" || r.AttemptRows != 5 {
		t.Fatalf("after max attempts: %+v", r)
	}

	mode.Store("after")
	id = hjEnqueue(t, env, jobs.Spec{Type: typ})
	if r, d := runOnce(id); r.Status != "queued" || d < 88*time.Second || d > 92*time.Second {
		t.Fatalf("RetryAfter(90s): retry in %s (%+v)", d, r)
	}
	mode.Store("open")
	id = hjEnqueue(t, env, jobs.Spec{Type: typ})
	if r, d := runOnce(id); r.Status != "queued" || *r.LastCode != breaker.ErrorCode || d < 10*time.Minute-2*time.Second {
		t.Fatalf("open breaker: retry in %s (%+v)", d, r)
	}
	mode.Store("permanent")
	id = hjEnqueue(t, env, jobs.Spec{Type: typ})
	if r, _ := runOnce(id); r.Status != "failed" || *r.LastCode != "permanent" || r.Attempts != 1 {
		t.Fatalf("permanent error: %+v", r)
	}
}
