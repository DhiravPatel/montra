-- Import from Splitwise, part 2 (ADR-063): how "changed" is detected.
--
-- Undo is available until any member changes an imported record. A group
-- admin cannot see other members' personal records (transactions RLS), so
-- the check runs as a security definer function that answers only for
-- admins of the batch's group and only says whether (and how) a record of
-- the batch changed, never which person or record.
--
-- montra.splitwise_batch_change(batch) returns:
--   null                 the caller is not an admin of the batch's group;
--   ''                   nothing of the batch was changed (undo allowed);
--   'expense_changed'    an imported expense was edited, deleted or disputed
--                        (version <> 1 or status <> 'active');
--   'settlement_changed' an imported settlement was disputed, voided,
--                        corrected or otherwise changed (version <> 1,
--                        status <> 'confirmed', or a correction exists);
--   'commented'          someone commented on an imported expense;
--   'disputed'           a dispute was raised on an imported record (even
--                        if it was resolved since);
--   'personal_record'    a member recorded an imported expense or
--                        settlement in one of their accounts.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create or replace function montra.splitwise_batch_change(p_batch uuid) returns text
language sql stable security definer set search_path = montra, pg_temp as $$
  select case
    when not exists (select 1 from montra.splitwise_import_batches b
                     where b.id = p_batch and montra.is_group_admin(b.group_id)) then null
    when exists (select 1 from montra.splitwise_import_rows r join montra.group_expenses e on e.id = r.expense_id
                 where r.batch_id = p_batch and r.active and (e.version <> 1 or e.status <> 'active')) then 'expense_changed'
    when exists (select 1 from montra.splitwise_import_rows r join montra.settlements s on s.id = r.settlement_id
                 where r.batch_id = p_batch and r.active and (s.version <> 1 or s.status <> 'confirmed')) then 'settlement_changed'
    when exists (select 1 from montra.splitwise_import_rows r join montra.settlements c on c.corrects_settlement_id = r.settlement_id
                 where r.batch_id = p_batch and r.active) then 'settlement_changed'
    when exists (select 1 from montra.splitwise_import_rows r join montra.group_expense_comments c on c.expense_id = r.expense_id
                 where r.batch_id = p_batch and r.active) then 'commented'
    when exists (select 1 from montra.splitwise_import_rows r join montra.group_disputes d
                   on d.expense_id = r.expense_id or d.settlement_id = r.settlement_id
                 where r.batch_id = p_batch and r.active) then 'disputed'
    when exists (select 1 from montra.splitwise_import_rows r join montra.transactions t
                   on t.group_expense_id = r.expense_id or t.settlement_id = r.settlement_id
                 where r.batch_id = p_batch and r.active and t.status <> 'voided') then 'personal_record'
    else ''
  end
$$;
comment on function montra.splitwise_batch_change(uuid) is
  'ADR-063: whether any record of a Splitwise import batch was changed (null for non-admins; empty string when unchanged; otherwise the first reason).';
revoke all on function montra.splitwise_batch_change(uuid) from public;
grant execute on function montra.splitwise_batch_change(uuid) to montra_app, montra_worker;
