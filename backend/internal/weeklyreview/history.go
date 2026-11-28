package weeklyreview

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reviewcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
)

// HistoryInput pages through finished reviews.
type HistoryInput struct {
	Cursor string `query:"cursor" maxLength:"512" doc:"meta.next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"30"`
}

type historyCursor struct {
	W  time.Time `json:"w"`
	ID uuid.UUID `json:"i"`
}

// History lists the caller's finished reviews, newest week first.
func (s *Service) History(ctx context.Context, in HistoryInput) ([]WeeklyReviewListItem, string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, "", err
	}
	if in.Limit <= 0 || in.Limit > historyPageMax {
		in.Limit = historyPageDefault
	}
	var cur historyCursor
	if err := httpx.DecodeCursor(in.Cursor, &cur); err != nil {
		return nil, "", err
	}
	var after *time.Time
	if in.Cursor != "" {
		after = &cur.W
	}
	out := []WeeklyReviewListItem{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id, week_start, week_end, finished_at, jsonb_array_length(tasks), open_tasks, note is not null
			from weekly_reviews where user_id = $1 and ($2::date is null or (week_start, id) < ($2::date, $3))
			order by week_start desc, id desc limit $4`, uid, after, cur.ID, in.Limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var x WeeklyReviewListItem
			var start, end time.Time
			if err := rows.Scan(&x.ID, &start, &end, &x.FinishedAt, &x.TaskCount, &x.OpenTasks, &x.HasNote); err != nil {
				return err
			}
			x.WeekStart, x.WeekEnd = dateStr(start), dateStr(end)
			out = append(out, x)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out) > in.Limit {
			last := out[in.Limit-1]
			w, _ := reviewcalc.ParseDate(last.WeekStart)
			if next, err = httpx.EncodeCursor(historyCursor{W: w, ID: last.ID}); err != nil {
				return err
			}
			out = out[:in.Limit]
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return out, next, nil
}

// GetRecord returns one of the caller's finished reviews with the week in
// numbers for that week (404 for anyone else's).
func (s *Service) GetRecord(ctx context.Context, id uuid.UUID) (*WeeklyReviewRecord, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *WeeklyReviewRecord
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPrefs(ctx, tx, uid)
		if err != nil {
			return err
		}
		if out, err = loadRecord(ctx, tx, uid, id, p); err != nil {
			return err
		}
		start, _ := reviewcalc.ParseDate(out.Week.Start)
		wd, _ := parseWeekday(out.Week.WeekStartsOn)
		w := Week{Start: start, End: start.AddDate(0, 0, reviewcalc.WeekDays-1), Today: reviewcalc.LocalDate(s.now(), p.loc), Timezone: out.Week.Timezone,
			WeekStart: wd}
		n, err := s.numbers(ctx, tx, uid, w)
		if err != nil {
			return err
		}
		out.Numbers = &n
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// UpdateNote changes a finished review's private note (optimistic
// version); nothing else about a finished review ever changes.
func (s *Service) UpdateNote(ctx context.Context, id uuid.UUID, in WeeklyReviewNoteInput) (*WeeklyReviewRecord, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	note, err := cleanNote("body.note", in.Note)
	if err != nil {
		return nil, err
	}
	var out *WeeklyReviewRecord
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var version int32
		err := tx.QueryRow(ctx, `select version from weekly_reviews where id = $1 and user_id = $2 for update`, id, uid).Scan(&version)
		if database.IsNoRows(err) {
			return apperr.NotFound("weekly_review")
		}
		if err != nil {
			return err
		}
		if version != in.Version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `update weekly_reviews set note = $2, note_updated_at = now(), version = version + 1 where id = $1`, id, note); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, auditEntityReview, &id, "note_updated", map[string]any{"has_note": note != nil}); err != nil {
			return err
		}
		p, err := loadPrefs(ctx, tx, uid)
		if err != nil {
			return err
		}
		out, err = loadRecord(ctx, tx, uid, id, p)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
