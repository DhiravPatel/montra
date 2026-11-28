package kitty

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KittyTopUpInput asks members for a top-up.
type KittyTopUpInput struct {
	Amount string `json:"amount" doc:"The total to collect, in the kitty currency"`
	Basis  string `json:"basis,omitempty" enum:"pledge_method,spend_so_far" doc:"Default: the kitty's top_up_basis"`
}

// KittyTopUpPreviewDTO shows each person's share before sending.
type KittyTopUpPreviewDTO struct {
	Total  apitypes.Money    `json:"total"`
	Basis  string            `json:"basis" enum:"pledge_method,spend_so_far"`
	Shares []KittyTopUpShare `json:"shares"`
	Rule   string            `json:"rule" doc:"How the shares were worked out (largest remainder, exact)"`
}

// topUpSplit works out each active member's share of a top-up.
func topUpSplit(ctx context.Context, tx pgx.Tx, k *kittyRow, total int64, basis string) ([]uuid.UUID, []int64, string, error) {
	ms, err := memberIDs(ctx, tx, k)
	if err != nil {
		return nil, nil, "", err
	}
	if len(ms) == 0 {
		return nil, nil, "", apperr.Rule("kitty_no_members", "This kitty has no active members.", nil)
	}
	l, err := loadLedger(ctx, tx, k, nil)
	if err != nil {
		return nil, nil, "", err
	}
	ws := make([]int64, len(ms))
	rule := "Split equally"
	switch {
	case basis == "spend_so_far":
		rule = "Split by each member's share of kitty expenses so far"
		for i, id := range ms {
			ws[i] = l.members[id].Shares
		}
	case k.PledgeMethod == "custom":
		rule = "Split in proportion to each member's pledge"
		rows, err := tx.Query(ctx, `select user_id, amount_minor from kitty_pledges where kitty_id = $1 and kind = 'initial'`, k.ID)
		if err != nil {
			return nil, nil, "", err
		}
		init := map[uuid.UUID]int64{}
		for rows.Next() {
			var id uuid.UUID
			var a int64
			if err := rows.Scan(&id, &a); err != nil {
				rows.Close()
				return nil, nil, "", err
			}
			init[id] = a
		}
		rows.Close()
		for i, id := range ms {
			ws[i] = init[id]
		}
	case k.PledgeMethod == "shares":
		rule = "Split by each member's shares"
		rows, err := tx.Query(ctx, `select user_id, coalesce(pledge_shares, 0) from kitty_members where kitty_id = $1`, k.ID)
		if err != nil {
			return nil, nil, "", err
		}
		sh := map[uuid.UUID]int64{}
		for rows.Next() {
			var id uuid.UUID
			var w int64
			if err := rows.Scan(&id, &w); err != nil {
				rows.Close()
				return nil, nil, "", err
			}
			sh[id] = w
		}
		rows.Close()
		for i, id := range ms {
			ws[i] = sh[id]
		}
	}
	var sum int64
	for _, w := range ws {
		sum += w
	}
	if sum == 0 {
		rule = "Split equally"
		for i := range ws {
			ws[i] = 1
		}
	}
	parts, err := dk.ByWeights(total, ws)
	if err != nil {
		return nil, nil, "", apperr.FieldError("body.amount", "The amount is out of range.")
	}
	return ms, parts, rule + "; leftover minor units go to the largest remainders, ties in member order.", nil
}

func (s *Service) topUpInput(k *kittyRow, in KittyTopUpInput) (int64, string, error) {
	total, err := finance.ParseAmount("body.amount", in.Amount, k.Currency)
	if err != nil {
		return 0, "", err
	}
	basis, err := oneOf("body.basis", in.Basis, k.TopUpBasis, "pledge_method", "spend_so_far")
	return total, basis, err
}

// PreviewTopUp shows each member's share of a top-up (nothing is saved).
func (s *Service) PreviewTopUp(ctx context.Context, id uuid.UUID, in KittyTopUpInput) (*KittyTopUpPreviewDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *KittyTopUpPreviewDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		k, a, err := s.access(ctx, tx, me, id, false)
		if err != nil {
			return err
		}
		if !a.Holder && !a.Admin && !a.Member {
			return apperr.Forbidden()
		}
		total, basis, err := s.topUpInput(k, in)
		if err != nil {
			return err
		}
		ids, parts, rule, err := topUpSplit(ctx, tx, k, total, basis)
		if err != nil {
			return err
		}
		ns, _, err := names(ctx, tx, k.GroupID)
		if err != nil {
			return err
		}
		out = &KittyTopUpPreviewDTO{Total: money(total, k.Currency), Basis: basis, Shares: []KittyTopUpShare{}, Rule: rule}
		for i, uid := range ids {
			out.Shares = append(out.Shares, KittyTopUpShare{Person: person(ns, uid), Amount: money(parts[i], k.Currency)})
		}
		return nil
	})
	return out, database.MapError(err)
}

// RequestTopUp creates top-up pledges and tells the members (idempotent).
func (s *Service) RequestTopUp(ctx context.Context, key string, id uuid.UUID, in KittyTopUpInput) (*KittyDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out KittyDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "kitty.top_up.create", struct {
			Kitty uuid.UUID
			In    KittyTopUpInput
		}{id, in}, func() (KittyDetailDTO, error) {
			k, a, err := s.access(ctx, tx, me, id, true)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			if !a.Holder && !a.Admin && !a.Member {
				return KittyDetailDTO{}, apperr.Forbidden()
			}
			if err := requireGroupActive(a); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := requireOpen(k); err != nil {
				return KittyDetailDTO{}, err
			}
			total, basis, err := s.topUpInput(k, in)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			ids, parts, _, err := topUpSplit(ctx, tx, k, total, basis)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			rid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into kitty_top_up_requests (id, kitty_id, group_id, requested_by, total_minor, basis) values ($1,$2,$3,$4,$5,$6)`,
				rid, k.ID, k.GroupID, me, total, basis); err != nil {
				return KittyDetailDTO{}, err
			}
			for i, uid := range ids {
				if parts[i] == 0 {
					continue
				}
				if _, err := tx.Exec(ctx, `insert into kitty_pledges (kitty_id, group_id, user_id, kind, amount_minor, top_up_request_id)
					values ($1,$2,$3,'top_up',$4,$5)`, k.ID, k.GroupID, uid, parts[i], rid); err != nil {
					return KittyDetailDTO{}, err
				}
			}
			if err := event(ctx, tx, k, &me, "top_up_requested", nil, &rid, &total, map[string]any{"basis": basis}); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := record(ctx, tx, &me, k, "kitty_top_up", rid, "requested", map[string]any{"total_minor": total, "basis": basis}); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := bump(ctx, tx, k.ID); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := notify(ctx, tx, k, &me, NoticeTopUp, ids); err != nil {
				return KittyDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}
