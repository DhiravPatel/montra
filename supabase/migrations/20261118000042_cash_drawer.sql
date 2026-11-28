-- Cash Drawer (docs/PENDING_FEATURE.md §7, docs/FEATURES.md "Cash Drawer"):
-- count physical cash by notes and coins, compare it with a cash account's
-- tracked balance and resolve the difference, split the cash into
-- envelopes, and remind the person to count.
--
-- 1. cash_denomination_prefs: a person's own denominations per currency
--    (added ones, e.g. an old note still held) and hidden defaults. The
--    default sets live in code (domain/cashcount).
-- 2. cash_drawer_settings: per cash account, the count reminder frequency
--    and when it last fired. Created on first change.
-- 3. cash_envelopes: named parts of one cash account (name, colour,
--    optional monthly target, optional linked category, monthly reset).
--    Unassigned is not stored: it is the account balance minus every
--    envelope's balance, so the parts always add up exactly to the balance.
-- 4. cash_envelope_moves: money moved between envelopes (an empty side is
--    Unassigned). Moves are not transactions and never change the balance.
--    Append-only; both sides belong to the move's account (composite keys).
-- 5. cash_envelope_assignments: the envelope a cash transaction is paid
--    from (envelope_id null = Unassigned, chosen explicitly). Expenses
--    without one use the envelope linked to their category, or Unassigned.
-- 6. cash_counts and cash_count_lines: a count's timestamp, local date,
--    per-denomination quantities, total, the balance it was compared with,
--    the difference and how it was resolved. A deferred constraint trigger
--    keeps total_minor equal to the sum of its lines' value × quantity, and
--    each line's subtotal equals value × quantity (check constraint).
-- 7. cash_count_transactions: the forgotten expenses and incomes recorded
--    from a count, and its unexplained balance adjustment (role
--    'unexplained'; analytics show these as their own line).
-- 8. analytics_daily.unexplained_minor: the unexplained cash per day in the
--    rollups, so rollup series stay equal to the live ones.
--
-- Every table is owner-only for the API role (others read nothing: 404),
-- the worker has system scope, and all rows go with the account or user.
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Denomination preferences
---------------------------------------------------------------------------
create table if not exists cash_denomination_prefs (
  user_id     uuid not null references users(id) on delete cascade,
  currency    text not null references currencies(code),
  kind        text not null check (kind in ('note','coin')),
  value_minor bigint not null check (value_minor > 0 and value_minor <= 1000000000000),
  custom      boolean not null default false,
  hidden      boolean not null default false,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  primary key (user_id, currency, kind, value_minor),
  constraint cash_denomination_prefs_meaningful check (custom or hidden)
);
comment on table cash_denomination_prefs is
  'A person''s own denominations per currency: added ones (custom) and hidden ones (defaults come from domain/cashcount).';

drop trigger if exists touch_updated_at on cash_denomination_prefs;
create trigger touch_updated_at before update on cash_denomination_prefs for each row execute function montra.touch_updated_at();

alter table cash_denomination_prefs enable row level security;
drop policy if exists worker_all on cash_denomination_prefs;
create policy worker_all on cash_denomination_prefs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on cash_denomination_prefs;
create policy app_owner_all on cash_denomination_prefs for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 2. Drawer settings (count reminders)
---------------------------------------------------------------------------
create table if not exists cash_drawer_settings (
  account_id         uuid primary key references financial_accounts(id) on delete cascade,
  user_id            uuid not null references users(id) on delete cascade,
  reminder_frequency text not null default 'off' check (reminder_frequency in ('off','weekly','biweekly','monthly')),
  reminder_set_at    timestamptz,
  last_reminded_at   timestamptz,
  version            integer not null default 1 check (version > 0),
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now(),
  constraint cash_drawer_settings_reminder_set check (reminder_frequency = 'off' or reminder_set_at is not null)
);
comment on table cash_drawer_settings is
  'Per cash account: count reminder frequency (off, weekly, biweekly, monthly), when it was chosen and when it last fired.';
create index if not exists cash_drawer_settings_user_idx on cash_drawer_settings (user_id);
create index if not exists cash_drawer_settings_due_idx on cash_drawer_settings (reminder_frequency) where reminder_frequency <> 'off';

drop trigger if exists touch_updated_at on cash_drawer_settings;
create trigger touch_updated_at before update on cash_drawer_settings for each row execute function montra.touch_updated_at();

alter table cash_drawer_settings enable row level security;
drop policy if exists worker_all on cash_drawer_settings;
create policy worker_all on cash_drawer_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_drawer_settings;
create policy app_owner_read on cash_drawer_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_drawer_settings;
create policy app_owner_insert on cash_drawer_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on cash_drawer_settings;
create policy app_owner_update on cash_drawer_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on cash_drawer_settings from montra_app;

---------------------------------------------------------------------------
-- 3. Envelopes
---------------------------------------------------------------------------
create table if not exists cash_envelopes (
  id                   uuid primary key default gen_random_uuid(),
  user_id              uuid not null references users(id) on delete cascade,
  account_id           uuid not null references financial_accounts(id) on delete cascade,
  name                 text not null check (char_length(btrim(name)) between 1 and 60),
  color                text not null check (color ~ '^#[0-9A-Fa-f]{6}$'),
  monthly_target_minor bigint check (monthly_target_minor > 0 and monthly_target_minor <= 1000000000000000),
  category_id          uuid references categories(id) on delete set null,
  category_linked_at   timestamptz,
  reset_monthly        boolean not null default false,
  reset_leftover       text not null default 'keep' check (reset_leftover in ('keep','return')),
  last_reset_period    text check (last_reset_period ~ '^[0-9]{4}-[0-9]{2}$'),
  position             integer not null default 0 check (position >= 0),
  status               text not null default 'active' check (status in ('active','archived')),
  archived_at          timestamptz,
  version              integer not null default 1 check (version > 0),
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint cash_envelopes_account_key unique (account_id, id),
  constraint cash_envelopes_archived_at check ((status = 'archived') = (archived_at is not null)),
  constraint cash_envelopes_category_link check ((category_id is null) or (category_linked_at is not null))
);
comment on table cash_envelopes is
  'Named parts of one cash account (Cash Drawer envelopes). Balance = moves in − moves out + assigned transactions; Unassigned is the account balance minus every envelope, never stored.';
comment on column cash_envelopes.category_linked_at is
  'Expenses in the linked category created from this moment on are paid from the envelope unless another one is chosen.';
comment on column cash_envelopes.last_reset_period is
  'The month (YYYY-MM, the person''s month start) of the last monthly reset, so a reset runs once per month.';
create unique index if not exists cash_envelopes_name_key on cash_envelopes (account_id, lower(btrim(name))) where status = 'active';
create unique index if not exists cash_envelopes_category_key on cash_envelopes (account_id, category_id)
  where status = 'active' and category_id is not null;
create index if not exists cash_envelopes_user_idx on cash_envelopes (user_id);
create index if not exists cash_envelopes_reset_idx on cash_envelopes (account_id) where status = 'active' and reset_monthly;

drop trigger if exists touch_updated_at on cash_envelopes;
create trigger touch_updated_at before update on cash_envelopes for each row execute function montra.touch_updated_at();

alter table cash_envelopes enable row level security;
drop policy if exists worker_all on cash_envelopes;
create policy worker_all on cash_envelopes for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_envelopes;
create policy app_owner_read on cash_envelopes for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_envelopes;
create policy app_owner_insert on cash_envelopes for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on cash_envelopes;
create policy app_owner_update on cash_envelopes for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on cash_envelopes from montra_app;

---------------------------------------------------------------------------
-- 4. Envelope moves (not transactions)
---------------------------------------------------------------------------
create table if not exists cash_envelope_moves (
  id               uuid primary key default gen_random_uuid(),
  user_id          uuid not null references users(id) on delete cascade,
  account_id       uuid not null references financial_accounts(id) on delete cascade,
  from_envelope_id uuid,
  to_envelope_id   uuid,
  amount_minor     bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  reason           text not null check (reason in ('fill','move','cover','reset_return','reset_fill','archive')),
  reset_period     text check (reset_period ~ '^[0-9]{4}-[0-9]{2}$'),
  note             text check (char_length(note) <= 200),
  created_at       timestamptz not null default now(),
  constraint cash_envelope_moves_sides check (from_envelope_id is distinct from to_envelope_id),
  constraint cash_envelope_moves_one_envelope check (from_envelope_id is not null or to_envelope_id is not null),
  constraint cash_envelope_moves_reset check ((reason in ('reset_return','reset_fill')) = (reset_period is not null)),
  constraint cash_envelope_moves_from_fk foreign key (account_id, from_envelope_id) references cash_envelopes (account_id, id) on delete cascade,
  constraint cash_envelope_moves_to_fk foreign key (account_id, to_envelope_id) references cash_envelopes (account_id, id) on delete cascade
);
comment on table cash_envelope_moves is
  'Money moved between envelopes of one cash account (null side = Unassigned). Not transactions: the account balance never changes. Append-only.';
create index if not exists cash_envelope_moves_account_idx on cash_envelope_moves (account_id, created_at desc);
create index if not exists cash_envelope_moves_from_idx on cash_envelope_moves (from_envelope_id) where from_envelope_id is not null;
create index if not exists cash_envelope_moves_to_idx on cash_envelope_moves (to_envelope_id) where to_envelope_id is not null;
create index if not exists cash_envelope_moves_user_idx on cash_envelope_moves (user_id);
create unique index if not exists cash_envelope_moves_reset_key on cash_envelope_moves
  (coalesce(from_envelope_id, to_envelope_id), reason, reset_period) where reset_period is not null;

alter table cash_envelope_moves enable row level security;
drop policy if exists worker_all on cash_envelope_moves;
create policy worker_all on cash_envelope_moves for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_envelope_moves;
create policy app_owner_read on cash_envelope_moves for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_envelope_moves;
create policy app_owner_insert on cash_envelope_moves for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on cash_envelope_moves from montra_app;

---------------------------------------------------------------------------
-- 5. Envelope of a cash transaction
---------------------------------------------------------------------------
create table if not exists cash_envelope_assignments (
  transaction_id uuid primary key references transactions(id) on delete cascade,
  user_id        uuid not null references users(id) on delete cascade,
  account_id     uuid not null references financial_accounts(id) on delete cascade,
  envelope_id    uuid,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint cash_envelope_assignments_envelope_fk foreign key (account_id, envelope_id) references cash_envelopes (account_id, id) on delete cascade
);
comment on table cash_envelope_assignments is
  'The envelope a cash transaction is paid from or into (envelope_id null = Unassigned, chosen explicitly). It counts only while the transaction stays posted in account_id.';
create index if not exists cash_envelope_assignments_envelope_idx on cash_envelope_assignments (envelope_id) where envelope_id is not null;
create index if not exists cash_envelope_assignments_account_idx on cash_envelope_assignments (account_id);
create index if not exists cash_envelope_assignments_user_idx on cash_envelope_assignments (user_id);

drop trigger if exists touch_updated_at on cash_envelope_assignments;
create trigger touch_updated_at before update on cash_envelope_assignments for each row execute function montra.touch_updated_at();

alter table cash_envelope_assignments enable row level security;
drop policy if exists worker_all on cash_envelope_assignments;
create policy worker_all on cash_envelope_assignments for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_envelope_assignments;
create policy app_owner_read on cash_envelope_assignments for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_envelope_assignments;
create policy app_owner_insert on cash_envelope_assignments for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on cash_envelope_assignments;
create policy app_owner_update on cash_envelope_assignments for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on cash_envelope_assignments from montra_app;

---------------------------------------------------------------------------
-- 6. Counts
---------------------------------------------------------------------------
create table if not exists cash_counts (
  id                    uuid primary key default gen_random_uuid(),
  user_id               uuid not null references users(id) on delete cascade,
  account_id            uuid not null references financial_accounts(id) on delete cascade,
  envelope_id           uuid,
  currency              text not null references currencies(code),
  counted_at            timestamptz not null default now(),
  local_date            date not null,
  total_minor           bigint not null check (total_minor >= 0 and total_minor <= 1000000000000000),
  expected_minor        bigint not null,
  difference_minor      bigint not null,
  status                text not null check (status in ('matched','open','resolved','left')),
  resolution            text check (resolution in ('forgotten_items','unexplained','forgotten_items_and_unexplained','left')),
  open_difference_minor bigint,
  resolved_at           timestamptz,
  note                  text check (char_length(note) <= 500),
  version               integer not null default 1 check (version > 0),
  created_at            timestamptz not null default now(),
  updated_at            timestamptz not null default now(),
  constraint cash_counts_difference check (difference_minor = total_minor - expected_minor),
  constraint cash_counts_matched check ((status = 'matched') = (difference_minor = 0)),
  constraint cash_counts_resolution check (
    (status in ('matched','open') and resolution is null and resolved_at is null) or
    (status = 'resolved' and resolution in ('forgotten_items','unexplained','forgotten_items_and_unexplained') and resolved_at is not null) or
    (status = 'left' and resolution = 'left' and resolved_at is not null)),
  constraint cash_counts_open_difference check ((status = 'left') = (open_difference_minor is not null) and coalesce(open_difference_minor, 1) <> 0),
  constraint cash_counts_envelope_fk foreign key (account_id, envelope_id) references cash_envelopes (account_id, id) on delete cascade
);
comment on table cash_counts is
  'A cash count: when, the total counted (sum of its lines), the balance it was compared with (the account''s, or one envelope''s), the difference and its resolution.';
comment on column cash_counts.expected_minor is 'The tracked balance (or envelope balance when envelope_id is set) at the moment of the count.';
comment on column cash_counts.open_difference_minor is 'For status left: the difference still open when the person chose Leave it.';
create index if not exists cash_counts_account_idx on cash_counts (account_id, counted_at desc);
create index if not exists cash_counts_user_idx on cash_counts (user_id);
create index if not exists cash_counts_envelope_idx on cash_counts (envelope_id) where envelope_id is not null;

drop trigger if exists touch_updated_at on cash_counts;
create trigger touch_updated_at before update on cash_counts for each row execute function montra.touch_updated_at();

alter table cash_counts enable row level security;
drop policy if exists worker_all on cash_counts;
create policy worker_all on cash_counts for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_counts;
create policy app_owner_read on cash_counts for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_counts;
create policy app_owner_insert on cash_counts for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on cash_counts;
create policy app_owner_update on cash_counts for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on cash_counts from montra_app;

create table if not exists cash_count_lines (
  count_id       uuid not null references cash_counts(id) on delete cascade,
  position       smallint not null check (position >= 0 and position < 60),
  user_id        uuid not null references users(id) on delete cascade,
  kind           text not null check (kind in ('note','coin')),
  value_minor    bigint not null check (value_minor > 0 and value_minor <= 1000000000000),
  quantity       integer not null check (quantity > 0 and quantity <= 1000000),
  subtotal_minor bigint not null,
  primary key (count_id, position),
  constraint cash_count_lines_subtotal check (subtotal_minor = value_minor * quantity),
  constraint cash_count_lines_denomination_key unique (count_id, kind, value_minor)
);
comment on table cash_count_lines is
  'Per-denomination quantities of a count (only denominations with pieces). subtotal_minor = value_minor × quantity; the count''s total is their sum. Append-only.';
create index if not exists cash_count_lines_user_idx on cash_count_lines (user_id);

alter table cash_count_lines enable row level security;
drop policy if exists worker_all on cash_count_lines;
create policy worker_all on cash_count_lines for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_count_lines;
create policy app_owner_read on cash_count_lines for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_count_lines;
create policy app_owner_insert on cash_count_lines for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on cash_count_lines from montra_app;

-- A count's total is exactly the sum of its lines, checked at commit (a
-- count and its lines are written in one transaction).
create or replace function montra.cash_count_total_check() returns trigger
language plpgsql as $$
declare
  cid uuid;
  t bigint;
  s bigint;
begin
  if tg_table_name = 'cash_counts' then
    cid := new.id;
  elsif tg_op = 'DELETE' then
    cid := old.count_id;
  else
    cid := new.count_id;
  end if;
  select total_minor into t from montra.cash_counts where id = cid;
  if not found then
    return null; -- the count itself was deleted
  end if;
  select coalesce(sum(subtotal_minor), 0) into s from montra.cash_count_lines where count_id = cid;
  if s <> t then
    raise exception 'cash count % total % differs from the sum of its lines %', cid, t, s
      using errcode = '23514', constraint = 'cash_counts_total_matches_lines';
  end if;
  return null;
end $$;

drop trigger if exists cash_counts_total_check on cash_counts;
create constraint trigger cash_counts_total_check after insert or update of total_minor on cash_counts
  deferrable initially deferred for each row execute function montra.cash_count_total_check();
drop trigger if exists cash_count_lines_total_check on cash_count_lines;
create constraint trigger cash_count_lines_total_check after insert or update or delete on cash_count_lines
  deferrable initially deferred for each row execute function montra.cash_count_total_check();

---------------------------------------------------------------------------
-- 7. Transactions recorded from a count
---------------------------------------------------------------------------
create table if not exists cash_count_transactions (
  transaction_id uuid primary key references transactions(id) on delete cascade,
  count_id       uuid not null references cash_counts(id) on delete cascade,
  user_id        uuid not null references users(id) on delete cascade,
  role           text not null check (role in ('forgotten','unexplained')),
  created_at     timestamptz not null default now()
);
comment on table cash_count_transactions is
  'Transactions recorded while resolving a count: forgotten expenses and incomes, and the unexplained balance adjustment (reason cash_count_unexplained). Append-only.';
create index if not exists cash_count_transactions_count_idx on cash_count_transactions (count_id);
create index if not exists cash_count_transactions_user_idx on cash_count_transactions (user_id);
create unique index if not exists cash_count_transactions_unexplained_key on cash_count_transactions (count_id) where role = 'unexplained';

alter table cash_count_transactions enable row level security;
drop policy if exists worker_all on cash_count_transactions;
create policy worker_all on cash_count_transactions for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on cash_count_transactions;
create policy app_owner_read on cash_count_transactions for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on cash_count_transactions;
create policy app_owner_insert on cash_count_transactions for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on cash_count_transactions from montra_app;

---------------------------------------------------------------------------
-- 8. Unexplained cash in the analytics rollups
---------------------------------------------------------------------------
alter table analytics_daily add column if not exists unexplained_minor bigint not null default 0;
comment on column analytics_daily.unexplained_minor is
  'Net unexplained cash of the day: cash-count adjustments (role unexplained), outflows positive, inflows negative. Never part of income, spending or a category.';
