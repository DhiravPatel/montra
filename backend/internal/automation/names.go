package automation

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auto "montra/backend/internal/domain/automation"
)

// refSet collects record IDs by kind (merchant, account, category, tag,
// payment_method, envelope, group) to name them in one query per kind.
type refSet map[string]map[uuid.UUID]bool

func newRefSet() refSet { return refSet{} }

func (r refSet) add(kind string, id *uuid.UUID) {
	if kind == "" || id == nil {
		return
	}
	if r[kind] == nil {
		r[kind] = map[uuid.UUID]bool{}
	}
	r[kind][*id] = true
}

func (r refSet) addDefinition(d auto.Definition) {
	for _, c := range d.Conditions {
		r.add(c.RefKind(), c.RefID)
	}
	for _, a := range d.Actions {
		r.add(a.RefKind(), a.RefID)
		for _, t := range a.TagIDs {
			t := t
			r.add("tag", &t)
		}
	}
}

func (r refSet) ids(kind string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(r[kind]))
	for id := range r[kind] {
		out = append(out, id)
	}
	return out
}

// names maps kind → ID → name.
type names map[string]map[uuid.UUID]string

func (n names) name(kind string, id uuid.UUID) *string {
	if v, ok := n[kind][id]; ok {
		return &v
	}
	return nil
}

var nameQueries = map[string]string{
	"merchant":       `select id, name from merchants where user_id = $1 and id = any($2)`,
	"account":        `select id, name from financial_accounts where user_id = $1 and id = any($2)`,
	"category":       `select id, name from categories where user_id = $1 and id = any($2)`,
	"tag":            `select id, name from tags where user_id = $1 and id = any($2)`,
	"payment_method": `select id, label from payment_methods where user_id = $1 and id = any($2)`,
}

// loadNames names the person's own records (others never resolve).
func (s *Service) loadNames(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r refSet) (names, error) {
	out := names{}
	for kind, q := range nameQueries {
		ids := r.ids(kind)
		if len(ids) == 0 {
			continue
		}
		rows, err := tx.Query(ctx, q, uid, ids)
		if err != nil {
			return nil, err
		}
		out[kind] = map[uuid.UUID]string{}
		for rows.Next() {
			var id uuid.UUID
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			out[kind][id] = name
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(r["envelope"]) > 0 && s.Envelopes != nil {
		es, err := s.Envelopes.EnvelopesInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out["envelope"] = map[uuid.UUID]string{}
		for _, e := range es {
			out["envelope"][e.ID] = e.Name
		}
	}
	if len(r["group"]) > 0 && s.Groups != nil {
		gs, err := s.Groups.MemberGroupsInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out["group"] = map[uuid.UUID]string{}
		for _, g := range gs {
			out["group"][g.ID] = g.Name
		}
	}
	return out, nil
}
