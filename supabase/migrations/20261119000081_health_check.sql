-- Money Health Check (docs/WAVE4_FEATURES.md §5, docs/FEATURES.md §3.53,
-- ADR-073): a transparent checklist of measures computed from the
-- person's own records, each with its formula, its band against
-- thresholds the person can change, and a history from snapshots. The
-- measures themselves are computed on request; these tables keep only
-- the person's choices and the immutable snapshots.
--
-- 1. The notifications category 'health_check' is appended to its check
--    constraint in place ("Your monthly health check is ready.", opt-in).
-- 2. health_check_settings: the person's changes to the rules of thumb
--    (thresholds, jsonb of overrides only), whether liquid accounts are
--    chosen or the default (active cash, bank, savings and wallet
--    accounts), hidden measures and the opt-in monthly notice. Versioned.
-- 3. health_check_liquid_accounts: the accounts chosen as liquid (only
--    used while liquid_source = 'chosen').
-- 4. health_check_essential_categories: the spending categories chosen as
--    essential (none by default: the Cushion then asks the person to
--    choose instead of guessing).
-- 5. health_check_activity: when the person first and last opened the
--    health check. Opening it once is the opt-in to monthly snapshots.
-- 6. health_check_snapshots: one immutable snapshot per person per month
--    (kind monthly, saved by the worker from the 1st in the person's time
--    zone) and at most one per local day on demand (kind manual). A
--    snapshot stores the figures, bands, thresholds, formulas, aggregate
--    inputs and periods of every measure, never the records behind them.
--    Rows can never be updated (trigger); they go only with the account.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'health_check')) as v(tbl, con, val)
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
-- 2. Settings
---------------------------------------------------------------------------
create table if not exists health_check_settings (
  user_id          uuid primary key references users(id) on delete cascade,
  thresholds       jsonb not null default '{}'::jsonb check (jsonb_typeof(thresholds) = 'object'),
  liquid_source    text not null default 'default' check (liquid_source in ('default','chosen')),
  hidden_measures  text[] not null default '{}' check (hidden_measures <@ array['cushion','savings_rate','debt_load',
                     'card_utilization','budgets_kept','bills_on_time','cover_on_record','records_up_to_date']::text[]),
  notify_monthly   boolean not null default false,
  version          integer not null default 1,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now()
);
comment on table health_check_settings is
  'Money Health Check settings (private). A row exists once the person saves: thresholds holds only the measures they changed (the rest use the rules of thumb), liquid_source says whether their chosen liquid accounts or the default account types count, hidden_measures are left out of the headline, notify_monthly opts in to "Your monthly health check is ready.". Changing a threshold changes only the band.';
comment on column health_check_settings.thresholds is 'Overrides only: {"ratios": {"<measure>": {"good": n, "attention": n}}, "cover_on_record": ["health","life"], "records_up_to_date": {"good_days": n, "good_uncategorized_bp": n, "attention_days": n}}. Ratios are basis points; the cushion is hundredths of a month. Validated by the API (internal/domain/healthcalc).';

drop trigger if exists touch_updated_at on health_check_settings;
create trigger touch_updated_at before update on health_check_settings for each row execute function montra.touch_updated_at();

alter table health_check_settings enable row level security;
drop policy if exists worker_all on health_check_settings;
create policy worker_all on health_check_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on health_check_settings;
create policy app_owner_read on health_check_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on health_check_settings;
create policy app_owner_insert on health_check_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on health_check_settings;
create policy app_owner_update on health_check_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on health_check_settings from montra_app;

---------------------------------------------------------------------------
-- 3. Liquid accounts
---------------------------------------------------------------------------
create table if not exists health_check_liquid_accounts (
  account_id   uuid primary key references financial_accounts(id) on delete cascade,
  user_id      uuid not null references users(id) on delete cascade,
  created_at   timestamptz not null default now()
);
comment on table health_check_liquid_accounts is
  'Accounts the person chose as liquid for the Cushion (private; used while health_check_settings.liquid_source = ''chosen''). Cards and loans are never liquid (enforced by the API). Saving the settings replaces the person''s rows.';
create index if not exists health_check_liquid_accounts_user_idx on health_check_liquid_accounts (user_id);

alter table health_check_liquid_accounts enable row level security;
drop policy if exists worker_all on health_check_liquid_accounts;
create policy worker_all on health_check_liquid_accounts for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on health_check_liquid_accounts;
create policy app_owner_read on health_check_liquid_accounts for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on health_check_liquid_accounts;
create policy app_owner_insert on health_check_liquid_accounts for insert to montra_app with check (
  user_id = montra.current_user_id()
  and exists (select 1 from financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id() and not a.is_liability));
drop policy if exists app_owner_delete on health_check_liquid_accounts;
create policy app_owner_delete on health_check_liquid_accounts for delete to montra_app using (user_id = montra.current_user_id());
revoke update on health_check_liquid_accounts from montra_app;

---------------------------------------------------------------------------
-- 4. Essential categories
---------------------------------------------------------------------------
create table if not exists health_check_essential_categories (
  user_id      uuid not null references users(id) on delete cascade,
  category_id  uuid not null references categories(id) on delete cascade,
  created_at   timestamptz not null default now(),
  primary key (user_id, category_id)
);
comment on table health_check_essential_categories is
  'Spending categories the person chose as essential for the Cushion (private; a parent includes its subcategories). None by default: the Cushion then says "choose essential categories" instead of guessing. Saving the settings replaces the person''s rows.';
create index if not exists health_check_essential_categories_category_idx on health_check_essential_categories (category_id);

alter table health_check_essential_categories enable row level security;
drop policy if exists worker_all on health_check_essential_categories;
create policy worker_all on health_check_essential_categories for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on health_check_essential_categories;
create policy app_owner_read on health_check_essential_categories for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on health_check_essential_categories;
create policy app_owner_insert on health_check_essential_categories for insert to montra_app with check (
  user_id = montra.current_user_id()
  and exists (select 1 from categories c where c.id = category_id and c.user_id = montra.current_user_id()));
drop policy if exists app_owner_delete on health_check_essential_categories;
create policy app_owner_delete on health_check_essential_categories for delete to montra_app using (user_id = montra.current_user_id());
revoke update on health_check_essential_categories from montra_app;

---------------------------------------------------------------------------
-- 5. Opened at least once (the opt-in to monthly snapshots)
---------------------------------------------------------------------------
create table if not exists health_check_activity (
  user_id          uuid primary key references users(id) on delete cascade,
  first_opened_at  timestamptz not null default now(),
  last_opened_at   timestamptz not null default now()
);
comment on table health_check_activity is
  'When the person first and last opened the Money Health Check (private). A monthly snapshot is saved for people who opened it before the month began (ADR-073); nobody who never opened it gets snapshots.';

alter table health_check_activity enable row level security;
drop policy if exists worker_all on health_check_activity;
create policy worker_all on health_check_activity for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on health_check_activity;
create policy app_owner_read on health_check_activity for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on health_check_activity;
create policy app_owner_insert on health_check_activity for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on health_check_activity;
create policy app_owner_update on health_check_activity for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on health_check_activity from montra_app;

---------------------------------------------------------------------------
-- 6. Snapshots (immutable)
---------------------------------------------------------------------------
create table if not exists health_check_snapshots (
  id                uuid primary key default gen_random_uuid(),
  user_id           uuid not null references users(id) on delete cascade,
  kind              text not null check (kind in ('monthly','manual')),
  taken_on          date not null,
  period_month      date,
  base_currency     text not null references currencies(code),
  settings_version  integer not null default 0 check (settings_version >= 0),
  good_count        smallint not null check (good_count between 0 and 8),
  shown_count       smallint not null check (shown_count between 0 and 8 and shown_count >= good_count),
  headline          jsonb not null check (jsonb_typeof(headline) = 'object'),
  measures          jsonb not null check (jsonb_typeof(measures) = 'array'),
  created_at        timestamptz not null default now(),
  constraint health_check_snapshots_month check ((kind = 'monthly') = (period_month is not null)
    and (period_month is null or extract(day from period_month) = 1))
);
comment on table health_check_snapshots is
  'Money Health Check snapshots (private, immutable). kind monthly: saved by the worker for the person''s local month (period_month, the 1st) on or after the 1st; kind manual: saved by the person, at most one per local day (taken_on). measures stores each measure''s figures, band, thresholds, formula, aggregate inputs and period, never the records behind them. Exported and deleted with the account.';
create unique index if not exists health_check_snapshots_monthly_key on health_check_snapshots (user_id, period_month) where kind = 'monthly';
create unique index if not exists health_check_snapshots_manual_day_key on health_check_snapshots (user_id, taken_on) where kind = 'manual';
create index if not exists health_check_snapshots_user_idx on health_check_snapshots (user_id, taken_on desc, created_at desc);

-- Snapshots never change once saved.
create or replace function montra.health_check_snapshots_immutable() returns trigger language plpgsql as $$
begin
  raise exception 'health check snapshots are immutable';
end $$;
drop trigger if exists health_check_snapshots_immutable on health_check_snapshots;
create trigger health_check_snapshots_immutable before update on health_check_snapshots
  for each row execute function montra.health_check_snapshots_immutable();

alter table health_check_snapshots enable row level security;
drop policy if exists worker_all on health_check_snapshots;
create policy worker_all on health_check_snapshots for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on health_check_snapshots;
create policy app_owner_read on health_check_snapshots for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on health_check_snapshots;
create policy app_owner_insert on health_check_snapshots for insert to montra_app with check (
  user_id = montra.current_user_id() and kind = 'manual');
revoke update, delete on health_check_snapshots from montra_app;
