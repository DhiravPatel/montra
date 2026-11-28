-- Credit Card Manager (docs/WAVE3_FEATURES.md §2, docs/FEATURES.md §3.44,
-- ADR-061): billing cycles, recorded statements versus Montra's cycle
-- totals, payment status, utilization, card fees and card EMIs, built on
-- the existing credit-card liability accounts (financial_accounts with
-- account_type 'credit_card', statement_day, payment_due_day and
-- credit_limit_minor). There is no second card entity: every table here is
-- keyed by the account. Card numbers are never stored (the account keeps
-- at most the last 4 digits as a label).
--
-- 1. credit_cards: the cards a person manages here (fair use: 30 not
--    archived), with the APR (parts per million of 1), the minimum-due rule
--    (basis points with a floor; used only by the debt-free planner, never
--    to estimate a statement's minimum due) and reminder preferences.
-- 2. card_statements: a statement as recorded from the bank (amount,
--    minimum due, due date, optional reward points) for one cycle, with its
--    current revision. Voided ones are kept.
-- 3. card_statement_revisions: every recorded, edited and voided version
--    of a statement (append-only history).
-- 4. card_fees: transactions on the card tagged as finance charges, late
--    fees, GST, annual fees or other fees (the cycle follows from the
--    transaction's date). Removing a tag keeps the row (removed_at).
-- 5. card_emis: a purchase turned into a card EMI: the one loan (Loans &
--    EMI Planner) created for it. One per transaction. Never changes a
--    balance.
-- 6. card_reminders: durable sent-markers so each reminder (due in 3 days,
--    statement ready to record, overdue) fires once per cycle.
-- 7. Shared check constraints are extended in place: notifications
--    category 'cards' and search scope 'cards'.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 7. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'cards'),
    ('montra.search_history', 'search_history_scope_check', 'cards')) as v(tbl, con, val)
  loop
    select pg_get_constraintdef(c.oid) into def from pg_constraint c
    where c.conrelid = t.tbl::regclass and c.conname = t.con;
    if def is null then
      raise exception 'constraint % on % not found', t.con, t.tbl;
    end if;
    if position(quote_literal(t.val) in def) = 0 then
      if (length(def) - length(replace(def, ']', ''))) <> 1 then
        raise exception 'unexpected definition of %: %', t.con, def;
      end if;
      execute format('alter table %s drop constraint %I', t.tbl, t.con);
      execute format('alter table %s add constraint %I %s', t.tbl, t.con,
        replace(def, ']', ', ' || quote_literal(t.val) || '::text]'));
    end if;
  end loop;
end $$;

---------------------------------------------------------------------------
-- 1. Cards
---------------------------------------------------------------------------
create table if not exists credit_cards (
  account_id           uuid primary key references financial_accounts(id) on delete cascade,
  user_id              uuid not null references users(id) on delete cascade,
  apr_ppm              integer check (apr_ppm between 0 and 999999),
  min_due_percent_bp   integer check (min_due_percent_bp between 0 and 10000),
  min_due_floor_minor  bigint check (min_due_floor_minor >= 0 and min_due_floor_minor <= 1000000000000000),
  remind_due           boolean not null default true,
  remind_statement     boolean not null default true,
  remind_overdue       boolean not null default true,
  archived_at          timestamptz,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint credit_cards_account_user_key unique (account_id, user_id),
  constraint credit_cards_min_due_rule check ((min_due_percent_bp is null) = (min_due_floor_minor is null))
);
comment on table credit_cards is
  'Credit Card Manager: a credit-card account (financial_accounts, account_type credit_card) managed here, keyed by the account. apr_ppm is the APR in parts per million of 1 (42 % = 420000); the minimum-due rule (min_due_percent_bp of the balance in basis points, at least min_due_floor_minor) feeds the debt-free planner only and never estimates a statement''s minimum due. archived_at: no longer managed (history kept, not counted toward the 30-card cap).';

create index if not exists credit_cards_user_idx on credit_cards (user_id, created_at);

drop trigger if exists touch_updated_at on credit_cards;
create trigger touch_updated_at before update on credit_cards for each row execute function montra.touch_updated_at();

alter table credit_cards enable row level security;
drop policy if exists worker_all on credit_cards;
create policy worker_all on credit_cards for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on credit_cards;
create policy app_owner_read on credit_cards for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on credit_cards;
create policy app_owner_insert on credit_cards for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id() and a.account_type = 'credit_card'));
drop policy if exists app_owner_update on credit_cards;
create policy app_owner_update on credit_cards for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on credit_cards from montra_app;

---------------------------------------------------------------------------
-- 2. Statements and 3. their revisions
---------------------------------------------------------------------------
create table if not exists card_statements (
  id                      uuid primary key default gen_random_uuid(),
  account_id              uuid not null,
  user_id                 uuid not null references users(id) on delete cascade,
  cycle_start             date not null,
  statement_date          date not null,
  statement_amount_minor  bigint not null check (statement_amount_minor >= 0 and statement_amount_minor <= 1000000000000000),
  minimum_due_minor       bigint not null check (minimum_due_minor >= 0),
  due_date                date not null,
  reward_points           bigint check (reward_points >= 0 and reward_points <= 1000000000),
  revision                integer not null default 1 check (revision >= 1),
  voided_at               timestamptz,
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  constraint card_statements_card_fk foreign key (account_id, user_id) references credit_cards (account_id, user_id) on delete cascade,
  constraint card_statements_id_user_key unique (id, user_id),
  constraint card_statements_cycle check (cycle_start <= statement_date),
  constraint card_statements_due check (due_date > statement_date and due_date <= statement_date + 90),
  constraint card_statements_minimum check (minimum_due_minor <= statement_amount_minor)
);
comment on table card_statements is
  'Credit Card Manager: a statement as recorded from the bank for the cycle cycle_start..statement_date (current values; revision counts the versions in card_statement_revisions). One live (not voided) statement per card and statement date.';

create unique index if not exists card_statements_live_key on card_statements (account_id, statement_date) where voided_at is null;
create index if not exists card_statements_user_idx on card_statements (user_id, statement_date desc);

drop trigger if exists touch_updated_at on card_statements;
create trigger touch_updated_at before update on card_statements for each row execute function montra.touch_updated_at();

alter table card_statements enable row level security;
drop policy if exists worker_all on card_statements;
create policy worker_all on card_statements for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on card_statements;
create policy app_owner_read on card_statements for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on card_statements;
create policy app_owner_insert on card_statements for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on card_statements;
create policy app_owner_update on card_statements for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on card_statements from montra_app;

create table if not exists card_statement_revisions (
  id                      bigint generated always as identity primary key,
  statement_id            uuid not null,
  user_id                 uuid not null references users(id) on delete cascade,
  revision                integer not null check (revision >= 1),
  change                  text not null check (change in ('recorded','edited','voided')),
  statement_amount_minor  bigint not null,
  minimum_due_minor       bigint not null,
  due_date                date not null,
  reward_points           bigint,
  created_at              timestamptz not null default now(),
  constraint card_statement_revisions_statement_fk foreign key (statement_id, user_id) references card_statements (id, user_id) on delete cascade,
  constraint card_statement_revisions_once unique (statement_id, revision)
);
comment on table card_statement_revisions is
  'Credit Card Manager: append-only history of a recorded statement (recorded, every edit and a void, with the values at that revision).';

alter table card_statement_revisions enable row level security;
drop policy if exists worker_all on card_statement_revisions;
create policy worker_all on card_statement_revisions for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on card_statement_revisions;
create policy app_owner_read on card_statement_revisions for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on card_statement_revisions;
create policy app_owner_insert on card_statement_revisions for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on card_statement_revisions from montra_app;

---------------------------------------------------------------------------
-- 4. Fees
---------------------------------------------------------------------------
create table if not exists card_fees (
  id              uuid primary key default gen_random_uuid(),
  account_id      uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  transaction_id  uuid not null references transactions(id) on delete cascade,
  kind            text not null check (kind in ('finance_charge','late_fee','gst','annual_fee','other')),
  removed_at      timestamptz,
  created_at      timestamptz not null default now(),
  constraint card_fees_card_fk foreign key (account_id, user_id) references credit_cards (account_id, user_id) on delete cascade
);
comment on table card_fees is
  'Credit Card Manager: a transaction on the card tagged as a card fee (finance charges, late fee, GST, annual fee, other). Its cycle follows from the transaction''s date. Removing the tag keeps the row (removed_at); the transaction is untouched.';

create unique index if not exists card_fees_live_key on card_fees (transaction_id) where removed_at is null;
create index if not exists card_fees_account_idx on card_fees (account_id) where removed_at is null;

alter table card_fees enable row level security;
drop policy if exists worker_all on card_fees;
create policy worker_all on card_fees for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on card_fees;
create policy app_owner_read on card_fees for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on card_fees;
create policy app_owner_insert on card_fees for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on card_fees;
create policy app_owner_update on card_fees for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on card_fees from montra_app;

---------------------------------------------------------------------------
-- 5. Card EMIs
---------------------------------------------------------------------------
create table if not exists card_emis (
  id              uuid primary key default gen_random_uuid(),
  account_id      uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  transaction_id  uuid not null references transactions(id) on delete cascade,
  loan_id         uuid references loans(id) on delete set null,
  kind            text not null check (kind in ('no_cost','standard')),
  tenure_months   smallint not null check (tenure_months between 1 and 120),
  created_at      timestamptz not null default now(),
  constraint card_emis_card_fk foreign key (account_id, user_id) references credit_cards (account_id, user_id) on delete cascade,
  constraint card_emis_transaction_key unique (transaction_id)
);
comment on table card_emis is
  'Credit Card Manager: a card purchase turned into a card EMI, and the one Loans & EMI Planner loan created for it in the same transaction. One per transaction; balances never change.';

create index if not exists card_emis_account_idx on card_emis (account_id, created_at desc);

alter table card_emis enable row level security;
drop policy if exists worker_all on card_emis;
create policy worker_all on card_emis for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on card_emis;
create policy app_owner_read on card_emis for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on card_emis;
create policy app_owner_insert on card_emis for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on card_emis from montra_app;

---------------------------------------------------------------------------
-- 6. Reminder markers
---------------------------------------------------------------------------
create table if not exists card_reminders (
  id              bigint generated always as identity primary key,
  account_id      uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  kind            text not null check (kind in ('due_soon','statement_ready','overdue')),
  statement_date  date not null,
  sent_at         timestamptz not null default now(),
  constraint card_reminders_card_fk foreign key (account_id, user_id) references credit_cards (account_id, user_id) on delete cascade,
  constraint card_reminders_once unique (account_id, kind, statement_date)
);
comment on table card_reminders is
  'Credit Card Manager: durable sent-markers (payment due in 3 days, statement ready to record, payment overdue) so each reminder fires once per cycle (statement_date).';

alter table card_reminders enable row level security;
drop policy if exists worker_all on card_reminders;
create policy worker_all on card_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on card_reminders;
create policy app_owner_read on card_reminders for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on card_reminders from montra_app;
