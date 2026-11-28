package moneymap

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// mapRow is the stored map (owner side).
type mapRow struct {
	UserID           uuid.UUID
	NotRelevant      []string
	LetterCT         []byte
	LetterKey        *string
	RulesEnabled     bool
	InactivityDays   int16
	WaitingDays      int16
	RequestMode      string
	NotifyContacts   bool
	RulesSavedAt     *time.Time
	RulesUpdatedAt   *time.Time
	State            string
	StateChangedAt   time.Time
	Cycle            int32
	CheckInStartedAt *time.Time
	CheckInsSent     int16
	LastCheckInAt    *time.Time
	WaitingStartedAt *time.Time
	WaitingEndsAt    *time.Time
	ReleasedAt       *time.Time
	LastReviewedAt   time.Time
	ReviewRemindedAt *time.Time
	Version          int32
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

const mapCols = `user_id, not_relevant, letter_ciphertext, letter_key_id, rules_enabled, inactivity_days, waiting_days, request_mode,
	notify_contacts, rules_saved_at, rules_updated_at, state, state_changed_at, cycle, check_in_started_at, check_ins_sent, last_check_in_at,
	waiting_started_at, waiting_ends_at, released_at, last_reviewed_at, review_reminded_at, version, created_at, updated_at`

func scanMap(r pgx.Row) (*mapRow, error) {
	var m mapRow
	err := r.Scan(&m.UserID, &m.NotRelevant, &m.LetterCT, &m.LetterKey, &m.RulesEnabled, &m.InactivityDays, &m.WaitingDays, &m.RequestMode,
		&m.NotifyContacts, &m.RulesSavedAt, &m.RulesUpdatedAt, &m.State, &m.StateChangedAt, &m.Cycle, &m.CheckInStartedAt, &m.CheckInsSent,
		&m.LastCheckInAt, &m.WaitingStartedAt, &m.WaitingEndsAt, &m.ReleasedAt, &m.LastReviewedAt, &m.ReviewRemindedAt, &m.Version,
		&m.CreatedAt, &m.UpdatedAt)
	return &m, err
}

// loadMap reads the caller's map (422 money_map_not_started when there is
// none).
func loadMap(ctx context.Context, tx pgx.Tx, uid uuid.UUID, lock bool) (*mapRow, error) {
	q := `select ` + mapCols + ` from money_maps where user_id = $1`
	if lock {
		q += ` for update`
	}
	m, err := scanMap(tx.QueryRow(ctx, q, uid))
	if database.IsNoRows(err) {
		return nil, errNoMap()
	}
	return m, err
}

func (m *mapRow) relevant(section string) bool {
	for _, s := range m.NotRelevant {
		if s == section {
			return false
		}
	}
	return true
}

func (m *mapRow) rules() mm.Rules {
	return mm.Rules{Enabled: m.RulesEnabled, InactivityDays: int(m.InactivityDays), WaitingDays: int(m.WaitingDays), Mode: m.RequestMode}
}

func (m *mapRow) machine() mm.Machine {
	return mm.Machine{State: m.State, CheckInStartedAt: m.CheckInStartedAt, CheckInsSent: int(m.CheckInsSent), WaitingEndsAt: m.WaitingEndsAt}
}

// ---------------------------------------------------------------- DTOs

// MoneyMapSectionSummary is one section on the home screen.
type MoneyMapSectionSummary struct {
	Key       string `json:"key" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
	Relevant  bool   `json:"relevant" doc:"Marked relevant (counts in completeness)"`
	Filled    bool   `json:"filled" doc:"Holds at least one entry or live record (letter: written)"`
	Entries   int    `json:"entries" doc:"Entries you added or pulled"`
	Automatic int    `json:"automatic" doc:"Live records included automatically (policies, active holdings, open IOUs and loans)"`
}

// MoneyMapCompleteness is sections filled out of sections marked relevant.
type MoneyMapCompleteness struct {
	Filled   int `json:"filled"`
	Relevant int `json:"relevant"`
	Percent  int `json:"percent" doc:"filled * 100 / relevant, rounded down (0 when nothing is relevant)"`
}

// MoneyMapRules are the release rules.
type MoneyMapRules struct {
	Enabled        bool       `json:"enabled" doc:"Automatic release under these rules is on"`
	InactivityDays int        `json:"inactivity_days" enum:"30,60,90,180"`
	WaitingDays    int        `json:"waiting_days" enum:"3,7,14"`
	RequestMode    string     `json:"request_mode" enum:"any_one,two_required"`
	NotifyContacts bool       `json:"notify_contacts" doc:"Tell contacts when they can request access (off by default)"`
	CheckIns       int        `json:"check_ins" doc:"Check-in attempts by email, push and in-app"`
	GraceDays      int        `json:"grace_days" doc:"Over this many days after the inactivity period"`
	SavedAt        *time.Time `json:"saved_at,omitempty" doc:"First saved (when the consent was recorded)"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

// MoneyMapConsent is the money_map_release consent.
type MoneyMapConsent struct {
	Type            string     `json:"type" enum:"money_map_release"`
	Version         string     `json:"version" doc:"Current version: send it as consent_version when saving the release rules"`
	Recorded        bool       `json:"recorded" doc:"Recorded at the current version"`
	RecordedVersion *string    `json:"recorded_version,omitempty"`
	RecordedAt      *time.Time `json:"recorded_at,omitempty"`
}

// MoneyMapRelease is the release state machine as the owner sees it.
type MoneyMapRelease struct {
	State            string     `json:"state" enum:"active_owner,check_in_pending,contact_may_request,waiting_period,released"`
	StateChangedAt   time.Time  `json:"state_changed_at"`
	CheckInStartedAt *time.Time `json:"check_in_started_at,omitempty"`
	CheckInsSent     int        `json:"check_ins_sent"`
	LastCheckInAt    *time.Time `json:"last_check_in_at,omitempty"`
	WaitingEndsAt    *time.Time `json:"waiting_ends_at,omitempty" doc:"Waiting period: deny before this"`
	ReleasedAt       *time.Time `json:"released_at,omitempty" doc:"Your Money Map was released on this date"`
}

// MoneyMapHome is the Money Map home screen.
type MoneyMapHome struct {
	Started         bool                     `json:"started"`
	Sections        []MoneyMapSectionSummary `json:"sections"`
	Completeness    MoneyMapCompleteness     `json:"completeness"`
	LetterWritten   bool                     `json:"letter_written"`
	LastReviewedAt  *time.Time               `json:"last_reviewed_at,omitempty"`
	NextReviewOn    *string                  `json:"next_review_on,omitempty" doc:"Six months after the last review"`
	Rules           MoneyMapRules            `json:"rules"`
	Consent         MoneyMapConsent          `json:"consent"`
	Release         MoneyMapRelease          `json:"release"`
	Contacts        []MoneyMapContact        `json:"contacts"`
	PendingRequests []MoneyMapRequest        `json:"pending_requests"`
	Disclaimer      string                   `json:"disclaimer"`
	Version         int32                    `json:"version" doc:"Send with section, letter, review and rule changes"`
}

func defaultRules() MoneyMapRules {
	return MoneyMapRules{InactivityDays: mm.DefaultInactivityDays, WaitingDays: mm.DefaultWaitingDays, RequestMode: mm.ModeAnyOne,
		CheckIns: mm.CheckInAttempts, GraceDays: mm.GraceDays}
}

// Home returns the caller's Money Map home (started: false before Start).
func (s *Service) Home(ctx context.Context) (*MoneyMapHome, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapHome
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.home(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) home(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*MoneyMapHome, error) {
	out := &MoneyMapHome{Sections: []MoneyMapSectionSummary{}, Contacts: []MoneyMapContact{}, PendingRequests: []MoneyMapRequest{},
		Disclaimer: Disclaimer, Rules: defaultRules(), Consent: MoneyMapConsent{Type: ConsentType, Version: ConsentVersion},
		Release: MoneyMapRelease{State: mm.ActiveOwner}}
	if err := s.consent(ctx, tx, uid, &out.Consent); err != nil {
		return nil, err
	}
	m, err := loadMap(ctx, tx, uid, false)
	if apperr.HasDetail(err, "money_map_not_started") {
		for _, k := range mm.Sections {
			out.Sections = append(out.Sections, MoneyMapSectionSummary{Key: k, Relevant: true})
		}
		_, out.Completeness.Relevant, _ = mm.Completeness(sectionStates(out.Sections))
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Started, out.Version = true, m.Version
	out.LetterWritten = m.LetterCT != nil
	out.LastReviewedAt = &m.LastReviewedAt
	out.NextReviewOn = ptr(dateStr(mm.NextReview(m.LastReviewedAt)))
	out.Rules = MoneyMapRules{Enabled: m.RulesEnabled, InactivityDays: int(m.InactivityDays), WaitingDays: int(m.WaitingDays),
		RequestMode: m.RequestMode, NotifyContacts: m.NotifyContacts, CheckIns: mm.CheckInAttempts, GraceDays: mm.GraceDays,
		SavedAt: m.RulesSavedAt, UpdatedAt: m.RulesUpdatedAt}
	out.Release = MoneyMapRelease{State: m.State, StateChangedAt: m.StateChangedAt, CheckInStartedAt: m.CheckInStartedAt,
		CheckInsSent: int(m.CheckInsSent), LastCheckInAt: m.LastCheckInAt, WaitingEndsAt: m.WaitingEndsAt, ReleasedAt: m.ReleasedAt}
	sums, err := s.sectionSummaries(ctx, tx, uid, m)
	if err != nil {
		return nil, err
	}
	out.Sections = sums
	out.Completeness.Filled, out.Completeness.Relevant, out.Completeness.Percent = mm.Completeness(sectionStates(sums))
	if out.Contacts, err = s.contacts(ctx, tx, uid); err != nil {
		return nil, err
	}
	if out.PendingRequests, err = s.requests(ctx, tx, uid, m.Cycle); err != nil {
		return nil, err
	}
	return out, nil
}

func sectionStates(l []MoneyMapSectionSummary) []mm.SectionState {
	out := make([]mm.SectionState, 0, len(l))
	for _, x := range l {
		out = append(out, mm.SectionState{Key: x.Key, Relevant: x.Relevant, Filled: x.Filled})
	}
	return out
}

// sectionSummaries counts entries (pulled ones only while their record is
// available) and automatic records per section.
func (s *Service) sectionSummaries(ctx context.Context, tx pgx.Tx, uid uuid.UUID, m *mapRow) ([]MoneyMapSectionSummary, error) {
	entries, err := s.loadEntries(ctx, tx, uid, "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, e := range entries {
		if e.Live == nil || e.Live.Available {
			counts[e.Section]++
		}
	}
	auto, err := s.automatic(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]MoneyMapSectionSummary, 0, len(mm.Sections))
	for _, k := range mm.Sections {
		x := MoneyMapSectionSummary{Key: k, Relevant: m.relevant(k), Entries: counts[k], Automatic: len(auto[k])}
		x.Filled = x.Entries+x.Automatic > 0
		if k == mm.SecLetter {
			x.Filled = m.LetterCT != nil
		}
		out = append(out, x)
	}
	return out, nil
}

// consent reads the money_map_release consent.
func (s *Service) consent(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c *MoneyMapConsent) error {
	err := tx.QueryRow(ctx, `select version, granted_at from user_consents where user_id = $1 and consent_type = $2 and revoked_at is null
		order by granted_at desc limit 1`, uid, ConsentType).Scan(&c.RecordedVersion, &c.RecordedAt)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	c.Recorded = c.RecordedVersion != nil && *c.RecordedVersion == ConsentVersion
	return nil
}

// change runs fn on the caller's locked map (checking version when > 0)
// and returns the home screen.
func (s *Service) change(ctx context.Context, version int32, fn func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error) (*MoneyMapHome, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapHome
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, true)
		if err != nil {
			return err
		}
		if version > 0 && version != m.Version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, m); err != nil {
			return err
		}
		out, err = s.home(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

// Start creates the caller's map (a second call changes nothing).
func (s *Service) Start(ctx context.Context) (*MoneyMapHome, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapHome
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		now := s.now()
		tag, err := tx.Exec(ctx, `insert into money_maps (user_id, last_reviewed_at, state_changed_at) values ($1,$2,$2)
			on conflict (user_id) do nothing`, uid, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if err := record(ctx, tx, uid, uid, "money_map", &uid, "started", nil); err != nil {
				return err
			}
		}
		out, err = s.home(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

// MoneyMapSectionUpdate marks a section relevant or not.
type MoneyMapSectionUpdate struct {
	Version  int32 `json:"version" minimum:"1"`
	Relevant bool  `json:"relevant"`
}

// SetRelevant marks a section relevant (counts in completeness) or not.
func (s *Service) SetRelevant(ctx context.Context, section string, in MoneyMapSectionUpdate) (*MoneyMapHome, error) {
	if !mm.ValidSection(section) {
		return nil, notFound()
	}
	return s.change(ctx, in.Version, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		if _, err := tx.Exec(ctx, `update money_maps set not_relevant = case when $2 then array_remove(not_relevant, $3::text)
			else array_append(array_remove(not_relevant, $3::text), $3::text) end, version = version + 1 where user_id = $1`,
			uid, in.Relevant, section); err != nil {
			return err
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "section_relevance_changed", map[string]any{"section": section, "relevant": in.Relevant})
	})
}

// MoneyMapLetterInput writes the letter.
type MoneyMapLetterInput struct {
	Version int32  `json:"version" minimum:"1"`
	Letter  string `json:"letter" maxLength:"8000" doc:"Free text to your trusted contacts (checked for secrets like every field). Empty removes it."`
}

// MoneyMapLetter is the letter (owner only).
type MoneyMapLetter struct {
	Letter  *string `json:"letter,omitempty"`
	Version int32   `json:"version"`
}

// SetLetter writes or removes the letter (encrypted).
func (s *Service) SetLetter(ctx context.Context, in MoneyMapLetterInput) (*MoneyMapHome, error) {
	letter, err := cleanText("body.letter", &in.Letter, 8000)
	if err != nil {
		return nil, err
	}
	return s.change(ctx, in.Version, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		var ct []byte
		var kid *string
		if letter != nil {
			c, k, err := s.seal("letter", uid, *letter)
			if err != nil {
				return err
			}
			ct, kid = c, &k
		}
		if _, err := tx.Exec(ctx, `update money_maps set letter_ciphertext = $2, letter_key_id = $3, version = version + 1 where user_id = $1`,
			uid, ct, kid); err != nil {
			return err
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "letter_changed", map[string]any{"written": letter != nil})
	})
}

// Letter returns the letter to its owner.
func (s *Service) Letter(ctx context.Context) (*MoneyMapLetter, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &MoneyMapLetter{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, false)
		if err != nil {
			return err
		}
		out.Version = m.Version
		out.Letter, err = s.letterText(uid, m)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) letterText(uid uuid.UUID, m *mapRow) (*string, error) {
	if m.LetterCT == nil || m.LetterKey == nil {
		return nil, nil
	}
	var text string
	if err := s.open("letter", uid, m.LetterCT, *m.LetterKey, &text); err != nil {
		return nil, apperr.Internal(err)
	}
	return &text, nil
}

// MoneyMapVersionInput carries the map version.
type MoneyMapVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// Review records that the owner reviewed the map (the next reminder is six
// months later).
func (s *Service) Review(ctx context.Context, in MoneyMapVersionInput) (*MoneyMapHome, error) {
	return s.change(ctx, in.Version, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		if _, err := tx.Exec(ctx, `update money_maps set last_reviewed_at = $2, version = version + 1 where user_id = $1`, uid, s.now()); err != nil {
			return err
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "reviewed", nil)
	})
}

// CheckIn is the owner's "I'm here": it answers a check-in and cancels a
// pending release (contacts who asked are told access was not released).
func (s *Service) CheckIn(ctx context.Context) (*MoneyMapHome, error) {
	return s.change(ctx, 0, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `update money_maps set last_check_in_at = $2 where user_id = $1`, uid, now); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, nil, nil, "checked_in", nil, now); err != nil {
			return err
		}
		return s.backToOwner(ctx, tx, uid, m, now, "checked_in")
	})
}

// backToOwner cancels a pending release cycle: the map returns to
// active_owner, pending requests are cancelled and the contacts who asked
// are told access was not released. A released map is left alone.
func (s *Service) backToOwner(ctx context.Context, tx pgx.Tx, uid uuid.UUID, m *mapRow, now time.Time, reason string) error {
	next, cancelled := mm.OnOwnerActive(m.State)
	if !cancelled {
		return nil
	}
	if _, err := tx.Exec(ctx, `update money_maps set state = $2, state_changed_at = $3, check_in_started_at = null, check_ins_sent = 0,
		waiting_started_at = null, waiting_ends_at = null, version = version + 1 where user_id = $1`, uid, next, now); err != nil {
		return err
	}
	if err := s.cancelRequests(ctx, tx, uid, m.Cycle, now, "cancelled"); err != nil {
		return err
	}
	return record(ctx, tx, uid, uid, "money_map", &uid, "release_cancelled", map[string]any{"from": m.State, "reason": reason})
}

// cancelRequests closes this cycle's pending requests (cancelled or
// denied) and tells each contact access was not released.
func (s *Service) cancelRequests(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cycle int32, now time.Time, status string) error {
	rows, err := tx.Query(ctx, `update money_map_requests r set status = $3, decided_at = $4 from money_map_contacts c
		where r.owner_user_id = $1 and r.cycle = $2 and r.status = 'pending' and c.id = r.contact_id returning r.contact_id, c.contact_user_id`,
		uid, cycle, status, now)
	if err != nil {
		return err
	}
	type who struct{ contact, user uuid.UUID }
	var list []who
	for rows.Next() {
		var w who
		if err := rows.Scan(&w.contact, &w.user); err != nil {
			rows.Close()
			return err
		}
		list = append(list, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, w := range list {
		c := w.contact
		if err := logAccess(ctx, tx, uid, &uid, &c, nil, "request_cancelled", nil, now); err != nil {
			return err
		}
		if err := emit(ctx, tx, uid, w.user, NoticeNotReleased, c); err != nil {
			return err
		}
	}
	return nil
}

// OwnerActiveInTx runs on every sign-in of the owner (auth sign-in hook):
// a pending release is cancelled at once.
func (s *Service) OwnerActiveInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	m, err := loadMap(ctx, tx, uid, true)
	if apperr.HasDetail(err, "money_map_not_started") {
		return nil
	}
	if err != nil {
		return err
	}
	return s.backToOwner(ctx, tx, uid, m, s.now(), "signed_in")
}

// CalendarEntry is the map's next review date for the planning calendar.
type CalendarEntry struct {
	Date time.Time
}

// CalendarInTx returns the next review date of the caller's map when it
// falls between from and to (inclusive): the calendar item kind
// money_map_review. Nothing before the map is started.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	var last time.Time
	err := tx.QueryRow(ctx, `select last_reviewed_at from money_maps where user_id = $1`, uid).Scan(&last)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	due := mm.NextReview(last).In(u.Loc)
	day := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	if day.Before(f) || day.After(t) {
		return nil, nil
	}
	return []CalendarEntry{{Date: day}}, nil
}
