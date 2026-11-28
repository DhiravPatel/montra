-- Cash-flow Forecast & Safe to Spend (docs/WAVE4_FEATURES.md §1,
-- docs/FEATURES.md §3.49, ADR-069): the projected balance of every account
-- for every day of the next 30, 60 or 90 days, built only from what is
-- already scheduled or planned, with low-balance days and a safe-to-spend
-- figure. The forecast itself is computed on request and never stored;
-- these tables keep only what the person enters and the alert markers.
--
-- 1. forecast_settings: horizon, whether pending transactions count in
--    today's balances (they do by default, as in the tracked balance), and
--    the two opt-in alerts (both off by default).
-- 2. forecast_account_settings: per account, whether it is a spending
--    account (safe to spend), its buffer (the balance the person does not
--    want to go below) and whether it is the default account of its
--    currency for scheduled items that name no account (loan EMIs, card
--    dues, bills without a payment account). Cards and loans never have a
--    row that sets any of these (enforced by the API).
-- 3. forecast_planned_items: a one-off expected income or expense with a
--    date, an amount, an account and a label. It is not a transaction and
--    never changes a balance. status open -> done (optionally linked to
--    the transaction that happened) or removed (kept as history).
-- 4. forecast_low_alerts: the span of each low stretch already announced
--    per account, so "A balance may run low in the coming days" is sent at
--    most once per account per low stretch.
-- 5. forecast_alert_runs: the last local day the daily pass processed each
--    person (R7: once a day).
-- 6. The notifications category 'forecast' is appended to its check
--    constraint in place.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 6. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'forecast')) as v(tbl, con, val)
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
-- 1. Settings
---------------------------------------------------------------------------
create table if not exists forecast_settings (
  user_id                 uuid primary key references users(id) on delete cascade,
  horizon_days            smallint not null default 30 check (horizon_days in (30, 60, 90)),
  include_pending         boolean not null default true,
  alert_low_balance       boolean not null default false,
  alert_planned_overdue   boolean not null default false,
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now()
);
comment on table forecast_settings is
  'Cash-flow Forecast settings (private). A row exists once the person saves their settings: from then on their spending accounts are the ones chosen in forecast_account_settings (before, the everyday account types are used). Both alerts are opt-in.';
comment on column forecast_settings.horizon_days is 'How many days after today the forecast shows: 30, 60 or 90.';
comment on column forecast_settings.include_pending is 'Today''s balances are the tracked balances, which include pending transactions (the default); false takes the pending transactions out.';
comment on column forecast_settings.alert_low_balance is 'Opt-in "A balance may run low in the coming days." (at most once per account per low stretch).';
comment on column forecast_settings.alert_planned_overdue is 'Opt-in "A planned item''s date has passed." (once per item).';

drop trigger if exists touch_updated_at on forecast_settings;
create trigger touch_updated_at before update on forecast_settings for each row execute function montra.touch_updated_at();

alter table forecast_settings enable row level security;
drop policy if exists worker_all on forecast_settings;
create policy worker_all on forecast_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on forecast_settings;
create policy app_owner_read on forecast_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on forecast_settings;
create policy app_owner_insert on forecast_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on forecast_settings;
create policy app_owner_update on forecast_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on forecast_settings from montra_app;

---------------------------------------------------------------------------
-- 2. Per-account options
---------------------------------------------------------------------------
create table if not exists forecast_account_settings (
  account_id              uuid primary key references financial_accounts(id) on delete cascade,
  user_id                 uuid not null references users(id) on delete cascade,
  is_spending             boolean not null default false,
  buffer_minor            bigint not null default 0 check (buffer_minor >= 0 and buffer_minor <= 1000000000000000),
  default_for_unassigned  boolean not null default false,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now()
);
comment on table forecast_account_settings is
  'Cash-flow Forecast options of one account (private). is_spending: counts towards safe to spend. buffer_minor: the balance the person does not want to go below, in the account''s currency (a day under it is a low day). default_for_unassigned: scheduled items that name no account are taken from this account (one per currency, enforced by the API). Saving the settings replaces the person''s rows.';
create index if not exists forecast_account_settings_user_idx on forecast_account_settings (user_id);

drop trigger if exists touch_updated_at on forecast_account_settings;
create trigger touch_updated_at before update on forecast_account_settings for each row execute function montra.touch_updated_at();

alter table forecast_account_settings enable row level security;
drop policy if exists worker_all on forecast_account_settings;
create policy worker_all on forecast_account_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on forecast_account_settings;
create policy app_owner_read on forecast_account_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on forecast_account_settings;
create policy app_owner_insert on forecast_account_settings for insert to montra_app with check (
  user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id()));
drop policy if exists app_owner_update on forecast_account_settings;
create policy app_owner_update on forecast_account_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (
  user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id()));
-- Saving the settings replaces the person's rows.
drop policy if exists app_owner_delete on forecast_account_settings;
create policy app_owner_delete on forecast_account_settings for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Planned items
---------------------------------------------------------------------------
create table if not exists forecast_planned_items (
  id                    uuid primary key default gen_random_uuid(),
  user_id               uuid not null references users(id) on delete cascade,
  account_id            uuid not null references financial_accounts(id) on delete cascade,
  direction             text not null check (direction in ('income','expense')),
  label                 text not null check (char_length(label) between 1 and 80),
  amount_minor          bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency              text not null references currencies(code),
  planned_on            date not null,
  notes                 text check (char_length(notes) between 1 and 500),
  status                text not null default 'open' check (status in ('open','done','removed')),
  transaction_id        uuid references transactions(id) on delete set null,
  done_at               timestamptz,
  removed_at            timestamptz,
  overdue_notified_at   timestamptz,
  version               integer not null default 1,
  created_at            timestamptz not null default now(),
  updated_at            timestamptz not null default now(),
  constraint forecast_planned_items_done check ((status = 'done') = (done_at is not null)),
  constraint forecast_planned_items_removed check ((status = 'removed') = (removed_at is not null)),
  constraint forecast_planned_items_link check (transaction_id is null or status = 'done')
);
comment on table forecast_planned_items is
  'Cash-flow Forecast planned items (private): a one-off expected income or expense added by hand. Not a transaction: it never changes a balance. status: open (in the forecast on planned_on, or today once that date has passed: "did this happen?"), done (out of the forecast; transaction_id optionally names the transaction that happened), removed (kept as history, hidden from the lists). amount_minor is in currency, the account''s currency.';
comment on column forecast_planned_items.overdue_notified_at is 'When the opt-in "A planned item''s date has passed." notice was sent (once per item).';
create index if not exists forecast_planned_items_user_idx on forecast_planned_items (user_id, status, planned_on);
create index if not exists forecast_planned_items_account_idx on forecast_planned_items (account_id);
create unique index if not exists forecast_planned_items_transaction_key on forecast_planned_items (transaction_id) where transaction_id is not null;

drop trigger if exists touch_updated_at on forecast_planned_items;
create trigger touch_updated_at before update on forecast_planned_items for each row execute function montra.touch_updated_at();

alter table forecast_planned_items enable row level security;
drop policy if exists worker_all on forecast_planned_items;
create policy worker_all on forecast_planned_items for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on forecast_planned_items;
create policy app_owner_read on forecast_planned_items for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on forecast_planned_items;
create policy app_owner_insert on forecast_planned_items for insert to montra_app with check (
  user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id()));
drop policy if exists app_owner_update on forecast_planned_items;
create policy app_owner_update on forecast_planned_items for update to montra_app
  using (user_id = montra.current_user_id()) with check (
  user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id())
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
-- Removing an item keeps it as history (status removed).
revoke delete on forecast_planned_items from montra_app;

---------------------------------------------------------------------------
-- 4. Low stretches already announced
---------------------------------------------------------------------------
create table if not exists forecast_low_alerts (
  id              uuid primary key default gen_random_uuid(),
  user_id         uuid not null references users(id) on delete cascade,
  account_id      uuid not null references financial_accounts(id) on delete cascade,
  stretch_start   date not null,
  stretch_end     date not null,
  notified_at     timestamptz not null default now(),
  seen_at         timestamptz not null default now(),
  constraint forecast_low_alerts_span check (stretch_end >= stretch_start)
);
comment on table forecast_low_alerts is
  'Cash-flow Forecast low stretches already announced (written by the worker). A stretch that overlaps or touches a stored span is the same stretch: the span is widened (seen_at) and no new notice is sent, so each account gets at most one notice per low stretch. Rows whose stretch ended more than 180 days ago are removed.';
create index if not exists forecast_low_alerts_account_idx on forecast_low_alerts (user_id, account_id, stretch_start);

alter table forecast_low_alerts enable row level security;
drop policy if exists worker_all on forecast_low_alerts;
create policy worker_all on forecast_low_alerts for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on forecast_low_alerts;
create policy app_owner_read on forecast_low_alerts for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on forecast_low_alerts from montra_app;

---------------------------------------------------------------------------
-- 5. Daily run marker
---------------------------------------------------------------------------
create table if not exists forecast_alert_runs (
  user_id     uuid primary key references users(id) on delete cascade,
  run_date    date not null,
  ran_at      timestamptz not null default now()
);
comment on table forecast_alert_runs is
  'The person''s local date the daily forecast alert pass last processed (written by the worker), so the pass runs once per person per local day.';

alter table forecast_alert_runs enable row level security;
drop policy if exists worker_all on forecast_alert_runs;
create policy worker_all on forecast_alert_runs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on forecast_alert_runs;
create policy app_owner_read on forecast_alert_runs for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on forecast_alert_runs from montra_app;
