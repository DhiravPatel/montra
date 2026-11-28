-- Things I Own (docs/PENDING_FEATURE.md §5, docs/FEATURES.md §3.38): a
-- purchase becomes an item with a life: return window, warranty (plus
-- extended warranty and insurance), service schedules and log, usage
-- readings and check-ins, total cost of ownership, cost per use, claim
-- packs and the end of its life (sold, given away, discarded, lost,
-- stolen). Everything is private to its owner.
--
-- 1. ownership_settings: the "Track warranty?" prompt (threshold in the
--    person's base currency and the categories it applies to).
-- 2. owned_items: the items. purchase_price_minor is the item's share of
--    its purchase transaction when one is linked (several items can share
--    one bill; the API keeps the shares at or below the transaction
--    amount). parent_item_id links an accessory to its item (its price
--    counts in the item's cost of ownership). replaced_item_id links a
--    replacement to the item a claim replaced (the warranty carries over).
--    owned_item_events is the append-only status history.
-- 3. owned_item_coverages: extended warranties and insurance (the policy
--    reference is a label of at most 4 characters, never a number).
-- 4. owned_item_documents: invoice, warranty card, photos and job cards
--    (files the owner uploaded, or the pages of the receipt it came from).
-- 5. owned_item_service_schedules / owned_item_services: schedules by time,
--    by usage or whichever comes first, and the service and repair log.
-- 6. owned_item_usage: odometer/hour readings and "Used it" check-ins.
-- 7. owned_item_claims / owned_item_claim_packs: warranty claims and the
--    PDFs generated for them (no public link: signed downloads only).
-- 8. owned_item_disposals: the end-of-life record, with a nullable gift_id
--    link point for the Gift Register (feature 3, wired later).
-- 9. owned_item_reminders: the durable sent-marker that makes every
--    reminder fire exactly once per threshold.
-- 10. owned_item_prompt_dismissals: "Track warranty?" dismissed for good.
-- 11. Link points left by Lend & Borrow (item_loans.owned_item_id) and
--     Think Twice (wishlist_items.owned_item_id) get their foreign keys.
-- 12. Shared check constraints are extended in place: notifications
--     category 'ownership', file purposes owned_item_photo,
--     owned_item_document, claim_pack and inventory_export, search scope
--     owned_items.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 12. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'ownership'),
    ('montra.files', 'files_purpose_check', 'owned_item_photo'),
    ('montra.files', 'files_purpose_check', 'owned_item_document'),
    ('montra.files', 'files_purpose_check', 'claim_pack'),
    ('montra.files', 'files_purpose_check', 'inventory_export'),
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
-- 1. Settings
---------------------------------------------------------------------------
create table if not exists ownership_settings (
  user_id                uuid primary key references users(id) on delete cascade,
  prompt_enabled         boolean not null default true,
  prompt_threshold_minor bigint not null default 500000 check (prompt_threshold_minor > 0 and prompt_threshold_minor <= 1000000000000000),
  prompt_currency        text not null references currencies(code),
  prompt_category_ids    uuid[],
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint ownership_settings_categories_size check (prompt_category_ids is null or cardinality(prompt_category_ids) <= 50)
);
comment on table ownership_settings is
  'Things I Own settings: the "Track warranty?" prompt shows on expenses at or above prompt_threshold_minor (prompt_currency) in the chosen categories. prompt_category_ids null = the default rule (categories named Electronics, Appliances, Furniture or Vehicles, and their subcategories).';

drop trigger if exists touch_updated_at on ownership_settings;
create trigger touch_updated_at before update on ownership_settings for each row execute function montra.touch_updated_at();

alter table ownership_settings enable row level security;
drop policy if exists worker_all on ownership_settings;
create policy worker_all on ownership_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on ownership_settings;
create policy app_owner_read on ownership_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on ownership_settings;
create policy app_owner_insert on ownership_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on ownership_settings;
create policy app_owner_update on ownership_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on ownership_settings from montra_app;

---------------------------------------------------------------------------
-- 2. Items
---------------------------------------------------------------------------
create table if not exists owned_items (
  id                     uuid primary key default gen_random_uuid(),
  user_id                uuid not null references users(id) on delete cascade,
  name                   text not null check (char_length(name) between 1 and 120),
  category_id            uuid references categories(id) on delete set null,
  room                   text check (char_length(room) between 1 and 60),
  model                  text check (char_length(model) between 1 and 80),
  serial_number          text check (char_length(serial_number) between 1 and 80),
  seller_name            text check (char_length(seller_name) between 1 and 120),
  notes                  text check (char_length(notes) <= 2000),
  currency               text not null references currencies(code),
  purchase_price_minor   bigint not null check (purchase_price_minor >= 0 and purchase_price_minor <= 1000000000000000),
  purchased_on           date not null,
  source                 text not null check (source in ('manual','transaction','receipt','wishlist','replacement')),
  transaction_id         uuid references transactions(id) on delete set null,
  receipt_id             uuid references receipts(id) on delete set null,
  wishlist_item_id       uuid references wishlist_items(id) on delete set null,
  parent_item_id         uuid,
  replaced_item_id       uuid,
  status                 text not null default 'owned'
                           check (status in ('owned','lent','in_repair','sold','given_away','discarded','lost','stolen')),
  return_window_days     smallint check (return_window_days in (7, 10, 15, 30)),
  warranty_months        smallint check (warranty_months between 1 and 240),
  warranty_starts        text not null default 'purchase' check (warranty_starts in ('purchase','installation','carried_over')),
  warranty_start_on      date,
  current_value_minor    bigint check (current_value_minor >= 0 and current_value_minor <= 1000000000000000),
  current_value_on       date,
  depreciation_years     smallint check (depreciation_years between 1 and 50),
  usage_method           text check (usage_method in ('check_ins','estimated','readings')),
  usage_estimate_count   smallint check (usage_estimate_count between 1 and 1000),
  usage_estimate_period  text check (usage_estimate_period in ('day','week','month')),
  usage_unit             text check (usage_unit in ('km','hours')),
  ended_at               timestamptz,
  version                integer not null default 1,
  created_at             timestamptz not null default now(),
  updated_at             timestamptz not null default now(),
  constraint owned_items_warranty_start check ((warranty_starts = 'purchase') = (warranty_start_on is null)),
  constraint owned_items_estimate check ((usage_method = 'estimated') = (usage_estimate_count is not null and usage_estimate_period is not null)),
  constraint owned_items_ended check ((status in ('sold','given_away','discarded','lost','stolen')) = (ended_at is not null)),
  constraint owned_items_current_value check ((current_value_minor is null) = (current_value_on is null)),
  constraint owned_items_not_own_parent check (parent_item_id is null or parent_item_id <> id),
  constraint owned_items_not_own_replacement check (replaced_item_id is null or replaced_item_id <> id)
);
comment on table owned_items is
  'Things I Own items (private). purchase_price_minor is this item''s share of transaction_id when linked (shares of one transaction never exceed its amount). Terminal statuses keep the row and its history.';
comment on column owned_items.parent_item_id is 'Accessory of another of your items: its price counts in that item''s cost of ownership.';
comment on column owned_items.replaced_item_id is 'Set on a replacement item: the item a warranty claim replaced (warranty carried over).';
create unique index if not exists owned_items_id_user_key on owned_items (id, user_id);
create index if not exists owned_items_user_status_idx on owned_items (user_id, status, created_at desc);
create index if not exists owned_items_user_room_idx on owned_items (user_id, lower(room)) where room is not null;
create index if not exists owned_items_transaction_idx on owned_items (transaction_id) where transaction_id is not null;
create index if not exists owned_items_receipt_idx on owned_items (receipt_id) where receipt_id is not null;
create index if not exists owned_items_wishlist_idx on owned_items (wishlist_item_id) where wishlist_item_id is not null;
create index if not exists owned_items_category_idx on owned_items (category_id) where category_id is not null;
create index if not exists owned_items_parent_idx on owned_items (parent_item_id) where parent_item_id is not null;
create index if not exists owned_items_replaced_idx on owned_items (replaced_item_id) where replaced_item_id is not null;
create index if not exists owned_items_search_name_trgm on owned_items using gin (name gin_trgm_ops);

alter table owned_items drop constraint if exists owned_items_parent_fk;
alter table owned_items add constraint owned_items_parent_fk foreign key (parent_item_id, user_id)
  references owned_items (id, user_id) on delete cascade;
alter table owned_items drop constraint if exists owned_items_replaced_fk;
alter table owned_items add constraint owned_items_replaced_fk foreign key (replaced_item_id) references owned_items (id) on delete set null;

drop trigger if exists touch_updated_at on owned_items;
create trigger touch_updated_at before update on owned_items for each row execute function montra.touch_updated_at();

alter table owned_items enable row level security;
drop policy if exists worker_all on owned_items;
create policy worker_all on owned_items for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_items;
create policy app_owner_read on owned_items for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_items;
create policy app_owner_insert on owned_items for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_items;
create policy app_owner_update on owned_items for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- History is kept: items end their life (sold, discarded, ...), never deleted by the API.
revoke delete on owned_items from montra_app;

-- Status history (append-only).
create table if not exists owned_item_events (
  id          uuid primary key default gen_random_uuid(),
  item_id     uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('created','lent','returned','in_repair','back','sold','given_away','discarded','lost','stolen',
                'claim_opened','claim_updated','replaced','replacement_created','transaction_voided')),
  from_status text,
  to_status   text,
  ref_id      uuid,
  at          timestamptz not null default now(),
  constraint owned_item_events_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade
);
comment on table owned_item_events is 'Things I Own status history (append-only): each status change and claim step, for the item timeline.';
create index if not exists owned_item_events_item_idx on owned_item_events (item_id, at);
create index if not exists owned_item_events_user_idx on owned_item_events (user_id);

alter table owned_item_events enable row level security;
drop policy if exists worker_all on owned_item_events;
create policy worker_all on owned_item_events for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_events;
create policy app_owner_read on owned_item_events for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_events;
create policy app_owner_insert on owned_item_events for insert to montra_app with check (user_id = montra.current_user_id());
select make_append_only('owned_item_events');

---------------------------------------------------------------------------
-- 3. Coverage: extended warranty and insurance
---------------------------------------------------------------------------
create table if not exists owned_item_coverages (
  id                  uuid primary key default gen_random_uuid(),
  item_id             uuid not null,
  user_id             uuid not null references users(id) on delete cascade,
  kind                text not null check (kind in ('extended_warranty','insurance')),
  provider            text not null check (char_length(provider) between 1 and 80),
  starts_on           date,
  ends_on             date not null,
  policy_ref_label    text check (policy_ref_label ~ '^[A-Za-z0-9]{1,4}$'),
  cost_minor          bigint check (cost_minor >= 0 and cost_minor <= 1000000000000000),
  cost_currency       text references currencies(code),
  cost_transaction_id uuid references transactions(id) on delete set null,
  removed_at          timestamptz,
  version             integer not null default 1,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  constraint owned_item_coverages_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_coverages_cost check ((cost_minor is null) = (cost_currency is null)),
  constraint owned_item_coverages_dates check (starts_on is null or starts_on <= ends_on)
);
comment on table owned_item_coverages is
  'Things I Own extended warranties and insurance. policy_ref_label is at most 4 letters or digits (the last characters of a policy reference), never the full number. cost counts in the cost of ownership.';
create index if not exists owned_item_coverages_item_idx on owned_item_coverages (item_id) where removed_at is null;
create index if not exists owned_item_coverages_user_idx on owned_item_coverages (user_id);
create index if not exists owned_item_coverages_tx_idx on owned_item_coverages (cost_transaction_id) where cost_transaction_id is not null;

drop trigger if exists touch_updated_at on owned_item_coverages;
create trigger touch_updated_at before update on owned_item_coverages for each row execute function montra.touch_updated_at();

alter table owned_item_coverages enable row level security;
drop policy if exists worker_all on owned_item_coverages;
create policy worker_all on owned_item_coverages for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_coverages;
create policy app_owner_read on owned_item_coverages for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_coverages;
create policy app_owner_insert on owned_item_coverages for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_item_coverages;
create policy app_owner_update on owned_item_coverages for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on owned_item_coverages from montra_app;

---------------------------------------------------------------------------
-- 5. Service schedules and the service and repair log
---------------------------------------------------------------------------
create table if not exists owned_item_service_schedules (
  id                   uuid primary key default gen_random_uuid(),
  item_id              uuid not null,
  user_id              uuid not null references users(id) on delete cascade,
  label                text not null check (char_length(label) between 1 and 80),
  every_months         smallint check (every_months between 1 and 120),
  every_usage          bigint check (every_usage between 1 and 10000000),
  anchor_on            date not null,
  anchor_reading       bigint check (anchor_reading >= 0),
  next_due_on          date,
  next_due_reading     bigint,
  removed_at           timestamptz,
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint owned_item_service_schedules_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_service_schedules_rule check (every_months is not null or every_usage is not null),
  constraint owned_item_service_schedules_due check ((every_months is null) = (next_due_on is null))
);
comment on table owned_item_service_schedules is
  'Things I Own service schedules: every N months, every N km/hours (from usage readings) or whichever comes first. anchor_on/anchor_reading is the last service (or the schedule start); next_due_* move forward when a service is logged.';
create index if not exists owned_item_service_schedules_item_idx on owned_item_service_schedules (item_id) where removed_at is null;
create index if not exists owned_item_service_schedules_due_idx on owned_item_service_schedules (next_due_on) where removed_at is null;
create index if not exists owned_item_service_schedules_user_idx on owned_item_service_schedules (user_id);

drop trigger if exists touch_updated_at on owned_item_service_schedules;
create trigger touch_updated_at before update on owned_item_service_schedules for each row execute function montra.touch_updated_at();

alter table owned_item_service_schedules enable row level security;
drop policy if exists worker_all on owned_item_service_schedules;
create policy worker_all on owned_item_service_schedules for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_service_schedules;
create policy app_owner_read on owned_item_service_schedules for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_service_schedules;
create policy app_owner_insert on owned_item_service_schedules for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_item_service_schedules;
create policy app_owner_update on owned_item_service_schedules for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on owned_item_service_schedules from montra_app;

create table if not exists owned_item_services (
  id             uuid primary key default gen_random_uuid(),
  item_id        uuid not null,
  user_id        uuid not null references users(id) on delete cascade,
  schedule_id    uuid references owned_item_service_schedules(id) on delete set null,
  serviced_on    date not null,
  kind           text not null check (kind in ('scheduled_service','repair','part_replacement','cleaning')),
  provider       text check (char_length(provider) between 1 and 80),
  cost_minor     bigint check (cost_minor >= 0 and cost_minor <= 1000000000000000),
  cost_currency  text references currencies(code),
  transaction_id uuid references transactions(id) on delete set null,
  under_warranty boolean not null default false,
  reading        bigint check (reading >= 0),
  notes          text check (char_length(notes) <= 1000),
  voided_at      timestamptz,
  created_at     timestamptz not null default now(),
  constraint owned_item_services_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_services_cost check ((cost_minor is null) = (cost_currency is null))
);
comment on table owned_item_services is 'Things I Own services and repairs. Voided entries stay for history and count nowhere.';
create index if not exists owned_item_services_item_idx on owned_item_services (item_id, serviced_on);
create index if not exists owned_item_services_user_idx on owned_item_services (user_id);
create index if not exists owned_item_services_schedule_idx on owned_item_services (schedule_id) where schedule_id is not null;
create index if not exists owned_item_services_tx_idx on owned_item_services (transaction_id) where transaction_id is not null;

alter table owned_item_services enable row level security;
drop policy if exists worker_all on owned_item_services;
create policy worker_all on owned_item_services for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_services;
create policy app_owner_read on owned_item_services for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_services;
create policy app_owner_insert on owned_item_services for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_item_services;
create policy app_owner_update on owned_item_services for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on owned_item_services from montra_app;

---------------------------------------------------------------------------
-- 6. Usage readings and check-ins
---------------------------------------------------------------------------
create table if not exists owned_item_usage (
  id          uuid primary key default gen_random_uuid(),
  item_id     uuid not null,
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('reading','check_in')),
  recorded_on date not null,
  reading     bigint check (reading >= 0 and reading <= 100000000000),
  source      text not null default 'manual' check (source in ('manual','price_book')),
  source_ref  uuid,
  created_at  timestamptz not null default now(),
  constraint owned_item_usage_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_usage_reading check ((kind = 'reading') = (reading is not null)),
  constraint owned_item_usage_source_ref check ((source = 'manual') = (source_ref is null))
);
comment on table owned_item_usage is
  'Things I Own usage: readings (odometer km or hours) and "Used it" check-ins. source price_book = added by another feature (source_ref: its record, unique so a retry adds nothing).';
create index if not exists owned_item_usage_item_idx on owned_item_usage (item_id, kind, recorded_on);
create index if not exists owned_item_usage_user_idx on owned_item_usage (user_id);
create unique index if not exists owned_item_usage_source_key on owned_item_usage (item_id, source, source_ref) where source_ref is not null;

alter table owned_item_usage enable row level security;
drop policy if exists worker_all on owned_item_usage;
create policy worker_all on owned_item_usage for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on owned_item_usage;
create policy app_owner_all on owned_item_usage for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 7. Claims and claim packs
---------------------------------------------------------------------------
create table if not exists owned_item_claims (
  id                  uuid primary key default gen_random_uuid(),
  item_id             uuid not null,
  user_id             uuid not null references users(id) on delete cascade,
  kind                text not null default 'warranty' check (kind in ('warranty','insurance')),
  opened_on           date not null,
  reference_label     text check (char_length(reference_label) between 1 and 40),
  status              text not null default 'open' check (status in ('open','approved','rejected','repaired','replaced')),
  issue_description   text check (char_length(issue_description) <= 2000),
  outcome             text check (char_length(outcome) <= 1000),
  closed_on           date,
  replacement_item_id uuid references owned_items(id) on delete set null,
  version             integer not null default 1,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  constraint owned_item_claims_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_claims_replacement check (replacement_item_id is null or status = 'replaced')
);
comment on table owned_item_claims is 'Things I Own warranty and insurance claims: opened date, reference label, status and outcome. A replaced item links to its replacement record.';
create index if not exists owned_item_claims_item_idx on owned_item_claims (item_id, opened_on);
create index if not exists owned_item_claims_user_idx on owned_item_claims (user_id);
create index if not exists owned_item_claims_replacement_idx on owned_item_claims (replacement_item_id) where replacement_item_id is not null;

drop trigger if exists touch_updated_at on owned_item_claims;
create trigger touch_updated_at before update on owned_item_claims for each row execute function montra.touch_updated_at();

alter table owned_item_claims enable row level security;
drop policy if exists worker_all on owned_item_claims;
create policy worker_all on owned_item_claims for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_claims;
create policy app_owner_read on owned_item_claims for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_claims;
create policy app_owner_insert on owned_item_claims for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_item_claims;
create policy app_owner_update on owned_item_claims for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on owned_item_claims from montra_app;

create table if not exists owned_item_claim_packs (
  id         uuid primary key default gen_random_uuid(),
  item_id    uuid not null,
  user_id    uuid not null references users(id) on delete cascade,
  claim_id   uuid references owned_item_claims(id) on delete set null,
  parts      text[] not null check (cardinality(parts) between 1 and 6
               and parts <@ array['invoice','warranty_card','photos','serial','service_history','issue_description']::text[]),
  file_id    uuid references files(id) on delete set null,
  expires_at timestamptz not null,
  created_at timestamptz not null default now(),
  constraint owned_item_claim_packs_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade
);
comment on table owned_item_claim_packs is
  'Things I Own claim packs: the PDF (file purpose claim_pack) holds only the ticked parts. Downloaded through short-lived signed links; there is no public link.';
create index if not exists owned_item_claim_packs_item_idx on owned_item_claim_packs (item_id, created_at desc);
create index if not exists owned_item_claim_packs_user_idx on owned_item_claim_packs (user_id);
create index if not exists owned_item_claim_packs_file_idx on owned_item_claim_packs (file_id) where file_id is not null;
create index if not exists owned_item_claim_packs_claim_idx on owned_item_claim_packs (claim_id) where claim_id is not null;

alter table owned_item_claim_packs enable row level security;
drop policy if exists worker_all on owned_item_claim_packs;
create policy worker_all on owned_item_claim_packs for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_claim_packs;
create policy app_owner_read on owned_item_claim_packs for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_claim_packs;
create policy app_owner_insert on owned_item_claim_packs for insert to montra_app with check (user_id = montra.current_user_id());
select make_append_only('owned_item_claim_packs');

---------------------------------------------------------------------------
-- 4. Documents
---------------------------------------------------------------------------
create table if not exists owned_item_documents (
  item_id    uuid not null,
  file_id    uuid not null references files(id) on delete cascade,
  user_id    uuid not null references users(id) on delete cascade,
  kind       text not null check (kind in ('invoice','warranty_card','photo','job_card','other')),
  service_id uuid references owned_item_services(id) on delete set null,
  position   smallint not null default 0 check (position between 0 and 200),
  created_at timestamptz not null default now(),
  primary key (item_id, file_id),
  constraint owned_item_documents_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade
);
comment on table owned_item_documents is
  'Things I Own documents: invoice, warranty card, photos (location data refused) and job cards. Files are the owner''s and count toward their storage allowance; a receipt''s pages can be the invoice.';
create index if not exists owned_item_documents_file_idx on owned_item_documents (file_id);
create index if not exists owned_item_documents_user_idx on owned_item_documents (user_id);
create index if not exists owned_item_documents_service_idx on owned_item_documents (service_id) where service_id is not null;

alter table owned_item_documents enable row level security;
drop policy if exists worker_all on owned_item_documents;
create policy worker_all on owned_item_documents for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_all on owned_item_documents;
create policy app_owner_all on owned_item_documents for all to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 8. End of life
---------------------------------------------------------------------------
create table if not exists owned_item_disposals (
  item_id               uuid primary key,
  user_id               uuid not null references users(id) on delete cascade,
  kind                  text not null check (kind in ('sold','given_away','discarded','lost','stolen')),
  disposed_on           date not null,
  sale_price_minor      bigint check (sale_price_minor >= 0 and sale_price_minor <= 1000000000000000),
  sale_currency         text references currencies(code),
  buyer_label           text check (char_length(buyer_label) between 1 and 80),
  income_transaction_id uuid references transactions(id) on delete set null,
  notes                 text check (char_length(notes) <= 1000),
  insurance_claim_id    uuid references owned_item_claims(id) on delete set null,
  gift_id               uuid,
  item_loan_id          uuid references item_loans(id) on delete set null,
  created_at            timestamptz not null default now(),
  constraint owned_item_disposals_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade,
  constraint owned_item_disposals_sale check ((kind = 'sold') = (sale_price_minor is not null and sale_currency is not null)),
  constraint owned_item_disposals_buyer check (buyer_label is null or kind = 'sold'),
  constraint owned_item_disposals_claim check (insurance_claim_id is null or kind in ('lost','stolen','discarded'))
);
comment on table owned_item_disposals is
  'Things I Own end of life. sold: sale price (reduces the cost of ownership), buyer label and optional income transaction. gift_id is the link point for the Gift Register (feature 3; no foreign key until it is wired). item_loan_id: ended through Lend & Borrow.';
create index if not exists owned_item_disposals_user_idx on owned_item_disposals (user_id);
create index if not exists owned_item_disposals_tx_idx on owned_item_disposals (income_transaction_id) where income_transaction_id is not null;
create index if not exists owned_item_disposals_claim_idx on owned_item_disposals (insurance_claim_id) where insurance_claim_id is not null;
create index if not exists owned_item_disposals_loan_idx on owned_item_disposals (item_loan_id) where item_loan_id is not null;

alter table owned_item_disposals enable row level security;
drop policy if exists worker_all on owned_item_disposals;
create policy worker_all on owned_item_disposals for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_disposals;
create policy app_owner_read on owned_item_disposals for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_disposals;
create policy app_owner_insert on owned_item_disposals for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on owned_item_disposals;
create policy app_owner_update on owned_item_disposals for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on owned_item_disposals from montra_app;

---------------------------------------------------------------------------
-- 9. Reminder sent-markers (exactly once per threshold)
---------------------------------------------------------------------------
create table if not exists owned_item_reminders (
  item_id  uuid not null,
  user_id  uuid not null references users(id) on delete cascade,
  kind     text not null check (kind in ('return_window','warranty_30','warranty_7','service_due','cover_renewal')),
  ref_id   uuid not null,
  due_key  text not null check (char_length(due_key) between 1 and 40),
  outcome  text not null default 'sent' check (outcome in ('sent','superseded')),
  sent_at  timestamptz not null default now(),
  primary key (item_id, kind, ref_id, due_key),
  constraint owned_item_reminders_item_fk foreign key (item_id, user_id) references owned_items (id, user_id) on delete cascade
);
comment on table owned_item_reminders is
  'Things I Own reminder markers: one row per threshold (kind, the coverage/schedule/item it is about, and the due date or reading). The scheduler sends a reminder only when it inserts the row, so each fires exactly once. superseded = a 30-day warning not sent because the 7-day one was already due.';
create index if not exists owned_item_reminders_user_idx on owned_item_reminders (user_id);

alter table owned_item_reminders enable row level security;
drop policy if exists worker_all on owned_item_reminders;
create policy worker_all on owned_item_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_reminders;
create policy app_owner_read on owned_item_reminders for select to montra_app using (user_id = montra.current_user_id());
revoke insert, update, delete on owned_item_reminders from montra_app;

---------------------------------------------------------------------------
-- 10. "Track warranty?" dismissed for good
---------------------------------------------------------------------------
create table if not exists owned_item_prompt_dismissals (
  user_id        uuid not null references users(id) on delete cascade,
  transaction_id uuid not null references transactions(id) on delete cascade,
  created_at     timestamptz not null default now(),
  primary key (user_id, transaction_id)
);
comment on table owned_item_prompt_dismissals is 'Things I Own: transactions whose "Track warranty?" prompt was dismissed for good.';
create index if not exists owned_item_prompt_dismissals_tx_idx on owned_item_prompt_dismissals (transaction_id);

alter table owned_item_prompt_dismissals enable row level security;
drop policy if exists worker_all on owned_item_prompt_dismissals;
create policy worker_all on owned_item_prompt_dismissals for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on owned_item_prompt_dismissals;
create policy app_owner_read on owned_item_prompt_dismissals for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on owned_item_prompt_dismissals;
create policy app_owner_insert on owned_item_prompt_dismissals for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on owned_item_prompt_dismissals from montra_app;

---------------------------------------------------------------------------
-- 11. Link points left by Lend & Borrow and Think Twice
---------------------------------------------------------------------------
-- Rows that point at nothing (the link points were stored as given before
-- this feature existed) are cleared first so the keys can be added.
update item_loans l set owned_item_id = null
where owned_item_id is not null and not exists (select 1 from owned_items o where o.id = l.owned_item_id and o.user_id = l.owner_user_id);
alter table item_loans drop constraint if exists item_loans_owned_item_fkey;
alter table item_loans add constraint item_loans_owned_item_fkey foreign key (owned_item_id) references owned_items(id) on delete set null;
create index if not exists item_loans_owned_item_idx on item_loans (owned_item_id) where owned_item_id is not null;
comment on column item_loans.owned_item_id is
  'Things I Own: the lender''s owned item. Lending puts it in lent; returned puts it back to owned; lost or damaged sets lost; given away sets given_away.';

update wishlist_items w set owned_item_id = null
where owned_item_id is not null and not exists (select 1 from owned_items o where o.id = w.owned_item_id and o.user_id = w.user_id);
alter table wishlist_items drop constraint if exists wishlist_items_owned_item_fkey;
alter table wishlist_items add constraint wishlist_items_owned_item_fkey foreign key (owned_item_id) references owned_items(id) on delete set null;
create unique index if not exists wishlist_items_owned_item_key on wishlist_items (owned_item_id) where owned_item_id is not null;
comment on column wishlist_items.owned_item_id is 'Things I Own: the owned item tracking this purchase ("Track this item"). The regret check shows on both.';
