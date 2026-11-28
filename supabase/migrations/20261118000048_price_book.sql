-- My Price Book (docs/PENDING_FEATURE.md §6, docs/FEATURES.md §3.39): the
-- prices a person actually paid for the things they buy repeatedly, per
-- store, with their own inflation rate, a usual-price hint, a
-- shrinkflation flag and fuel mileage. Everything comes from their own
-- records: no outside price, product or CPI feeds and no AI.
--
-- 1. price_book_settings: the usual-price hint threshold (5–50 %) and
--    whether hints also appear in Insights (price_above_usual).
-- 2. price_book_products: tracked products (name, group for comparing
--    brands, unit, default pack size). The unit cannot change once the
--    product has price points (the API answers unit_locked). Fuel products
--    link to a vehicle in Things I Own.
-- 3. price_book_capture_rules: auto-capture rules matching receipt line-item
--    text (contains / starts_with / equals, as category rules do) at the
--    chosen merchants.
-- 4. price_book_points: price points (bought, or seen-not-bought price
--    checks) with the date, store, pack size and unit, quantity, total paid
--    and currency, an optional MRP and the source (by hand, a transaction,
--    a reviewed receipt line item or a fuel fill-up). Per-unit prices are
--    computed exactly from these columns (never stored rounded).
-- 5. price_book_fuel_fills: odometer reading and full-tank flag of a fuel
--    price point (the litres are the point's pack size).
-- 6. price_book_benchmarks: an official inflation figure typed in by hand
--    for comparison, per currency (Montra never fetches one).
-- 7. price_book_inflation_snapshots: My inflation saved on request.
-- 8. Shared check constraints are extended in place: search scope
--    tracked_products.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 8. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.search_history', 'search_history_scope_check', 'tracked_products')) as v(tbl, con, val)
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
create table if not exists price_book_settings (
  user_id            uuid primary key references users(id) on delete cascade,
  hint_threshold_pct smallint not null default 15 check (hint_threshold_pct between 5 and 50),
  hint_insights      boolean not null default true,
  version            integer not null default 1,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now()
);
comment on table price_book_settings is
  'My Price Book settings: the usual-price hint fires when a new per-unit price is at least hint_threshold_pct above the median of the last 5 bought points (3 earlier points needed); hint_insights also records it as an insight (price_above_usual).';

drop trigger if exists touch_updated_at on price_book_settings;
create trigger touch_updated_at before update on price_book_settings for each row execute function montra.touch_updated_at();

alter table price_book_settings enable row level security;
drop policy if exists worker_all on price_book_settings;
create policy worker_all on price_book_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_settings;
create policy app_owner_read on price_book_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_settings;
create policy app_owner_insert on price_book_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on price_book_settings;
create policy app_owner_update on price_book_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on price_book_settings from montra_app;

---------------------------------------------------------------------------
-- 2. Tracked products
---------------------------------------------------------------------------
create table if not exists price_book_products (
  id                uuid primary key default gen_random_uuid(),
  user_id           uuid not null references users(id) on delete cascade,
  name              text not null check (char_length(name) between 1 and 120),
  name_normalized   text not null check (char_length(name_normalized) between 1 and 120),
  group_name        text check (char_length(group_name) between 1 and 60),
  unit              text not null check (unit in ('kg','g','L','ml','piece','pack','km','hour','visit','month')),
  default_pack_size numeric(13,3) not null check (default_pack_size > 0 and default_pack_size <= 1000000000),
  default_pack_unit text not null check (default_pack_unit in ('kg','g','L','ml','piece','pack','km','hour','visit','month')),
  is_fuel           boolean not null default false,
  vehicle_item_id   uuid references owned_items(id) on delete set null,
  notes             text check (char_length(notes) <= 500),
  archived_at       timestamptz,
  version           integer not null default 1,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  constraint price_book_products_fuel check (not is_fuel or unit = 'L'),
  constraint price_book_products_vehicle check (vehicle_item_id is null or is_fuel)
);
comment on table price_book_products is
  'My Price Book tracked products (private). group_name lets brands of the same thing be compared. unit is locked once the product has price points; default_pack_unit is in the same dimension as unit (g/kg, ml/L). Fuel products (unit L) may link to a vehicle in Things I Own. Archived products keep their points.';
create unique index if not exists price_book_products_id_user_key on price_book_products (id, user_id);
create unique index if not exists price_book_products_user_name_key on price_book_products (user_id, name_normalized);
create index if not exists price_book_products_user_idx on price_book_products (user_id, archived_at, lower(group_name), name_normalized);
create index if not exists price_book_products_vehicle_idx on price_book_products (vehicle_item_id) where vehicle_item_id is not null;
create index if not exists price_book_products_search_name_trgm on price_book_products using gin (name gin_trgm_ops);

drop trigger if exists touch_updated_at on price_book_products;
create trigger touch_updated_at before update on price_book_products for each row execute function montra.touch_updated_at();

alter table price_book_products enable row level security;
drop policy if exists worker_all on price_book_products;
create policy worker_all on price_book_products for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_products;
create policy app_owner_read on price_book_products for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_products;
create policy app_owner_insert on price_book_products for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on price_book_products;
create policy app_owner_update on price_book_products for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- History is kept: products are archived, never deleted by the API.
revoke delete on price_book_products from montra_app;

---------------------------------------------------------------------------
-- 3. Auto-capture rules
---------------------------------------------------------------------------
create table if not exists price_book_capture_rules (
  id           uuid primary key default gen_random_uuid(),
  product_id   uuid not null,
  user_id      uuid not null references users(id) on delete cascade,
  position     smallint not null check (position between 1 and 10),
  match_type   text not null check (match_type in ('contains','starts_with','equals')),
  pattern      text not null check (char_length(pattern) between 1 and 120),
  merchant_ids uuid[] not null default '{}',
  created_at   timestamptz not null default now(),
  constraint price_book_capture_rules_product_fk foreign key (product_id, user_id) references price_book_products (id, user_id) on delete cascade,
  constraint price_book_capture_rules_merchants check (cardinality(merchant_ids) <= 20)
);
comment on table price_book_capture_rules is
  'My Price Book auto-capture: a reviewed receipt line item whose text matches pattern (case-insensitive contains / starts_with / equals, as category rules) at one of merchant_ids (empty = any store) is suggested for the product.';
create unique index if not exists price_book_capture_rules_pos_key on price_book_capture_rules (product_id, position);
create index if not exists price_book_capture_rules_user_idx on price_book_capture_rules (user_id);

alter table price_book_capture_rules enable row level security;
drop policy if exists worker_all on price_book_capture_rules;
create policy worker_all on price_book_capture_rules for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_capture_rules;
create policy app_owner_read on price_book_capture_rules for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_capture_rules;
create policy app_owner_insert on price_book_capture_rules for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on price_book_capture_rules;
create policy app_owner_delete on price_book_capture_rules for delete to montra_app using (user_id = montra.current_user_id());
revoke update on price_book_capture_rules from montra_app;

---------------------------------------------------------------------------
-- 4. Price points
---------------------------------------------------------------------------
create table if not exists price_book_points (
  id                   uuid primary key default gen_random_uuid(),
  product_id           uuid not null,
  user_id              uuid not null references users(id) on delete cascade,
  kind                 text not null check (kind in ('bought','seen')),
  observed_on          date not null,
  merchant_id          uuid references merchants(id) on delete set null,
  store_name           text check (char_length(store_name) between 1 and 120),
  currency             text not null references currencies(code),
  paid_minor           bigint not null check (paid_minor > 0 and paid_minor <= 1000000000000000),
  quantity             numeric(13,3) not null check (quantity > 0 and quantity <= 1000000000),
  pack_size            numeric(13,3) not null check (pack_size > 0 and pack_size <= 1000000000),
  pack_unit            text not null check (pack_unit in ('kg','g','L','ml','piece','pack','km','hour','visit','month')),
  mrp_minor            bigint check (mrp_minor > 0 and mrp_minor <= 1000000000000000),
  source               text not null check (source in ('manual','transaction','receipt','fuel')),
  transaction_id       uuid references transactions(id) on delete set null,
  receipt_id           uuid references receipts(id) on delete set null,
  receipt_line_item_id uuid references receipt_line_items(id) on delete set null,
  note                 text check (char_length(note) <= 300),
  version              integer not null default 1,
  created_at           timestamptz not null default now(),
  updated_at           timestamptz not null default now(),
  constraint price_book_points_product_fk foreign key (product_id, user_id) references price_book_products (id, user_id) on delete cascade,
  constraint price_book_points_seen check (kind = 'bought' or source = 'manual')
);
comment on table price_book_points is
  'My Price Book price points (private). kind seen = a price check without buying: shown in history (hollow marker), never in My inflation or its weights. Per-unit price = paid_minor / (quantity × pack_size × unit factor), computed exactly by the API with the rounding shown. mrp_minor is the label price per pack (the discount is shown against it). store_name keeps the store as entered; merchant_id groups stores.';
create index if not exists price_book_points_product_idx on price_book_points (product_id, observed_on, created_at);
create index if not exists price_book_points_user_idx on price_book_points (user_id, observed_on);
create index if not exists price_book_points_merchant_idx on price_book_points (merchant_id) where merchant_id is not null;
create index if not exists price_book_points_transaction_idx on price_book_points (transaction_id) where transaction_id is not null;
create index if not exists price_book_points_receipt_idx on price_book_points (receipt_id) where receipt_id is not null;
create unique index if not exists price_book_points_line_key on price_book_points (product_id, receipt_line_item_id) where receipt_line_item_id is not null;
create unique index if not exists price_book_points_tx_key on price_book_points (product_id, transaction_id) where transaction_id is not null;

drop trigger if exists touch_updated_at on price_book_points;
create trigger touch_updated_at before update on price_book_points for each row execute function montra.touch_updated_at();

alter table price_book_points enable row level security;
drop policy if exists worker_all on price_book_points;
create policy worker_all on price_book_points for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_points;
create policy app_owner_read on price_book_points for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_points;
create policy app_owner_insert on price_book_points for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on price_book_points;
create policy app_owner_update on price_book_points for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on price_book_points;
create policy app_owner_delete on price_book_points for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 5. Fuel fill-ups
---------------------------------------------------------------------------
create table if not exists price_book_fuel_fills (
  point_id              uuid primary key references price_book_points(id) on delete cascade,
  user_id               uuid not null references users(id) on delete cascade,
  vehicle_item_id       uuid references owned_items(id) on delete set null,
  odometer_km           bigint not null check (odometer_km >= 0 and odometer_km <= 100000000),
  full_tank             boolean not null,
  price_per_litre_minor bigint check (price_per_litre_minor > 0 and price_per_litre_minor <= 1000000000000),
  created_at            timestamptz not null default now()
);
comment on table price_book_fuel_fills is
  'My Price Book fuel fill-ups: the odometer reading (km) and whether the tank was filled to full, for a fuel price point (litres = the point''s pack_size). Mileage is computed only between two full-tank fills; partial fills carry into the next one. price_per_litre_minor is set when the person entered the price per litre (the total is then litres × price, rounded). Each reading is also added to the vehicle''s usage in Things I Own (owned_item_usage source price_book, source_ref = point_id).';
create index if not exists price_book_fuel_fills_vehicle_idx on price_book_fuel_fills (vehicle_item_id, odometer_km) where vehicle_item_id is not null;
create index if not exists price_book_fuel_fills_user_idx on price_book_fuel_fills (user_id);

alter table price_book_fuel_fills enable row level security;
drop policy if exists worker_all on price_book_fuel_fills;
create policy worker_all on price_book_fuel_fills for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_fuel_fills;
create policy app_owner_read on price_book_fuel_fills for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_fuel_fills;
create policy app_owner_insert on price_book_fuel_fills for insert to montra_app
  with check (user_id = montra.current_user_id()
    and exists (select 1 from price_book_points p where p.id = point_id and p.user_id = montra.current_user_id()));
drop policy if exists app_owner_update on price_book_fuel_fills;
create policy app_owner_update on price_book_fuel_fills for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on price_book_fuel_fills;
create policy app_owner_delete on price_book_fuel_fills for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 6. Official figures typed in by hand
---------------------------------------------------------------------------
create table if not exists price_book_benchmarks (
  user_id    uuid not null references users(id) on delete cascade,
  currency   text not null references currencies(code),
  rate_bp    integer not null check (rate_bp between -10000 and 100000),
  label      text not null check (char_length(label) between 1 and 60),
  noted_on   date,
  version    integer not null default 1,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (user_id, currency)
);
comment on table price_book_benchmarks is
  'My Price Book: an official inflation figure the person typed in for comparison (basis points, e.g. 540 = 5.40 %), per currency. Montra never fetches one.';

drop trigger if exists touch_updated_at on price_book_benchmarks;
create trigger touch_updated_at before update on price_book_benchmarks for each row execute function montra.touch_updated_at();

alter table price_book_benchmarks enable row level security;
drop policy if exists worker_all on price_book_benchmarks;
create policy worker_all on price_book_benchmarks for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_benchmarks;
create policy app_owner_read on price_book_benchmarks for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_benchmarks;
create policy app_owner_insert on price_book_benchmarks for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on price_book_benchmarks;
create policy app_owner_update on price_book_benchmarks for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on price_book_benchmarks;
create policy app_owner_delete on price_book_benchmarks for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 7. Inflation snapshots
---------------------------------------------------------------------------
create table if not exists price_book_inflation_snapshots (
  id            uuid primary key default gen_random_uuid(),
  user_id       uuid not null references users(id) on delete cascade,
  currency      text not null references currencies(code),
  as_of         date not null,
  rate_bp       bigint not null,
  coverage_bp   bigint,
  product_count integer not null check (product_count >= 0),
  result        jsonb not null,
  created_at    timestamptz not null default now()
);
comment on table price_book_inflation_snapshots is
  'My Price Book: My inflation saved on request (the rate, coverage and the full table as shown), to compare over time. Append-only.';
create index if not exists price_book_inflation_snapshots_user_idx on price_book_inflation_snapshots (user_id, currency, as_of desc);

alter table price_book_inflation_snapshots enable row level security;
drop policy if exists worker_all on price_book_inflation_snapshots;
create policy worker_all on price_book_inflation_snapshots for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on price_book_inflation_snapshots;
create policy app_owner_read on price_book_inflation_snapshots for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on price_book_inflation_snapshots;
create policy app_owner_insert on price_book_inflation_snapshots for insert to montra_app with check (user_id = montra.current_user_id());
revoke update, delete on price_book_inflation_snapshots from montra_app;
