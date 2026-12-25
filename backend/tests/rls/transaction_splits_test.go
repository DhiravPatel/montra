package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// Split lines are as private as their transaction: a stranger reads,
// changes, deletes and adds nothing; a line can only hang off its owner's
// transaction; and the database refuses at commit any write that leaves a
// split inconsistent (lines that do not add up, lines on a transaction
// that is not split, or an amount change under the lines).
func TestTransactionSplitsAreOwnerOnlyAndConsistent(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Split Owner")
	b := env.CreateUser(t, "Split Stranger")
	ctx := context.Background()
	acct, tx, plain, food, home := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Cash','cash','INR',current_date)`,
		acct, a.ID)
	env.ExecWorker(t, `insert into categories (id, user_id, name, kind) values ($1,$2,'Food','expense'), ($3,$2,'Home','expense')`, food, a.ID, home)
	for _, id := range []uuid.UUID{tx, plain} {
		env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone, category_id)
			values ($1,$2,$3,'expense','outflow',300000,'INR',now(),current_date,'Asia/Kolkata',$4)`, id, a.ID, acct, food)
	}
	if err := env.Worker.WithSystemTx(ctx, func(q pgx.Tx) error {
		if _, err := q.Exec(ctx, `insert into transaction_splits (transaction_id, user_id, category_id, amount_minor, position)
			values ($1,$2,$3,200000,0), ($1,$2,$4,100000,1)`, tx, a.ID, food, home); err != nil {
			return err
		}
		_, err := q.Exec(ctx, `update transactions set is_split = true where id = $1`, tx)
		return err
	}); err != nil {
		t.Fatalf("a consistent split was refused: %v", err)
	}

	q := `select count(*) from transaction_splits where user_id = $1`
	if n := countAsUser(t, env, a.ID, q, a.ID); n != 2 {
		t.Fatalf("owner reads %d lines", n)
	}
	if n := countAsUser(t, env, b.ID, q, a.ID); n != 0 {
		t.Fatalf("a stranger reads %d lines", n)
	}
	if n, err := execAsUser(env, b.ID, `update transaction_splits set amount_minor = amount_minor where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("a stranger updated split lines")
	}
	if n, err := execAsUser(env, b.ID, `delete from transaction_splits where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("a stranger deleted split lines")
	}
	for _, owner := range []uuid.UUID{a.ID, b.ID} {
		if _, err := execAsUser(env, b.ID, `insert into transaction_splits (transaction_id, user_id, category_id, amount_minor, position)
			values ($1,$2,$3,1,5)`, tx, owner, food); err == nil {
			t.Fatalf("a stranger added a line to the owner's transaction (user_id %s)", owner)
		}
	}

	// Consistency at commit.
	for name, stmt := range map[string]string{
		"lines that do not add up":     `update transaction_splits set amount_minor = 1 where transaction_id = '` + tx.String() + `' and position = 0`,
		"an amount change under lines": `update transactions set amount_minor = 400000 where id = '` + tx.String() + `'`,
		"lines on a plain transaction": `insert into transaction_splits (transaction_id, user_id, category_id, amount_minor, position)
			values ('` + plain.String() + `','` + a.ID.String() + `','` + food.String() + `',300000,0)`,
		"a single line":          `delete from transaction_splits where transaction_id = '` + tx.String() + `' and position = 1`,
		"unsplitting with lines": `update transactions set is_split = false where id = '` + tx.String() + `'`,
		"a split transfer type":  `update transactions set type = 'refund', direction = 'inflow' where id = '` + tx.String() + `'`,
	} {
		if _, err := execAsUser(env, a.ID, stmt); err == nil {
			t.Fatalf("the database accepted %s", name)
		} else if code := pgCode(err); code != "23514" {
			t.Fatalf("%s: want check_violation, got %s (%v)", name, code, err)
		}
	}

	// Lines go with their transaction.
	env.ExecWorker(t, `delete from transactions where id = $1`, tx)
	if n := countAsUser(t, env, a.ID, q, a.ID); n != 0 {
		t.Fatalf("%d lines outlived their transaction", n)
	}
}
