package hisaab

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	calc "montra/backend/internal/domain/hisaabcalc"
	moneyfmt "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// HisaabEntry is one money entry.
type HisaabEntry struct {
	ID               uuid.UUID      `json:"id"`
	Kind             string         `json:"kind" enum:"advance,bonus,deduction,payment"`
	Month            string         `json:"month" doc:"YYYY-MM the entry counts for"`
	OnDate           string         `json:"on_date"`
	Amount           apitypes.Money `json:"amount"`
	AdvanceRecovered apitypes.Money `json:"advance_recovered" doc:"Payments: the part of an advance adjusted against the month"`
	Note             *string        `json:"note,omitempty"`
	TransactionID    *uuid.UUID     `json:"transaction_id,omitempty" doc:"The linked transaction (yours), if any"`
	CreatedAt        time.Time      `json:"created_at"`
}

// HisaabExpenseInput records the payment or advance as a new expense now.
type HisaabExpenseInput struct {
	AccountID   uuid.UUID  `json:"account_id" doc:"One of your accounts in the item's currency that is not closed"`
	CategoryID  *uuid.UUID `json:"category_id,omitempty"`
	Description string     `json:"description,omitempty" maxLength:"200" doc:"Default: \"Salary: <label>\", \"Advance: <label>\" or the label"`
}

// HisaabEntryInput adds a money entry (idempotent).
type HisaabEntryInput struct {
	Kind             string              `json:"kind" enum:"advance,bonus,deduction,payment"`
	Month            string              `json:"month,omitempty" doc:"YYYY-MM the entry counts for (default: the month of on_date; an advance always counts in its own month)"`
	OnDate           string              `json:"on_date,omitempty" doc:"YYYY-MM-DD, not in the future (default today, or the linked transaction's date)"`
	Amount           string              `json:"amount,omitempty" doc:"Required unless a transaction is linked (then it is the transaction's amount) or a payment only recovers an advance"`
	AdvanceRecovered string              `json:"advance_recovered,omitempty" doc:"Payments: the part of the outstanding advance to adjust against the month (422 advance_exceeds_outstanding beyond it)"`
	Note             *string             `json:"note,omitempty" maxLength:"200"`
	TransactionID    *uuid.UUID          `json:"transaction_id,omitempty" doc:"Advances and payments: your posted expense in the item's currency that pays no other entry"`
	Expense          *HisaabExpenseInput `json:"expense,omitempty" doc:"Advances and payments: record the expense now and link it"`
}

// HisaabEntryPath binds {id} and {entry_id}.
type HisaabEntryPath struct {
	ID      uuid.UUID `path:"id"`
	EntryID uuid.UUID `path:"entry_id"`
}

// HisaabEntriesInput pages through an item's money entries.
type HisaabEntriesInput struct {
	ID     uuid.UUID `path:"id"`
	Kind   string    `query:"kind" enum:"advance,bonus,deduction,payment," doc:"Only this kind"`
	Cursor string    `query:"cursor" maxLength:"512" doc:"meta.next_cursor of the previous page"`
	Limit  int       `query:"limit" minimum:"1" maximum:"100" default:"50"`
}

// HisaabCandidatesInput asks which transactions could be a payment or an
// advance.
type HisaabCandidatesInput struct {
	ID     uuid.UUID `path:"id"`
	On     string    `query:"on" doc:"YYYY-MM-DD (default today): transactions within 15 days of it"`
	Amount string    `query:"amount" doc:"Exact amounts first"`
}

// HisaabCandidate is a transaction that could be linked.
type HisaabCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	LocalDate     string         `json:"local_date"`
	Amount        apitypes.Money `json:"amount"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	AccountName   string         `json:"account_name"`
	ExactAmount   bool           `json:"exact_amount"`
}

const candidateWindowDays = 15

var entryKinds = []string{"advance", "bonus", "deduction", "payment"}

const entryCols = `id, kind, month, on_date, amount_minor, advance_recovered_minor, note, transaction_id, created_at`

func scanEntry(r pgx.Row, cur string) (HisaabEntry, error) {
	var e HisaabEntry
	var month, on time.Time
	var amt, rec int64
	if err := r.Scan(&e.ID, &e.Kind, &month, &on, &amt, &rec, &e.Note, &e.TransactionID, &e.CreatedAt); err != nil {
		return e, err
	}
	e.Month, e.OnDate, e.Amount, e.AdvanceRecovered = calc.FormatMonth(month), dateStr(on), money(amt, cur), money(rec, cur)
	return e, nil
}

func listEntries(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *row, suffix string, args ...any) ([]HisaabEntry, error) {
	rows, err := tx.Query(ctx, `select `+entryCols+` from hisaab_entries where user_id = $1 and item_id = $2 `+suffix,
		append([]any{uid, x.ID}, args...)...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (HisaabEntry, error) { return scanEntry(r, x.Currency) })
	if list == nil {
		list = []HisaabEntry{}
	}
	return list, err
}

func errTxMismatch(reason string) error {
	return apperr.Rule("transaction_mismatch", "This transaction cannot be linked (it must be your posted expense in the item's currency).",
		map[string]string{"reason": reason, "field": "body.transaction_id"})
}

func errAlreadyLinked() error {
	return apperr.ConflictCode("transaction_already_linked", "This transaction is already linked to another entry.", nil)
}

type linkedTx struct {
	ID     uuid.UUID
	Amount int64
	Date   time.Time
}

// checkTx validates a transaction for linking: the caller's own posted
// expense in the item's currency that no other entry links.
func checkTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, cur string) (*linkedTx, error) {
	out := &linkedTx{ID: id}
	var tcur, dir, status, typ string
	var deleted bool
	err := tx.QueryRow(ctx, `select amount_minor, currency, direction, status, type, deleted_at is not null, local_date from transactions
		where id = $1 and user_id = $2`, id, uid).Scan(&out.Amount, &tcur, &dir, &status, &typ, &deleted, &out.Date)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
	}
	if err != nil {
		return nil, err
	}
	switch {
	case deleted || status != "posted":
		return nil, errTxMismatch("status")
	case tcur != cur:
		return nil, errTxMismatch("currency")
	case typ != "expense" || dir != "outflow":
		return nil, errTxMismatch("direction")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from hisaab_entries where transaction_id = $1)`, id).Scan(&taken); err != nil {
		return nil, err
	}
	if taken {
		return nil, errAlreadyLinked()
	}
	return out, nil
}

// AddEntry adds an advance, bonus, deduction or payment (idempotent).
func (s *Service) AddEntry(ctx context.Context, key string, id uuid.UUID, in HisaabEntryInput) (*HisaabEntry, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	if !oneOf(entryKinds, in.Kind) {
		return nil, false, apperr.FieldError("body.kind", "Choose advance, bonus, deduction or payment.")
	}
	moves := in.Kind == "advance" || in.Kind == "payment"
	if !moves && (in.TransactionID != nil || in.Expense != nil) {
		return nil, false, apperr.FieldError("body.transaction_id", "Only a payment or an advance can be linked to a transaction.")
	}
	if in.TransactionID != nil && in.Expense != nil {
		return nil, false, apperr.FieldError("body.transaction_id", "Link a transaction or record the expense, not both.")
	}
	if in.Kind != "payment" && in.AdvanceRecovered != "" {
		return nil, false, apperr.FieldError("body.advance_recovered", "Only a payment recovers an advance.")
	}
	note, err := optText("body.note", in.Note, 200)
	if err != nil {
		return nil, false, err
	}
	var desc *string
	if in.Expense != nil {
		if desc, err = cleanText("body.expense.description", in.Expense.Description, 200); err != nil {
			return nil, false, err
		}
	}
	var out HisaabEntry
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "hisaab.entry.add", struct {
			ID uuid.UUID
			In HisaabEntryInput
		}{id, in}, func() (HisaabEntry, error) {
			// Locking the item serializes entries, so the advance check holds.
			x, err := load(ctx, tx, uid, id, true)
			if err != nil {
				return HisaabEntry{}, err
			}
			if x.ArchivedAt != nil {
				return HisaabEntry{}, errArchived()
			}
			today, err := s.userToday(ctx, tx, uid)
			if err != nil {
				return HisaabEntry{}, err
			}
			var link *linkedTx
			if in.TransactionID != nil {
				if link, err = checkTx(ctx, tx, uid, *in.TransactionID, x.Currency); err != nil {
					return HisaabEntry{}, err
				}
			}
			on := today
			if in.OnDate != "" {
				if on, err = parseDate("body.on_date", in.OnDate); err != nil {
					return HisaabEntry{}, err
				}
			} else if link != nil {
				on = link.Date
			}
			if on.After(today) {
				return HisaabEntry{}, apperr.FieldError("body.on_date", "The date cannot be in the future.")
			}
			month := calc.MonthStart(on)
			if in.Month != "" && in.Kind != "advance" {
				if month, err = calc.ParseMonth(in.Month); err != nil {
					return HisaabEntry{}, apperr.FieldError("body.month", "Use YYYY-MM.")
				}
			}
			if err := checkMonth("body.month", month, x.Start, today); err != nil {
				return HisaabEntry{}, err
			}
			var amt, rec int64
			if in.Amount != "" {
				if amt, err = amount("body.amount", in.Amount, x.Currency); err != nil {
					return HisaabEntry{}, err
				}
			}
			if link != nil {
				if in.Amount != "" && amt != link.Amount {
					return HisaabEntry{}, errTxMismatch("amount")
				}
				amt = link.Amount
			}
			if in.AdvanceRecovered != "" {
				if rec, err = amount("body.advance_recovered", in.AdvanceRecovered, x.Currency); err != nil {
					return HisaabEntry{}, err
				}
				outstanding, err := loadOutstanding(ctx, tx, uid, []uuid.UUID{id})
				if err != nil {
					return HisaabEntry{}, err
				}
				if rec > outstanding[id] {
					return HisaabEntry{}, apperr.Rule("advance_exceeds_outstanding", "This is more than the advance still to recover.",
						map[string]string{"outstanding": moneyfmt.Format(outstanding[id], x.Currency), "field": "body.advance_recovered"})
				}
			}
			if amt == 0 && rec == 0 {
				return HisaabEntry{}, apperr.FieldError("body.amount", "Enter the amount.")
			}
			if in.Expense != nil {
				if amt == 0 {
					return HisaabEntry{}, apperr.FieldError("body.amount", "Enter the amount to record.")
				}
				if link, err = s.recordExpense(ctx, tx, uid, &x, in, on, amt, desc); err != nil {
					return HisaabEntry{}, err
				}
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from hisaab_entries where item_id = $1 and user_id = $2`, id, uid).Scan(&n); err != nil {
				return HisaabEntry{}, err
			}
			if n >= maxEntries {
				return HisaabEntry{}, limitReached("hisaab_entries", maxEntries, "An item can keep up to 5000 money entries.")
			}
			var txID *uuid.UUID
			if link != nil {
				txID = &link.ID
			}
			e, err := scanEntry(tx.QueryRow(ctx, `insert into hisaab_entries (item_id, user_id, kind, month, on_date, amount_minor,
				advance_recovered_minor, note, transaction_id) values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning `+entryCols,
				id, uid, in.Kind, month, on, amt, rec, note, txID), x.Currency)
			if database.IsUniqueViolation(err, "hisaab_entries_transaction_key") {
				return HisaabEntry{}, errAlreadyLinked()
			}
			if err != nil {
				return HisaabEntry{}, err
			}
			return e, record(ctx, tx, uid, "hisaab_entry", e.ID, "created", map[string]any{"item_id": id, "kind": in.Kind,
				"month": e.Month, "linked": txID != nil})
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// recordExpense creates the expense for a payment or an advance.
func (s *Service) recordExpense(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *row, in HisaabEntryInput, on time.Time, amt int64,
	desc *string) (*linkedTx, error) {
	if s.Finance == nil {
		return nil, apperr.Rule("expense_unavailable", "Recording the expense is not available right now.", nil)
	}
	var acur, status string
	err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, in.Expense.AccountID, uid).
		Scan(&acur, &status)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.expense.account_id", "Choose one of your accounts.")
	}
	if err != nil {
		return nil, err
	}
	if status == "closed" || acur != x.Currency {
		return nil, apperr.Rule("account_not_eligible", "Choose an account in the item's currency that is not closed.",
			map[string]string{"account_currency": acur})
	}
	text := x.Label
	switch {
	case desc != nil:
		text = *desc
	case in.Kind == "advance":
		text = "Advance: " + x.Label
	case x.Kind == calc.KindHelper:
		text = "Salary: " + x.Label
	}
	txID, err := s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: "expense", AccountID: in.Expense.AccountID,
		Amount: moneyfmt.Format(amt, x.Currency), LocalDate: dateStr(on), CategoryID: in.Expense.CategoryID, Description: text}, "manual", nil)
	if err != nil {
		return nil, err
	}
	return &linkedTx{ID: txID, Amount: amt, Date: on}, nil
}

// DeleteEntry removes a money entry. An advance that payments already
// recovered stays until those payments go. A linked transaction is not
// touched.
func (s *Service) DeleteEntry(ctx context.Context, p HisaabEntryPath) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, p.ID, true)
		if err != nil {
			return err
		}
		if x.ArchivedAt != nil {
			return errArchived()
		}
		var kind string
		var amt int64
		err = tx.QueryRow(ctx, `select kind, amount_minor from hisaab_entries where id = $1 and item_id = $2 and user_id = $3`,
			p.EntryID, p.ID, uid).Scan(&kind, &amt)
		if database.IsNoRows(err) {
			return apperr.NotFound("entry")
		}
		if err != nil {
			return err
		}
		if kind == "advance" {
			outstanding, err := loadOutstanding(ctx, tx, uid, []uuid.UUID{p.ID})
			if err != nil {
				return err
			}
			if outstanding[p.ID]-amt < 0 {
				return apperr.Rule("advance_in_use", "Payments already recovered this advance. Remove those payments first.", nil)
			}
		}
		if _, err := tx.Exec(ctx, `delete from hisaab_entries where id = $1 and user_id = $2`, p.EntryID, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, "hisaab_entry", p.EntryID, "deleted", map[string]any{"item_id": p.ID, "kind": kind})
	})
	return database.MapError(err)
}

type entriesCursor struct {
	D  time.Time `json:"d"`
	ID uuid.UUID `json:"i"`
}

// Entries lists an item's money entries, newest first.
func (s *Service) Entries(ctx context.Context, in HisaabEntriesInput) ([]HisaabEntry, string, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, "", err
	}
	if in.Limit <= 0 || in.Limit > 100 {
		in.Limit = 50
	}
	var cur entriesCursor
	if err := httpx.DecodeCursor(in.Cursor, &cur); err != nil {
		return nil, "", err
	}
	var after *time.Time
	if in.Cursor != "" {
		after = &cur.D
	}
	var kind *string
	if in.Kind != "" {
		kind = &in.Kind
	}
	var out []HisaabEntry
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, in.ID, false)
		if err != nil {
			return err
		}
		out, err = listEntries(ctx, tx, uid, &x, `and ($3::text is null or kind = $3) and ($4::date is null or (on_date, id) < ($4::date, $5))
			order by on_date desc, id desc limit $6`, kind, after, cur.ID, in.Limit+1)
		if err != nil {
			return err
		}
		if len(out) > in.Limit {
			last := out[in.Limit-1]
			d, _ := parseDate("cursor", last.OnDate)
			if next, err = httpx.EncodeCursor(entriesCursor{D: d, ID: last.ID}); err != nil {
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

// Candidates lists the caller's posted expenses in the item's currency
// within 15 days of a date that no entry links yet: exact amounts first,
// then the closest dates (at most 20).
func (s *Service) Candidates(ctx context.Context, in HisaabCandidatesInput) ([]HisaabCandidate, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []HisaabCandidate{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, in.ID, false)
		if err != nil {
			return err
		}
		on, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		if in.On != "" {
			if on, err = parseDate("query.on", in.On); err != nil {
				return err
			}
		}
		var want int64 = -1
		if in.Amount != "" {
			if want, err = amount("query.amount", in.Amount, x.Currency); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `select t.id, t.local_date, t.amount_minor, t.description, m.name, a.name
			from transactions t join financial_accounts a on a.id = t.account_id left join merchants m on m.id = t.merchant_id
			where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.type = 'expense' and t.direction = 'outflow'
			and t.currency = $2 and t.local_date between $3::date - $5::int and $3::date + $5::int
			and not exists (select 1 from hisaab_entries e where e.transaction_id = t.id)
			order by (t.amount_minor = $4) desc, abs(t.local_date - $3::date), t.local_date desc, t.id limit 20`,
			uid, x.Currency, on, want, candidateWindowDays)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c HisaabCandidate
			var d time.Time
			var amt int64
			if err := rows.Scan(&c.TransactionID, &d, &amt, &c.Description, &c.MerchantName, &c.AccountName); err != nil {
				return err
			}
			c.LocalDate, c.Amount, c.ExactAmount = dateStr(d), money(amt, x.Currency), amt == want
			out = append(out, c)
		}
		return rows.Err()
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].ExactAmount && !out[j].ExactAmount })
	return out, database.MapError(err)
}
