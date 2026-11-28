-- Convert to transfer (spec §20B.11, ADR-051): an expense in one of a
-- user's accounts and an income of the same amount in another, typically
-- imported from two statements, are re-linked into one transfer so
-- analytics stop counting them as spending and income. Bookkeeping only:
-- no money moves and no payment is initiated.
--
-- Representation (docs/DECISIONS.md ADR-051): the two existing rows are
-- kept (same id, account, amount, date, status, ledger entries, import link
-- and source fingerprint, so balances are unchanged and re-importing either
-- statement still recognizes them). They become type 'transfer' with a
-- transfer_id pointing at a new transfers row; their categories are cleared
-- (transfers are uncategorized) and recorded here so "undo conversion"
-- restores both originals exactly.
--
-- 1. transfers.status gains 'unconverted': an undone conversion keeps its
--    transfers row (the API role cannot delete transfers) as history; its
--    legs are back to expense and income and no longer reference it.
-- 2. transaction_audit_events.action gains 'converted_to_transfer' and
--    'conversion_undone' (one event per leg for each action).
-- 3. transfer_conversions: one row per conversion with what each leg was
--    before (type, category). At most one active conversion per leg.
--    Owner-only reads; the API role inserts and updates (undo) its own rows
--    and never deletes; the worker has system scope.
-- 4. transfer_pair_dismissals: suggestions the user dismissed (durable; the
--    pair is not suggested again). Owner-only reads; the API role inserts
--    its own rows and never updates or deletes them.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Transfer status
---------------------------------------------------------------------------
alter table montra.transfers drop constraint if exists transfers_status_check;
alter table montra.transfers add constraint transfers_status_check
  check (status in ('posted','voided','unconverted'));

---------------------------------------------------------------------------
-- 2. Transaction audit actions
---------------------------------------------------------------------------
alter table montra.transaction_audit_events drop constraint if exists transaction_audit_events_action_check;
alter table montra.transaction_audit_events add constraint transaction_audit_events_action_check
  check (action in ('created','updated','voided','restored','refund_added','reimbursement_added',
    'reconciled','unreconciled','attachment_added','attachment_removed','bulk_updated','duplicated',
    'imported','rule_categorized','receipt_linked','tags_changed','converted_to_transfer','conversion_undone'));

---------------------------------------------------------------------------
-- 3. Conversions
---------------------------------------------------------------------------
create table if not exists transfer_conversions (
  id                        uuid primary key default gen_random_uuid(),
  user_id                   uuid not null references users(id) on delete cascade,
  transfer_id               uuid not null references transfers(id) on delete cascade,
  from_transaction_id       uuid not null references transactions(id) on delete cascade,
  to_transaction_id         uuid not null references transactions(id) on delete cascade,
  from_previous_type        text not null check (from_previous_type = 'expense'),
  to_previous_type          text not null check (to_previous_type = 'income'),
  from_previous_category_id uuid references categories(id) on delete set null,
  to_previous_category_id   uuid references categories(id) on delete set null,
  origin                    text not null check (origin in ('suggestion','manual')),
  status                    text not null default 'active' check (status in ('active','undone')),
  undone_at                 timestamptz,
  created_at                timestamptz not null default now(),
  updated_at                timestamptz not null default now(),
  constraint transfer_conversions_distinct_legs check (from_transaction_id <> to_transaction_id),
  constraint transfer_conversions_undone_at check ((status = 'undone') = (undone_at is not null))
);
comment on table transfer_conversions is
  'Expense + income pairs re-linked into a transfer (convert to transfer) with each leg''s previous type and category, so undo restores them exactly.';
create unique index if not exists transfer_conversions_transfer_key on transfer_conversions (transfer_id);
create unique index if not exists transfer_conversions_from_active_key on transfer_conversions (from_transaction_id) where status = 'active';
create unique index if not exists transfer_conversions_to_active_key on transfer_conversions (to_transaction_id) where status = 'active';
create index if not exists transfer_conversions_user_idx on transfer_conversions (user_id, created_at desc);

drop trigger if exists touch_updated_at on transfer_conversions;
create trigger touch_updated_at before update on transfer_conversions for each row execute function montra.touch_updated_at();

alter table transfer_conversions enable row level security;
drop policy if exists worker_all on transfer_conversions;
create policy worker_all on transfer_conversions for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on transfer_conversions;
create policy app_owner_read on transfer_conversions for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on transfer_conversions;
create policy app_owner_insert on transfer_conversions for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on transfer_conversions;
create policy app_owner_update on transfer_conversions for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on transfer_conversions from montra_app;

---------------------------------------------------------------------------
-- 4. Dismissed suggestions
---------------------------------------------------------------------------
create table if not exists transfer_pair_dismissals (
  user_id             uuid not null references users(id) on delete cascade,
  from_transaction_id uuid not null references transactions(id) on delete cascade,
  to_transaction_id   uuid not null references transactions(id) on delete cascade,
  created_at          timestamptz not null default now(),
  primary key (user_id, from_transaction_id, to_transaction_id),
  constraint transfer_pair_dismissals_distinct_legs check (from_transaction_id <> to_transaction_id)
);
comment on table transfer_pair_dismissals is
  'Transfer pair suggestions the user dismissed; the pair is not suggested again (it can still be converted by hand).';
create index if not exists transfer_pair_dismissals_to_idx on transfer_pair_dismissals (to_transaction_id);

alter table transfer_pair_dismissals enable row level security;
drop policy if exists worker_all on transfer_pair_dismissals;
create policy worker_all on transfer_pair_dismissals for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on transfer_pair_dismissals;
create policy app_owner_read on transfer_pair_dismissals for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on transfer_pair_dismissals;
create policy app_owner_insert on transfer_pair_dismissals for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on transfer_pair_dismissals from montra_app;
