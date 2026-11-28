-- Investments & Net Worth fixes (docs/FEATURES.md §3.45, ADR-062).
--
-- Account balances in a net-worth snapshot follow /analytics/accounts
-- exactly: an overdrawn asset account makes accounts_assets negative and a
-- card in credit makes accounts_liabilities negative, so those two parts
-- may be below zero. The total still always equals its parts
-- (net_worth_snapshots_sum). Holdings and the recorded parts stay >= 0.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

alter table net_worth_snapshots drop constraint if exists net_worth_snapshots_accounts_assets_minor_check;
alter table net_worth_snapshots drop constraint if exists net_worth_snapshots_accounts_liabilities_minor_check;

comment on column net_worth_snapshots.accounts_assets_minor is 'Ledger balances of asset accounts that are not closed (negative when overdrawn).';
comment on column net_worth_snapshots.accounts_liabilities_minor is 'Owed on cards and loans, positive (negative when in credit).';
