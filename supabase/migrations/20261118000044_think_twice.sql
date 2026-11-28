-- Think Twice: a cooling-off wishlist (docs/PENDING_FEATURE.md §4,
-- docs/FEATURES.md "Think Twice").
--
-- A person parks a purchase, waits a cooling-off period chosen by their own
-- rules, then decides to buy, skip or wait longer with their budget and
-- upcoming bills in view. Skipped money is counted as "kept" (per currency,
-- never added across currencies); bought items get a regret check later.
-- Montra never fetches links, never moves money and never applies a rule
-- change on its own.
--
-- 1. wishlist_settings: one row per person: the currency the price tiers
--    are written in and the default regret-check delay (7, 30 or 90 days).
-- 2. wishlist_wait_tiers: price tiers (minimum amount in the settings
--    currency -> wait in hours). Defaults are created by the API.
-- 3. wishlist_category_waits: per-category minimum waits ("Gadgets: always
--    at least 7 days"), added by hand or by tapping the regret suggestion.
-- 4. wishlist_items: the items, their state machine, the rule basis of the
--    wait (disclosed FX rate included), the decision, Kept amount, linked
--    purchase, planned goal contribution, regret review and a nullable link
--    point for Things I Own (feature 5, wired later).
-- 5. wishlist_price_points: dated price history.
-- 6. wishlist_buddy_requests: one accountability buddy per item. The buddy
--    reads the request row and, through montra.wishlist_shared_item, only
--    the shared fields of that one item; the answer is visible to the owner
--    and the buddy only. A trigger keeps the buddy to the answer columns.
-- 7. notifications.category gains 'think_twice'; files.purpose gains
--    'wishlist_photo'. Both constraints are extended in place (whatever
--    values other migrations added are kept).
--
-- Private records: owner-only RLS; deleted with the account (the buddy's
-- side is cleared), included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 7. Extend shared check constraints in place
---------------------------------------------------------------------------
-- Appends a value to a "col = any (array[...])" check constraint, keeping
-- whatever values earlier migrations (or concurrent features) added.
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'think_twice'),
    ('montra.files', 'files_purpose_check', 'wishlist_photo')) as v(tbl, con, val)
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
-- 1. Settings
---------------------------------------------------------------------------
create table if not exists wishlist_settings (
  user_id           uuid primary key references users(id) on delete cascade,
  currency          text not null references currencies(code),
  regret_check_days smallint not null default 30 check (regret_check_days in (7, 30, 90)),
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now()
);
comment on table wishlist_settings is
  'Think Twice settings: the currency the price tiers are written in and the default regret-check delay.';

drop trigger if exists touch_updated_at on wishlist_settings;
create trigger touch_updated_at before update on wishlist_settings for each row execute function montra.touch_updated_at();

alter table wishlist_settings enable row level security;
drop policy if exists worker_all on wishlist_settings;
create policy worker_all on wishlist_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on wishlist_settings;
create policy app_owner_read on wishlist_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on wishlist_settings;
create policy app_owner_insert on wishlist_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on wishlist_settings;
create policy app_owner_update on wishlist_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on wishlist_settings from montra_app;

---------------------------------------------------------------------------
-- 2. Price tiers
---------------------------------------------------------------------------
create table if not exists wishlist_wait_tiers (
  user_id          uuid not null references wishlist_settings(user_id) on delete cascade,
  min_amount_minor bigint not null check (min_amount_minor >= 0 and min_amount_minor <= 1000000000000000),
  wait_hours       integer not null check (wait_hours between 1 and 8760),
  primary key (user_id, min_amount_minor)
);
comment on table wishlist_wait_tiers is
  'Think Twice price tiers: items priced at or above min_amount_minor (settings currency) wait wait_hours; the highest matching tier applies.';

alter table wishlist_wait_tiers enable row level security;
drop policy if exists worker_all on wishlist_wait_tiers;
create policy worker_all on wishlist_wait_tiers for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on wishlist_wait_tiers;
create policy app_owner_all on wishlist_wait_tiers for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Category minimum waits
---------------------------------------------------------------------------
create table if not exists wishlist_category_waits (
  user_id        uuid not null references wishlist_settings(user_id) on delete cascade,
  category_id    uuid not null references categories(id) on delete cascade,
  min_wait_hours integer not null check (min_wait_hours between 1 and 8760),
  source         text not null default 'manual' check (source in ('manual','regret_suggestion')),
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  primary key (user_id, category_id)
);
comment on table wishlist_category_waits is
  'Think Twice category overrides: items in the category wait at least min_wait_hours. regret_suggestion = added by tapping "Make waits longer" (never applied automatically).';
create index if not exists wishlist_category_waits_category_idx on wishlist_category_waits (category_id);

drop trigger if exists touch_updated_at on wishlist_category_waits;
create trigger touch_updated_at before update on wishlist_category_waits for each row execute function montra.touch_updated_at();

alter table wishlist_category_waits enable row level security;
drop policy if exists worker_all on wishlist_category_waits;
create policy worker_all on wishlist_category_waits for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on wishlist_category_waits;
create policy app_owner_all on wishlist_category_waits for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 4. Items
---------------------------------------------------------------------------
create table if not exists wishlist_items (
  id                       uuid primary key default gen_random_uuid(),
  user_id                  uuid not null references users(id) on delete cascade,
  name                     text not null check (char_length(name) between 1 and 120),
  price_minor              bigint not null check (price_minor > 0 and price_minor <= 1000000000000000),
  added_price_minor        bigint not null check (added_price_minor > 0 and added_price_minor <= 1000000000000000),
  currency                 text not null references currencies(code),
  link_url                 text check (link_url ~ '^https://[^\s]+$' and char_length(link_url) <= 2048),
  merchant_name            text check (char_length(merchant_name) between 1 and 120),
  category_id              uuid references categories(id) on delete set null,
  reason                   text check (char_length(reason) <= 1000),
  photo_file_id            uuid references files(id) on delete set null,
  status                   text not null default 'waiting'
                             check (status in ('waiting','ready_to_decide','bought','skipped','reviewed','removed')),
  impulse                  boolean not null default false,
  rule_wait_hours          integer check (rule_wait_hours between 1 and 8760),
  wait_hours               integer not null check (wait_hours between 1 and 8760),
  wait_source              text not null check (wait_source in ('rule','longer_than_rule','shorter_than_rule','chosen_no_rate')),
  rule_basis               jsonb not null default '{}'::jsonb,
  added_at                 timestamptz not null default now(),
  wait_ends_at             timestamptz not null,
  ready_notified_at        timestamptz,
  decided_at               timestamptz,
  decision_price_minor     bigint check (decision_price_minor > 0),
  kept_minor               bigint check (kept_minor > 0),
  bought_at                timestamptz,
  linked_transaction_id    uuid references transactions(id) on delete set null,
  planned_goal_id          uuid references goals(id) on delete set null,
  planned_contribution_id  uuid references goal_contributions(id) on delete set null,
  regret_check_days        smallint check (regret_check_days in (7, 30, 90)),
  regret_due_on            date,
  regret_notified_at       timestamptz,
  review_answer            text check (review_answer in ('worth_it','meh','regret')),
  review_note              text check (char_length(review_note) <= 500),
  reviewed_at              timestamptz,
  owned_item_id            uuid,
  removed_at               timestamptz,
  version                  integer not null default 1,
  created_at               timestamptz not null default now(),
  updated_at               timestamptz not null default now(),
  constraint wishlist_items_kept_only_when_skipped check ((status = 'skipped') = (kept_minor is not null)),
  constraint wishlist_items_bought_state check ((status in ('bought','reviewed')) = (bought_at is not null)),
  constraint wishlist_items_review_state check ((status = 'reviewed') = (review_answer is not null)),
  constraint wishlist_items_removed_state check ((status = 'removed') = (removed_at is not null)),
  constraint wishlist_items_owned_only_bought check (owned_item_id is null or status in ('bought','reviewed'))
);
comment on table wishlist_items is
  'Think Twice wishlist items (private). kept_minor is the price at the skip decision (Kept, per currency); it is cleared when the item is reopened.';
comment on column wishlist_items.rule_basis is
  'How the rule wait was chosen: tier minimum and settings currency, category override, and the disclosed FX rate (rate, source, as_of) when the item currency differs.';
comment on column wishlist_items.owned_item_id is
  'Link point for Things I Own (feature 5): the owned item tracking this purchase. No foreign key until that table exists.';
create unique index if not exists wishlist_items_id_user_key on wishlist_items (id, user_id);
create index if not exists wishlist_items_user_status_idx on wishlist_items (user_id, status, wait_ends_at);
create index if not exists wishlist_items_user_decided_idx on wishlist_items (user_id, decided_at desc) where decided_at is not null;
create index if not exists wishlist_items_waiting_due_idx on wishlist_items (wait_ends_at) where status = 'waiting';
create index if not exists wishlist_items_regret_due_idx on wishlist_items (regret_due_on) where status = 'bought' and regret_notified_at is null;
create unique index if not exists wishlist_items_linked_tx_key on wishlist_items (linked_transaction_id) where linked_transaction_id is not null;
create index if not exists wishlist_items_category_idx on wishlist_items (category_id) where category_id is not null;
create index if not exists wishlist_items_photo_idx on wishlist_items (photo_file_id) where photo_file_id is not null;
create index if not exists wishlist_items_goal_idx on wishlist_items (planned_goal_id) where planned_goal_id is not null;
create index if not exists wishlist_items_contribution_idx on wishlist_items (planned_contribution_id) where planned_contribution_id is not null;

drop trigger if exists touch_updated_at on wishlist_items;
create trigger touch_updated_at before update on wishlist_items for each row execute function montra.touch_updated_at();

alter table wishlist_items enable row level security;
drop policy if exists worker_all on wishlist_items;
create policy worker_all on wishlist_items for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on wishlist_items;
create policy app_owner_read on wishlist_items for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on wishlist_items;
create policy app_owner_insert on wishlist_items for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on wishlist_items;
create policy app_owner_update on wishlist_items for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- History is kept: items are marked removed, never deleted by the API.
revoke delete on wishlist_items from montra_app;

---------------------------------------------------------------------------
-- 5. Price history
---------------------------------------------------------------------------
create table if not exists wishlist_price_points (
  id          uuid primary key default gen_random_uuid(),
  item_id     uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  price_minor bigint not null check (price_minor > 0 and price_minor <= 1000000000000000),
  currency    text not null references currencies(code),
  source      text not null check (source in ('added','updated')),
  recorded_at timestamptz not null default now(),
  constraint wishlist_price_points_item_fk foreign key (item_id, user_id) references wishlist_items (id, user_id) on delete cascade
);
comment on table wishlist_price_points is 'Think Twice price history: the price when added and every update while waiting, with dates.';
create index if not exists wishlist_price_points_item_idx on wishlist_price_points (item_id, recorded_at);
create index if not exists wishlist_price_points_user_idx on wishlist_price_points (user_id);

alter table wishlist_price_points enable row level security;
drop policy if exists worker_all on wishlist_price_points;
create policy worker_all on wishlist_price_points for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on wishlist_price_points;
create policy app_owner_read on wishlist_price_points for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on wishlist_price_points;
create policy app_owner_insert on wishlist_price_points for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on wishlist_price_points from montra_app;

---------------------------------------------------------------------------
-- 6. Accountability buddy
---------------------------------------------------------------------------
create table if not exists wishlist_buddy_requests (
  id             uuid primary key default gen_random_uuid(),
  item_id        uuid not null,
  owner_user_id  uuid not null references users(id) on delete cascade,
  buddy_user_id  uuid not null references users(id) on delete cascade,
  share_reason   boolean not null default false,
  status         text not null default 'pending' check (status in ('pending','answered','withdrawn')),
  answer         text check (answer in ('yes','no')),
  comment        text check (char_length(comment) <= 280),
  asked_at       timestamptz not null default now(),
  answered_at    timestamptz,
  withdrawn_at   timestamptz,
  version        integer not null default 1,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint wishlist_buddy_requests_item_fk foreign key (item_id, owner_user_id) references wishlist_items (id, user_id) on delete cascade,
  constraint wishlist_buddy_requests_distinct check (owner_user_id <> buddy_user_id),
  constraint wishlist_buddy_requests_answer_state check ((status = 'answered') = (answer is not null and answered_at is not null)),
  constraint wishlist_buddy_requests_withdrawn_state check ((status = 'withdrawn') = (withdrawn_at is not null))
);
comment on table wishlist_buddy_requests is
  'Think Twice accountability buddy: one open request per item. The buddy sees only this request and the shared fields of its item (montra.wishlist_shared_item); the answer is visible to the owner.';
create unique index if not exists wishlist_buddy_requests_open_key on wishlist_buddy_requests (item_id) where status <> 'withdrawn';
create index if not exists wishlist_buddy_requests_buddy_idx on wishlist_buddy_requests (buddy_user_id, asked_at desc) where status <> 'withdrawn';
create index if not exists wishlist_buddy_requests_owner_idx on wishlist_buddy_requests (owner_user_id);

drop trigger if exists touch_updated_at on wishlist_buddy_requests;
create trigger touch_updated_at before update on wishlist_buddy_requests for each row execute function montra.touch_updated_at();

-- The buddy may change only the answer of an open request: every other
-- column is the owner's.
create or replace function montra.wishlist_buddy_guard() returns trigger
language plpgsql as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null or me = old.owner_user_id then
    return new;
  end if;
  if me <> old.buddy_user_id or old.status = 'withdrawn'
     or new.item_id is distinct from old.item_id or new.owner_user_id is distinct from old.owner_user_id
     or new.buddy_user_id is distinct from old.buddy_user_id or new.share_reason is distinct from old.share_reason
     or new.asked_at is distinct from old.asked_at or new.withdrawn_at is distinct from old.withdrawn_at
     or new.created_at is distinct from old.created_at or new.status not in ('answered') then
    raise exception 'a buddy can only answer an open request' using errcode = '42501';
  end if;
  return new;
end $$;
revoke all on function montra.wishlist_buddy_guard() from public;

drop trigger if exists wishlist_buddy_guard on wishlist_buddy_requests;
create trigger wishlist_buddy_guard before update on wishlist_buddy_requests for each row execute function montra.wishlist_buddy_guard();

alter table wishlist_buddy_requests enable row level security;
drop policy if exists worker_all on wishlist_buddy_requests;
create policy worker_all on wishlist_buddy_requests for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on wishlist_buddy_requests;
create policy app_owner_read on wishlist_buddy_requests for select to montra_app using (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_insert on wishlist_buddy_requests;
create policy app_owner_insert on wishlist_buddy_requests for insert to montra_app with check (owner_user_id = montra.current_user_id());
drop policy if exists app_owner_update on wishlist_buddy_requests;
create policy app_owner_update on wishlist_buddy_requests for update to montra_app
  using (owner_user_id = montra.current_user_id()) with check (owner_user_id = montra.current_user_id());
drop policy if exists app_buddy_read on wishlist_buddy_requests;
create policy app_buddy_read on wishlist_buddy_requests for select to montra_app
  using (buddy_user_id = montra.current_user_id() and status <> 'withdrawn');
drop policy if exists app_buddy_answer on wishlist_buddy_requests;
create policy app_buddy_answer on wishlist_buddy_requests for update to montra_app
  using (buddy_user_id = montra.current_user_id() and status <> 'withdrawn')
  with check (buddy_user_id = montra.current_user_id() and status = 'answered');
revoke delete on wishlist_buddy_requests from montra_app;

-- The narrow path for the buddy: the shared fields of the one item behind
-- an open request addressed to the caller (nothing else: no status,
-- decision, category, photo, price history or other items). The "why" is
-- included only when the owner chose to share it.
create or replace function montra.wishlist_shared_item(p_request uuid)
returns table (item_name text, price_minor bigint, currency text, reason text, link_url text)
language sql stable security definer set search_path = montra, pg_temp as $$
  select i.name, i.price_minor, i.currency, case when r.share_reason then i.reason end, i.link_url
  from montra.wishlist_buddy_requests r
  join montra.wishlist_items i on i.id = r.item_id and i.user_id = r.owner_user_id
  where r.id = p_request and r.status <> 'withdrawn'
    and r.buddy_user_id = montra.current_user_id()
    and not montra.is_blocked_between(r.owner_user_id, r.buddy_user_id)
$$;
revoke all on function montra.wishlist_shared_item(uuid) from public;
grant execute on function montra.wishlist_shared_item(uuid) to montra_app;
