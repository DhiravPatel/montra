-- Household Help and Daily Hisaab (docs/FEATURES.md §3.56): attendance and
-- salary for a maid, cook or driver (leave, advances, festival bonus and the
-- month-end amount with the sum shown), and the same daily log for milk,
-- newspaper, tiffin and water cans (quantity × rate, with skipped days).
--
-- 1. hisaab_items: one helper or supply. work_days is a weekday mask
--    (bit 0 = Monday … bit 6 = Sunday); start_on and end_on bound the
--    days that count.
-- 2. hisaab_rates: the salary, day rate or price per unit in force from a
--    date (a raise or a new milk price starts a new row; history is kept).
-- 3. hisaab_days: exceptions only. A working or delivery day with no row
--    counts as present (or delivered at the usual quantity).
-- 4. hisaab_entries: money: advances given, bonuses and deductions for a
--    month, and payments for a month (with the part of an advance
--    adjusted against it). A payment or advance may link one of the
--    person's own transactions (at most one entry per transaction).
--
-- The month amount is computed by the API (internal/domain/hisaabcalc);
-- nothing derived is stored. Private records: owner-only RLS (anyone else
-- reads nothing, so the API answers 404); deleted with the account and
-- included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Items
---------------------------------------------------------------------------
create table if not exists hisaab_items (
  id                     uuid primary key default gen_random_uuid(),
  user_id                uuid not null references users(id) on delete cascade,
  kind                   text not null check (kind in ('helper','supply')),
  role                   text not null,
  label                  text not null check (char_length(label) between 1 and 80),
  currency               text not null check (currency ~ '^[A-Z]{3}$'),
  pay_basis              text not null,
  unit                   text check (unit in ('litre','packet','piece','can','meal','kg','other')),
  default_qty_centi      bigint check (default_qty_centi > 0 and default_qty_centi <= 100000),
  work_days              smallint not null check (work_days between 1 and 127),
  paid_leaves_per_month  integer not null default 0 check (paid_leaves_per_month between 0 and 31),
  deduct_absences        boolean not null default false,
  start_on               date not null,
  end_on                 date,
  notes                  text check (char_length(notes) between 1 and 500),
  archived_at            timestamptz,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint hisaab_items_id_user_key unique (id, user_id),
  constraint hisaab_items_dates check (end_on is null or end_on >= start_on),
  constraint hisaab_items_role check (
    (kind = 'helper' and role in ('maid','cook','driver','nanny','cleaner','gardener','security','elder_care','other')) or
    (kind = 'supply' and role in ('milk','newspaper','tiffin','water','flowers','laundry','other'))),
  constraint hisaab_items_basis check (
    (kind = 'helper' and pay_basis in ('monthly','per_day')) or (kind = 'supply' and pay_basis = 'per_unit')),
  constraint hisaab_items_supply check (
    (kind = 'supply') = (unit is not null) and (kind = 'supply') = (default_qty_centi is not null))
);
comment on table hisaab_items is
  'Household Help and Daily Hisaab (private): a helper (maid, cook, driver…; paid monthly or per day) or a daily supply (milk, newspaper, tiffin, water…; quantity × rate). work_days is a weekday mask (bit 0 = Monday … bit 6 = Sunday). A monthly salary is prorated over the month''s working days; with deduct_absences, absences beyond paid_leaves_per_month are deducted. default_qty_centi is a supply''s usual daily quantity in hundredths. start_on and end_on bound the days that count; archived_at hides an item without deleting it. The label is the person''s own name for the helper or supply.';
create index if not exists hisaab_items_user_idx on hisaab_items (user_id, label) where archived_at is null;

drop trigger if exists touch_updated_at on hisaab_items;
create trigger touch_updated_at before update on hisaab_items for each row execute function montra.touch_updated_at();

alter table hisaab_items enable row level security;
drop policy if exists worker_all on hisaab_items;
create policy worker_all on hisaab_items for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on hisaab_items;
create policy app_owner_read on hisaab_items for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on hisaab_items;
create policy app_owner_insert on hisaab_items for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on hisaab_items;
create policy app_owner_update on hisaab_items for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on hisaab_items;
create policy app_owner_delete on hisaab_items for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 2. Rates
---------------------------------------------------------------------------
create table if not exists hisaab_rates (
  id              uuid primary key default gen_random_uuid(),
  item_id         uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  effective_from  date not null,
  amount_minor    bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000),
  created_at      timestamptz not null default now(),
  constraint hisaab_rates_item_fk foreign key (item_id, user_id) references hisaab_items (id, user_id) on delete cascade,
  constraint hisaab_rates_item_date_key unique (item_id, effective_from)
);
comment on table hisaab_rates is
  'Hisaab rates (private): the monthly salary, day rate or price per unit of an item in force from effective_from until the next row. A day before every row uses the earliest. An item always keeps at least one.';
create index if not exists hisaab_rates_user_idx on hisaab_rates (user_id);

alter table hisaab_rates enable row level security;
drop policy if exists worker_all on hisaab_rates;
create policy worker_all on hisaab_rates for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on hisaab_rates;
create policy app_owner_read on hisaab_rates for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on hisaab_rates;
create policy app_owner_insert on hisaab_rates for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on hisaab_rates;
create policy app_owner_update on hisaab_rates for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on hisaab_rates;
create policy app_owner_delete on hisaab_rates for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Day marks (exceptions only)
---------------------------------------------------------------------------
create table if not exists hisaab_days (
  item_id     uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  day         date not null,
  status      text not null check (status in ('present','absent','half_day','paid_leave','delivered','skipped')),
  qty_centi   bigint check (qty_centi > 0 and qty_centi <= 100000),
  updated_at  timestamptz not null default now(),
  primary key (item_id, day),
  constraint hisaab_days_item_fk foreign key (item_id, user_id) references hisaab_items (id, user_id) on delete cascade,
  constraint hisaab_days_qty check ((status = 'delivered') = (qty_centi is not null))
);
comment on table hisaab_days is
  'Hisaab day marks (private): only days that differ from the usual. A helper''s working day with no row is present and an off day is off; present or half_day on an off day is an extra day. A supply''s delivery day with no row is delivered at the usual quantity; delivered carries the quantity in hundredths (qty_centi), skipped none.';
create index if not exists hisaab_days_user_idx on hisaab_days (user_id, day);

alter table hisaab_days enable row level security;
drop policy if exists worker_all on hisaab_days;
create policy worker_all on hisaab_days for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on hisaab_days;
create policy app_owner_read on hisaab_days for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on hisaab_days;
create policy app_owner_insert on hisaab_days for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on hisaab_days;
create policy app_owner_update on hisaab_days for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on hisaab_days;
create policy app_owner_delete on hisaab_days for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 4. Money entries
---------------------------------------------------------------------------
create table if not exists hisaab_entries (
  id                       uuid primary key default gen_random_uuid(),
  item_id                  uuid not null,
  user_id                  uuid not null references users(id) on delete cascade,
  kind                     text not null check (kind in ('advance','bonus','deduction','payment')),
  month                    date not null check (extract(day from month) = 1),
  on_date                  date not null,
  amount_minor             bigint not null check (amount_minor >= 0 and amount_minor <= 1000000000000),
  advance_recovered_minor  bigint not null default 0 check (advance_recovered_minor >= 0 and advance_recovered_minor <= 1000000000000),
  note                     text check (char_length(note) between 1 and 200),
  transaction_id           uuid references transactions(id) on delete set null,
  created_at               timestamptz not null default now(),
  constraint hisaab_entries_item_fk foreign key (item_id, user_id) references hisaab_items (id, user_id) on delete cascade,
  constraint hisaab_entries_recovered check (kind = 'payment' or advance_recovered_minor = 0),
  constraint hisaab_entries_amount check (amount_minor > 0 or (kind = 'payment' and advance_recovered_minor > 0)),
  constraint hisaab_entries_transaction check (transaction_id is null or kind in ('advance','payment'))
);
comment on table hisaab_entries is
  'Hisaab money entries (private, never edited: delete and add again). advance: money given ahead, recovered later by payments (advance_recovered_minor); bonus and deduction: added to or taken from a month; payment: paid for a month. month is the first day of the month the entry counts for; on_date the day it happened. transaction_id optionally links one of the person''s own transactions (the expense that paid it); the entry keeps its own amount and a transaction pays at most one entry.';
create index if not exists hisaab_entries_item_idx on hisaab_entries (item_id, month, on_date);
create index if not exists hisaab_entries_user_idx on hisaab_entries (user_id);
create unique index if not exists hisaab_entries_transaction_key on hisaab_entries (transaction_id) where transaction_id is not null;

alter table hisaab_entries enable row level security;
drop policy if exists worker_all on hisaab_entries;
create policy worker_all on hisaab_entries for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on hisaab_entries;
create policy app_owner_read on hisaab_entries for select to montra_app using (user_id = montra.current_user_id());
-- An entry can only point at the person's own transaction.
drop policy if exists app_owner_insert on hisaab_entries;
create policy app_owner_insert on hisaab_entries for insert to montra_app with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_delete on hisaab_entries;
create policy app_owner_delete on hisaab_entries for delete to montra_app using (user_id = montra.current_user_id());
