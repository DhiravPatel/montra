-- Money Map & Trusted Contact (docs/PENDING_FEATURE.md §8, docs/FEATURES.md
-- §3.40, ADR-054): a structured "if something happens to me" map of a
-- person's financial life (never passwords or numbers) that up to three
-- trusted contacts receive only under release rules the person controls.
--
-- 1. money_maps: one per owner: which sections are not relevant, the
--    letter (encrypted), the release rules, the release state machine
--    (active_owner -> check_in_pending -> contact_may_request ->
--    waiting_period -> released), the cycle counter and review dates.
-- 2. money_map_entries: section entries. Everything a person typed
--    (labels, last 4, nominee, notes, decisions) is one AES-256-GCM
--    ciphertext under the money_map key purpose; only the section and the
--    link to a live Montra record (account, bill, subscription, recurring
--    rule, owned item) are stored in the clear.
-- 3. money_map_contacts: 1-3 trusted contacts (Montra friends) with the
--    sections each may see and their acceptance.
-- 4. money_map_requests: "Request access" (one per contact per cycle; the
--    optional note is encrypted).
-- 5. money_map_snapshots: the read-only copy a contact sees once released
--    or shared now (encrypted; wiped when revoked). After the owner's
--    account is deleted a released snapshot stays 90 days (purge_after).
-- 6. money_map_access_log: every view, download, request and decision.
--
-- RLS: the owner reads and writes their own map. A contact has no direct
-- access to any of these tables: they reach their own contact row and,
-- once released, their own snapshot only through the narrow
-- security-definer functions at the end, which check the caller. Anything
-- else reads nothing, so the API answers 404.
--
-- Shared check constraints are extended in place (notifications category
-- money_map, consent type money_map_release).
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 0. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'money_map'),
    ('montra.user_consents', 'user_consents_consent_type_check', 'money_map_release')) as v(tbl, con, val)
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
-- 1. The map
---------------------------------------------------------------------------
create table if not exists money_maps (
  user_id              uuid primary key references users(id) on delete cascade,
  not_relevant         text[] not null default '{}',
  letter_ciphertext    bytea,
  letter_key_id        text,
  rules_enabled        boolean not null default false,
  inactivity_days      smallint not null default 90 check (inactivity_days in (30, 60, 90, 180)),
  waiting_days         smallint not null default 7 check (waiting_days in (3, 7, 14)),
  request_mode         text not null default 'any_one' check (request_mode in ('any_one','two_required')),
  notify_contacts      boolean not null default false,
  rules_saved_at       timestamptz,
  rules_updated_at     timestamptz,
  state                text not null default 'active_owner'
                         check (state in ('active_owner','check_in_pending','contact_may_request','waiting_period','released')),
  state_changed_at     timestamptz not null default now(),
  cycle                integer not null default 0 check (cycle >= 0),
  check_in_started_at  timestamptz,
  check_ins_sent       smallint not null default 0 check (check_ins_sent between 0 and 3),
  last_check_in_at     timestamptz,
  waiting_started_at   timestamptz,
  waiting_ends_at      timestamptz,
  released_at          timestamptz,
  last_reviewed_at     timestamptz not null default now(),
  review_reminded_at   timestamptz,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint money_maps_not_relevant check (not_relevant <@ array['accounts','insurance','investments','liabilities','owed_to_me',
    'recurring','valuables','people','letter']::text[]),
  constraint money_maps_letter_key check ((letter_ciphertext is null) = (letter_key_id is null)),
  constraint money_maps_rules_saved check (not rules_enabled or rules_saved_at is not null),
  constraint money_maps_cycle_started check (state not in ('check_in_pending','contact_may_request','waiting_period')
    or check_in_started_at is not null),
  constraint money_maps_waiting check ((state = 'waiting_period') = (waiting_ends_at is not null)),
  constraint money_maps_released check ((state = 'released') = (released_at is not null))
);
comment on table money_maps is
  'Money Map (private): section relevance, the encrypted letter, release rules and the release state machine. Content is AES-256-GCM under the money_map key purpose; never logged, never shown to staff.';
comment on column money_maps.cycle is 'Release cycle: incremented each time the inactivity period passes. A contact may request access once per cycle.';
comment on column money_maps.rules_saved_at is 'First save of the release rules: when the money_map_release consent was recorded. Counts as activity.';

drop trigger if exists touch_updated_at on money_maps;
create trigger touch_updated_at before update on money_maps for each row execute function montra.touch_updated_at();

alter table money_maps enable row level security;
drop policy if exists worker_all on money_maps;
create policy worker_all on money_maps for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on money_maps;
create policy app_owner_read on money_maps for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on money_maps;
create policy app_owner_insert on money_maps for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on money_maps;
create policy app_owner_update on money_maps for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on money_maps from montra_app;

---------------------------------------------------------------------------
-- 2. Entries
---------------------------------------------------------------------------
create table if not exists money_map_entries (
  id                  uuid primary key default gen_random_uuid(),
  user_id             uuid not null references money_maps(user_id) on delete cascade,
  section             text not null check (section in ('accounts','insurance','investments','liabilities','owed_to_me','recurring',
                        'valuables','people')),
  source_type         text check (source_type in ('account','bill','subscription','recurring_rule','owned_item')),
  source_id           uuid,
  content_ciphertext  bytea not null,
  content_key_id      text not null,
  position            integer not null default 0,
  version             integer not null default 1,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  constraint money_map_entries_source check ((source_type is null) = (source_id is null))
);
comment on table money_map_entries is
  'Money Map entries (private). content_ciphertext holds everything typed (labels, last 4, nominee, notes, decisions) under the money_map key purpose; source_type/source_id link a live Montra record that is read on display and copied into the snapshot at release.';
create index if not exists money_map_entries_user_idx on money_map_entries (user_id, section, position, created_at);
create unique index if not exists money_map_entries_source_key on money_map_entries (user_id, section, source_type, source_id)
  where source_id is not null;

drop trigger if exists touch_updated_at on money_map_entries;
create trigger touch_updated_at before update on money_map_entries for each row execute function montra.touch_updated_at();

alter table money_map_entries enable row level security;
drop policy if exists worker_all on money_map_entries;
create policy worker_all on money_map_entries for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on money_map_entries;
create policy app_owner_all on money_map_entries for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Trusted contacts
---------------------------------------------------------------------------
create table if not exists money_map_contacts (
  id                     uuid primary key default gen_random_uuid(),
  owner_user_id          uuid not null references money_maps(user_id) on delete cascade,
  contact_user_id        uuid not null references users(id) on delete cascade,
  status                 text not null default 'invited' check (status in ('invited','accepted','declined','removed')),
  sections               text[] not null,
  invited_at             timestamptz not null default now(),
  responded_at           timestamptz,
  removed_at             timestamptz,
  request_blocked_until  timestamptz,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint money_map_contacts_not_self check (owner_user_id <> contact_user_id),
  constraint money_map_contacts_sections check (cardinality(sections) between 1 and 9 and sections <@ array['accounts','insurance',
    'investments','liabilities','owed_to_me','recurring','valuables','people','letter']::text[]),
  constraint money_map_contacts_removed check ((status = 'removed') = (removed_at is not null))
);
comment on table money_map_contacts is
  'Money Map trusted contacts (1-3 active per map). Owner-only through RLS; the contact reaches only their own row''s safe fields through montra.money_map_contact_rows().';
create unique index if not exists money_map_contacts_active_key on money_map_contacts (owner_user_id, contact_user_id)
  where status in ('invited','accepted');
create index if not exists money_map_contacts_contact_idx on money_map_contacts (contact_user_id, status);

drop trigger if exists touch_updated_at on money_map_contacts;
create trigger touch_updated_at before update on money_map_contacts for each row execute function montra.touch_updated_at();

alter table money_map_contacts enable row level security;
drop policy if exists worker_all on money_map_contacts;
create policy worker_all on money_map_contacts for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on money_map_contacts;
create policy app_owner_read on money_map_contacts for select to montra_app using (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_insert on money_map_contacts;
create policy app_owner_insert on money_map_contacts for insert to montra_app with check (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_update on money_map_contacts;
create policy app_owner_update on money_map_contacts for update to montra_app
  using (owner_user_id = montra.current_user_id()) with check (owner_user_id = montra.current_user_id());
revoke delete on money_map_contacts from montra_app;

---------------------------------------------------------------------------
-- 4. Requests
---------------------------------------------------------------------------
create table if not exists money_map_requests (
  id               uuid primary key default gen_random_uuid(),
  owner_user_id    uuid not null references money_maps(user_id) on delete cascade,
  contact_id       uuid not null references money_map_contacts(id) on delete cascade,
  cycle            integer not null,
  note_ciphertext  bytea,
  note_key_id      text,
  status           text not null default 'pending' check (status in ('pending','denied','cancelled','released')),
  requested_at     timestamptz not null,
  decided_at       timestamptz,
  constraint money_map_requests_note_key check ((note_ciphertext is null) = (note_key_id is null)),
  constraint money_map_requests_decided check ((status = 'pending') = (decided_at is null))
);
comment on table money_map_requests is
  'Money Map "Request access": one per contact per release cycle (unique), the optional note encrypted under the money_map key purpose.';
create unique index if not exists money_map_requests_cycle_key on money_map_requests (contact_id, cycle);
create index if not exists money_map_requests_owner_idx on money_map_requests (owner_user_id, cycle, status);

alter table money_map_requests enable row level security;
drop policy if exists worker_all on money_map_requests;
create policy worker_all on money_map_requests for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on money_map_requests;
create policy app_owner_read on money_map_requests for select to montra_app using (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_update on money_map_requests;
create policy app_owner_update on money_map_requests for update to montra_app
  using (owner_user_id = montra.current_user_id()) with check (owner_user_id = montra.current_user_id());
-- Contacts insert through montra.money_map_contact_request() only.
revoke insert, delete on money_map_requests from montra_app;

---------------------------------------------------------------------------
-- 5. Snapshots
---------------------------------------------------------------------------
create table if not exists money_map_snapshots (
  id                  uuid primary key default gen_random_uuid(),
  owner_user_id       uuid not null references users(id) on delete cascade,
  contact_id          uuid references money_map_contacts(id) on delete set null,
  contact_user_id     uuid not null references users(id) on delete cascade,
  owner_name          text not null check (char_length(owner_name) between 1 and 120),
  kind                text not null check (kind in ('release','manual')),
  sections            text[] not null,
  content_ciphertext  bytea,
  content_key_id      text,
  taken_at            timestamptz not null,
  revoked_at          timestamptz,
  purge_after         timestamptz,
  created_at          timestamptz not null default now(),
  constraint money_map_snapshots_key check ((content_ciphertext is null) = (content_key_id is null)),
  constraint money_map_snapshots_wiped check (revoked_at is null or content_ciphertext is null),
  constraint money_map_snapshots_live check (revoked_at is not null or content_ciphertext is not null)
);
comment on table money_map_snapshots is
  'Money Map read-only copies for one contact (release or share now), encrypted under the money_map key purpose. Revoking wipes the content at once. purge_after: set when the owner''s account is deleted while released (90 days), then purged by money_map.purge.';
create index if not exists money_map_snapshots_owner_idx on money_map_snapshots (owner_user_id, kind) where revoked_at is null;
create index if not exists money_map_snapshots_contact_idx on money_map_snapshots (contact_user_id) where revoked_at is null;
create index if not exists money_map_snapshots_contact_row_idx on money_map_snapshots (contact_id) where contact_id is not null;
create index if not exists money_map_snapshots_purge_idx on money_map_snapshots (purge_after) where purge_after is not null;

alter table money_map_snapshots enable row level security;
drop policy if exists worker_all on money_map_snapshots;
create policy worker_all on money_map_snapshots for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on money_map_snapshots;
create policy app_owner_read on money_map_snapshots for select to montra_app using (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_insert on money_map_snapshots;
create policy app_owner_insert on money_map_snapshots for insert to montra_app
  with check (owner_user_id = montra.current_user_id() and kind = 'manual');
drop policy if exists app_owner_update on money_map_snapshots;
create policy app_owner_update on money_map_snapshots for update to montra_app
  using (owner_user_id = montra.current_user_id()) with check (owner_user_id = montra.current_user_id());
revoke delete on money_map_snapshots from montra_app;

---------------------------------------------------------------------------
-- 6. Access log
---------------------------------------------------------------------------
create table if not exists money_map_access_log (
  id              uuid primary key default gen_random_uuid(),
  owner_user_id   uuid not null references users(id) on delete cascade,
  actor_user_id   uuid references users(id) on delete set null,
  contact_id      uuid references money_map_contacts(id) on delete set null,
  snapshot_id     uuid references money_map_snapshots(id) on delete cascade,
  action          text not null check (action in ('nominated','accepted','declined','removed','sections_changed','requested','denied',
                    'request_cancelled','released','viewed','downloaded','shared','share_revoked','revoked','check_in_sent','checked_in',
                    'rules_saved')),
  attempt         smallint check (attempt between 1 and 3),
  at              timestamptz not null
);
comment on table money_map_access_log is
  'Money Map access log shown to the owner: every contact view and download, requests and decisions, shares, revokes and check-ins. Never holds map content.';
create index if not exists money_map_access_log_owner_idx on money_map_access_log (owner_user_id, at desc, id desc);
create index if not exists money_map_access_log_snapshot_idx on money_map_access_log (snapshot_id) where snapshot_id is not null;
create index if not exists money_map_access_log_contact_idx on money_map_access_log (contact_id) where contact_id is not null;

alter table money_map_access_log enable row level security;
drop policy if exists worker_all on money_map_access_log;
create policy worker_all on money_map_access_log for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on money_map_access_log;
create policy app_owner_read on money_map_access_log for select to montra_app using (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_insert on money_map_access_log;
create policy app_owner_insert on money_map_access_log for insert to montra_app
  with check (owner_user_id = montra.current_user_id() and actor_user_id = montra.current_user_id());
revoke update, delete on money_map_access_log from montra_app;

---------------------------------------------------------------------------
-- 7. The contact's narrow way in (security definer; each checks the caller)
---------------------------------------------------------------------------

-- Display names of the people on either side of the caller's maps.
create or replace function montra.money_map_party_name(p_user uuid) returns text
language sql stable security definer set search_path = montra, pg_temp as $$
  select p.display_name from montra.profiles p
  where p.user_id = p_user and montra.current_user_id() is not null
    and (p_user = montra.current_user_id()
      or exists (select 1 from montra.money_map_contacts c where c.owner_user_id = montra.current_user_id() and c.contact_user_id = p_user)
      or exists (select 1 from montra.money_map_contacts c where c.owner_user_id = p_user and c.contact_user_id = montra.current_user_id()
                 and c.status in ('invited','accepted')))
$$;
revoke all on function montra.money_map_party_name(uuid) from public;
grant execute on function montra.money_map_party_name(uuid) to montra_app, montra_worker;

-- "People who trust you": the caller's active contact rows (never the
-- sections or anything about the map's content) plus snapshots that
-- outlived their owner's account. p_contact narrows to one row.
create or replace function montra.money_map_contact_rows(p_contact uuid default null)
returns table (contact_id uuid, owner_user_id uuid, owner_name text, status text, map_state text, map_cycle integer,
  request_mode text, requested_this_cycle boolean, my_request_id uuid, blocked_until timestamptz, invited_at timestamptz,
  responded_at timestamptz, version integer, snapshot_id uuid, snapshot_kind text, snapshot_taken_at timestamptz)
language sql stable security definer set search_path = montra, pg_temp as $$
  select c.id, c.owner_user_id, coalesce(p.display_name, 'Someone'), c.status, m.state, m.cycle, m.request_mode,
    r.id is not null, r.id, c.request_blocked_until, c.invited_at, c.responded_at, c.version,
    s.id, s.kind, s.taken_at
  from montra.money_map_contacts c
  join montra.money_maps m on m.user_id = c.owner_user_id
  left join montra.profiles p on p.user_id = c.owner_user_id
  left join montra.money_map_requests r on r.contact_id = c.id and r.cycle = m.cycle and r.status = 'pending'
  left join lateral (select x.id, x.kind, x.taken_at from montra.money_map_snapshots x
                     where x.contact_id = c.id and x.contact_user_id = c.contact_user_id and x.revoked_at is null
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
revoke all on function montra.money_map_contact_rows(uuid) from public;
grant execute on function montra.money_map_contact_rows(uuid) to montra_app;

-- Locks the caller's active contact row and its map (serializes requests
-- by two contacts). False when it is not the caller's.
create or replace function montra.money_map_contact_lock(p_contact uuid) returns boolean
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
begin
  select c.owner_user_id into v_owner from montra.money_map_contacts c
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status in ('invited','accepted')
    and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id);
  if v_owner is null then
    return false;
  end if;
  perform 1 from montra.money_maps m where m.user_id = v_owner for update;
  perform 1 from montra.money_map_contacts c where c.id = p_contact for update;
  return true;
end $$;
revoke all on function montra.money_map_contact_lock(uuid) from public;
grant execute on function montra.money_map_contact_lock(uuid) to montra_app;

-- Accept or decline an invitation (from invited only). Returns the new
-- version, or null when it is not the caller's pending invitation.
create or replace function montra.money_map_contact_respond(p_contact uuid, p_accept boolean, p_at timestamptz) returns integer
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_version integer;
  v_owner uuid;
begin
  update montra.money_map_contacts c set status = case when p_accept then 'accepted' else 'declined' end,
    responded_at = p_at, version = c.version + 1
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status = 'invited'
  returning c.version, c.owner_user_id into v_version, v_owner;
  if v_version is null then
    return null;
  end if;
  insert into montra.money_map_access_log (owner_user_id, actor_user_id, contact_id, action, at)
  values (v_owner, montra.current_user_id(), p_contact, case when p_accept then 'accepted' else 'declined' end, p_at);
  return v_version;
end $$;
revoke all on function montra.money_map_contact_respond(uuid, boolean, timestamptz) from public;
grant execute on function montra.money_map_contact_respond(uuid, boolean, timestamptz) to montra_app;

-- Records "Request access" for the caller's accepted contact row while
-- contacts may request in cycle p_cycle (one per cycle: unique index).
-- Returns how many different contacts have a pending request this cycle,
-- or null when the caller may not request.
create or replace function montra.money_map_contact_request(p_contact uuid, p_id uuid, p_cycle integer, p_note bytea, p_note_key text,
  p_at timestamptz) returns integer
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
  v_count integer;
begin
  select c.owner_user_id into v_owner from montra.money_map_contacts c join montra.money_maps m on m.user_id = c.owner_user_id
  where c.id = p_contact and c.contact_user_id = montra.current_user_id() and c.status = 'accepted'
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
revoke all on function montra.money_map_contact_request(uuid, uuid, integer, bytea, text, timestamptz) from public;
grant execute on function montra.money_map_contact_request(uuid, uuid, integer, bytea, text, timestamptz) to montra_app;

-- Starts the waiting period (the owner's waiting_days from p_at) once
-- enough different contacts asked in this cycle (one, or two in
-- two_required mode). Returns whether it started.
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
    and m.state = 'contact_may_request' and m.cycle = p_cycle;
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
revoke all on function montra.money_map_contact_begin_waiting(uuid, integer, timestamptz) from public;
grant execute on function montra.money_map_contact_begin_waiting(uuid, integer, timestamptz) to montra_app;

-- The caller's live snapshot (released or shared now, not revoked, not
-- purged). Nothing for anyone else.
create or replace function montra.money_map_snapshot_read(p_snapshot uuid)
returns table (id uuid, owner_user_id uuid, owner_name text, contact_id uuid, kind text, sections text[], taken_at timestamptz,
  content_ciphertext bytea, content_key_id text)
language sql stable security definer set search_path = montra, pg_temp as $$
  select x.id, x.owner_user_id, x.owner_name, x.contact_id, x.kind, x.sections, x.taken_at, x.content_ciphertext, x.content_key_id
  from montra.money_map_snapshots x
  where x.id = p_snapshot and montra.current_user_id() is not null and x.contact_user_id = montra.current_user_id()
    and x.revoked_at is null and x.content_ciphertext is not null and (x.purge_after is null or x.purge_after > now())
    and (x.contact_id is null or exists (select 1 from montra.money_map_contacts c where c.id = x.contact_id
         and c.status = 'accepted' and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)))
$$;
revoke all on function montra.money_map_snapshot_read(uuid) from public;
grant execute on function montra.money_map_snapshot_read(uuid) to montra_app;

-- Logs the caller's view or download of their own live snapshot. Returns
-- false (nothing logged) for anything else.
create or replace function montra.money_map_snapshot_log(p_snapshot uuid, p_action text, p_at timestamptz) returns boolean
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  v_owner uuid;
  v_contact uuid;
begin
  if p_action not in ('viewed','downloaded') then
    return false;
  end if;
  select x.owner_user_id, x.contact_id into v_owner, v_contact from montra.money_map_snapshots x
  where x.id = p_snapshot and x.contact_user_id = montra.current_user_id() and x.revoked_at is null
    and x.content_ciphertext is not null and (x.purge_after is null or x.purge_after > now());
  if v_owner is null then
    return false;
  end if;
  insert into montra.money_map_access_log (owner_user_id, actor_user_id, contact_id, snapshot_id, action, at)
  values (v_owner, montra.current_user_id(), v_contact, p_snapshot, p_action, p_at);
  return true;
end $$;
revoke all on function montra.money_map_snapshot_log(uuid, text, timestamptz) from public;
grant execute on function montra.money_map_snapshot_log(uuid, text, timestamptz) to montra_app;
