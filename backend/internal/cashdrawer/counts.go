package cashdrawer

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// CashCountLineInput is one denomination of a count.
type CashCountLineInput struct {
	Kind     string `json:"kind" enum:"note,coin"`
	Value    string `json:"value" doc:"Denomination as a decimal in the account currency, e.g. 500 or 0.50"`
	Quantity int64  `json:"quantity" minimum:"0" maximum:"1000000" doc:"Pieces counted; lines with 0 are not stored"`
}

// CashCountInput records a count of a cash account, or of one of its
// envelopes.
type CashCountInput struct {
	EnvelopeID *uuid.UUID           `json:"envelope_id,omitempty" doc:"Count one envelope instead of the whole drawer"`
	Lines      []CashCountLineInput `json:"lines" maxItems:"60"`
	Note       string               `json:"note,omitempty" maxLength:"500"`
}

// CashCountLineDTO is one counted denomination.
type CashCountLineDTO struct {
	Kind     string         `json:"kind" enum:"note,coin"`
	Value    apitypes.Money `json:"value"`
	Quantity int64          `json:"quantity"`
	Subtotal apitypes.Money `json:"subtotal" doc:"value × quantity, exactly"`
}

// CashCountTransactionDTO is a transaction recorded while resolving a count.
type CashCountTransactionDTO struct {
	TransactionID   uuid.UUID      `json:"transaction_id"`
	Role            string         `json:"role" enum:"forgotten,unexplained" doc:"unexplained: the balance adjustment with reason cash_count_unexplained"`
	Type            string         `json:"type" enum:"expense,income,adjustment,transfer" doc:"transfer: a forgotten ATM withdrawal (the cash side of the transfer from the bank account)"`
	Amount          apitypes.Money `json:"amount" doc:"Positive; type says the direction (an unexplained adjustment: direction)"`
	Direction       string         `json:"direction" enum:"inflow,outflow"`
	LocalDate       string         `json:"local_date"`
	Status          string         `json:"status" enum:"draft,pending,posted,voided,reversed"`
	CategoryID      *uuid.UUID     `json:"category_id,omitempty"`
	Description     *string        `json:"description,omitempty" doc:"Only text you typed"`
	DescriptionCode *string        `json:"description_code,omitempty" enum:"atm_withdrawal,cash_deposit,atm_fee,cash_count_unexplained" doc:"As on a transaction: show its label in your language when there is no description"`
	TransferID      *uuid.UUID     `json:"transfer_id,omitempty" doc:"type transfer: the ATM withdrawal's transfer"`
}

// CashCountDTO is a cash count with its result and resolution.
type CashCountDTO struct {
	ID             uuid.UUID                 `json:"id"`
	AccountID      uuid.UUID                 `json:"account_id"`
	EnvelopeID     *uuid.UUID                `json:"envelope_id,omitempty"`
	EnvelopeName   *string                   `json:"envelope_name,omitempty"`
	CountedAt      time.Time                 `json:"counted_at"`
	LocalDate      string                    `json:"local_date" doc:"The day of the count in your time zone"`
	Lines          []CashCountLineDTO        `json:"lines" doc:"Denominations with pieces, notes first, largest first"`
	Total          apitypes.Money            `json:"total" doc:"Sum of value × quantity of the lines"`
	Expected       apitypes.Money            `json:"expected" doc:"The tracked balance (or the envelope's balance) when you counted"`
	Difference     apitypes.Money            `json:"difference" doc:"total − expected: negative when there is less cash than Montra expects"`
	Status         string                    `json:"status" enum:"matched,open,resolved,left"`
	Resolution     *string                   `json:"resolution,omitempty" enum:"forgotten_items,unexplained,forgotten_items_and_unexplained,left"`
	OpenDifference *apitypes.Money           `json:"open_difference,omitempty" doc:"For status left: the difference you left open"`
	ResolvedAt     *time.Time                `json:"resolved_at,omitempty"`
	Note           *string                   `json:"note,omitempty"`
	Transactions   []CashCountTransactionDTO `json:"transactions" doc:"Forgotten expenses and incomes, and the unexplained adjustment"`
	// BalanceChanged is set when transactions dated before the count were
	// added, edited or deleted after it (back-dated entries).
	BalanceChanged bool            `json:"balance_changed_since" doc:"Back-dated transactions entered after this count changed the balance it was compared with"`
	ChangedBy      *apitypes.Money `json:"changed_by,omitempty" doc:"How much those back-dated changes moved the balance"`
	Version        int32           `json:"version"`
	CreatedAt      time.Time       `json:"created_at"`
}

// countRow is a stored count.
type countRow struct {
	CashCountDTO
	currency                    string
	total, expected, difference int64
	open                        *int64
	localDate                   time.Time
}

const countSelect = `select c.id, c.account_id, c.envelope_id, e.name, c.counted_at, c.local_date, c.currency, c.total_minor, c.expected_minor,
	c.difference_minor, c.status, c.resolution, c.open_difference_minor, c.resolved_at, c.note, c.version, c.created_at
	from cash_counts c left join cash_envelopes e on e.id = c.envelope_id`

func scanCount(r pgx.Row) (*countRow, error) {
	var c countRow
	if err := r.Scan(&c.ID, &c.AccountID, &c.EnvelopeID, &c.EnvelopeName, &c.CountedAt, &c.localDate, &c.currency, &c.total, &c.expected,
		&c.difference, &c.Status, &c.Resolution, &c.open, &c.ResolvedAt, &c.Note, &c.Version, &c.CreatedAt); err != nil {
		return nil, err
	}
	c.LocalDate = c.localDate.Format("2006-01-02")
	c.Total, c.Expected, c.Difference = m(c.total, c.currency), m(c.expected, c.currency), m(c.difference, c.currency)
	c.OpenDifference = apitypes.MP(c.open, c.currency)
	return &c, nil
}

// fillCount loads a count's lines, transactions and back-dated changes.
func fillCount(ctx context.Context, tx pgx.Tx, c *countRow) (CashCountDTO, error) {
	out := c.CashCountDTO
	rows, err := tx.Query(ctx, `select kind, value_minor, quantity, subtotal_minor from cash_count_lines where count_id = $1
		order by kind = 'coin', value_minor desc`, c.ID)
	if err != nil {
		return out, err
	}
	out.Lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CashCountLineDTO, error) {
		var l CashCountLineDTO
		var v, sub int64
		err := r.Scan(&l.Kind, &v, &l.Quantity, &sub)
		l.Value, l.Subtotal = m(v, c.currency), m(sub, c.currency)
		return l, err
	})
	if err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, `select x.transaction_id, x.role, t.type, t.amount_minor, t.direction, t.local_date, t.status, t.category_id, t.description,
		t.transfer_id, t.description_code
		from cash_count_transactions x join transactions t on t.id = x.transaction_id where x.count_id = $1 order by x.created_at, t.created_at, t.id`, c.ID)
	if err != nil {
		return out, err
	}
	out.Transactions, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CashCountTransactionDTO, error) {
		var x CashCountTransactionDTO
		var amt int64
		var d time.Time
		err := r.Scan(&x.TransactionID, &x.Role, &x.Type, &amt, &x.Direction, &d, &x.Status, &x.CategoryID, &x.Description, &x.TransferID, &x.DescriptionCode)
		x.Amount, x.LocalDate = m(amt, c.currency), d.Format("2006-01-02")
		return x, err
	})
	if err != nil {
		return out, err
	}
	if c.EnvelopeID == nil {
		settled := c.CountedAt
		if c.ResolvedAt != nil {
			settled = *c.ResolvedAt
		}
		var changed int64
		var n int
		if err := tx.QueryRow(ctx, `select coalesce(sum(l.amount_minor), 0)::bigint, count(*) from account_ledger_entries l
			where l.account_id = $1 and l.created_at > $2 and l.effective_date < $3
			  and not exists (select 1 from cash_count_transactions x where x.transaction_id = l.transaction_id and x.count_id = $4)`,
			c.AccountID, settled, c.localDate, c.ID).Scan(&changed, &n); err != nil {
			return out, err
		}
		if n > 0 {
			out.BalanceChanged = true
			out.ChangedBy = apitypes.MP(&changed, c.currency)
		}
	}
	return out, nil
}

func getCount(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*countRow, error) {
	q := countSelect + ` where c.id = $1 and c.user_id = $2`
	if lock {
		q += ` for update of c`
	}
	c, err := scanCount(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("count")
	}
	return c, err
}

// CreateCount records a count: the total is the exact sum of the lines,
// compared with the tracked balance as of today (or the envelope's
// balance). A difference stays open until it is resolved.
func (s *Service) CreateCount(ctx context.Context, accountID uuid.UUID, key string, in CashCountInput) (*CashCountDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CashCountDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_count.create:"+accountID.String(), in, func() (CashCountDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return CashCountDTO{}, err
			}
			lines := make([]cashcount.Line, 0, len(in.Lines))
			for i, l := range in.Lines {
				d, err := parseDenomination("body.lines["+strconv.Itoa(i)+"]", l.Value, l.Kind, a.Currency)
				if err != nil {
					return CashCountDTO{}, err
				}
				lines = append(lines, cashcount.Line{Denomination: d, Quantity: l.Quantity})
			}
			total, err := cashcount.Total(lines)
			if err != nil {
				return CashCountDTO{}, countErr(err)
			}
			today, _, err := localToday(ctx, tx, uid, s.now())
			if err != nil {
				return CashCountDTO{}, err
			}
			var expected int64
			if in.EnvelopeID != nil {
				envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
				if err != nil {
					return CashCountDTO{}, err
				}
				e := findEnv(envs, *in.EnvelopeID)
				if e == nil {
					return CashCountDTO{}, apperr.FieldError("body.envelope_id", "Choose an envelope of this drawer.")
				}
				if e.Status != "active" {
					return CashCountDTO{}, apperr.Rule("envelope_archived", "This envelope is archived.", nil)
				}
				expected = e.balance
			} else if expected, err = balanceAt(ctx, tx, a.ID, &today); err != nil {
				return CashCountDTO{}, err
			}
			cmp, err := cashcount.Compare(total, expected)
			if err != nil {
				return CashCountDTO{}, apperr.FieldError("body.lines", "The total is too large.")
			}
			var note *string
			if n := strings.TrimSpace(in.Note); n != "" {
				note = &n
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into cash_counts (id, user_id, account_id, envelope_id, currency, counted_at, local_date, total_minor,
				expected_minor, difference_minor, status, note) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
				id, uid, a.ID, in.EnvelopeID, a.Currency, s.now(), today, cmp.Total, cmp.Expected, cmp.Difference, cmp.Status, note); err != nil {
				return CashCountDTO{}, err
			}
			for i, l := range cashcount.NonZero(lines) {
				sub, _ := l.Subtotal()
				if _, err := tx.Exec(ctx, `insert into cash_count_lines (count_id, position, user_id, kind, value_minor, quantity, subtotal_minor)
					values ($1,$2,$3,$4,$5,$6,$7)`, id, i, uid, l.Kind, l.ValueMinor, l.Quantity, sub); err != nil {
					return CashCountDTO{}, err
				}
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_count", EntityID: &id, Action: "created",
				Changes: map[string]any{"account_id": a.ID, "envelope_id": in.EnvelopeID, "total_minor": cmp.Total, "expected_minor": cmp.Expected,
					"difference_minor": cmp.Difference, "status": cmp.Status}}); err != nil {
				return CashCountDTO{}, err
			}
			if err := outbox.Emit(ctx, tx, outbox.Event{Type: EventCounted, AggregateType: "cash_count", AggregateID: id, UserID: &uid,
				Payload: map[string]any{"account_id": a.ID}}); err != nil {
				return CashCountDTO{}, err
			}
			c, err := getCount(ctx, tx, uid, id, false)
			if err != nil {
				return CashCountDTO{}, err
			}
			return fillCount(ctx, tx, c)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// EventCounted is emitted when a count is recorded or resolved.
const EventCounted = "cash_count.changed"

// GetCount returns one of the caller's counts.
func (s *Service) GetCount(ctx context.Context, id uuid.UUID) (*CashCountDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out CashCountDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := getCount(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		out, err = fillCount(ctx, tx, c)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

type countCursor struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

// ListCounts returns a cash account's counts, newest first, a page at a
// time.
func (s *Service) ListCounts(ctx context.Context, accountID uuid.UUID, cursor string, limit int) ([]CashCountDTO, string, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var after *countCursor
	if cursor != "" {
		var c countCursor
		if err := httpx.DecodeCursor(cursor, &c); err != nil {
			return nil, "", err
		}
		after = &c
	}
	out := []CashCountDTO{}
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadCashAccount(ctx, tx, uid, accountID, false); err != nil {
			return err
		}
		var at *time.Time
		var aid *uuid.UUID
		if after != nil {
			at, aid = &after.At, &after.ID
		}
		rows, err := tx.Query(ctx, countSelect+` where c.account_id = $1 and c.user_id = $2
			and ($3::timestamptz is null or (c.counted_at, c.id) < ($3, $4)) order by c.counted_at desc, c.id desc limit $5`,
			accountID, uid, at, aid, limit+1)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*countRow, error) { return scanCount(r) })
		if err != nil {
			return err
		}
		if len(list) > limit {
			list = list[:limit]
			last := list[len(list)-1]
			if next, err = httpx.EncodeCursor(countCursor{At: last.CountedAt, ID: last.ID}); err != nil {
				return err
			}
		}
		for _, c := range list {
			d, err := fillCount(ctx, tx, c)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return nil
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return out, next, nil
}

// CashForgottenItemInput is an expense, income or ATM withdrawal the person
// forgot to record.
type CashForgottenItemInput struct {
	Type          string     `json:"type" enum:"expense,income,atm_withdrawal" doc:"atm_withdrawal: cash taken from a bank account, recorded as a transfer from it into this cash account (never income)"`
	Amount        string     `json:"amount" doc:"Positive decimal in the account currency (atm_withdrawal: the cash received)"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty" doc:"expense and income only"`
	BankAccountID *uuid.UUID `json:"bank_account_id,omitempty" doc:"atm_withdrawal (required): the bank or card account the cash came from, same currency"`
	Fee           string     `json:"fee,omitempty" doc:"atm_withdrawal: optional ATM fee charged to the bank account, the only part that counts as spending"`
	Note          string     `json:"note,omitempty" maxLength:"500" doc:"Saved as the transaction's description"`
	LocalDate     string     `json:"local_date,omitempty" doc:"YYYY-MM-DD; defaults to the count's day and cannot be after it"`
}

// CashResolveInput resolves an open count: record forgotten expenses and
// incomes, then either record what is still unexplained as a balance
// adjustment (reason cash_count_unexplained) or leave it open.
type CashResolveInput struct {
	Version   int32                    `json:"version" minimum:"1"`
	Items     []CashForgottenItemInput `json:"items,omitempty" maxItems:"50"`
	Remainder string                   `json:"remainder" enum:"unexplained,leave" doc:"What to do with any difference the items do not explain"`
}

// remapFields renames body.* field errors of a nested input to
// body.items[i].*.
func remapFields(err error, prefix string) error {
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != apperr.CodeValidation {
		return err
	}
	cp := *e
	cp.Details = make([]apperr.Detail, len(e.Details))
	for i, d := range e.Details {
		if strings.HasPrefix(d.Field, "body.") {
			d.Field = prefix + strings.TrimPrefix(d.Field, "body")
		}
		cp.Details[i] = d
	}
	return &cp
}

// ResolveCount resolves an open count. Afterwards the account balance (or
// the envelope's) equals the counted total, unless the person chose to
// leave the rest open.
func (s *Service) ResolveCount(ctx context.Context, id uuid.UUID, key string, in CashResolveInput) (*CashCountDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CashCountDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_count.resolve:"+id.String(), in, func() (CashCountDTO, error) {
			c, err := getCount(ctx, tx, uid, id, true)
			if err != nil {
				return CashCountDTO{}, err
			}
			if c.Version != in.Version {
				return CashCountDTO{}, apperr.VersionConflict()
			}
			if c.Status != cashcount.StatusOpen {
				return CashCountDTO{}, apperr.Rule("count_not_open", "This count has no open difference to resolve.", map[string]string{"status": c.Status})
			}
			a, err := loadCashAccount(ctx, tx, uid, c.AccountID, true)
			if err != nil {
				return CashCountDTO{}, err
			}
			var envs []envRow
			if c.EnvelopeID != nil {
				if envs, err = loadEnvelopes(ctx, tx, a.ID, a.Currency); err != nil {
					return CashCountDTO{}, err
				}
				if e := findEnv(envs, *c.EnvelopeID); e == nil || e.Status != "active" {
					return CashCountDTO{}, apperr.Rule("envelope_archived", "This envelope is archived.", nil)
				}
			}
			link := func(txID uuid.UUID, role string) error {
				if _, err := tx.Exec(ctx, `insert into cash_count_transactions (transaction_id, count_id, user_id, role) values ($1,$2,$3,$4)`,
					txID, c.ID, uid, role); err != nil {
					return err
				}
				if c.EnvelopeID == nil {
					return nil
				}
				_, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)`,
					txID, uid, a.ID, *c.EnvelopeID)
				return err
			}
			for i, it := range in.Items {
				prefix := "body.items[" + strconv.Itoa(i) + "]"
				date := c.LocalDate
				if it.LocalDate != "" {
					if it.LocalDate > c.LocalDate {
						return CashCountDTO{}, apperr.FieldError(prefix+".local_date", "A forgotten item cannot be dated after the count.")
					}
					date = it.LocalDate
				}
				// Linked (and put in the count's envelope) before Automation
				// Rules run on the new transaction, so they keep its envelope.
				if _, err := s.recordForgotten(ctx, tx, uid, a, it, date, prefix, func(txID uuid.UUID) error {
					return link(txID, "forgotten")
				}); err != nil {
					return CashCountDTO{}, err
				}
			}
			// What is still unexplained, from the records as they are now.
			var now int64
			if c.EnvelopeID != nil {
				if envs, err = loadEnvelopes(ctx, tx, a.ID, a.Currency); err != nil {
					return CashCountDTO{}, err
				}
				now = findEnv(envs, *c.EnvelopeID).balance
			} else if now, err = balanceAt(ctx, tx, a.ID, &c.LocalDate); err != nil {
				return CashCountDTO{}, err
			}
			rest, err := cashcount.Compare(c.total, now)
			if err != nil {
				return CashCountDTO{}, err
			}
			status, resolution := cashcount.StatusResolved, "forgotten_items"
			var open *int64
			switch {
			case rest.Difference == 0:
			case in.Remainder == "unexplained":
				txID, err := s.Finance.AdjustmentInTx(ctx, tx, uid, a.ID, rest.Difference, c.LocalDate, finance.DescCashUnexplained,
					ReasonUnexplained, map[string]any{"cash_count_id": c.ID})
				if err != nil {
					return CashCountDTO{}, err
				}
				if err := link(txID, "unexplained"); err != nil {
					return CashCountDTO{}, err
				}
				resolution = "unexplained"
				if len(in.Items) > 0 {
					resolution = "forgotten_items_and_unexplained"
				}
			default:
				status, resolution = cashcount.StatusLeft, "left"
				d := rest.Difference
				open = &d
			}
			if _, err := tx.Exec(ctx, `update cash_counts set status = $2, resolution = $3, open_difference_minor = $4, resolved_at = $5,
				version = version + 1 where id = $1`, c.ID, status, resolution, open, s.now()); err != nil {
				return CashCountDTO{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_count", EntityID: &c.ID, Action: "resolved",
				Changes: map[string]any{"status": status, "resolution": resolution, "items": len(in.Items), "remaining_minor": rest.Difference}}); err != nil {
				return CashCountDTO{}, err
			}
			if err := outbox.Emit(ctx, tx, outbox.Event{Type: EventCounted, AggregateType: "cash_count", AggregateID: c.ID, UserID: &uid,
				Payload: map[string]any{"account_id": a.ID}}); err != nil {
				return CashCountDTO{}, err
			}
			got, err := getCount(ctx, tx, uid, c.ID, false)
			if err != nil {
				return CashCountDTO{}, err
			}
			return fillCount(ctx, tx, got)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// recordForgotten records one forgotten item dated date and returns the
// transaction on the cash account: an expense or income, or the cash side
// of an ATM withdrawal (a transfer from the bank account through the ATM
// shortcut, with its optional fee on the bank account; never income).
// then runs on the new cash transaction before Automation Rules do.
func (s *Service) recordForgotten(ctx context.Context, tx pgx.Tx, uid uuid.UUID, a *cashAccount, it CashForgottenItemInput, date, prefix string,
	then func(uuid.UUID) error) (uuid.UUID, error) {
	if it.Type != "atm_withdrawal" {
		if it.BankAccountID != nil {
			return uuid.Nil, apperr.FieldError(prefix+".bank_account_id", "Only an ATM withdrawal comes from a bank account.")
		}
		if strings.TrimSpace(it.Fee) != "" {
			return uuid.Nil, apperr.FieldError(prefix+".fee", "Only an ATM withdrawal has a fee.")
		}
		id, err := s.Finance.CreateInTxThen(ctx, tx, uid, finance.TransactionInput{Type: it.Type, AccountID: a.ID, Amount: it.Amount,
			CategoryID: it.CategoryID, Description: strings.TrimSpace(it.Note), LocalDate: date}, "manual", nil, then)
		return id, remapFields(err, prefix)
	}
	if it.BankAccountID == nil {
		return uuid.Nil, apperr.FieldError(prefix+".bank_account_id", "Choose the bank account the cash came from.")
	}
	if it.CategoryID != nil {
		return uuid.Nil, apperr.FieldError(prefix+".category_id", "An ATM withdrawal is a transfer, not spending or income: it has no category.")
	}
	tr, err := s.withdrawInTx(ctx, tx, uid, a, CashWithdrawalInput{BankAccountID: *it.BankAccountID, Amount: it.Amount, Fee: it.Fee,
		LocalDate: date, Note: it.Note})
	if err != nil {
		return uuid.Nil, remapFields(err, prefix)
	}
	return tr.ToTransactionID, then(tr.ToTransactionID)
}

// ReasonUnexplained is the adjustment reason of a count's unexplained
// difference (in the account audit event; the transaction itself carries
// description_code cash_count_unexplained and no English text).
const ReasonUnexplained = "cash_count_unexplained"
