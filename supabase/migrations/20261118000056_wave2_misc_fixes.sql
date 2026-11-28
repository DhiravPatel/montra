-- Wave 2 fixes: Think Twice (docs/FEATURES.md §3.34, ADR-067).
--
-- 1. Sharing the decision with the buddy (docs/PENDING_FEATURE.md §4.6:
--    "unless the owner chooses to share it"):
--    wishlist_buddy_requests.share_decision is the owner's opt-in for one
--    buddy request (default off). The buddy reads the decision only through
--    montra.wishlist_shared_decision: waiting, bought or skipped, only while
--    shared and only for an open request addressed to them, never any other
--    field of the item.
-- 2. A buddy who deleted their account: wishlist_buddy_requests.buddy_deleted
--    lets the owner see "Deleted member" (party_kind deleted) instead of a
--    hidden name. Rows of buddies already deleted are backfilled.
--    The buddy guard keeps both new columns the owner's.
-- 3. Possible purchases: wishlist_purchase_matches keeps the expenses the
--    think_twice.match_purchases job found for bought items without a
--    linked purchase (worker writes, owner reads), so the list and the
--    dashboard widget can show "Possible purchase found" without matching
--    on every read. still_matches is false once the expense no longer matches;
--    notified_at records the one alert a match can get.
--    wishlist_settings.purchase_match_alerts is the opt-out of that alert
--    (default on).
--
-- Private records: owner-only RLS; deleted with the account, included in
-- the data export. Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1 and 2. Buddy requests
---------------------------------------------------------------------------
alter table wishlist_buddy_requests add column if not exists share_decision boolean not null default false;
alter table wishlist_buddy_requests add column if not exists buddy_deleted boolean not null default false;
comment on column wishlist_buddy_requests.share_decision is
  'The owner shares the item''s decision (waiting, bought or skipped) with this buddy; read through montra.wishlist_shared_decision.';
comment on column wishlist_buddy_requests.buddy_deleted is
  'The buddy deleted their Montra account: the owner sees "Deleted member". Set by account deletion.';

update wishlist_buddy_requests r set buddy_deleted = true
from users u where u.id = r.buddy_user_id and u.status = 'deleted' and not r.buddy_deleted;

-- The buddy may change only the answer of an open request: every other
-- column (now including share_decision and buddy_deleted) is the owner's.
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
     or new.share_decision is distinct from old.share_decision or new.buddy_deleted is distinct from old.buddy_deleted
     or new.asked_at is distinct from old.asked_at or new.withdrawn_at is distinct from old.withdrawn_at
     or new.created_at is distinct from old.created_at or new.status not in ('answered') then
    raise exception 'a buddy can only answer an open request' using errcode = '42501';
  end if;
  return new;
end $$;
revoke all on function montra.wishlist_buddy_guard() from public;

-- The decision the owner shares: waiting (waiting or ready to decide),
-- bought (bought or reviewed) or skipped. Null unless the owner shares it,
-- the request is open, addressed to the caller and nobody is blocked.
create or replace function montra.wishlist_shared_decision(p_request uuid)
returns text
language sql stable security definer set search_path = montra, pg_temp as $$
  select case
           when i.status in ('waiting','ready_to_decide') then 'waiting'
           when i.status in ('bought','reviewed') then 'bought'
           when i.status = 'skipped' then 'skipped'
         end
  from montra.wishlist_buddy_requests r
  join montra.wishlist_items i on i.id = r.item_id and i.user_id = r.owner_user_id
  where r.id = p_request and r.status <> 'withdrawn' and r.share_decision
    and r.buddy_user_id = montra.current_user_id()
    and not montra.is_blocked_between(r.owner_user_id, r.buddy_user_id)
$$;
revoke all on function montra.wishlist_shared_decision(uuid) from public;
grant execute on function montra.wishlist_shared_decision(uuid) to montra_app;

---------------------------------------------------------------------------
-- 3. Possible purchases
---------------------------------------------------------------------------
alter table wishlist_settings add column if not exists purchase_match_alerts boolean not null default true;
comment on column wishlist_settings.purchase_match_alerts is
  'Send "A purchase on your Think Twice list may have been made." once per possible purchase found (default on).';

create table if not exists wishlist_purchase_matches (
  item_id        uuid not null,
  user_id        uuid not null references users(id) on delete cascade,
  transaction_id uuid not null references transactions(id) on delete cascade,
  reason_codes   text[] not null default '{}',
  still_matches  boolean not null default true,
  found_at       timestamptz not null default now(),
  checked_at     timestamptz not null default now(),
  notified_at    timestamptz,
  primary key (item_id, transaction_id),
  constraint wishlist_purchase_matches_item_fk foreign key (item_id, user_id) references wishlist_items (id, user_id) on delete cascade
);
comment on table wishlist_purchase_matches is
  'Think Twice possible purchases: expenses the think_twice.match_purchases job found for a bought item (same rule as GET /think-twice/items/{id}/purchase-matches). still_matches = it matched at the last check; notified_at = the one alert sent for this match (never repeated).';
create index if not exists wishlist_purchase_matches_user_idx on wishlist_purchase_matches (user_id);
create index if not exists wishlist_purchase_matches_tx_idx on wishlist_purchase_matches (transaction_id);

alter table wishlist_purchase_matches enable row level security;
drop policy if exists worker_all on wishlist_purchase_matches;
create policy worker_all on wishlist_purchase_matches for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on wishlist_purchase_matches;
create policy app_owner_read on wishlist_purchase_matches for select to montra_app using (user_id = montra.current_user_id());
-- Written by the matching job only.
revoke insert, update, delete on wishlist_purchase_matches from montra_app;
