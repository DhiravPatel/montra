-- Insurance Tracker (docs/WAVE4_FEATURES.md §2, docs/FEATURES.md §3.50,
-- ADR-070): policies, premiums and renewals, cover on record against the
-- person's own targets, and a claims log. Montra never stores a full
-- policy number, never contacts an insurer and never recommends a product
-- or an amount of cover.
--
-- 1. Shared check constraints are extended in place: notifications
--    category 'insurance', search scope 'policies' and the file purpose
--    'insurance_document'.
-- 2. insurance_policies: kind, label, insurer label, at most the last 4
--    characters of the policy number (ref_last4, never the number), who is
--    covered and the nominees (labels), an agent or helpline label and
--    phone, notes, a motor policy's vehicle in Things I Own, a health
--    policy's top-up and room-rent notes. status holds what the person
--    recorded (active, matured, surrendered, claimed_out, closed); "in
--    grace" and "lapsed" are computed from the premium schedule and today
--    (domain/inscalc), so they need no job to stay right. reinstated_on is
--    the day of the last reinstatement.
-- 3. insurance_policy_terms: one row per term (term_no 1, 2, …). The
--    policy's current_term is the live one; "Renew" adds the next term and
--    older terms stay as history. A term holds the dates, the cover (sum
--    insured) and the premium terms (amount, frequency, first due date,
--    grace days). Due dates are computed from first_due_on.
-- 4. insurance_premium_payments: a premium is paid when one of the
--    person's transactions is linked to its due date. A transaction pays
--    at most one premium (unique index) and a due date has at most one
--    live payment. A payment counts only while its transaction is posted
--    and not deleted, so voiding the transaction un-pays the premium.
--    Removed payments stay as history.
-- 5. insurance_policy_documents: the person's own files (purpose
--    insurance_document) attached to a policy.
-- 6. insurance_claims and insurance_claim_documents: the claims log.
-- 7. insurance_cover_targets: the person's own target for life or health
--    cover in a currency (R4).
-- 8. insurance_settings: which reminders are on.
-- 9. insurance_reminders: the durable sent-marker that makes each
--    reminder fire exactly once.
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
    ('montra.notifications', 'notifications_category_check', 'insurance'),
    ('montra.search_history', 'search_history_scope_check', 'policies'),
    ('montra.files', 'files_purpose_check', 'insurance_document')) as v(tbl, con, val)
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
-- 2. Policies
---------------------------------------------------------------------------
create table if not exists insurance_policies (
  id              uuid primary key default gen_random_uuid(),
  user_id         uuid not null references users(id) on delete cascade,
  kind            text not null check (kind in ('term_life','savings_life','health','personal_accident','critical_illness',
                    'motor','home','travel','other')),
  label           text not null check (char_length(label) between 1 and 120),
  insurer_label   text check (char_length(insurer_label) between 1 and 120),
  ref_last4       text check (ref_last4 ~ '^[A-Za-z0-9]{1,4}$'),
  currency        text not null references currencies(code),
  covered_people  text[] not null default '{}',
  nominees        text[] not null default '{}',
  agent_label     text check (char_length(agent_label) between 1 and 120),
  agent_phone     text check (char_length(agent_phone) between 3 and 20),
  notes           text check (char_length(notes) <= 1000),
  top_up_note     text check (char_length(top_up_note) between 1 and 300),
  room_rent_note  text check (char_length(room_rent_note) between 1 and 300),
  owned_item_id   uuid references owned_items(id) on delete set null,
  status          text not null default 'active' check (status in ('active','matured','surrendered','claimed_out','closed')),
  ended_on        date,
  reinstated_on   date,
  current_term    integer not null default 1 check (current_term between 1 and 200),
  version         integer not null default 1,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  constraint insurance_policies_people check (coalesce(array_length(covered_people, 1), 0) <= 10
    and coalesce(array_length(nominees, 1), 0) <= 10),
  constraint insurance_policies_health_notes check (kind = 'health' or (top_up_note is null and room_rent_note is null)),
  constraint insurance_policies_vehicle check (kind = 'motor' or owned_item_id is null),
  constraint insurance_policies_ended check ((status = 'active') = (ended_on is null))
);
comment on table insurance_policies is
  'Insurance Tracker policies (private). status is what the person recorded: active, matured, surrendered, claimed_out or closed; "in grace" and "lapsed" are computed from the current term''s premium schedule and today. ref_last4 keeps at most 4 characters of the policy number, never the number. covered_people and nominees are labels; agent_phone is the only contact detail. reinstated_on: premiums left unpaid on or before it no longer lapse the policy. current_term points at the live row of insurance_policy_terms.';
create unique index if not exists insurance_policies_id_user_key on insurance_policies (id, user_id);
create index if not exists insurance_policies_user_status_idx on insurance_policies (user_id, status, created_at desc);
create index if not exists insurance_policies_item_idx on insurance_policies (owned_item_id) where owned_item_id is not null;
create index if not exists insurance_policies_search_trgm on insurance_policies using gin (label gin_trgm_ops);

drop trigger if exists touch_updated_at on insurance_policies;
create trigger touch_updated_at before update on insurance_policies for each row execute function montra.touch_updated_at();

alter table insurance_policies enable row level security;
drop policy if exists worker_all on insurance_policies;
create policy worker_all on insurance_policies for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_policies;
create policy app_owner_read on insurance_policies for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_policies;
create policy app_owner_insert on insurance_policies for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on insurance_policies;
create policy app_owner_update on insurance_policies for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- The person may delete a policy (after confirming): its terms, payments, documents and claims go with it; linked
-- transactions are untouched.
drop policy if exists app_owner_delete on insurance_policies;
create policy app_owner_delete on insurance_policies for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Terms
---------------------------------------------------------------------------
create table if not exists insurance_policy_terms (
  id              uuid primary key default gen_random_uuid(),
  policy_id       uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  term_no         integer not null check (term_no between 1 and 200),
  start_on        date not null,
  end_on          date,
  cover_minor     bigint check (cover_minor > 0 and cover_minor <= 1000000000000000),
  premium_minor   bigint check (premium_minor > 0 and premium_minor <= 1000000000000000),
  frequency       text check (frequency in ('once','monthly','quarterly','half_yearly','yearly')),
  first_due_on    date,
  grace_days      smallint not null default 30 check (grace_days between 0 and 365),
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  constraint insurance_policy_terms_policy_fk foreign key (policy_id, user_id) references insurance_policies (id, user_id) on delete cascade,
  constraint insurance_policy_terms_key unique (policy_id, term_no),
  constraint insurance_policy_terms_dates check (end_on is null or end_on >= start_on),
  constraint insurance_policy_terms_premium check ((premium_minor is null) = (frequency is null) and (premium_minor is null) = (first_due_on is null))
);
comment on table insurance_policy_terms is
  'One term of a policy (private): dates, cover (sum insured) and premium terms. Due dates run from first_due_on by frequency and stop before end_on (no end date: the term never ends). "Renew" adds the next term_no; earlier terms stay as history. Changing the frequency moves first_due_on to the next unpaid premium, so paid history is kept and future dues are rebuilt.';
create index if not exists insurance_policy_terms_user_idx on insurance_policy_terms (user_id);
create index if not exists insurance_policy_terms_end_idx on insurance_policy_terms (end_on) where end_on is not null;

drop trigger if exists touch_updated_at on insurance_policy_terms;
create trigger touch_updated_at before update on insurance_policy_terms for each row execute function montra.touch_updated_at();

alter table insurance_policy_terms enable row level security;
drop policy if exists worker_all on insurance_policy_terms;
create policy worker_all on insurance_policy_terms for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_policy_terms;
create policy app_owner_read on insurance_policy_terms for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_policy_terms;
create policy app_owner_insert on insurance_policy_terms for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on insurance_policy_terms;
create policy app_owner_update on insurance_policy_terms for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- Terms are history: they go only with their policy (cascade).
revoke delete on insurance_policy_terms from montra_app;

---------------------------------------------------------------------------
-- 4. Premium payments
---------------------------------------------------------------------------
create table if not exists insurance_premium_payments (
  id              uuid primary key default gen_random_uuid(),
  policy_id       uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  term_no         integer not null check (term_no between 1 and 200),
  due_on          date not null,
  amount_minor    bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  paid_on         date not null,
  transaction_id  uuid references transactions(id) on delete set null,
  source          text not null default 'linked' check (source in ('linked','recorded')),
  removed_at      timestamptz,
  created_at      timestamptz not null default now(),
  constraint insurance_premium_payments_policy_fk foreign key (policy_id, user_id) references insurance_policies (id, user_id) on delete cascade
);
comment on table insurance_premium_payments is
  'Premium payments (private): the transaction the person linked to a due date (source linked), or the expense recorded from the due row (source recorded). amount_minor and paid_on are the transaction''s amount and date when it was linked. A payment counts only while its transaction is posted and not deleted, so a voided transaction un-pays the premium. A transaction pays at most one premium. Removed payments (removed_at) stay as history.';
create index if not exists insurance_premium_payments_policy_idx on insurance_premium_payments (policy_id, term_no, due_on);
create index if not exists insurance_premium_payments_user_idx on insurance_premium_payments (user_id);
create unique index if not exists insurance_premium_payments_due_key on insurance_premium_payments (policy_id, term_no, due_on)
  where removed_at is null;
create unique index if not exists insurance_premium_payments_transaction_key on insurance_premium_payments (transaction_id)
  where transaction_id is not null and removed_at is null;

alter table insurance_premium_payments enable row level security;
drop policy if exists worker_all on insurance_premium_payments;
create policy worker_all on insurance_premium_payments for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_premium_payments;
create policy app_owner_read on insurance_premium_payments for select to montra_app using (user_id = montra.current_user_id());
-- A payment can only point at the person's own transaction.
drop policy if exists app_owner_insert on insurance_premium_payments;
create policy app_owner_insert on insurance_premium_payments for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id()));
drop policy if exists app_owner_update on insurance_premium_payments;
create policy app_owner_update on insurance_premium_payments for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on insurance_premium_payments from montra_app;

---------------------------------------------------------------------------
-- 5. Policy documents
---------------------------------------------------------------------------
create table if not exists insurance_policy_documents (
  policy_id   uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  file_id     uuid not null references files(id) on delete cascade,
  created_at  timestamptz not null default now(),
  primary key (policy_id, file_id),
  constraint insurance_policy_documents_policy_fk foreign key (policy_id, user_id) references insurance_policies (id, user_id) on delete cascade
);
comment on table insurance_policy_documents is
  'Policy documents (private): the person''s own files (purpose insurance_document: the policy schedule, receipts, cards) attached to a policy. Counted in the storage allowance.';
create index if not exists insurance_policy_documents_user_idx on insurance_policy_documents (user_id);
create index if not exists insurance_policy_documents_file_idx on insurance_policy_documents (file_id);

alter table insurance_policy_documents enable row level security;
drop policy if exists worker_all on insurance_policy_documents;
create policy worker_all on insurance_policy_documents for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_policy_documents;
create policy app_owner_read on insurance_policy_documents for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_policy_documents;
create policy app_owner_insert on insurance_policy_documents for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from files f where f.id = file_id and f.owner_user_id = montra.current_user_id() and f.purpose = 'insurance_document'));
drop policy if exists app_owner_delete on insurance_policy_documents;
create policy app_owner_delete on insurance_policy_documents for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 6. Claims
---------------------------------------------------------------------------
create table if not exists insurance_claims (
  id              uuid primary key default gen_random_uuid(),
  policy_id       uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  claim_date      date not null,
  what_for        text not null check (char_length(what_for) between 1 and 300),
  claimed_minor   bigint not null check (claimed_minor > 0 and claimed_minor <= 1000000000000000),
  settled_minor   bigint check (settled_minor >= 0 and settled_minor <= 1000000000000000),
  status          text not null default 'filed' check (status in ('filed','in_review','settled','partly_settled','rejected','withdrawn')),
  transaction_id  uuid references transactions(id) on delete set null,
  version         integer not null default 1,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  constraint insurance_claims_policy_fk foreign key (policy_id, user_id) references insurance_policies (id, user_id) on delete cascade,
  constraint insurance_claims_settled check (
    (status in ('settled','partly_settled') and settled_minor is not null and settled_minor > 0)
    or (status in ('filed','in_review','rejected','withdrawn') and settled_minor is null)),
  constraint insurance_claims_partly check (status <> 'partly_settled' or settled_minor < claimed_minor),
  constraint insurance_claims_transaction check (transaction_id is null or status in ('settled','partly_settled'))
);
comment on table insurance_claims is
  'Claims log of a policy (private): date, what for, amount claimed and settled (in the policy''s currency), status, and for a settled or partly settled claim the income transaction that received the money.';
create unique index if not exists insurance_claims_id_user_key on insurance_claims (id, user_id);
create index if not exists insurance_claims_policy_idx on insurance_claims (policy_id, claim_date desc);
create index if not exists insurance_claims_user_idx on insurance_claims (user_id);
create unique index if not exists insurance_claims_transaction_key on insurance_claims (transaction_id) where transaction_id is not null;

drop trigger if exists touch_updated_at on insurance_claims;
create trigger touch_updated_at before update on insurance_claims for each row execute function montra.touch_updated_at();

alter table insurance_claims enable row level security;
drop policy if exists worker_all on insurance_claims;
create policy worker_all on insurance_claims for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_claims;
create policy app_owner_read on insurance_claims for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_claims;
create policy app_owner_insert on insurance_claims for insert to montra_app with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_update on insurance_claims;
create policy app_owner_update on insurance_claims for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_delete on insurance_claims;
create policy app_owner_delete on insurance_claims for delete to montra_app using (user_id = montra.current_user_id());

create table if not exists insurance_claim_documents (
  claim_id    uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  file_id     uuid not null references files(id) on delete cascade,
  created_at  timestamptz not null default now(),
  primary key (claim_id, file_id),
  constraint insurance_claim_documents_claim_fk foreign key (claim_id, user_id) references insurance_claims (id, user_id) on delete cascade
);
comment on table insurance_claim_documents is
  'Claim documents (private): the person''s own files (purpose insurance_document: bills, discharge summaries, letters) attached to a claim.';
create index if not exists insurance_claim_documents_user_idx on insurance_claim_documents (user_id);
create index if not exists insurance_claim_documents_file_idx on insurance_claim_documents (file_id);

alter table insurance_claim_documents enable row level security;
drop policy if exists worker_all on insurance_claim_documents;
create policy worker_all on insurance_claim_documents for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_claim_documents;
create policy app_owner_read on insurance_claim_documents for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_claim_documents;
create policy app_owner_insert on insurance_claim_documents for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from files f where f.id = file_id and f.owner_user_id = montra.current_user_id() and f.purpose = 'insurance_document'));
drop policy if exists app_owner_delete on insurance_claim_documents;
create policy app_owner_delete on insurance_claim_documents for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 7. Cover targets
---------------------------------------------------------------------------
create table if not exists insurance_cover_targets (
  user_id       uuid not null references users(id) on delete cascade,
  cover_kind    text not null check (cover_kind in ('life','health')),
  currency      text not null references currencies(code),
  target_minor  bigint not null check (target_minor > 0 and target_minor <= 1000000000000000),
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),
  primary key (user_id, cover_kind, currency)
);
comment on table insurance_cover_targets is
  'The person''s own cover target per currency (private): life (term + savings-linked) or health. Montra never suggests one; without a row no judgement is shown.';

drop trigger if exists touch_updated_at on insurance_cover_targets;
create trigger touch_updated_at before update on insurance_cover_targets for each row execute function montra.touch_updated_at();

alter table insurance_cover_targets enable row level security;
drop policy if exists worker_all on insurance_cover_targets;
create policy worker_all on insurance_cover_targets for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_cover_targets;
create policy app_owner_read on insurance_cover_targets for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_cover_targets;
create policy app_owner_insert on insurance_cover_targets for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on insurance_cover_targets;
create policy app_owner_update on insurance_cover_targets for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on insurance_cover_targets;
create policy app_owner_delete on insurance_cover_targets for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 8. Settings
---------------------------------------------------------------------------
create table if not exists insurance_settings (
  user_id             uuid primary key references users(id) on delete cascade,
  remind_premium_due  boolean not null default true,
  remind_in_grace     boolean not null default true,
  remind_policy_ends  boolean not null default true,
  version             integer not null default 1,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now()
);
comment on table insurance_settings is
  'Insurance Tracker settings (private): which reminders are sent. remind_premium_due = "A premium is due in 30 days / 7 days / tomorrow."; remind_in_grace = "A policy is in its grace period."; remind_policy_ends = "A policy ends in 30 days." No row = all on.';

drop trigger if exists touch_updated_at on insurance_settings;
create trigger touch_updated_at before update on insurance_settings for each row execute function montra.touch_updated_at();

alter table insurance_settings enable row level security;
drop policy if exists worker_all on insurance_settings;
create policy worker_all on insurance_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_settings;
create policy app_owner_read on insurance_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on insurance_settings;
create policy app_owner_insert on insurance_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on insurance_settings;
create policy app_owner_update on insurance_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on insurance_settings from montra_app;

---------------------------------------------------------------------------
-- 9. Reminder markers
---------------------------------------------------------------------------
create table if not exists insurance_reminders (
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('premium_due_30','premium_due_7','premium_due_1','premium_in_grace','policy_ends_30')),
  ref_id      uuid not null,
  due_key     text not null check (char_length(due_key) between 1 and 20),
  sent_at     timestamptz not null default now(),
  primary key (user_id, kind, ref_id, due_key)
);
comment on table insurance_reminders is
  'Insurance reminder markers: premium_due_30 / premium_due_7 / premium_due_1 and premium_in_grace (ref_id = policy, due_key = the premium''s due date) and policy_ends_30 (ref_id = policy, due_key = the end date). A reminder is sent only when its row is inserted, so each fires exactly once.';

alter table insurance_reminders enable row level security;
drop policy if exists worker_all on insurance_reminders;
create policy worker_all on insurance_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on insurance_reminders;
create policy app_owner_read on insurance_reminders for select to montra_app using (user_id = montra.current_user_id());
