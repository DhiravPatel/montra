-- First-party product analytics (PA-001, spec §16): aggregate daily counters
-- only. No third party, no personal data, no sensitive fields.
--
-- product_analytics_daily holds one counter per (UTC day, event, dimension,
-- client kind, app version). It has no user reference, no IP, no free text
-- and no timestamp finer than the day, so nothing in it can be traced back
-- to a person and there is nothing per person to export or delete.
--
-- Access:
--   montra_app     no table privileges at all; it adds to counters only
--                  through montra.product_analytics_record (SECURITY
--                  DEFINER), which first checks that the signed-in user
--                  (montra.current_user_id()) holds an active
--                  product_analytics consent of the current version and
--                  records nothing otherwise. The user is used for that
--                  check only and is never written.
--   montra_worker  select (diagnostics) and delete (retention) only.
--   staff          platform admins read through
--                  montra.admin_product_analytics, which hides every bucket
--                  under 10 events (small-count suppression).
--
-- The product_analytics consent now means "count aggregate usage events"
-- (version 2026-11-13). Consents given to the earlier wording ("recorded
-- only: nothing is collected") are withdrawn here so nobody is counted
-- without agreeing to the new wording, and the analytics_opt_in preference,
-- which mirrors the consent, is aligned with it.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create table if not exists product_analytics_daily (
  day         date   not null,
  event       text   not null,
  dimension   text   not null,
  client_kind text   not null,
  app_version text   not null,
  event_count bigint not null default 0,
  constraint product_analytics_daily_pkey primary key (day, event, dimension, client_kind, app_version),
  constraint product_analytics_daily_event_check
    check (event in ('screen_view', 'feature_used', 'onboarding_step', 'error_shown')),
  -- Route templates (/budgets/:budgetId), feature keys, step:outcome pairs
  -- and error codes only: no spaces, @, ?, #, = or other free-text shapes.
  constraint product_analytics_daily_dimension_check
    check (dimension ~ '^[A-Za-z0-9_:/-]{1,120}$'),
  constraint product_analytics_daily_client_kind_check
    check (client_kind in ('web', 'android', 'ios', 'unknown')),
  constraint product_analytics_daily_app_version_check
    check (app_version ~ '^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,4}$' or app_version = 'unknown'),
  constraint product_analytics_daily_count_check check (event_count >= 0)
);
-- Retention deletes by day.
create index if not exists product_analytics_daily_day_idx on product_analytics_daily (day);

comment on table product_analytics_daily is
  'Aggregate product analytics counters (PA-001): no user reference, no timestamps finer than the UTC day.';

-- Default privileges grant the runtime roles full DML on new tables; this
-- table is narrower.
revoke all on table product_analytics_daily from public, montra_app, montra_worker;
grant select, delete on table product_analytics_daily to montra_worker;

alter table product_analytics_daily enable row level security;
drop policy if exists worker_read on product_analytics_daily;
create policy worker_read on product_analytics_daily for select to montra_worker using (true);
drop policy if exists worker_retention on product_analytics_daily;
create policy worker_retention on product_analytics_daily for delete to montra_worker using (true);

-- Adds one batch to today's counters (UTC) for the signed-in, consenting
-- user. p_events, p_dimensions and p_counts are parallel arrays of at most
-- 50 aggregated buckets. Returns the number of events counted: 0 when there
-- is no signed-in user or no active consent of p_consent_version.
create or replace function montra.product_analytics_record(p_consent_version text, p_client_kind text, p_app_version text,
  p_events text[], p_dimensions text[], p_counts integer[])
returns integer
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  uid uuid := montra.current_user_id();
  n integer := coalesce(array_length(p_events, 1), 0);
  total integer := 0;
begin
  if uid is null or n = 0 then
    return 0;
  end if;
  if n > 50 or coalesce(array_length(p_dimensions, 1), 0) <> n or coalesce(array_length(p_counts, 1), 0) <> n then
    raise exception 'invalid analytics batch' using errcode = '22023';
  end if;
  if not exists (select 1 from montra.user_consents c
                 where c.user_id = uid and c.consent_type = 'product_analytics' and c.revoked_at is null
                   and c.scope is null and c.version = p_consent_version) then
    return 0;
  end if;
  for i in 1..n loop
    if p_counts[i] is null or p_counts[i] < 1 or p_counts[i] > 50 then
      raise exception 'invalid analytics count' using errcode = '22023';
    end if;
    insert into montra.product_analytics_daily as d (day, event, dimension, client_kind, app_version, event_count)
    values ((now() at time zone 'utc')::date, p_events[i], p_dimensions[i], p_client_kind, p_app_version, p_counts[i])
    on conflict (day, event, dimension, client_kind, app_version)
      do update set event_count = d.event_count + excluded.event_count;
    total := total + p_counts[i];
  end loop;
  return total;
end
$$;
revoke all on function montra.product_analytics_record(text, text, text, text[], text[], integer[]) from public;
grant execute on function montra.product_analytics_record(text, text, text, text[], text[], integer[]) to montra_app;

-- Staff view (platform admins only): daily counts per event and dimension
-- between two UTC days (inclusive, at most 400 days), optionally split by
-- client kind and app version. Buckets under 10 events are never returned
-- (small-count suppression); only how many were hidden is reported, never
-- their sum. At most 5000 rows, largest days first.
create or replace function montra.admin_product_analytics(p_from date, p_to date, p_event text, p_split boolean)
returns jsonb
language plpgsql stable security definer set search_path = montra, pg_temp as $$
declare
  threshold constant integer := 10;
  max_rows constant integer := 5000;
  result jsonb;
begin
  if montra.current_platform_role() is distinct from 'admin' then
    raise exception 'admin only' using errcode = '42501';
  end if;
  if p_from is null or p_to is null or p_to < p_from or p_to - p_from > 400 then
    raise exception 'invalid window' using errcode = '22023';
  end if;
  with buckets as (
    select d.day, d.event, d.dimension,
           case when p_split then d.client_kind end as client_kind,
           case when p_split then d.app_version end as app_version,
           sum(d.event_count)::bigint as n
    from product_analytics_daily d
    where d.day between p_from and p_to and (p_event is null or d.event = p_event)
    group by 1, 2, 3, 4, 5
  ), visible as (
    select * from buckets where n >= threshold
    order by day desc, event, n desc, dimension, client_kind, app_version
    limit max_rows + 1
  )
  select jsonb_build_object(
    'threshold', threshold,
    'suppressed_buckets', (select count(*) from buckets where n < threshold),
    'truncated', (select count(*) > max_rows from visible),
    'rows', coalesce((select jsonb_agg(jsonb_strip_nulls(jsonb_build_object('day', v.day, 'event', v.event, 'dimension', v.dimension,
                        'client_kind', v.client_kind, 'app_version', v.app_version, 'count', v.n))
                      order by v.day desc, v.event, v.n desc, v.dimension, v.client_kind, v.app_version)
                      from (select * from visible order by day desc, event, n desc, dimension, client_kind, app_version limit max_rows) v),
                     '[]'::jsonb))
  into result;
  return result;
end
$$;
revoke all on function montra.admin_product_analytics(date, date, text, boolean) from public;
grant execute on function montra.admin_product_analytics(date, date, text, boolean) to montra_app;

-- Consents to the earlier wording do not cover counting; withdraw them and
-- align the mirrored preference.
update user_consents set revoked_at = now()
where consent_type = 'product_analytics' and revoked_at is null and version < '2026-11-13';
update user_preferences p set analytics_opt_in = false
where p.analytics_opt_in and not exists (
  select 1 from user_consents c where c.user_id = p.user_id and c.consent_type = 'product_analytics'
    and c.revoked_at is null and c.scope is null and c.version >= '2026-11-13');
