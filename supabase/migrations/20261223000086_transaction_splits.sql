-- Split transactions (docs/FEATURES.md §3.57): one expense or income divided
-- across several categories (a ₹3,000 supermarket bill: groceries ₹2,000,
-- clothes ₹700, medicine ₹300).
--
-- 1. transactions.is_split: the transaction has split lines. Its own
--    category_id is then the category of the largest line (the "primary"
--    category, first line on a tie), so readers that show or match one
--    category per transaction keep working; category totals expand the
--    lines instead (finance.SQLCategoryLines).
-- 2. transaction_splits: the lines. 2 to 20 per transaction, each with a
--    category and a positive amount; the amounts add up to the transaction
--    amount exactly.
--
-- A deferred constraint trigger keeps the two consistent at commit: a split
-- transaction is an expense or income with 2-20 lines that sum to its
-- amount, and a transaction that is not split has no lines. The API checks
-- the same rules first and answers with field errors; the trigger is the
-- backstop for any other writer.
--
-- Lines are as private as their transaction: read with it, written only by
-- its owner, with a composite foreign key so a line always belongs to its
-- owner's transaction. Deleted with the transaction (and the account) and included
-- in the data export.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- 1. Flag on transactions
---------------------------------------------------------------------------
alter table transactions add column if not exists is_split boolean not null default false;
comment on column transactions.is_split is
  'The transaction is divided across categories (transaction_splits). category_id is then the largest line''s category.';

-- Target of the composite foreign key below.
create unique index if not exists transactions_id_user_key on transactions (id, user_id);

---------------------------------------------------------------------------
-- 2. Lines
---------------------------------------------------------------------------
create table if not exists transaction_splits (
  id              uuid primary key default gen_random_uuid(),
  transaction_id  uuid not null,
  user_id         uuid not null references users(id) on delete cascade,
  category_id     uuid not null references categories(id),
  amount_minor    bigint not null check (amount_minor > 0 and amount_minor <= 1000000000000000),
  note            text check (char_length(note) <= 200),
  position        smallint not null check (position between 0 and 19),
  created_at      timestamptz not null default now(),
  constraint transaction_splits_position_key unique (transaction_id, position),
  constraint transaction_splits_transaction_fkey foreign key (transaction_id, user_id)
    references transactions (id, user_id) on delete cascade
);
comment on table transaction_splits is
  'Split transactions (private): one line of a transaction divided across categories. Lines are ordered by position and their amounts add up to the transaction amount; the note is the person''s own text.';
create index if not exists transaction_splits_category_idx on transaction_splits (category_id);
create index if not exists transaction_splits_user_idx on transaction_splits (user_id);

alter table transaction_splits enable row level security;
drop policy if exists worker_all on transaction_splits;
create policy worker_all on transaction_splits for all to montra_worker using (true) with check (true);
drop policy if exists app_owner_read on transaction_splits;
-- Readable by whoever can read the transaction (its owner, and members of a
-- group the account is shared with), so shared-account totals see the same
-- lines; only the owner writes them.
create policy app_owner_read on transaction_splits for select to montra_app using (user_id = montra.current_user_id()
  or exists (select 1 from montra.transactions t where t.id = transaction_splits.transaction_id));
drop policy if exists app_owner_insert on transaction_splits;
create policy app_owner_insert on transaction_splits for insert to montra_app with check (user_id = montra.current_user_id());
drop policy if exists app_owner_update on transaction_splits;
create policy app_owner_update on transaction_splits for update to montra_app
  using (user_id = montra.current_user_id()) with check (user_id = montra.current_user_id());
drop policy if exists app_owner_delete on transaction_splits;
create policy app_owner_delete on transaction_splits for delete to montra_app using (user_id = montra.current_user_id());

---------------------------------------------------------------------------
-- 3. Consistency at commit
---------------------------------------------------------------------------
create or replace function montra.check_transaction_split(p_id uuid) returns void
language plpgsql as $$
declare
  t record;
  n integer;
  total bigint;
begin
  select type, amount_minor, is_split, category_id into t from montra.transactions where id = p_id;
  if not found then
    return; -- the transaction itself was deleted; its lines cascade
  end if;
  select count(*), coalesce(sum(amount_minor), 0) into n, total from montra.transaction_splits where transaction_id = p_id;
  if not t.is_split then
    if n > 0 then
      raise exception 'transaction % has split lines but is not split', p_id using errcode = '23514', constraint = 'transaction_splits_consistent';
    end if;
    return;
  end if;
  if t.type not in ('expense', 'income') or t.category_id is null or n < 2 or n > 20 or total <> t.amount_minor then
    raise exception 'split lines of transaction % are inconsistent', p_id using errcode = '23514', constraint = 'transaction_splits_consistent';
  end if;
end $$;

create or replace function montra.transaction_splits_check_trigger() returns trigger
language plpgsql as $$
begin
  if tg_table_name = 'transactions' then
    perform montra.check_transaction_split(new.id);
  elsif tg_op = 'DELETE' then
    perform montra.check_transaction_split(old.transaction_id);
  else
    perform montra.check_transaction_split(new.transaction_id);
    if tg_op = 'UPDATE' and old.transaction_id <> new.transaction_id then
      perform montra.check_transaction_split(old.transaction_id);
    end if;
  end if;
  return null;
end $$;

drop trigger if exists transaction_splits_consistent on transaction_splits;
create constraint trigger transaction_splits_consistent after insert or update or delete on transaction_splits
  deferrable initially deferred for each row execute function montra.transaction_splits_check_trigger();

drop trigger if exists transaction_splits_consistent on transactions;
create constraint trigger transaction_splits_consistent after update of amount_minor, type, is_split, category_id on transactions
  deferrable initially deferred for each row
  when (new.is_split or old.is_split)
  execute function montra.transaction_splits_check_trigger();
