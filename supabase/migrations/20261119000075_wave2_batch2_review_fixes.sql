-- Wave 2 batch 2 review fixes (Cash Drawer, Think Twice, Things I Own,
-- My Price Book; docs/FEATURES.md §3.34–§3.39, ADR-066 and ADR-067).
--
-- Cash Drawer (review): transactions.description_code.
--   Transactions Cash Drawer records for the person (an ATM withdrawal, a
--   cash deposit, the ATM fee, a count's unexplained difference) used to
--   store an English description ("ATM withdrawal", "Unexplained cash
--   difference"), which Hindi users saw in English. They now store a
--   description code instead, and clients show it in the person's language
--   when there is no merchant and no description of their own (the
--   description keeps only text the person typed). Null for every other
--   transaction. Existing rows are left as they are (their stored text
--   still shows). Idempotent and forward-only.
set local search_path = montra, extensions, public;

---------------------------------------------------------------------------
-- Cash Drawer (review)
---------------------------------------------------------------------------
alter table transactions add column if not exists description_code text;
comment on column transactions.description_code is
  'A system-created transaction''s description as a code, shown by clients in the person''s language when the transaction has no merchant or description: atm_withdrawal, cash_deposit, atm_fee (Cash Drawer ATM shortcut), cash_count_unexplained (a count''s unexplained difference). Null otherwise.';

do $$
begin
  if exists (select 1 from pg_constraint where conname = 'transactions_description_code_check'
             and conrelid = 'montra.transactions'::regclass) then
    alter table transactions drop constraint transactions_description_code_check;
  end if;
  alter table transactions add constraint transactions_description_code_check
    check (description_code is null or description_code in ('atm_withdrawal','cash_deposit','atm_fee','cash_count_unexplained'));
end $$;
