-- Passkeys (WebAuthn) and Google sign-in (OIDC) for AUTH-014.
--
--   * webauthn_credentials: one row per registered passkey (credential id,
--     COSE public key, sign counter, AAGUID, transports, nickname). Owner-only
--     RLS for the API role; the worker never touches it. Sign-in looks the
--     credential up before a user is known through a SECURITY DEFINER
--     function, like the other pre-authentication lookups (migration
--     20261104000002).
--   * webauthn_challenges: single-use ceremony state (5-minute TTL). Rows
--     for discoverable sign-in have no user, so the API role may read and
--     consume rows by their hashed id; the worker deletes expired rows in
--     platform.retention_cleanup.
--   * user_identities: linked external identities (provider + subject).
--     Owner-only RLS; sign-in resolves (provider, subject) through a
--     SECURITY DEFINER function.
--   * oauth_states: authorization-code flow state (state, nonce, PKCE
--     verifier, intent, client kind), 10-minute TTL, single use.
--
-- Forward-only and idempotent.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- Passkeys
---------------------------------------------------------------------------

create table if not exists webauthn_credentials (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  credential_id    bytea not null check (octet_length(credential_id) between 16 and 1023),
  public_key       bytea not null,
  attestation_type text not null default 'none',
  aaguid           uuid,
  transports       text[] not null default '{}',
  sign_count       bigint not null default 0 check (sign_count >= 0),
  backup_eligible  boolean not null default false,
  backup_state     boolean not null default false,
  user_verified    boolean not null default false,
  nickname         text not null check (char_length(nickname) between 1 and 60),
  created_at       timestamptz not null default now(),
  last_used_at     timestamptz,
  updated_at       timestamptz not null default now()
);
create unique index if not exists webauthn_credentials_credential_id_key on webauthn_credentials (credential_id);
create index if not exists webauthn_credentials_user_idx on webauthn_credentials (user_id, created_at);
drop trigger if exists touch_updated_at on webauthn_credentials;
select add_touch_trigger('webauthn_credentials');
alter table webauthn_credentials enable row level security;
drop policy if exists app_owner_all on webauthn_credentials;
create policy app_owner_all on webauthn_credentials for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- No worker policy: background jobs never read or change passkeys.
revoke all on webauthn_credentials from montra_worker;

create table if not exists webauthn_challenges (
  id            uuid primary key default gen_random_uuid(),
  token_hash    bytea not null,
  user_id       uuid references users(id) on delete cascade,
  purpose       text not null check (purpose in ('registration','authentication','reauthentication')),
  session_data  jsonb not null,
  client_kind   text not null default 'unknown',
  expires_at    timestamptz not null,
  consumed_at   timestamptz,
  created_at    timestamptz not null default now()
);
create unique index if not exists webauthn_challenges_token_hash_key on webauthn_challenges (token_hash);
create index if not exists webauthn_challenges_expires_idx on webauthn_challenges (expires_at);
alter table webauthn_challenges enable row level security;
drop policy if exists worker_all on webauthn_challenges;
create policy worker_all on webauthn_challenges for all to montra_worker using (true) with check (true);
drop policy if exists app_challenges on webauthn_challenges;
create policy app_challenges on webauthn_challenges for all to montra_app using (true) with check (true);
revoke delete on webauthn_challenges from montra_app;

---------------------------------------------------------------------------
-- Linked identities (Google)
---------------------------------------------------------------------------

create table if not exists user_identities (
  id             uuid primary key default gen_random_uuid(),
  user_id        uuid not null references users(id) on delete cascade,
  provider       text not null check (provider in ('google')),
  subject        text not null check (char_length(subject) between 1 and 255),
  email          text check (char_length(email) <= 320),
  email_verified boolean not null default false,
  created_at     timestamptz not null default now(),
  last_used_at   timestamptz
);
create unique index if not exists user_identities_provider_subject_key on user_identities (provider, subject);
create unique index if not exists user_identities_user_provider_key on user_identities (user_id, provider);
alter table user_identities enable row level security;
drop policy if exists app_owner_all on user_identities;
create policy app_owner_all on user_identities for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists worker_all on user_identities;
create policy worker_all on user_identities for all to montra_worker using (true) with check (true);

create table if not exists oauth_states (
  id                       uuid primary key default gen_random_uuid(),
  provider                 text not null check (provider in ('google')),
  intent                   text not null check (intent in ('sign_in','sign_up','link')),
  state_hash               bytea not null,
  nonce_hash               bytea not null,
  code_verifier_ciphertext bytea not null,
  key_id                   text not null,
  user_id                  uuid references users(id) on delete cascade,
  client_kind              text not null default 'unknown',
  redirect_uri             text not null,
  payload                  jsonb not null default '{}'::jsonb,
  expires_at               timestamptz not null,
  consumed_at              timestamptz,
  created_at               timestamptz not null default now()
);
create unique index if not exists oauth_states_state_hash_key on oauth_states (state_hash);
create index if not exists oauth_states_expires_idx on oauth_states (expires_at);
alter table oauth_states enable row level security;
drop policy if exists worker_all on oauth_states;
create policy worker_all on oauth_states for all to montra_worker using (true) with check (true);
drop policy if exists app_oauth_states on oauth_states;
create policy app_oauth_states on oauth_states for all to montra_app using (true) with check (true);
revoke delete on oauth_states from montra_app;

---------------------------------------------------------------------------
-- Pre-authentication lookups (SECURITY DEFINER), minimum fields only.
---------------------------------------------------------------------------

-- A passkey by credential id, with the account facts sign-in needs.
create or replace function montra.auth_lookup_passkey(p_credential_id bytea)
returns table (credential_uuid uuid, user_id uuid, public_key bytea, attestation_type text, aaguid uuid,
               transports text[], sign_count bigint, backup_eligible boolean, backup_state boolean,
               user_verified boolean, user_status text, locked_until timestamptz, email_verified_at timestamptz)
language sql stable security definer set search_path = montra, pg_temp as $$
  select c.id, c.user_id, c.public_key, c.attestation_type, c.aaguid, c.transports, c.sign_count,
         c.backup_eligible, c.backup_state, c.user_verified, u.status, u.locked_until, u.email_verified_at
  from montra.webauthn_credentials c join montra.users u on u.id = c.user_id
  where c.credential_id = p_credential_id
$$;

-- Credential descriptors of an account (email hint on the sign-in page).
create or replace function montra.auth_lookup_passkeys_by_email(p_email_normalized text)
returns table (credential_id bytea, transports text[])
language sql stable security definer set search_path = montra, pg_temp as $$
  select c.credential_id, c.transports
  from montra.webauthn_credentials c join montra.users u on u.id = c.user_id
  where u.email_normalized = p_email_normalized and u.status = 'active'
$$;

-- A linked identity by provider and subject.
create or replace function montra.auth_lookup_identity(p_provider text, p_subject text)
returns table (identity_id uuid, user_id uuid, user_status text, locked_until timestamptz)
language sql stable security definer set search_path = montra, pg_temp as $$
  select i.id, i.user_id, u.status, u.locked_until
  from montra.user_identities i join montra.users u on u.id = i.user_id
  where i.provider = p_provider and i.subject = p_subject
$$;

revoke all on function montra.auth_lookup_passkey(bytea) from public;
revoke all on function montra.auth_lookup_passkeys_by_email(text) from public;
revoke all on function montra.auth_lookup_identity(text, text) from public;
grant execute on function montra.auth_lookup_passkey(bytea) to montra_app;
grant execute on function montra.auth_lookup_passkeys_by_email(text) to montra_app;
grant execute on function montra.auth_lookup_identity(text, text) to montra_app;
