-- Automation Rules (docs/WAVE3_FEATURES.md §5, ADR-058, docs/FEATURES.md
-- §3.41): "when a transaction looks like this, do that". Rules run inside
-- the database transaction that creates (or, when asked, edits) a
-- transaction, after the category rules, in the person's order; an
-- apply-to-past run applies one rule to a date range as a background job.
-- Every change records the rule version and the old and new value, so undo
-- is exact and never touches a field the person edited by hand afterwards.
--
-- 1. Shared check constraints, extended in place (keeping whatever earlier
--    migrations or concurrent features added): notifications.category gains
--    automation ("A rule flagged a transaction for you."); the transaction
--    audit trail gains automation_applied and automation_undone.
-- 2. automation_rules: name, order (position), ALL/ANY, up to 10
--    conditions and 10 actions (JSON, validated by domain/automation),
--    the sources it runs for, whether it also runs on edits, whether it may
--    overwrite values set by hand. Soft-deleted (history keeps its name).
-- 3. automation_rule_versions: each saved version of a rule (append-only),
--    so history and undo name the exact version that acted.
-- 4. automation_runs: apply-to-past runs (date range, progress, cursor,
--    cancellation, undo progress). One queued or running run per person.
-- 5. automation_applications: a rule matched a transaction (on create, on
--    edit or in a run), with whether it stopped processing or notified.
--    Append-only; the per-rule stats read it.
-- 6. automation_changes: one row per changed field (category, merchant,
--    one tag, notes, reimbursable, envelope) with old and new values and
--    the undo state.
-- 7. automation_suggestions: "propose adding to a group" proposals that wait
--    for the person; a group expense exists only after they confirm.
-- 8. automation_manual_fields: the fields of a transaction the person set
--    by hand, and when (category, merchant, notes, tags). Rules never
--    overwrite them unless the rule allows it, and undo leaves fields edited
--    by hand after a change alone.
-- 9. automation_clear_cash_envelope(): undo of an "assign envelope" action
--    removes the envelope choice the rule recorded (the API role cannot
--    delete Cash Drawer choices otherwise); it refuses anything else.
--
-- Every table is owner-only for the API role (another person reads
-- nothing: 404), the worker has system scope, and history is never deleted
-- by the API role. Idempotent and forward-only.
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
    ('montra.notifications', 'notifications_category_check', 'automation'),
    ('montra.transaction_audit_events', 'transaction_audit_events_action_check', 'automation_applied'),
    ('montra.transaction_audit_events', 'transaction_audit_events_action_check', 'automation_undone')) as v(tbl, con, val)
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
-- 2. Rules
---------------------------------------------------------------------------
create table if not exists automation_rules (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  name             text not null check (char_length(btrim(name)) between 1 and 80),
  enabled          boolean not null default true,
  position         integer not null default 0 check (position >= 0),
  match_mode       text not null default 'all' check (match_mode in ('all','any')),
  conditions       jsonb not null check (jsonb_typeof(conditions) = 'array' and jsonb_array_length(conditions) between 1 and 10),
  actions          jsonb not null check (jsonb_typeof(actions) = 'array' and jsonb_array_length(actions) between 1 and 10),
  sources          text[] not null check (cardinality(sources) between 1 and 5
                     and sources <@ array['manual','import','receipt','recurring','integration']::text[]),
  run_on_edit      boolean not null default false,
  overwrite_manual boolean not null default false,
  version          integer not null default 1 check (version > 0),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz
);
comment on table automation_rules is
  'Automation Rules (private): conditions (ALL or ANY, up to 10) and actions (up to 10, in order) that run on new transactions from the chosen sources, in the person''s order (position), after category rules. Deleted rules are kept (deleted_at) so history keeps their name.';
comment on column automation_rules.overwrite_manual is
  'When false (the default) a rule never changes a field the person set by hand (automation_manual_fields).';
create index if not exists automation_rules_user_idx on automation_rules (user_id, position) where deleted_at is null;

drop trigger if exists touch_updated_at on automation_rules;
create trigger touch_updated_at before update on automation_rules for each row execute function montra.touch_updated_at();

alter table automation_rules enable row level security;
drop policy if exists worker_all on automation_rules;
create policy worker_all on automation_rules for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_rules;
create policy app_owner_read on automation_rules for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_rules;
create policy app_owner_insert on automation_rules for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on automation_rules;
create policy app_owner_update on automation_rules for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on automation_rules from montra_app;

---------------------------------------------------------------------------
-- 3. Rule versions (append-only)
---------------------------------------------------------------------------
create table if not exists automation_rule_versions (
  rule_id    uuid not null references automation_rules(id) on delete cascade,
  version    integer not null check (version > 0),
  user_id    uuid not null references users(id) on delete cascade,
  name       text not null check (char_length(btrim(name)) between 1 and 80),
  definition jsonb not null check (jsonb_typeof(definition) = 'object'),
  created_at timestamptz not null default now(),
  primary key (rule_id, version)
);
comment on table automation_rule_versions is
  'Every saved version of an Automation Rule (name and definition), append-only: history and undo name the exact version that acted.';
create index if not exists automation_rule_versions_user_idx on automation_rule_versions (user_id);

alter table automation_rule_versions enable row level security;
drop policy if exists worker_all on automation_rule_versions;
create policy worker_all on automation_rule_versions for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_rule_versions;
create policy app_owner_read on automation_rule_versions for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_rule_versions;
create policy app_owner_insert on automation_rule_versions for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on automation_rule_versions from montra_app;

---------------------------------------------------------------------------
-- 4. Apply-to-past runs
---------------------------------------------------------------------------
create table if not exists automation_runs (
  id                  uuid primary key default gen_random_uuid(),
  user_id             uuid not null references users(id) on delete cascade,
  rule_id             uuid not null references automation_rules(id) on delete cascade,
  rule_version        integer not null,
  from_date           date not null,
  to_date             date not null,
  status              text not null default 'queued' check (status in ('queued','running','completed','failed','cancelled')),
  total_count         integer not null default 0 check (total_count between 0 and 50000),
  processed_count     integer not null default 0 check (processed_count >= 0),
  matched_count       integer not null default 0 check (matched_count >= 0),
  changed_count       integer not null default 0 check (changed_count >= 0),
  cursor_date         date,
  cursor_id           uuid,
  cancel_requested_at timestamptz,
  error_code          text check (char_length(error_code) <= 64),
  started_at          timestamptz,
  finished_at         timestamptz,
  undo_status         text not null default 'none' check (undo_status in ('none','queued','running','completed','failed')),
  undo_requested_at   timestamptz,
  undo_finished_at    timestamptz,
  undone_count        integer not null default 0 check (undone_count >= 0),
  undo_skipped_count  integer not null default 0 check (undo_skipped_count >= 0),
  version             integer not null default 1 check (version > 0),
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  constraint automation_runs_range check (from_date <= to_date),
  constraint automation_runs_cursor check ((cursor_date is null) = (cursor_id is null)),
  constraint automation_runs_undo check (undo_status = 'none' or status in ('completed','failed','cancelled')),
  constraint automation_runs_rule_version_fkey foreign key (rule_id, rule_version)
    references automation_rule_versions (rule_id, version) on delete cascade
);
comment on table automation_runs is
  'Apply-to-past runs of one Automation Rule version over a date range (at most 50,000 transactions): progress, resumable cursor (local_date, id), cancellation and undo progress.';
create unique index if not exists automation_runs_active_key on automation_runs (user_id) where status in ('queued','running');
create index if not exists automation_runs_user_idx on automation_runs (user_id, created_at desc);
create index if not exists automation_runs_rule_idx on automation_runs (rule_id);

drop trigger if exists touch_updated_at on automation_runs;
create trigger touch_updated_at before update on automation_runs for each row execute function montra.touch_updated_at();

alter table automation_runs enable row level security;
drop policy if exists worker_all on automation_runs;
create policy worker_all on automation_runs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_runs;
create policy app_owner_read on automation_runs for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_runs;
create policy app_owner_insert on automation_runs for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on automation_runs;
create policy app_owner_update on automation_runs for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on automation_runs from montra_app;

---------------------------------------------------------------------------
-- 5. Applications: a rule matched a transaction (append-only)
---------------------------------------------------------------------------
create table if not exists automation_applications (
  id             uuid primary key default gen_random_uuid(),
  user_id        uuid not null references users(id) on delete cascade,
  transaction_id uuid not null references transactions(id) on delete cascade,
  rule_id        uuid not null references automation_rules(id) on delete cascade,
  rule_version   integer not null,
  run_id         uuid references automation_runs(id) on delete cascade,
  trigger_kind   text not null check (trigger_kind in ('created','edited','apply')),
  stopped        boolean not null default false,
  notified       boolean not null default false,
  created_at     timestamptz not null default now(),
  constraint automation_applications_run check ((trigger_kind = 'apply') = (run_id is not null)),
  constraint automation_applications_rule_version_fkey foreign key (rule_id, rule_version)
    references automation_rule_versions (rule_id, version) on delete cascade
);
comment on table automation_applications is
  'An Automation Rule version matched a transaction (on create, on edit, or in an apply-to-past run). Append-only; per-rule stats (matches in the last 30 days, last match) read it.';
create index if not exists automation_applications_tx_idx on automation_applications (transaction_id, created_at);
create index if not exists automation_applications_rule_idx on automation_applications (rule_id, created_at desc);
create index if not exists automation_applications_run_idx on automation_applications (run_id) where run_id is not null;
create index if not exists automation_applications_user_idx on automation_applications (user_id, created_at desc);

alter table automation_applications enable row level security;
drop policy if exists worker_all on automation_applications;
create policy worker_all on automation_applications for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_applications;
create policy app_owner_read on automation_applications for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_applications;
create policy app_owner_insert on automation_applications for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on automation_applications from montra_app;

---------------------------------------------------------------------------
-- 6. Field changes with old and new values (undo state only changes)
---------------------------------------------------------------------------
create table if not exists automation_changes (
  id                  bigint generated always as identity primary key,
  application_id      uuid not null references automation_applications(id) on delete cascade,
  user_id             uuid not null references users(id) on delete cascade,
  transaction_id      uuid not null references transactions(id) on delete cascade,
  field               text not null check (field in ('category','merchant','tag','notes','reimbursable','envelope')),
  tag_id              uuid references tags(id) on delete cascade,
  old_value           jsonb not null check (jsonb_typeof(old_value) = 'object'),
  new_value           jsonb not null check (jsonb_typeof(new_value) = 'object'),
  created_at          timestamptz not null default now(),
  undone_at           timestamptz,
  undo_skipped_reason text check (undo_skipped_reason in ('edited_by_hand','changed_since','unavailable')),
  constraint automation_changes_tag check ((field = 'tag') = (tag_id is not null)),
  constraint automation_changes_undo check (undone_at is null or undo_skipped_reason is null)
);
comment on table automation_changes is
  'One field an Automation Rule changed (one row per tag), with the old and new value, so undo restores it exactly. undo_skipped_reason says why an undo left it (edited_by_hand: the person edited it later; changed_since: something else changed it later; unavailable: the feature that owns it is not available).';
create index if not exists automation_changes_tx_idx on automation_changes (transaction_id, field, id);
create index if not exists automation_changes_application_idx on automation_changes (application_id);
create index if not exists automation_changes_user_idx on automation_changes (user_id);
create index if not exists automation_changes_tag_idx on automation_changes (tag_id) where tag_id is not null;

alter table automation_changes enable row level security;
drop policy if exists worker_all on automation_changes;
create policy worker_all on automation_changes for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_changes;
create policy app_owner_read on automation_changes for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_changes;
create policy app_owner_insert on automation_changes for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on automation_changes;
create policy app_owner_update on automation_changes for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on automation_changes from montra_app;

---------------------------------------------------------------------------
-- 7. Group proposals waiting for the person
---------------------------------------------------------------------------
create table if not exists automation_suggestions (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  transaction_id   uuid not null references transactions(id) on delete cascade,
  application_id   uuid references automation_applications(id) on delete set null,
  rule_id          uuid references automation_rules(id) on delete set null,
  group_id         uuid not null references groups(id) on delete cascade,
  split_method     text not null default 'equal' check (split_method in ('equal')),
  status           text not null default 'pending' check (status in ('pending','confirmed','dismissed','withdrawn')),
  group_expense_id uuid references group_expenses(id) on delete set null,
  decided_at       timestamptz,
  version          integer not null default 1 check (version > 0),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  constraint automation_suggestions_decided check ((status = 'pending') = (decided_at is null))
);
comment on table automation_suggestions is
  'A rule proposed adding a transaction to a group with a default split. Nothing is shared until the person confirms (status confirmed, group_expense_id); dismissed proposals are not made again; withdrawn ones were undone.';
create unique index if not exists automation_suggestions_once_key on automation_suggestions (transaction_id, group_id) where status <> 'withdrawn';
create index if not exists automation_suggestions_user_idx on automation_suggestions (user_id, status, created_at desc);
create index if not exists automation_suggestions_application_idx on automation_suggestions (application_id) where application_id is not null;
create index if not exists automation_suggestions_group_idx on automation_suggestions (group_id);

drop trigger if exists touch_updated_at on automation_suggestions;
create trigger touch_updated_at before update on automation_suggestions for each row execute function montra.touch_updated_at();

alter table automation_suggestions enable row level security;
drop policy if exists worker_all on automation_suggestions;
create policy worker_all on automation_suggestions for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_suggestions;
create policy app_owner_read on automation_suggestions for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_suggestions;
create policy app_owner_insert on automation_suggestions for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on automation_suggestions;
create policy app_owner_update on automation_suggestions for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on automation_suggestions from montra_app;

---------------------------------------------------------------------------
-- 8. Fields set by hand
---------------------------------------------------------------------------
create table if not exists automation_manual_fields (
  transaction_id uuid not null references transactions(id) on delete cascade,
  field          text not null check (field in ('category','merchant','notes','tags')),
  user_id        uuid not null references users(id) on delete cascade,
  manual_at      timestamptz not null default now(),
  primary key (transaction_id, field)
);
comment on table automation_manual_fields is
  'Fields of a transaction the person set by hand (on a manual or receipt create, or an edit), with when. Automation Rules never overwrite them unless a rule allows it; undo leaves a field edited by hand after a change alone.';
create index if not exists automation_manual_fields_user_idx on automation_manual_fields (user_id);

alter table automation_manual_fields enable row level security;
drop policy if exists worker_all on automation_manual_fields;
create policy worker_all on automation_manual_fields for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on automation_manual_fields;
create policy app_owner_read on automation_manual_fields for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on automation_manual_fields;
create policy app_owner_insert on automation_manual_fields for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on automation_manual_fields;
create policy app_owner_update on automation_manual_fields for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on automation_manual_fields from montra_app;

---------------------------------------------------------------------------
-- 9. Undo of an "assign envelope" action
---------------------------------------------------------------------------
create or replace function montra.automation_clear_cash_envelope(p_transaction_id uuid) returns boolean
language plpgsql volatile security definer set search_path = montra, pg_temp as $$
declare
  me uuid := montra.current_user_id();
  n integer;
begin
  if me is null then
    return false;
  end if;
  -- Only the caller's own choice, and only while an Automation Rule's
  -- envelope change that found no choice is still in effect (its undo).
  if not exists (select 1 from automation_changes c where c.transaction_id = p_transaction_id and c.user_id = me
      and c.field = 'envelope' and c.undone_at is null and not coalesce((c.old_value ->> 'explicit')::boolean, false)) then
    return false;
  end if;
  delete from cash_envelope_assignments where transaction_id = p_transaction_id and user_id = me;
  get diagnostics n = row_count;
  return n > 0;
end $$;
comment on function montra.automation_clear_cash_envelope(uuid) is
  'Undo of an Automation Rules envelope action: removes the caller''s Cash Drawer envelope choice for a transaction, only while a rule''s change that found no choice is still in effect.';
revoke all on function montra.automation_clear_cash_envelope(uuid) from public;
grant execute on function montra.automation_clear_cash_envelope(uuid) to montra_app, montra_worker;
