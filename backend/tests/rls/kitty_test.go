package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Kitty (000045, ADR-055): active members of the group read its kitties (a
// draft only its creator and its holder); child rows follow their kitty;
// non-members and former members read nothing and forge nothing; ledger
// history is append-only for the API role; personal links (holder account,
// transaction links) are their owner's only.
func TestKittyVisibility(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "KT Owner")
	member := env.CreateUser(t, "KT Member")
	outsider := env.CreateUser(t, "KT Outsider")
	former := env.CreateUser(t, "KT Former")
	g := uuid.New()
	env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Trip','trip','INR','Asia/Kolkata')`, g, owner.ID)
	env.ExecWorker(t, `insert into group_members (group_id, user_id, role, status) values ($1,$2,'owner','active'),($1,$3,'member','active'),
		($1,$4,'member','left')`, g, owner.ID, member.ID, former.ID)
	k, draft := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into kitties (id, group_id, created_by, name, currency, holder_user_id, holder_accepted_at, state, pledge_method)
		values ($1,$3,$4,'Fund','INR',$4,now(),'active','equal'),($2,$3,$4,'Draft','INR',$4,now(),'draft','equal')`, k, draft, g, owner.ID)
	env.ExecWorker(t, `insert into kitty_members (kitty_id, group_id, user_id) values ($1,$2,$3),($1,$2,$4)`, k, g, owner.ID, member.ID)
	c := uuid.New()
	env.ExecWorker(t, `insert into kitty_contributions (id, kitty_id, group_id, contributor_user_id, recorded_by, amount_minor, paid_on, status)
		values ($1,$2,$3,$4,$4,1000,current_date,'reported')`, c, k, g, member.ID)
	env.ExecWorker(t, `insert into kitty_pledges (kitty_id, group_id, user_id, kind, amount_minor) values ($1,$2,$3,'initial',1000)`, k, g, member.ID)
	env.ExecWorker(t, `insert into kitty_entries (kitty_id, group_id, user_id, kind, position_delta, cash_delta) values ($1,$2,$3,'discrepancy',-5,-5)`,
		k, g, owner.ID)
	env.ExecWorker(t, `insert into kitty_events (kitty_id, group_id, actor_user_id, kind) values ($1,$2,$3,'created')`, k, g, owner.ID)
	acct := uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Wallet','cash','INR',current_date)`, acct, owner.ID)
	env.ExecWorker(t, `insert into kitty_holder_accounts (kitty_id, user_id, account_id) values ($1,$2,$3)`, k, owner.ID, acct)

	for _, c := range []struct {
		user        uuid.UUID
		kitty, want int
		label       string
		draftWanted int
	}{{owner.ID, 0, 1, "owner", 1}, {member.ID, 0, 1, "member", 0}, {outsider.ID, 0, 0, "outsider", 0}, {former.ID, 0, 0, "former member", 0}} {
		if n := countAsUser(t, env, c.user, `select count(*) from kitties where id = $1`, k); n != c.want {
			t.Errorf("%s sees the kitty %d times, want %d", c.label, n, c.want)
		}
		if n := countAsUser(t, env, c.user, `select count(*) from kitties where id = $1`, draft); n != c.draftWanted {
			t.Errorf("%s sees the draft %d times, want %d", c.label, n, c.draftWanted)
		}
		for _, table := range []string{"kitty_members", "kitty_contributions", "kitty_pledges", "kitty_entries", "kitty_events"} {
			if n := countAsUser(t, env, c.user, `select count(*) from `+table+` where kitty_id = $1`, k); (n > 0) != (c.want == 1) {
				t.Errorf("%s reads %d rows of %s", c.label, n, table)
			}
		}
	}
	// The holder's chosen account is theirs only.
	if n := countAsUser(t, env, member.ID, `select count(*) from kitty_holder_accounts where kitty_id = $1`, k); n != 0 {
		t.Errorf("a member reads the holder's account choice: %d", n)
	}
	if n := countAsUser(t, env, owner.ID, `select count(*) from kitty_holder_accounts where kitty_id = $1`, k); n != 1 {
		t.Errorf("the holder reads their account choice %d times", n)
	}
	// Nobody outside the group forges or changes anything.
	if n, err := execAsUser(env, outsider.ID, `update kitties set name = 'x' where id = $1`, k); err != nil || n != 0 {
		t.Errorf("outsider update: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, outsider.ID, `insert into kitty_contributions (kitty_id, group_id, contributor_user_id, amount_minor, paid_on, status)
		values ($1,$2,$3,1,current_date,'confirmed')`, k, g, outsider.ID); pgCode(err) != "42501" {
		t.Errorf("outsider forging a contribution: %v", err)
	}
	if _, err := execAsUser(env, former.ID, `insert into kitty_entries (kitty_id, group_id, user_id, kind, position_delta, cash_delta)
		values ($1,$2,$3,'waiver',5,5)`, k, g, former.ID); pgCode(err) != "42501" {
		t.Errorf("former member forging an entry: %v", err)
	}
	if _, err := execAsUser(env, outsider.ID, `insert into kitties (group_id, created_by, name, currency, holder_user_id, pledge_method)
		values ($1,$2,'x','INR',$2,'equal')`, g, outsider.ID); pgCode(err) != "42501" {
		t.Errorf("outsider creating a kitty: %v", err)
	}
	if _, err := execAsUser(env, member.ID, `insert into kitty_holder_accounts (kitty_id, user_id, account_id) values ($1,$2,$3)`, k, owner.ID, acct); pgCode(err) != "42501" {
		t.Errorf("writing someone else's account choice: %v", err)
	}
	// The ledger stays balanced and history is never deleted or rewritten.
	if _, err := execAsUser(env, owner.ID, `insert into kitty_entries (kitty_id, group_id, user_id, kind, position_delta, cash_delta)
		values ($1,$2,$3,'waiver',5,0)`, k, g, owner.ID); pgCode(err) != "23514" {
		t.Errorf("an unbalanced entry (cash ≠ position + advance) must violate the check: %v", err)
	}
	for _, q := range []string{`delete from kitties where id = $1`, `delete from kitty_contributions where kitty_id = $1`,
		`delete from kitty_entries where kitty_id = $1`, `update kitty_entries set position_delta = 0 where kitty_id = $1`,
		`delete from kitty_events where kitty_id = $1`, `update kitty_events set kind = 'x' where kitty_id = $1`} {
		if _, err := execAsUser(env, owner.ID, q, k); pgCode(err) != "42501" {
			t.Errorf("%s: must be denied, got %v", q, err)
		}
	}
}
