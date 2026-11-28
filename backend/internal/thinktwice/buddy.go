package thinktwice

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// Outbox events.
const (
	EventBuddyAsked    = "think_twice.buddy_asked"
	EventBuddyAnswered = "think_twice.buddy_answered"
)

// WishlistBuddyAskInput asks one friend for an opinion.
type WishlistBuddyAskInput struct {
	Version       int32     `json:"version"`
	BuddyUserID   uuid.UUID `json:"buddy_user_id" doc:"One of your friends"`
	ShareReason   bool      `json:"share_reason,omitempty" doc:"Let the buddy see your \"why\" (default false)"`
	ShareDecision bool      `json:"share_decision,omitempty" doc:"Let the buddy see your decision: waiting, bought or skipped, nothing else (default false; change it later with PUT .../buddy/share-decision)"`
}

// AskBuddy asks one friend for a 👍/👎 on the item (one buddy per item).
// The buddy sees only the item's name, price, link and, when shared, the
// "why" and the decision (waiting, bought or skipped); never its status,
// category, photo or anything else.
func (s *Service) AskBuddy(ctx context.Context, id uuid.UUID, in WishlistBuddyAskInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionBuddy, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if x.Buddy != nil {
			return apperr.ConflictCode("buddy_already_asked", "You already asked someone about this item. Withdraw that request first.", nil)
		}
		var friends bool
		if err := tx.QueryRow(ctx, `select $1::uuid <> $2::uuid and montra.are_connected($1::uuid, $2::uuid) and not montra.is_blocked_between($1::uuid, $2::uuid)`,
			uid, in.BuddyUserID).Scan(&friends); err != nil {
			return err
		}
		if !friends {
			return apperr.Rule("buddy_must_be_friend", "Choose one of your friends.", nil)
		}
		rid := uuid.New()
		if _, err := tx.Exec(ctx, `insert into wishlist_buddy_requests (id, item_id, owner_user_id, buddy_user_id, share_reason, share_decision, asked_at)
			values ($1,$2,$3,$4,$5,$6,$7)`, rid, x.ID, uid, in.BuddyUserID, in.ShareReason, in.ShareDecision, s.now()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update wishlist_items set version = version + 1 where id = $1`, x.ID); err != nil {
			return err
		}
		return outbox.Emit(ctx, tx, outbox.Event{Type: EventBuddyAsked, AggregateType: "wishlist_buddy_request", AggregateID: rid, UserID: &uid,
			Payload: map[string]any{"request_id": rid}})
	})
}

// WithdrawBuddy withdraws the open buddy request: the buddy no longer sees
// the item (404), and an answer already given is cleared with it (the
// audit history keeps that it was answered).
func (s *Service) WithdrawBuddy(ctx context.Context, id uuid.UUID, version int32) (*WishlistItemDetail, error) {
	return s.act(ctx, id, version, wishlist.ActionBuddy, func(tx pgx.Tx, _ uuid.UUID, x *itemRow) error {
		if x.Buddy == nil {
			return apperr.NotFound("buddy request")
		}
		if _, err := tx.Exec(ctx, `update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = $2, answer = null, comment = null,
			answered_at = null, version = version + 1
			where id = $1`, x.Buddy.RequestID, s.now()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update wishlist_items set version = version + 1 where id = $1`, x.ID)
		return err
	})
}

// WishlistShareDecisionInput turns sharing the decision with the buddy on
// or off.
type WishlistShareDecisionInput struct {
	Version       int32 `json:"version" doc:"The item's version"`
	ShareDecision bool  `json:"share_decision" doc:"true: the buddy sees waiting, bought or skipped (nothing else); false: they see no decision"`
}

// ShareDecision turns sharing the decision with the item's buddy on or off
// ("Share my decision with {buddy}"). Allowed while the request is open, in
// any status but removed (removing an item withdraws its request), and not
// once the buddy deleted their account (422 buddy_account_deleted: nobody
// is left to see it).
func (s *Service) ShareDecision(ctx context.Context, id uuid.UUID, in WishlistShareDecisionInput) (*WishlistItemDetail, error) {
	return s.act(ctx, id, in.Version, wishlist.ActionShare, func(tx pgx.Tx, uid uuid.UUID, x *itemRow) error {
		if x.Buddy == nil {
			return apperr.NotFound("buddy request")
		}
		if x.Buddy.PartyKind == PartyDeleted {
			return apperr.Rule("buddy_account_deleted", "This person deleted their Montra account, so there is nobody to share your decision with.", nil)
		}
		if _, err := tx.Exec(ctx, `update wishlist_buddy_requests set share_decision = $2, version = version + 1 where id = $1`,
			x.Buddy.RequestID, in.ShareDecision); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update wishlist_items set version = version + 1 where id = $1`, x.ID); err != nil {
			return err
		}
		action, rid := "decision_unshared", x.Buddy.RequestID
		if in.ShareDecision {
			action = "decision_shared"
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_buddy_request", EntityID: &rid,
			Action: action, Changes: map[string]any{"item_id": x.ID}})
	})
}

// WishlistSharedItem is what the buddy sees of the item.
type WishlistSharedItem struct {
	Name    string         `json:"name"`
	Price   apitypes.Money `json:"price"`
	Reason  *string        `json:"reason,omitempty" doc:"Only when the owner shared it"`
	LinkURL *string        `json:"link_url,omitempty" doc:"https; open it yourself (Montra never fetches it)"`
}

// WishlistBuddyRequest is the buddy's view of a request.
type WishlistBuddyRequest struct {
	ID               uuid.UUID          `json:"id"`
	OwnerUserID      uuid.UUID          `json:"owner_user_id"`
	OwnerPartyKind   string             `json:"owner_party_kind" enum:"named,deleted,montra_user" doc:"What to show for the person who asked (as party_kind); owner_display_name only when named"`
	OwnerDisplayName *string            `json:"owner_display_name,omitempty"`
	Item             WishlistSharedItem `json:"item"`
	Decision         *string            `json:"decision,omitempty" enum:"waiting,bought,skipped" doc:"The owner's decision, only while they share it with you: waiting (not decided yet), bought or skipped"`
	Status           string             `json:"status" enum:"pending,answered"`
	Answer           *string            `json:"answer,omitempty" enum:"yes,no"`
	Comment          *string            `json:"comment,omitempty"`
	AskedAt          time.Time          `json:"asked_at"`
	AnsweredAt       *time.Time         `json:"answered_at,omitempty"`
	Version          int32              `json:"version"`
}

const buddyCols = `r.id, r.owner_user_id, p.display_name, si.item_name, si.price_minor, si.currency, si.reason, si.link_url,
	montra.wishlist_shared_decision(r.id), r.status, r.answer, r.comment, r.asked_at, r.answered_at, r.version
	from wishlist_buddy_requests r
	join lateral montra.wishlist_shared_item(r.id) si on true
	left join lateral montra.minimal_profile(r.owner_user_id) p on true`

func scanBuddy(r pgx.Row) (*WishlistBuddyRequest, error) {
	var b WishlistBuddyRequest
	var m int64
	var cur string
	var name *string
	if err := r.Scan(&b.ID, &b.OwnerUserID, &name, &b.Item.Name, &m, &cur, &b.Item.Reason, &b.Item.LinkURL, &b.Decision, &b.Status,
		&b.Answer, &b.Comment, &b.AskedAt, &b.AnsweredAt, &b.Version); err != nil {
		return nil, err
	}
	// An owner who deleted their account takes their items with them, so
	// the request is gone: the owner is either named or hidden here.
	b.OwnerPartyKind, b.OwnerDisplayName = partyKind(name, false)
	b.Item.Price = apitypes.M(m, cur)
	return &b, nil
}

// BuddyRequests lists the open requests addressed to the caller, newest
// first (at most 200).
func (s *Service) BuddyRequests(ctx context.Context) ([]WishlistBuddyRequest, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []WishlistBuddyRequest{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+buddyCols+` where r.buddy_user_id = $1 and r.status <> 'withdrawn'
			order by r.asked_at desc, r.id limit 200`, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scanBuddy(rows)
			if err != nil {
				return err
			}
			out = append(out, *b)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

func (s *Service) buddyRequest(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*WishlistBuddyRequest, error) {
	b, err := scanBuddy(tx.QueryRow(ctx, `select `+buddyCols+` where r.id = $1 and r.buddy_user_id = $2 and r.status <> 'withdrawn'`, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("request")
	}
	return b, err
}

// BuddyRequest returns one request addressed to the caller (404 for any
// other request, item or person).
func (s *Service) BuddyRequest(ctx context.Context, id uuid.UUID) (*WishlistBuddyRequest, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistBuddyRequest
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = s.buddyRequest(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// WishlistBuddyAnswerInput is the buddy's 👍/👎.
type WishlistBuddyAnswerInput struct {
	Version int32  `json:"version"`
	Answer  string `json:"answer" enum:"yes,no" doc:"yes = 👍, no = 👎"`
	Comment string `json:"comment,omitempty" maxLength:"280"`
}

// AnswerBuddy records (or changes) the buddy's answer; only the owner sees
// it. The owner is notified of the first answer.
func (s *Service) AnswerBuddy(ctx context.Context, id uuid.UUID, in WishlistBuddyAnswerInput) (*WishlistBuddyRequest, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistBuddyRequest
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := s.buddyRequest(ctx, tx, uid, id)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return apperr.VersionConflict()
		}
		first := cur.Status == "pending"
		if _, err := tx.Exec(ctx, `update wishlist_buddy_requests set status = 'answered', answer = $2, comment = $3, answered_at = $4,
			version = version + 1 where id = $1 and buddy_user_id = $5`, id, in.Answer, cleanText(in.Comment, 280), s.now(), uid); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &cur.OwnerUserID, ActorUserID: &uid, EntityType: "wishlist_buddy_request", EntityID: &id,
			Action: "answered"}); err != nil {
			return err
		}
		if first {
			if err := outbox.Emit(ctx, tx, outbox.Event{Type: EventBuddyAnswered, AggregateType: "wishlist_buddy_request", AggregateID: id,
				UserID: &cur.OwnerUserID, Payload: map[string]any{"request_id": id}}); err != nil {
				return err
			}
		}
		out, err = s.buddyRequest(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}
