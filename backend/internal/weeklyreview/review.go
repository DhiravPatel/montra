package weeklyreview

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reviewcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// mark is a task's state in one week.
type mark struct {
	seen, skipped bool
}

func loadMarks(ctx context.Context, tx pgx.Tx, uid uuid.UUID, week time.Time) (map[string]mark, error) {
	rows, err := tx.Query(ctx, `select task_code, skipped_at is not null from weekly_review_task_marks where user_id = $1 and week_start = $2`, uid, week)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]mark{}
	for rows.Next() {
		var code string
		var skipped bool
		if err := rows.Scan(&code, &skipped); err != nil {
			return nil, err
		}
		out[code] = mark{seen: true, skipped: skipped}
	}
	return out, rows.Err()
}

// taskOrder is each code's position in TaskCodes.
var taskOrder = func() map[string]int {
	m := make(map[string]int, len(TaskCodes))
	for i, c := range TaskCodes {
		m[c] = i
	}
	return m
}()

// liveTask is one provider's live answer.
type liveTask struct {
	code string
	TaskCount
}

// countTasks runs every wired provider for the week (each code once).
func (s *Service) countTasks(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w Week, only string) ([]liveTask, error) {
	ctx = withMemo(ctx)
	out := []liveTask{}
	seen := map[string]bool{}
	for _, p := range s.Tasks {
		if p.Count == nil || !knownTask(p.Code) || seen[p.Code] || (only != "" && p.Code != only) {
			continue
		}
		seen[p.Code] = true
		tc, err := p.Count(ctx, tx, uid, w)
		if err != nil {
			return nil, err
		}
		if tc.Count < 0 {
			tc.Count = 0
		}
		out = append(out, liveTask{code: p.Code, TaskCount: tc})
	}
	sort.SliceStable(out, func(i, j int) bool { return taskOrder[out[i].code] < taskOrder[out[j].code] })
	return out, nil
}

// tasks computes the review's tasks for the week. A task is listed while
// its count is above zero (open, or skipped when marked "not this week"),
// and as done once its count reaches zero if it had something to do
// earlier that week. When markSeen is set, tasks with something to do are
// recorded as seen for the week.
func (s *Service) tasks(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w Week, markSeen bool) ([]WeeklyReviewTask, error) {
	live, err := s.countTasks(ctx, tx, uid, w, "")
	if err != nil {
		return nil, err
	}
	marks, err := loadMarks(ctx, tx, uid, w.Start)
	if err != nil {
		return nil, err
	}
	out := []WeeklyReviewTask{}
	var newlySeen []string
	for _, t := range live {
		m := marks[t.code]
		switch {
		case t.Count > 0 && m.skipped:
			out = append(out, WeeklyReviewTask{Code: t.code, Count: t.Count, Status: statusSkipped, Link: t.Link})
		case t.Count > 0:
			out = append(out, WeeklyReviewTask{Code: t.code, Count: t.Count, Status: statusOpen, Link: t.Link})
		case m.seen:
			out = append(out, WeeklyReviewTask{Code: t.code, Count: 0, Status: statusDone, Link: t.Link})
		}
		if t.Count > 0 && !m.seen {
			newlySeen = append(newlySeen, t.code)
		}
	}
	if markSeen && len(newlySeen) > 0 {
		if _, err := tx.Exec(ctx, `insert into weekly_review_task_marks (user_id, week_start, task_code)
			select $1, $2, unnest($3::text[]) on conflict do nothing`, uid, w.Start, newlySeen); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func taskCounts(ts []WeeklyReviewTask) (open, done, skipped int) {
	for _, t := range ts {
		switch t.Status {
		case statusOpen:
			open++
		case statusDone:
			done++
		case statusSkipped:
			skipped++
		}
	}
	return
}

// finishedWeek is a finished review's ID and stored week start.
type finishedWeek struct {
	id    uuid.UUID
	start time.Time
}

func loadFinished(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]finishedWeek, error) {
	rows, err := tx.Query(ctx, `select id, week_start from weekly_reviews where user_id = $1 order by week_start`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (finishedWeek, error) {
		var f finishedWeek
		err := r.Scan(&f.id, &f.start)
		return f, err
	})
}

func finishedStarts(fs []finishedWeek) []time.Time {
	out := make([]time.Time, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.start)
	}
	return out
}

// finishedFor is the finished review that counts for week w, if any.
func finishedFor(fs []finishedWeek, w Week) *finishedWeek {
	for i := range fs {
		if reviewcalc.CountsFor(fs[i].start, w.WeekStart).Start.Equal(w.Start) {
			return &fs[i]
		}
	}
	return nil
}

func streakDTO(fs []finishedWeek, w Week) WeeklyReviewStreak {
	st := reviewcalc.ComputeStreak(finishedStarts(fs), w.calc(), w.WeekStart)
	out := WeeklyReviewStreak{Weeks: st.Weeks, FinishedThisWeek: st.FinishedThisWeek, Longest: st.Longest}
	if st.Since != nil {
		since := dateStr(st.Since.Start)
		out.Since = &since
	}
	return out
}

func weekDTO(w Week) WeeklyReviewWeek {
	return WeeklyReviewWeek{Start: dateStr(w.Start), End: dateStr(w.End), Timezone: w.Timezone, WeekStartsOn: weekdayName(w.WeekStart)}
}

// numbers computes the week in numbers for w and the week before.
func (s *Service) numbers(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w Week) (WeekNumbers, error) {
	prev := w.calc().Previous()
	out := WeekNumbers{From: dateStr(w.Start), To: dateStr(w.End), PreviousFrom: dateStr(prev.Start), PreviousTo: dateStr(prev.End),
		Currencies: []WeekCurrencyNumbers{}, Notes: numberNotes, NoteCodes: numberNoteCodes}
	if s.Numbers == nil {
		return out, nil
	}
	cs, err := s.Numbers(ctx, tx, uid, w)
	if err != nil {
		return out, err
	}
	if cs != nil {
		out.Currencies = cs
	}
	return out, nil
}

// review builds this week's review inside tx.
func (s *Service) review(ctx context.Context, tx pgx.Tx, uid uuid.UUID, withNumbers bool) (*WeeklyReview, error) {
	p, err := loadPrefs(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	w := s.currentWeek(p)
	ts, err := s.tasks(ctx, tx, uid, w, true)
	if err != nil {
		return nil, err
	}
	fs, err := loadFinished(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := &WeeklyReview{Week: weekDTO(w), Today: dateStr(w.Today), Status: reviewOpen, Tasks: ts, Streak: streakDTO(fs, w),
		Numbers: WeekNumbers{Currencies: []WeekCurrencyNumbers{}, Notes: numberNotes, NoteCodes: numberNoteCodes}}
	out.OpenTasks, out.DoneTasks, out.SkippedTasks = taskCounts(ts)
	if f := finishedFor(fs, w); f != nil {
		out.Status = reviewFinished
		rec, err := loadRecord(ctx, tx, uid, f.id, p)
		if err != nil {
			return nil, err
		}
		out.FinishedReview = rec
	}
	if withNumbers {
		if out.Numbers, err = s.numbers(ctx, tx, uid, w); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns this week's review with its live tasks, streak and the week
// in numbers.
func (s *Service) Get(ctx context.Context) (*WeeklyReview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *WeeklyReview
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.review(ctx, tx, uid, true)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Summary returns the dashboard figures: this week's open task count and
// the streak.
func (s *Service) Summary(ctx context.Context) (*WeeklyReviewSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *WeeklyReviewSummary
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := s.review(ctx, tx, uid, false)
		if err != nil {
			return err
		}
		out = &WeeklyReviewSummary{Week: r.Week, Status: r.Status, OpenTasks: r.OpenTasks, Streak: r.Streak}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// checkWeek refuses a request made for a week that is no longer the
// current one (the week rolled over, or the week start changed).
func checkWeek(field, given string, w Week) error {
	if _, err := reviewcalc.ParseDate(given); err != nil {
		return apperr.FieldError(field, "Use YYYY-MM-DD.")
	}
	if given != dateStr(w.Start) {
		return apperr.ConflictCode("review_week_changed", "This week's review has changed. Reload it and try again.",
			map[string]string{"week_start": dateStr(w.Start)})
	}
	return nil
}

// SetSkip marks a task "not this week" (skip true) or undoes it, for this
// week, and returns the review.
func (s *Service) SetSkip(ctx context.Context, code string, in WeeklyReviewTaskInput, skip bool) (*WeeklyReview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if !knownTask(code) {
		return nil, apperr.NotFound("task")
	}
	var out *WeeklyReview
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, uid); err != nil {
			return err
		}
		p, err := loadPrefs(ctx, tx, uid)
		if err != nil {
			return err
		}
		w := s.currentWeek(p)
		if err := checkWeek("body.week_start", in.WeekStart, w); err != nil {
			return err
		}
		if skip {
			live, err := s.countTasks(ctx, tx, uid, w, code)
			if err != nil {
				return err
			}
			if len(live) == 0 || live[0].Count == 0 {
				return apperr.ConflictCode("task_nothing_to_do", "This task has nothing to do this week.", map[string]string{"code": code})
			}
			if _, err := tx.Exec(ctx, `insert into weekly_review_task_marks (user_id, week_start, task_code, skipped_at) values ($1,$2,$3,now())
				on conflict (user_id, week_start, task_code) do update set skipped_at = coalesce(weekly_review_task_marks.skipped_at, now())`,
				uid, w.Start, code); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `update weekly_review_task_marks set skipped_at = null
			where user_id = $1 and week_start = $2 and task_code = $3 and skipped_at is not null`, uid, w.Start, code); err != nil {
			return err
		}
		action := "task_unskipped"
		if skip {
			action = "task_skipped"
		}
		if err := record(ctx, tx, uid, auditEntityTaskMarks, nil, action, map[string]any{"code": code, "week_start": dateStr(w.Start)}); err != nil {
			return err
		}
		out, err = s.review(ctx, tx, uid, true)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Finish finishes this week's review with a snapshot of the task counts
// and an optional private note (idempotent; one per week).
func (s *Service) Finish(ctx context.Context, key string, in WeeklyReviewFinishInput) (*WeeklyReviewRecord, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out WeeklyReviewRecord
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "weekly_review.finish", in, func() (WeeklyReviewRecord, error) {
			if err := lockUser(ctx, tx, uid); err != nil {
				return WeeklyReviewRecord{}, err
			}
			p, err := loadPrefs(ctx, tx, uid)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			w := s.currentWeek(p)
			note, err := cleanNote("body.note", in.Note)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			if err := checkWeek("body.week_start", in.WeekStart, w); err != nil {
				return WeeklyReviewRecord{}, err
			}
			fs, err := loadFinished(ctx, tx, uid)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			if f := finishedFor(fs, w); f != nil {
				return WeeklyReviewRecord{}, alreadyReviewed(f.id)
			}
			ts, err := s.tasks(ctx, tx, uid, w, true)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			snap := make([]WeeklyReviewSnapshotTask, 0, len(ts))
			for _, t := range ts {
				snap = append(snap, WeeklyReviewSnapshotTask{Code: t.Code, Count: t.Count, Status: t.Status})
			}
			open, _, _ := taskCounts(ts)
			raw, err := json.Marshal(snap)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			id := uuid.New()
			_, err = tx.Exec(ctx, `insert into weekly_reviews (id, user_id, week_start, week_end, week_starts_on, timezone, tasks, open_tasks, note,
				note_updated_at) values ($1,$2,$3,$4,$5,$6,$7,$8,$9, case when $9::text is null then null else now() end)`,
				id, uid, w.Start, w.End, int16(w.WeekStart), w.Timezone, raw, open, note)
			if database.IsUniqueViolation(err, "weekly_reviews_user_week_key") {
				return WeeklyReviewRecord{}, alreadyReviewed(uuid.Nil)
			}
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			if err := record(ctx, tx, uid, auditEntityReview, &id, "finished", map[string]any{"week_start": dateStr(w.Start), "tasks": len(snap),
				"open_tasks": open, "has_note": note != nil}); err != nil {
				return WeeklyReviewRecord{}, err
			}
			rec, err := loadRecord(ctx, tx, uid, id, p)
			if err != nil {
				return WeeklyReviewRecord{}, err
			}
			return *rec, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func alreadyReviewed(id uuid.UUID) error {
	var params map[string]string
	if id != uuid.Nil {
		params = map[string]string{"review_id": id.String()}
	}
	return apperr.ConflictCode("week_already_reviewed", "This week's review is already finished.", params)
}

const recordCols = `id, week_start, week_end, week_starts_on, timezone, finished_at, tasks, open_tasks, note, note_updated_at, version`

func scanRecord(r pgx.Row, p prefs) (*WeeklyReviewRecord, error) {
	var x WeeklyReviewRecord
	var start, end time.Time
	var ws int16
	var raw []byte
	if err := r.Scan(&x.ID, &start, &end, &ws, &x.Week.Timezone, &x.FinishedAt, &raw, &x.OpenTasks, &x.Note, &x.NoteUpdatedAt, &x.Version); err != nil {
		return nil, err
	}
	x.Week.Start, x.Week.End, x.Week.WeekStartsOn = dateStr(start), dateStr(end), weekdayName(time.Weekday(ws))
	cf := reviewcalc.CountsFor(start, p.weekStart)
	x.CountsFor = WeeklyReviewWeek{Start: dateStr(cf.Start), End: dateStr(cf.End), Timezone: p.tz, WeekStartsOn: weekdayName(p.weekStart)}
	x.Tasks = []WeeklyReviewSnapshotTask{}
	if err := json.Unmarshal(raw, &x.Tasks); err != nil {
		return nil, err
	}
	return &x, nil
}

// loadRecord reads one of uid's finished reviews (404 for anyone else's).
func loadRecord(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, p prefs) (*WeeklyReviewRecord, error) {
	x, err := scanRecord(tx.QueryRow(ctx, `select `+recordCols+` from weekly_reviews where id = $1 and user_id = $2`, id, uid), p)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("weekly_review")
	}
	return x, err
}
