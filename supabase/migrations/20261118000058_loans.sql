-- Loans & EMI Planner (docs/WAVE3_FEATURES.md §1, docs/FEATURES.md §3.42,
-- ADR-059): amortization schedules beside the ledger, EMI tracking,
-- prepayment, rate-change, moratorium and foreclosure events, lender
-- schedules, and the debt-free planner. A loan is a plan beside the
-- ledger: it links to a liability account but never changes a balance.
--
-- 1. loans: the terms (principal, annual rate in parts per million of 1,
--    start date, first due date, EMI day, tenure or the person's EMI),
--    the method (Montra's formula or the lender's own table), fees, the
--    "paid before tracking" marker and the lifecycle (active, closed,
--    archived). lender_ref keeps at most 4 letters or digits (never an
--    account number).
-- 2. loan_events: prepayments (one-off or monthly, planned or recorded),
--    rate changes, moratoriums and foreclosures. Voided events stay as
--    history.
-- 3. loan_installments: the current schedule, materialized whenever the
--    terms or events change (schedule_version), so reminders, the
--    calendar, the dashboard and the financial-year figures read it in
--    SQL. It is derived data: regenerated in the same transaction as the
--    change that caused it.
-- 4. loan_lender_rows: the lender's table, one revision per replacement
--    (old revisions are kept).
-- 5. loan_installment_links: transactions linked to installments. A link
--    is a record only: it never changes a balance. Removing one keeps the
--    row (removed_at).
-- 6. loan_timeline: append-only history of each loan.
-- 7. loan_reminders: the durable sent-marker that makes each reminder
--    (due in 3 days, overdue, schedule changed) fire exactly once.
-- 8. loan_planner_presets: the debt-free planner's saved settings,
--    including the APR and minimum-due rule entered for each card.
-- 9. Shared check constraints are extended in place: notifications
--    category 'loans' and search scope 'loans'.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 9. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'loans'),
    ('montra.search_history', 'search_history_scope_check', 'loans')) as v(tbl, con, val)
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
-- 1. Loans
---------------------------------------------------------------------------
create table if not exists loans (
  id                   uuid primary key default gen_random_uuid(),
  user_id              uuid not null references users(id) on delete cascade,
  account_id           uuid not null references financial_accounts(id) on delete cascade,
  lender_label         text not null check (char_length(lender_label) between 1 and 80),
  lender_ref           text check (lender_ref ~ '^[A-Za-z0-9]{1,4}$'),
  loan_type            text not null check (loan_type in ('home','car','two_wheeler','education','personal','gold','consumer_durable',
                         'no_cost_emi','loan_against_property','other')),
  currency             text not null references currencies(code),
  principal_minor      bigint not null check (principal_minor > 0 and principal_minor <= 1000000000000000),
  annual_rate_ppm      integer not null check (annual_rate_ppm between 0 and 999999),
  start_on             date not null,
  first_due_on         date not null,
  emi_day              smallint not null check (emi_day between 1 and 31),
  tenure_months        smallint not null check (tenure_months between 1 and 600),
  emi_minor            bigint check (emi_minor > 0 and emi_minor <= 1000000000000000),
  method               text not null default 'formula' check (method in ('formula','lender_schedule')),
  processing_fee_minor bigint check (processing_fee_minor >= 0 and processing_fee_minor <= 1000000000000000),
  gst_minor            bigint check (gst_minor >= 0 and gst_minor <= 1000000000000000),
  paid_through         smallint not null default 0 check (paid_through between 0 and 600),
  notes                text check (char_length(notes) <= 1000),
  status               text not null default 'active' check (status in ('active','closed')),
  closed_reason        text check (closed_reason in ('foreclosed','repaid')),
  closed_at            timestamptz,
  archived_at          timestamptz,
  schedule_version     integer not null default 1 check (schedule_version >= 1),
  lender_revision      integer not null default 0 check (lender_revision >= 0),
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint loans_id_user_key unique (id, user_id),
  constraint loans_first_due check (first_due_on > start_on),
  constraint loans_closed check ((status = 'closed') = (closed_at is not null and closed_reason is not null)),
  constraint loans_gst_no_cost check (gst_minor is null or loan_type = 'no_cost_emi'),
  constraint loans_lender_rows check (method = 'formula' or lender_revision > 0)
);
comment on table loans is
  'Loans & EMI Planner: a loan''s terms beside the ledger (it links to a liability account and never changes its balance). annual_rate_ppm is the annual rate in parts per million of 1 (8.5 % = 85000); emi_minor is the EMI the person entered (null: the formula over tenure_months). paid_through: installments up to this number were paid before tracking began.';

create index if not exists loans_user_idx on loans (user_id, created_at desc);
create index if not exists loans_account_idx on loans (account_id);

drop trigger if exists touch_updated_at on loans;
create trigger touch_updated_at before update on loans for each row execute function montra.touch_updated_at();

alter table loans enable row level security;
drop policy if exists worker_all on loans;
create policy worker_all on loans for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loans;
create policy app_owner_read on loans for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loans;
create policy app_owner_insert on loans for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on loans;
create policy app_owner_update on loans for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on loans from montra_app;

---------------------------------------------------------------------------
-- 2. Events
---------------------------------------------------------------------------
create table if not exists loan_events (
  id                uuid primary key default gen_random_uuid(),
  loan_id           uuid not null,
  user_id           uuid not null references users(id) on delete cascade,
  kind              text not null check (kind in ('prepayment','rate_change','moratorium','foreclosure')),
  status            text not null default 'recorded' check (status in ('planned','recorded','voided')),
  effective_on      date,
  from_installment  smallint check (from_installment between 1 and 600),
  months            smallint check (months between 1 and 36),
  amount_minor      bigint check (amount_minor >= 0 and amount_minor <= 1000000000000000),
  rate_ppm          integer check (rate_ppm between 0 and 999999),
  mode              text check (mode in ('reduce_tenure','reduce_emi','keep_emi','change_emi','extend_tenure','keep_end_date')),
  interest_paid     boolean not null default false,
  monthly           boolean not null default false,
  transaction_id    uuid references transactions(id) on delete set null,
  note              text check (char_length(note) <= 500),
  confirmed_at      timestamptz,
  voided_at         timestamptz,
  void_reason       text check (char_length(void_reason) between 1 and 300),
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint loan_events_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade,
  constraint loan_events_shape check (
    (kind = 'prepayment' and effective_on is not null and amount_minor > 0 and mode in ('reduce_tenure','reduce_emi')
       and from_installment is null and months is null and rate_ppm is null and not interest_paid)
    or (kind = 'foreclosure' and effective_on is not null and amount_minor is not null and mode is null
       and from_installment is null and months is null and rate_ppm is null and not monthly and not interest_paid)
    or (kind = 'rate_change' and from_installment is not null and rate_ppm is not null and mode in ('keep_emi','change_emi')
       and effective_on is null and months is null and amount_minor is null and not monthly and not interest_paid)
    or (kind = 'moratorium' and from_installment is not null and months is not null and mode in ('extend_tenure','keep_end_date')
       and effective_on is null and rate_ppm is null and amount_minor is null and not monthly)),
  constraint loan_events_planned check (status <> 'planned' or kind = 'prepayment'),
  constraint loan_events_monthly check (not monthly or (kind = 'prepayment' and mode = 'reduce_tenure' and status <> 'recorded')),
  constraint loan_events_voided check ((status = 'voided') = (voided_at is not null))
);
comment on table loan_events is
  'Loans & EMI Planner events: prepayment (on effective_on; monthly = every month from then, always planned), rate change and moratorium (from_installment), foreclosure (on effective_on, amount_minor = the charge). Planned events are in the schedule as the plan; voided events stay as history.';

create index if not exists loan_events_loan_idx on loan_events (loan_id, created_at);
create index if not exists loan_events_transaction_idx on loan_events (transaction_id) where transaction_id is not null;

drop trigger if exists touch_updated_at on loan_events;
create trigger touch_updated_at before update on loan_events for each row execute function montra.touch_updated_at();

alter table loan_events enable row level security;
drop policy if exists worker_all on loan_events;
create policy worker_all on loan_events for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_events;
create policy app_owner_read on loan_events for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loan_events;
create policy app_owner_insert on loan_events for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on loan_events;
create policy app_owner_update on loan_events for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on loan_events from montra_app;

---------------------------------------------------------------------------
-- 3. The current schedule (materialized)
---------------------------------------------------------------------------
create table if not exists loan_installments (
  loan_id            uuid not null,
  user_id            uuid not null references users(id) on delete cascade,
  number             smallint not null check (number between 1 and 600),
  due_on             date not null,
  kind               text not null check (kind in ('installment','final','moratorium_capitalized','moratorium_interest_paid','foreclosure')),
  rate_ppm           integer not null check (rate_ppm between 0 and 999999),
  emi_minor          bigint not null check (emi_minor >= 0),
  opening_minor      bigint not null check (opening_minor >= 0),
  installment_minor  bigint not null check (installment_minor >= 0),
  interest_minor     bigint not null check (interest_minor >= 0),
  principal_minor    bigint not null check (principal_minor >= 0),
  capitalized_minor  bigint not null default 0 check (capitalized_minor >= 0),
  prepayment_minor   bigint not null default 0 check (prepayment_minor >= 0),
  charge_minor       bigint not null default 0 check (charge_minor >= 0),
  closing_minor      bigint not null check (closing_minor >= 0),
  primary key (loan_id, number),
  constraint loan_installments_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade,
  constraint loan_installments_adds_up check (installment_minor = interest_minor + principal_minor + charge_minor - capitalized_minor),
  constraint loan_installments_chain check (closing_minor = opening_minor + capitalized_minor - principal_minor - prepayment_minor)
);
comment on table loan_installments is
  'Loans & EMI Planner: the current schedule of each loan, regenerated with every change to its terms or events (derived, never edited by hand).';

create index if not exists loan_installments_due_idx on loan_installments (user_id, due_on);

alter table loan_installments enable row level security;
drop policy if exists worker_all on loan_installments;
create policy worker_all on loan_installments for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on loan_installments;
create policy app_owner_all on loan_installments for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 4. Lender schedules
---------------------------------------------------------------------------
create table if not exists loan_lender_rows (
  loan_id            uuid not null,
  user_id            uuid not null references users(id) on delete cascade,
  revision           integer not null check (revision >= 1),
  number             smallint not null check (number between 1 and 600),
  due_on             date not null,
  installment_minor  bigint not null check (installment_minor >= 0 and installment_minor <= 1000000000000000),
  interest_minor     bigint not null check (interest_minor >= 0),
  principal_minor    bigint not null check (principal_minor >= 0),
  created_at         timestamptz not null default now(),
  primary key (loan_id, revision, number),
  constraint loan_lender_rows_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade,
  constraint loan_lender_rows_adds_up check (installment_minor = interest_minor + principal_minor)
);
comment on table loan_lender_rows is
  'Loans & EMI Planner: the lender''s own installment table, entered or imported by the person. Each replacement is a new revision; earlier revisions are kept.';

alter table loan_lender_rows enable row level security;
drop policy if exists worker_all on loan_lender_rows;
create policy worker_all on loan_lender_rows for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_lender_rows;
create policy app_owner_read on loan_lender_rows for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loan_lender_rows;
create policy app_owner_insert on loan_lender_rows for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on loan_lender_rows from montra_app;

---------------------------------------------------------------------------
-- 5. Installment links
---------------------------------------------------------------------------
create table if not exists loan_installment_links (
  id                  uuid primary key default gen_random_uuid(),
  loan_id             uuid not null,
  user_id             uuid not null references users(id) on delete cascade,
  installment_number  smallint not null check (installment_number between 1 and 600),
  transaction_id      uuid not null references transactions(id) on delete cascade,
  amount_minor        bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  source              text not null check (source in ('suggestion','manual')),
  removed_at          timestamptz,
  created_at          timestamptz not null default now(),
  constraint loan_installment_links_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade
);
comment on table loan_installment_links is
  'Loans & EMI Planner: a transaction linked to an installment (amount_minor of it applies there). A record only: linking never changes a balance. Removed links keep their row.';

create unique index if not exists loan_installment_links_active_key on loan_installment_links (loan_id, installment_number, transaction_id)
  where removed_at is null;
create index if not exists loan_installment_links_transaction_idx on loan_installment_links (transaction_id) where removed_at is null;

alter table loan_installment_links enable row level security;
drop policy if exists worker_all on loan_installment_links;
create policy worker_all on loan_installment_links for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_installment_links;
create policy app_owner_read on loan_installment_links for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loan_installment_links;
create policy app_owner_insert on loan_installment_links for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on loan_installment_links;
create policy app_owner_update on loan_installment_links for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on loan_installment_links from montra_app;

---------------------------------------------------------------------------
-- 6. Timeline
---------------------------------------------------------------------------
create table if not exists loan_timeline (
  id          bigint generated always as identity primary key,
  loan_id     uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('created','terms_updated','event_recorded','event_planned','event_confirmed','event_voided',
                'links_added','link_removed','paid_through_set','lender_schedule_replaced','method_changed','archived','unarchived',
                'closed','reopened')),
  event_id    uuid references loan_events(id) on delete set null,
  params      jsonb not null default '{}'::jsonb check (jsonb_typeof(params) = 'object'),
  created_at  timestamptz not null default now(),
  constraint loan_timeline_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade
);
comment on table loan_timeline is 'Loans & EMI Planner: the append-only history of each loan (params hold numbers and kinds, never notes).';

create index if not exists loan_timeline_loan_idx on loan_timeline (loan_id, id desc);

alter table loan_timeline enable row level security;
drop policy if exists worker_all on loan_timeline;
create policy worker_all on loan_timeline for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_timeline;
create policy app_owner_read on loan_timeline for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loan_timeline;
create policy app_owner_insert on loan_timeline for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on loan_timeline from montra_app;

---------------------------------------------------------------------------
-- 7. Reminder sent-markers
---------------------------------------------------------------------------
create table if not exists loan_reminders (
  id                  bigint generated always as identity primary key,
  loan_id             uuid not null,
  user_id             uuid not null references users(id) on delete cascade,
  kind                text not null check (kind in ('due_soon','overdue','schedule_changed')),
  installment_number  smallint not null default 0 check (installment_number between 0 and 600),
  schedule_version    integer not null default 0 check (schedule_version >= 0),
  sent_at             timestamptz not null default now(),
  constraint loan_reminders_loan_fk foreign key (loan_id, user_id) references loans (id, user_id) on delete cascade,
  constraint loan_reminders_once unique (loan_id, kind, installment_number, schedule_version)
);
comment on table loan_reminders is
  'Loans & EMI Planner: durable sent-markers (due in 3 days and overdue per installment; schedule changed per schedule version), so each reminder fires exactly once.';

alter table loan_reminders enable row level security;
drop policy if exists worker_all on loan_reminders;
create policy worker_all on loan_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_reminders;
create policy app_owner_read on loan_reminders for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on loan_reminders from montra_app;

---------------------------------------------------------------------------
-- 8. Planner presets
---------------------------------------------------------------------------
create table if not exists loan_planner_presets (
  user_id       uuid primary key references users(id) on delete cascade,
  currency      text references currencies(code),
  strategy      text not null default 'avalanche' check (strategy in ('avalanche','snowball','custom')),
  extra_minor   bigint not null default 0 check (extra_minor >= 0 and extra_minor <= 1000000000000000),
  custom_order  uuid[] not null default '{}' check (cardinality(custom_order) <= 200),
  excluded      uuid[] not null default '{}' check (cardinality(excluded) <= 200),
  card_terms    jsonb not null default '[]'::jsonb check (jsonb_typeof(card_terms) = 'array' and jsonb_array_length(card_terms) <= 100),
  version       integer not null default 1,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
comment on table loan_planner_presets is
  'Loans & EMI Planner: the debt-free planner''s saved settings: strategy, extra monthly amount, custom order, debts left out, and the APR and minimum-due rule entered for each credit card ([{account_id, apr_ppm, min_percent_bp, min_floor_minor}]).';

drop trigger if exists touch_updated_at on loan_planner_presets;
create trigger touch_updated_at before update on loan_planner_presets for each row execute function montra.touch_updated_at();

alter table loan_planner_presets enable row level security;
drop policy if exists worker_all on loan_planner_presets;
create policy worker_all on loan_planner_presets for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on loan_planner_presets;
create policy app_owner_read on loan_planner_presets for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on loan_planner_presets;
create policy app_owner_insert on loan_planner_presets for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on loan_planner_presets;
create policy app_owner_update on loan_planner_presets for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on loan_planner_presets from montra_app;
