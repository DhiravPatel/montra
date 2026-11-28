-- Shagun & Gift Register (docs/PENDING_FEATURE.md §3, docs/FEATURES.md
-- §3.37): a private record of gifts given and received at weddings,
-- festivals and other events, by family, so a person can reciprocate
-- properly. Reciprocity is shown as history, never as money owed.
--
-- 1. gift_registers: one register per person (created on first use): the
--    suggestion rule (match last received, last received + X %, fixed by
--    relation, average of what they gave), shagun rounding, the default
--    currency and the one optional co-editor (a Montra friend). A trigger
--    keeps the co-editor away from the owner and co-editor columns; the
--    co-editor leaves through montra.leave_gift_register.
-- 2. gift_relation_amounts: the "fixed by relation" table, per currency.
-- 3. gift_families: the private address book (name, relation, city label,
--    notes and members listed under one card). Never matched to Montra
--    users, never contacted, no contact upload. Archived, or deleted only
--    while it has no gifts (the API checks).
-- 4. gift_events: occasions (type, date, ours or theirs, host family), the
--    planned amount of an upcoming event, per-event rule overrides and the
--    3-days-ahead reminder marker.
-- 5. gifts: given or received, cash or an item (estimated value), one
--    currency each, linked to a family and optionally an event; who added
--    it, an optional photo (purpose gift_photo, location metadata refused),
--    the linked transaction, and link points for Lend & Borrow forgiveness
--    (iou_forgiveness_id; iou_forgivenesses.gift_record_id now references
--    gifts) and Things I Own (owned_item_id, no foreign key until that
--    table exists).
-- 6. gift_event_counts: envelope counting results per event and currency
--    (entries vs counted cash, the difference, denominations, the deposit).
-- 7. gift_seasons, gift_season_budgets, gift_season_alerts: a date range
--    with a budget per currency; planned and given gifts count against it;
--    80 % and 100 % alerts are raised once per season, currency and level.
-- 8. notifications.category gains 'gift_register'; files.purpose gains
--    'gift_photo'. Both constraints are extended in place (whatever values
--    other migrations added are kept).
--
-- RLS: the owner and the one co-editor (not blocked by each other) see and
-- change everything in a register; everyone else reads nothing (the API
-- answers 404). Private records: deleted with the owner's account and
-- included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 8. Extend shared check constraints in place
---------------------------------------------------------------------------
-- Appends a value to a "col = any (array[...])" check constraint, keeping
-- whatever values earlier migrations (or concurrent features) added.
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'gift_register'),
    ('montra.files', 'files_purpose_check', 'gift_photo')) as v(tbl, con, val)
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
-- 1. Registers
---------------------------------------------------------------------------
create table if not exists gift_registers (
  id                 uuid primary key default gen_random_uuid(),
  owner_user_id      uuid not null unique references users(id) on delete cascade,
  default_currency   text not null references currencies(code),
  rule_kind          text not null default 'match_last'
                       check (rule_kind in ('match_last','last_plus_percent','relation_table','average')),
  rule_percent       smallint not null default 10 check (rule_percent between 0 and 100),
  shagun_rounding    boolean not null default false,
  co_editor_user_id  uuid references users(id) on delete set null,
  co_editor_since    timestamptz,
  version            integer not null default 1,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now(),
  constraint gift_registers_co_editor_not_owner check (co_editor_user_id is null or co_editor_user_id <> owner_user_id),
  constraint gift_registers_co_editor_since check ((co_editor_user_id is null) = (co_editor_since is null))
);
comment on table gift_registers is
  'Gift Register (one per person): the suggestion rule, shagun rounding, default currency and the one optional co-editor (a friend).';
comment on column gift_registers.rule_kind is
  'match_last = last cash gift received from the family; last_plus_percent = that + rule_percent %; relation_table = gift_relation_amounts; average = average of their cash gifts. Same currency only; never converted.';
create index if not exists gift_registers_co_editor_idx on gift_registers (co_editor_user_id) where co_editor_user_id is not null;

drop trigger if exists touch_updated_at on gift_registers;
create trigger touch_updated_at before update on gift_registers for each row execute function montra.touch_updated_at();

-- Who may see and change a register: its owner, or its co-editor while the
-- two have not blocked each other. Security definer so child-table policies
-- do not recurse through gift_registers' own policies.
create or replace function montra.can_access_gift_register(p_register uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.gift_registers r
    where r.id = p_register
      and (r.owner_user_id = montra.current_user_id()
           or (r.co_editor_user_id = montra.current_user_id()
               and not montra.is_blocked_between(r.owner_user_id, r.co_editor_user_id))))
$$;
revoke all on function montra.can_access_gift_register(uuid) from public;
grant execute on function montra.can_access_gift_register(uuid) to montra_app, montra_worker;

-- The co-editor may change the rule settings only: the owner and the
-- co-editor columns are the owner's.
create or replace function montra.gift_register_guard() returns trigger
language plpgsql as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null or me = old.owner_user_id then
    return new;
  end if;
  if new.owner_user_id is distinct from old.owner_user_id
     or new.co_editor_user_id is distinct from old.co_editor_user_id
     or new.co_editor_since is distinct from old.co_editor_since
     or new.created_at is distinct from old.created_at then
    raise exception 'only the owner manages the register and its co-editor' using errcode = '42501';
  end if;
  return new;
end $$;
revoke all on function montra.gift_register_guard() from public;

drop trigger if exists gift_register_guard on gift_registers;
create trigger gift_register_guard before update on gift_registers for each row execute function montra.gift_register_guard();

alter table gift_registers enable row level security;
drop policy if exists worker_all on gift_registers;
create policy worker_all on gift_registers for all to montra_worker using (true) with check (true);
drop policy if exists app_member_read on gift_registers;
create policy app_member_read on gift_registers for select to montra_app using (montra.can_access_gift_register(id));
drop policy if exists app_owner_insert on gift_registers;
create policy app_owner_insert on gift_registers for insert to montra_app
  with check (owner_user_id = montra.current_user_id() and co_editor_user_id is null);
drop policy if exists app_member_update on gift_registers;
create policy app_member_update on gift_registers for update to montra_app
  using (montra.can_access_gift_register(id)) with check (montra.can_access_gift_register(id));
-- A register is deleted only with its owner's account (worker).
revoke delete on gift_registers from montra_app;

-- The co-editor leaves a register (the owner removes them with an update).
-- Their past entries stay, shown as added by a former editor.
create or replace function montra.leave_gift_register(p_register uuid) returns boolean
language sql volatile security definer set search_path = montra, pg_temp as $$
  update montra.gift_registers set co_editor_user_id = null, co_editor_since = null, version = version + 1
  where id = p_register and co_editor_user_id = montra.current_user_id() and montra.current_user_id() is not null
  returning true
$$;
revoke all on function montra.leave_gift_register(uuid) from public;
grant execute on function montra.leave_gift_register(uuid) to montra_app;

---------------------------------------------------------------------------
-- 2. Relation amounts ("fixed by relation")
---------------------------------------------------------------------------
create table if not exists gift_relation_amounts (
  register_id  uuid not null references gift_registers(id) on delete cascade,
  relation     text not null check (relation in ('close_family','relative','friend','colleague','neighbour','other')),
  currency     text not null references currencies(code),
  amount_minor bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  primary key (register_id, relation, currency)
);
comment on table gift_relation_amounts is 'Gift Register "fixed by relation" amounts (one per relation and currency); also the fallback when there is no history.';

alter table gift_relation_amounts enable row level security;
drop policy if exists worker_all on gift_relation_amounts;
create policy worker_all on gift_relation_amounts for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_relation_amounts;
create policy app_member_all on gift_relation_amounts for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

---------------------------------------------------------------------------
-- 3. Families and people (private address book)
---------------------------------------------------------------------------
create table if not exists gift_families (
  id                uuid primary key default gen_random_uuid(),
  register_id       uuid not null references gift_registers(id) on delete cascade,
  name              text not null check (char_length(name) between 1 and 120),
  relation          text check (relation in ('close_family','relative','friend','colleague','neighbour','other')),
  city              text check (char_length(city) between 1 and 80),
  notes             text check (char_length(notes) <= 2000),
  members           jsonb not null default '[]'::jsonb
                      check (jsonb_typeof(members) = 'array' and jsonb_array_length(members) <= 50),
  status            text not null default 'active' check (status in ('active','archived')),
  archived_at       timestamptz,
  added_by_user_id  uuid references users(id) on delete set null,
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint gift_families_archived_state check ((status = 'archived') = (archived_at is not null))
);
comment on table gift_families is
  'Gift Register family / person cards: private contacts typed by the person. Never matched to Montra users and never contacted. members: [{name, note}].';
create unique index if not exists gift_families_id_register_key on gift_families (id, register_id);
create index if not exists gift_families_register_name_idx on gift_families (register_id, status, lower(name));
create index if not exists gift_families_added_by_idx on gift_families (added_by_user_id) where added_by_user_id is not null;

drop trigger if exists touch_updated_at on gift_families;
create trigger touch_updated_at before update on gift_families for each row execute function montra.touch_updated_at();

alter table gift_families enable row level security;
drop policy if exists worker_all on gift_families;
create policy worker_all on gift_families for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_families;
create policy app_member_all on gift_families for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

---------------------------------------------------------------------------
-- 4. Events
---------------------------------------------------------------------------
create table if not exists gift_events (
  id                     uuid primary key default gen_random_uuid(),
  register_id            uuid not null references gift_registers(id) on delete cascade,
  title                  text not null check (char_length(title) between 1 and 120),
  event_type             text not null check (event_type in ('wedding','engagement','housewarming','birthday','festival',
                           'naming_ceremony','condolence','other')),
  event_date             date not null,
  side                   text not null check (side in ('ours','theirs')),
  host_family_id         uuid,
  notes                  text check (char_length(notes) <= 2000),
  planned_amount_minor   bigint check (planned_amount_minor > 0 and planned_amount_minor <= 1000000000000000),
  planned_currency       text references currencies(code),
  suggestions_enabled    boolean not null default true,
  rule_kind              text check (rule_kind in ('match_last','last_plus_percent','relation_table','average')),
  rule_percent           smallint check (rule_percent between 0 and 100),
  shagun_rounding        boolean,
  reminder_notified_for  date,
  added_by_user_id       uuid references users(id) on delete set null,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint gift_events_host_family_fk foreign key (host_family_id, register_id) references gift_families (id, register_id),
  constraint gift_events_ours_no_host check (side = 'theirs' or host_family_id is null),
  constraint gift_events_planned_pair check ((planned_amount_minor is null) = (planned_currency is null)),
  constraint gift_events_planned_theirs check (planned_amount_minor is null or side = 'theirs')
);
comment on table gift_events is
  'Gift Register events. side ours = the person is the host (envelope counting); theirs = another family''s event (reciprocity card, suggestion, planned amount). Rule columns override the register rule for this event.';
create unique index if not exists gift_events_id_register_key on gift_events (id, register_id);
create index if not exists gift_events_register_date_idx on gift_events (register_id, event_date);
create index if not exists gift_events_host_idx on gift_events (host_family_id) where host_family_id is not null;
create index if not exists gift_events_date_idx on gift_events (event_date);
create index if not exists gift_events_added_by_idx on gift_events (added_by_user_id) where added_by_user_id is not null;

drop trigger if exists touch_updated_at on gift_events;
create trigger touch_updated_at before update on gift_events for each row execute function montra.touch_updated_at();

alter table gift_events enable row level security;
drop policy if exists worker_all on gift_events;
create policy worker_all on gift_events for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_events;
create policy app_member_all on gift_events for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

---------------------------------------------------------------------------
-- 5. Gifts
---------------------------------------------------------------------------
create table if not exists gifts (
  id                     uuid primary key default gen_random_uuid(),
  register_id            uuid not null references gift_registers(id) on delete cascade,
  family_id              uuid not null,
  event_id               uuid,
  direction              text not null check (direction in ('given','received')),
  kind                   text not null check (kind in ('cash','item')),
  amount_minor           bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  currency               text not null references currencies(code),
  item_name              text check (char_length(item_name) between 1 and 120),
  note                   text check (char_length(note) <= 500),
  photo_file_id          uuid references files(id) on delete set null,
  gift_date              date not null,
  envelope_number        integer check (envelope_number between 1 and 100000),
  source                 text not null default 'manual'
                           check (source in ('manual','envelope','mark_given','lend_borrow_forgiveness','things_i_own')),
  linked_transaction_id  uuid references transactions(id) on delete set null,
  iou_forgiveness_id     uuid references iou_forgivenesses(id) on delete set null,
  owned_item_id          uuid,
  added_by_user_id       uuid references users(id) on delete set null,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint gifts_family_fk foreign key (family_id, register_id) references gift_families (id, register_id),
  constraint gifts_event_fk foreign key (event_id, register_id) references gift_events (id, register_id),
  constraint gifts_item_named check ((kind = 'item') = (item_name is not null))
);
comment on table gifts is
  'Gift Register gifts: given or received, cash or an item (amount_minor is the estimated value of an item). One currency per gift; totals are never added across currencies.';
comment on column gifts.added_by_user_id is 'Who added the entry (owner or co-editor). Neither the owner nor the current co-editor: shown as "added by a former editor".';
comment on column gifts.linked_transaction_id is 'The payment (given) or deposit (received) in the adder''s own transactions; visible to them only.';
comment on column gifts.iou_forgiveness_id is 'Lend & Borrow: the forgiven amount this gift records (iou_forgivenesses.gift_record_id points back).';
comment on column gifts.owned_item_id is 'Link point for Things I Own (feature 5): the owned item given away. No foreign key until that table exists.';
create index if not exists gifts_register_date_idx on gifts (register_id, gift_date desc, created_at desc);
create index if not exists gifts_family_idx on gifts (family_id, gift_date desc);
create index if not exists gifts_event_idx on gifts (event_id, created_at) where event_id is not null;
create unique index if not exists gifts_event_envelope_key on gifts (event_id, envelope_number) where event_id is not null and envelope_number is not null;
create index if not exists gifts_photo_idx on gifts (photo_file_id) where photo_file_id is not null;
create index if not exists gifts_linked_tx_idx on gifts (linked_transaction_id) where linked_transaction_id is not null;
create unique index if not exists gifts_iou_forgiveness_key on gifts (iou_forgiveness_id) where iou_forgiveness_id is not null;
create index if not exists gifts_owned_item_idx on gifts (owned_item_id) where owned_item_id is not null;
create index if not exists gifts_added_by_idx on gifts (added_by_user_id) where added_by_user_id is not null;

drop trigger if exists touch_updated_at on gifts;
create trigger touch_updated_at before update on gifts for each row execute function montra.touch_updated_at();

alter table gifts enable row level security;
drop policy if exists worker_all on gifts;
create policy worker_all on gifts for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gifts;
create policy app_member_all on gifts for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

-- Lend & Borrow's link point now references the gift (deferred: the
-- forgiveness row and its gift are written in one transaction).
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'iou_forgivenesses_gift_record_fk') then
    alter table montra.iou_forgivenesses add constraint iou_forgivenesses_gift_record_fk foreign key (gift_record_id)
      references montra.gifts(id) on delete set null deferrable initially deferred;
  end if;
end $$;
create index if not exists iou_forgivenesses_gift_record_idx on iou_forgivenesses (gift_record_id) where gift_record_id is not null;
comment on column iou_forgivenesses.gift_record_id is 'The Gift Register gift (given) recording this forgiven amount.';

-- Gift photos: readable by whoever may see the gift (owner and co-editor),
-- so location metadata is refused at upload.
create or replace function montra.can_view_gift_photo(p_file uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.gifts g where g.photo_file_id = p_file and montra.can_access_gift_register(g.register_id))
$$;
revoke all on function montra.can_view_gift_photo(uuid) from public;
grant execute on function montra.can_view_gift_photo(uuid) to montra_app, montra_worker;

drop policy if exists app_files_gift_read on files;
create policy app_files_gift_read on files for select to montra_app
  using (purpose = 'gift_photo' and status = 'ready' and montra.can_view_gift_photo(id));

---------------------------------------------------------------------------
-- 6. Envelope counts
---------------------------------------------------------------------------
create table if not exists gift_event_counts (
  event_id          uuid not null,
  register_id       uuid not null references gift_registers(id) on delete cascade,
  currency          text not null references currencies(code),
  entries_minor     bigint not null check (entries_minor >= 0),
  entries_count     integer not null check (entries_count >= 0),
  counted_minor     bigint not null check (counted_minor >= 0 and counted_minor <= 1000000000000000),
  difference_minor  bigint not null,
  lines             jsonb not null default '[]'::jsonb check (jsonb_typeof(lines) = 'array'),
  counted_by        uuid references users(id) on delete set null,
  counted_at        timestamptz not null default now(),
  deposited_at      timestamptz,
  deposited_by      uuid references users(id) on delete set null,
  deposit           jsonb not null default '[]'::jsonb check (jsonb_typeof(deposit) = 'array'),
  version           integer not null default 1,
  primary key (event_id, currency),
  constraint gift_event_counts_event_fk foreign key (event_id, register_id) references gift_events (id, register_id) on delete cascade
);
comment on table gift_event_counts is
  'Envelope counting at our own event, per currency: cash entries vs the cash actually counted (difference = counted - entries), the denominations used and the optional deposit [{account_id, transaction_id, amount_minor}] into the depositor''s own accounts.';
create index if not exists gift_event_counts_register_idx on gift_event_counts (register_id);

alter table gift_event_counts enable row level security;
drop policy if exists worker_all on gift_event_counts;
create policy worker_all on gift_event_counts for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_event_counts;
create policy app_member_all on gift_event_counts for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

---------------------------------------------------------------------------
-- 7. Seasons
---------------------------------------------------------------------------
create table if not exists gift_seasons (
  id                uuid primary key default gen_random_uuid(),
  register_id       uuid not null references gift_registers(id) on delete cascade,
  name              text not null check (char_length(name) between 1 and 80),
  starts_on         date not null,
  ends_on           date not null,
  added_by_user_id  uuid references users(id) on delete set null,
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint gift_seasons_range check (ends_on >= starts_on and ends_on <= starts_on + 731)
);
comment on table gift_seasons is 'Gift Register seasons ("Wedding season Nov–Feb"): planned and given gifts dated in the range count against the budget per currency.';
create unique index if not exists gift_seasons_id_register_key on gift_seasons (id, register_id);
create index if not exists gift_seasons_register_idx on gift_seasons (register_id, starts_on);

drop trigger if exists touch_updated_at on gift_seasons;
create trigger touch_updated_at before update on gift_seasons for each row execute function montra.touch_updated_at();

alter table gift_seasons enable row level security;
drop policy if exists worker_all on gift_seasons;
create policy worker_all on gift_seasons for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_seasons;
create policy app_member_all on gift_seasons for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

create table if not exists gift_season_budgets (
  season_id     uuid not null,
  register_id   uuid not null,
  currency      text not null references currencies(code),
  amount_minor  bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  primary key (season_id, currency),
  constraint gift_season_budgets_season_fk foreign key (season_id, register_id) references gift_seasons (id, register_id) on delete cascade
);
comment on table gift_season_budgets is 'Gift Register season budget amounts, one per currency (never added across currencies).';
create index if not exists gift_season_budgets_register_idx on gift_season_budgets (register_id);

alter table gift_season_budgets enable row level security;
drop policy if exists worker_all on gift_season_budgets;
create policy worker_all on gift_season_budgets for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on gift_season_budgets;
create policy app_member_all on gift_season_budgets for all to montra_app
  using (montra.can_access_gift_register(register_id)) with check (montra.can_access_gift_register(register_id));

create table if not exists gift_season_alerts (
  season_id     uuid not null,
  register_id   uuid not null,
  currency      text not null references currencies(code),
  threshold     smallint not null check (threshold in (80, 100)),
  used_minor    bigint not null,
  budget_minor  bigint not null,
  reached_at    timestamptz not null default now(),
  notified_at   timestamptz,
  primary key (season_id, currency, threshold),
  constraint gift_season_alerts_season_fk foreign key (season_id, register_id) references gift_seasons (id, register_id) on delete cascade
);
comment on table gift_season_alerts is
  'Gift Register season budget alerts (80 % and 100 %), raised once per season, currency and level by the worker; the owner is notified (no names or amounts).';
create index if not exists gift_season_alerts_register_idx on gift_season_alerts (register_id);

alter table gift_season_alerts enable row level security;
drop policy if exists worker_all on gift_season_alerts;
create policy worker_all on gift_season_alerts for all to montra_worker using (true) with check (true);
drop policy if exists app_member_read on gift_season_alerts;
create policy app_member_read on gift_season_alerts for select to montra_app using (montra.can_access_gift_register(register_id));
-- Alerts are raised by the worker; a changed budget clears stale ones
-- through the API (delete), never by editing them.
drop policy if exists app_member_delete on gift_season_alerts;
create policy app_member_delete on gift_season_alerts for delete to montra_app using (montra.can_access_gift_register(register_id));
revoke insert, update on gift_season_alerts from montra_app;
