-- Wave 2 fixes across Cash Drawer, Lend & Borrow, Think Twice, Kitty, the
-- Gift Register and Things I Own (docs/FEATURES.md §3.33-§3.38).
--
-- 1. Saved searches: search_history.scope gains every section search can
--    remember that the earlier migrations missed (wishlist_items, ious,
--    gift_families, gift_events; owned_items was added by 000047). The
--    constraint is extended in place, keeping whatever values other
--    migrations added.
-- 2. Things I Own -> Gift Register: an item that ends its life as
--    given_away can be recorded as a gift given. The link points now have
--    foreign keys both ways: owned_item_disposals.gift_id -> gifts and
--    gifts.owned_item_id -> owned_items (both "on delete set null": deleting
--    the gift or the item keeps the other record). One gift per item and one
--    item per gift.
-- 3. Kitty holder replacement: when the holder deleted their account, a
--    group admin asks another member to take over (kitty_handovers.
--    replacement, requested_by). The new holder accepts as with any
--    handover; nothing can be received from a deleted holder, so the cash on
--    hand is recorded as a discrepancy attributed to them (received 0).
-- 4. montra.leave_gift_register() is dropped: nothing calls it (the API
--    removes a co-editor itself) and calling it would hit the
--    gift_register_guard trigger.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Search scopes
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.search_history', 'search_history_scope_check', 'wishlist_items'),
    ('montra.search_history', 'search_history_scope_check', 'ious'),
    ('montra.search_history', 'search_history_scope_check', 'gift_families'),
    ('montra.search_history', 'search_history_scope_check', 'gift_events'),
    ('montra.search_history', 'search_history_scope_check', 'owned_items')) as v(tbl, con, val)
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
-- 2. Things I Own <-> Gift Register
---------------------------------------------------------------------------
-- Links written before the foreign keys existed must point at a record of
-- the same person; anything else is cleared.
update gifts g set owned_item_id = null
where owned_item_id is not null and not exists (
  select 1 from owned_items o join gift_registers r on r.owner_user_id = o.user_id
  where o.id = g.owned_item_id and r.id = g.register_id);
update owned_item_disposals d set gift_id = null
where gift_id is not null and not exists (
  select 1 from gifts g join gift_registers r on r.id = g.register_id
  where g.id = d.gift_id and r.owner_user_id = d.user_id);

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'gifts_owned_item_fkey') then
    alter table montra.gifts add constraint gifts_owned_item_fkey foreign key (owned_item_id)
      references montra.owned_items(id) on delete set null;
  end if;
  if not exists (select 1 from pg_constraint where conname = 'owned_item_disposals_gift_fkey') then
    alter table montra.owned_item_disposals add constraint owned_item_disposals_gift_fkey foreign key (gift_id)
      references montra.gifts(id) on delete set null;
  end if;
  if not exists (select 1 from pg_constraint where conname = 'owned_item_disposals_gift_kind') then
    alter table montra.owned_item_disposals add constraint owned_item_disposals_gift_kind
      check (gift_id is null or kind = 'given_away');
  end if;
end $$;
create unique index if not exists gifts_owned_item_key on gifts (owned_item_id) where owned_item_id is not null;
drop index if exists gifts_owned_item_idx;
create unique index if not exists owned_item_disposals_gift_key on owned_item_disposals (gift_id) where gift_id is not null;
comment on column gifts.owned_item_id is
  'Things I Own: the owned item given away that this gift records (owned_item_disposals.gift_id points back). Set null when the item is deleted.';
comment on column owned_item_disposals.gift_id is
  'Gift Register: the gift given recording this item (given_away only; gifts.owned_item_id points back). Set null when the gift is deleted.';
comment on table owned_item_disposals is
  'Things I Own end of life. sold: sale price (reduces the cost of ownership), buyer label and optional income transaction. given_away: optionally recorded as a gift given in the Gift Register (gift_id). item_loan_id: ended through Lend & Borrow.';

---------------------------------------------------------------------------
-- 3. Kitty holder replacement
---------------------------------------------------------------------------
alter table kitty_handovers add column if not exists replacement boolean not null default false;
alter table kitty_handovers add column if not exists requested_by uuid references users(id) on delete set null;
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'kitty_handovers_replacement_received') then
    alter table montra.kitty_handovers add constraint kitty_handovers_replacement_received
      check (not replacement or status <> 'accepted' or received_minor = 0);
  end if;
end $$;
comment on column kitty_handovers.replacement is
  'A group admin replaced a holder who deleted their account. On accept nothing is received (0): the cash on hand becomes a discrepancy attributed to the deleted holder, under the kitty''s unexplained-difference rule.';
comment on column kitty_handovers.requested_by is
  'Who asked: the outgoing holder, or for a replacement the group admin.';
comment on table kitty_handovers is
  'Holder handovers: the new holder accepts and confirms the amount received; any difference is a discrepancy attributed to the outgoing holder. A replacement (holder deleted their account) is asked by a group admin.';

---------------------------------------------------------------------------
-- 4. Unused Gift Register function
---------------------------------------------------------------------------
drop function if exists montra.leave_gift_register(uuid);
