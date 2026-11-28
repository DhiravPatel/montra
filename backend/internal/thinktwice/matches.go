package thinktwice

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Possible purchases (docs/PENDING_FEATURE.md §4.5 C: "Montra watches for
// the matching transaction"). The think_twice.match_purchases job applies
// the purchase-matching rule (wishlist.Match, the same as GET
// .../purchase-matches) to one person's bought items without a linked
// purchase whenever their expenses change or an item is bought or
// unlinked, and stores what it finds in wishlist_purchase_matches. Reads
// only count the stored matches of the items they show ("Possible purchase
// found" on the list and the think_twice widget): nothing is matched on
// read. A new match can send one alert, which is never repeated.

const (
	// JobMatchPurchases recomputes one person's possible purchases
	// (payload {user_id}; debounced and coalesced per person).
	JobMatchPurchases = "think_twice.match_purchases"
	// EventMatchRequested asks for a run after an item was bought or its
	// purchase unlinked.
	EventMatchRequested = "think_twice.match_requested"
	// TitlePossiblePurchase is the alert text (§4.8 safe text: no amounts,
	// names, merchants or notes).
	TitlePossiblePurchase = "A purchase on your Think Twice list may have been made."
)

// Bounds of one run.
const (
	matchDebounce = 30 * time.Second
	// matchItemsPerRun is how many bought items without a linked purchase
	// one run checks (newest first); each check reads at most 200 expenses.
	matchItemsPerRun = 100
	// matchLookbackDays: items bought longer ago are no longer watched (the
	// 14-day window plus time for statement imports); their stored matches
	// stop showing.
	matchLookbackDays = 60
)

// matchEvents are the events after which a person's possible purchases are
// recomputed: anything that adds, changes, voids or restores an expense,
// and an item bought or unlinked.
var matchEvents = []string{"transaction.created", "transaction.updated", "transaction.voided", "transaction.restored",
	"transactions.bulk_updated", EventMatchRequested}

// requestMatching asks for a run for the owner of an item (inside tx).
func requestMatching(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID) error {
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventMatchRequested, AggregateType: "wishlist_item", AggregateID: itemID, UserID: &uid,
		Payload: map[string]any{"item_id": itemID}})
}

type matchPayload struct {
	UserID uuid.UUID `json:"user_id"`
}

// MatchSpecs is the outbox route (exported for tests): one debounced run
// per person (a burst of changes shares one queued run). A new transaction
// that is not an expense needs no run.
func MatchSpecs(e outbox.Stored) []jobs.Spec {
	if e.UserID == nil {
		return nil
	}
	if e.Type == "transaction.created" {
		var p struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(e.Payload, &p) == nil && p.Type != "" && p.Type != "expense" && p.Type != "group_expense" {
			return nil
		}
	}
	uid := *e.UserID
	return []jobs.Spec{{Type: JobMatchPurchases, UserID: &uid, Payload: matchPayload{UserID: uid}, RunAfter: time.Now().Add(matchDebounce),
		CoalesceQueued: true, Priority: 170}}
}

func (s *Service) matchJob(ctx context.Context, j jobs.Job) error {
	var p matchPayload
	if err := j.Decode(&p); err != nil || p.UserID == uuid.Nil {
		return jobs.Permanent(err)
	}
	return s.MatchPurchases(ctx, p.UserID)
}

// MatchPurchases recomputes one person's possible purchases (worker,
// system scope): every bought item without a linked purchase bought in the
// last 60 days (at most 100, newest first) gets its current matches stored;
// matches that stopped matching are kept (so an alert is never repeated)
// but no longer shown. Times come from the service clock.
func (s *Service) MatchPurchases(ctx context.Context, uid uuid.UUID) error {
	now := s.now()
	since := now.AddDate(0, 0, -matchLookbackDays)
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var active, alerts bool
		var tz string
		err := tx.QueryRow(ctx, `select u.status = 'active', coalesce(w.purchase_match_alerts, true), coalesce(p.timezone, 'UTC')
			from users u left join wishlist_settings w on w.user_id = u.id left join user_preferences p on p.user_id = u.id
			where u.id = $1`, uid).Scan(&active, &alerts, &tz)
		if database.IsNoRows(err) || (err == nil && !active) {
			return nil
		}
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.UTC
		}
		// Items no longer watched stop showing their stored matches.
		if _, err := tx.Exec(ctx, `update wishlist_purchase_matches m set still_matches = false, checked_at = $3 from wishlist_items i
			where i.id = m.item_id and m.user_id = $1 and m.still_matches and (i.bought_at is null or i.bought_at < $2)`, uid, since, now); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+itemCols+itemFrom+` where i.user_id = $1 and i.status in ('bought','reviewed')
			and i.linked_transaction_id is null and i.decision_price_minor is not null and i.bought_at >= $2
			order by i.bought_at desc, i.id limit $3`, uid, since, matchItemsPerRun)
		if err != nil {
			return err
		}
		var items []*itemRow
		for rows.Next() {
			x, err := scanItem(rows, now)
			if err != nil {
				rows.Close()
				return err
			}
			items = append(items, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, x := range items {
			ms, err := purchaseMatches(ctx, tx, uid, x, loc)
			if err != nil {
				return err
			}
			if err := storeMatches(ctx, tx, uid, x.ID, ms, alerts, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// storeMatches records an item's current matches. A match seen for the
// first time may send the alert (once per item and run, never again for
// that match); matches no longer found are kept but stop showing.
func storeMatches(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID, ms []WishlistPurchaseMatch, alerts bool, now time.Time) error {
	found := make([]uuid.UUID, 0, len(ms))
	for _, m := range ms {
		found = append(found, m.TransactionID)
	}
	if _, err := tx.Exec(ctx, `update wishlist_purchase_matches set still_matches = false, checked_at = $3
		where item_id = $1 and still_matches and transaction_id <> all($2)`, itemID, found, now); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select transaction_id from wishlist_purchase_matches where item_id = $1`, itemID)
	if err != nil {
		return err
	}
	known, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range known {
		seen[id] = true
	}
	var fresh []uuid.UUID
	for _, m := range ms {
		if seen[m.TransactionID] {
			if _, err := tx.Exec(ctx, `update wishlist_purchase_matches set still_matches = true, reason_codes = $3, checked_at = $4
				where item_id = $1 and transaction_id = $2`, itemID, m.TransactionID, m.ReasonCodes, now); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `insert into wishlist_purchase_matches (item_id, user_id, transaction_id, reason_codes, found_at, checked_at)
			values ($1,$2,$3,$4,$5,$5) on conflict (item_id, transaction_id) do nothing`, itemID, uid, m.TransactionID, m.ReasonCodes, now); err != nil {
			return err
		}
		fresh = append(fresh, m.TransactionID)
	}
	if len(fresh) == 0 || !alerts {
		return nil
	}
	id := itemID
	created := false
	if _, created, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
		EventType: "think_twice_purchase_match", Title: TitlePossiblePurchase, Body: bodyOpen, DeepLink: "/think-twice/items/" + id.String(),
		EntityType: "wishlist_item", EntityID: &id, DedupeKey: "think_twice_purchase_match:" + id.String() + ":" + fresh[0].String()}); err != nil {
		return err
	}
	if !created {
		return nil
	}
	_, err = tx.Exec(ctx, `update wishlist_purchase_matches set notified_at = $3 where item_id = $1 and transaction_id = any($2)`, itemID, fresh, now)
	return err
}
