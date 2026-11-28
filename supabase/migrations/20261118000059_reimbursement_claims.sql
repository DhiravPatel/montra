-- Reimbursement Claims (docs/WAVE3_FEATURES.md §4, docs/FEATURES.md §3.43,
-- ADR-060): mark work expenses reimbursable for a payer ("Acme Corp"),
-- bundle them into a claim, export a claim pack, track draft → submitted →
-- approved → paid → closed (or cancelled), and see what employers still owe.
-- Everything is private to its owner.
--
-- 1. Shared check constraints are extended in place: notifications category
--    'claims', search scope 'claims', transaction history actions
--    'linked_to_claim' and 'unlinked_from_claim'.
-- 2. transactions carries the claim figures analytics need without a join
--    (ADR-060), maintained by the claims service in the same transaction:
--    claim_reimbursed_minor (an expense: how much of it employers paid back
--    through claims, in its own currency; spending "net of reimbursements"
--    subtracts it at the expense's own date, category and merchant) and
--    claim_settled_minor (an incoming reimbursement: the part that settles
--    claims; never income or spending, so the employer's money is never
--    counted twice). A reimbursement now links its original expense (a
--    refund-like reimbursement) or settles claims. analytics_daily gains
--    claim_reimbursed_minor so the rollups serve both views.
-- 3. reimbursement_settings: the net-of-reimbursements view (on by default)
--    and the 30-day waiting reminder (on by default).
-- 4. reimbursement_payers: the payer labels.
-- 5. reimbursable_expenses: an expense marked reimbursable for a payer (by
--    hand, in bulk, by an Automation Rule or by adding it to a claim), open
--    or written off.
-- 6. reimbursement_claims / reimbursement_claim_items: the claims and the
--    expenses in them. An item in another currency stores the disclosed
--    exchange rate it was added with. A live item (not released by a
--    rejection or a cancelled claim) holds its expense: an expense is in at
--    most one live claim item (unique index).
-- 7. reimbursement_claim_payments: money received for a claim, a new
--    reimbursement Montra recorded or an existing incoming transaction that
--    was linked. Removed payments stay as history.
-- 8. reimbursement_claim_events: the status timeline (append-only).
-- 9. reimbursement_claim_packs: the PDF (and optional CSV) of the parts the
--    person ticked; files of purpose claim_pack, signed downloads only.
-- 10. reimbursement_claim_reminders: the durable sent-marker that makes the
--     30-day reminder fire once per submission.
-- 11. A guard trigger keeps an expense in a live claim item, and a claim
--     payment, from changing amount, currency, type or status, or being
--     voided, by any path (the API answers 422 claim_linked first).
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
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
    ('montra.notifications', 'notifications_category_check', 'claims'),
    ('montra.search_history', 'search_history_scope_check', 'claims'),
    ('montra.transaction_audit_events', 'transaction_audit_events_action_check', 'linked_to_claim'),
    ('montra.transaction_audit_events', 'transaction_audit_events_action_check', 'unlinked_from_claim')) as v(tbl, con, val)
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
-- 2. Claim figures on transactions and in the rollups
---------------------------------------------------------------------------
alter table montra.transactions add column if not exists claim_reimbursed_minor bigint not null default 0;
alter table montra.transactions add column if not exists claim_settled_minor bigint not null default 0;
comment on column montra.transactions.claim_reimbursed_minor is
  'Reimbursement Claims (ADR-060): how much of this expense employers paid back through claims, in its own currency. Spending net of reimbursements subtracts it at the expense''s own date, category and merchant. Maintained by the claims service.';
comment on column montra.transactions.claim_settled_minor is
  'Reimbursement Claims (ADR-060): the part of this incoming reimbursement that settles claims. It is never income or spending; the rest of the transaction, if any, is other income. Maintained by the claims service.';

alter table montra.transactions drop constraint if exists transactions_claim_reimbursed_check;
alter table montra.transactions add constraint transactions_claim_reimbursed_check check (
  claim_reimbursed_minor >= 0 and claim_reimbursed_minor <= amount_minor and (claim_reimbursed_minor = 0 or type = 'expense'));
alter table montra.transactions drop constraint if exists transactions_claim_settled_check;
alter table montra.transactions add constraint transactions_claim_settled_check check (
  claim_settled_minor >= 0 and claim_settled_minor <= amount_minor
  and (claim_settled_minor = 0 or (type = 'reimbursement' and original_transaction_id is null)));
-- A reimbursement either links the expense it pays back (refund-like) or
-- settles reimbursement claims.
alter table montra.transactions drop constraint if exists transactions_reimbursement_links_original;
alter table montra.transactions add constraint transactions_reimbursement_links_original check (
  type <> 'reimbursement' or original_transaction_id is not null or claim_settled_minor > 0);

alter table montra.analytics_daily add column if not exists claim_reimbursed_minor bigint not null default 0;
comment on column montra.analytics_daily.claim_reimbursed_minor is
  'Reimbursement Claims: what employers paid back for the day''s expenses (transactions.claim_reimbursed_minor). Subtracted from spending in the net-of-reimbursements view only (ADR-060).';

---------------------------------------------------------------------------
-- 3. Settings
---------------------------------------------------------------------------
create table if not exists reimbursement_settings (
  user_id               uuid primary key references users(id) on delete cascade,
  net_of_reimbursements boolean not null default true,
  reminders_enabled     boolean not null default true,
  version               integer not null default 1,
  created_at            timestamptz not null default now(),
  updated_at            timestamptz not null default now()
);
comment on table reimbursement_settings is
  'Reimbursement Claims settings: net_of_reimbursements is the default view of spending on Dashboard, Analytics and Reports (reimbursed amounts taken out; on unless turned off); reminders_enabled sends "A claim has been waiting for {n} days" 30 days after submission. No row = both on.';

drop trigger if exists touch_updated_at on reimbursement_settings;
create trigger touch_updated_at before update on reimbursement_settings for each row execute function montra.touch_updated_at();

alter table reimbursement_settings enable row level security;
drop policy if exists worker_all on reimbursement_settings;
create policy worker_all on reimbursement_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_settings;
create policy app_owner_read on reimbursement_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_settings;
create policy app_owner_insert on reimbursement_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on reimbursement_settings;
create policy app_owner_update on reimbursement_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on reimbursement_settings from montra_app;

---------------------------------------------------------------------------
-- 4. Payers
---------------------------------------------------------------------------
create table if not exists reimbursement_payers (
  id          uuid primary key default gen_random_uuid(),
  user_id     uuid not null references users(id) on delete cascade,
  name        text not null check (char_length(name) between 1 and 80),
  name_key    text not null check (char_length(name_key) between 1 and 80),
  archived_at timestamptz,
  version     integer not null default 1,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);
comment on table reimbursement_payers is
  'Reimbursement Claims payer labels ("Acme Corp", "Client X"). name_key is the name lower-cased with spaces collapsed: one label per name. Archived labels keep their marks and claims.';
create unique index if not exists reimbursement_payers_id_user_key on reimbursement_payers (id, user_id);
create unique index if not exists reimbursement_payers_name_key on reimbursement_payers (user_id, name_key);

drop trigger if exists touch_updated_at on reimbursement_payers;
create trigger touch_updated_at before update on reimbursement_payers for each row execute function montra.touch_updated_at();

alter table reimbursement_payers enable row level security;
drop policy if exists worker_all on reimbursement_payers;
create policy worker_all on reimbursement_payers for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_payers;
create policy app_owner_read on reimbursement_payers for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_payers;
create policy app_owner_insert on reimbursement_payers for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on reimbursement_payers;
create policy app_owner_update on reimbursement_payers for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on reimbursement_payers from montra_app;

---------------------------------------------------------------------------
-- 6. Claims (before the marks, which point at the claim that wrote them off)
---------------------------------------------------------------------------
create table if not exists reimbursement_claims (
  id                uuid primary key default gen_random_uuid(),
  user_id           uuid not null references users(id) on delete cascade,
  payer_id          uuid not null,
  title             text not null check (char_length(title) between 1 and 120),
  currency          text not null references currencies(code),
  period_from       date,
  period_to         date,
  reference_label   text check (char_length(reference_label) between 1 and 40),
  notes             text check (char_length(notes) <= 2000),
  status            text not null default 'draft' check (status in ('draft','submitted','approved','paid','closed','cancelled')),
  submitted_on      date,
  approved_on       date,
  paid_on           date,
  closed_on         date,
  cancelled_on      date,
  written_off_minor bigint not null default 0 check (written_off_minor >= 0 and written_off_minor <= 1000000000000000),
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint reimbursement_claims_payer_fk foreign key (payer_id, user_id) references reimbursement_payers (id, user_id),
  constraint reimbursement_claims_period check (period_from is null or period_to is null or period_from <= period_to),
  constraint reimbursement_claims_submitted check (status in ('draft','cancelled') or submitted_on is not null),
  constraint reimbursement_claims_approved check (status not in ('approved','paid','closed') or approved_on is not null),
  constraint reimbursement_claims_paid check (status <> 'paid' or paid_on is not null),
  constraint reimbursement_claims_closed check ((status = 'closed') = (closed_on is not null)),
  constraint reimbursement_claims_cancelled check ((status = 'cancelled') = (cancelled_on is not null)),
  constraint reimbursement_claims_written_off check (written_off_minor = 0 or status = 'closed')
);
comment on table reimbursement_claims is
  'Reimbursement Claims (private): one payer and one currency. draft → submitted → approved (per-item approved amounts) → paid (payments reach the approved total) → closed, or cancelled. Outstanding = approved − paid, derived from the items and payments; written_off_minor is what was still owed when a claim was closed short.';
create unique index if not exists reimbursement_claims_id_user_key on reimbursement_claims (id, user_id);
create index if not exists reimbursement_claims_user_status_idx on reimbursement_claims (user_id, status, created_at desc);
create index if not exists reimbursement_claims_payer_idx on reimbursement_claims (payer_id);
create index if not exists reimbursement_claims_waiting_idx on reimbursement_claims (submitted_on) where status in ('submitted','approved');

drop trigger if exists touch_updated_at on reimbursement_claims;
create trigger touch_updated_at before update on reimbursement_claims for each row execute function montra.touch_updated_at();

alter table reimbursement_claims enable row level security;
drop policy if exists worker_all on reimbursement_claims;
create policy worker_all on reimbursement_claims for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claims;
create policy app_owner_read on reimbursement_claims for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_claims;
create policy app_owner_insert on reimbursement_claims for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on reimbursement_claims;
create policy app_owner_update on reimbursement_claims for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- History is kept: claims are cancelled or closed, never deleted by the API.
revoke delete on reimbursement_claims from montra_app;

---------------------------------------------------------------------------
-- 5. Reimbursable expenses
---------------------------------------------------------------------------
create table if not exists reimbursable_expenses (
  transaction_id       uuid primary key references transactions(id) on delete cascade,
  user_id              uuid not null references users(id) on delete cascade,
  payer_id             uuid not null,
  status               text not null default 'open' check (status in ('open','written_off')),
  source               text not null default 'manual' check (source in ('manual','bulk','rule','claim')),
  rule_id              uuid,
  written_off_at       timestamptz,
  written_off_claim_id uuid references reimbursement_claims(id) on delete set null,
  marked_at            timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint reimbursable_expenses_payer_fk foreign key (payer_id, user_id) references reimbursement_payers (id, user_id),
  constraint reimbursable_expenses_written_off check ((status = 'written_off') = (written_off_at is not null))
);
comment on table reimbursable_expenses is
  'Reimbursement Claims: an expense marked reimbursable for a payer, by hand, in bulk, by an Automation Rule (rule_id, no foreign key: the rule belongs to Automation Rules) or by adding it to a claim. written_off: the person gave up claiming it (a rejected item written off), so it stays personal spending.';
create index if not exists reimbursable_expenses_user_idx on reimbursable_expenses (user_id, payer_id, status);
create index if not exists reimbursable_expenses_claim_idx on reimbursable_expenses (written_off_claim_id) where written_off_claim_id is not null;
create index if not exists reimbursable_expenses_payer_idx on reimbursable_expenses (payer_id);

drop trigger if exists touch_updated_at on reimbursable_expenses;
create trigger touch_updated_at before update on reimbursable_expenses for each row execute function montra.touch_updated_at();

alter table reimbursable_expenses enable row level security;
drop policy if exists worker_all on reimbursable_expenses;
create policy worker_all on reimbursable_expenses for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursable_expenses;
create policy app_owner_read on reimbursable_expenses for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursable_expenses;
create policy app_owner_insert on reimbursable_expenses for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id()));
drop policy if exists app_owner_update on reimbursable_expenses;
create policy app_owner_update on reimbursable_expenses for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 6b. Claim items
---------------------------------------------------------------------------
create table if not exists reimbursement_claim_items (
  id                       uuid primary key default gen_random_uuid(),
  claim_id                 uuid not null,
  user_id                  uuid not null references users(id) on delete cascade,
  transaction_id           uuid references transactions(id) on delete set null,
  position                 integer not null default 0 check (position between 0 and 100000),
  spent_on                 date not null,
  expense_amount_minor     bigint not null check (expense_amount_minor > 0 and expense_amount_minor <= 1000000000000000),
  expense_currency         text not null references currencies(code),
  fx_rate                  numeric(30,12) check (fx_rate > 0),
  claim_amount_minor       bigint not null check (claim_amount_minor > 0 and claim_amount_minor <= 1000000000000000),
  decision                 text not null default 'pending' check (decision in ('pending','approved','rejected')),
  approved_minor           bigint check (approved_minor >= 0 and approved_minor <= 1000000000000000),
  rejected_to              text check (rejected_to in ('not_claimed','written_off')),
  reimbursed_minor         bigint not null default 0 check (reimbursed_minor >= 0),
  reimbursed_expense_minor bigint not null default 0 check (reimbursed_expense_minor >= 0),
  released_at              timestamptz,
  created_at               timestamptz not null default now(),
  updated_at               timestamptz not null default now(),
  constraint reimbursement_claim_items_claim_fk foreign key (claim_id, user_id) references reimbursement_claims (id, user_id) on delete cascade,
  constraint reimbursement_claim_items_approved check ((decision = 'approved') = (approved_minor is not null and approved_minor > 0)),
  constraint reimbursement_claim_items_approved_le check (approved_minor is null or approved_minor <= claim_amount_minor),
  constraint reimbursement_claim_items_rejected check ((decision = 'rejected') = (rejected_to is not null)),
  constraint reimbursement_claim_items_rejected_released check (decision <> 'rejected' or released_at is not null),
  constraint reimbursement_claim_items_reimbursed_le check (reimbursed_minor <= coalesce(approved_minor, 0)),
  constraint reimbursement_claim_items_reimbursed_expense_le check (reimbursed_expense_minor <= expense_amount_minor)
);
comment on table reimbursement_claim_items is
  'Reimbursement Claims items: an expense in a claim. expense_amount_minor is what could be claimed when it was added (the expense less refunds, its currency); fx_rate (claim currency per one unit of the expense currency, entered and disclosed) converts it to claim_amount_minor, rounded half away from zero. approved_minor ≤ claim_amount_minor. reimbursed_* is the share of the payments received (claim and expense currency). A live item (released_at null) holds its expense.';
comment on column reimbursement_claim_items.fx_rate is 'Claim-currency units per one unit of the expense currency, as entered when the item was added; null when the currencies are the same.';
-- An expense is in at most one live claim item (ADR-060).
create unique index if not exists reimbursement_claim_items_live_key on reimbursement_claim_items (transaction_id)
  where released_at is null and transaction_id is not null;
create index if not exists reimbursement_claim_items_claim_idx on reimbursement_claim_items (claim_id, position);
create index if not exists reimbursement_claim_items_user_idx on reimbursement_claim_items (user_id);
create index if not exists reimbursement_claim_items_tx_idx on reimbursement_claim_items (transaction_id) where transaction_id is not null;

drop trigger if exists touch_updated_at on reimbursement_claim_items;
create trigger touch_updated_at before update on reimbursement_claim_items for each row execute function montra.touch_updated_at();

alter table reimbursement_claim_items enable row level security;
drop policy if exists worker_all on reimbursement_claim_items;
create policy worker_all on reimbursement_claim_items for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claim_items;
create policy app_owner_read on reimbursement_claim_items for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_claim_items;
create policy app_owner_insert on reimbursement_claim_items for insert to montra_app with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_update on reimbursement_claim_items;
create policy app_owner_update on reimbursement_claim_items for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- Only a draft's items can be removed; submitted claims keep their items.
drop policy if exists app_owner_delete on reimbursement_claim_items;
create policy app_owner_delete on reimbursement_claim_items for delete to montra_app using (user_id = montra.current_user_id()
  and exists (select 1 from reimbursement_claims c where c.id = claim_id and c.status = 'draft'));

-- Unmarking deletes the mark, never while the expense is in a live claim item.
drop policy if exists app_owner_delete on reimbursable_expenses;
create policy app_owner_delete on reimbursable_expenses for delete to montra_app using (user_id = montra.current_user_id()
  and not exists (select 1 from reimbursement_claim_items i where i.transaction_id = reimbursable_expenses.transaction_id and i.released_at is null));

---------------------------------------------------------------------------
-- 7. Payments
---------------------------------------------------------------------------
create table if not exists reimbursement_claim_payments (
  id                 uuid primary key default gen_random_uuid(),
  claim_id           uuid not null,
  user_id            uuid not null references users(id) on delete cascade,
  transaction_id     uuid references transactions(id) on delete set null,
  amount_minor       bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  other_income_minor bigint not null default 0 check (other_income_minor >= 0 and other_income_minor <= 1000000000000000),
  received_on        date not null,
  origin             text not null check (origin in ('recorded','linked')),
  retyped_from       text check (retyped_from in ('income')),
  note               text check (char_length(note) <= 500),
  removed_at         timestamptz,
  created_at         timestamptz not null default now(),
  constraint reimbursement_claim_payments_claim_fk foreign key (claim_id, user_id) references reimbursement_claims (id, user_id) on delete cascade
);
comment on table reimbursement_claim_payments is
  'Reimbursement Claims payments: amount_minor is applied to the claim (claim currency); other_income_minor is the extra above what was still owed that the person marked as other income (it stays income in analytics). origin recorded = a reimbursement Montra recorded; linked = an existing incoming transaction (retyped_from income when it was an income). Removed payments stay as history.';
create index if not exists reimbursement_claim_payments_claim_idx on reimbursement_claim_payments (claim_id, received_on);
create index if not exists reimbursement_claim_payments_user_idx on reimbursement_claim_payments (user_id);
create index if not exists reimbursement_claim_payments_tx_idx on reimbursement_claim_payments (transaction_id) where transaction_id is not null;

alter table reimbursement_claim_payments enable row level security;
drop policy if exists worker_all on reimbursement_claim_payments;
create policy worker_all on reimbursement_claim_payments for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claim_payments;
create policy app_owner_read on reimbursement_claim_payments for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_claim_payments;
create policy app_owner_insert on reimbursement_claim_payments for insert to montra_app with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_update on reimbursement_claim_payments;
create policy app_owner_update on reimbursement_claim_payments for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on reimbursement_claim_payments from montra_app;

---------------------------------------------------------------------------
-- 8. Status timeline (append-only)
---------------------------------------------------------------------------
create table if not exists reimbursement_claim_events (
  id          uuid primary key default gen_random_uuid(),
  claim_id    uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('created','edited','item_added','item_removed','submitted','approved','payment_recorded',
                'payment_removed','paid','closed','cancelled','pack_created','reminder_sent')),
  from_status text,
  to_status   text,
  on_date     date,
  ref_id      uuid,
  at          timestamptz not null default now(),
  constraint reimbursement_claim_events_claim_fk foreign key (claim_id, user_id) references reimbursement_claims (id, user_id) on delete cascade
);
comment on table reimbursement_claim_events is 'Reimbursement Claims timeline (append-only): each status change, item, payment, pack and reminder, with the date it happened (on_date) where one applies.';
create index if not exists reimbursement_claim_events_claim_idx on reimbursement_claim_events (claim_id, at);
create index if not exists reimbursement_claim_events_user_idx on reimbursement_claim_events (user_id);

alter table reimbursement_claim_events enable row level security;
drop policy if exists worker_all on reimbursement_claim_events;
create policy worker_all on reimbursement_claim_events for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claim_events;
create policy app_owner_read on reimbursement_claim_events for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_claim_events;
create policy app_owner_insert on reimbursement_claim_events for insert to montra_app with check (user_id = montra.current_user_id());
select make_append_only('reimbursement_claim_events');

---------------------------------------------------------------------------
-- 9. Claim packs
---------------------------------------------------------------------------
create table if not exists reimbursement_claim_packs (
  id          uuid primary key default gen_random_uuid(),
  claim_id    uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  parts       text[] not null check (cardinality(parts) <= 5
                and parts <@ array['receipts','categories','descriptions','notes','csv']::text[]),
  pdf_file_id uuid references files(id) on delete set null,
  csv_file_id uuid references files(id) on delete set null,
  expires_at  timestamptz not null,
  created_at  timestamptz not null default now(),
  constraint reimbursement_claim_packs_claim_fk foreign key (claim_id, user_id) references reimbursement_claims (id, user_id) on delete cascade,
  constraint reimbursement_claim_packs_csv check (csv_file_id is null or 'csv' = any(parts))
);
comment on table reimbursement_claim_packs is
  'Reimbursement Claims packs: a PDF with the claim summary table plus only the ticked parts (receipts, categories, descriptions, notes) and, when ticked, a CSV. Files of purpose claim_pack, downloaded through short-lived signed links; there is no public link.';
create index if not exists reimbursement_claim_packs_claim_idx on reimbursement_claim_packs (claim_id, created_at desc);
create index if not exists reimbursement_claim_packs_user_idx on reimbursement_claim_packs (user_id);
create index if not exists reimbursement_claim_packs_pdf_idx on reimbursement_claim_packs (pdf_file_id) where pdf_file_id is not null;
create index if not exists reimbursement_claim_packs_csv_idx on reimbursement_claim_packs (csv_file_id) where csv_file_id is not null;

alter table reimbursement_claim_packs enable row level security;
drop policy if exists worker_all on reimbursement_claim_packs;
create policy worker_all on reimbursement_claim_packs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claim_packs;
create policy app_owner_read on reimbursement_claim_packs for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on reimbursement_claim_packs;
create policy app_owner_insert on reimbursement_claim_packs for insert to montra_app with check (user_id = montra.current_user_id());
select make_append_only('reimbursement_claim_packs');

---------------------------------------------------------------------------
-- 10. Reminder sent-markers (once per submission)
---------------------------------------------------------------------------
create table if not exists reimbursement_claim_reminders (
  claim_id uuid not null,
  user_id  uuid not null references users(id) on delete cascade,
  kind     text not null check (kind in ('waiting_30d')),
  due_key  text not null check (char_length(due_key) between 1 and 40),
  sent_at  timestamptz not null default now(),
  primary key (claim_id, kind, due_key),
  constraint reimbursement_claim_reminders_claim_fk foreign key (claim_id, user_id) references reimbursement_claims (id, user_id) on delete cascade
);
comment on table reimbursement_claim_reminders is
  'Reimbursement Claims reminder markers: one row per claim, kind and submission date. The scheduler notifies only when it inserts the row, so "A claim has been waiting for {n} days" fires once.';
create index if not exists reimbursement_claim_reminders_user_idx on reimbursement_claim_reminders (user_id);

alter table reimbursement_claim_reminders enable row level security;
drop policy if exists worker_all on reimbursement_claim_reminders;
create policy worker_all on reimbursement_claim_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on reimbursement_claim_reminders;
create policy app_owner_read on reimbursement_claim_reminders for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on reimbursement_claim_reminders from montra_app;

---------------------------------------------------------------------------
-- 11. Guard: claimed expenses and claim payments keep their money facts
---------------------------------------------------------------------------
-- An expense in a live claim item, and an incoming transaction linked to a
-- live claim payment, cannot change amount, currency, type or status, or
-- be voided, by any path; a refund cannot be added to a claimed expense
-- (the claim already says how much of it comes back). The API checks
-- first and answers 422 claim_linked; this keeps every other path honest.
create or replace function montra.transactions_claim_link_guard() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  if tg_op = 'INSERT' then
    if new.original_transaction_id is not null and exists (select 1 from reimbursement_claim_items i
        where i.transaction_id = new.original_transaction_id and i.released_at is null) then
      raise exception 'this expense is in a reimbursement claim' using errcode = '23514', constraint = 'transactions_claim_link';
    end if;
    return new;
  end if;
  if (new.amount_minor is distinct from old.amount_minor or new.currency is distinct from old.currency
      or new.type is distinct from old.type or new.status is distinct from old.status or new.deleted_at is distinct from old.deleted_at)
     and (exists (select 1 from reimbursement_claim_items i where i.transaction_id = old.id and i.released_at is null)
          or exists (select 1 from reimbursement_claim_payments p where p.transaction_id = old.id and p.removed_at is null)) then
    raise exception 'this transaction is linked to a reimbursement claim' using errcode = '23514', constraint = 'transactions_claim_link';
  end if;
  return new;
end $$;
revoke all on function montra.transactions_claim_link_guard() from public;

drop trigger if exists transactions_claim_link_guard on montra.transactions;
create trigger transactions_claim_link_guard before update of amount_minor, currency, type, status, deleted_at on montra.transactions
  for each row execute function montra.transactions_claim_link_guard();
drop trigger if exists transactions_claim_link_guard_insert on montra.transactions;
create trigger transactions_claim_link_guard_insert before insert on montra.transactions
  for each row when (new.original_transaction_id is not null) execute function montra.transactions_claim_link_guard();
