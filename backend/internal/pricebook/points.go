package pricebook

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// PricePointInput adds a price point to a product.
type PricePointInput struct {
	Kind          string     `json:"kind,omitempty" enum:"bought,seen," doc:"Default bought. seen: a price check without buying (never in My inflation)"`
	ObservedOn    string     `json:"observed_on,omitempty" doc:"YYYY-MM-DD; default today (a transaction's date when linked)"`
	Store         string     `json:"store,omitempty" maxLength:"120" doc:"Store name (matched to your merchants by name or alias; a new name becomes a merchant)"`
	MerchantID    *uuid.UUID `json:"merchant_id,omitempty" doc:"Or one of your merchants"`
	Paid          string     `json:"paid,omitempty" doc:"Total actually paid (after discounts); not sent with transaction_id (the transaction amount is used)"`
	Currency      string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default your base currency"`
	Quantity      string     `json:"quantity,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"Packs bought; default 1"`
	PackSize      string     `json:"pack_size,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"Default the product's default pack size"`
	PackUnit      string     `json:"pack_unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month," doc:"Same dimension as the product's unit; default the default pack unit"`
	MRP           string     `json:"mrp,omitempty" doc:"Label price per pack (shows the discount)"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Add to Price Book from one of your expenses: the price is its amount (your share of a group expense), with its date, currency and merchant"`
	Note          string     `json:"note,omitempty" maxLength:"300"`
}

// PricePointUpdate changes a price point. Fields left out keep their value.
type PricePointUpdate struct {
	Version    int32      `json:"version" minimum:"1"`
	Kind       *string    `json:"kind,omitempty" enum:"bought,seen"`
	ObservedOn *string    `json:"observed_on,omitempty"`
	Store      *string    `json:"store,omitempty" maxLength:"120" doc:"Empty clears the store"`
	MerchantID *uuid.UUID `json:"merchant_id,omitempty" doc:"Or one of your merchants as the store"`
	Paid       *string    `json:"paid,omitempty"`
	Quantity   *string    `json:"quantity,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$"`
	PackSize   *string    `json:"pack_size,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$"`
	PackUnit   *string    `json:"pack_unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	MRP        *string    `json:"mrp,omitempty" doc:"Empty clears the MRP"`
	Note       *string    `json:"note,omitempty" maxLength:"300"`
	OdometerKm *int64     `json:"odometer_km,omitempty" minimum:"0" maximum:"100000000" doc:"Fuel fill-ups only"`
	FullTank   *bool      `json:"full_tank,omitempty" doc:"Fuel fill-ups only"`
}

// PricePointResult is a created or changed point with its product.
type PricePointResult struct {
	Point   PricePoint           `json:"point" doc:"With the usual-price hint (usual.triggered: \"You usually pay …\") and any pack change at the same store"`
	Product TrackedProductDetail `json:"product"`
}

// pointValues are validated point fields.
type pointValues struct {
	kind, cur, packUnit, source string
	on                          time.Time
	merchant                    *uuid.UUID
	store, note                 *string
	paid                        int64
	mrp                         *int64
	qty, pack                   *big.Rat
	txID, receiptID, lineID     *uuid.UUID
}

func parseMoney(field, s, cur string) (int64, error) {
	v, err := money.Parse(s, cur, money.ParseOptions{})
	if err != nil {
		return 0, apperr.FieldError(field, "Enter an amount greater than 0 in "+cur+" precision.")
	}
	return v, nil
}

func (s *Service) packValues(x *productRow, qtyS, packS, packUnit string, v *pointValues) error {
	var err error
	if v.qty, err = quantity("body.quantity", qtyS, "1"); err != nil {
		return err
	}
	if packUnit == "" {
		packUnit = x.packUnit
	}
	if !pricecalc.ValidUnit(packUnit) {
		return apperr.FieldError("body.pack_unit", "Choose a unit.")
	}
	if _, err := pricecalc.Factor(packUnit, x.Unit); err != nil {
		return unitError("body.pack_unit")
	}
	v.packUnit = packUnit
	def := x.DefaultPack.Size
	if packS == "" && packUnit != x.packUnit {
		return apperr.FieldError("body.pack_size", "Enter the pack size in "+packUnit+".")
	}
	if v.pack, err = quantity("body.pack_size", packS, def); err != nil {
		return err
	}
	return nil
}

// transactionSource reads one of the caller's posted expenses.
func transactionSource(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (amount int64, cur string, on time.Time, merchant *uuid.UUID, err error) {
	var typ, status string
	var share *int64
	err = tx.QueryRow(ctx, `select type, status, amount_minor, personal_share_minor, currency, local_date, merchant_id from transactions
		where id = $1 and user_id = $2 and deleted_at is null`, id, uid).Scan(&typ, &status, &amount, &share, &cur, &on, &merchant)
	if database.IsNoRows(err) {
		return 0, "", on, nil, apperr.FieldError("body.transaction_id", "Choose one of your expenses.")
	}
	if err != nil {
		return 0, "", on, nil, err
	}
	switch {
	case status == "voided":
		return 0, "", on, nil, apperr.Rule("transaction_voided", "This transaction was voided.", nil)
	case typ == "group_expense":
		if share != nil {
			amount = *share
		}
	case typ != "expense":
		return 0, "", on, nil, apperr.FieldError("body.transaction_id", "Choose an expense.")
	}
	if amount <= 0 {
		return 0, "", on, nil, apperr.FieldError("body.transaction_id", "This expense has no amount to use.")
	}
	return amount, cur, day(on), merchant, nil
}

func (s *Service) pointValues(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *productRow, in PricePointInput) (*pointValues, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	v := pointValues{kind: in.Kind, source: "manual"}
	if v.kind == "" {
		v.kind = pricecalc.KindBought
	}
	if v.kind != pricecalc.KindBought && v.kind != pricecalc.KindSeen {
		return nil, apperr.FieldError("body.kind", "Choose bought or seen.")
	}
	if err := s.packValues(x, in.Quantity, in.PackSize, in.PackUnit, &v); err != nil {
		return nil, err
	}
	if v.note, err = cleanText("body.note", in.Note, 300); err != nil {
		return nil, err
	}
	var txMerchant *uuid.UUID
	if in.TransactionID != nil {
		if v.kind == pricecalc.KindSeen {
			return nil, apperr.FieldError("body.kind", "A price from a transaction was bought, not just seen.")
		}
		if strings.TrimSpace(in.Paid) != "" || in.Currency != "" {
			return nil, apperr.FieldError("body.paid", "The price is the transaction amount; leave paid and currency out.")
		}
		if v.paid, v.cur, v.on, txMerchant, err = transactionSource(ctx, tx, uid, *in.TransactionID); err != nil {
			return nil, err
		}
		v.source, v.txID = "transaction", in.TransactionID
		var dup bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from price_book_points where product_id = $1 and transaction_id = $2)`, x.ID,
			*in.TransactionID).Scan(&dup); err != nil {
			return nil, err
		}
		if dup {
			return nil, apperr.ConflictCode("price_already_added", "This purchase is already in this product's price history.", nil)
		}
	} else {
		v.cur = in.Currency
		if v.cur == "" {
			v.cur = u.BaseCurrency
		}
		if !currency.Valid(v.cur) {
			return nil, apperr.FieldError("body.currency", "Unsupported currency.")
		}
		if strings.TrimSpace(in.Paid) == "" {
			return nil, apperr.FieldError("body.paid", "Enter the price.")
		}
		if v.paid, err = parseMoney("body.paid", in.Paid, v.cur); err != nil {
			return nil, err
		}
		v.on = today
		if in.ObservedOn != "" {
			if v.on, err = parseDate("body.observed_on", in.ObservedOn); err != nil {
				return nil, err
			}
		}
	}
	if v.on.After(today) {
		return nil, apperr.FieldError("body.observed_on", "The date cannot be in the future.")
	}
	if strings.TrimSpace(in.MRP) != "" {
		m, err := parseMoney("body.mrp", in.MRP, v.cur)
		if err != nil {
			return nil, err
		}
		v.mrp = &m
	}
	mid := in.MerchantID
	if mid == nil && strings.TrimSpace(in.Store) == "" && txMerchant != nil {
		mid = txMerchant
	}
	if v.merchant, v.store, err = s.storeRef(ctx, tx, uid, mid, in.Store, "body.store"); err != nil {
		return nil, err
	}
	return &v, nil
}

// insertPoint stores a point and returns its ID.
func insertPoint(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *productRow, v *pointValues) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `insert into price_book_points (product_id, user_id, kind, observed_on, merchant_id, store_name, currency, paid_minor,
		quantity, pack_size, pack_unit, mrp_minor, source, transaction_id, receipt_id, receipt_line_item_id, note)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10::numeric,$11,$12,$13,$14,$15,$16,$17) returning id`,
		x.ID, uid, v.kind, v.on, v.merchant, v.store, v.cur, v.paid, v.qty.FloatString(3), v.pack.FloatString(3), v.packUnit, v.mrp,
		v.source, v.txID, v.receiptID, v.lineID, v.note).Scan(&id)
	if database.IsUniqueViolation(err, "price_book_points_line_key") || database.IsUniqueViolation(err, "price_book_points_tx_key") {
		return id, apperr.ConflictCode("price_already_added", "This purchase is already in this product's price history.", nil)
	}
	return id, err
}

// pointResult returns the point (with its hint) and the product.
func (s *Service) pointResult(ctx context.Context, tx pgx.Tx, uid, productID, pointID uuid.UUID) (PricePointResult, error) {
	d, all, err := s.detailAll(ctx, tx, uid, productID)
	if err != nil {
		return PricePointResult{}, err
	}
	for _, p := range all {
		if p.ID == pointID {
			return PricePointResult{Point: p, Product: *d}, nil
		}
	}
	return PricePointResult{}, apperr.NotFound("price point")
}

// AddPoint adds a price point by hand or from a transaction (idempotent
// per key). The response carries the usual-price hint.
func (s *Service) AddPoint(ctx context.Context, key string, productID uuid.UUID, in PricePointInput) (*PricePointResult, bool, error) {
	return idem(ctx, s, key, "price_book.points.create", struct {
		ID uuid.UUID
		In PricePointInput
	}{productID, in}, func(tx pgx.Tx, uid uuid.UUID) (PricePointResult, error) {
		x, err := loadProduct(ctx, tx, uid, productID, true)
		if err != nil {
			return PricePointResult{}, err
		}
		if x.Archived {
			return PricePointResult{}, errArchived()
		}
		if in.Kind != pricecalc.KindSeen && fillsOnly(x) {
			return PricePointResult{}, errFillRequired(x)
		}
		if err := checkPointCap(ctx, tx, uid, 1); err != nil {
			return PricePointResult{}, err
		}
		v, err := s.pointValues(ctx, tx, uid, x, in)
		if err != nil {
			return PricePointResult{}, err
		}
		id, err := insertPoint(ctx, tx, uid, x, v)
		if err != nil {
			return PricePointResult{}, err
		}
		if err := bumpProduct(ctx, tx, x.ID); err != nil {
			return PricePointResult{}, err
		}
		if err := s.auditPoint(ctx, tx, uid, id, "created", map[string]any{"product_id": x.ID, "kind": v.kind, "source": v.source}); err != nil {
			return PricePointResult{}, err
		}
		return s.pointResult(ctx, tx, uid, x.ID, id)
	})
}

func errArchived() error {
	return apperr.Rule("product_archived", "Restore this product before adding prices.", nil)
}

// fillsOnly reports whether a product takes bought prices only as fuel
// fill-ups: a fuel product linked to a vehicle. A plain bought point has no
// litres-and-odometer reading, so mileage (full-to-full fills) and the
// vehicle's fuel page would silently miss it (ADR-067). Price checks
// (seen) stay allowed: they are never purchases.
func fillsOnly(x *productRow) bool { return x.IsFuel && x.VehicleItemID != nil }

func errFillRequired(x *productRow) error {
	return apperr.Rule("fuel_fill_required",
		"This fuel is linked to a vehicle: record it as a fill-up with the litres and odometer reading so mileage counts it.",
		map[string]string{"product_id": x.ID.String()})
}

// lockPoint loads one of the caller's points for a change.
func lockPoint(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (*pointRow, *productRow, error) {
	pts, err := loadPoints(ctx, tx, `p.id = $1 and p.user_id = $2`, id, uid)
	if err != nil {
		return nil, nil, err
	}
	if len(pts) == 0 {
		return nil, nil, apperr.NotFound("price point")
	}
	if _, err := tx.Exec(ctx, `select 1 from price_book_points where id = $1 for update`, id); err != nil {
		return nil, nil, err
	}
	x := pts[0]
	if x.version != version {
		return nil, nil, apperr.VersionConflict()
	}
	prod, err := loadProduct(ctx, tx, uid, x.productID, true)
	if err != nil {
		return nil, nil, err
	}
	return x, prod, nil
}

// UpdatePoint changes a point. A point from a transaction keeps the
// transaction's amount, currency and date.
func (s *Service) UpdatePoint(ctx context.Context, id uuid.UUID, in PricePointUpdate) (*PricePointResult, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out PricePointResult
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, prod, err := lockPoint(ctx, tx, uid, id, in.Version)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		v := pointValues{kind: x.kind, cur: x.cur, on: x.on, merchant: x.merchantID, store: x.storeName, paid: x.paid, mrp: x.mrp, note: x.note}
		if x.source == "transaction" && (in.Paid != nil || in.ObservedOn != nil) {
			return apperr.Rule("linked_to_transaction", "This price comes from a transaction: change the transaction instead.", nil)
		}
		if in.Kind != nil && *in.Kind != x.kind {
			if x.source != "manual" {
				return apperr.FieldError("body.kind", "Only prices entered by hand can be a price check.")
			}
			if *in.Kind == pricecalc.KindBought && fillsOnly(prod) {
				return errFillRequired(prod)
			}
			v.kind = *in.Kind
		}
		qty, pack, unit := pricecalc.FormatQuantity(x.qty), pricecalc.FormatQuantity(x.pack), x.packUnit
		if in.Quantity != nil {
			qty = *in.Quantity
		}
		if in.PackSize != nil {
			pack = *in.PackSize
		}
		if in.PackUnit != nil {
			unit = *in.PackUnit
		}
		if err := s.packValues(prod, qty, pack, unit, &v); err != nil {
			return err
		}
		if in.ObservedOn != nil {
			if v.on, err = parseDate("body.observed_on", *in.ObservedOn); err != nil {
				return err
			}
			if v.on.After(s.today(u.Loc)) {
				return apperr.FieldError("body.observed_on", "The date cannot be in the future.")
			}
		}
		if in.Paid != nil {
			if v.paid, err = parseMoney("body.paid", *in.Paid, v.cur); err != nil {
				return err
			}
		}
		if in.MRP != nil {
			v.mrp = nil
			if strings.TrimSpace(*in.MRP) != "" {
				m, err := parseMoney("body.mrp", *in.MRP, v.cur)
				if err != nil {
					return err
				}
				v.mrp = &m
			}
		}
		if in.Note != nil {
			if v.note, err = cleanText("body.note", *in.Note, 300); err != nil {
				return err
			}
		}
		if in.Store != nil || in.MerchantID != nil {
			name := ""
			if in.Store != nil {
				name = *in.Store
			}
			if v.merchant, v.store, err = s.storeRef(ctx, tx, uid, in.MerchantID, name, "body.store"); err != nil {
				return err
			}
		}
		if (in.OdometerKm != nil || in.FullTank != nil) && x.odometer == nil {
			return apperr.FieldError("body.odometer_km", "Only fuel fill-ups have an odometer reading.")
		}
		if _, err := tx.Exec(ctx, `update price_book_points set kind = $2, observed_on = $3, merchant_id = $4, store_name = $5, paid_minor = $6,
			quantity = $7::numeric, pack_size = $8::numeric, pack_unit = $9, mrp_minor = $10, note = $11, version = version + 1 where id = $1`,
			x.id, v.kind, v.on, v.merchant, v.store, v.paid, v.qty.FloatString(3), v.pack.FloatString(3), v.packUnit, v.mrp, v.note); err != nil {
			return err
		}
		if x.odometer != nil {
			odo, full := *x.odometer, *x.fullTank
			if in.OdometerKm != nil {
				odo = *in.OdometerKm
			}
			if in.FullTank != nil {
				full = *in.FullTank
			}
			if err := s.updateFill(ctx, tx, uid, x, v.on, odo, full); err != nil {
				return err
			}
		}
		if err := bumpProduct(ctx, tx, prod.ID); err != nil {
			return err
		}
		if err := s.auditPoint(ctx, tx, uid, x.id, "updated", map[string]any{"product_id": prod.ID}); err != nil {
			return err
		}
		out, err = s.pointResult(ctx, tx, uid, prod.ID, x.id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// DeletePoint removes a point entered by mistake (a fuel fill-up's
// odometer reading leaves the vehicle too). Returns the product.
func (s *Service) DeletePoint(ctx context.Context, id uuid.UUID, version int32) (*TrackedProductDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *TrackedProductDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, prod, err := lockPoint(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if x.vehicle != nil && s.Vehicles != nil {
			if err := s.Vehicles.Remove(ctx, tx, uid, *x.vehicle, x.id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `delete from price_book_points where id = $1`, x.id); err != nil {
			return err
		}
		if err := bumpProduct(ctx, tx, prod.ID); err != nil {
			return err
		}
		if err := s.auditPoint(ctx, tx, uid, x.id, "deleted", map[string]any{"product_id": prod.ID, "kind": x.kind, "source": x.source}); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, prod.ID)
		return err
	})
	return out, database.MapError(err)
}
