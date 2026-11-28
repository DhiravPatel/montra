-- Investments & Net Worth (docs/WAVE3_FEATURES.md §3, docs/FEATURES.md
-- §3.45, ADR-062): holdings with manual values, deposit maturity maths,
-- XIRR from the person's own cash flows, allocation and a daily net-worth
-- timeline that never counts anything twice. There are no price or NAV
-- feeds: every value is entered by the person.
--
-- 1. investment_holdings: FD, RD, PPF, EPF, NPS, mutual fund, stock, gold
--    (physical, digital or SGB), real estate and other. Labels only:
--    ref_last4 keeps at most 4 letters or digits of an account or folio
--    number (masked_only), never the number. Deposit terms (principal or
--    installment, annual rate in parts per million, compounding, tenure)
--    give the maturity "as per these terms"; bank_maturity_minor is the
--    bank's own figure ("as per bank"). PPF/EPF projections use a stated
--    rate ("estimate at {rate} %"). A SIP (or an RD's installments) is a
--    monthly schedule that suggests matching transactions. A holding may
--    be linked to one of the person's asset accounts:
--      counted_in_account = false: the account's ledger balance is the
--        cash part and the holding's value the invested part (both count);
--      counted_in_account = true: the account's balance already stands for
--        this holding, so the holding is left out of the holdings total.
--    A renewal is a new holding with renewed_from_id (one per deposit).
--    Archived holdings (archived_at) are hidden from the lists and totals
--    but keep their history.
-- 2. investment_flows: invest, SIP installment, redeem/sell,
--    dividend/interest payout and fee, optionally linked to one of the
--    person's transactions (a transaction backs at most one live flow).
--    Voided flows stay as history.
-- 3. investment_values: a dated value (amount, units x NAV/price, or grams
--    x price per gram). Units and grams are exact decimals with up to 4
--    places; prices up to 6. value_minor is the product rounded half away
--    from zero. Voided values stay as history.
-- 4. investment_settings: the opt-in monthly "update your values"
--    reminder.
-- 5. investment_reminders: the durable sent-marker that makes each
--    maturity reminder (30 and 7 days before) and each monthly reminder
--    fire exactly once.
-- 6. net_worth_snapshots: one row per user, date and currency, written by
--    the daily job (an upsert, so re-running a day is idempotent). The
--    total always equals its parts (check constraint).
-- 7. Shared check constraints are extended in place: notifications
--    category 'investments' and search scope 'holdings'.
--
-- Private records: owner-only RLS (anyone else reads nothing, so the API
-- answers 404); deleted with the account and included in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 7. Extend shared check constraints in place
---------------------------------------------------------------------------
do $$
declare
  t record;
  def text;
begin
  for t in select * from (values
    ('montra.notifications', 'notifications_category_check', 'investments'),
    ('montra.search_history', 'search_history_scope_check', 'holdings')) as v(tbl, con, val)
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
-- 1. Holdings
---------------------------------------------------------------------------
create table if not exists investment_holdings (
  id                      uuid primary key default gen_random_uuid(),
  user_id                 uuid not null references users(id) on delete cascade,
  holding_type            text not null check (holding_type in ('fd','rd','ppf','epf','nps','mutual_fund','stock','gold',
                            'real_estate','other')),
  gold_form               text check (gold_form in ('physical','digital','sgb')),
  label                   text not null check (char_length(label) between 1 and 120),
  institution_label       text check (char_length(institution_label) between 1 and 120),
  ref_last4               text check (ref_last4 ~ '^[A-Za-z0-9]{1,4}$'),
  currency                text not null references currencies(code),
  linked_account_id       uuid references financial_accounts(id) on delete set null,
  counted_in_account      boolean not null default false,
  started_on              date not null,
  maturity_date           date,
  principal_minor         bigint check (principal_minor > 0 and principal_minor <= 1000000000000000),
  installment_minor       bigint check (installment_minor > 0 and installment_minor <= 1000000000000000),
  rate_ppm                integer check (rate_ppm between 0 and 999999),
  compounding             text check (compounding in ('monthly','quarterly','half_yearly','yearly','simple')),
  tenure_months           smallint check (tenure_months between 0 and 1200),
  tenure_days             smallint check (tenure_days between 0 and 365),
  bank_maturity_minor     bigint check (bank_maturity_minor > 0 and bank_maturity_minor <= 1000000000000000),
  projection_rate_ppm     integer check (projection_rate_ppm between 0 and 999999),
  projection_contribution_minor bigint check (projection_contribution_minor >= 0 and projection_contribution_minor <= 1000000000000000),
  sip_amount_minor        bigint check (sip_amount_minor > 0 and sip_amount_minor <= 1000000000000000),
  sip_day                 smallint check (sip_day between 1 and 28),
  sip_start               date,
  sip_end                 date,
  status                  text not null default 'active' check (status in ('active','matured','closed','renewed')),
  archived_at             timestamptz,
  closed_on               date,
  maturity_action         text check (maturity_action in ('payout','renewal')),
  renewed_from_id         uuid,
  notes                   text check (char_length(notes) <= 1000),
  version                 integer not null default 1,
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  constraint investment_holdings_gold_form check ((holding_type = 'gold') = (gold_form is not null)),
  constraint investment_holdings_counted check (not counted_in_account or linked_account_id is not null),
  constraint investment_holdings_fd_terms check (holding_type <> 'fd' or (principal_minor is not null and rate_ppm is not null
    and compounding is not null and tenure_months is not null and tenure_days is not null and (tenure_months > 0 or tenure_days > 0))),
  constraint investment_holdings_rd_terms check (holding_type <> 'rd' or (installment_minor is not null and rate_ppm is not null
    and tenure_months between 1 and 1200)),
  constraint investment_holdings_sip check ((sip_amount_minor is null) = (sip_day is null) and (sip_amount_minor is null) = (sip_start is null)),
  constraint investment_holdings_sip_end check (sip_end is null or (sip_start is not null and sip_end >= sip_start)),
  constraint investment_holdings_maturity check (maturity_date is null or maturity_date >= started_on),
  constraint investment_holdings_closed check ((status not in ('closed','renewed','matured') or closed_on is not null) and (status <> 'active' or closed_on is null)),
  constraint investment_holdings_not_own_renewal check (renewed_from_id is null or renewed_from_id <> id)
);
comment on table investment_holdings is
  'Investments & Net Worth holdings (private). status: active, matured (paid out at maturity), closed (redeemed or sold), renewed (a renewal holding continues it); archived_at hides it from lists and totals. Values are entered by the person (no feeds). counted_in_account: the linked account''s balance already stands for this holding, so it is left out of the holdings total (ADR-062). ref_last4 keeps at most 4 characters of an account or folio number, never the number.';
comment on column investment_holdings.rate_ppm is 'Annual interest rate in parts per million of 1 (7.1 % = 71000).';
comment on column investment_holdings.bank_maturity_minor is 'The bank''s maturity figure, shown "as per bank" instead of the computed one.';
create unique index if not exists investment_holdings_id_user_key on investment_holdings (id, user_id);
create index if not exists investment_holdings_user_status_idx on investment_holdings (user_id, status, created_at desc);
create index if not exists investment_holdings_account_idx on investment_holdings (linked_account_id) where linked_account_id is not null;
create index if not exists investment_holdings_maturity_idx on investment_holdings (maturity_date) where status = 'active' and maturity_date is not null;
create unique index if not exists investment_holdings_renewal_key on investment_holdings (renewed_from_id) where renewed_from_id is not null;
create index if not exists investment_holdings_search_trgm on investment_holdings using gin (label gin_trgm_ops);

alter table investment_holdings drop constraint if exists investment_holdings_renewed_fk;
alter table investment_holdings add constraint investment_holdings_renewed_fk foreign key (renewed_from_id, user_id)
  references investment_holdings (id, user_id) on delete cascade;

drop trigger if exists touch_updated_at on investment_holdings;
create trigger touch_updated_at before update on investment_holdings for each row execute function montra.touch_updated_at();

alter table investment_holdings enable row level security;
drop policy if exists worker_all on investment_holdings;
create policy worker_all on investment_holdings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on investment_holdings;
create policy app_owner_read on investment_holdings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on investment_holdings;
create policy app_owner_insert on investment_holdings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on investment_holdings;
create policy app_owner_update on investment_holdings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- History is kept: holdings are closed, matured, renewed or archived, never deleted by the API.
revoke delete on investment_holdings from montra_app;

---------------------------------------------------------------------------
-- 2. Cash flows
---------------------------------------------------------------------------
create table if not exists investment_flows (
  id              uuid primary key default gen_random_uuid(),
  holding_id      uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  kind            text not null check (kind in ('invest','sip','redeem','payout','fee')),
  flow_date       date not null,
  amount_minor    bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  units           numeric(20,4) check (units > 0),
  transaction_id  uuid references transactions(id) on delete set null,
  sip_due_on      date,
  source          text not null default 'manual' check (source in ('manual','sip_suggestion','maturity','opening')),
  note            text check (char_length(note) <= 500),
  voided_at       timestamptz,
  created_at      timestamptz not null default now(),
  constraint investment_flows_holding_fk foreign key (holding_id, user_id) references investment_holdings (id, user_id) on delete cascade,
  constraint investment_flows_sip_due check (sip_due_on is null or kind = 'sip')
);
comment on table investment_flows is
  'Holding cash flows (private): invest, sip, fee are money in (outflows for XIRR); redeem and payout are money back. A linked transaction backs at most one live flow. Voided flows stay as history.';
create index if not exists investment_flows_holding_idx on investment_flows (holding_id, flow_date);
create index if not exists investment_flows_user_idx on investment_flows (user_id);
create unique index if not exists investment_flows_transaction_key on investment_flows (transaction_id)
  where transaction_id is not null and voided_at is null;
create unique index if not exists investment_flows_sip_due_key on investment_flows (holding_id, sip_due_on)
  where sip_due_on is not null and voided_at is null;

alter table investment_flows enable row level security;
drop policy if exists worker_all on investment_flows;
create policy worker_all on investment_flows for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on investment_flows;
create policy app_owner_read on investment_flows for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on investment_flows;
create policy app_owner_insert on investment_flows for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on investment_flows;
create policy app_owner_update on investment_flows for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on investment_flows from montra_app;

---------------------------------------------------------------------------
-- 3. Values
---------------------------------------------------------------------------
create table if not exists investment_values (
  id              uuid primary key default gen_random_uuid(),
  holding_id      uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  value_date      date not null,
  method          text not null check (method in ('amount','units_price','grams_price')),
  value_minor     bigint not null check (value_minor >= 0 and value_minor <= 1000000000000000),
  quantity        numeric(20,4) check (quantity > 0),
  unit_price      numeric(24,6) check (unit_price >= 0),
  note            text check (char_length(note) <= 500),
  voided_at       timestamptz,
  created_at      timestamptz not null default now(),
  constraint investment_values_holding_fk foreign key (holding_id, user_id) references investment_holdings (id, user_id) on delete cascade,
  constraint investment_values_method check ((method = 'amount') = (quantity is null and unit_price is null))
);
comment on table investment_values is
  'Dated holding values entered by the person (private). units_price: quantity units x unit_price (NAV or price, major units); grams_price: quantity grams x unit_price per gram. value_minor is that product in minor units rounded half away from zero. The latest live value on or before a date is the holding''s value that day.';
create index if not exists investment_values_holding_idx on investment_values (holding_id, value_date desc, created_at desc) where voided_at is null;
create index if not exists investment_values_user_idx on investment_values (user_id);

alter table investment_values enable row level security;
drop policy if exists worker_all on investment_values;
create policy worker_all on investment_values for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on investment_values;
create policy app_owner_read on investment_values for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on investment_values;
create policy app_owner_insert on investment_values for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on investment_values;
create policy app_owner_update on investment_values for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on investment_values from montra_app;

---------------------------------------------------------------------------
-- 4. Settings
---------------------------------------------------------------------------
create table if not exists investment_settings (
  user_id               uuid primary key references users(id) on delete cascade,
  value_reminder        boolean not null default false,
  version               integer not null default 1,
  created_at            timestamptz not null default now(),
  updated_at            timestamptz not null default now()
);
comment on table investment_settings is 'Investments settings (private): value_reminder = the opt-in monthly "Time to update your investment values." reminder.';

drop trigger if exists touch_updated_at on investment_settings;
create trigger touch_updated_at before update on investment_settings for each row execute function montra.touch_updated_at();

alter table investment_settings enable row level security;
drop policy if exists worker_all on investment_settings;
create policy worker_all on investment_settings for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on investment_settings;
create policy app_owner_read on investment_settings for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on investment_settings;
create policy app_owner_insert on investment_settings for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on investment_settings;
create policy app_owner_update on investment_settings for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
revoke delete on investment_settings from montra_app;

---------------------------------------------------------------------------
-- 5. Reminder markers
---------------------------------------------------------------------------
create table if not exists investment_reminders (
  user_id     uuid not null references users(id) on delete cascade,
  kind        text not null check (kind in ('maturity_30','maturity_7','value_update')),
  ref_id      uuid not null,
  due_key     text not null check (char_length(due_key) between 1 and 20),
  sent_at     timestamptz not null default now(),
  primary key (user_id, kind, ref_id, due_key)
);
comment on table investment_reminders is
  'Investments reminder markers: maturity_30 / maturity_7 (ref_id = holding, due_key = maturity date) and value_update (ref_id = user, due_key = YYYY-MM). A reminder is sent only when its row is inserted, so each fires exactly once.';

alter table investment_reminders enable row level security;
drop policy if exists worker_all on investment_reminders;
create policy worker_all on investment_reminders for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on investment_reminders;
create policy app_owner_read on investment_reminders for select to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 6. Net-worth snapshots
---------------------------------------------------------------------------
create table if not exists net_worth_snapshots (
  user_id                     uuid not null references users(id) on delete cascade,
  snapshot_date               date not null,
  currency                    text not null references currencies(code),
  accounts_assets_minor       bigint not null check (accounts_assets_minor >= 0),
  accounts_liabilities_minor  bigint not null check (accounts_liabilities_minor >= 0),
  holdings_minor              bigint not null check (holdings_minor >= 0),
  recorded_owed_to_me_minor   bigint not null check (recorded_owed_to_me_minor >= 0),
  recorded_i_owe_minor        bigint not null check (recorded_i_owe_minor >= 0),
  claims_receivable_minor     bigint not null check (claims_receivable_minor >= 0),
  total_minor                 bigint not null,
  holdings                    jsonb not null default '[]'::jsonb,
  computed_at                 timestamptz not null default now(),
  primary key (user_id, snapshot_date, currency),
  constraint net_worth_snapshots_sum check (total_minor = accounts_assets_minor - accounts_liabilities_minor + holdings_minor
    + recorded_owed_to_me_minor - recorded_i_owe_minor + claims_receivable_minor),
  constraint net_worth_snapshots_holdings_array check (jsonb_typeof(holdings) = 'array')
);
comment on table net_worth_snapshots is
  'Daily net worth per currency (private): accounts (assets − liabilities) + holdings not already counted in an account + Lend & Borrow recorded (owed to me − I owe) + outstanding reimbursement claims (recorded). total_minor always equals its parts. holdings lists [{holding_id, holding_type, value_minor, counted_in_account}] for the breakdown (counted_in_account entries are in the accounts figure, not in holdings_minor).';
create index if not exists net_worth_snapshots_user_date_idx on net_worth_snapshots (user_id, snapshot_date desc);

alter table net_worth_snapshots enable row level security;
drop policy if exists worker_all on net_worth_snapshots;
create policy worker_all on net_worth_snapshots for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on net_worth_snapshots;
create policy app_owner_read on net_worth_snapshots for select to montra_app using (user_id = montra.current_user_id());
drop policy if exists app_owner_insert on net_worth_snapshots;
create policy app_owner_insert on net_worth_snapshots for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on net_worth_snapshots;
create policy app_owner_update on net_worth_snapshots for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
-- Snapshots are derived: re-taking a day replaces its rows (a currency that is gone that day is removed).
drop policy if exists app_owner_delete on net_worth_snapshots;
create policy app_owner_delete on net_worth_snapshots for delete to montra_app using (user_id = montra.current_user_id());
