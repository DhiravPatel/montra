-- Quick Add (docs/WAVE4_FEATURES.md §3, docs/FEATURES.md §3.51, ADR-071):
-- templates and pinned favourites that record a frequent transaction in
-- one tap.
--
-- 1. quick_add_templates: what a transaction could hold and nothing more:
--    type (expense, income or transfer), the account (and the destination
--    account of a transfer), category, merchant, payment method, tags,
--    description, notes and an optional amount in the account's currency.
--    The account columns are foreign keys (accounts are archived or closed,
--    never deleted while their owner exists). Category, merchant, payment
--    method and tags are plain references, deliberately without foreign
--    keys: a category, tag or payment method can be deleted, and the
--    template must then say "needs fixing" (the API checks every reference
--    when the template is read and when it is used) instead of silently
--    losing a field. pinned_position (1..8, unique per person) orders the
--    favourites; the unique constraint is deferred so a reorder can swap
--    positions inside one transaction. usage_count and last_used_at count
--    one-tap uses.
-- 2. quick_add_settings: one row per person holding pins_version, the
--    optimistic version of the whole pinned list. Every pin, unpin and
--    reorder locks this row, checks the version it was sent and bumps it,
--    so two competing edits cannot both win and the 8-pin limit holds.
-- 3. quick_add_suggestion_dismissals: a "Save as a favourite?" suggestion
--    (type, merchant, category, amount, currency) the person dismissed for
--    good.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); a template can only point at the owner's own accounts;
-- deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Templates
---------------------------------------------------------------------------
create table if not exists quick_add_templates (
  id                uuid primary key default gen_random_uuid(),
  user_id           uuid not null references users(id) on delete cascade,
  name              text not null check (char_length(btrim(name)) between 1 and 40),
  type              text not null check (type in ('expense','income','transfer')),
  account_id        uuid not null references financial_accounts(id) on delete cascade,
  to_account_id     uuid references financial_accounts(id) on delete cascade,
  category_id       uuid,
  merchant_id       uuid,
  payment_method_id uuid,
  tag_ids           uuid[] not null default '{}' check (cardinality(tag_ids) <= 20),
  description       text check (char_length(description) between 1 and 500),
  notes             text check (char_length(notes) between 1 and 4000),
  amount_minor      bigint check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency          text not null references currencies(code),
  pinned_position   smallint check (pinned_position between 1 and 8),
  usage_count       integer not null default 0 check (usage_count >= 0),
  last_used_at      timestamptz,
  version           integer not null default 1 check (version > 0),
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint quick_add_templates_transfer check (
    (type = 'transfer') = (to_account_id is not null)
    and (to_account_id is null or to_account_id <> account_id)
    and (type <> 'transfer' or (category_id is null and merchant_id is null and payment_method_id is null and cardinality(tag_ids) = 0))),
  constraint quick_add_templates_pin_key unique (user_id, pinned_position) deferrable initially deferred
);
comment on table quick_add_templates is
  'Quick Add templates (private): the fields of a frequent expense, income or transfer. currency is the (source) account''s currency and the currency of amount_minor. Category, merchant, payment method and tag references carry no foreign key: they are checked when the template is read and used, and a missing or archived one marks the template "needs fixing". pinned_position 1..8 orders the favourites (at most 8 per person).';
comment on column quick_add_templates.amount_minor is
  'Optional. Without it the person is asked for the amount at use time. A transfer between accounts in different currencies always asks for the amount received.';
comment on column quick_add_templates.usage_count is
  'How many times the template recorded a transaction (an Undo does not lower it).';
create index if not exists quick_add_templates_user_idx on quick_add_templates (user_id, created_at);
create index if not exists quick_add_templates_account_idx on quick_add_templates (account_id);
create index if not exists quick_add_templates_to_account_idx on quick_add_templates (to_account_id) where to_account_id is not null;

drop trigger if exists touch_updated_at on quick_add_templates;
create trigger touch_updated_at before update on quick_add_templates for each row execute function montra.touch_updated_at();

alter table quick_add_templates enable row level security;
drop policy if exists worker_all on quick_add_templates;
create policy worker_all on quick_add_templates for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on quick_add_templates;
create policy app_owner_read on quick_add_templates for select to montra_app using (user_id = montra.current_user_id());
-- A template may only point at the owner's own accounts.
drop policy if exists app_owner_insert on quick_add_templates;
create policy app_owner_insert on quick_add_templates for insert to montra_app with check (
  user_id = montra.current_user_id()
  and exists (select 1 from montra.financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id())
  and (to_account_id is null
       or exists (select 1 from montra.financial_accounts a where a.id = to_account_id and a.user_id = montra.current_user_id())));
drop policy if exists app_owner_update on quick_add_templates;
create policy app_owner_update on quick_add_templates for update to montra_app
  using (user_id = montra.current_user_id())
  with check (
    user_id = montra.current_user_id()
    and exists (select 1 from montra.financial_accounts a where a.id = account_id and a.user_id = montra.current_user_id())
    and (to_account_id is null
         or exists (select 1 from montra.financial_accounts a where a.id = to_account_id and a.user_id = montra.current_user_id())));
drop policy if exists app_owner_delete on quick_add_templates;
create policy app_owner_delete on quick_add_templates for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 2. The pinned list's version
---------------------------------------------------------------------------
create table if not exists quick_add_settings (
  user_id      uuid primary key references users(id) on delete cascade,
  pins_version integer not null default 1 check (pins_version > 0),
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now()
);
comment on table quick_add_settings is
  'Quick Add (private): pins_version is the optimistic version of the person''s whole pinned list; pin, unpin and reorder lock this row, compare the version and bump it.';

drop trigger if exists touch_updated_at on quick_add_settings;
create trigger touch_updated_at before update on quick_add_settings for each row execute function montra.touch_updated_at();

alter table quick_add_settings enable row level security;
drop policy if exists worker_all on quick_add_settings;
create policy worker_all on quick_add_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on quick_add_settings;
create policy app_owner_read on quick_add_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on quick_add_settings;
create policy app_owner_insert on quick_add_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on quick_add_settings;
create policy app_owner_update on quick_add_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- The version row lives as long as the account.
revoke delete on quick_add_settings from montra_app;

---------------------------------------------------------------------------
-- 3. Dismissed suggestions
---------------------------------------------------------------------------
create table if not exists quick_add_suggestion_dismissals (
  id           uuid primary key default gen_random_uuid(),
  user_id      uuid not null references users(id) on delete cascade,
  type         text not null check (type in ('expense','income')),
  merchant_id  uuid not null,
  category_id  uuid not null,
  amount_minor bigint not null check (amount_minor > 0),
  currency     text not null references currencies(code),
  created_at   timestamptz not null default now(),
  constraint quick_add_suggestion_dismissals_key unique (user_id, type, merchant_id, category_id, amount_minor, currency)
);
comment on table quick_add_suggestion_dismissals is
  'Quick Add (private): a "Save as a favourite?" suggestion (same type, merchant, category and amount) the person dismissed; it is never offered again.';

alter table quick_add_suggestion_dismissals enable row level security;
drop policy if exists worker_all on quick_add_suggestion_dismissals;
create policy worker_all on quick_add_suggestion_dismissals for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on quick_add_suggestion_dismissals;
create policy app_owner_read on quick_add_suggestion_dismissals for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on quick_add_suggestion_dismissals;
create policy app_owner_insert on quick_add_suggestion_dismissals for insert to montra_app with check (user_id = montra.current_user_id());
-- A dismissal is for good: the API role neither changes nor deletes it.
revoke update, delete on quick_add_suggestion_dismissals from montra_app;

---------------------------------------------------------------------------
-- Suggestions read a person's recent transactions by merchant, category and
-- amount: the existing (user_id, local_date) index bounds the scan to the
-- 60-day window, so no new index on transactions is needed.
---------------------------------------------------------------------------
