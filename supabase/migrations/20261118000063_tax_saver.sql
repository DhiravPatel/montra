-- Tax Saver Tracker (India) (docs/WAVE3_FEATURES.md §6, docs/FEATURES.md
-- §3.47, ADR-064): a per-financial-year (April–March) record of deductions
-- compared with the limits Montra recorded for that year, with proofs, rent
-- receipts and a proof pack. It is a tracker, not tax advice: nothing here
-- computes tax, recommends a regime or computes an HRA exemption.
--
-- Everything is keyed on stable deduction categories, never on section
-- numbers (the Income-tax Act, 2025 replaces the 1961 Act from 1 April
-- 2026 with different numbering). The limits themselves are versioned data
-- shipped with the backend (internal/taxsaver/limits/*.json), not rows.
--
-- 1. Shared check constraints are extended in place: notifications category
--    'tax_saver', search scope 'tax_entries', file purposes 'tax_proof'
--    (uploaded proofs: private, counted in the storage allowance, location
--    metadata refused) and 'tax_saver_export' (generated rent receipts and
--    proof packs: private, expiring, signed downloads only).
-- 2. tax_saver_settings: the December/January proofs reminder (on unless
--    turned off) and whether the dashboard widget is pinned outside
--    January–March. A row is created on the person's first Tax Saver write.
-- 3. tax_saver_years: per financial year, the senior-citizen choices that
--    pick the limit variant, and the lock: a locked year keeps a snapshot
--    of the pulled amounts (Loans, Investments) taken when it was locked.
-- 4. tax_saver_entries: what the person tracked (by hand or from one of
--    their transactions) in a category, in INR minor units, dated inside
--    the year. Removed entries stay as history (removed_at). A transaction
--    backs at most one live entry. reference_last4 keeps at most 4 letters
--    or digits of a policy or receipt reference; PAN and Aadhaar are never
--    stored (the API refuses them in every text field).
-- 5. tax_saver_entry_proofs: files (purpose tax_proof) attached to entries.
-- 6. tax_saver_sources: the person's first-time decision on each pulled
--    source (a loan, an investment holding): confirmed or ignored, and for
--    NPS the category its contributions count in.
-- 7. tax_saver_documents: generated rent receipts and proof packs (files
--    of purpose tax_saver_export; no public URL).
-- 8. tax_saver_reminders: the durable sent-marker that makes the proofs
--    reminder fire once per financial year and month (December, January).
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
    ('montra.notifications', 'notifications_category_check', 'tax_saver'),
    ('montra.search_history', 'search_history_scope_check', 'tax_entries'),
    ('montra.files', 'files_purpose_check', 'tax_proof'),
    ('montra.files', 'files_purpose_check', 'tax_saver_export')) as v(tbl, con, val)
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
-- 2. Settings
---------------------------------------------------------------------------
create table if not exists tax_saver_settings (
  user_id           uuid primary key references users(id) on delete cascade,
  reminders_enabled boolean not null default true,
  widget_pinned     boolean not null default false,
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now()
);
comment on table tax_saver_settings is
  'Tax Saver settings: reminders_enabled sends "Time to gather your investment proofs." once in December and once in January per financial year; widget_pinned keeps the dashboard widget tax_saver visible outside January–March. Created on the first Tax Saver write; no row = no reminders.';

drop trigger if exists touch_updated_at on tax_saver_settings;
create trigger touch_updated_at before update on tax_saver_settings for each row execute function montra.touch_updated_at();

alter table tax_saver_settings enable row level security;
drop policy if exists worker_all on tax_saver_settings;
create policy worker_all on tax_saver_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_settings;
create policy app_owner_read on tax_saver_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_settings;
create policy app_owner_insert on tax_saver_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on tax_saver_settings;
create policy app_owner_update on tax_saver_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on tax_saver_settings from montra_app;

---------------------------------------------------------------------------
-- 3. Financial years (senior choices and the lock)
---------------------------------------------------------------------------
create table if not exists tax_saver_years (
  user_id         uuid not null references users(id) on delete cascade,
  fy_start        smallint not null check (fy_start between 2000 and 2100),
  self_senior     boolean not null default false,
  parents_senior  boolean not null default false,
  locked_at       timestamptz,
  locked_snapshot jsonb,
  version         integer not null default 1,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  primary key (user_id, fy_start),
  constraint tax_saver_years_lock check ((locked_at is null) = (locked_snapshot is null))
);
comment on table tax_saver_years is
  'Tax Saver financial years (fy_start 2025 = FY 2025-26, 1 April 2025 to 31 March 2026): the senior-citizen choices that pick a limit variant (self_senior: health insurance for yourself and family, and savings interest; parents_senior: health insurance for parents) and the lock.';
comment on column tax_saver_years.locked_snapshot is
  'Taken when the year is locked: the pulled amounts (confirmed Loans and Investments sources, INR minor units) and the limits table status at that moment. A locked year shows this instead of live figures; unlocking clears it.';

drop trigger if exists touch_updated_at on tax_saver_years;
create trigger touch_updated_at before update on tax_saver_years for each row execute function montra.touch_updated_at();

alter table tax_saver_years enable row level security;
drop policy if exists worker_all on tax_saver_years;
create policy worker_all on tax_saver_years for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_years;
create policy app_owner_read on tax_saver_years for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_years;
create policy app_owner_insert on tax_saver_years for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on tax_saver_years;
create policy app_owner_update on tax_saver_years for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on tax_saver_years from montra_app;

---------------------------------------------------------------------------
-- 4. Entries
---------------------------------------------------------------------------
create table if not exists tax_saver_entries (
  id                   uuid primary key default gen_random_uuid(),
  user_id              uuid not null references users(id) on delete cascade,
  fy_start             smallint not null check (fy_start between 2000 and 2100),
  category             text not null check (category in ('investments_and_insurance','nps_additional','health_insurance_self_family',
                         'health_insurance_parents','preventive_health_checkup','education_loan_interest','home_loan_interest_self_occupied',
                         'home_loan_principal','donations','savings_interest','rent_paid')),
  description          text not null check (char_length(description) between 1 and 200),
  amount_minor         bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency             text not null default 'INR' check (currency = 'INR'),
  entry_date           date not null,
  checkup_for          text check (checkup_for in ('self_family','parents')),
  donation_eligibility smallint check (donation_eligibility in (50, 100)),
  reference_last4      text check (reference_last4 ~ '^[A-Za-z0-9]{1,4}$'),
  notes                text check (char_length(notes) <= 1000),
  source               text not null default 'manual' check (source in ('manual','transaction')),
  transaction_id       uuid references transactions(id) on delete set null,
  removed_at           timestamptz,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint tax_saver_entries_owner unique (id, user_id),
  constraint tax_saver_entries_in_year check (entry_date between make_date(fy_start, 4, 1) and make_date(fy_start + 1, 3, 31)),
  constraint tax_saver_entries_checkup check ((category = 'preventive_health_checkup') = (checkup_for is not null)),
  constraint tax_saver_entries_donation check ((category = 'donations') = (donation_eligibility is not null))
);
comment on table tax_saver_entries is
  'Tax Saver entries: an amount the person tracked in a deduction category for a financial year (INR minor units, dated 1 April–31 March), by hand or from one of their transactions. Removed entries stay as history. reference_last4 keeps at most 4 letters or digits of a policy or receipt reference; PAN and Aadhaar are never stored.';
comment on column tax_saver_entries.checkup_for is
  'Preventive health check-up only: who it was for (self_family or parents); it counts inside that health insurance limit.';
comment on column tax_saver_entries.donation_eligibility is
  'Donations only: the eligibility the person chose (50 or 100 percent). Montra does not compute a qualifying limit.';
create index if not exists tax_saver_entries_year_idx on tax_saver_entries (user_id, fy_start, category) where removed_at is null;
create index if not exists tax_saver_entries_user_idx on tax_saver_entries (user_id, created_at desc);
create unique index if not exists tax_saver_entries_tx_once on tax_saver_entries (transaction_id)
  where transaction_id is not null and removed_at is null;

drop trigger if exists touch_updated_at on tax_saver_entries;
create trigger touch_updated_at before update on tax_saver_entries for each row execute function montra.touch_updated_at();

alter table tax_saver_entries enable row level security;
drop policy if exists worker_all on tax_saver_entries;
create policy worker_all on tax_saver_entries for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_entries;
create policy app_owner_read on tax_saver_entries for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_entries;
create policy app_owner_insert on tax_saver_entries for insert to montra_app with check (user_id = montra.current_user_id()
  and (transaction_id is null or exists (select 1 from transactions t where t.id = transaction_id and t.user_id = montra.current_user_id())));
drop policy if exists app_owner_update on tax_saver_entries;
create policy app_owner_update on tax_saver_entries for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on tax_saver_entries from montra_app;

---------------------------------------------------------------------------
-- 5. Proofs
---------------------------------------------------------------------------
create table if not exists tax_saver_entry_proofs (
  entry_id   uuid not null,
  user_id    uuid not null references users(id) on delete cascade,
  file_id    uuid not null references files(id) on delete cascade,
  created_at timestamptz not null default now(),
  primary key (entry_id, file_id),
  constraint tax_saver_entry_proofs_entry_fk foreign key (entry_id, user_id) references tax_saver_entries (id, user_id) on delete cascade
);
comment on table tax_saver_entry_proofs is
  'Tax Saver proofs: the person''s files (purpose tax_proof: receipts, certificates, rent agreements) attached to an entry. Private; counted in the storage allowance.';
create index if not exists tax_saver_entry_proofs_user_idx on tax_saver_entry_proofs (user_id);
create index if not exists tax_saver_entry_proofs_file_idx on tax_saver_entry_proofs (file_id);

alter table tax_saver_entry_proofs enable row level security;
drop policy if exists worker_all on tax_saver_entry_proofs;
create policy worker_all on tax_saver_entry_proofs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_entry_proofs;
create policy app_owner_read on tax_saver_entry_proofs for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_entry_proofs;
create policy app_owner_insert on tax_saver_entry_proofs for insert to montra_app with check (user_id = montra.current_user_id()
  and exists (select 1 from files f where f.id = file_id and f.owner_user_id = montra.current_user_id() and f.purpose = 'tax_proof'));
drop policy if exists app_owner_delete on tax_saver_entry_proofs;
create policy app_owner_delete on tax_saver_entry_proofs for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 6. Pulled sources (first-time confirmation)
---------------------------------------------------------------------------
create table if not exists tax_saver_sources (
  user_id     uuid not null references users(id) on delete cascade,
  source_kind text not null check (source_kind in ('loan','investment')),
  source_id   uuid not null,
  decision    text not null check (decision in ('confirmed','ignored')),
  category    text check (category in ('investments_and_insurance','nps_additional')),
  version     integer not null default 1,
  decided_at  timestamptz not null default now(),
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  primary key (user_id, source_kind, source_id)
);
comment on table tax_saver_sources is
  'Tax Saver pulled sources: the person''s decision on each loan or investment holding the first time it appears (confirmed: its paid amounts count, live until the year is locked; ignored: never counted). category: for NPS, the category its contributions count in.';

drop trigger if exists touch_updated_at on tax_saver_sources;
create trigger touch_updated_at before update on tax_saver_sources for each row execute function montra.touch_updated_at();

alter table tax_saver_sources enable row level security;
drop policy if exists worker_all on tax_saver_sources;
create policy worker_all on tax_saver_sources for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_sources;
create policy app_owner_read on tax_saver_sources for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_sources;
create policy app_owner_insert on tax_saver_sources for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on tax_saver_sources;
create policy app_owner_update on tax_saver_sources for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on tax_saver_sources from montra_app;

---------------------------------------------------------------------------
-- 7. Generated documents (rent receipts, proof packs)
---------------------------------------------------------------------------
create table if not exists tax_saver_documents (
  id            uuid primary key default gen_random_uuid(),
  user_id       uuid not null references users(id) on delete cascade,
  fy_start      smallint not null check (fy_start between 2000 and 2100),
  kind          text not null check (kind in ('rent_receipts','proof_pack')),
  receipt_count integer not null default 0 check (receipt_count between 0 and 12),
  pdf_file_id   uuid references files(id) on delete set null,
  csv_file_id   uuid references files(id) on delete set null,
  expires_at    timestamptz not null,
  created_at    timestamptz not null default now(),
  constraint tax_saver_documents_csv check (csv_file_id is null or kind = 'proof_pack')
);
comment on table tax_saver_documents is
  'Tax Saver generated documents: rent receipts (one per month or quarter; the Landlord PAN line is printed blank, Montra never stores a PAN) and proof packs (PDF and CSV of the entries and proofs). Files of purpose tax_saver_export, downloaded through short-lived signed links; there is no public link.';
create index if not exists tax_saver_documents_user_idx on tax_saver_documents (user_id, fy_start, created_at desc);
create index if not exists tax_saver_documents_pdf_idx on tax_saver_documents (pdf_file_id) where pdf_file_id is not null;
create index if not exists tax_saver_documents_csv_idx on tax_saver_documents (csv_file_id) where csv_file_id is not null;

alter table tax_saver_documents enable row level security;
drop policy if exists worker_all on tax_saver_documents;
create policy worker_all on tax_saver_documents for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_documents;
create policy app_owner_read on tax_saver_documents for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on tax_saver_documents;
create policy app_owner_insert on tax_saver_documents for insert to montra_app with check (user_id = montra.current_user_id());
select make_append_only('tax_saver_documents');

---------------------------------------------------------------------------
-- 8. Reminder sent-markers (once per financial year and month)
---------------------------------------------------------------------------
create table if not exists tax_saver_reminders (
  user_id    uuid not null references users(id) on delete cascade,
  fy_start   smallint not null check (fy_start between 2000 and 2100),
  month      smallint not null check (month in (12, 1)),
  sent_at    timestamptz not null default now(),
  primary key (user_id, fy_start, month)
);
comment on table tax_saver_reminders is
  'Tax Saver: durable sent-markers for "Time to gather your investment proofs." (December and January of each financial year), so each fires exactly once.';

alter table tax_saver_reminders enable row level security;
drop policy if exists worker_all on tax_saver_reminders;
create policy worker_all on tax_saver_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on tax_saver_reminders;
create policy app_owner_read on tax_saver_reminders for select to montra_app using (user_id = montra.current_user_id());
select make_append_only('tax_saver_reminders');
