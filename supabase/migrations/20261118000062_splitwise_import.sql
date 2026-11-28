-- Import from Splitwise (docs/WAVE3_FEATURES.md §7, docs/FEATURES.md §3.46,
-- ADR-063): a group admin uploads a Splitwise group export (CSV), maps each
-- Splitwise name to a current member, checks a preview whose per-member
-- balances must equal the file's "Total balance" row, and confirms. The rows
-- become ordinary group expenses and confirmed settlements written by the
-- group services, so balances, simplified debts and personal links work as
-- for any other record.
--
-- 1. files.purpose gains 'splitwise_import' (extended in place, keeping
--    whatever values other migrations added).
-- 2. splitwise_import_batches: one upload into one group: the file and its
--    SHA-256, the parser version, the parsed rows while it is a draft
--    (cleared once imported or discarded), the member mapping, the rates
--    entered per currency, the preview summary frozen at import time and
--    the import/undo stamps. A file can be imported into a group once
--    (unique while imported; an undone batch frees it).
-- 3. splitwise_import_rows: one row per record written, with the row
--    fingerprint (content + occurrence) so the same rows are never imported
--    twice into a group, and the group expense or settlement it became.
--    Undo marks the rows inactive (freeing the fingerprints) and removes the
--    records (expenses deleted, settlements voided: history is kept).
--
-- RLS: members of the group read its batches and rows; only group admins
-- create or change them (the API also checks and answers 404 to
-- non-members). Batches are never deleted by the app.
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
    ('montra.files', 'files_purpose_check', 'splitwise_import')) as v(tbl, con, val)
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
-- 2. Batches
---------------------------------------------------------------------------
create table if not exists splitwise_import_batches (
  id              uuid primary key default gen_random_uuid(),
  group_id        uuid not null references groups(id) on delete cascade,
  created_by      uuid references users(id) on delete set null,
  file_id         uuid references files(id) on delete set null,
  file_name       text check (char_length(file_name) <= 255),
  file_sha256     text not null check (file_sha256 ~ '^[0-9a-f]{64}$'),
  parser_version  text not null check (char_length(parser_version) between 1 and 40),
  status          text not null default 'draft' check (status in ('draft','imported','undone','discarded')),
  parsed          jsonb,
  member_map      jsonb not null default '{}'::jsonb,
  rates           jsonb not null default '{}'::jsonb,
  summary         jsonb not null default '{}'::jsonb,
  expense_count   integer not null default 0 check (expense_count >= 0),
  payment_count   integer not null default 0 check (payment_count >= 0),
  skipped_count   integer not null default 0 check (skipped_count >= 0),
  imported_count  integer not null default 0 check (imported_count >= 0),
  imported_by     uuid references users(id) on delete set null,
  imported_at     timestamptz,
  undone_by       uuid references users(id) on delete set null,
  undone_at       timestamptz,
  version         integer not null default 1,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  constraint splitwise_import_batches_imported check ((status in ('imported','undone')) = (imported_at is not null)),
  constraint splitwise_import_batches_undone check ((status = 'undone') = (undone_at is not null)),
  constraint splitwise_import_batches_parsed check (status = 'draft' or parsed is null)
);
comment on table splitwise_import_batches is
  'Import from Splitwise (ADR-063): one uploaded group export into one group: draft (parsed rows, mapping, rates) → imported → undone, or discarded.';
comment on column splitwise_import_batches.parsed is
  'The parsed file (domain/splitwise) while the batch is a draft; cleared once imported or discarded.';
comment on column splitwise_import_batches.member_map is
  'Splitwise name → group member user id, as confirmed by the admin.';
comment on column splitwise_import_batches.rates is
  'Currency → rate (group-currency units per unit) entered once per currency for rows in other currencies; disclosed on the records.';
comment on column splitwise_import_batches.summary is
  'Preview frozen at import time: counts, date range, currencies and the per-member comparison with the Total balance row.';
create index if not exists splitwise_import_batches_group_idx on splitwise_import_batches (group_id, created_at desc);
create index if not exists splitwise_import_batches_created_by_idx on splitwise_import_batches (created_by) where created_by is not null;
create unique index if not exists splitwise_import_batches_file_once on splitwise_import_batches (group_id, file_sha256)
  where status = 'imported';

drop trigger if exists touch_updated_at on splitwise_import_batches;
create trigger touch_updated_at before update on splitwise_import_batches for each row execute function montra.touch_updated_at();

alter table splitwise_import_batches enable row level security;
drop policy if exists worker_all on splitwise_import_batches;
create policy worker_all on splitwise_import_batches for all to montra_worker using (true) with check (true);
drop policy if exists app_group_select on splitwise_import_batches;
create policy app_group_select on splitwise_import_batches for select to montra_app using (montra.is_group_member(group_id));
drop policy if exists app_admin_insert on splitwise_import_batches;
create policy app_admin_insert on splitwise_import_batches for insert to montra_app
  with check (montra.is_group_admin(group_id) and created_by = montra.current_user_id());
drop policy if exists app_admin_update on splitwise_import_batches;
create policy app_admin_update on splitwise_import_batches for update to montra_app
  using (montra.is_group_admin(group_id)) with check (montra.is_group_admin(group_id));
revoke delete on splitwise_import_batches from montra_app;

---------------------------------------------------------------------------
-- 3. Imported rows (idempotency and undo)
---------------------------------------------------------------------------
create table if not exists splitwise_import_rows (
  batch_id       uuid not null references splitwise_import_batches(id) on delete cascade,
  group_id       uuid not null references groups(id) on delete cascade,
  row_number     integer not null check (row_number > 0),
  fingerprint    text not null check (fingerprint ~ '^[0-9a-f]{64}$'),
  kind           text not null check (kind in ('expense','net_expense','payment')),
  expense_id     uuid references group_expenses(id) on delete cascade,
  settlement_id  uuid references settlements(id) on delete cascade,
  active         boolean not null default true,
  created_at     timestamptz not null default now(),
  primary key (batch_id, row_number),
  constraint splitwise_import_rows_one_record check ((expense_id is null) <> (settlement_id is null)),
  constraint splitwise_import_rows_kind check ((kind = 'payment') = (settlement_id is not null))
);
comment on table splitwise_import_rows is
  'One Splitwise row written as a group expense or settlement. Active rows hold their fingerprint in the group so the same rows are never imported twice; undo deactivates them.';
create unique index if not exists splitwise_import_rows_fingerprint_once on splitwise_import_rows (group_id, fingerprint) where active;
create unique index if not exists splitwise_import_rows_expense_idx on splitwise_import_rows (expense_id) where expense_id is not null;
create unique index if not exists splitwise_import_rows_settlement_idx on splitwise_import_rows (settlement_id) where settlement_id is not null;

alter table splitwise_import_rows enable row level security;
drop policy if exists worker_all on splitwise_import_rows;
create policy worker_all on splitwise_import_rows for all to montra_worker using (true) with check (true);
drop policy if exists app_group_select on splitwise_import_rows;
create policy app_group_select on splitwise_import_rows for select to montra_app using (montra.is_group_member(group_id));
drop policy if exists app_admin_insert on splitwise_import_rows;
create policy app_admin_insert on splitwise_import_rows for insert to montra_app with check (montra.is_group_admin(group_id));
drop policy if exists app_admin_update on splitwise_import_rows;
create policy app_admin_update on splitwise_import_rows for update to montra_app
  using (montra.is_group_admin(group_id)) with check (montra.is_group_admin(group_id));
revoke delete on splitwise_import_rows from montra_app;
