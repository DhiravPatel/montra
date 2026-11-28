-- Lend & Borrow (docs/PENDING_FEATURE.md §2, ADR-052): one-to-one IOUs for
-- money and things, confirmed by both people when shared.
--
-- Money IOUs (ious) are private (only the owner sees them: the other
-- person is not on Montra, or the owner kept it private) or shared (the
-- owner and one counterpart, who must be friends when it is created, see
-- the same record). A shared draft is still private to its owner until it
-- is sent. Remaining amounts are derived on every read from the principal,
-- the optional simple interest (basis points a year on the remaining
-- principal, actual/365, never compounded), confirmed repayments
-- (iou_repayments, interest first) and forgiven amounts
-- (iou_forgivenesses); nothing is cached.
--
-- Changes to a shared IOU's amount, dates, interest or terms are proposals
-- (iou_change_proposals) the other person accepts or rejects. Notes are
-- private to their author (lend_borrow_notes). Reminders to the counterpart
-- are logged (iou_reminders, at most one per 7 days per IOU, enforced by
-- the API). The timeline (lend_borrow_events) is append-only.
--
-- Item loans (item_loans) follow the same visibility rules; the photo is a
-- file with purpose item_loan_photo (location metadata refused) readable by
-- both parties of a shared loan. owned_item_id is a link point for Things I
-- Own (feature 5) and iou_forgivenesses.gift_record_id one for the Gift
-- Register (feature 3): no foreign keys until those tables exist.
--
-- Money moved from or into an account is recorded as a transaction of the
-- new type lending_transfer: it changes the account balance and is never
-- income or spending (ADR-052). A group balance moved to Lend & Borrow is a
-- confirmed settlement whose converted_iou_id points at the shared IOU.
--
-- RLS: rows a person may not see answer "not found" (the API maps an empty
-- read to 404). Child tables are visible through their parent (the parent's
-- policies apply inside the subquery). History is never deleted by the API
-- role; the worker deletes and anonymizes on account deletion.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Extend shared check constraints in place
---------------------------------------------------------------------------
-- transactions.type gains 'lending_transfer' (never income or spending),
-- notifications.category gains 'lend_borrow' and files.purpose gains
-- 'item_loan_photo'. Each "col = any (array[...])" constraint is extended
-- in place, keeping whatever values earlier migrations (or concurrent
-- features) added.
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.transactions', 'transactions_type_check', 'lending_transfer'),
    ('montra.notifications', 'notifications_category_check', 'lend_borrow'),
    ('montra.files', 'files_purpose_check', 'item_loan_photo')) as v(tbl, con, val)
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

-- A lending transfer moves money in either direction, like a transfer leg.
alter table montra.transactions drop constraint if exists transactions_direction_matches_type;
alter table montra.transactions add constraint transactions_direction_matches_type check (
  (type in ('expense','group_expense') and direction = 'outflow') or
  (type in ('income','refund','reimbursement') and direction = 'inflow') or
  (type in ('transfer','adjustment','opening_balance','settlement','lending_transfer')));

---------------------------------------------------------------------------
-- 3. Money IOUs
---------------------------------------------------------------------------
create table if not exists ious (
  id                      uuid primary key default gen_random_uuid(),
  owner_user_id           uuid not null references users(id) on delete cascade,
  counterpart_user_id     uuid references users(id) on delete set null,
  counterpart_name        text not null check (char_length(counterpart_name) between 1 and 80),
  counterpart_deleted     boolean not null default false,
  direction               text not null check (direction in ('lent','borrowed')),
  visibility              text not null check (visibility in ('private','shared')),
  status                  text not null check (status in ('draft','pending_confirmation','open','settled','declined','forgiven')),
  currency                text not null references currencies(code),
  principal_minor         bigint not null check (principal_minor > 0 and principal_minor <= 1000000000000000),
  given_on                date not null,
  promise_date            date,
  interest_rate_bp        integer check (interest_rate_bp between 1 and 100000),
  shared_terms            text check (char_length(shared_terms) <= 1000),
  timezone                text not null check (char_length(timezone) between 1 and 64),
  origin                  text not null default 'manual' check (origin in ('manual','group_conversion','item_compensation')),
  group_id                uuid references groups(id) on delete set null,
  group_settlement_id     uuid references settlements(id) on delete set null,
  item_loan_id            uuid,
  lender_transaction_id   uuid references transactions(id) on delete set null,
  borrower_transaction_id uuid references transactions(id) on delete set null,
  confirmed_by            uuid references users(id) on delete set null,
  confirmed_at            timestamptz,
  declined_at             timestamptz,
  decline_reason          text check (char_length(decline_reason) <= 500),
  closed_on               date,
  closed_at               timestamptz,
  reminders_muted_at      timestamptz,
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  constraint ious_shared_has_counterpart check (visibility = 'private' or counterpart_user_id is not null),
  constraint ious_not_self check (counterpart_user_id is null or counterpart_user_id <> owner_user_id),
  constraint ious_draft_is_shared check (status <> 'draft' or visibility = 'shared'),
  constraint ious_promise_after_given check (promise_date is null or promise_date >= given_on),
  constraint ious_closed_dates check ((status in ('settled','forgiven')) = (closed_on is not null))
);
comment on table ious is
  'Lend & Borrow money IOUs (ADR-052): private to the owner, or shared with one counterpart once sent; remaining amounts are derived from repayments and forgiveness on read.';
comment on column ious.direction is 'From the owner''s side: lent (the owner is the lender) or borrowed.';
comment on column ious.counterpart_name is 'The typed name of a person not on Montra, or the counterpart''s name when the record was created; "Deleted member" after their account is deleted.';
comment on column ious.interest_rate_bp is 'Optional simple interest: annual rate in basis points on the remaining principal, actual/365, never compounded.';
comment on column ious.lender_transaction_id is 'The lender''s own lending_transfer for the principal (shown only to the lender).';
comment on column ious.borrower_transaction_id is 'The borrower''s own lending_transfer for the principal (shown only to the borrower).';
create index if not exists ious_owner_idx on ious (owner_user_id, status, created_at desc);
create index if not exists ious_counterpart_idx on ious (counterpart_user_id, status) where counterpart_user_id is not null;
create index if not exists ious_promise_idx on ious (promise_date) where status = 'open' and promise_date is not null;
create index if not exists ious_group_settlement_idx on ious (group_settlement_id) where group_settlement_id is not null;

drop trigger if exists touch_updated_at on ious;
create trigger touch_updated_at before update on ious for each row execute function montra.touch_updated_at();

alter table ious enable row level security;
drop policy if exists worker_all on ious;
create policy worker_all on ious for all to montra_worker using (true) with check (true);
drop policy if exists app_iou_select on ious;
create policy app_iou_select on ious for select to montra_app
  using (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and status <> 'draft' and counterpart_user_id = montra.current_user_id()));
drop policy if exists app_iou_insert on ious;
create policy app_iou_insert on ious for insert to montra_app with check (owner_user_id = montra.current_user_id());
drop policy if exists app_iou_update on ious;
create policy app_iou_update on ious for update to montra_app
  using (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and status <> 'draft' and counterpart_user_id = montra.current_user_id()))
  with check (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and counterpart_user_id = montra.current_user_id()));
revoke delete on ious from montra_app;

---------------------------------------------------------------------------
-- 4. Repayments, change proposals, forgiveness, reminders
---------------------------------------------------------------------------
create table if not exists iou_repayments (
  id                      uuid primary key default gen_random_uuid(),
  iou_id                  uuid not null references ious(id) on delete cascade,
  recorded_by             uuid not null references users(id) on delete cascade,
  recorded_role           text not null check (recorded_role in ('lender','borrower')),
  amount_minor            bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency                text not null references currencies(code),
  original_amount_minor   bigint check (original_amount_minor > 0 and original_amount_minor <= 1000000000000000),
  original_currency       text references currencies(code),
  fx_rate                 numeric(30,12) check (fx_rate > 0),
  fx_rate_source          text check (fx_rate_source in ('manual')),
  paid_on                 date not null,
  method_label            text check (char_length(method_label) <= 60),
  status                  text not null check (status in ('reported','confirmed','rejected')),
  confirmed_by            uuid references users(id) on delete set null,
  confirmed_at            timestamptz,
  rejected_by             uuid references users(id) on delete set null,
  rejected_at             timestamptz,
  reject_reason           text check (char_length(reject_reason) <= 500),
  lender_transaction_id   uuid references transactions(id) on delete set null,
  borrower_transaction_id uuid references transactions(id) on delete set null,
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  constraint iou_repayments_fx_pair check ((original_currency is null) = (original_amount_minor is null)
    and (original_currency is null) = (fx_rate is null)),
  constraint iou_repayments_fx_other_currency check (original_currency is null or original_currency <> currency),
  constraint iou_repayments_confirmed check ((status = 'confirmed') = (confirmed_at is not null))
);
comment on table iou_repayments is
  'Repayments of an IOU: reported by the borrower until the lender confirms, confirmed at once when the lender records them. Only confirmed repayments count (interest first, then principal).';
comment on column iou_repayments.fx_rate is 'IOU-currency units per unit of original_currency, as entered (disclosed with the repayment).';
create index if not exists iou_repayments_iou_idx on iou_repayments (iou_id, paid_on, created_at);

drop trigger if exists touch_updated_at on iou_repayments;
create trigger touch_updated_at before update on iou_repayments for each row execute function montra.touch_updated_at();

alter table iou_repayments enable row level security;
drop policy if exists worker_all on iou_repayments;
create policy worker_all on iou_repayments for all to montra_worker using (true) with check (true);
drop policy if exists app_iou_child_select on iou_repayments;
create policy app_iou_child_select on iou_repayments for select to montra_app
  using (exists (select 1 from ious i where i.id = iou_repayments.iou_id));
drop policy if exists app_iou_child_insert on iou_repayments;
create policy app_iou_child_insert on iou_repayments for insert to montra_app
  with check (recorded_by = montra.current_user_id() and exists (select 1 from ious i where i.id = iou_repayments.iou_id));
drop policy if exists app_iou_child_update on iou_repayments;
create policy app_iou_child_update on iou_repayments for update to montra_app
  using (exists (select 1 from ious i where i.id = iou_repayments.iou_id))
  with check (exists (select 1 from ious i where i.id = iou_repayments.iou_id));
revoke delete on iou_repayments from montra_app;

create table if not exists iou_change_proposals (
  id                 uuid primary key default gen_random_uuid(),
  iou_id             uuid not null references ious(id) on delete cascade,
  proposed_by        uuid not null references users(id) on delete cascade,
  status             text not null default 'pending' check (status in ('pending','accepted','rejected','withdrawn')),
  principal_minor    bigint check (principal_minor > 0 and principal_minor <= 1000000000000000),
  given_on           date,
  promise_date       date,
  clear_promise_date boolean not null default false,
  interest_rate_bp   integer check (interest_rate_bp between 1 and 100000),
  clear_interest     boolean not null default false,
  shared_terms       text check (char_length(shared_terms) <= 1000),
  clear_shared_terms boolean not null default false,
  message            text check (char_length(message) <= 500),
  decided_by         uuid references users(id) on delete set null,
  decided_at         timestamptz,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now(),
  constraint iou_change_proposals_not_empty check (principal_minor is not null or given_on is not null or promise_date is not null
    or clear_promise_date or interest_rate_bp is not null or clear_interest or shared_terms is not null or clear_shared_terms),
  constraint iou_change_proposals_decided check ((status = 'pending') = (decided_at is null))
);
comment on table iou_change_proposals is
  'Proposed changes to a shared IOU''s amount, dates, interest or terms; applied only when the other person accepts. At most one pending per IOU.';
create unique index if not exists iou_change_proposals_pending_key on iou_change_proposals (iou_id) where status = 'pending';
create index if not exists iou_change_proposals_iou_idx on iou_change_proposals (iou_id, created_at desc);

drop trigger if exists touch_updated_at on iou_change_proposals;
create trigger touch_updated_at before update on iou_change_proposals for each row execute function montra.touch_updated_at();

alter table iou_change_proposals enable row level security;
drop policy if exists worker_all on iou_change_proposals;
create policy worker_all on iou_change_proposals for all to montra_worker using (true) with check (true);
drop policy if exists app_iou_child_select on iou_change_proposals;
create policy app_iou_child_select on iou_change_proposals for select to montra_app
  using (exists (select 1 from ious i where i.id = iou_change_proposals.iou_id));
drop policy if exists app_iou_child_insert on iou_change_proposals;
create policy app_iou_child_insert on iou_change_proposals for insert to montra_app
  with check (proposed_by = montra.current_user_id() and exists (select 1 from ious i where i.id = iou_change_proposals.iou_id));
drop policy if exists app_iou_child_update on iou_change_proposals;
create policy app_iou_child_update on iou_change_proposals for update to montra_app
  using (exists (select 1 from ious i where i.id = iou_change_proposals.iou_id))
  with check (exists (select 1 from ious i where i.id = iou_change_proposals.iou_id));
revoke delete on iou_change_proposals from montra_app;

create table if not exists iou_forgivenesses (
  id             uuid primary key default gen_random_uuid(),
  iou_id         uuid not null references ious(id) on delete cascade,
  forgiven_by    uuid not null references users(id) on delete cascade,
  amount_minor   bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency       text not null references currencies(code),
  forgiven_on    date not null,
  whole          boolean not null default false,
  gift_record_id uuid,
  created_at     timestamptz not null default now()
);
comment on table iou_forgivenesses is
  'Amounts a lender forgave, recorded as a gift given. gift_record_id is the link point for the Gift Register (feature 3; no foreign key yet).';
create index if not exists iou_forgivenesses_iou_idx on iou_forgivenesses (iou_id, forgiven_on);

alter table iou_forgivenesses enable row level security;
drop policy if exists worker_all on iou_forgivenesses;
create policy worker_all on iou_forgivenesses for all to montra_worker using (true) with check (true);
drop policy if exists app_iou_child_select on iou_forgivenesses;
create policy app_iou_child_select on iou_forgivenesses for select to montra_app
  using (exists (select 1 from ious i where i.id = iou_forgivenesses.iou_id));
drop policy if exists app_iou_child_insert on iou_forgivenesses;
create policy app_iou_child_insert on iou_forgivenesses for insert to montra_app
  with check (forgiven_by = montra.current_user_id() and exists (select 1 from ious i where i.id = iou_forgivenesses.iou_id));
select make_append_only('iou_forgivenesses');

create table if not exists iou_reminders (
  id           uuid primary key default gen_random_uuid(),
  iou_id       uuid not null references ious(id) on delete cascade,
  sender_id    uuid not null references users(id) on delete cascade,
  recipient_id uuid not null references users(id) on delete cascade,
  delivered    boolean not null,
  sent_at      timestamptz not null default now()
);
comment on table iou_reminders is
  'Reminders a lender sent to the counterpart (at most one per 7 days per IOU). delivered is false when the counterpart muted reminders for the IOU.';
create index if not exists iou_reminders_iou_idx on iou_reminders (iou_id, sent_at desc);

alter table iou_reminders enable row level security;
drop policy if exists worker_all on iou_reminders;
create policy worker_all on iou_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_iou_child_select on iou_reminders;
create policy app_iou_child_select on iou_reminders for select to montra_app
  using (exists (select 1 from ious i where i.id = iou_reminders.iou_id));
drop policy if exists app_iou_child_insert on iou_reminders;
create policy app_iou_child_insert on iou_reminders for insert to montra_app
  with check (sender_id = montra.current_user_id() and exists (select 1 from ious i where i.id = iou_reminders.iou_id));
select make_append_only('iou_reminders');

---------------------------------------------------------------------------
-- 5. Item loans
---------------------------------------------------------------------------
create table if not exists item_loans (
  id                      uuid primary key default gen_random_uuid(),
  owner_user_id           uuid not null references users(id) on delete cascade,
  counterpart_user_id     uuid references users(id) on delete set null,
  counterpart_name        text not null check (char_length(counterpart_name) between 1 and 80),
  counterpart_deleted     boolean not null default false,
  direction               text not null check (direction in ('lent','borrowed')),
  visibility              text not null check (visibility in ('private','shared')),
  status                  text not null default 'lent' check (status in ('lent','returned','closed_with_note','given_away')),
  acknowledgement         text not null default 'not_needed' check (acknowledgement in ('not_needed','pending','confirmed','declined')),
  acknowledged_at         timestamptz,
  item_name               text not null check (char_length(item_name) between 1 and 120),
  photo_file_id           uuid references files(id) on delete set null,
  condition_lent          text not null check (condition_lent in ('good','fair','worn')),
  condition_lent_note     text check (char_length(condition_lent_note) <= 500),
  condition_returned      text check (condition_returned in ('good','fair','worn')),
  condition_returned_note text check (char_length(condition_returned_note) <= 500),
  lent_on                 date not null,
  due_back_on             date,
  returned_on             date,
  close_outcome           text check (close_outcome in ('lost','damaged')),
  close_note              text check (char_length(close_note) <= 500),
  compensation_iou_id     uuid references ious(id) on delete set null,
  owned_item_id           uuid,
  timezone                text not null check (char_length(timezone) between 1 and 64),
  closed_at               timestamptz,
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  constraint item_loans_shared_has_counterpart check (visibility = 'private' or counterpart_user_id is not null),
  constraint item_loans_not_self check (counterpart_user_id is null or counterpart_user_id <> owner_user_id),
  constraint item_loans_due_after_lent check (due_back_on is null or due_back_on >= lent_on),
  constraint item_loans_returned check ((status = 'returned') = (returned_on is not null)),
  constraint item_loans_outcome check ((status = 'closed_with_note') = (close_outcome is not null))
);
comment on table item_loans is
  'Things lent or borrowed (Lend & Borrow): private, or shared with one counterpart who confirms they have it. owned_item_id is the link point for Things I Own (feature 5; no foreign key yet).';
create index if not exists item_loans_owner_idx on item_loans (owner_user_id, status, created_at desc);
create index if not exists item_loans_counterpart_idx on item_loans (counterpart_user_id, status) where counterpart_user_id is not null;
create index if not exists item_loans_photo_idx on item_loans (photo_file_id) where photo_file_id is not null;

drop trigger if exists touch_updated_at on item_loans;
create trigger touch_updated_at before update on item_loans for each row execute function montra.touch_updated_at();

alter table item_loans enable row level security;
drop policy if exists worker_all on item_loans;
create policy worker_all on item_loans for all to montra_worker using (true) with check (true);
drop policy if exists app_item_loan_select on item_loans;
create policy app_item_loan_select on item_loans for select to montra_app
  using (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and counterpart_user_id = montra.current_user_id()));
drop policy if exists app_item_loan_insert on item_loans;
create policy app_item_loan_insert on item_loans for insert to montra_app with check (owner_user_id = montra.current_user_id());
drop policy if exists app_item_loan_update on item_loans;
create policy app_item_loan_update on item_loans for update to montra_app
  using (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and counterpart_user_id = montra.current_user_id()))
  with check (owner_user_id = montra.current_user_id()
         or (visibility = 'shared' and counterpart_user_id = montra.current_user_id()));
revoke delete on item_loans from montra_app;

alter table ious drop constraint if exists ious_item_loan_fkey;
alter table ious add constraint ious_item_loan_fkey foreign key (item_loan_id) references item_loans(id) on delete set null;

---------------------------------------------------------------------------
-- 6. Timeline and private notes
---------------------------------------------------------------------------
create table if not exists lend_borrow_events (
  id            bigint generated always as identity primary key,
  iou_id        uuid references ious(id) on delete cascade,
  item_loan_id  uuid references item_loans(id) on delete cascade,
  actor_user_id uuid references users(id) on delete set null,
  kind          text not null check (kind in ('created','sent','confirmed','declined','change_proposed','change_accepted','change_rejected',
                  'change_withdrawn','terms_edited','repayment_reported','repayment_confirmed','repayment_rejected','reminder_sent',
                  'reminders_muted','reminders_unmuted','forgiven','settled','account_linked','made_private','converted_from_group',
                  'acknowledged','acknowledgement_declined','returned','closed_with_note','given_away','details_edited','compensation_requested')),
  related_id    uuid,
  amount_minor  bigint check (amount_minor >= 0),
  params        jsonb not null default '{}'::jsonb,
  created_at    timestamptz not null default now(),
  constraint lend_borrow_events_one_parent check (num_nonnulls(iou_id, item_loan_id) = 1)
);
comment on table lend_borrow_events is
  'Append-only timeline of IOUs and item loans, visible to whoever sees the record. Never carries notes.';
create index if not exists lend_borrow_events_iou_idx on lend_borrow_events (iou_id, id) where iou_id is not null;
create index if not exists lend_borrow_events_item_idx on lend_borrow_events (item_loan_id, id) where item_loan_id is not null;

alter table lend_borrow_events enable row level security;
drop policy if exists worker_all on lend_borrow_events;
create policy worker_all on lend_borrow_events for all to montra_worker using (true) with check (true);
drop policy if exists app_lb_event_select on lend_borrow_events;
create policy app_lb_event_select on lend_borrow_events for select to montra_app
  using (exists (select 1 from ious i where i.id = lend_borrow_events.iou_id)
         or exists (select 1 from item_loans l where l.id = lend_borrow_events.item_loan_id));
drop policy if exists app_lb_event_insert on lend_borrow_events;
create policy app_lb_event_insert on lend_borrow_events for insert to montra_app
  with check (actor_user_id = montra.current_user_id()
              and (exists (select 1 from ious i where i.id = lend_borrow_events.iou_id)
                   or exists (select 1 from item_loans l where l.id = lend_borrow_events.item_loan_id)));
select make_append_only('lend_borrow_events');

create table if not exists lend_borrow_notes (
  id             uuid primary key default gen_random_uuid(),
  author_user_id uuid not null references users(id) on delete cascade,
  iou_id         uuid references ious(id) on delete cascade,
  item_loan_id   uuid references item_loans(id) on delete cascade,
  body           text not null check (char_length(body) between 1 and 2000),
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint lend_borrow_notes_one_parent check (num_nonnulls(iou_id, item_loan_id) = 1)
);
comment on table lend_borrow_notes is
  'Private notes on an IOU or item loan: only their author ever reads them (never the counterpart, never notifications).';
create unique index if not exists lend_borrow_notes_iou_key on lend_borrow_notes (author_user_id, iou_id) where iou_id is not null;
create unique index if not exists lend_borrow_notes_item_key on lend_borrow_notes (author_user_id, item_loan_id) where item_loan_id is not null;

drop trigger if exists touch_updated_at on lend_borrow_notes;
create trigger touch_updated_at before update on lend_borrow_notes for each row execute function montra.touch_updated_at();

alter table lend_borrow_notes enable row level security;
drop policy if exists worker_all on lend_borrow_notes;
create policy worker_all on lend_borrow_notes for all to montra_worker using (true) with check (true);
drop policy if exists app_lb_note_select on lend_borrow_notes;
create policy app_lb_note_select on lend_borrow_notes for select to montra_app using (author_user_id = montra.current_user_id());
drop policy if exists app_lb_note_insert on lend_borrow_notes;
create policy app_lb_note_insert on lend_borrow_notes for insert to montra_app
  with check (author_user_id = montra.current_user_id()
              and (exists (select 1 from ious i where i.id = lend_borrow_notes.iou_id)
                   or exists (select 1 from item_loans l where l.id = lend_borrow_notes.item_loan_id)));
drop policy if exists app_lb_note_update on lend_borrow_notes;
create policy app_lb_note_update on lend_borrow_notes for update to montra_app
  using (author_user_id = montra.current_user_id()) with check (author_user_id = montra.current_user_id());
drop policy if exists app_lb_note_delete on lend_borrow_notes;
create policy app_lb_note_delete on lend_borrow_notes for delete to montra_app using (author_user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 7. Group balance moved to Lend & Borrow
---------------------------------------------------------------------------
alter table montra.settlements add column if not exists converted_iou_id uuid;
alter table montra.settlements drop constraint if exists settlements_converted_iou_fkey;
alter table montra.settlements add constraint settlements_converted_iou_fkey
  foreign key (converted_iou_id) references ious(id) on delete set null;
comment on column settlements.converted_iou_id is
  'Set when a pair''s group balance was moved to Lend & Borrow (converted_to_iou): a confirmed settlement that counts in group balances while the debt continues as this shared IOU.';
create unique index if not exists settlements_converted_iou_key on settlements (converted_iou_id) where converted_iou_id is not null;

---------------------------------------------------------------------------
-- 8. Names and photos the other party may see
---------------------------------------------------------------------------
-- The display name of someone the caller shares an IOU or item loan with
-- (any state, blocked or not: shared history stays readable). Null for
-- anyone else, so names are never disclosed beyond the shared records.
create or replace function montra.lend_borrow_party_name(p_user uuid) returns text
language sql stable security definer set search_path = montra, pg_temp as $$
  select p.display_name from montra.profiles p
  where p.user_id = p_user and montra.current_user_id() is not null
    and (p_user = montra.current_user_id()
      or exists (select 1 from montra.ious i where i.visibility = 'shared' and i.status <> 'draft'
                 and ((i.owner_user_id = montra.current_user_id() and i.counterpart_user_id = p_user)
                   or (i.owner_user_id = p_user and i.counterpart_user_id = montra.current_user_id())))
      or exists (select 1 from montra.ious i where i.owner_user_id = montra.current_user_id() and i.counterpart_user_id = p_user)
      or exists (select 1 from montra.item_loans l where l.visibility = 'shared'
                 and ((l.owner_user_id = montra.current_user_id() and l.counterpart_user_id = p_user)
                   or (l.owner_user_id = p_user and l.counterpart_user_id = montra.current_user_id()))))
$$;
revoke all on function montra.lend_borrow_party_name(uuid) from public;
grant execute on function montra.lend_borrow_party_name(uuid) to montra_app, montra_worker;

-- Whether the current user may read an item_loan_photo file: it is the
-- photo of an item loan they can see (owner, or the counterpart of a shared
-- loan). The owner of the file reads it as with every file they own.
create or replace function montra.can_view_item_loan_photo(p_file uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.item_loans l
    where l.photo_file_id = p_file
      and (l.owner_user_id = montra.current_user_id()
           or (l.visibility = 'shared' and l.counterpart_user_id = montra.current_user_id())))
$$;
revoke all on function montra.can_view_item_loan_photo(uuid) from public;
grant execute on function montra.can_view_item_loan_photo(uuid) to montra_app, montra_worker;

drop policy if exists app_files_item_loan_read on files;
create policy app_files_item_loan_read on files for select to montra_app
  using (purpose = 'item_loan_photo' and status = 'ready' and montra.can_view_item_loan_photo(id));
