-- Privacy-preserving contact discovery (FRND-003, spec §4.15): people who
-- gave the contacts_discovery consent can be found by other consenting
-- people who already have their email address or phone number, without any
-- contact list ever reaching the server.
--
-- What is stored: per consenting user, at most one row per identifier kind
-- (their own verified email, their own profile phone number) holding
--   HMAC-SHA256(server pepper, SHA-256(normalized identifier))
-- The pepper (SOCIAL_CONTACT_HASH_KEY) never leaves the API process, so a
-- copy of this table cannot be reversed to phone numbers by dictionary
-- (phone numbers have low entropy; the pepper is what protects them). Raw
-- client hashes are never persisted; uploaded contact lists are matched in
-- memory and discarded.
--
-- Access:
--   montra_app     owner-only rows (apply_owner_rls): a user can see and
--                  maintain their own hashes and nobody else's. Matching goes
--                  through montra.match_contact_hashes (SECURITY DEFINER),
--                  which returns the user ids and minimal profiles of
--                  consenting, active, non-blocked users whose stored hash
--                  equals one of the submitted hashes, never a hash, so the
--                  API role cannot scan the table.
--   montra_worker  all rows (export, deletion, retention).
--
-- Two-sided opt-in: both the caller and the found person must hold an
-- active contacts_discovery consent of the version that covers matching.
-- Consents to the earlier wording ("recorded only: there is no contact
-- upload or matching feature") are withdrawn here, so nobody becomes
-- findable without agreeing to the new wording.
--
-- Profiles gain an optional phone_number (E.164, "the number you entered";
-- Montra sends no verification SMS). Triggers delete a user's email hash
-- when their email changes or is no longer verified, and their phone hash
-- when the profile phone number changes; the API re-derives hashes from the
-- current values (it holds the pepper, the database does not).
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

alter table profiles add column if not exists phone_number text;
do $$ begin
  if not exists (select 1 from pg_constraint where conname = 'profiles_phone_number_e164') then
    alter table profiles add constraint profiles_phone_number_e164
      check (phone_number is null or phone_number ~ '^\+[1-9][0-9]{7,14}$');
  end if;
end $$;
comment on column profiles.phone_number is
  'Optional phone number the user entered, in E.164; not verified by SMS. Used only to be found by contacts (hashed in user_contact_hashes) and shown to the owner.';

create table if not exists user_contact_hashes (
  user_id    uuid  not null references users(id) on delete cascade,
  kind       text  not null check (kind in ('email', 'phone')),
  hash       bytea not null check (octet_length(hash) = 32),
  created_at timestamptz not null default now(),
  primary key (user_id, kind)
);
-- Matching looks up submitted hashes; several users may share a phone number.
create index if not exists user_contact_hashes_hash_idx on user_contact_hashes (hash);
comment on table user_contact_hashes is
  'Contact discovery (FRND-003): per consenting user, HMAC-SHA256(server pepper, SHA-256(normalized email or phone)). Never the identifier, never a client hash; matched only through montra.match_contact_hashes.';
comment on column user_contact_hashes.kind is 'email: the verified account email; phone: the profile phone number';
comment on column user_contact_hashes.hash is 'HMAC-SHA256 under SOCIAL_CONTACT_HASH_KEY of the SHA-256 of the normalized identifier (32 bytes)';

do $$ begin
  if not exists (select 1 from pg_policies where schemaname = 'montra' and tablename = 'user_contact_hashes' and policyname = 'app_owner_all') then
    perform montra.apply_owner_rls('user_contact_hashes', 'user_id');
  end if;
end $$;

-- Who is findable: active account, active consent of the matching wording.
create or replace function montra.contact_discovery_active(p_user uuid, p_consent_version text) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select exists (select 1 from montra.users u where u.id = p_user and u.status = 'active')
     and exists (select 1 from montra.user_consents c
                 where c.user_id = p_user and c.consent_type = 'contacts_discovery' and c.revoked_at is null
                   and c.scope is null and c.version >= p_consent_version)
$$;
revoke all on function montra.contact_discovery_active(uuid, text) from public;
grant execute on function montra.contact_discovery_active(uuid, text) to montra_app, montra_worker;

-- Matches the caller's (peppered) contact hashes against findable people.
-- Returns one row per matched person (email preferred when both kinds
-- match): their user id, how they matched, and the minimal profile (display
-- name, avatar; the username only when they also opted into username
-- discovery). Never the hash. Requires a signed-in caller who holds the
-- consent themselves; blocks hide both ways; the caller never matches
-- themselves. At most 500 hashes per call.
create or replace function montra.match_contact_hashes(p_hashes bytea[], p_consent_version text)
returns table (user_id uuid, matched_by text, display_name text, username text, avatar_file_id uuid)
language plpgsql stable security definer set search_path = montra, pg_temp as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null or not montra.contact_discovery_active(me, p_consent_version) then
    raise exception 'contact discovery consent required' using errcode = '42501';
  end if;
  if coalesce(array_length(p_hashes, 1), 0) > 500 then
    raise exception 'too many hashes' using errcode = '22023';
  end if;
  return query
    select distinct on (h.user_id) h.user_id, h.kind, p.display_name,
           case when p.discoverable_by_username then p.username end, p.avatar_file_id
    from montra.user_contact_hashes h
    join montra.profiles p on p.user_id = h.user_id
    where h.hash = any (p_hashes)
      and h.user_id <> me
      and montra.contact_discovery_active(h.user_id, p_consent_version)
      and not montra.is_blocked_between(me, h.user_id)
    order by h.user_id, (h.kind = 'email') desc;
end
$$;
revoke all on function montra.match_contact_hashes(bytea[], text) from public;
grant execute on function montra.match_contact_hashes(bytea[], text) to montra_app;

-- A changed or unverified email invalidates the stored email hash; the API
-- derives a new one from the current verified address.
create or replace function montra.users_contact_hash_sync() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  if new.email_normalized is distinct from old.email_normalized
     or (new.email_verified_at is null and old.email_verified_at is not null)
     or (new.status <> 'active' and old.status = 'active') then
    delete from montra.user_contact_hashes where user_id = new.id and kind = 'email';
  end if;
  if new.status <> 'active' and old.status = 'active' then
    delete from montra.user_contact_hashes where user_id = new.id;
  end if;
  return new;
end
$$;
drop trigger if exists users_contact_hash_sync on users;
create trigger users_contact_hash_sync after update of email_normalized, email_verified_at, status on users
  for each row execute function montra.users_contact_hash_sync();

-- A changed phone number invalidates the stored phone hash.
create or replace function montra.profiles_contact_hash_sync() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  if new.phone_number is distinct from old.phone_number then
    delete from montra.user_contact_hashes where user_id = new.user_id and kind = 'phone';
  end if;
  return new;
end
$$;
drop trigger if exists profiles_contact_hash_sync on profiles;
create trigger profiles_contact_hash_sync after update of phone_number on profiles
  for each row execute function montra.profiles_contact_hash_sync();

-- Consents to the earlier wording do not cover matching; withdraw them.
update user_consents set revoked_at = now()
where consent_type = 'contacts_discovery' and revoked_at is null and version < '2026-11-16';
