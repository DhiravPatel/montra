package reconciliation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reconcile"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Candidate kinds.
const (
	KindStatementToLedger = "statement_to_ledger"
	KindPendingToPosted   = "pending_to_posted"
	KindManualToImported  = "manual_to_imported"
)

// candidateKinds is the response order of GET /reconciliation/candidates.
var candidateKinds = []string{KindStatementToLedger, KindPendingToPosted, KindManualToImported}

// Matcher parameters. candidateAlgoVersion is part of every stored set's
// input hash: bump it whenever the loaders, the matcher or the rendering
// change, so sets computed by older code are never served.
const (
	candidateAlgoVersion     = 1
	manualMinConfidenceMilli = 600
	oneToManyMaxParts        = 3
	statementRowLimit        = 2000
	ledgerRowLimit           = 5000
)

// Where candidates came from (Candidates-Source response header).
const (
	SourceStored = "stored"
	SourceLive   = "live"
	SourceMixed  = "mixed"
)

// kindInput is everything one kind's matching reads: the left and right
// records, the account currency and (statement_to_ledger only) the import
// scope. The matcher is a pure function of it.
type kindInput struct {
	kind        string
	batch       *uuid.UUID
	cur         string
	left, right []item
}

// loadKindInput loads one kind's records with the queries the matcher has
// always used. Right-hand records are not loaded when there is nothing on
// the left to match (the result is empty either way).
func loadKindInput(ctx context.Context, tx pgx.Tx, acct uuid.UUID, cur, kind string, batch *uuid.UUID) (kindInput, error) {
	in := kindInput{kind: kind, cur: cur}
	var err error
	switch kind {
	case KindStatementToLedger:
		in.batch = batch
		if in.left, err = statementRows(ctx, tx, acct, batch, cur); err != nil || len(in.left) == 0 {
			return in, err
		}
		in.right, err = ledgerRows(ctx, tx, acct, cur, "t.status <> 'voided'")
	case KindPendingToPosted:
		if in.left, err = ledgerRows(ctx, tx, acct, cur, "t.status = 'pending'"); err != nil || len(in.left) == 0 {
			return in, err
		}
		in.right, err = ledgerRows(ctx, tx, acct, cur, "t.status = 'posted'")
	case KindManualToImported:
		if in.left, err = ledgerRows(ctx, tx, acct, cur, "t.status = 'posted' and t.source <> 'import'"); err != nil || len(in.left) == 0 {
			return in, err
		}
		in.right, err = ledgerRows(ctx, tx, acct, cur, "t.status = 'posted' and t.source = 'import'")
	default:
		return in, fmt.Errorf("unknown candidate kind %q", kind)
	}
	return in, err
}

// matchKind computes one kind's candidates, in response order.
func matchKind(in kindInput) []reconcile.Candidate {
	if len(in.left) == 0 {
		return nil
	}
	switch in.kind {
	case KindStatementToLedger:
		pairs := reconcile.BestOneToOne(recItems(in.left), recItems(in.right), reconcile.MinConfidenceMilli)
		out := append([]reconcile.Candidate(nil), pairs...)
		used := map[string]bool{}
		for _, p := range pairs {
			used[p.Left.ID], used[p.Right[0].ID] = true, true
		}
		var free []reconcile.Item
		for _, r := range in.right {
			if !used[r.rec.ID] {
				free = append(free, r.rec)
			}
		}
		for _, l := range in.left {
			if used[l.rec.ID] {
				continue
			}
			if c, ok := reconcile.OneToMany(l.rec, free, oneToManyMaxParts); ok {
				out = append(out, c)
			}
		}
		return out
	case KindPendingToPosted:
		return reconcile.BestOneToOne(recItems(in.left), recItems(in.right), reconcile.MinConfidenceMilli)
	case KindManualToImported:
		return reconcile.BestOneToOne(recItems(in.left), recItems(in.right), manualMinConfidenceMilli)
	}
	return nil
}

// render turns matcher candidates into the response shape, with the
// records' current values.
func render(in kindInput, cs []reconcile.Candidate) []ReconCandidate {
	lm, rm := byID(in.left), byID(in.right)
	out := make([]ReconCandidate, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCandidate(in.kind, c, lm, rm))
	}
	return out
}

// fingerprint hashes every value the matcher and the rendering read, so
// two inputs with the same fingerprint produce the same response. Fields
// are length-prefixed (no separator ambiguity) and pointers carry a
// presence flag (nil and "" render differently).
func (in kindInput) fingerprint() string {
	h := sha256.New()
	w := func(s string) { writeField(h, s) }
	w("v" + strconv.Itoa(candidateAlgoVersion))
	w(in.kind)
	w(in.cur)
	if in.batch != nil {
		w(in.batch.String())
	} else {
		w("")
	}
	for _, side := range [][]item{in.left, in.right} {
		w(strconv.Itoa(len(side)))
		for _, x := range side {
			w(x.rec.ID)
			w(x.rec.Date.UTC().Format(time.RFC3339Nano))
			w(strconv.FormatInt(x.rec.AmountMinor, 10))
			w(x.rec.Direction)
			w(x.rec.Description)
			w(x.rec.Reference)
			w(x.ci.Side)
			w(x.ci.Date)
			w(x.ci.RecordStatus)
			w(x.ci.Status)
			w(optField(x.ci.Description))
			w(optField(x.ci.Source))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func writeField(h hash.Hash, s string) {
	_, _ = fmt.Fprintf(h, "%d:%s|", len(s), s)
}

func optField(s *string) string {
	if s == nil {
		return "-"
	}
	return "+" + *s
}

// candidateParams are the parameters a stored set was computed with.
func candidateParams(kind string) map[string]any {
	minScore := reconcile.MinConfidenceMilli
	if kind == KindManualToImported {
		minScore = manualMinConfidenceMilli
	}
	p := map[string]any{"min_confidence_milli": minScore, "max_date_distance_days": reconcile.MaxDateDistanceDays,
		"statement_row_limit": statementRowLimit, "ledger_row_limit": ledgerRowLimit}
	if kind == KindStatementToLedger {
		p["one_to_many_max_parts"] = oneToManyMaxParts
	}
	return p
}

// storedScope is the batch a kind's stored set is keyed by: only
// statement_to_ledger depends on the import scope.
func storedScope(kind string, batch *uuid.UUID) *uuid.UUID {
	if kind == KindStatementToLedger {
		return batch
	}
	return nil
}

// loadStored returns the stored candidates of the input's scope when the
// stored set was computed from exactly these inputs (same hash and matcher
// version); ok is false otherwise and the caller computes live.
func loadStored(ctx context.Context, tx pgx.Tx, acct uuid.UUID, in kindInput, fp string) (cs []reconcile.Candidate, ok bool, err error) {
	var setID uuid.UUID
	err = tx.QueryRow(ctx, `select id from reconciliation_candidate_sets where account_id = $1 and kind = $2
		and batch_id is not distinct from $3 and algo_version = $4 and input_hash = $5`,
		acct, in.kind, storedScope(in.kind, in.batch), candidateAlgoVersion, fp).Scan(&setID)
	if database.IsNoRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `select left_id, right_ids, confidence_milli, days_apart, reason_codes, reasons
		from reconciliation_candidates where set_id = $1 order by position`, setID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	lm, rm := byID(in.left), byID(in.right)
	for rows.Next() {
		var left uuid.UUID
		var right []uuid.UUID
		var c reconcile.Candidate
		var codes, texts []string
		if err := rows.Scan(&left, &right, &c.ConfidenceMilli, &c.DaysApart, &codes, &texts); err != nil {
			return nil, false, err
		}
		l, found := lm[left.String()]
		if !found || len(codes) != len(texts) {
			return nil, false, nil
		}
		c.Left = l.rec
		for _, id := range right {
			r, found := rm[id.String()]
			if !found {
				return nil, false, nil
			}
			c.Right = append(c.Right, r.rec)
		}
		c.Reasons = make([]reconcile.Reason, len(codes))
		for i := range codes {
			c.Reasons[i] = reconcile.Reason{Code: codes[i], Text: texts[i]}
		}
		cs = append(cs, c)
	}
	return cs, rows.Err() == nil, rows.Err()
}

// Candidates suggests matches for an account: the stored candidates of the
// reconciliation.candidates job when they were computed from the current
// records, the live computation otherwise (identical results either way).
// source says which path answered: stored, live, or mixed when kinds were
// answered differently.
func (s *Service) Candidates(ctx context.Context, acct uuid.UUID, kind string, batch *uuid.UUID) (out []ReconCandidate, source string, err error) {
	return s.candidates(ctx, acct, kind, batch, false)
}

// LiveCandidates always computes the candidates on request (tests and
// operators compare it with Candidates).
func (s *Service) LiveCandidates(ctx context.Context, acct uuid.UUID, kind string, batch *uuid.UUID) ([]ReconCandidate, error) {
	out, _, err := s.candidates(ctx, acct, kind, batch, true)
	return out, err
}

func (s *Service) candidates(ctx context.Context, acct uuid.UUID, kind string, batch *uuid.UUID, liveOnly bool) ([]ReconCandidate, string, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, "", err
	}
	out := []ReconCandidate{}
	stored, live := 0, 0
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		cur, _, err := ownAccount(ctx, tx, uid, acct)
		if err != nil {
			return err
		}
		for _, k := range candidateKinds {
			if kind != "" && kind != k {
				continue
			}
			in, err := loadKindInput(ctx, tx, acct, cur, k, batch)
			if err != nil {
				return err
			}
			if len(in.left) == 0 {
				continue // nothing to match: empty on either path
			}
			var cs []reconcile.Candidate
			ok := false
			if !liveOnly {
				if cs, ok, err = loadStored(ctx, tx, acct, in, in.fingerprint()); err != nil {
					return err
				}
			}
			if ok {
				stored++
			} else {
				cs = matchKind(in)
				live++
			}
			out = append(out, render(in, cs)...)
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	// Kinds with nothing to match count for neither path.
	source := SourceLive
	switch {
	case stored > 0 && live == 0:
		source = SourceStored
	case stored > 0:
		source = SourceMixed
	}
	return out, source, nil
}
