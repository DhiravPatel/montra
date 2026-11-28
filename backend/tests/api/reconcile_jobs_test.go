package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/reconciliation"
	"montra/backend/internal/testutil/apitest"
)

// Reconciliation candidates as a background job (JOB-001): the
// reconciliation.candidates job stores an account's candidates after record
// changes (outbox) and hourly (sweep); GET /reconciliation/candidates serves
// them only while they were computed from the current records and computes
// live otherwise, with identical results.

type reconFixture struct {
	s                *apitest.Server
	c                *apitest.Client
	uid, acct, batch string
	streaming        map[string]any
	coffee           map[string]any
	pending, posted  map[string]any
}

// rjCandidates returns the candidates (as decoded JSON) and their source.
func rjCandidates(t *testing.T, c *apitest.Client, acct, query string) ([]any, string) {
	t.Helper()
	r := c.Do(t, http.MethodGet, "/reconciliation/candidates?account_id="+acct+query, nil).Expect(t, http.StatusOK)
	src := r.Headers.Get("Candidates-Source")
	if src != reconciliation.SourceStored && src != reconciliation.SourceLive && src != reconciliation.SourceMixed {
		t.Fatalf("Candidates-Source = %q", src)
	}
	return r.List(), src
}

// rjLive is the live computation through the service (never the stored
// sets), decoded like a response.
func rjLive(t *testing.T, f *reconFixture, kind string, batch *uuid.UUID) []any {
	t.Helper()
	ctx := identity.With(context.Background(), identity.Principal{UserID: uuid.MustParse(f.uid)})
	l, err := f.s.Svcs.Recon.LiveCandidates(ctx, uuid.MustParse(f.acct), kind, batch)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var out []any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// rjSameAsLive asserts the endpoint's answer for the whole account and the
// import scope (and, with perKind, each kind) equals the live computation,
// and returns the sources seen. Requests are kept few: the read rate limit
// applies per user.
func rjSameAsLive(t *testing.T, f *reconFixture, perKind bool) map[string]string {
	t.Helper()
	bid := uuid.MustParse(f.batch)
	sources := map[string]string{}
	type query struct {
		name, query, kind string
		batch             *uuid.UUID
	}
	qs := []query{{"all", "", "", nil}, {"batch", "&batch_id=" + f.batch, "", &bid}}
	if perKind {
		qs = append(qs, query{"statement", "&kind=statement_to_ledger", "statement_to_ledger", nil},
			query{"pending", "&kind=pending_to_posted", "pending_to_posted", nil},
			query{"manual", "&kind=manual_to_imported", "manual_to_imported", nil},
			query{"batch statement", "&kind=statement_to_ledger&batch_id=" + f.batch, "statement_to_ledger", &bid})
	}
	for _, q := range qs {
		got, src := rjCandidates(t, f.c, f.acct, q.query)
		want := rjLive(t, f, q.kind, q.batch)
		if !reflect.DeepEqual(got, want) {
			gb, _ := json.MarshalIndent(got, "", " ")
			wb, _ := json.MarshalIndent(want, "", " ")
			t.Fatalf("%s (%s) differs from live:\n%s\nlive:\n%s", q.name, src, gb, wb)
		}
		sources[q.name] = src
	}
	return sources
}

func rjKinds(cands []any) map[string]int {
	out := map[string]int{}
	for _, c := range cands {
		out[c.(map[string]any)["kind"].(string)]++
	}
	return out
}

// rjSets is a digest of the account's stored sets and their candidates.
func rjSets(t *testing.T, s *apitest.Server, acct string) (ids, content string) {
	t.Helper()
	ids = workerString(t, s, `select coalesce(string_agg(id::text || '/' || input_hash || '/' || computed_at::text, ',' order by kind, batch_id nulls first), '')
		from reconciliation_candidate_sets where account_id = $1`, acct)
	content = workerString(t, s, `select coalesce(string_agg(row(cs.kind, cs.batch_id, cs.input_hash, cs.candidate_count, c.position, c.cardinality, c.left_side,
			c.left_id, c.right_ids, c.confidence_milli, c.days_apart, c.reason_codes, c.reasons, c.reason_params)::text, ','
			order by cs.kind, cs.batch_id nulls first, c.position), '')
		from reconciliation_candidate_sets cs left join reconciliation_candidates c on c.set_id = cs.id where cs.account_id = $1`, acct)
	return ids, content
}

// newReconFixture builds an account with every candidate kind:
// statement row ↔ manual transaction (one-to-one), a card settlement row ↔
// two purchases (one-to-many), pending ↔ posted, and manual ↔ imported.
func newReconFixture(t *testing.T, s *apitest.Server, name string) *reconFixture {
	t.Helper()
	c, _ := s.Login(t, s.Register(t, name))
	f := &reconFixture{s: s, c: c, uid: userIDOf(t, c)}
	today := time.Now()
	d := func(n int) string { return today.AddDate(0, 0, -n).Format(day) }
	f.acct = createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": today.AddDate(0, -1, 0).Format(day)})["id"].(string)
	f.streaming = createTx(t, c, map[string]any{"type": "expense", "account_id": f.acct, "amount": "499", "description": "Streaming plan", "local_date": d(5)})
	f.coffee = createTx(t, c, map[string]any{"type": "expense", "account_id": f.acct, "amount": "150", "description": "Coffee", "local_date": d(4)})
	createTx(t, c, map[string]any{"type": "expense", "account_id": f.acct, "amount": "200", "description": "Snacks", "local_date": d(4)})
	f.pending = createTx(t, c, map[string]any{"type": "expense", "account_id": f.acct, "amount": "300", "status": "pending", "description": "Hotel hold",
		"local_date": d(1)})
	f.posted = createTx(t, c, map[string]any{"type": "expense", "account_id": f.acct, "amount": "300", "description": "Hotel", "local_date": d(0)})
	csv := fmt.Sprintf("Date,Description,Amount\n%s,STREAMING PLAN,-499.00\n%s,CARD SETTLEMENT,-350.00\n%s,INTEREST CREDIT,1200.00\n", d(5), d(3), d(2))
	b := startImport(t, s, c, f.acct, []byte(csv))
	f.batch = b["id"].(string)
	// Keep the settlement as a statement line (skip importing it): a row
	// edit, which also emits import.rows_changed.
	settlement := rowContaining(t, importRows(t, c, f.batch, "ready"), "CARD SETTLEMENT")
	c.Do(t, http.MethodPatch, "/imports/"+f.batch+"/rows/"+settlement["id"].(string), map[string]any{"decision": "skip"}).Expect(t, http.StatusOK)
	b = batch(t, c, f.batch)
	c.Do(t, http.MethodPost, "/imports/"+f.batch+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	// The same interest typed in by hand after the import.
	createTx(t, c, map[string]any{"type": "income", "account_id": f.acct, "amount": "1200", "description": "Interest credit", "local_date": d(2)})
	s.RunJobs(t)
	return f
}

// Stored candidates equal the live ones for every kind and scope; a
// missing set falls back to live with the same answer; a re-run changes
// nothing; another user sees nothing.
func TestReconcileJobStoredEqualsLive(t *testing.T) {
	s := apitest.New(t, nil)
	f := newReconFixture(t, s, "rjstored")

	all, src := rjCandidates(t, f.c, f.acct, "")
	if src != reconciliation.SourceStored {
		t.Fatalf("after the jobs ran, source = %s", src)
	}
	kinds := rjKinds(all)
	if kinds["statement_to_ledger"] != 2 || kinds["pending_to_posted"] != 1 || kinds["manual_to_imported"] != 1 {
		t.Fatalf("candidate kinds = %v: %v", kinds, all)
	}
	var oneToMany map[string]any
	for _, c := range all {
		if m := c.(map[string]any); m["cardinality"] == "one_to_many" {
			oneToMany = m
		}
	}
	if oneToMany == nil || len(oneToMany["right"].([]any)) != 2 || oneToMany["reason_codes"].([]any)[0] != "amounts_add_up" {
		t.Fatalf("one-to-many settlement: %v", oneToMany)
	}
	for name, src := range rjSameAsLive(t, f, true) {
		if src != reconciliation.SourceStored {
			t.Errorf("%s answered %s, want stored", name, src)
		}
	}
	// Persisted with score, reason codes and the parameters used.
	if n := workerCount(t, s, `select count(*) from reconciliation_candidates c join reconciliation_candidate_sets cs on cs.id = c.set_id
		where cs.account_id = $1 and cs.batch_id is null and c.confidence_milli between 500 and 1000 and cardinality(c.reason_codes) >= 1
		and c.reason_params ? 'days_apart' and cs.params ? 'min_confidence_milli' and cs.algo_version = 1 and cs.user_id = $2`, f.acct, f.uid); n != 4 {
		t.Fatalf("stored candidates with scores and reasons = %d", n)
	}
	if n := workerCount(t, s, `select count(*) from reconciliation_candidate_sets where account_id = $1 and batch_id = $2
		and kind = 'statement_to_ledger' and candidate_count = 2`, f.acct, f.batch); n != 1 {
		t.Fatalf("import-scoped set = %d", n)
	}

	// Idempotent re-run: the job and a direct refresh leave every set
	// (id, hash, computed_at) and candidate as it was.
	ids, content := rjSets(t, s, f.acct)
	r10Enqueue(t, s, jobs.Spec{Type: reconciliation.JobCandidates, UserID: ptrUUID(f.uid),
		Payload: map[string]any{"user_id": f.uid, "account_id": f.acct}, DedupeKey: "rj-rerun:" + f.acct})
	r10Enqueue(t, s, jobs.Spec{Type: reconciliation.JobCandidates, UserID: ptrUUID(f.uid), Payload: map[string]any{"user_id": f.uid},
		DedupeKey: "rj-rerun-user:" + f.acct})
	s.RunJobs(t)
	rep, err := s.WorkerSvcs.Recon.RefreshAccount(context.Background(), uuid.MustParse(f.uid), uuid.MustParse(f.acct))
	if err != nil || rep.Computed != 0 || rep.Unchanged != 4 {
		t.Fatalf("re-run: %+v %v", rep, err)
	}
	if ids2, content2 := rjSets(t, s, f.acct); ids2 != ids || content2 != content {
		t.Fatalf("re-run changed the stored sets:\n%s\n%s", ids, ids2)
	}
	// Recomputing from scratch stores the same candidates.
	s.Env.ExecWorker(t, `delete from reconciliation_candidate_sets where account_id = $1`, f.acct)
	if _, src := rjCandidates(t, f.c, f.acct, ""); src != reconciliation.SourceLive {
		t.Fatalf("without stored sets, source = %s", src)
	}
	again, _ := rjCandidates(t, f.c, f.acct, "")
	if !reflect.DeepEqual(again, all) {
		t.Fatal("live answer differs from the stored one")
	}
	if _, err := s.WorkerSvcs.Recon.RefreshAccount(context.Background(), uuid.MustParse(f.uid), uuid.MustParse(f.acct)); err != nil {
		t.Fatal(err)
	}
	if _, content3 := rjSets(t, s, f.acct); content3 != content {
		t.Fatalf("recomputed candidates differ:\n%s\n%s", content, content3)
	}

	// No cross-user leakage: the API, RLS reads, and the other user's own
	// (empty) account.
	other, _ := s.Login(t, s.Register(t, "rjstoredother"))
	otherID := userIDOf(t, other)
	other.Do(t, http.MethodGet, "/reconciliation/candidates?account_id="+f.acct, nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodGet, "/reconciliation/candidates?account_id="+f.acct+"&batch_id="+f.batch, nil).Expect(t, http.StatusNotFound)
	otherAcct := createAccount(t, other, map[string]any{"name": "Mine", "account_type": "bank", "currency": "INR", "opening_balance": "10"})["id"].(string)
	if l, _ := rjCandidates(t, other, otherAcct, "&batch_id="+f.batch); len(l) != 0 {
		t.Fatalf("another user's batch scope leaked: %v", l)
	}
	ctx := context.Background()
	for _, who := range []struct {
		id   string
		want int
	}{{otherID, 0}, {f.uid, 4}} {
		var n int
		if err := s.Env.App.WithUserReadTx(ctx, uuid.MustParse(who.id), func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `select count(*) from reconciliation_candidates c join reconciliation_candidate_sets cs on cs.id = c.set_id
				where cs.batch_id is null`).Scan(&n)
		}); err != nil || n != who.want {
			t.Fatalf("user %s reads %d stored candidates (%v), want %d", who.id, n, err, who.want)
		}
	}
}

// Edits, voids, matches and undoing a match make the stored set stale at
// once (the endpoint answers live, never the old set), and the outbox run
// stores the new answer; a change no event announced is answered live
// until the hourly sweep catches up.
func TestReconcileJobInvalidationAndStaleFallback(t *testing.T) {
	s := apitest.New(t, nil)
	f := newReconFixture(t, s, "rjinvalidate")
	c := f.c
	if _, src := rjCandidates(t, c, f.acct, ""); src != reconciliation.SourceStored {
		t.Fatalf("source = %s", src)
	}
	expectStale := func(step string) {
		t.Helper()
		got, src := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger")
		if src != reconciliation.SourceLive {
			t.Fatalf("%s: statement candidates answered %s before the job ran", step, src)
		}
		if want := rjLive(t, f, "statement_to_ledger", nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: live fallback differs from the live computation", step)
		}
		s.RunJobs(t)
		for name, src := range rjSameAsLive(t, f, false) {
			if src != reconciliation.SourceStored {
				t.Fatalf("%s: after the job %s answered %s", step, name, src)
			}
		}
	}

	// Edit: the coffee no longer adds up with the snacks to the settlement.
	c.Do(t, http.MethodPatch, "/transactions/"+f.coffee["id"].(string), map[string]any{"version": f.coffee["version"], "amount": "160"}).
		Expect(t, http.StatusOK)
	expectStale("edit")
	l, _ := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger")
	if len(l) != 1 || l[0].(map[string]any)["cardinality"] != "one_to_one" {
		t.Fatalf("after the edit: %v", l)
	}

	// Void: the streaming transaction is gone from the ledger side.
	c.Do(t, http.MethodDelete, "/transactions/"+f.streaming["id"].(string), nil).Expect(t, http.StatusOK)
	expectStale("void")
	if l, _ := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger"); len(l) != 0 {
		t.Fatalf("after the void: %v", l)
	}

	// Restore brings it back.
	c.Do(t, http.MethodPost, "/transactions/"+f.streaming["id"].(string)+"/restore", nil).Expect(t, http.StatusOK)
	expectStale("restore")
	l, _ = rjCandidates(t, c, f.acct, "&kind=statement_to_ledger")
	if len(l) != 1 {
		t.Fatalf("after the restore: %v", l)
	}
	row := l[0].(map[string]any)["left"].(map[string]any)["import_row_id"].(string)

	// Match: confirming the statement match removes it from the candidates.
	m := c.Do(t, http.MethodPost, "/reconciliation/matches", map[string]any{"kind": "statement_to_ledger", "account_id": f.acct,
		"statement_row_ids": []string{row}, "transaction_ids": []string{f.streaming["id"].(string)}}).Expect(t, http.StatusCreated).Data()
	expectStale("match")
	if l, _ := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger"); len(l) != 0 {
		t.Fatalf("after the match: %v", l)
	}
	// Dismiss (undo the match): the candidate is back.
	c.Do(t, http.MethodDelete, "/reconciliation/matches/"+m["id"].(string), nil).Expect(t, http.StatusOK)
	expectStale("unmatch")
	if l, _ := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger"); len(l) != 1 {
		t.Fatalf("after the unmatch: %v", l)
	}
	// Pending → posted match: the pending side is voided.
	c.Do(t, http.MethodPost, "/reconciliation/matches", map[string]any{"kind": "pending_to_posted", "account_id": f.acct,
		"transaction_ids": []string{f.pending["id"].(string), f.posted["id"].(string)}}).Expect(t, http.StatusCreated)
	if _, src := rjCandidates(t, c, f.acct, "&kind=pending_to_posted"); src == reconciliation.SourceStored {
		t.Fatal("pending candidates answered from the stored set after the match")
	}
	s.RunJobs(t)
	if l, src := rjCandidates(t, c, f.acct, "&kind=pending_to_posted"); len(l) != 0 {
		t.Fatalf("pending candidates after the match (%s): %v", src, l)
	}
	rjSameAsLive(t, f, false)

	// A change no event announced (a direct write, as by an operator):
	// the stored set no longer matches the records, so the endpoint
	// answers live; the hourly sweep then stores the new answer.
	s.Env.ExecWorker(t, `update transactions set description = 'Streaming plan family' where id = $1`, f.streaming["id"])
	if _, src := rjCandidates(t, c, f.acct, "&kind=statement_to_ledger"); src != reconciliation.SourceLive {
		t.Fatalf("stale set served: %s", src)
	}
	l, _ = rjCandidates(t, c, f.acct, "&kind=statement_to_ledger")
	if d := l[0].(map[string]any)["right"].([]any)[0].(map[string]any)["description"]; d != "Streaming plan family" {
		t.Fatalf("stale description: %v", d)
	}
	rjSameAsLive(t, f, false)
	r10Enqueue(t, s, jobs.Spec{Type: reconciliation.JobCandidates, DedupeKey: "rj-sweep:" + f.acct})
	s.RunJobs(t)
	for name, src := range rjSameAsLive(t, f, false) {
		if src != reconciliation.SourceStored {
			t.Fatalf("after the sweep %s answered %s", name, src)
		}
	}
	// An old matcher version is never served.
	s.Env.ExecWorker(t, `update reconciliation_candidate_sets set algo_version = 99 where account_id = $1`, f.acct)
	if _, src := rjCandidates(t, c, f.acct, ""); src != reconciliation.SourceLive {
		t.Fatalf("other matcher version served: %s", src)
	}
	r10Enqueue(t, s, jobs.Spec{Type: reconciliation.JobCandidates, DedupeKey: "rj-sweep2:" + f.acct})
	s.RunJobs(t)
	if _, src := rjCandidates(t, c, f.acct, ""); src != reconciliation.SourceStored {
		t.Fatalf("sweep did not replace the old version: %s", src)
	}
}

// Only the worker writes candidates: the API role gets 42501 for every
// write, and the job is wired to the outbox events and the schedule.
func TestReconcileCandidatesWorkerOnlyWrites(t *testing.T) {
	s := apitest.New(t, nil)
	f := newReconFixture(t, s, "rjrls")
	ctx := context.Background()
	setID := workerString(t, s, `select id::text from reconciliation_candidate_sets where account_id = $1 and kind = 'statement_to_ledger' and batch_id is null`, f.acct)
	for _, q := range []string{
		`insert into reconciliation_candidate_sets (user_id, account_id, kind, algo_version, input_hash) values ('` + f.uid + `', '` + f.acct +
			`', 'pending_to_posted', 1, '` + fmt.Sprintf("%064d", 0) + `')`,
		`update reconciliation_candidate_sets set candidate_count = 0`,
		`delete from reconciliation_candidate_sets`,
		`insert into reconciliation_candidates (set_id, position, user_id, account_id, kind, cardinality, left_side, left_id, right_ids, confidence_milli, days_apart)
			values ('` + setID + `', 99, '` + f.uid + `', '` + f.acct + `', 'statement_to_ledger', 'one_to_one', 'statement', gen_random_uuid(), array[gen_random_uuid()], 900, 0)`,
		`update reconciliation_candidates set confidence_milli = 1000`,
		`delete from reconciliation_candidates`,
	} {
		err := s.Env.App.WithUserTx(ctx, uuid.MustParse(f.uid), func(tx pgx.Tx) error { _, err := tx.Exec(ctx, q); return err })
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatalf("API role ran %q: %v", q, err)
		}
	}
	if n := workerCount(t, s, `select count(*) from reconciliation_candidates c join reconciliation_candidate_sets cs on cs.id = c.set_id
		where cs.account_id = $1 and cs.batch_id is null`, f.acct); n != 4 {
		t.Fatalf("stored candidates after the refused writes = %d", n)
	}
	// Payloads carry ids only.
	if n := workerCount(t, s, `select count(*) from jobs where type = $1 and user_id = $2
		and (payload - 'user_id' - 'account_id') <> '{}'::jsonb`, reconciliation.JobCandidates, f.uid); n != 0 {
		t.Fatalf("%d candidate jobs carry more than ids", n)
	}
	if n := workerCount(t, s, `select count(*) from jobs where type = $1 and user_id = $2 and status = 'succeeded'`, reconciliation.JobCandidates, f.uid); n == 0 {
		t.Fatal("no candidate job ran from the outbox")
	}
}

func ptrUUID(s string) *uuid.UUID {
	id := uuid.MustParse(s)
	return &id
}
