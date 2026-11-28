package search

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/jobs"
)

// JobIndex maintains transactions.search_document (JOB-001 "search
// indexing"). Before this round the transactions section matched with
// ILIKE over description, notes and the merchant name on every query (no
// tsvector was built per query, and no full-text index existed). Now a
// trigger fills the stored document on insert and when those columns
// change, and this hourly job (1) backfills rows that still have no
// document (rows from before migration 000039, in bounded batches) and
// (2) rebuilds the documents of transactions whose merchant was renamed or
// merged since the last run, which no row trigger can see. It also records
// the index health: search_index_state.pending is how many rows still lack
// a document after the run, and montra_search_index_pending exposes it.
const JobIndex = "search.index"

// indexBatch bounds one backfill statement; the job loops until the batch
// is not full or indexMaxBatches is reached, and the next run continues.
const (
	indexBatch      = 5000
	indexMaxBatches = 40
)

// RegisterJobs registers the index handler (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobIndex, func(ctx context.Context, _ jobs.Job) error { return s.Index(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// IndexReport is what one run did.
type IndexReport struct {
	Backfilled int64
	Reindexed  int64
	Pending    int64
}

// Index runs one indexing pass (exported for tests).
func (s *Service) Index(ctx context.Context) error {
	r, err := s.index(ctx)
	if err != nil {
		return err
	}
	if s.Metrics != nil {
		s.Metrics.SearchIndexPending.Set(float64(r.Pending))
	}
	if r.Pending > 0 {
		slog.WarnContext(ctx, "search index backfill incomplete; the next run continues",
			slog.Int64("pending", r.Pending), slog.Int64("backfilled", r.Backfilled))
	}
	return nil
}

func (s *Service) index(ctx context.Context) (IndexReport, error) {
	var r IndexReport
	// Backfill in bounded batches, each its own transaction, so the lock
	// footprint on the hottest table stays small.
	for range indexMaxBatches {
		var n int64
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `update transactions t set search_document = montra.transaction_search_document(t.description, t.notes, t.merchant_id)
				where t.id in (select id from transactions where search_document is null limit $1)`, indexBatch)
			n = tag.RowsAffected()
			return err
		})
		if err != nil {
			return r, err
		}
		r.Backfilled += n
		if n < indexBatch {
			break
		}
	}
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var mark time.Time
		var since *time.Time
		if err := tx.QueryRow(ctx, `select now(), (select merchants_through from search_index_state where id = 1)`).Scan(&mark, &since); err != nil {
			return err
		}
		// Merchant renames and merges change the name a transaction's
		// document carries; rebuild the documents of those merchants'
		// transactions (the first run has no watermark and rebuilds none:
		// the backfill above covered everything).
		if since != nil {
			tag, err := tx.Exec(ctx, `update transactions t set search_document = montra.transaction_search_document(t.description, t.notes, t.merchant_id)
				where t.merchant_id in (select id from merchants where updated_at >= $1::timestamptz - interval '5 minutes')`, *since)
			if err != nil {
				return err
			}
			r.Reindexed = tag.RowsAffected()
		}
		if err := tx.QueryRow(ctx, `select count(*) from transactions where search_document is null`).Scan(&r.Pending); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into search_index_state (id, merchants_through, pending, indexed_at) values (1, $1, $2, now())
			on conflict (id) do update set merchants_through = excluded.merchants_through, pending = excluded.pending, indexed_at = now()`, mark, r.Pending)
		return err
	})
	return r, err
}

// tsQuery turns a search string into a prefix tsquery for the simple
// configuration: every word must match the start of a word in the document
// ("din piz" matches "Pizza dinner"). Characters outside letters, digits
// and marks are dropped so the input can never change the query's shape;
// an empty result means the query has no searchable word.
func tsQuery(q string) string {
	var terms []string
	for _, w := range strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) }) {
		terms = append(terms, "'"+strings.ToLower(w)+"':*")
	}
	return strings.Join(terms, " & ")
}
