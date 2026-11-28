-- Gift Register fixes (docs/PENDING_FEATURE.md §3, docs/FEATURES.md §3.37,
-- docs/DECISIONS.md ADR-057).
--
-- 1. Co-editor invitations (§3.4 E "Invite one friend"): the owner invites a
--    friend; the friend accepts or declines; access starts only on
--    acceptance; the owner can cancel a pending invitation. One pending
--    invitation per register. gift_register_invitations keeps the history
--    (accepted, declined, cancelled). Co-editors added before this
--    migration stay (they were added directly; nothing to accept).
-- 2. Removing and leaving end access in the same transaction. The guard
--    trigger now also lets the co-editor clear themselves and lets an
--    invitee with a pending invitation become the co-editor; both happen
--    only through the security-definer functions
--    montra.leave_gift_register and montra.accept_gift_register_invitation
--    (the API role cannot update a register it cannot open, and the update
--    policy's check would fail once the co-editor is gone). Leave requests
--    still queued for the worker (the old deferred path) are applied here.
-- 3. Gifts are voided, not deleted ("History is kept", §0): voided_at,
--    voided_by and an optional void_reason. A voided gift counts nowhere
--    (totals, reciprocity, suggestions, seasons, envelope totals) but stays
--    in the history, shown as voided, and can be restored. Envelope numbers
--    are unique among the gifts that are not voided.
-- 4. Season alerts use the budget-alert behaviour (§3.4 D): budget_alerts
--    rows now point at a budget or at a gift season (gift_season_id and the
--    season's currency), so they appear in GET /budget-alerts and the
--    dashboard alerts card and are snoozed and dismissed the same way. One
--    row per person who can open the register (owner and co-editor); a
--    restrictive policy keeps season alerts to people who can still open
--    the register. gift_season_alerts rows are moved over and the table is
--    dropped.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Co-editor invitations
---------------------------------------------------------------------------
create table if not exists gift_register_invitations (
  id               uuid primary key default gen_random_uuid(),
  register_id      uuid not null references gift_registers(id) on delete cascade,
  invitee_user_id  uuid not null references users(id) on delete cascade,
  invited_by       uuid references users(id) on delete set null,
  status           text not null default 'pending' check (status in ('pending','accepted','declined','cancelled')),
  responded_at     timestamptz,
  version          integer not null default 1,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  constraint gift_register_invitations_responded check ((status = 'pending') = (responded_at is null))
);
comment on table gift_register_invitations is
  'Gift Register co-editor invitations: the owner invites one friend; access starts only when they accept. One pending invitation per register; answered ones are kept as history.';
create unique index if not exists gift_register_invitations_pending_key on gift_register_invitations (register_id) where status = 'pending';
create index if not exists gift_register_invitations_invitee_idx on gift_register_invitations (invitee_user_id, status, created_at desc);
create index if not exists gift_register_invitations_register_idx on gift_register_invitations (register_id, created_at desc);
create index if not exists gift_register_invitations_invited_by_idx on gift_register_invitations (invited_by) where invited_by is not null;

drop trigger if exists touch_updated_at on gift_register_invitations;
create trigger touch_updated_at before update on gift_register_invitations for each row execute function montra.touch_updated_at();

-- Whether the caller owns a register (security definer: the invitee cannot
-- read the register itself).
create or replace function montra.owns_gift_register(p_register uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.gift_registers r where r.id = p_register and r.owner_user_id = montra.current_user_id())
$$;
revoke all on function montra.owns_gift_register(uuid) from public;
grant execute on function montra.owns_gift_register(uuid) to montra_app, montra_worker;

alter table gift_register_invitations enable row level security;
drop policy if exists worker_all on gift_register_invitations;
create policy worker_all on gift_register_invitations for all to montra_worker using (true) with check (true);
-- The owner sees the invitations of their register; the invitee sees theirs.
-- The co-editor sees none (only the owner manages who the co-editor is).
drop policy if exists app_read on gift_register_invitations;
create policy app_read on gift_register_invitations for select to montra_app
  using (invitee_user_id = montra.current_user_id() or montra.owns_gift_register(register_id));
drop policy if exists app_owner_insert on gift_register_invitations;
create policy app_owner_insert on gift_register_invitations for insert to montra_app
  with check (invited_by = montra.current_user_id() and status = 'pending' and invitee_user_id <> montra.current_user_id()
              and montra.owns_gift_register(register_id));
-- A pending invitation is cancelled by the owner or declined by the
-- invitee; accepting goes through montra.accept_gift_register_invitation.
drop policy if exists app_answer on gift_register_invitations;
create policy app_answer on gift_register_invitations for update to montra_app
  using (status = 'pending' and (invitee_user_id = montra.current_user_id() or montra.owns_gift_register(register_id)))
  with check ((invitee_user_id = montra.current_user_id() and status = 'declined')
              or (montra.owns_gift_register(register_id) and status = 'cancelled'));
revoke delete on gift_register_invitations from montra_app;

---------------------------------------------------------------------------
-- 2. Guard, accept and leave
---------------------------------------------------------------------------
-- Only the owner manages the register and its co-editor. Two narrow
-- exceptions, reachable only through the security-definer functions below:
-- the co-editor clears themselves (leave), and an invitee with a pending
-- invitation becomes the co-editor of a register that has none (accept).
create or replace function montra.gift_register_guard() returns trigger
language plpgsql as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null or me = old.owner_user_id then
    return new;
  end if;
  if new.owner_user_id is distinct from old.owner_user_id or new.created_at is distinct from old.created_at then
    raise exception 'only the owner manages the register and its co-editor' using errcode = '42501';
  end if;
  if new.co_editor_user_id is not distinct from old.co_editor_user_id and new.co_editor_since is not distinct from old.co_editor_since then
    return new;
  end if;
  if old.co_editor_user_id = me and new.co_editor_user_id is null and new.co_editor_since is null then
    return new;
  end if;
  if old.co_editor_user_id is null and new.co_editor_user_id = me and new.co_editor_since is not null and exists (
       select 1 from montra.gift_register_invitations i
       where i.register_id = old.id and i.invitee_user_id = me and i.status = 'pending') then
    return new;
  end if;
  raise exception 'only the owner manages the register and its co-editor' using errcode = '42501';
end $$;
revoke all on function montra.gift_register_guard() from public;

-- The invitee accepts a pending invitation. Returns accepted, or why not:
-- not_found (no such pending-or-answered invitation for the caller, or the
-- two have blocked each other), not_pending, co_editor_exists, not_friends.
create or replace function montra.accept_gift_register_invitation(p_invitation uuid) returns text
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  me uuid := montra.current_user_id();
  inv montra.gift_register_invitations%rowtype;
  reg montra.gift_registers%rowtype;
begin
  if me is null then
    return 'not_found';
  end if;
  select * into inv from montra.gift_register_invitations where id = p_invitation and invitee_user_id = me for update;
  if not found then
    return 'not_found';
  end if;
  select * into reg from montra.gift_registers where id = inv.register_id for update;
  if not found or montra.is_blocked_between(reg.owner_user_id, me) then
    return 'not_found';
  end if;
  if inv.status <> 'pending' then
    return 'not_pending';
  end if;
  if reg.co_editor_user_id is not null then
    return 'co_editor_exists';
  end if;
  if not montra.are_connected(reg.owner_user_id, me) then
    return 'not_friends';
  end if;
  update montra.gift_registers set co_editor_user_id = me, co_editor_since = now(), version = version + 1 where id = reg.id;
  update montra.gift_register_invitations set status = 'accepted', responded_at = now(), version = version + 1 where id = inv.id;
  return 'accepted';
end $$;
revoke all on function montra.accept_gift_register_invitation(uuid) from public;
grant execute on function montra.accept_gift_register_invitation(uuid) to montra_app;

-- The co-editor leaves a register: their access ends in the same
-- transaction. Their past entries stay, shown as added by a former editor.
create or replace function montra.leave_gift_register(p_register uuid) returns boolean
language sql volatile security definer set search_path = montra, pg_temp as $$
  update montra.gift_registers set co_editor_user_id = null, co_editor_since = null, version = version + 1
  where id = p_register and co_editor_user_id = montra.current_user_id() and montra.current_user_id() is not null
  returning true
$$;
revoke all on function montra.leave_gift_register(uuid) from public;
grant execute on function montra.leave_gift_register(uuid) to montra_app;

-- Leave requests still waiting for the worker (the old deferred path) are
-- applied now; the old co-editor jobs are no longer handled.
update gift_registers r set co_editor_user_id = null, co_editor_since = null, version = r.version + 1
from (
  select (j.payload->>'register_id')::uuid as register_id, (j.payload->>'co_editor_user_id')::uuid as user_id from jobs j
  where j.type = 'gift_register.co_editor_leave' and j.status in ('queued','running','failed')
  union
  select (o.payload->>'register_id')::uuid, (o.payload->>'co_editor_user_id')::uuid from outbox_events o
  where o.event_type = 'gift_register.co_editor_left' and o.processed_at is null
) p
where r.id = p.register_id and r.co_editor_user_id = p.user_id;
update jobs set status = 'cancelled', last_error = 'superseded by migration 000053'
where type in ('gift_register.co_editor_leave','gift_register.notify_co_editor') and status in ('queued','failed');

---------------------------------------------------------------------------
-- 3. Void instead of delete
---------------------------------------------------------------------------
alter table gifts add column if not exists voided_at timestamptz;
alter table gifts add column if not exists voided_by uuid references users(id) on delete set null;
alter table gifts add column if not exists void_reason text check (char_length(void_reason) between 1 and 200);
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'gifts_void_state') then
    alter table montra.gifts add constraint gifts_void_state check (voided_at is not null or (voided_by is null and void_reason is null));
  end if;
end $$;
comment on column gifts.voided_at is
  'Voided (entered by mistake): counts nowhere (totals, reciprocity, suggestions, seasons, envelope totals) but stays in the history; can be restored.';
create index if not exists gifts_voided_by_idx on gifts (voided_by) where voided_by is not null;
create unique index if not exists gifts_event_envelope_live_key on gifts (event_id, envelope_number)
  where event_id is not null and envelope_number is not null and voided_at is null;
drop index if exists gifts_event_envelope_key;

---------------------------------------------------------------------------
-- 4. Season alerts as budget alerts
---------------------------------------------------------------------------
alter table budget_alerts alter column budget_id drop not null;
alter table budget_alerts add column if not exists gift_season_id uuid references gift_seasons(id) on delete cascade;
alter table budget_alerts add column if not exists currency text references currencies(code);
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'budget_alerts_source') then
    alter table montra.budget_alerts add constraint budget_alerts_source check ((budget_id is null) <> (gift_season_id is null));
  end if;
  if not exists (select 1 from pg_constraint where conname = 'budget_alerts_gift_season_fields') then
    alter table montra.budget_alerts add constraint budget_alerts_gift_season_fields
      check (gift_season_id is null or (currency is not null and kind = 'threshold' and threshold in (80, 100)));
  end if;
end $$;
comment on column budget_alerts.gift_season_id is
  'Gift Register season alert (80 % / 100 % of the season budget in currency) instead of a budget; one row per person who can open the register.';
create unique index if not exists budget_alerts_gift_season_dedupe on budget_alerts (gift_season_id, user_id, currency, threshold)
  where gift_season_id is not null;

-- Season alerts are visible only while the person can open the register.
create or replace function montra.can_access_gift_season(p_season uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select exists (select 1 from montra.gift_seasons s where s.id = p_season and montra.can_access_gift_register(s.register_id))
$$;
revoke all on function montra.can_access_gift_season(uuid) from public;
grant execute on function montra.can_access_gift_season(uuid) to montra_app, montra_worker;

drop policy if exists app_gift_season_access on budget_alerts;
create policy app_gift_season_access on budget_alerts as restrictive for all to montra_app
  using (gift_season_id is null or montra.can_access_gift_season(gift_season_id))
  with check (gift_season_id is null or montra.can_access_gift_season(gift_season_id));

-- Move the season alerts raised so far (to the owner and, if any, the
-- co-editor), then drop the old table.
do $$
begin
  if exists (select 1 from pg_class c join pg_namespace n on n.oid = c.relnamespace
             where n.nspname = 'montra' and c.relname = 'gift_season_alerts' and c.relkind = 'r') then
    insert into montra.budget_alerts (gift_season_id, user_id, period_start, kind, threshold, spent_minor, limit_minor, currency,
      triggered_at, notified_at)
    select a.season_id, u.user_id, s.starts_on, 'threshold', a.threshold, a.used_minor, a.budget_minor, a.currency, a.reached_at,
      case when u.user_id = r.owner_user_id then a.notified_at end
    from montra.gift_season_alerts a
    join montra.gift_seasons s on s.id = a.season_id
    join montra.gift_registers r on r.id = a.register_id
    cross join lateral (select r.owner_user_id as user_id
                        union all
                        select r.co_editor_user_id where r.co_editor_user_id is not null) u
    on conflict (gift_season_id, user_id, currency, threshold) where gift_season_id is not null do nothing;
  end if;
end $$;
drop table if exists gift_season_alerts;
