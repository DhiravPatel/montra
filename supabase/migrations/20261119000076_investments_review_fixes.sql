-- Investments & Net Worth review fixes (docs/FEATURES.md §3.45, ADR-062).
--
-- History is kept: past net-worth snapshots are history the API role must
-- not rewrite, backdate or delete. The API role (montra_app) only ever
-- (re)takes the snapshot of the person's local today, and a local today is
-- always within one day of the UTC date (time zones run from UTC−12 to
-- UTC+14), so its insert, update and delete policies are limited to that
-- window. The worker (montra_worker) keeps full access for account
-- deletion; older days can no longer be changed through the API role.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

drop policy if exists app_owner_insert on net_worth_snapshots;
create policy app_owner_insert on net_worth_snapshots for insert to montra_app
  with check (user_id = montra.current_user_id()
    and snapshot_date between (now() at time zone 'utc')::date - 1 and (now() at time zone 'utc')::date + 1);

drop policy if exists app_owner_update on net_worth_snapshots;
create policy app_owner_update on net_worth_snapshots for update to montra_app
  using (user_id = montra.current_user_id()
    and snapshot_date between (now() at time zone 'utc')::date - 1 and (now() at time zone 'utc')::date + 1)
  with check (user_id = montra.current_user_id()
    and snapshot_date between (now() at time zone 'utc')::date - 1 and (now() at time zone 'utc')::date + 1);

-- Re-taking today replaces its rows (a currency that is gone that day is removed).
drop policy if exists app_owner_delete on net_worth_snapshots;
create policy app_owner_delete on net_worth_snapshots for delete to montra_app
  using (user_id = montra.current_user_id()
    and snapshot_date between (now() at time zone 'utc')::date - 1 and (now() at time zone 'utc')::date + 1);

comment on table net_worth_snapshots is
  'Daily net worth per currency (private): accounts (assets − liabilities) + holdings not already counted in an account + Lend & Borrow recorded (owed to me − I owe) + outstanding reimbursement claims (recorded). total_minor always equals its parts. holdings lists [{holding_id, holding_type, currency, value_minor, source, counted_in_account}] for the breakdown (counted_in_account entries are in the accounts figure, not in holdings_minor). The API role may write only the current day (±1 day for time zones); past days are history.';
