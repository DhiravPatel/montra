package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/moneymap"
	"montra/backend/internal/privacy"
	"montra/backend/internal/recurring"
)

// wireMoneyMap builds Money Map with its own key purpose (a keyring
// derived from the data keys, ADR-054) and connects it to the features it
// reads or reacts to without them depending on it: Lend & Borrow (open
// IOUs, live until release), sign-in (cancels a pending release), the
// data export and account deletion (privacy), and the planning calendar
// (the review date, kind money_map_review). Accounts, bills,
// subscriptions, recurring rules and owned items are read in place under
// the owner's RLS.
func wireMoneyMap(s *Services, d Deps) error {
	keys, err := s.Keyring.Derive(moneymap.KeyPurpose)
	if err != nil {
		return err
	}
	mapSvc := &moneymap.Service{DB: d.DB, ReadDB: d.AppDB, Keys: keys}
	lb := s.LendBorrow
	mapSvc.Sources.OpenIOUs = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]moneymap.IOU, error) {
		list, err := lb.OpenIOUsInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]moneymap.IOU, 0, len(list))
		for _, x := range list {
			out = append(out, moneymap.IOU{ID: x.ID, PersonName: x.PersonName, OwedToMe: x.OwedToMe, Remaining: x.Remaining, PromiseDate: x.PromiseDate})
		}
		return out, nil
	}
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := mapSvc.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "money_map_review", Title: "Review your Money Map",
				Status: "expected", EntityType: "money_map", EntityID: uid})
		}
		return out, nil
	})
	s.Auth.SignInHooks = append(s.Auth.SignInHooks, mapSvc.OwnerActiveInTx)
	s.Privacy.ExportExtra = append(s.Privacy.ExportExtra, privacy.ExportSection{Name: "money_map",
		Rows: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
			return mapSvc.ExportInTx(ctx, tx, uid)
		}})
	s.MoneyMap = mapSvc
	return nil
}
