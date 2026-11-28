-- Upload malware scanning (JOB-001, docs/SECURITY.md "Upload malware
-- scanning"). The files table already has scan_status
-- (not_scanned, clean, infected, error, skipped) and the processing and
-- quarantined statuses; this migration adds the database-level guard that
-- only the worker (no user identity) records scan verdicts:
--   * the API role cannot set scan_status to clean, infected or error;
--   * it cannot make a file ready while its scan is still required
--     (scan_status not_scanned or error);
--   * it cannot take a file out of quarantine, except into deletion.
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create or replace function montra.files_scan_guard() returns trigger
language plpgsql security definer set search_path = montra, pg_temp as $$
begin
  if montra.current_user_id() is null then
    return new; -- worker / system scope records verdicts
  end if;
  if new.scan_status is distinct from old.scan_status and new.scan_status in ('clean','infected','error') then
    raise exception 'scan results are recorded by the scanner only' using errcode = '42501';
  end if;
  if new.status = 'ready' and old.status is distinct from 'ready' and new.scan_status in ('not_scanned','error') then
    raise exception 'file must be scanned before it is ready' using errcode = '42501';
  end if;
  if old.status = 'quarantined' and new.status not in ('quarantined','deleting','deleted') then
    raise exception 'quarantined files cannot be released' using errcode = '42501';
  end if;
  return new;
end $$;

drop trigger if exists files_scan_guard on montra.files;
create trigger files_scan_guard before update on montra.files
  for each row execute function montra.files_scan_guard();

-- Files waiting for a scan (operators: select … where status = 'processing').
create index if not exists files_scan_pending_idx on montra.files (updated_at)
  where status = 'processing';
