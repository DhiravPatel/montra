-- Money Map review fixes (docs/PENDING_FEATURE.md §8.2, §8.9; ADR-054
-- amendment): defense in depth for the contact's narrow security-definer
-- functions and the snapshot policies. The API already enforced every one
-- of these rules; now the database does too, so no function can be used to
-- learn more about a map or to get around a rule.
--
-- 1. money_map_contact_rows returns a contact-safe map state: only
--    contact_may_request and waiting_period (what an accepted contact acts
--    on); anything else (check_in_pending, released, and everything for an
--    invited contact) reads active_owner, and the cycle reads 0 for anyone
--    not accepted. A contact can no longer tell that check-ins are under
--    way.
-- 2. money_map_contact_respond refuses when either person blocked the
--    other.
-- 3. money_map_contact_request refuses within 30 days of a denial
--    (request_blocked_until).
-- 4. money_map_contact_begin_waiting needs the caller's own pending request
--    in this cycle, rules that are on, and no block.
-- 5. money_map_snapshot_read: a copy without a contact row is readable only
--    when it outlived its owner's account (purge_after set); otherwise the
--    contact row must be the copy's own (same owner and contact) and
--    accepted. money_map_snapshot_log logs exactly what snapshot_read
--    would return.
-- 6. The API role can make a manual copy only for one of the owner's own
--    accepted contacts (the copy's contact_user_id is that contact), and an
--    update must keep it that way unless the copy is revoked.
--
-- Idempotent and forward-only (create or replace; policies dropped and
-- recreated).
set local search_path = montra, extensions, public;

create or replace function montra.money_map_contact_rows(p_contact uuid default null)
returns table (contact_id uuid, owner_user_id uuid, owner_name text, status text, map_state text, map_cycle integer,
  request_mode text, requested_this_cycle boolean, my_request_id uuid, blocked_until timestamptz, invited_at timestamptz,
  responded_at timestamptz, version integer, snapshot_id uuid, snapshot_kind text, snapshot_taken_at timestamptz)
language sql stable security definer set search_path = montra, pg_temp as $$
  select c.id, c.owner_user_id, coalesce(p.display_name, 'Someone'), c.status,
    case when c.status = 'accepted' and m.state in ('contact_may_request','waiting_period') then m.state else 'active_owner' end,
    case when c.status = 'accepted' then m.cycle else 0 end, m.request_mode,
    r.id is not null, r.id, c.request_blocked_until, c.invited_at, c.responded_at, c.version,
    s.id, s.kind, s.taken_at
  from montra.money_map_contacts c
  join montra.money_maps m on m.user_id = c.owner_user_id
  left join montra.profiles p on p.user_id = c.owner_user_id
  left join montra.money_map_requests r on r.contact_id = c.id and r.cycle = m.cycle and r.status = 'pending'
  left join lateral (select x.id, x.kind, x.taken_at from montra.money_map_snapshots x
                     where x.contact_id = c.id and x.contact_user_id = c.contact_user_id and x.owner_user_id = c.owner_user_id
                       and x.revoked_at is null and c.status = 'accepted'
                       and (x.purge_after is null or x.purge_after > now())
                     order by x.taken_at desc limit 1) s on true
  where montra.current_user_id() is not null and c.contact_user_id = montra.current_user_id()
    and c.status in ('invited','accepted') and (p_contact is null or c.id = p_contact)
    and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)
  union all
  select null::uuid, x.owner_user_id, x.owner_name, 'accepted', 'released', 0, 'any_one', false, null::uuid, null::timestamptz,
    x.taken_at, x.taken_at, 1, x.id, x.kind, x.taken_at
  from montra.money_map_snapshots x
  where montra.current_user_id() is not null and x.contact_user_id = montra.current_user_id() and x.contact_id is null
    and x.revoked_at is null and x.purge_after is not null and x.purge_after > now() and p_contact is null
$$;

create or replace function montra.money_map_contact_respond(p_contact uuid, p_accept boolean, p_at timestamptz) returns integer
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_version integer;
  v_owner uuid;
begin
  update montra.money_map_contacts c set status = case when p_accept then 'accepted' else 'declined' end,
    responded_at = p_at, version = c.version + 1
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status = 'invited'
    and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)
  returning c.version, c.owner_user_id into v_version, v_owner;
  if v_version is null then
    return null;
  end if;
  insert into montra.money_map_access_log (owner_user_id, actor_user_id, contact_id, action, at)
  values (v_owner, montra.current_user_id(), p_contact, case when p_accept then 'accepted' else 'declined' end, p_at);
  return v_version;
end $$;

create or replace function montra.money_map_contact_request(p_contact uuid, p_id uuid, p_cycle integer, p_note bytea, p_note_key text,
  p_at timestamptz) returns integer
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
  v_count integer;
begin
  select c.owner_user_id into v_owner from montra.money_map_contacts c join montra.money_maps m on m.user_id = c.owner_user_id
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status = 'accepted'
    and (c.request_blocked_until is null or c.request_blocked_until <= p_at)
    and m.state = 'contact_may_request' and m.cycle = p_cycle and m.rules_enabled
    and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id);
  if v_owner is null then
    return null;
  end if;
  insert into montra.money_map_requests (id, owner_user_id, contact_id, cycle, note_ciphertext, note_key_id, requested_at)
  values (p_id, v_owner, p_contact, p_cycle, p_note, p_note_key, p_at);
  insert into montra.money_map_access_log (owner_user_id, actor_user_id, contact_id, action, at)
  values (v_owner, montra.current_user_id(), p_contact, 'requested', p_at);
  select count(distinct r.contact_id) into v_count from montra.money_map_requests r
  join montra.money_map_contacts c on c.id = r.contact_id and c.status = 'accepted'
  where r.owner_user_id = v_owner and r.cycle = p_cycle and r.status = 'pending';
  return v_count;
end $$;

create or replace function montra.money_map_contact_begin_waiting(p_contact uuid, p_cycle integer, p_at timestamptz)
returns boolean
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
  v_mode text;
  v_days smallint;
  v_count integer;
  v_needed integer;
begin
  select c.owner_user_id, m.request_mode, m.waiting_days into v_owner, v_mode, v_days from montra.money_map_contacts c
  join montra.money_maps m on m.user_id = c.owner_user_id
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status = 'accepted'
    and m.state = 'contact_may_request' and m.cycle = p_cycle and m.rules_enabled
    and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)
    and exists (select 1 from montra.money_map_requests r where r.contact_id = c.id and r.cycle = p_cycle and r.status = 'pending');
  if v_owner is null then
    return false;
  end if;
  select count(distinct r.contact_id) into v_count from montra.money_map_requests r
  join montra.money_map_contacts c on c.id = r.contact_id and c.status = 'accepted'
  where r.owner_user_id = v_owner and r.cycle = p_cycle and r.status = 'pending';
  v_needed := 1;
  if v_mode = 'two_required' then
    v_needed := 2;
  end if;
  if v_count < v_needed then
    return false;
  end if;
  update montra.money_maps set state = 'waiting_period', state_changed_at = p_at, waiting_started_at = p_at,
    waiting_ends_at = p_at + make_interval(days => v_days), version = version + 1
  where user_id = v_owner;
  return true;
end $$;

create or replace function montra.money_map_snapshot_read(p_snapshot uuid)
returns table (id uuid, owner_user_id uuid, owner_name text, contact_id uuid, kind text, sections text[], taken_at timestamptz,
  content_ciphertext bytea, content_key_id text)
language sql stable security definer set search_path = montra, pg_temp as $$
  select x.id, x.owner_user_id, x.owner_name, x.contact_id, x.kind, x.sections, x.taken_at, x.content_ciphertext, x.content_key_id
  from montra.money_map_snapshots x
  where x.id = p_snapshot and montra.current_user_id() is not null and x.contact_user_id = montra.current_user_id()
    and x.revoked_at is null and x.content_ciphertext is not null and (x.purge_after is null or x.purge_after > now())
    and ((x.contact_id is null and x.purge_after is not null)
      or exists (select 1 from montra.money_map_contacts c where c.id = x.contact_id and c.owner_user_id = x.owner_user_id
                 and c.contact_user_id = x.contact_user_id and c.status = 'accepted'
                 and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)))
$$;

create or replace function montra.money_map_snapshot_log(p_snapshot uuid, p_action text, p_at timestamptz) returns boolean
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
  v_contact uuid;
begin
  if p_action not in ('viewed','downloaded') then
    return false;
  end if;
  select x.owner_user_id, x.contact_id into v_owner, v_contact from montra.money_map_snapshot_read(p_snapshot) x;
  if v_owner is null then
    return false;
  end if;
  insert into montra.money_map_access_log (owner_user_id, actor_user_id, contact_id, snapshot_id, action, at)
  values (v_owner, montra.current_user_id(), v_contact, p_snapshot, p_action, p_at);
  return true;
end $$;

drop policy if exists app_owner_insert on money_map_snapshots;
create policy app_owner_insert on money_map_snapshots for insert to montra_app
  with check (owner_user_id = montra.current_user_id() and kind = 'manual'
    and exists (select 1 from montra.money_map_contacts c where c.id = money_map_snapshots.contact_id
                and c.owner_user_id = money_map_snapshots.owner_user_id and c.contact_user_id = money_map_snapshots.contact_user_id
                and c.status = 'accepted'));
drop policy if exists app_owner_update on money_map_snapshots;
create policy app_owner_update on money_map_snapshots for update to montra_app
  using (owner_user_id = montra.current_user_id())
  with check (owner_user_id = montra.current_user_id()
    and (revoked_at is not null
      or exists (select 1 from montra.money_map_contacts c where c.id = money_map_snapshots.contact_id
                 and c.owner_user_id = money_map_snapshots.owner_user_id and c.contact_user_id = money_map_snapshots.contact_user_id)));
