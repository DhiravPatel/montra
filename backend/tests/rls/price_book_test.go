package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// My Price Book records are owner-only: nobody else reads, changes or adds
// to them; the API role never deletes products (they are archived) or
// saved inflation figures; and a point cannot be attached to someone
// else's product.
func TestPriceBookIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Price Owner")
	b := env.CreateUser(t, "Price Stranger")
	product, point := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into price_book_settings (user_id) values ($1)`, a.ID)
	env.ExecWorker(t, `insert into price_book_products (id, user_id, name, name_normalized, unit, default_pack_size, default_pack_unit)
		values ($1,$2,'Milk','milk','L',1,'L')`, product, a.ID)
	env.ExecWorker(t, `insert into price_book_capture_rules (product_id, user_id, position, match_type, pattern) values ($1,$2,1,'contains','milk')`,
		product, a.ID)
	env.ExecWorker(t, `insert into price_book_points (id, product_id, user_id, kind, observed_on, currency, paid_minor, quantity, pack_size, pack_unit, source)
		values ($1,$2,$3,'bought',current_date,'INR',5600,1,1,'L','fuel')`, point, product, a.ID)
	env.ExecWorker(t, `insert into price_book_fuel_fills (point_id, user_id, odometer_km, full_tank) values ($1,$2,1000,true)`, point, a.ID)
	env.ExecWorker(t, `insert into price_book_benchmarks (user_id, currency, rate_bp, label) values ($1,'INR',540,'CPI')`, a.ID)
	env.ExecWorker(t, `insert into price_book_inflation_snapshots (user_id, currency, as_of, rate_bp, product_count, result)
		values ($1,'INR',current_date,1250,2,'{}')`, a.ID)

	tables := []string{"price_book_settings", "price_book_products", "price_book_capture_rules", "price_book_points", "price_book_fuel_fills",
		"price_book_benchmarks", "price_book_inflation_snapshots"}
	for _, tbl := range tables {
		q := `select count(*) from ` + tbl + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n == 0 {
			t.Fatalf("owner reads nothing from %s", tbl)
		}
		if n := countAsUser(t, env, b.ID, q, a.ID); n != 0 {
			t.Fatalf("a stranger reads %d rows of %s", n, tbl)
		}
		if n, err := execAsUser(env, b.ID, `update `+tbl+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger updated %s", tbl)
		}
		if n, err := execAsUser(env, b.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger deleted from %s", tbl)
		}
	}
	// History is kept: products are archived and saved figures stay.
	for _, tbl := range []string{"price_book_products", "price_book_inflation_snapshots", "price_book_settings"} {
		if _, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	if _, err := execAsUser(env, a.ID, `update price_book_inflation_snapshots set rate_bp = 0 where user_id = $1`, a.ID); err == nil {
		t.Fatal("the owner rewrote a saved inflation figure")
	}
	// A stranger cannot attach rows to the owner's product or point, nor create records for the owner.
	for _, q := range []string{
		`insert into price_book_points (product_id, user_id, kind, observed_on, currency, paid_minor, quantity, pack_size, pack_unit, source)
			values ($1,$2,'bought',current_date,'INR',1,1,1,'L','manual')`,
		`insert into price_book_capture_rules (product_id, user_id, position, match_type, pattern) values ($1,$2,2,'contains','x')`,
	} {
		if _, err := execAsUser(env, b.ID, q, product, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's product: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into price_book_fuel_fills (point_id, user_id, odometer_km, full_tank) values ($1,$2,5,false)`,
		point, b.ID); err == nil {
		t.Fatal("a stranger added a fill-up to the owner's point")
	}
	if _, err := execAsUser(env, b.ID, `insert into price_book_products (user_id, name, name_normalized, unit, default_pack_size, default_pack_unit)
		values ($1,'Fake','fake','kg',1,'kg')`, a.ID); err == nil {
		t.Fatal("a stranger created a product for the owner")
	}
}
