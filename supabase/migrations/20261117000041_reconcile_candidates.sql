-- Reconciliation candidates as a background job (JOB-001 "reconciliation
-- candidates", spec §11; docs/BACKGROUND_JOBS.md).
--
-- The reconciliation.candidates job computes an account's suggested matches
-- (statement_to_ledger, pending_to_posted, manual_to_imported) off the
-- request path and stores them here. Each stored set records the inputs it
-- was computed from: input_hash is a SHA-256 over every value of the
-- statement rows and transactions the matcher read (ids, dates, amounts,
-- directions, descriptions, references, statuses, sources), the account
-- currency, the kind, the import scope and the matcher version. The API
-- loads the same inputs, hashes them and serves the stored set only when
-- the hash and algo_version are equal; otherwise it computes the
-- candidates live, exactly as before. Stored candidates are therefore never
-- stale and always equal the live result.
--
-- Derived data: owner-only reads for the API role, worker-only writes,
-- deleted with the account, the import batch or the user, and not part of
-- the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create table if not exists reconciliation_candidate_sets (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  account_id       uuid not null references financial_accounts(id) on delete cascade,
  batch_id         uuid references import_batches(id) on delete cascade,
  kind             text not null check (kind in ('statement_to_ledger','pending_to_posted','manual_to_imported')),
  algo_version     integer not null check (algo_version > 0),
  input_hash       text not null check (input_hash ~ '^[0-9a-f]{64}$'),
  params           jsonb not null default '{}'::jsonb,
  left_count       integer not null default 0 check (left_count >= 0),
  right_count      integer not null default 0 check (right_count >= 0),
  candidate_count  integer not null default 0 check (candidate_count >= 0),
  duration_ms      integer not null default 0 check (duration_ms >= 0),
  computed_at      timestamptz not null default now(),
  checked_at       timestamptz not null default now(),
  constraint reconciliation_candidate_sets_batch_kind check (batch_id is null or kind = 'statement_to_ledger')
);
comment on table reconciliation_candidate_sets is
  'One stored candidate computation per account, kind and import scope (batch_id null = the whole account), written by reconciliation.candidates; served only while input_hash equals the hash of the current inputs.';
comment on column reconciliation_candidate_sets.input_hash is
  'SHA-256 (hex) of the matcher inputs: algo version, kind, currency, scope and every statement row and transaction value read.';
comment on column reconciliation_candidate_sets.params is
  'The parameters the set was computed with: thresholds (min_confidence_milli, max_parts, max_date_distance_days) and input limits.';
comment on column reconciliation_candidate_sets.checked_at is
  'When the job last confirmed the inputs were unchanged (the hourly sweep skips sets checked after the latest input change).';

create unique index if not exists reconciliation_candidate_sets_scope_key on reconciliation_candidate_sets
  (account_id, kind, coalesce(batch_id, '00000000-0000-0000-0000-000000000000'::uuid));
create index if not exists reconciliation_candidate_sets_user_idx on reconciliation_candidate_sets (user_id);
create index if not exists reconciliation_candidate_sets_batch_idx on reconciliation_candidate_sets (batch_id) where batch_id is not null;

alter table reconciliation_candidate_sets enable row level security;
drop policy if exists worker_all on reconciliation_candidate_sets;
create policy worker_all on reconciliation_candidate_sets for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reconciliation_candidate_sets;
create policy app_owner_read on reconciliation_candidate_sets for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on reconciliation_candidate_sets from montra_app;

create table if not exists reconciliation_candidates (
  set_id           uuid not null references reconciliation_candidate_sets(id) on delete cascade,
  position         integer not null check (position >= 0),
  user_id          uuid not null references users(id) on delete cascade,
  account_id       uuid not null references financial_accounts(id) on delete cascade,
  kind             text not null check (kind in ('statement_to_ledger','pending_to_posted','manual_to_imported')),
  cardinality      text not null check (cardinality in ('one_to_one','one_to_many')),
  left_side        text not null check (left_side in ('statement','ledger')),
  left_id          uuid not null,
  right_ids        uuid[] not null check (cardinality(right_ids) >= 1),
  confidence_milli integer not null check (confidence_milli between 0 and 1000),
  days_apart       integer not null check (days_apart >= 0),
  reason_codes     text[] not null default '{}',
  reasons          jsonb not null default '[]'::jsonb,
  reason_params    jsonb not null default '{}'::jsonb,
  primary key (set_id, position)
);
comment on table reconciliation_candidates is
  'The suggested matches of a reconciliation_candidate_sets row, in response order: the left record (statement row or transaction), the ledger transactions on the right, the score (thousandths), reason codes with their English texts and parameters.';

create index if not exists reconciliation_candidates_user_idx on reconciliation_candidates (user_id);
create index if not exists reconciliation_candidates_account_idx on reconciliation_candidates (account_id);

alter table reconciliation_candidates enable row level security;
drop policy if exists worker_all on reconciliation_candidates;
create policy worker_all on reconciliation_candidates for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reconciliation_candidates;
create policy app_owner_read on reconciliation_candidates for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on reconciliation_candidates from montra_app;

-- The hourly sweep looks for statement rows changed since an account's
-- sets were last checked (transactions use transactions_user_updated_idx).
create index if not exists import_rows_user_updated_idx on import_rows (user_id, updated_at);
