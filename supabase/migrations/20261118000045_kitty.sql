-- Kitty — Group Pool (docs/PENDING_FEATURE.md §1, ADR-055).
--
-- A group collects money up front into a pool held by one member (the
-- holder), spends from it, and closes it fairly. Montra never holds,
-- collects or moves money: every amount is reported by the people involved.
--
-- 1. kitties: one pool in one currency inside a group, its state machine
--    (draft → collecting → active → closing → closed, or cancelled), the
--    holder (who must accept), pledge method, alert level, close rule,
--    unexplained-difference treatment, top-up basis and the optional monthly
--    repeat (each period is its own kitty row, linked by series_id).
-- 2. kitty_members, kitty_pledges, kitty_top_up_requests: who is in the
--    kitty, what each person is expected to put in (initial and top-up
--    pledges) and the requests that created top-up pledges.
-- 3. kitty_contributions: money a member reports putting in; it counts only
--    once the holder confirms it (a holder-recorded one is confirmed at
--    once). A contribution in another currency keeps its original amount and
--    the disclosed rate. Voids keep the row (visible history).
-- 4. Kitty-paid expenses: group_expenses.payer_kitty_id marks a group expense
--    whose payer is the kitty (it then has no group_expense_payers rows and
--    is left out of group balances, ADR-055); kitty_expenses holds the
--    amount in the kitty currency and the holder's advance, and
--    kitty_expense_shares each member's share in the kitty currency.
-- 5. kitty_entries: every other change to cash on hand and positions
--    (discrepancy allocations, confirmed refunds and top-ups, waivers,
--    positions moved into group balances, carry-in and carry-out between
--    periods). Each row keeps cash_delta = position_delta + advance_delta, so
--    "sum of positions + advances = cash on hand" holds by construction.
-- 6. kitty_cash_counts and kitty_discrepancies: counts (with denomination
--    lines) and recorded differences, fully visible to all members.
-- 7. kitty_handovers: holder changes; the new holder accepts and confirms the
--    amount received.
-- 8. kitty_settlements: the close plan's refunds (holder → member) and
--    top-ups (member → holder), following the settlement statuses
--    proposed → user_reported_paid → confirmed (or disputed, waived,
--    moved_to_group, cancelled).
-- 9. kitty_position_moves: a member's position moved into normal group
--    balances (read by group balances as a debt between member and holder).
-- 10. kitty_close_approvals: approvals of a "donate or treat" close.
-- 11. kitty_events: the append-only history (holders, counts, voids, ...).
-- 12. kitty_holder_accounts and kitty_transaction_links: the holder's chosen
--    account ("Held for others") and links from kitty records to a person's
--    own kitty_transfer transactions. Both are private to their owner.
-- 13. Shared check constraints are extended in place: transactions.type
--    gains 'kitty_transfer' (never income or spending), notifications.
--    category gains 'kitty'.
--
-- RLS: active group members read their group's kitties (a draft only its
-- creator and its holder); writes go through the API, which enforces roles
-- (holder, admins, the member themselves). Personal links are owner-only.
-- Shared kitty records are never deleted by the API role; account deletion
-- keeps them for the other members ("Deleted member", ADR-022).
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 13. Extend shared check constraints in place
---------------------------------------------------------------------------
-- Appends a value to a "col = any (array[...])" check constraint, keeping
-- whatever values earlier migrations (or concurrent features) added.
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.transactions', 'transactions_type_check', 'kitty_transfer'),
    ('montra.notifications', 'notifications_category_check', 'kitty')) as v(tbl, con, val)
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

-- A kitty transfer moves money in either direction (a contribution paid or
-- received, a refund or top-up). The fixed-direction types keep their rule;
-- every other type may go either way, so later types need no change here.
do $$
declare
  def text;
begin
  select pg_get_constraintdef(c.oid) into def from pg_constraint c
  where c.conrelid = 'montra.transactions'::regclass and c.conname = 'transactions_direction_matches_type';
  if def is null or position('kitty_transfer' in def) = 0 then
    alter table montra.transactions drop constraint if exists transactions_direction_matches_type;
    alter table montra.transactions add constraint transactions_direction_matches_type check (
      (type in ('expense','group_expense') and direction = 'outflow') or
      (type in ('income','refund','reimbursement') and direction = 'inflow') or
      (type in ('transfer','adjustment','opening_balance','settlement','lending_transfer','kitty_transfer')));
  end if;
end $$;

---------------------------------------------------------------------------
-- 1. Kitties
---------------------------------------------------------------------------
create table if not exists kitties (
  id                       uuid primary key default gen_random_uuid(),
  group_id                 uuid not null references groups(id) on delete cascade,
  created_by               uuid references users(id) on delete set null,
  name                     text not null check (char_length(name) between 1 and 60),
  currency                 text not null references currencies(code),
  holder_user_id           uuid not null references users(id) on delete restrict,
  holder_accepted_at       timestamptz,
  holder_declined_at       timestamptz,
  start_requested          boolean not null default false,
  state                    text not null default 'draft'
                             check (state in ('draft','collecting','active','closing','closed','cancelled')),
  pledge_method            text not null check (pledge_method in ('equal','custom','shares')),
  alert_level_minor        bigint check (alert_level_minor > 0 and alert_level_minor <= 1000000000000000),
  low_balance_alerted_at   timestamptz,
  close_rule               text not null default 'return_by_usage'
                             check (close_rule in ('return_by_usage','return_equally','return_by_contribution','roll_over','donate')),
  unexplained_treatment    text not null default 'holder_absorbs' check (unexplained_treatment in ('holder_absorbs','split_equally')),
  top_up_basis             text not null default 'pledge_method' check (top_up_basis in ('pledge_method','spend_so_far')),
  repeat                   text not null default 'none' check (repeat in ('none','monthly')),
  repeat_leftover          text not null default 'carry_over' check (repeat_leftover in ('carry_over','return')),
  series_id                uuid not null default gen_random_uuid(),
  period_number            integer not null default 1 check (period_number >= 1),
  period_start             date,
  period_end               date,
  previous_kitty_id        uuid references kitties(id) on delete set null,
  rollover_target_kitty_id uuid references kitties(id) on delete set null,
  treat_description        text check (char_length(treat_description) between 1 and 200),
  treat_expense_id         uuid references group_expenses(id) on delete set null,
  close_plan               jsonb,
  started_at               timestamptz,
  active_at                timestamptz,
  closing_at               timestamptz,
  closed_at                timestamptz,
  cancelled_at             timestamptz,
  version                  integer not null default 1,
  created_at               timestamptz not null default now(),
  updated_at               timestamptz not null default now(),
  constraint kitties_period_dates check ((repeat = 'none') = (period_start is null) and (period_start is null) = (period_end is null)
    and (period_end is null or period_end >= period_start)),
  constraint kitties_closed_at check ((state = 'closed') = (closed_at is not null)),
  constraint kitties_cancelled_at check ((state = 'cancelled') = (cancelled_at is not null))
);
comment on table kitties is
  'Kitty — Group Pool (ADR-055): a pool of money in one currency held by one member of a group; positions and cash on hand are derived on read.';
comment on column kitties.holder_accepted_at is 'When the current holder accepted holding; nobody becomes a holder without accepting.';
comment on column kitties.start_requested is 'The creator tapped "Start collecting" while the holder had not accepted yet; collecting starts on acceptance.';
comment on column kitties.series_id is 'Shared by every period of a repeating kitty (each monthly period is its own row).';
comment on column kitties.close_plan is 'The close plan frozen when closing started (rule, per-person arithmetic, transfers); null before closing.';
comment on column kitties.low_balance_alerted_at is 'Set when the low-balance alert was sent; cleared when cash on hand is back at or above the alert level.';
create index if not exists kitties_group_idx on kitties (group_id, state, created_at desc);
create index if not exists kitties_holder_idx on kitties (holder_user_id) where state in ('draft','collecting','active','closing');
create index if not exists kitties_repeat_due_idx on kitties (period_end) where repeat = 'monthly' and state in ('collecting','active');
create index if not exists kitties_series_idx on kitties (series_id, period_number);

drop trigger if exists touch_updated_at on kitties;
create trigger touch_updated_at before update on kitties for each row execute function montra.touch_updated_at();

-- Whether the current user may see a kitty: an active member of its group,
-- and for a draft its creator or its holder.
create or replace function montra.can_see_kitty(p_kitty uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select exists (select 1 from montra.kitties k
    where k.id = p_kitty and montra.is_group_member(k.group_id)
      and (k.state <> 'draft' or k.created_by = montra.current_user_id() or k.holder_user_id = montra.current_user_id()))
$$;
revoke all on function montra.can_see_kitty(uuid) from public;
grant execute on function montra.can_see_kitty(uuid) to montra_app, montra_worker;

alter table kitties enable row level security;
drop policy if exists worker_all on kitties;
create policy worker_all on kitties for all to montra_worker using (true) with check (true);
drop policy if exists app_kitty_select on kitties;
create policy app_kitty_select on kitties for select to montra_app
  using (montra.is_group_member(group_id)
         and (state <> 'draft' or created_by = montra.current_user_id() or holder_user_id = montra.current_user_id()));
drop policy if exists app_kitty_insert on kitties;
create policy app_kitty_insert on kitties for insert to montra_app
  with check (montra.is_group_member(group_id) and created_by = montra.current_user_id());
drop policy if exists app_kitty_update on kitties;
create policy app_kitty_update on kitties for update to montra_app
  using (montra.is_group_member(group_id)) with check (montra.is_group_member(group_id));
revoke delete on kitties from montra_app;

---------------------------------------------------------------------------
-- 2. Members, pledges and top-up requests
---------------------------------------------------------------------------
create table if not exists kitty_members (
  kitty_id     uuid not null references kitties(id) on delete cascade,
  group_id     uuid not null references groups(id) on delete cascade,
  user_id      uuid not null references users(id) on delete restrict,
  pledge_shares integer check (pledge_shares between 1 and 1000),
  joined_at    timestamptz not null default now(),
  primary key (kitty_id, user_id)
);
comment on table kitty_members is 'The members included in a kitty (default: all active group members). pledge_shares is the weight for the shares pledge method.';
create index if not exists kitty_members_user_idx on kitty_members (user_id);

create table if not exists kitty_top_up_requests (
  id           uuid primary key default gen_random_uuid(),
  kitty_id     uuid not null references kitties(id) on delete cascade,
  group_id     uuid not null references groups(id) on delete cascade,
  requested_by uuid references users(id) on delete set null,
  total_minor  bigint not null check (total_minor > 0 and total_minor <= 1000000000000000),
  basis        text not null check (basis in ('pledge_method','spend_so_far')),
  created_at   timestamptz not null default now()
);
comment on table kitty_top_up_requests is 'A top-up request: the total, split into top-up pledges by the pledge method or by each member''s spend so far.';
create index if not exists kitty_top_up_requests_kitty_idx on kitty_top_up_requests (kitty_id, created_at);

create table if not exists kitty_pledges (
  id                 uuid primary key default gen_random_uuid(),
  kitty_id           uuid not null references kitties(id) on delete cascade,
  group_id           uuid not null references groups(id) on delete cascade,
  user_id            uuid not null references users(id) on delete restrict,
  kind               text not null check (kind in ('initial','top_up')),
  amount_minor       bigint not null check (amount_minor >= 0 and amount_minor <= 1000000000000000),
  top_up_request_id  uuid references kitty_top_up_requests(id) on delete cascade,
  created_at         timestamptz not null default now(),
  constraint kitty_pledges_top_up_has_request check ((kind = 'top_up') = (top_up_request_id is not null))
);
comment on table kitty_pledges is 'What a member is expected to put in: one initial pledge (equal, custom or by shares) plus a pledge per top-up request.';
create unique index if not exists kitty_pledges_initial_key on kitty_pledges (kitty_id, user_id) where kind = 'initial';
create index if not exists kitty_pledges_kitty_idx on kitty_pledges (kitty_id, user_id);

---------------------------------------------------------------------------
-- 3. Contributions
---------------------------------------------------------------------------
create table if not exists kitty_contributions (
  id                     uuid primary key default gen_random_uuid(),
  kitty_id               uuid not null references kitties(id) on delete cascade,
  group_id               uuid not null references groups(id) on delete cascade,
  contributor_user_id    uuid not null references users(id) on delete restrict,
  recorded_by            uuid references users(id) on delete set null,
  amount_minor           bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  original_amount_minor  bigint check (original_amount_minor > 0 and original_amount_minor <= 1000000000000000),
  original_currency      text references currencies(code),
  fx_rate                numeric(30,12) check (fx_rate > 0),
  fx_rate_source         text check (fx_rate_source in ('manual')),
  method                 text not null default 'cash' check (method in ('cash','upi','bank_transfer','other')),
  paid_on                date not null,
  status                 text not null check (status in ('reported','confirmed','disputed','voided')),
  dispute_note           text check (char_length(dispute_note) <= 500),
  void_reason            text check (char_length(void_reason) <= 500),
  confirmed_by           uuid references users(id) on delete set null,
  confirmed_at           timestamptz,
  disputed_by            uuid references users(id) on delete set null,
  disputed_at            timestamptz,
  voided_by              uuid references users(id) on delete set null,
  voided_at              timestamptz,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint kitty_contributions_fx_pair check ((original_currency is null) = (original_amount_minor is null)
    and (original_currency is null) = (fx_rate is null)),
  constraint kitty_contributions_voided check ((status = 'voided') = (voided_at is not null))
);
comment on table kitty_contributions is
  'Contributions: reported by the member until the holder confirms (only confirmed ones count), confirmed at once when the holder records them. A contribution in another currency keeps its original amount and the disclosed rate (kitty-currency units per original unit).';
create index if not exists kitty_contributions_kitty_idx on kitty_contributions (kitty_id, status, created_at);
create index if not exists kitty_contributions_user_idx on kitty_contributions (contributor_user_id);

drop trigger if exists touch_updated_at on kitty_contributions;
create trigger touch_updated_at before update on kitty_contributions for each row execute function montra.touch_updated_at();

---------------------------------------------------------------------------
-- 4. Kitty-paid group expenses
---------------------------------------------------------------------------
alter table montra.group_expenses add column if not exists payer_kitty_id uuid;
alter table montra.group_expenses drop constraint if exists group_expenses_payer_kitty_fkey;
alter table montra.group_expenses add constraint group_expenses_payer_kitty_fkey
  foreign key (payer_kitty_id) references kitties(id) on delete restrict;
comment on column group_expenses.payer_kitty_id is
  'Set when the kitty paid this expense (ADR-055): it then has no payer rows, members'' shares reduce their kitty positions, and it is left out of group balances.';
create index if not exists group_expenses_payer_kitty_idx on group_expenses (payer_kitty_id) where payer_kitty_id is not null;

create table if not exists kitty_expenses (
  expense_id       uuid primary key references group_expenses(id) on delete cascade,
  kitty_id         uuid not null references kitties(id) on delete restrict,
  group_id         uuid not null references groups(id) on delete cascade,
  amount_minor     bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  advance_minor    bigint not null default 0 check (advance_minor >= 0 and advance_minor <= amount_minor),
  advance_user_id  uuid references users(id) on delete restrict,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  constraint kitty_expenses_advance_user check ((advance_minor = 0) or advance_user_id is not null)
);
comment on table kitty_expenses is
  'A kitty-paid group expense in the kitty currency, with the part the holder paid from their own pocket (an advance the kitty owes them).';
create index if not exists kitty_expenses_kitty_idx on kitty_expenses (kitty_id);

drop trigger if exists touch_updated_at on kitty_expenses;
create trigger touch_updated_at before update on kitty_expenses for each row execute function montra.touch_updated_at();

create table if not exists kitty_expense_shares (
  expense_id  uuid not null references kitty_expenses(expense_id) on delete cascade,
  kitty_id    uuid not null references kitties(id) on delete cascade,
  group_id    uuid not null references groups(id) on delete cascade,
  user_id     uuid not null references users(id) on delete restrict,
  share_minor bigint not null check (share_minor >= 0),
  primary key (expense_id, user_id)
);
comment on table kitty_expense_shares is 'Each member''s share of a kitty expense in the kitty currency (the group expense split, re-allocated exactly when the currencies differ).';
create index if not exists kitty_expense_shares_kitty_idx on kitty_expense_shares (kitty_id, user_id);

---------------------------------------------------------------------------
-- 6. Cash counts and discrepancies
---------------------------------------------------------------------------
create table if not exists kitty_cash_counts (
  id               uuid primary key default gen_random_uuid(),
  kitty_id         uuid not null references kitties(id) on delete cascade,
  group_id         uuid not null references groups(id) on delete cascade,
  counted_by       uuid references users(id) on delete set null,
  counted_minor    bigint not null check (counted_minor >= 0 and counted_minor <= 1000000000000000),
  expected_minor   bigint not null,
  difference_minor bigint not null,
  outcome          text not null check (outcome in ('matches','missed_expense','missed_contribution','unexplained')),
  lines            jsonb not null default '[]'::jsonb,
  created_at       timestamptz not null default now(),
  constraint kitty_cash_counts_difference check (difference_minor = counted_minor - expected_minor),
  constraint kitty_cash_counts_outcome check ((outcome = 'matches') = (difference_minor = 0))
);
comment on table kitty_cash_counts is
  'Holder''s cash counts: the counted total (denomination lines when counted by notes and coins) against cash on hand, with the reason for any difference.';
create index if not exists kitty_cash_counts_kitty_idx on kitty_cash_counts (kitty_id, created_at desc);

create table if not exists kitty_handovers (
  id             uuid primary key default gen_random_uuid(),
  kitty_id       uuid not null references kitties(id) on delete cascade,
  group_id       uuid not null references groups(id) on delete cascade,
  from_user_id   uuid not null references users(id) on delete restrict,
  to_user_id     uuid not null references users(id) on delete restrict,
  status         text not null default 'pending' check (status in ('pending','accepted','declined','cancelled')),
  expected_minor bigint,
  received_minor bigint check (received_minor >= 0),
  decided_at     timestamptz,
  version        integer not null default 1,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint kitty_handovers_distinct check (from_user_id <> to_user_id),
  constraint kitty_handovers_received check ((status = 'accepted') = (received_minor is not null))
);
comment on table kitty_handovers is 'Holder handovers: the new holder accepts and confirms the amount received; any difference is a discrepancy attributed to the outgoing holder.';
create unique index if not exists kitty_handovers_pending_key on kitty_handovers (kitty_id) where status = 'pending';
create index if not exists kitty_handovers_kitty_idx on kitty_handovers (kitty_id, created_at);

drop trigger if exists touch_updated_at on kitty_handovers;
create trigger touch_updated_at before update on kitty_handovers for each row execute function montra.touch_updated_at();

create table if not exists kitty_discrepancies (
  id                 uuid primary key default gen_random_uuid(),
  kitty_id           uuid not null references kitties(id) on delete cascade,
  group_id           uuid not null references groups(id) on delete cascade,
  source             text not null check (source in ('cash_count','handover')),
  cash_count_id      uuid references kitty_cash_counts(id) on delete cascade,
  handover_id        uuid references kitty_handovers(id) on delete cascade,
  amount_minor       bigint not null check (amount_minor <> 0),
  treatment          text not null check (treatment in ('holder_absorbs','split_equally')),
  attributed_user_id uuid references users(id) on delete restrict,
  recorded_by        uuid references users(id) on delete set null,
  created_at         timestamptz not null default now(),
  constraint kitty_discrepancies_source check ((source = 'cash_count') = (cash_count_id is not null)
    and (source = 'handover') = (handover_id is not null))
);
comment on table kitty_discrepancies is
  'Unexplained differences (positive: more cash than expected). Holder absorbs: an advance (over) or a debt of the holder (short); split equally among the members. Visible to every member.';
create index if not exists kitty_discrepancies_kitty_idx on kitty_discrepancies (kitty_id, created_at);

---------------------------------------------------------------------------
-- 8. Close plan settlements and position moves
---------------------------------------------------------------------------
create table if not exists kitty_settlements (
  id             uuid primary key default gen_random_uuid(),
  kitty_id       uuid not null references kitties(id) on delete cascade,
  group_id       uuid not null references groups(id) on delete cascade,
  kind           text not null check (kind in ('refund','top_up')),
  payer_user_id  uuid not null references users(id) on delete restrict,
  payee_user_id  uuid not null references users(id) on delete restrict,
  member_user_id uuid not null references users(id) on delete restrict,
  amount_minor   bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency       text not null references currencies(code),
  method         text not null default 'other' check (method in ('cash','bank_transfer','upi','other')),
  status         text not null default 'proposed'
                   check (status in ('proposed','user_reported_paid','confirmed','disputed','waived','moved_to_group','cancelled')),
  dispute_reason text check (char_length(dispute_reason) <= 500),
  reported_at    timestamptz,
  confirmed_by   uuid references users(id) on delete set null,
  confirmed_at   timestamptz,
  waived_by      uuid references users(id) on delete set null,
  waived_at      timestamptz,
  version        integer not null default 1,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint kitty_settlements_distinct check (payer_user_id <> payee_user_id),
  constraint kitty_settlements_member check (member_user_id in (payer_user_id, payee_user_id)),
  constraint kitty_settlements_confirmed check ((status = 'confirmed') = (confirmed_at is not null))
);
comment on table kitty_settlements is
  'Close plan transfers: refunds (holder → member) and top-ups (member → holder), following proposed → user_reported_paid → confirmed. The receiving person confirms or waives; the member may move it into group balances instead.';
create index if not exists kitty_settlements_kitty_idx on kitty_settlements (kitty_id, status);

drop trigger if exists touch_updated_at on kitty_settlements;
create trigger touch_updated_at before update on kitty_settlements for each row execute function montra.touch_updated_at();

create table if not exists kitty_position_moves (
  id              uuid primary key default gen_random_uuid(),
  kitty_id        uuid not null references kitties(id) on delete cascade,
  group_id        uuid not null references groups(id) on delete cascade,
  user_id         uuid not null references users(id) on delete restrict,
  holder_user_id  uuid not null references users(id) on delete restrict,
  amount_minor    bigint not null check (amount_minor <> 0 and abs(amount_minor) <= 1000000000000000),
  currency        text not null references currencies(code),
  settlement_id   uuid references kitty_settlements(id) on delete set null,
  created_by      uuid references users(id) on delete set null,
  created_at      timestamptz not null default now(),
  constraint kitty_position_moves_distinct check (user_id <> holder_user_id)
);
comment on table kitty_position_moves is
  'A member''s kitty position moved into group balances (positive: the holder owes the member; negative: the member owes the holder), in the group currency. Group balances read it like a debt between the two.';
create index if not exists kitty_position_moves_group_idx on kitty_position_moves (group_id);
create index if not exists kitty_position_moves_kitty_idx on kitty_position_moves (kitty_id);

---------------------------------------------------------------------------
-- 5. Ledger entries (everything else that changes cash or positions)
---------------------------------------------------------------------------
create table if not exists kitty_entries (
  id               bigint generated always as identity primary key,
  kitty_id         uuid not null references kitties(id) on delete cascade,
  group_id         uuid not null references groups(id) on delete cascade,
  user_id          uuid not null references users(id) on delete restrict,
  kind             text not null check (kind in ('discrepancy','refund','top_up','waiver','moved_to_group','carry_in','carry_out')),
  position_delta   bigint not null default 0,
  advance_delta    bigint not null default 0,
  cash_delta       bigint not null default 0,
  discrepancy_id   uuid references kitty_discrepancies(id) on delete cascade,
  settlement_id    uuid references kitty_settlements(id) on delete cascade,
  move_id          uuid references kitty_position_moves(id) on delete cascade,
  related_kitty_id uuid references kitties(id) on delete set null,
  created_by       uuid references users(id) on delete set null,
  created_at       timestamptz not null default now(),
  constraint kitty_entries_balanced check (cash_delta = position_delta + advance_delta)
);
comment on table kitty_entries is
  'Per-person ledger entries besides contributions and expenses. Each keeps cash_delta = position_delta + advance_delta, so the sum of positions and advances always equals cash on hand.';
create index if not exists kitty_entries_kitty_idx on kitty_entries (kitty_id, user_id);

create table if not exists kitty_close_approvals (
  kitty_id    uuid not null references kitties(id) on delete cascade,
  group_id    uuid not null references groups(id) on delete cascade,
  user_id     uuid not null references users(id) on delete restrict,
  approved_at timestamptz not null default now(),
  primary key (kitty_id, user_id)
);
comment on table kitty_close_approvals is 'Approvals of a "donate or treat" close: the leftover is spent on one recorded group expense once every member approves.';

---------------------------------------------------------------------------
-- 11. History
---------------------------------------------------------------------------
create table if not exists kitty_events (
  id            bigint generated always as identity primary key,
  kitty_id      uuid not null references kitties(id) on delete cascade,
  group_id      uuid not null references groups(id) on delete cascade,
  actor_user_id uuid references users(id) on delete set null,
  kind          text not null check (char_length(kind) between 1 and 60),
  subject_user_id uuid references users(id) on delete set null,
  related_id    uuid,
  amount_minor  bigint,
  params        jsonb not null default '{}'::jsonb,
  created_at    timestamptz not null default now()
);
comment on table kitty_events is 'Append-only kitty history (holders, handovers, counts, discrepancies, voids, closing); never carries notes from personal records.';
create index if not exists kitty_events_kitty_idx on kitty_events (kitty_id, id);

---------------------------------------------------------------------------
-- RLS for the group-scoped kitty tables: visible through the kitty.
---------------------------------------------------------------------------
do $$
declare t text;
begin
  foreach t in array array['kitty_members','kitty_top_up_requests','kitty_pledges','kitty_contributions','kitty_expenses',
                           'kitty_expense_shares','kitty_cash_counts','kitty_handovers','kitty_discrepancies','kitty_settlements',
                           'kitty_position_moves','kitty_entries','kitty_close_approvals','kitty_events']
  loop
    execute format('alter table montra.%I enable row level security', t);
    execute format('drop policy if exists worker_all on montra.%I', t);
    execute format('create policy worker_all on montra.%I for all to montra_worker using (true) with check (true)', t);
    execute format('drop policy if exists app_kitty_child_select on montra.%I', t);
    execute format('create policy app_kitty_child_select on montra.%I for select to montra_app using (montra.can_see_kitty(kitty_id))', t);
    execute format('drop policy if exists app_kitty_child_insert on montra.%I', t);
    execute format('create policy app_kitty_child_insert on montra.%I for insert to montra_app with check (montra.can_see_kitty(kitty_id))', t);
    execute format('revoke delete on montra.%I from montra_app', t);
  end loop;
end $$;
-- Rows that change state (the API checks who may change them).
do $$
declare t text;
begin
  foreach t in array array['kitty_contributions','kitty_expenses','kitty_handovers','kitty_settlements']
  loop
    execute format('drop policy if exists app_kitty_child_update on montra.%I', t);
    execute format('create policy app_kitty_child_update on montra.%I for update to montra_app using (montra.can_see_kitty(kitty_id)) with check (montra.can_see_kitty(kitty_id))', t);
  end loop;
end $$;
-- Shares are replaced when a kitty expense is edited (history stays in the
-- group expense revisions); members leave nothing else to delete.
drop policy if exists app_kitty_child_delete on kitty_expense_shares;
create policy app_kitty_child_delete on kitty_expense_shares for delete to montra_app using (montra.can_see_kitty(kitty_id));
grant delete on kitty_expense_shares to montra_app;
drop policy if exists app_kitty_child_delete on kitty_pledges;
create policy app_kitty_child_delete on kitty_pledges for delete to montra_app using (montra.can_see_kitty(kitty_id));
grant delete on kitty_pledges to montra_app;
drop policy if exists app_kitty_child_delete on kitty_members;
create policy app_kitty_child_delete on kitty_members for delete to montra_app using (montra.can_see_kitty(kitty_id));
grant delete on kitty_members to montra_app;
select make_append_only('kitty_entries');
select make_append_only('kitty_events');
select make_append_only('kitty_cash_counts');
select make_append_only('kitty_discrepancies');
select make_append_only('kitty_position_moves');
select make_append_only('kitty_close_approvals');
select make_append_only('kitty_top_up_requests');

---------------------------------------------------------------------------
-- 12. Personal links (owner-only)
---------------------------------------------------------------------------
create table if not exists kitty_holder_accounts (
  kitty_id   uuid not null references kitties(id) on delete cascade,
  user_id    uuid not null references users(id) on delete cascade,
  account_id uuid not null references financial_accounts(id) on delete cascade,
  created_at timestamptz not null default now(),
  primary key (kitty_id, user_id)
);
comment on table kitty_holder_accounts is
  'The account where the holder keeps a kitty''s money ("Held for others" in their Accounts). Private to the holder.';
create index if not exists kitty_holder_accounts_account_idx on kitty_holder_accounts (account_id);

alter table kitty_holder_accounts enable row level security;
drop policy if exists worker_all on kitty_holder_accounts;
create policy worker_all on kitty_holder_accounts for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on kitty_holder_accounts;
create policy app_owner_all on kitty_holder_accounts for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

create table if not exists kitty_transaction_links (
  id              uuid primary key default gen_random_uuid(),
  user_id         uuid not null references users(id) on delete cascade,
  kitty_id        uuid not null references kitties(id) on delete cascade,
  contribution_id uuid references kitty_contributions(id) on delete cascade,
  settlement_id   uuid references kitty_settlements(id) on delete cascade,
  transaction_id  uuid not null references transactions(id) on delete cascade,
  role            text not null check (role in ('contributor','holder','payer','payee')),
  created_at      timestamptz not null default now(),
  constraint kitty_transaction_links_one_parent check (num_nonnulls(contribution_id, settlement_id) = 1)
);
comment on table kitty_transaction_links is
  'Links a kitty contribution or settlement to the person''s own kitty_transfer transaction (never income or spending). Private to that person.';
create unique index if not exists kitty_transaction_links_tx_key on kitty_transaction_links (transaction_id);
create index if not exists kitty_transaction_links_user_idx on kitty_transaction_links (user_id, kitty_id);

alter table kitty_transaction_links enable row level security;
drop policy if exists worker_all on kitty_transaction_links;
create policy worker_all on kitty_transaction_links for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on kitty_transaction_links;
create policy app_owner_all on kitty_transaction_links for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
