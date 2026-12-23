-- Renewals and Documents (docs/FEATURES.md §3.55): expiry reminders for a
-- passport, driving licence, vehicle registration, PUC certificate, rent
-- agreement, membership and the like. Montra keeps a label, who it belongs
-- to and at most the last 4 characters of the document number; never the
-- number and never a file.
--
-- 1. Shared check constraints are extended in place: notifications
--    category 'renewals' and search scope 'documents'.
-- 2. renewal_documents: one row per document. expires_on drives the
--    reminders and the planning calendar; "Renew" moves it to the new
--    date (the old dates are not kept). archived_at hides a document
--    you no longer hold without deleting it.
-- 3. renewal_reminders: the durable sent-marker that makes each reminder
--    fire exactly once per expiry date.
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
    ('montra.notifications', 'notifications_category_check', 'renewals'),
    ('montra.search_history', 'search_history_scope_check', 'documents')) as v(tbl, con, val)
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
-- 2. Documents
---------------------------------------------------------------------------
create table if not exists renewal_documents (
  id                  uuid primary key default gen_random_uuid(),
  user_id             uuid not null references users(id) on delete cascade,
  kind                text not null check (kind in ('passport','driving_licence','vehicle_registration','puc','rent_agreement',
                        'membership','visa','id_card','other')),
  label               text not null check (char_length(label) between 1 and 120),
  holder_label        text check (char_length(holder_label) between 1 and 80),
  ref_last4           text check (ref_last4 ~ '^[A-Za-z0-9]{1,4}$'),
  issued_on           date,
  expires_on          date not null,
  remind_days_before  integer not null default 30 check (remind_days_before in (7, 15, 30, 60, 90, 180)),
  reminders_on        boolean not null default true,
  renewal_note        text check (char_length(renewal_note) between 1 and 500),
  notes               text check (char_length(notes) between 1 and 1000),
  last_renewed_on     date,
  archived_at         timestamptz,
  version             integer not null default 1,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  constraint renewal_documents_dates check (issued_on is null or issued_on <= expires_on)
);
comment on table renewal_documents is
  'Renewals and Documents (private): a document''s kind, label, holder label, at most the last 4 characters of its number (ref_last4, never the number), its issue and expiry dates, how many days before expiry the first reminder comes (remind_days_before; a 7-day and an on-the-day reminder follow), whether reminders are on, where or how to renew it, and notes. last_renewed_on is the day "Renew" last moved expires_on. archived_at hides a document no longer held. No files are stored.';
create index if not exists renewal_documents_user_idx on renewal_documents (user_id, expires_on) where archived_at is null;
create index if not exists renewal_documents_due_idx on renewal_documents (expires_on, id) where archived_at is null and reminders_on;
create index if not exists renewal_documents_search_trgm on renewal_documents using gin (label gin_trgm_ops);

drop trigger if exists touch_updated_at on renewal_documents;
create trigger touch_updated_at before update on renewal_documents for each row execute function montra.touch_updated_at();

alter table renewal_documents enable row level security;
drop policy if exists worker_all on renewal_documents;
create policy worker_all on renewal_documents for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on renewal_documents;
create policy app_owner_read on renewal_documents for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on renewal_documents;
create policy app_owner_insert on renewal_documents for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on renewal_documents;
create policy app_owner_update on renewal_documents for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on renewal_documents;
create policy app_owner_delete on renewal_documents for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Reminder markers
---------------------------------------------------------------------------
create table if not exists renewal_reminders (
  user_id      uuid not null references users(id) on delete cascade,
  document_id  uuid not null references renewal_documents(id) on delete cascade,
  kind         text not null check (kind in ('expires_soon','expires_7','expired')),
  due_key      date not null,
  sent_at      timestamptz not null default now(),
  primary key (document_id, kind, due_key)
);
comment on table renewal_reminders is
  'Renewals reminder markers: expires_soon (remind_days_before ahead), expires_7 and expired (on the expiry day), each keyed by the expiry date (due_key). A reminder is sent only when its row is inserted, so each fires once per expiry date; renewing moves the date, so the next round starts fresh.';
create index if not exists renewal_reminders_user_idx on renewal_reminders (user_id);

alter table renewal_reminders enable row level security;
drop policy if exists worker_all on renewal_reminders;
create policy worker_all on renewal_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on renewal_reminders;
create policy app_owner_read on renewal_reminders for select to montra_app using (user_id = montra.current_user_id());
