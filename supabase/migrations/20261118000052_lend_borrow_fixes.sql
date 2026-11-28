-- Lend & Borrow fixes (docs/PENDING_FEATURE.md §2, ADR-052,
-- docs/FEATURES.md §3.33).
--
-- 1. Timeline and transaction audit kinds. lend_borrow_events.kind gains
--    conversion_cancelled (a pending group-balance move withdrawn because
--    the other person deleted their account: the group balance stays as it
--    was), declined_transfer_voided and declined_transfer_kept (the creator
--    of a declined loan decided what happens to the lending transfer they
--    recorded while it waited). transaction_audit_events.action gains
--    linked_to_loan (an existing expense or income re-typed to a
--    lending_transfer when it is linked to a loan or a repayment). Both
--    constraints are extended in place, keeping whatever values earlier
--    migrations (or concurrent features) added.
-- 2. ious.declined_transfer_kept_at: the creator of a declined loan kept the
--    lending transfer they recorded (the warning stops; the money stays out
--    of income and spending).
-- 3. One link per transaction: a lending transfer is linked to at most one
--    loan or repayment side (unique partial indexes; the API also refuses a
--    transaction that is already a lending_transfer).
-- 4. Item loan change proposals: after the other person confirmed a shared
--    item loan, its name, photo, condition note and due-back date change
--    only when they accept (like iou_change_proposals). Notes stay private
--    and free to edit. A photo in a pending proposal is readable by both
--    parties of the loan.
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
    ('montra.lend_borrow_events', 'lend_borrow_events_kind_check', 'conversion_cancelled'),
    ('montra.lend_borrow_events', 'lend_borrow_events_kind_check', 'declined_transfer_voided'),
    ('montra.lend_borrow_events', 'lend_borrow_events_kind_check', 'declined_transfer_kept'),
    ('montra.transaction_audit_events', 'transaction_audit_events_action_check', 'linked_to_loan')) as v(tbl, con, val)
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
-- 2. A declined loan's lending transfer
---------------------------------------------------------------------------
alter table ious add column if not exists declined_transfer_kept_at timestamptz;
comment on column ious.declined_transfer_kept_at is
  'The creator of a declined loan chose to keep the lending transfer they recorded while it waited (it stays a lending_transfer: never income or spending).';

---------------------------------------------------------------------------
-- 3. One link per transaction
---------------------------------------------------------------------------
create unique index if not exists ious_lender_transaction_key on ious (lender_transaction_id) where lender_transaction_id is not null;
create unique index if not exists ious_borrower_transaction_key on ious (borrower_transaction_id) where borrower_transaction_id is not null;
create unique index if not exists iou_repayments_lender_transaction_key on iou_repayments (lender_transaction_id)
  where lender_transaction_id is not null;
create unique index if not exists iou_repayments_borrower_transaction_key on iou_repayments (borrower_transaction_id)
  where borrower_transaction_id is not null;

---------------------------------------------------------------------------
-- 4. Item loan change proposals
---------------------------------------------------------------------------
create table if not exists item_loan_change_proposals (
  id                   uuid primary key default gen_random_uuid(),
  item_loan_id         uuid not null references item_loans(id) on delete cascade,
  proposed_by          uuid not null references users(id) on delete cascade,
  status               text not null default 'pending' check (status in ('pending','accepted','rejected','withdrawn')),
  item_name            text check (char_length(item_name) between 1 and 120),
  photo_file_id        uuid references files(id) on delete set null,
  remove_photo         boolean not null default false,
  condition_note       text check (char_length(condition_note) <= 500),
  clear_condition_note boolean not null default false,
  due_back_on          date,
  clear_due_back_on    boolean not null default false,
  message              text check (char_length(message) <= 500),
  decided_by           uuid references users(id) on delete set null,
  decided_at           timestamptz,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint item_loan_change_proposals_decided check ((status = 'pending') = (decided_at is null))
);
comment on table item_loan_change_proposals is
  'Proposed changes to a confirmed shared item loan''s name, photo, condition note or due-back date; applied only when the other person accepts. At most one pending per item loan.';
create unique index if not exists item_loan_change_proposals_pending_key on item_loan_change_proposals (item_loan_id) where status = 'pending';
create index if not exists item_loan_change_proposals_item_idx on item_loan_change_proposals (item_loan_id, created_at desc);
create index if not exists item_loan_change_proposals_photo_idx on item_loan_change_proposals (photo_file_id) where photo_file_id is not null;

drop trigger if exists touch_updated_at on item_loan_change_proposals;
create trigger touch_updated_at before update on item_loan_change_proposals for each row execute function montra.touch_updated_at();

alter table item_loan_change_proposals enable row level security;
drop policy if exists worker_all on item_loan_change_proposals;
create policy worker_all on item_loan_change_proposals for all to montra_worker using (true) with check (true);
drop policy if exists app_item_proposal_select on item_loan_change_proposals;
create policy app_item_proposal_select on item_loan_change_proposals for select to montra_app
  using (exists (select 1 from item_loans l where l.id = item_loan_change_proposals.item_loan_id));
drop policy if exists app_item_proposal_insert on item_loan_change_proposals;
create policy app_item_proposal_insert on item_loan_change_proposals for insert to montra_app
  with check (proposed_by = montra.current_user_id()
              and exists (select 1 from item_loans l where l.id = item_loan_change_proposals.item_loan_id));
drop policy if exists app_item_proposal_update on item_loan_change_proposals;
create policy app_item_proposal_update on item_loan_change_proposals for update to montra_app
  using (exists (select 1 from item_loans l where l.id = item_loan_change_proposals.item_loan_id))
  with check (exists (select 1 from item_loans l where l.id = item_loan_change_proposals.item_loan_id));
revoke delete on item_loan_change_proposals from montra_app;

-- The photo of an item loan the caller can see, or the photo proposed for
-- one (so the other person can look at it before accepting).
create or replace function montra.can_view_item_loan_photo(p_file uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and (
    exists (
      select 1 from montra.item_loans l
      where l.photo_file_id = p_file
        and (l.owner_user_id = montra.current_user_id()
             or (l.visibility = 'shared' and l.counterpart_user_id = montra.current_user_id())))
    or exists (
      select 1 from montra.item_loan_change_proposals p join montra.item_loans l on l.id = p.item_loan_id
      where p.photo_file_id = p_file and p.status = 'pending' and l.visibility = 'shared'
        and montra.current_user_id() in (l.owner_user_id, l.counterpart_user_id)))
$$;
revoke all on function montra.can_view_item_loan_photo(uuid) from public;
grant execute on function montra.can_view_item_loan_photo(uuid) to montra_app, montra_worker;
