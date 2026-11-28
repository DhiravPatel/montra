package giftregister

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/idempotency"
)

// PhotoPurpose is the upload purpose of gift photos (location metadata
// refused; readable by the owner and the co-editor).
const PhotoPurpose = "gift_photo"

// Gift is a gift given or received.
type Gift struct {
	ID                  uuid.UUID      `json:"id"`
	RegisterID          uuid.UUID      `json:"register_id"`
	Direction           string         `json:"direction" enum:"given,received" doc:"given: you gave; received: they gave you"`
	Kind                string         `json:"kind" enum:"cash,item"`
	Amount              apitypes.Money `json:"amount" doc:"Cash, or an item's estimated value"`
	Estimated           bool           `json:"estimated" doc:"Items: the amount is an estimate (always labelled \"estimated\")"`
	ItemName            *string        `json:"item_name,omitempty"`
	Note                *string        `json:"note,omitempty"`
	PhotoFileID         *uuid.UUID     `json:"photo_file_id,omitempty" doc:"A gift_photo upload"`
	GiftDate            string         `json:"gift_date"`
	EnvelopeNumber      *int32         `json:"envelope_number,omitempty"`
	Source              string         `json:"source" enum:"manual,envelope,mark_given,lend_borrow_forgiveness,things_i_own"`
	Family              GiftFamilyRef  `json:"family"`
	Event               *GiftEventRef  `json:"event,omitempty"`
	LinkedTransactionID *uuid.UUID     `json:"linked_transaction_id,omitempty" doc:"Shown only to the person whose transaction it is"`
	IOUForgivenessID    *uuid.UUID     `json:"iou_forgiveness_id,omitempty" doc:"Lend & Borrow: the forgiven amount this gift records (shown only to the person who added the gift)"`
	OwnedItemID         *uuid.UUID     `json:"owned_item_id,omitempty" doc:"Things I Own: the item given away that this gift records (the item's end-of-life record points back; shown only to the person who added the gift)"`
	AddedBy             GiftAddedBy    `json:"added_by"`
	Voided              bool           `json:"voided" doc:"Entered by mistake: kept in the history but counted nowhere (totals, reciprocity, suggestions, seasons, envelope totals). Restore it to count it again"`
	VoidedAt            *time.Time     `json:"voided_at,omitempty"`
	VoidedBy            *GiftAddedBy   `json:"voided_by,omitempty"`
	VoidReason          *string        `json:"void_reason,omitempty"`
	Version             int32          `json:"version"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

type giftRow struct {
	Gift
	amount  int64
	cur     string
	date    time.Time
	addedBy *uuid.UUID
	evID    *uuid.UUID
	evTitle *string
	evType  *string
	evDate  *time.Time
	evSide  *string
	voidBy  *uuid.UUID
}

const giftCols = `g.id, g.register_id, g.direction, g.kind, g.amount_minor, g.currency, g.item_name, g.note, g.photo_file_id, g.gift_date,
	g.envelope_number, g.source, g.family_id, f.name, f.status, g.event_id, e.title, e.event_type, e.event_date, e.side,
	case when g.linked_transaction_id is not null and exists (select 1 from transactions t where t.id = g.linked_transaction_id)
	     then g.linked_transaction_id end,
	g.iou_forgiveness_id, g.owned_item_id, g.added_by_user_id, g.voided_at, g.voided_by, g.void_reason, g.version, g.created_at, g.updated_at`

const giftFrom = ` from gifts g join gift_families f on f.id = g.family_id left join gift_events e on e.id = g.event_id`

func scanGift(row pgx.Row) (*giftRow, error) {
	var x giftRow
	if err := row.Scan(&x.ID, &x.RegisterID, &x.Direction, &x.Kind, &x.amount, &x.cur, &x.ItemName, &x.Note, &x.PhotoFileID, &x.date,
		&x.EnvelopeNumber, &x.Source, &x.Family.ID, &x.Family.Name, &x.Family.Status, &x.evID, &x.evTitle, &x.evType, &x.evDate, &x.evSide,
		&x.LinkedTransactionID, &x.IOUForgivenessID, &x.OwnedItemID, &x.addedBy, &x.VoidedAt, &x.voidBy, &x.VoidReason, &x.Version, &x.CreatedAt,
		&x.UpdatedAt); err != nil {
		return nil, err
	}
	x.Amount, x.Estimated, x.GiftDate, x.Voided = money(x.amount, x.cur), x.Kind == giftcalc.Item, dateStr(x.date), x.VoidedAt != nil
	if x.evID != nil && x.evTitle != nil && x.evType != nil && x.evDate != nil && x.evSide != nil {
		x.Event = &GiftEventRef{ID: *x.evID, Title: *x.evTitle, EventType: *x.evType, EventDate: dateStr(*x.evDate), Side: *x.evSide}
	}
	return &x, nil
}

func (x *giftRow) dto(p *people) Gift {
	g := x.Gift
	g.AddedBy = p.addedBy(x.addedBy)
	// The Lend & Borrow forgiveness and the Things I Own item behind a gift
	// are the adder's own records: nobody else can open them, so only the
	// adder sees the link.
	if x.addedBy == nil || *x.addedBy != p.me {
		g.IOUForgivenessID, g.OwnedItemID = nil, nil
	}
	if x.VoidedAt != nil {
		by := p.addedBy(x.voidBy)
		g.VoidedBy = &by
	}
	return g
}

// live reports whether the gift counts (it is not voided).
func (x *giftRow) live() bool { return x.VoidedAt == nil }

func (x *giftRow) calc() giftcalc.Gift {
	title := ""
	if x.evTitle != nil {
		title = *x.evTitle
	}
	return giftcalc.Gift{ID: x.ID.String(), Direction: x.Direction, Kind: x.Kind, AmountMinor: x.amount, Currency: x.cur, Date: x.date,
		Seq: x.CreatedAt.UnixMicro(), EventTitle: title}
}

func queryGifts(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]*giftRow, error) {
	rows, err := tx.Query(ctx, `select `+giftCols+giftFrom+` where `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*giftRow
	for rows.Next() {
		x, err := scanGift(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func loadGift(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*giftRow, *register, error) {
	q := `select ` + giftCols + giftFrom + ` where g.id = $1`
	if lock {
		q += ` for update of g`
	}
	x, err := scanGift(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("gift")
	}
	if err != nil {
		return nil, nil, err
	}
	r, err := loadRegister(ctx, tx, x.RegisterID, false)
	return x, r, err
}

func (s *Service) giftDTO(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*Gift, error) {
	x, r, err := loadGift(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	g := x.dto(p)
	return &g, nil
}

// GiftPaymentInput records the payment (a gift given) or the deposit (a
// gift received) as a transaction in one of your own accounts, in the
// category "Gifts given" or "Gifts received".
type GiftPaymentInput struct {
	AccountID uuid.UUID `json:"account_id" doc:"One of your accounts, in the gift's currency"`
	Date      string    `json:"date,omitempty" doc:"YYYY-MM-DD; default: the gift date"`
}

// giftSpec is a gift to write.
type giftSpec struct {
	ID          uuid.UUID
	FamilyID    uuid.UUID
	EventID     *uuid.UUID
	Direction   string
	Kind        string
	Amount      int64
	Currency    string
	ItemName    *string
	Note        *string
	PhotoFileID *uuid.UUID
	Date        time.Time
	Envelope    *int32
	Source      string
	LinkTx      *uuid.UUID
	Payment     *GiftPaymentInput
	Forgiveness *uuid.UUID
	OwnedItem   *uuid.UUID
	field       string // error field prefix ("body.")
}

const giftCountQ = `select count(*) from gifts where register_id = $1`

// checkPhoto requires a ready gift_photo upload of the caller.
func checkPhoto(ctx context.Context, tx pgx.Tx, me uuid.UUID, id *uuid.UUID, field string) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from files where id = $1 and owner_user_id = $2 and purpose = $3 and status = 'ready')`,
		*id, me, PhotoPurpose).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		// A photo already on a gift in this register may be reused (owner or
		// co-editor's upload).
		if err := tx.QueryRow(ctx, `select exists (select 1 from files where id = $1 and purpose = $2 and status = 'ready')`,
			*id, PhotoPurpose).Scan(&ok); err != nil {
			return err
		}
	}
	if !ok {
		if err := filescan.Gate(ctx, tx, *id); err != nil {
			return err
		}
		return apperr.FieldError(field, "Upload the photo first (purpose gift_photo).")
	}
	return nil
}

// checkEvent verifies the event belongs to the register.
func checkEvent(ctx context.Context, tx pgx.Tx, r *register, id *uuid.UUID, field string) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from gift_events where id = $1 and register_id = $2)`, *id, r.ID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.FieldError(field, "Choose an event from this register.")
	}
	return nil
}

// checkEnvelope keeps envelope numbers unique within an event.
func checkEnvelope(ctx context.Context, tx pgx.Tx, event *uuid.UUID, n *int32, except *uuid.UUID) error {
	if event == nil || n == nil {
		return nil
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from gifts where event_id = $1 and envelope_number = $2 and voided_at is null
		and ($3::uuid is null or id <> $3))`,
		*event, *n, except).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return apperr.ConflictCode("envelope_number_taken", fmt.Sprintf("Envelope %d is already entered at this event.", *n),
			map[string]string{"envelope_number": fmt.Sprint(*n)})
	}
	return nil
}

// giftCategory finds (or creates) the caller's "Gifts given" (expense) or
// "Gifts received" (income) category.
func giftCategory(ctx context.Context, tx pgx.Tx, me uuid.UUID, direction string) (uuid.UUID, error) {
	key, name, kind := "gifts_given", "Gifts given", "expense"
	if direction == giftcalc.Received {
		key, name, kind = "gifts_received", "Gifts received", "income"
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from categories where user_id = $1 and status = 'active' and parent_id is null
		and (system_key = $2 or (lower(name) = lower($3) and kind in ($4, 'both')))
		order by (system_key is not distinct from $2) desc limit 1`, me, key, name, kind).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !database.IsNoRows(err) {
		return uuid.Nil, err
	}
	var keyTaken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from categories where user_id = $1 and system_key = $2 and status <> 'merged')`,
		me, key).Scan(&keyTaken); err != nil {
		return uuid.Nil, err
	}
	var sk *string
	if !keyTaken {
		sk = &key
	}
	err = tx.QueryRow(ctx, `insert into categories (user_id, name, kind, icon, color, system_key, sort_order) values ($1,$2,$3,'redeem','#F4A261',$4,
		coalesce((select max(sort_order) + 10 from categories where user_id = $1), 0)) returning id`, me, name, kind, sk).Scan(&id)
	return id, err
}

// recordPayment creates the caller's transaction for a gift.
func (s *Service) recordPayment(ctx context.Context, tx pgx.Tx, me uuid.UUID, g giftSpec, title string) (uuid.UUID, error) {
	cat, err := giftCategory(ctx, tx, me, g.Direction)
	if err != nil {
		return uuid.Nil, err
	}
	typ := "expense"
	if g.Direction == giftcalc.Received {
		typ = "income"
	}
	date := dateStr(g.Date)
	if g.Payment.Date != "" {
		d, err := parseDate(g.field+"payment.date", g.Payment.Date)
		if err != nil {
			return uuid.Nil, err
		}
		date = dateStr(d)
	}
	return s.Finance.CreateInTx(ctx, tx, me, finance.TransactionInput{Type: typ, AccountID: g.Payment.AccountID, Amount: money(g.Amount, g.Currency).Amount,
		Currency: g.Currency, LocalDate: date, CategoryID: &cat, Description: title}, "manual", nil)
}

// checkLink verifies a transaction to link: the caller's own, of the
// matching type and currency, not linked to another gift.
func checkLink(ctx context.Context, tx pgx.Tx, me uuid.UUID, g giftSpec, except *uuid.UUID) error {
	var typ, cur string
	err := tx.QueryRow(ctx, `select type, currency from transactions where id = $1 and user_id = $2 and status <> 'voided'`, *g.LinkTx, me).Scan(&typ, &cur)
	if database.IsNoRows(err) {
		return apperr.FieldError(g.field+"link_transaction_id", "Choose one of your transactions.")
	}
	if err != nil {
		return err
	}
	want := "expense"
	if g.Direction == giftcalc.Received {
		want = "income"
	}
	if typ != want {
		return apperr.Rule("gift_transaction_type", "Link an expense to a gift given, or an income to a gift received.", map[string]string{"type": typ})
	}
	if cur != g.Currency {
		return apperr.Rule("gift_currency_mismatch", "The transaction is in another currency than the gift.", map[string]string{"currency": cur})
	}
	var used bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from gifts where linked_transaction_id = $1 and voided_at is null and ($2::uuid is null or id <> $2))`,
		*g.LinkTx, except).Scan(&used); err != nil {
		return err
	}
	if used {
		return apperr.ConflictCode("transaction_already_linked", "This transaction is already linked to another gift.", nil)
	}
	return nil
}

// createGift validates and writes a gift (fair-use cap, photo, event,
// envelope number, payment or link).
func (s *Service) createGift(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, g giftSpec) (uuid.UUID, error) {
	if err := caps.Check(ctx, tx, r.ID, "gifts", giftCountQ, MaxGifts); err != nil {
		return uuid.Nil, err
	}
	if g.Direction != giftcalc.Given && g.Direction != giftcalc.Received {
		return uuid.Nil, apperr.FieldError(g.field+"direction", "Choose given or received.")
	}
	if g.Kind != giftcalc.Cash && g.Kind != giftcalc.Item {
		return uuid.Nil, apperr.FieldError(g.field+"kind", "Choose cash or an item.")
	}
	if g.Kind == giftcalc.Item && g.ItemName == nil {
		return uuid.Nil, apperr.FieldError(g.field+"item_name", "Say what the item is.")
	}
	if g.Kind == giftcalc.Cash {
		g.ItemName = nil
	}
	if err := checkPhoto(ctx, tx, me, g.PhotoFileID, g.field+"photo_file_id"); err != nil {
		return uuid.Nil, err
	}
	if err := checkEvent(ctx, tx, r, g.EventID, g.field+"event_id"); err != nil {
		return uuid.Nil, err
	}
	if g.Envelope != nil && g.EventID == nil {
		return uuid.Nil, apperr.FieldError(g.field+"envelope_number", "Envelope numbers belong to an event.")
	}
	if err := checkEnvelope(ctx, tx, g.EventID, g.Envelope, nil); err != nil {
		return uuid.Nil, err
	}
	if g.LinkTx != nil && g.Payment != nil {
		return uuid.Nil, apperr.FieldError(g.field+"payment", "Link a transaction or record a new one, not both.")
	}
	if g.LinkTx != nil {
		if err := checkLink(ctx, tx, me, g, nil); err != nil {
			return uuid.Nil, err
		}
	}
	if g.ID == uuid.Nil {
		g.ID = uuid.New()
	}
	if g.Payment != nil {
		var family string
		if err := tx.QueryRow(ctx, `select name from gift_families where id = $1`, g.FamilyID).Scan(&family); err != nil {
			return uuid.Nil, err
		}
		title := "Gift to " + family
		if g.Direction == giftcalc.Received {
			title = "Gift from " + family
		}
		txID, err := s.recordPayment(ctx, tx, me, g, title)
		if err != nil {
			return uuid.Nil, err
		}
		g.LinkTx = &txID
	}
	if _, err := tx.Exec(ctx, `insert into gifts (id, register_id, family_id, event_id, direction, kind, amount_minor, currency, item_name, note,
		photo_file_id, gift_date, envelope_number, source, linked_transaction_id, iou_forgiveness_id, owned_item_id, added_by_user_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, g.ID, r.ID, g.FamilyID, g.EventID, g.Direction, g.Kind,
		g.Amount, g.Currency, g.ItemName, g.Note, g.PhotoFileID, g.Date, g.Envelope, g.Source, g.LinkTx, g.Forgiveness, g.OwnedItem, me); err != nil {
		if database.IsUniqueViolation(err, "gifts_event_envelope_live_key") {
			return uuid.Nil, apperr.ConflictCode("envelope_number_taken", "This envelope number is already entered at this event.", nil)
		}
		return uuid.Nil, err
	}
	if err := record(ctx, tx, me, r, "gift", g.ID, "created", map[string]any{"direction": g.Direction, "kind": g.Kind, "currency": g.Currency,
		"source": g.Source, "payment_recorded": g.Payment != nil}); err != nil {
		return uuid.Nil, err
	}
	return g.ID, changed(ctx, tx, r)
}

// GiftInput records a gift.
type GiftInput struct {
	RegisterID        *uuid.UUID        `json:"register_id,omitempty" doc:"Default: your own register"`
	Direction         string            `json:"direction" enum:"given,received"`
	Kind              string            `json:"kind,omitempty" enum:"cash,item," doc:"Default cash"`
	FamilyID          *uuid.UUID        `json:"family_id,omitempty"`
	FamilyName        string            `json:"family_name,omitempty" maxLength:"120" doc:"Instead of family_id: uses the one active card with this name or creates it"`
	EventID           *uuid.UUID        `json:"event_id,omitempty"`
	Amount            string            `json:"amount" doc:"Cash, or the item's estimated value"`
	Currency          string            `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the register's currency"`
	ItemName          string            `json:"item_name,omitempty" maxLength:"120" doc:"Required for items"`
	Note              string            `json:"note,omitempty" maxLength:"500"`
	PhotoFileID       *uuid.UUID        `json:"photo_file_id,omitempty" doc:"A ready gift_photo upload"`
	GiftDate          string            `json:"gift_date,omitempty" doc:"YYYY-MM-DD; default: the event date, else today"`
	EnvelopeNumber    *int32            `json:"envelope_number,omitempty" minimum:"1" maximum:"100000"`
	LinkTransactionID *uuid.UUID        `json:"link_transaction_id,omitempty" doc:"Link one of your existing transactions"`
	Payment           *GiftPaymentInput `json:"payment,omitempty" doc:"Or record a new transaction"`
}

// spec turns an input into a gift to write.
func (s *Service) spec(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, in GiftInput, source string) (giftSpec, error) {
	g := giftSpec{Direction: in.Direction, Kind: in.Kind, EventID: in.EventID, ItemName: cleanText(in.ItemName, 120), Note: cleanText(in.Note, 500),
		PhotoFileID: in.PhotoFileID, Envelope: in.EnvelopeNumber, Source: source, LinkTx: in.LinkTransactionID, Payment: in.Payment, field: "body."}
	if g.Kind == "" {
		g.Kind = giftcalc.Cash
	}
	var err error
	if g.Currency, err = checkCurrency("body.currency", in.Currency, r); err != nil {
		return g, err
	}
	if g.Amount, err = finance.ParseAmount("body.amount", in.Amount, g.Currency); err != nil {
		return g, err
	}
	if err := checkEvent(ctx, tx, r, in.EventID, "body.event_id"); err != nil {
		return g, err
	}
	switch {
	case in.GiftDate != "":
		if g.Date, err = parseDate("body.gift_date", in.GiftDate); err != nil {
			return g, err
		}
	case in.EventID != nil:
		if err := tx.QueryRow(ctx, `select event_date from gift_events where id = $1`, *in.EventID).Scan(&g.Date); err != nil {
			return g, err
		}
	default:
		if g.Date, _, err = today(ctx, tx, me, s.now()); err != nil {
			return g, err
		}
	}
	if g.FamilyID, _, err = findOrCreateFamily(ctx, tx, me, r, in.FamilyID, in.FamilyName, "body."); err != nil {
		return g, err
	}
	return g, nil
}

// CreateGift records a gift (idempotent per key).
func (s *Service) CreateGift(ctx context.Context, key string, in GiftInput) (*Gift, bool, error) {
	var out Gift
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, in.RegisterID)
		if err != nil {
			return err
		}
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift.create", in, func() (Gift, error) {
			g, err := s.spec(ctx, tx, me, r, in, SourceManual)
			if err != nil {
				return Gift{}, err
			}
			id, err := s.createGift(ctx, tx, me, r, g)
			if err != nil {
				return Gift{}, err
			}
			d, err := s.giftDTO(ctx, tx, me, id)
			if err != nil {
				return Gift{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &out, replayed, nil
}

// GetGift returns one gift.
func (s *Service) GetGift(ctx context.Context, id uuid.UUID) (*Gift, error) {
	var out *Gift
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, err = s.giftDTO(ctx, tx, me, id)
		return err
	})
	return out, err
}

type giftCursor struct {
	Date    time.Time `json:"d"`
	Created time.Time `json:"c"`
	ID      uuid.UUID `json:"i"`
}

// GiftListQuery filters the gift list.
type GiftListQuery struct {
	RegisterID *uuid.UUID
	FamilyID   *uuid.UUID
	EventID    *uuid.UUID
	Direction  string
	Status     string // "" or all: every gift; active: not voided; voided
	Cursor     string
	Limit      int
}

// ListGifts lists a register's gifts, newest first, a page at a time.
func (s *Service) ListGifts(ctx context.Context, q GiftListQuery) ([]Gift, string, error) {
	limit := q.Limit
	if limit <= 0 || limit > maxList {
		limit = 50
	}
	out := []Gift{}
	next := ""
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, q.RegisterID)
		if err != nil {
			return err
		}
		p := newPeople(me, r)
		if err := p.load(ctx, tx); err != nil {
			return err
		}
		args := []any{r.ID, limit + 1}
		where := `g.register_id = $1`
		if q.FamilyID != nil {
			args = append(args, *q.FamilyID)
			where += fmt.Sprintf(` and g.family_id = $%d`, len(args))
		}
		if q.EventID != nil {
			args = append(args, *q.EventID)
			where += fmt.Sprintf(` and g.event_id = $%d`, len(args))
		}
		switch q.Direction {
		case "":
		case giftcalc.Given, giftcalc.Received:
			args = append(args, q.Direction)
			where += fmt.Sprintf(` and g.direction = $%d`, len(args))
		default:
			return apperr.FieldError("query.direction", "Choose given or received.")
		}
		switch q.Status {
		case "", "all":
		case "active":
			where += ` and g.voided_at is null`
		case "voided":
			where += ` and g.voided_at is not null`
		default:
			return apperr.FieldError("query.status", "Choose active, voided or all.")
		}
		if q.Cursor != "" {
			var c giftCursor
			if err := httpx.DecodeCursor(q.Cursor, &c); err != nil {
				return apperr.FieldError("query.cursor", "Invalid cursor.")
			}
			args = append(args, c.Date, c.Created, c.ID)
			n := len(args)
			where += fmt.Sprintf(` and (g.gift_date, g.created_at, g.id) < ($%d, $%d, $%d)`, n-2, n-1, n)
		}
		rows, err := queryGifts(ctx, tx, where+` order by g.gift_date desc, g.created_at desc, g.id desc limit $2`, args...)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			last := rows[limit-1]
			if next, err = httpx.EncodeCursor(giftCursor{Date: last.date, Created: last.CreatedAt, ID: last.ID}); err != nil {
				return err
			}
			rows = rows[:limit]
		}
		for _, x := range rows {
			out = append(out, x.dto(p))
		}
		return nil
	})
	return out, next, err
}

// GiftPatch edits a gift (only the fields sent change).
type GiftPatch struct {
	Version           int32      `json:"version"`
	Kind              *string    `json:"kind,omitempty" enum:"cash,item"`
	FamilyID          *uuid.UUID `json:"family_id,omitempty"`
	EventID           *uuid.UUID `json:"event_id,omitempty"`
	Amount            *string    `json:"amount,omitempty"`
	Currency          *string    `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Send with amount"`
	ItemName          *string    `json:"item_name,omitempty" maxLength:"120"`
	Note              *string    `json:"note,omitempty" maxLength:"500"`
	PhotoFileID       *uuid.UUID `json:"photo_file_id,omitempty"`
	GiftDate          *string    `json:"gift_date,omitempty"`
	EnvelopeNumber    *int32     `json:"envelope_number,omitempty" minimum:"1" maximum:"100000"`
	LinkTransactionID *uuid.UUID `json:"link_transaction_id,omitempty" doc:"Link one of your transactions"`
	Clear             []string   `json:"clear,omitempty" enum:"event_id,note,photo_file_id,envelope_number,link_transaction_id" maxItems:"5"`
}

// UpdateGift edits a gift. A linked transaction is never changed here: it
// is edited in your transactions.
func (s *Service) UpdateGift(ctx context.Context, id uuid.UUID, p GiftPatch) (*Gift, error) {
	var out *Gift
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadGift(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if p.Version != x.Version {
			return apperr.VersionConflict()
		}
		if !x.live() {
			return errVoided()
		}
		clear := clearSet(p.Clear)
		for f, sent := range map[string]bool{"event_id": p.EventID != nil, "note": p.Note != nil, "photo_file_id": p.PhotoFileID != nil,
			"envelope_number": p.EnvelopeNumber != nil, "link_transaction_id": p.LinkTransactionID != nil} {
			if clear[f] && sent {
				return apperr.FieldError("body.clear", "A field cannot be both sent and cleared: "+f+".")
			}
		}
		var link *uuid.UUID
		if err := tx.QueryRow(ctx, `select linked_transaction_id from gifts where id = $1`, id).Scan(&link); err != nil {
			return err
		}
		g := giftSpec{ID: id, FamilyID: x.Family.ID, EventID: x.evID, Direction: x.Direction, Kind: x.Kind, Amount: x.amount, Currency: x.cur,
			ItemName: x.ItemName, Note: x.Note, PhotoFileID: x.PhotoFileID, Date: x.date, Envelope: x.EnvelopeNumber, LinkTx: link, field: "body."}
		if p.Kind != nil {
			g.Kind = *p.Kind
		}
		if p.FamilyID != nil {
			if g.FamilyID, _, err = findOrCreateFamily(ctx, tx, me, r, p.FamilyID, "", "body."); err != nil {
				return err
			}
		}
		if p.EventID != nil {
			if err := checkEvent(ctx, tx, r, p.EventID, "body.event_id"); err != nil {
				return err
			}
			g.EventID = p.EventID
		}
		if p.Currency != nil && p.Amount == nil {
			return apperr.FieldError("body.currency", "Send the amount with its currency.")
		}
		if p.Amount != nil {
			c := g.Currency
			if p.Currency != nil {
				if c, err = checkCurrency("body.currency", *p.Currency, r); err != nil {
					return err
				}
			}
			if g.Amount, err = finance.ParseAmount("body.amount", *p.Amount, c); err != nil {
				return err
			}
			g.Currency = c
		}
		if p.ItemName != nil {
			g.ItemName = cleanText(*p.ItemName, 120)
		}
		if p.Note != nil {
			g.Note = cleanText(*p.Note, 500)
		}
		if p.PhotoFileID != nil {
			if err := checkPhoto(ctx, tx, me, p.PhotoFileID, "body.photo_file_id"); err != nil {
				return err
			}
			g.PhotoFileID = p.PhotoFileID
		}
		if p.GiftDate != nil {
			if g.Date, err = parseDate("body.gift_date", *p.GiftDate); err != nil {
				return err
			}
		}
		if p.EnvelopeNumber != nil {
			g.Envelope = p.EnvelopeNumber
		}
		if clear["event_id"] {
			g.EventID, g.Envelope = nil, nil
		}
		if clear["note"] {
			g.Note = nil
		}
		if clear["photo_file_id"] {
			g.PhotoFileID = nil
		}
		if clear["envelope_number"] {
			g.Envelope = nil
		}
		if clear["link_transaction_id"] {
			g.LinkTx = nil
		}
		if g.Kind == giftcalc.Item && g.ItemName == nil {
			return apperr.FieldError("body.item_name", "Say what the item is.")
		}
		if g.Kind == giftcalc.Cash {
			g.ItemName = nil
		}
		if g.Envelope != nil && g.EventID == nil {
			return apperr.FieldError("body.envelope_number", "Envelope numbers belong to an event.")
		}
		if err := checkEnvelope(ctx, tx, g.EventID, g.Envelope, &id); err != nil {
			return err
		}
		// Moving an entry into an event's cash already counted and deposited
		// is a new entry there: refused, as adding one is.
		if !sameEntryBucket(x.evID, x.Kind, x.cur, g.EventID, g.Kind, g.Currency) {
			if err := depositedEntry(ctx, tx, g.EventID, g.Direction, g.Kind, g.Currency); err != nil {
				return err
			}
		}
		if p.LinkTransactionID != nil {
			g.LinkTx = p.LinkTransactionID
			if err := checkLink(ctx, tx, me, g, &id); err != nil {
				return err
			}
		} else if g.LinkTx != nil && g.Currency != x.cur {
			// A linked transaction stays in the gift's currency.
			var cur string
			err := tx.QueryRow(ctx, `select currency from transactions where id = $1`, *g.LinkTx).Scan(&cur)
			if err != nil && !database.IsNoRows(err) {
				return err
			}
			if err == nil && cur != g.Currency {
				return apperr.Rule("gift_currency_mismatch", "The transaction is in another currency than the gift.", map[string]string{"currency": cur})
			}
		}
		if _, err := tx.Exec(ctx, `update gifts set family_id = $2, event_id = $3, kind = $4, amount_minor = $5, currency = $6, item_name = $7, note = $8,
			photo_file_id = $9, gift_date = $10, envelope_number = $11, linked_transaction_id = $12, version = version + 1 where id = $1`,
			id, g.FamilyID, g.EventID, g.Kind, g.Amount, g.Currency, g.ItemName, g.Note, g.PhotoFileID, g.Date, g.Envelope, g.LinkTx); err != nil {
			if database.IsUniqueViolation(err, "gifts_event_envelope_live_key") {
				return apperr.ConflictCode("envelope_number_taken", "This envelope number is already entered at this event.", nil)
			}
			return err
		}
		if err := record(ctx, tx, me, r, "gift", id, "updated", nil); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.giftDTO(ctx, tx, me, id)
		return err
	})
	return out, err
}

// sameEntryBucket reports whether an edit keeps a gift in the same
// event, kind and currency (the envelope totals it counts in).
func sameEntryBucket(oldEvent *uuid.UUID, oldKind, oldCur string, newEvent *uuid.UUID, newKind, newCur string) bool {
	sameEvent := (oldEvent == nil && newEvent == nil) || (oldEvent != nil && newEvent != nil && *oldEvent == *newEvent)
	return sameEvent && oldKind == newKind && oldCur == newCur
}

// depositedEntry refuses a cash gift received at an event whose cash in
// that currency was already counted and deposited (409 count_deposited).
func depositedEntry(ctx context.Context, tx pgx.Tx, event *uuid.UUID, direction, kind, cur string) error {
	if event == nil || direction != giftcalc.Received || kind != giftcalc.Cash {
		return nil
	}
	return depositedGuard(ctx, tx, *event, cur)
}

func errVoided() error {
	return apperr.ConflictCode("gift_voided", "This gift is voided. Restore it first.", nil)
}

// GiftVoidInput voids a gift entered by mistake.
type GiftVoidInput struct {
	Version int32  `json:"version"`
	Reason  string `json:"reason,omitempty" maxLength:"200" doc:"Optional: why it was voided (kept in the history)"`
}

// VoidGift voids a gift entered by mistake (history is kept, docs/PENDING_FEATURE.md
// §0): it stays in the history, shown as voided, but counts nowhere —
// totals, reciprocity, suggestions, seasons and envelope totals. A linked
// transaction stays in your transactions. It can be restored.
func (s *Service) VoidGift(ctx context.Context, id uuid.UUID, in GiftVoidInput) (*Gift, error) {
	var out *Gift
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadGift(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if in.Version != x.Version {
			return apperr.VersionConflict()
		}
		if !x.live() {
			return errVoided()
		}
		if _, err := tx.Exec(ctx, `update gifts set voided_at = $2, voided_by = $3, void_reason = $4, version = version + 1 where id = $1`,
			id, s.now(), me, cleanText(in.Reason, 200)); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift", id, "voided", map[string]any{"direction": x.Direction, "source": x.Source,
			"reason_given": cleanText(in.Reason, 200) != nil}); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.giftDTO(ctx, tx, me, id)
		return err
	})
	return out, err
}

// RestoreGift counts a voided gift again. Its envelope number must still be
// free at the event (409 envelope_number_taken) and its linked transaction
// not linked to another gift meanwhile (409 transaction_already_linked).
func (s *Service) RestoreGift(ctx context.Context, id uuid.UUID, version int32) (*Gift, error) {
	var out *Gift
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		x, r, err := loadGift(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if version != x.Version {
			return apperr.VersionConflict()
		}
		if x.live() {
			return apperr.ConflictCode("gift_not_voided", "This gift is not voided.", nil)
		}
		if err := checkEnvelope(ctx, tx, x.evID, x.EnvelopeNumber, &id); err != nil {
			return err
		}
		// Restoring an entry is adding it again: not into cash already
		// counted and deposited.
		if err := depositedEntry(ctx, tx, x.evID, x.Direction, x.Kind, x.cur); err != nil {
			return err
		}
		var link *uuid.UUID
		if err := tx.QueryRow(ctx, `select linked_transaction_id from gifts where id = $1`, id).Scan(&link); err != nil {
			return err
		}
		if link != nil {
			var used bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from gifts where linked_transaction_id = $1 and voided_at is null and id <> $2)`,
				*link, id).Scan(&used); err != nil {
				return err
			}
			if used {
				return apperr.ConflictCode("transaction_already_linked", "This transaction is already linked to another gift.", nil)
			}
		}
		if _, err := tx.Exec(ctx, `update gifts set voided_at = null, voided_by = null, void_reason = null, version = version + 1 where id = $1`,
			id); err != nil {
			if database.IsUniqueViolation(err, "gifts_event_envelope_live_key") {
				return apperr.ConflictCode("envelope_number_taken", "This envelope number is already entered at this event.", nil)
			}
			return err
		}
		if err := record(ctx, tx, me, r, "gift", id, "restored", nil); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.giftDTO(ctx, tx, me, id)
		return err
	})
	return out, err
}

// GiftMarkGivenInput records the gift given at one of their events.
type GiftMarkGivenInput struct {
	Version           int32             `json:"version" doc:"The event's version"`
	Amount            string            `json:"amount,omitempty" doc:"Default: the planned amount"`
	Currency          string            `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default: the planned currency"`
	Kind              string            `json:"kind,omitempty" enum:"cash,item," doc:"Default cash"`
	ItemName          string            `json:"item_name,omitempty" maxLength:"120"`
	Note              string            `json:"note,omitempty" maxLength:"500"`
	PhotoFileID       *uuid.UUID        `json:"photo_file_id,omitempty"`
	GiftDate          string            `json:"gift_date,omitempty" doc:"Default: the event date"`
	FamilyID          *uuid.UUID        `json:"family_id,omitempty" doc:"Default: the host family (required when the event has none)"`
	LinkTransactionID *uuid.UUID        `json:"link_transaction_id,omitempty"`
	Payment           *GiftPaymentInput `json:"payment,omitempty"`
}

// MarkGiven records the gift given at one of their events, pre-filled with
// the planned amount (idempotent per key).
func (s *Service) MarkGiven(ctx context.Context, key string, id uuid.UUID, in GiftMarkGivenInput) (*GiftEventDetail, bool, error) {
	var out GiftEventDetail
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var err error
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "gift_event.mark_given:"+id.String(), in, func() (GiftEventDetail, error) {
			x, r, err := loadEvent(ctx, tx, id, time.Time{}, true)
			if err != nil {
				return GiftEventDetail{}, err
			}
			if in.Version != x.Version {
				return GiftEventDetail{}, apperr.VersionConflict()
			}
			if x.Side != SideTheirs {
				return GiftEventDetail{}, apperr.Rule("event_is_ours", "Gifts at your own event are entered as received (count envelopes).", nil)
			}
			gi := GiftInput{Direction: giftcalc.Given, Kind: in.Kind, FamilyID: in.FamilyID, EventID: &id, Amount: in.Amount, Currency: in.Currency,
				ItemName: in.ItemName, Note: in.Note, PhotoFileID: in.PhotoFileID, GiftDate: in.GiftDate, LinkTransactionID: in.LinkTransactionID,
				Payment: in.Payment}
			if gi.FamilyID == nil {
				if x.hostID == nil {
					return GiftEventDetail{}, apperr.FieldError("body.family_id", "Choose the family you gave to.")
				}
				gi.FamilyID = x.hostID
			}
			if gi.Amount == "" {
				if x.planned == nil {
					return GiftEventDetail{}, apperr.FieldError("body.amount", "Enter the amount you gave.")
				}
				gi.Amount, gi.Currency = money(*x.planned, *x.plannedC).Amount, *x.plannedC
			}
			g, err := s.spec(ctx, tx, me, r, gi, SourceMarked)
			if err != nil {
				return GiftEventDetail{}, err
			}
			if _, err := s.createGift(ctx, tx, me, r, g); err != nil {
				return GiftEventDetail{}, err
			}
			if _, err := tx.Exec(ctx, `update gift_events set version = version + 1 where id = $1`, id); err != nil {
				return GiftEventDetail{}, err
			}
			d, err := s.eventDetail(ctx, tx, me, id)
			if err != nil {
				return GiftEventDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &out, replayed, nil
}
