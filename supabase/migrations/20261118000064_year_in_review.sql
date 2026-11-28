-- Year in Review (docs/WAVE3_FEATURES.md §8, docs/FEATURES.md §3.48,
-- ADR-065): a deterministic monthly and yearly money recap. Every figure is
-- derived on request from the person's own records by the Analytics code
-- paths (and the Loans, Investments, Reimbursement Claims, Think Twice,
-- Subscriptions, Goals and Groups read functions), so nothing here stores a
-- figure. The share card is rendered on the device and never uploaded.
--
-- 1. Shared check constraint extended in place: notifications category
--    'year_in_review' ("Your year in review is ready." on 1 January, and
--    the opt-in monthly "Your monthly recap is ready.").
-- 2. year_review_settings: the yearly notification (on unless turned off),
--    the monthly notification (off unless turned on) and whether the
--    dashboard card stays visible outside 1 December–31 January. A row is
--    created on the person's first settings save; no row = the defaults.
-- 3. year_review_notifications: the durable sent-marker that makes each
--    recap notification fire once per person and period (period keys
--    '2026' for a calendar year, '2026-10' for a month).
--
-- Private records: owner-only RLS (anyone else reads nothing); deleted with
-- the account and included in the data export.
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
    ('montra.notifications', 'notifications_category_check', 'year_in_review')) as v(tbl, con, val)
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
create table if not exists year_review_settings (
  user_id              uuid primary key references users(id) on delete cascade,
  yearly_notification  boolean not null default true,
  monthly_notification boolean not null default false,
  dashboard_pinned     boolean not null default false,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now()
);
comment on table year_review_settings is
  'Year in Review settings: yearly_notification sends "Your year in review is ready." on 1 January (on by default); monthly_notification sends "Your monthly recap is ready." on the 1st for the previous month (opt-in); dashboard_pinned keeps the dashboard card visible outside 1 December–31 January. No row = the defaults. The recap figures are never stored.';

drop trigger if exists touch_updated_at on year_review_settings;
create trigger touch_updated_at before update on year_review_settings for each row execute function montra.touch_updated_at();

alter table year_review_settings enable row level security;
drop policy if exists worker_all on year_review_settings;
create policy worker_all on year_review_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on year_review_settings;
create policy app_owner_read on year_review_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on year_review_settings;
create policy app_owner_insert on year_review_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on year_review_settings;
create policy app_owner_update on year_review_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on year_review_settings from montra_app;

---------------------------------------------------------------------------
-- 3. Sent-markers (one notification per person and period)
---------------------------------------------------------------------------
create table if not exists year_review_notifications (
  user_id    uuid not null references users(id) on delete cascade,
  period_key text not null check (period_key ~ '^[0-9]{4}(-(0[1-9]|1[0-2]))?$'),
  sent_at    timestamptz not null default now(),
  primary key (user_id, period_key)
);
comment on table year_review_notifications is
  'Year in Review sent-markers: one row per person and recap period notified (''2026'' = calendar year 2026 on 1 January 2027; ''2026-10'' = October 2026 on 1 November). Inserted with the notification by the year_review.notify job, so each fires once.';

alter table year_review_notifications enable row level security;
drop policy if exists worker_all on year_review_notifications;
create policy worker_all on year_review_notifications for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on year_review_notifications;
create policy app_owner_read on year_review_notifications for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on year_review_notifications from montra_app;
