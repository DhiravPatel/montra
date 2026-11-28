-- Weekly Review (docs/WAVE4_FEATURES.md §6, docs/FEATURES.md §3.54,
-- ADR-074): a guided weekly tidy-up. Its tasks (uncategorized and old
-- pending transactions, receipts to review, possible transfers and
-- duplicates, bills due, budgets near their limit, renewals, goals behind
-- pace, IOUs waiting for an answer, draft claims, planned items past their
-- date and low forecast days) are computed live from the person's own
-- records on every read and never stored as such; these tables keep only
-- what the person did with the review.
--
-- 1. weekly_reviews: one finished review per person and week (the week as
--    it was when finished: its start and end in the person's time zone and
--    week start), with a snapshot of the task counts and an optional
--    private note. Immutable except the note (versioned), enforced by a
--    trigger.
-- 2. weekly_review_task_marks: per week and task, when the task was first
--    seen with something to do (so it shows ticked once its count reaches
--    zero) and whether the person marked it "not this week".
-- 3. weekly_review_settings: the optional weekly reminder ("Your weekly
--    review is ready", off by default) on a chosen weekday and local time,
--    and the week the last reminder was sent for (at most one per week).
-- 4. The notifications category 'weekly_review' is appended to its check
--    constraint in place.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 4. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'weekly_review')) as v(tbl, con, val)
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
-- 1. Finished reviews
---------------------------------------------------------------------------
create table if not exists weekly_reviews (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  week_start       date not null,
  week_end         date not null,
  week_starts_on   smallint not null check (week_starts_on between 0 and 6),
  timezone         text not null check (char_length(timezone) between 1 and 64),
  finished_at      timestamptz not null default now(),
  tasks            jsonb not null default '[]'::jsonb check (jsonb_typeof(tasks) = 'array'),
  open_tasks       integer not null default 0 check (open_tasks >= 0),
  note             text check (char_length(note) between 1 and 1000),
  note_updated_at  timestamptz,
  version          integer not null default 1,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  constraint weekly_reviews_week check (week_end = week_start + 6 and extract(dow from week_start) = week_starts_on),
  constraint weekly_reviews_user_week_key unique (user_id, week_start)
);
comment on table weekly_reviews is
  'Weekly Review: one finished review per person and week (private). week_start..week_end is the week in the person''s time zone and week start when it was finished (week_starts_on 0 = Sunday). tasks is the snapshot of the tasks shown then: [{code, count, status open|done|skipped}]; open_tasks how many still had something to do. Immutable except note (optional, private, at most 1000 characters; version counts its edits). A finished week counts for the current week that shares at least four of its days (ADR-074).';
comment on column weekly_reviews.note is 'Optional private note; the only part of a finished review that can change (versioned).';
create index if not exists weekly_reviews_user_idx on weekly_reviews (user_id, week_start desc);

drop trigger if exists touch_updated_at on weekly_reviews;
create trigger touch_updated_at before update on weekly_reviews for each row execute function montra.touch_updated_at();

-- A finished review is immutable except its note (R3).
create or replace function montra.weekly_reviews_guard() returns trigger
language plpgsql set search_path = montra, pg_temp as $$
begin
  if new.id <> old.id or new.user_id <> old.user_id or new.week_start <> old.week_start or new.week_end <> old.week_end
     or new.week_starts_on <> old.week_starts_on or new.timezone <> old.timezone or new.finished_at <> old.finished_at
     or new.tasks <> old.tasks or new.open_tasks <> old.open_tasks or new.created_at <> old.created_at then
    raise exception 'a finished weekly review is immutable except its note' using errcode = '42501';
  end if;
  return new;
end $$;
drop trigger if exists weekly_reviews_guard on weekly_reviews;
create trigger weekly_reviews_guard before update on weekly_reviews for each row execute function montra.weekly_reviews_guard();

alter table weekly_reviews enable row level security;
drop policy if exists worker_all on weekly_reviews;
create policy worker_all on weekly_reviews for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on weekly_reviews;
create policy app_owner_read on weekly_reviews for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on weekly_reviews;
create policy app_owner_insert on weekly_reviews for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on weekly_reviews;
create policy app_owner_update on weekly_reviews for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- Finished reviews are history: they go only with the account.
revoke delete on weekly_reviews from montra_app;

---------------------------------------------------------------------------
-- 2. Task marks per week
---------------------------------------------------------------------------
create table if not exists weekly_review_task_marks (
  user_id      uuid not null references users(id) on delete cascade,
  week_start   date not null,
  task_code    text not null check (task_code ~ '^[a-z_]{2,40}$'),
  seen_at      timestamptz not null default now(),
  skipped_at   timestamptz,
  primary key (user_id, week_start, task_code)
);
comment on table weekly_review_task_marks is
  'Weekly Review task marks (private): seen_at is when the task was first shown with something to do in that week (from then on it shows ticked once its count reaches zero); skipped_at is set while the person marks it "not this week". Rows older than ten weeks are removed by weekly_review.reminders.';

alter table weekly_review_task_marks enable row level security;
drop policy if exists worker_all on weekly_review_task_marks;
create policy worker_all on weekly_review_task_marks for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on weekly_review_task_marks;
create policy app_owner_read on weekly_review_task_marks for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on weekly_review_task_marks;
create policy app_owner_insert on weekly_review_task_marks for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on weekly_review_task_marks;
create policy app_owner_update on weekly_review_task_marks for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on weekly_review_task_marks from montra_app;

---------------------------------------------------------------------------
-- 3. Reminder settings
---------------------------------------------------------------------------
create table if not exists weekly_review_settings (
  user_id              uuid primary key references users(id) on delete cascade,
  reminder_enabled     boolean not null default false,
  reminder_weekday     smallint not null default 0 check (reminder_weekday between 0 and 6),
  reminder_minute      smallint not null default 1080 check (reminder_minute between 0 and 1425 and reminder_minute % 15 = 0),
  last_reminded_week   date,
  last_reminded_at     timestamptz,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now()
);
comment on table weekly_review_settings is
  'Weekly Review settings (private). reminder_enabled (off by default) sends "Your weekly review is ready" once a week on reminder_weekday (0 = Sunday) at reminder_minute minutes after local midnight (quarter hours), unless that week is already finished; last_reminded_week is the start of the week it was last sent for (written by the worker). The text has no counts or names.';

drop trigger if exists touch_updated_at on weekly_review_settings;
create trigger touch_updated_at before update on weekly_review_settings for each row execute function montra.touch_updated_at();

alter table weekly_review_settings enable row level security;
drop policy if exists worker_all on weekly_review_settings;
create policy worker_all on weekly_review_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on weekly_review_settings;
create policy app_owner_read on weekly_review_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on weekly_review_settings;
create policy app_owner_insert on weekly_review_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on weekly_review_settings;
create policy app_owner_update on weekly_review_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on weekly_review_settings from montra_app;

create index if not exists weekly_review_settings_reminder_idx on weekly_review_settings (user_id) where reminder_enabled;
