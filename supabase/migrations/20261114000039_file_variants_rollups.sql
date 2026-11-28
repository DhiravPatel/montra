-- Production jobs round 10 (JOB-001): image previews, analytics daily
-- rollups and search indexing (docs/BACKGROUND_JOBS.md).
--
-- 1. file_variants: the derived images (thumb ≤ 256 px, preview ≤ 1024 px)
--    the files.preview job renders from ready, clean image uploads. The
--    rows are visible to whoever may see the parent file (the policy
--    re-applies the files policies through a subquery, so avatar, group
--    and community visibility carry over) and only the worker writes them.
--    Variants are derived data: they are deleted with the parent file and
--    are not part of the user export.
-- 2. analytics_daily: per (user, account, currency, day) sums of posted,
--    non-deleted transactions, recomputed day by day by the
--    analytics.rollup job from the ledger (never incremented). The API
--    reads them for series longer than 62 days when nothing of the user's
--    changed after analytics_rollup_state.rolled_through; otherwise it uses
--    the live query. Owner-only reads; worker-only writes.
-- 3. transactions.search_document: a stored tsvector (description, notes,
--    merchant name) kept by a trigger on insert and on changes to those
--    columns, and by the search.index job for backfill and merchant
--    renames. search_index_state records the job's watermark and the index
--    health (rows still without a document).
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Image variants
---------------------------------------------------------------------------
create table if not exists file_variants (
  file_id      uuid not null references files(id) on delete cascade,
  variant      text not null check (variant in ('thumb','preview')),
  content_type text not null check (content_type in ('image/jpeg','image/png')),
  width        integer not null check (width > 0),
  height       integer not null check (height > 0),
  bytes        bigint not null check (bytes >= 0),
  object_key   text not null check (object_key ~ '^[a-zA-Z0-9][a-zA-Z0-9._-]{0,35}$'),
  created_at   timestamptz not null default now(),
  primary key (file_id, variant)
);
create unique index if not exists file_variants_object_key on file_variants (object_key);
comment on table file_variants is
  'Derived images (thumb, preview) rendered by files.preview; deleted with the parent file, not exported.';

alter table file_variants enable row level security;
drop policy if exists worker_all on file_variants;
create policy worker_all on file_variants for all to montra_worker using (true) with check (true);
-- Visibility mirrors the parent file: the subquery runs under the caller's
-- files policies (owner, group member, profile viewer, community reader).
drop policy if exists app_file_variants_read on file_variants;
create policy app_file_variants_read on file_variants for select to montra_app
  using (exists (select 1 from montra.files f where f.id = file_variants.file_id and f.status <> 'deleted'));
revoke insert, update, delete on file_variants from montra_app;

---------------------------------------------------------------------------
-- 2. Analytics daily rollups
---------------------------------------------------------------------------
create table if not exists analytics_daily (
  user_id       uuid not null references users(id) on delete cascade,
  account_id    uuid not null references financial_accounts(id) on delete cascade,
  currency      text not null references currencies(code),
  day           date not null,
  income_minor  bigint not null default 0 check (income_minor >= 0),
  expense_minor bigint not null default 0 check (expense_minor >= 0),
  refund_minor  bigint not null default 0 check (refund_minor >= 0),
  tx_count      integer not null default 0 check (tx_count >= 0),
  income_count  integer not null default 0 check (income_count >= 0),
  spend_count   integer not null default 0 check (spend_count >= 0),
  updated_at    timestamptz not null default now(),
  primary key (user_id, day, account_id, currency)
);
comment on table analytics_daily is
  'Per user, account, currency and day sums of posted transactions, recomputed from the ledger by analytics.rollup (never a source of truth).';
comment on column analytics_daily.tx_count is 'All posted, non-deleted transactions of the day (every type).';
comment on column analytics_daily.income_count is 'Transactions of type income.';
comment on column analytics_daily.spend_count is 'Transactions of the spending types (expense, group_expense, refund, reimbursement).';

alter table analytics_daily enable row level security;
drop policy if exists worker_all on analytics_daily;
create policy worker_all on analytics_daily for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on analytics_daily;
create policy app_owner_read on analytics_daily for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on analytics_daily from montra_app;

create table if not exists analytics_rollup_state (
  user_id        uuid primary key references users(id) on delete cascade,
  rolled_through timestamptz not null,
  updated_at     timestamptz not null default now()
);
comment on table analytics_rollup_state is
  'When analytics.rollup last swept a user: rollups cover every transaction updated before rolled_through.';
alter table analytics_rollup_state enable row level security;
drop policy if exists worker_all on analytics_rollup_state;
create policy worker_all on analytics_rollup_state for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on analytics_rollup_state;
create policy app_owner_read on analytics_rollup_state for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on analytics_rollup_state from montra_app;

-- The staleness check ("anything of mine updated after rolled_through?")
-- and the per-user sweep ("days touched since the last sweep") both probe
-- a user's transactions by updated_at.
create index if not exists transactions_user_updated_idx on transactions (user_id, updated_at);
-- A transaction moved to another date leaves its old day stale; the sweep
-- finds those days in the audit trail (changes->'local_date'->>'from').
create index if not exists transaction_audit_moved_idx on transaction_audit_events (user_id, created_at)
  where changes ? 'local_date';

---------------------------------------------------------------------------
-- 3. Search document
---------------------------------------------------------------------------
alter table transactions add column if not exists search_document tsvector;
comment on column transactions.search_document is
  'Stored full-text document (simple config: description, notes, merchant name); trigger on insert/update, search.index backfills and follows merchant renames.';
create index if not exists transactions_search_document_idx on transactions using gin (search_document);
-- Rows still waiting for a document (backfill after this migration).
create index if not exists transactions_search_pending_idx on transactions (id) where search_document is null;

create or replace function montra.transaction_search_document(p_description text, p_notes text, p_merchant_id uuid)
returns tsvector
language sql stable security definer set search_path = montra, pg_temp as $$
  select to_tsvector('simple', concat_ws(' ', p_description, p_notes,
    (select m.name from montra.merchants m where m.id = p_merchant_id)))
$$;
revoke all on function montra.transaction_search_document(text, text, uuid) from public;
grant execute on function montra.transaction_search_document(text, text, uuid) to montra_app, montra_worker;

create or replace function montra.transactions_search_document_trigger() returns trigger
language plpgsql as $$
begin
  new.search_document := montra.transaction_search_document(new.description, new.notes, new.merchant_id);
  return new;
end $$;

drop trigger if exists transactions_search_document on montra.transactions;
create trigger transactions_search_document before insert or update of description, notes, merchant_id on montra.transactions
  for each row execute function montra.transactions_search_document_trigger();

create table if not exists search_index_state (
  id               smallint primary key default 1 check (id = 1),
  merchants_through timestamptz not null,
  pending          bigint not null default 0,
  indexed_at       timestamptz not null default now()
);
comment on table search_index_state is
  'search.index watermark (merchant renames applied up to merchants_through) and health (rows still without a search_document).';
alter table search_index_state enable row level security;
drop policy if exists worker_all on search_index_state;
create policy worker_all on search_index_state for all to montra_worker using (true) with check (true);
revoke all on search_index_state from montra_app;
