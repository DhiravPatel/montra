-- Shopping Lists (docs/WAVE4_FEATURES.md §4, docs/FEATURES.md §3.52,
-- ADR-072): plan a shop, see roughly what it will cost from the Price
-- Book, tick things off alone or with others, and finish with the purchase
-- recorded once. A list never changes a balance.
--
-- 1. shopping_lists: a name, optional store, planned date, currency, an
--    optional linked budget and category, the state (open, shopping, done,
--    archived), the "usuals" flag, the group it is shared with, where it
--    was copied from, and the purchase link (the recorder's transaction or
--    the group expense). A trigger keeps everyone but the owner away from
--    the list's own settings and its sharing.
-- 2. shopping_list_members: friends the owner added one by one. A row
--    grants access only while the two are still friends and neither has
--    blocked the other; unfriending or blocking deletes it (triggers on
--    user_connections and user_blocks), so access never comes back
--    silently.
-- 3. shopping_list_items: name, quantity and unit, note, an optional link
--    to a Price Book product of the person who linked it, the typed
--    estimate, the stored "last price" estimate (computed by the Price
--    Book's unit and pack rules when its owner reads or changes the list),
--    the tick (who and when, with a name label that is kept), and the
--    price paid at finish with the price point it created. Every item
--    carries a version; ticks are small idempotent updates of one row.
-- 4. shopping_list_change_notices: when a person was last told that a
--    shared list changed (at most once per list and person in 30 minutes).
-- 5. Shared check constraints are extended in place: notifications
--    categories 'shopping' and 'shopping_changes'; price_book_points.source
--    'shopping_list'.
--
-- RLS: the owner, the friends added (still connected, not blocked) and the
-- current members of the group the list is shared with (while the owner is
-- still in that group, not blocked) read and change a list and its items;
-- everyone else reads nothing (the API answers 404). Only the owner changes
-- the list's settings, members and group, and only the owner deletes it.
-- Deleted with the owner's account and included in the data export (a
-- member's export lists it under "shared with me").
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 5. Extend shared check constraints in place
---------------------------------------------------------------------------
-- Appends a value to a "col = any (array[...])" check constraint, keeping
-- whatever values earlier migrations (or concurrent features) added.
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'shopping'),
    ('montra.notifications', 'notifications_category_check', 'shopping_changes'),
    ('montra.price_book_points', 'price_book_points_source_check', 'shopping_list')) as v(tbl, con, val)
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
-- 1. Lists
---------------------------------------------------------------------------
create table if not exists shopping_lists (
  id                     uuid primary key default gen_random_uuid(),
  owner_user_id          uuid not null references users(id) on delete cascade,
  name                   text not null check (char_length(name) between 1 and 120),
  store_name             text check (char_length(store_name) between 1 and 120),
  planned_on             date,
  currency               text not null references currencies(code),
  budget_id              uuid references budgets(id) on delete set null,
  category_id            uuid references categories(id) on delete set null,
  status                 text not null default 'open' check (status in ('open','shopping','done','archived')),
  status_before_archive  text check (status_before_archive in ('open','shopping','done')),
  is_usuals              boolean not null default false,
  group_id               uuid references groups(id) on delete set null,
  source_list_id         uuid references shopping_lists(id) on delete set null,
  source_kind            text check (source_kind in ('duplicate','usuals','carry_over')),
  carried_to_list_id     uuid references shopping_lists(id) on delete set null,
  done_at                timestamptz,
  done_by                uuid references users(id) on delete set null,
  done_by_name           text check (char_length(done_by_name) <= 80),
  transaction_id         uuid references transactions(id) on delete set null,
  group_expense_id       uuid references group_expenses(id) on delete set null,
  archived_at            timestamptz,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint shopping_lists_one_purchase check (transaction_id is null or group_expense_id is null),
  constraint shopping_lists_purchase_when_done check (done_at is not null or (transaction_id is null and group_expense_id is null)),
  constraint shopping_lists_done check (status <> 'done' or done_at is not null),
  constraint shopping_lists_not_done check (status not in ('open','shopping') or done_at is null),
  constraint shopping_lists_archived check ((status = 'archived') = (archived_at is not null)
    and (status = 'archived') = (status_before_archive is not null))
);
comment on table shopping_lists is
  'Shopping Lists: a plan for one shop with an estimated total. It never changes a balance; "Record the purchase" links the transaction (or group expense) the person recorded. Shared with friends (shopping_list_members) or one group (group_id, live membership).';
comment on column shopping_lists.transaction_id is
  'The personal expense recorded for this shop by done_by. Shown only to that person.';
comment on column shopping_lists.done_by_name is
  'Name label of who finished the list, kept when they later lose access.';
create index if not exists shopping_lists_owner_idx on shopping_lists (owner_user_id, status);
create index if not exists shopping_lists_group_idx on shopping_lists (group_id) where group_id is not null;
create index if not exists shopping_lists_budget_idx on shopping_lists (budget_id) where budget_id is not null;
create index if not exists shopping_lists_category_idx on shopping_lists (category_id) where category_id is not null;
create index if not exists shopping_lists_source_idx on shopping_lists (source_list_id) where source_list_id is not null;
create index if not exists shopping_lists_carried_idx on shopping_lists (carried_to_list_id) where carried_to_list_id is not null;
create index if not exists shopping_lists_done_by_idx on shopping_lists (done_by) where done_by is not null;
-- One purchase per list, and one list per purchase: a retry can never link twice.
create unique index if not exists shopping_lists_transaction_key on shopping_lists (transaction_id) where transaction_id is not null;
create unique index if not exists shopping_lists_group_expense_key on shopping_lists (group_expense_id) where group_expense_id is not null;

drop trigger if exists touch_updated_at on shopping_lists;
create trigger touch_updated_at before update on shopping_lists for each row execute function montra.touch_updated_at();

---------------------------------------------------------------------------
-- 2. Members (friends added one by one)
---------------------------------------------------------------------------
create table if not exists shopping_list_members (
  list_id     uuid not null references shopping_lists(id) on delete cascade,
  user_id     uuid not null references users(id) on delete cascade,
  added_by    uuid references users(id) on delete set null,
  created_at  timestamptz not null default now(),
  primary key (list_id, user_id)
);
comment on table shopping_list_members is
  'Friends a shopping list is shared with. A row grants access only while the member and the owner are still friends and neither blocked the other; unfriending or blocking deletes it.';
create index if not exists shopping_list_members_user_idx on shopping_list_members (user_id);
create index if not exists shopping_list_members_added_by_idx on shopping_list_members (added_by) where added_by is not null;

---------------------------------------------------------------------------
-- Access helpers (SECURITY DEFINER avoids recursive RLS evaluation)
---------------------------------------------------------------------------
-- Whether p_user may open the list right now: its owner; a friend who was
-- added and is still a friend; or a current member of the group it is
-- shared with while the owner is still in that group. Never while the
-- owner and the person have blocked each other.
create or replace function montra.shopping_list_access(p_list uuid, p_user uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select p_user is not null and exists (
    select 1 from montra.shopping_lists l
    where l.id = p_list
      and (l.owner_user_id = p_user
           or (not montra.is_blocked_between(l.owner_user_id, p_user)
               and (exists (select 1 from montra.shopping_list_members m
                            where m.list_id = l.id and m.user_id = p_user
                              and montra.are_connected(l.owner_user_id, p_user))
                    or (l.group_id is not null
                        and exists (select 1 from montra.group_members g
                                    where g.group_id = l.group_id and g.user_id = p_user and g.status = 'active')
                        and exists (select 1 from montra.group_members g
                                    where g.group_id = l.group_id and g.user_id = l.owner_user_id and g.status = 'active'))))))
$$;
revoke all on function montra.shopping_list_access(uuid, uuid) from public;
grant execute on function montra.shopping_list_access(uuid, uuid) to montra_app, montra_worker;

create or replace function montra.can_access_shopping_list(p_list uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.shopping_list_access(p_list, montra.current_user_id())
$$;
revoke all on function montra.can_access_shopping_list(uuid) from public;
grant execute on function montra.can_access_shopping_list(uuid) to montra_app, montra_worker;

create or replace function montra.owns_shopping_list(p_list uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.shopping_lists l where l.id = p_list and l.owner_user_id = montra.current_user_id())
$$;
revoke all on function montra.owns_shopping_list(uuid) from public;
grant execute on function montra.owns_shopping_list(uuid) to montra_app, montra_worker;

-- Everyone who can open the list right now, with the name to show and how
-- they have access (owner, friend or group). Answers nothing to a caller
-- who cannot open the list. People on a shared list see each other's names
-- even when they are not friends with each other.
create or replace function montra.shopping_list_people(p_list uuid)
returns table (user_id uuid, display_name text, role text)
language sql stable security definer set search_path = montra, pg_temp as $$
  with l as (
    select * from montra.shopping_lists x
    where x.id = p_list and (montra.current_user_id() is null or montra.shopping_list_access(p_list, montra.current_user_id()))
  ), people as (
    select l.owner_user_id as user_id, 'owner'::text as role, 0 as ord from l
    union all
    select m.user_id, 'friend', 1 from l join montra.shopping_list_members m on m.list_id = l.id
    union all
    select g.user_id, 'group', 2 from l join montra.group_members g on g.group_id = l.group_id and g.status = 'active'
  )
  select distinct on (p.user_id) p.user_id, coalesce(pr.display_name, ''), p.role
  from people p left join montra.profiles pr on pr.user_id = p.user_id
  where montra.shopping_list_access(p_list, p.user_id)
  order by p.user_id, p.ord
$$;
revoke all on function montra.shopping_list_people(uuid) from public;
grant execute on function montra.shopping_list_people(uuid) to montra_app, montra_worker;

-- The lists the current user can open through a friend share or a group
-- (not their own): the candidates of "shared with me". RLS still decides
-- row by row; this keeps the lookup on indexes.
create or replace function montra.shopping_lists_shared_with(p_user uuid) returns setof uuid
language sql stable security definer set search_path = montra, pg_temp as $$
  select c.id from (
    select m.list_id as id from montra.shopping_list_members m where m.user_id = p_user
    union
    select l.id from montra.group_members g join montra.shopping_lists l on l.group_id = g.group_id
    where g.user_id = p_user and g.status = 'active' and l.owner_user_id <> p_user
  ) c
  where p_user is not null and (montra.current_user_id() is null or montra.current_user_id() = p_user)
    and montra.shopping_list_access(c.id, p_user)
$$;
revoke all on function montra.shopping_lists_shared_with(uuid) from public;
grant execute on function montra.shopping_lists_shared_with(uuid) to montra_app, montra_worker;

-- Only the owner changes a list's settings, its group and its owner
-- columns. Other people who can open it move it between open and shopping,
-- finish it (the purchase link) and carry unticked items over.
create or replace function montra.shopping_list_guard() returns trigger
language plpgsql as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null then
    return new;
  end if;
  if new.owner_user_id is distinct from old.owner_user_id or new.created_at is distinct from old.created_at then
    raise exception 'a shopping list keeps its owner' using errcode = '42501';
  end if;
  if me = old.owner_user_id then
    if new.group_id is not null and new.group_id is distinct from old.group_id and not montra.is_group_member(new.group_id) then
      raise exception 'share a list only with a group you are in' using errcode = '42501';
    end if;
    return new;
  end if;
  if new.name is distinct from old.name
     or new.store_name is distinct from old.store_name
     or new.planned_on is distinct from old.planned_on
     or new.currency is distinct from old.currency
     or new.budget_id is distinct from old.budget_id
     or new.category_id is distinct from old.category_id
     or new.is_usuals is distinct from old.is_usuals
     or new.group_id is distinct from old.group_id
     or new.source_list_id is distinct from old.source_list_id
     or new.source_kind is distinct from old.source_kind
     or new.archived_at is distinct from old.archived_at
     or new.status_before_archive is distinct from old.status_before_archive
     or new.status = 'archived' or old.status = 'archived' then
    raise exception 'only the owner changes a shopping list''s settings and sharing' using errcode = '42501';
  end if;
  return new;
end $$;
revoke all on function montra.shopping_list_guard() from public;

drop trigger if exists shopping_list_guard on shopping_lists;
create trigger shopping_list_guard before update on shopping_lists for each row execute function montra.shopping_list_guard();

alter table shopping_lists enable row level security;
drop policy if exists worker_all on shopping_lists;
create policy worker_all on shopping_lists for all to montra_worker using (true) with check (true);
-- The owner column is checked first so an INSERT … RETURNING sees its own row.
drop policy if exists app_member_read on shopping_lists;
create policy app_member_read on shopping_lists for select to montra_app
  using (owner_user_id = montra.current_user_id() or montra.can_access_shopping_list(id));
drop policy if exists app_owner_insert on shopping_lists;
create policy app_owner_insert on shopping_lists for insert to montra_app
  with check (owner_user_id = montra.current_user_id() and status = 'open' and done_at is null
              and (group_id is null or montra.is_group_member(group_id)));
drop policy if exists app_member_update on shopping_lists;
create policy app_member_update on shopping_lists for update to montra_app
  using (owner_user_id = montra.current_user_id() or montra.can_access_shopping_list(id))
  with check (owner_user_id = montra.current_user_id() or montra.can_access_shopping_list(id));
drop policy if exists app_owner_delete on shopping_lists;
create policy app_owner_delete on shopping_lists for delete to montra_app using (owner_user_id = montra.current_user_id());

alter table shopping_list_members enable row level security;
drop policy if exists worker_all on shopping_list_members;
create policy worker_all on shopping_list_members for all to montra_worker using (true) with check (true);
drop policy if exists app_member_read on shopping_list_members;
create policy app_member_read on shopping_list_members for select to montra_app
  using (user_id = montra.current_user_id() or montra.can_access_shopping_list(list_id));
-- Only the owner adds people, only friends, never while blocked.
drop policy if exists app_owner_insert on shopping_list_members;
create policy app_owner_insert on shopping_list_members for insert to montra_app
  with check (montra.owns_shopping_list(list_id) and added_by = montra.current_user_id() and user_id <> montra.current_user_id()
              and montra.are_connected(montra.current_user_id(), user_id)
              and not montra.is_blocked_between(montra.current_user_id(), user_id));
-- The owner removes a member; a member leaves.
drop policy if exists app_member_delete on shopping_list_members;
create policy app_member_delete on shopping_list_members for delete to montra_app
  using (montra.owns_shopping_list(list_id) or user_id = montra.current_user_id());
revoke update on shopping_list_members from montra_app;

-- Unfriending or blocking ends a friend share at once, in both directions,
-- and for good: becoming friends again does not bring the access back.
create or replace function montra.shopping_drop_members_between(p_a uuid, p_b uuid) returns void
language sql volatile security definer set search_path = montra, pg_temp as $$
  delete from montra.shopping_list_members m using montra.shopping_lists l
  where l.id = m.list_id
    and ((l.owner_user_id = p_a and m.user_id = p_b) or (l.owner_user_id = p_b and m.user_id = p_a))
$$;
revoke all on function montra.shopping_drop_members_between(uuid, uuid) from public;

create or replace function montra.shopping_on_unfriend() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  perform montra.shopping_drop_members_between(old.user_id, old.friend_id);
  return old;
end $$;
revoke all on function montra.shopping_on_unfriend() from public;

create or replace function montra.shopping_on_block() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  perform montra.shopping_drop_members_between(new.blocker_id, new.blocked_id);
  return new;
end $$;
revoke all on function montra.shopping_on_block() from public;

drop trigger if exists shopping_unfriend on user_connections;
create trigger shopping_unfriend after delete on user_connections for each row execute function montra.shopping_on_unfriend();
drop trigger if exists shopping_block on user_blocks;
create trigger shopping_block after insert on user_blocks for each row execute function montra.shopping_on_block();

---------------------------------------------------------------------------
-- 3. Items
---------------------------------------------------------------------------
create table if not exists shopping_list_items (
  id                     uuid primary key default gen_random_uuid(),
  list_id                uuid not null references shopping_lists(id) on delete cascade,
  name                   text not null check (char_length(name) between 1 and 120),
  quantity               numeric(13,3) not null default 1 check (quantity > 0 and quantity <= 1000000000),
  unit                   text check (unit in ('kg','g','L','ml','piece','pack','km','hour','visit','month')),
  note                   text check (char_length(note) <= 300),
  product_id             uuid,
  product_owner_user_id  uuid,
  estimate_minor         bigint check (estimate_minor >= 0 and estimate_minor <= 1000000000000000),
  auto_estimate_minor    bigint check (auto_estimate_minor >= 0 and auto_estimate_minor <= 1000000000000000),
  auto_price_on          date,
  auto_detail            jsonb,
  auto_reason            text check (auto_reason in ('no_price','other_currency','unit_mismatch')),
  ticked_at              timestamptz,
  ticked_by              uuid references users(id) on delete set null,
  ticked_by_name         text check (char_length(ticked_by_name) <= 80),
  added_by               uuid references users(id) on delete set null,
  added_by_name          text check (char_length(added_by_name) <= 80),
  paid_minor             bigint check (paid_minor > 0 and paid_minor <= 1000000000000000),
  price_point_id         uuid references price_book_points(id) on delete set null,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint shopping_list_items_product_fk foreign key (product_id, product_owner_user_id)
    references price_book_products (id, user_id) on delete set null,
  constraint shopping_list_items_product_pair check ((product_id is null) = (product_owner_user_id is null)),
  constraint shopping_list_items_auto check (auto_estimate_minor is null or (auto_price_on is not null and auto_reason is null)),
  constraint shopping_list_items_tick check (ticked_at is not null or (ticked_by is null and ticked_by_name is null))
);
comment on table shopping_list_items is
  'Shopping list items. estimate_minor is the estimate the person typed; auto_estimate_minor is "estimate, last price": the latest bought price point of the linked Price Book product in the list''s currency, per unit × quantity by the Price Book''s unit and pack rules, dated auto_price_on (auto_detail holds the per-unit price and units used; auto_reason says why there is none). The typed estimate wins. Never sent to a budget.';
comment on column shopping_list_items.product_owner_user_id is
  'Whose Price Book the product belongs to: the person who linked it. Only they see the product; everyone on the list sees the estimate.';
comment on column shopping_list_items.ticked_by_name is
  'Name label of who ticked the item, kept when they later lose access to the list.';
create index if not exists shopping_list_items_list_idx on shopping_list_items (list_id, created_at, id);
create index if not exists shopping_list_items_product_idx on shopping_list_items (product_id, product_owner_user_id) where product_id is not null;
create index if not exists shopping_list_items_ticked_by_idx on shopping_list_items (ticked_by) where ticked_by is not null;
create index if not exists shopping_list_items_added_by_idx on shopping_list_items (added_by) where added_by is not null;
create index if not exists shopping_list_items_point_idx on shopping_list_items (price_point_id) where price_point_id is not null;

drop trigger if exists touch_updated_at on shopping_list_items;
create trigger touch_updated_at before update on shopping_list_items for each row execute function montra.touch_updated_at();

-- A person links only their own Price Book products, and a tick always
-- carries the ticker's own ID.
create or replace function montra.shopping_item_guard() returns trigger
language plpgsql as $$
declare
  me uuid := montra.current_user_id();
begin
  if me is null then
    return new;
  end if;
  if new.product_id is not null and new.product_owner_user_id is distinct from me
     and (tg_op = 'INSERT' or new.product_id is distinct from old.product_id
          or new.product_owner_user_id is distinct from old.product_owner_user_id) then
    raise exception 'link only your own Price Book products' using errcode = '42501';
  end if;
  if new.ticked_at is not null and new.ticked_by is distinct from me
     and (tg_op = 'INSERT' or old.ticked_at is null or new.ticked_by is distinct from old.ticked_by) then
    raise exception 'a tick carries the ticker''s own ID' using errcode = '42501';
  end if;
  if tg_op = 'UPDATE' and new.list_id is distinct from old.list_id then
    raise exception 'an item stays on its list' using errcode = '42501';
  end if;
  return new;
end $$;
revoke all on function montra.shopping_item_guard() from public;

drop trigger if exists shopping_item_guard on shopping_list_items;
create trigger shopping_item_guard before insert or update on shopping_list_items for each row execute function montra.shopping_item_guard();

alter table shopping_list_items enable row level security;
drop policy if exists worker_all on shopping_list_items;
create policy worker_all on shopping_list_items for all to montra_worker using (true) with check (true);
drop policy if exists app_member_all on shopping_list_items;
create policy app_member_all on shopping_list_items for all to montra_app
  using (montra.can_access_shopping_list(list_id)) with check (montra.can_access_shopping_list(list_id));

---------------------------------------------------------------------------
-- 4. "A shared list changed" notices
---------------------------------------------------------------------------
create table if not exists shopping_list_change_notices (
  list_id      uuid not null references shopping_lists(id) on delete cascade,
  user_id      uuid not null references users(id) on delete cascade,
  notified_at  timestamptz not null default now(),
  primary key (list_id, user_id)
);
comment on table shopping_list_change_notices is
  'When a person was last told "A shared list changed" for a list: at most one notification per list and person in 30 minutes. Written by the worker.';
create index if not exists shopping_list_change_notices_user_idx on shopping_list_change_notices (user_id);

alter table shopping_list_change_notices enable row level security;
drop policy if exists worker_all on shopping_list_change_notices;
create policy worker_all on shopping_list_change_notices for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on shopping_list_change_notices;
create policy app_owner_read on shopping_list_change_notices for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on shopping_list_change_notices from montra_app;

-- Whether a change by the current user should tell anyone: someone else
-- can open the list and has not been told in the last 30 minutes. Keeps
-- the outbox quiet while a list is ticked item after item.
create or replace function montra.shopping_change_notice_due(p_list uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and montra.shopping_list_access(p_list, montra.current_user_id()) and exists (
    select 1 from montra.shopping_list_people(p_list) p
    where p.user_id <> montra.current_user_id()
      and not exists (select 1 from montra.shopping_list_change_notices n
                      where n.list_id = p_list and n.user_id = p.user_id and n.notified_at > now() - interval '30 minutes'))
$$;
revoke all on function montra.shopping_change_notice_due(uuid) from public;
grant execute on function montra.shopping_change_notice_due(uuid) to montra_app, montra_worker;
