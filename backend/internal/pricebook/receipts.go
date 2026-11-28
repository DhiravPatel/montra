package pricebook

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// RuleMatches applies an auto-capture rule to a receipt line's text:
// case-insensitive contains, starts_with or equals (the matching options
// of category rules; surrounding spaces ignored).
func RuleMatches(matchType, pattern, text string) bool {
	t := strings.ToLower(strings.Join(strings.Fields(text), " "))
	p := strings.ToLower(strings.Join(strings.Fields(pattern), " "))
	if t == "" || p == "" {
		return false
	}
	switch matchType {
	case "contains":
		return strings.Contains(t, p)
	case "starts_with":
		return strings.HasPrefix(t, p)
	case "equals":
		return t == p
	}
	return false
}

// ReceiptSuggestedProduct is a tracked product a receipt line matched.
type ReceiptSuggestedProduct struct {
	ProductID      uuid.UUID         `json:"product_id"`
	Name           string            `json:"name"`
	Unit           string            `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	Pack           PricePackSize     `json:"pack" doc:"Suggested pack size: the product's default (confirm or edit)"`
	Quantity       string            `json:"quantity" doc:"Suggested quantity: the line's quantity, else 1 (confirm or edit)"`
	MatchType      string            `json:"match_type" enum:"contains,starts_with,equals" doc:"The rule that matched"`
	Pattern        string            `json:"pattern"`
	AlreadyAdded   bool              `json:"already_added" doc:"This line is already in the product's price history"`
	PointID        *uuid.UUID        `json:"point_id,omitempty"`
	Archived       bool              `json:"archived"`
	FillUpRequired bool              `json:"fill_up_required" doc:"A fuel product linked to a vehicle: it cannot be added from here (422 fuel_fill_required); record a fill-up on the product instead (POST .../fuel-fills, with the receipt's transaction when it has one)"`
	PreviewPerUnit *PriceExactAmount `json:"preview_per_unit,omitempty" doc:"Per-unit price with the suggested pack and quantity"`
}

// ReceiptTrackPrefill fills in "Track this product" for an unmatched line.
type ReceiptTrackPrefill struct {
	Name             string                `json:"name"`
	PriceCaptureRule PriceCaptureRuleInput `json:"capture_rule" doc:"equals this line's text, at this receipt's store when it is one of your merchants"`
}

// ReceiptSuggestionLine is one reviewed line item.
type ReceiptSuggestionLine struct {
	LineItemID  uuid.UUID                 `json:"line_item_id"`
	Position    int16                     `json:"position"`
	Description *string                   `json:"description,omitempty"`
	Quantity    *string                   `json:"quantity,omitempty"`
	Paid        *apitypes.Money           `json:"paid,omitempty" doc:"The line amount (else unit price × quantity, rounded); absent when the line has no price"`
	Matches     []ReceiptSuggestedProduct `json:"matches" doc:"Tracked products whose auto-capture rules match; the first is suggested"`
	Track       *ReceiptTrackPrefill      `json:"track,omitempty" doc:"Unmatched lines with a description and a price: \"Track this product\""`
}

// PriceReceiptSuggestions are a reviewed receipt's line items matched to
// tracked products.
type PriceReceiptSuggestions struct {
	ReceiptID   uuid.UUID               `json:"receipt_id"`
	ReceiptDate string                  `json:"receipt_date"`
	Currency    string                  `json:"currency"`
	Store       *PriceStore             `json:"store,omitempty"`
	FoundCount  int                     `json:"found_count" doc:"Tracked products found on this receipt and not added yet (\"3 tracked products found on this receipt\"); fuel products that need a fill-up are not counted"`
	AddedCount  int                     `json:"added_count" doc:"Lines already added to a product"`
	Lines       []ReceiptSuggestionLine `json:"lines"`
}

// receiptCtx is a reviewed receipt.
type receiptCtx struct {
	id, extraction uuid.UUID
	on             time.Time
	cur            string
	merchantName   *string
	merchant       *uuid.UUID // the linked transaction's merchant, else a merchant with the receipt's store name
}

// reviewedReceipt reads one of the caller's receipts whose current values
// are the person's reviewed version (extraction method manual).
func reviewedReceipt(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*receiptCtx, error) {
	var r receiptCtx
	var status string
	var extraction *uuid.UUID
	var method, cur *string
	var on *time.Time
	var txMerchant *uuid.UUID
	err := tx.QueryRow(ctx, `select r.id, r.status, r.current_extraction_id, e.method, e.receipt_date, e.currency, e.merchant_name, t.merchant_id
		from receipts r left join receipt_extractions e on e.id = r.current_extraction_id left join transactions t on t.id = r.transaction_id
		where r.id = $1 and r.user_id = $2`, id, uid).Scan(&r.id, &status, &extraction, &method, &on, &cur, &r.merchantName, &txMerchant)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("receipt")
	}
	if err != nil {
		return nil, err
	}
	if extraction == nil || method == nil || *method != "manual" || (status != "reviewed" && status != "matched") {
		return nil, apperr.Rule("receipt_not_reviewed", "Review the receipt values before adding its prices.", nil)
	}
	if on == nil || cur == nil {
		return nil, apperr.Rule("receipt_incomplete", "The reviewed receipt needs a date and a currency.", nil)
	}
	r.extraction, r.on, r.cur, r.merchant = *extraction, day(*on), *cur, txMerchant
	if r.merchant == nil && r.merchantName != nil {
		n := finance.NormalizeName(*r.merchantName)
		var mid uuid.UUID
		err := tx.QueryRow(ctx, `select coalesce(m.merged_into_id, m.id) from merchants m where m.user_id = $1 and m.name_normalized = $2
			union all select a.merchant_id from merchant_aliases a where a.user_id = $1 and a.alias_normalized = $2 limit 1`, uid, n).Scan(&mid)
		if err == nil {
			r.merchant = &mid
		} else if !database.IsNoRows(err) {
			return nil, err
		}
	}
	return &r, nil
}

type receiptLine struct {
	id       uuid.UUID
	position int16
	desc     *string
	qty      *string
	paid     *int64
}

func receiptLines(ctx context.Context, tx pgx.Tx, extraction uuid.UUID) ([]receiptLine, error) {
	rows, err := tx.Query(ctx, `select id, position, description, quantity::text, unit_price_minor, amount_minor from receipt_line_items
		where extraction_id = $1 order by position`, extraction)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []receiptLine
	for rows.Next() {
		var l receiptLine
		var unit, amount *int64
		if err := rows.Scan(&l.id, &l.position, &l.desc, &l.qty, &unit, &amount); err != nil {
			return nil, err
		}
		if l.qty != nil {
			if r, ok := new(big.Rat).SetString(*l.qty); ok {
				s := pricecalc.FormatQuantity(r)
				l.qty = &s
			}
		}
		switch {
		case amount != nil && *amount > 0:
			l.paid = amount
		case unit != nil && *unit > 0:
			q := big.NewRat(1, 1)
			if l.qty != nil {
				q, _ = new(big.Rat).SetString(*l.qty)
			}
			p := pricecalc.Round(new(big.Rat).Mul(new(big.Rat).SetInt64(*unit), q))
			if p > 0 {
				l.paid = &p
			}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type ruleRow struct {
	product   *productRow
	matchType string
	pattern   string
	merchants []uuid.UUID
}

func (r ruleRow) applies(text string, merchant *uuid.UUID) bool {
	if !RuleMatches(r.matchType, r.pattern, text) {
		return false
	}
	if len(r.merchants) == 0 {
		return true
	}
	if merchant == nil {
		return false
	}
	for _, m := range r.merchants {
		if m == *merchant {
			return true
		}
	}
	return false
}

// ReceiptSuggestions matches a reviewed receipt's line items against the
// caller's auto-capture rules (only reviewed values are ever used).
func (s *Service) ReceiptSuggestions(ctx context.Context, receiptID uuid.UUID) (*PriceReceiptSuggestions, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *PriceReceiptSuggestions
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := reviewedReceipt(ctx, tx, uid, receiptID)
		if err != nil {
			return err
		}
		lines, err := receiptLines(ctx, tx, r.extraction)
		if err != nil {
			return err
		}
		products, err := s.products(ctx, tx, uid, TrackedProductFilter{Status: "active"})
		if err != nil {
			return err
		}
		var rules []ruleRow
		for _, p := range products {
			for _, cr := range p.CaptureRules {
				rules = append(rules, ruleRow{product: p, matchType: cr.MatchType, pattern: cr.Pattern, merchants: cr.MerchantIDs})
			}
		}
		added := map[[2]uuid.UUID]uuid.UUID{}
		rows, err := tx.Query(ctx, `select product_id, receipt_line_item_id, id from price_book_points where user_id = $1 and receipt_id = $2
			and receipt_line_item_id is not null`, uid, receiptID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var pid, lid, id uuid.UUID
			if err := rows.Scan(&pid, &lid, &id); err != nil {
				rows.Close()
				return err
			}
			added[[2]uuid.UUID{pid, lid}] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		out = &PriceReceiptSuggestions{ReceiptID: r.id, ReceiptDate: dateStr(r.on), Currency: r.cur, Lines: []ReceiptSuggestionLine{}}
		if r.merchantName != nil {
			out.Store = &PriceStore{MerchantID: r.merchant, Name: *r.merchantName}
		}
		found := map[uuid.UUID]bool{}
		for _, l := range lines {
			sl := ReceiptSuggestionLine{LineItemID: l.id, Position: l.position, Description: l.desc, Quantity: l.qty, Paid: apitypes.MP(l.paid, r.cur),
				Matches: []ReceiptSuggestedProduct{}}
			text := ""
			if l.desc != nil {
				text = *l.desc
			}
			seen := map[uuid.UUID]bool{}
			anyAdded := false
			for _, rule := range rules {
				p := rule.product
				if seen[p.ID] || !rule.applies(text, r.merchant) {
					continue
				}
				seen[p.ID] = true
				qty := "1"
				if l.qty != nil {
					qty = *l.qty
				}
				sp := ReceiptSuggestedProduct{ProductID: p.ID, Name: p.Name, Unit: p.Unit, Pack: p.DefaultPack, Quantity: qty, MatchType: rule.matchType,
					Pattern: rule.pattern, Archived: p.Archived, FillUpRequired: fillsOnly(p)}
				if id, ok := added[[2]uuid.UUID{p.ID, l.id}]; ok {
					sp.AlreadyAdded, sp.PointID = true, &id
					anyAdded = true
				} else if l.paid != nil && !sp.FillUpRequired {
					found[p.ID] = true
				}
				if l.paid != nil {
					if q, err := pricecalc.ParseQuantity(qty); err == nil {
						if pu, err := pricecalc.PerUnit(*l.paid, q, p.packSize, p.packUnit, p.Unit); err == nil {
							sp.PreviewPerUnit = exactAmountP(pu, r.cur)
						}
					}
				}
				sl.Matches = append(sl.Matches, sp)
			}
			if anyAdded {
				out.AddedCount++
			}
			if len(sl.Matches) == 0 && l.desc != nil && l.paid != nil {
				rule := PriceCaptureRuleInput{MatchType: "equals", Pattern: clip(*l.desc, 120), MerchantIDs: []uuid.UUID{}}
				if r.merchant != nil {
					rule.MerchantIDs = []uuid.UUID{*r.merchant}
				}
				sl.Track = &ReceiptTrackPrefill{Name: clip(*l.desc, 120), PriceCaptureRule: rule}
			}
			out.Lines = append(out.Lines, sl)
		}
		out.FoundCount = len(found)
		return nil
	})
	return out, database.MapError(err)
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

// ReceiptPricePointInput confirms one suggestion.
type ReceiptPricePointInput struct {
	LineItemID uuid.UUID `json:"line_item_id"`
	ProductID  uuid.UUID `json:"product_id"`
	Quantity   string    `json:"quantity,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"Default the line's quantity, else 1"`
	PackSize   string    `json:"pack_size,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"Default the product's default pack size"`
	PackUnit   string    `json:"pack_unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month,"`
	MRP        string    `json:"mrp,omitempty" doc:"Label price per pack"`
}

// ReceiptPricePointsInput confirms suggestions from one receipt.
type ReceiptPricePointsInput struct {
	Items []ReceiptPricePointInput `json:"items" minItems:"1" maxItems:"100"`
}

// ReceiptPricePointsResult lists the points added.
type ReceiptPricePointsResult struct {
	Points []PricePoint `json:"points" doc:"Each with its usual-price hint"`
}

// AddReceiptPoints adds the confirmed lines of a reviewed receipt as
// bought points (date, store and currency from the receipt; paid = the
// line amount). Idempotent per key; a line already added to a product
// answers 409 price_already_added.
func (s *Service) AddReceiptPoints(ctx context.Context, key string, receiptID uuid.UUID, in ReceiptPricePointsInput) (*ReceiptPricePointsResult, bool, error) {
	return idem(ctx, s, key, "price_book.receipt_points.create", struct {
		ID uuid.UUID
		In ReceiptPricePointsInput
	}{receiptID, in}, func(tx pgx.Tx, uid uuid.UUID) (ReceiptPricePointsResult, error) {
		r, err := reviewedReceipt(ctx, tx, uid, receiptID)
		if err != nil {
			return ReceiptPricePointsResult{}, err
		}
		if len(in.Items) == 0 {
			return ReceiptPricePointsResult{}, apperr.FieldError("body.items", "Choose at least one line.")
		}
		if err := checkPointCap(ctx, tx, uid, len(in.Items)); err != nil {
			return ReceiptPricePointsResult{}, err
		}
		lines, err := receiptLines(ctx, tx, r.extraction)
		if err != nil {
			return ReceiptPricePointsResult{}, err
		}
		byLine := map[uuid.UUID]receiptLine{}
		for _, l := range lines {
			byLine[l.id] = l
		}
		var store *string
		merchant := r.merchant
		if r.merchantName != nil {
			if merchant, store, err = s.storeRef(ctx, tx, uid, r.merchant, *r.merchantName, "body.store"); err != nil {
				return ReceiptPricePointsResult{}, err
			}
		}
		type made struct{ product, point uuid.UUID }
		var created []made
		for i, it := range in.Items {
			field := "body.items[" + itoa(i) + "]"
			l, ok := byLine[it.LineItemID]
			if !ok {
				return ReceiptPricePointsResult{}, apperr.FieldError(field+".line_item_id", "Choose a line of this receipt's reviewed values.")
			}
			if l.paid == nil {
				return ReceiptPricePointsResult{}, apperr.FieldError(field+".line_item_id", "This line has no price.")
			}
			x, err := loadProduct(ctx, tx, uid, it.ProductID, true)
			if isNotFound(err) {
				return ReceiptPricePointsResult{}, apperr.FieldError(field+".product_id", "Choose one of your tracked products.")
			}
			if err != nil {
				return ReceiptPricePointsResult{}, err
			}
			if x.Archived {
				return ReceiptPricePointsResult{}, errArchived()
			}
			if fillsOnly(x) {
				return ReceiptPricePointsResult{}, errFillRequired(x)
			}
			v := pointValues{kind: pricecalc.KindBought, source: "receipt", cur: r.cur, on: r.on, paid: *l.paid, merchant: merchant, store: store}
			rid, lid := r.id, l.id
			v.receiptID, v.lineID = &rid, &lid
			qty := it.Quantity
			if qty == "" && l.qty != nil {
				qty = *l.qty
			}
			if err := s.packValues(x, qty, it.PackSize, it.PackUnit, &v); err != nil {
				return ReceiptPricePointsResult{}, err
			}
			if strings.TrimSpace(it.MRP) != "" {
				m, err := parseMoney(field+".mrp", it.MRP, v.cur)
				if err != nil {
					return ReceiptPricePointsResult{}, err
				}
				v.mrp = &m
			}
			id, err := insertPoint(ctx, tx, uid, x, &v)
			if err != nil {
				return ReceiptPricePointsResult{}, err
			}
			if err := bumpProduct(ctx, tx, x.ID); err != nil {
				return ReceiptPricePointsResult{}, err
			}
			if err := s.auditPoint(ctx, tx, uid, id, "created", map[string]any{"product_id": x.ID, "kind": v.kind, "source": "receipt",
				"receipt_id": r.id}); err != nil {
				return ReceiptPricePointsResult{}, err
			}
			created = append(created, made{x.ID, id})
		}
		out := ReceiptPricePointsResult{Points: []PricePoint{}}
		for _, c := range created {
			pr, err := s.pointResult(ctx, tx, uid, c.product, c.point)
			if err != nil {
				return ReceiptPricePointsResult{}, err
			}
			out.Points = append(out.Points, pr.Point)
		}
		return out, nil
	})
}

func isNotFound(err error) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}
