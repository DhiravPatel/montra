-- Saved split presets for groups (docs/FEATURE_IDEAS.md §1, "Saved split
-- presets"): a named way to split a group expense ("Rent: 40/30/30") that
-- any member can apply when adding an expense instead of typing the shares
-- again. A preset only fills in the expense form; the expense itself is
-- created, validated and split by the usual group expense rules.
--
-- 1. group_split_presets: the group, who created it (kept as a label when
--    their account is deleted), a name unique in the group, the method
--    (percentage or shares) and an optimistic version.
-- 2. group_split_preset_members: one row per person in the split with their
--    value: basis points for a percentage (100.00 % = 10000), a whole
--    weight for shares. A deleted account removes its row; a member who
--    left the group keeps it, and the API marks the preset as needing a
--    fix rather than silently changing the split.
--
-- RLS: current members of the group read presets and create them; changes
-- and deletion belong to the preset's creator or a group admin (also
-- checked by the API, which answers 404 to non-members). Deleted with the
-- group; a creator's export lists the presets they made.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create table if not exists group_split_presets (
  id            uuid primary key default gen_random_uuid(),
  group_id      uuid not null references groups(id) on delete cascade,
  created_by    uuid references users(id) on delete set null,
  name          text not null check (char_length(btrim(name)) between 1 and 60),
  split_method  text not null check (split_method in ('percentage','shares')),
  version       integer not null default 1 check (version > 0),
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
comment on table group_split_presets is
  'Group split presets: a named percentage or shares split that members apply when adding a group expense. Creator or group admins change it.';
create unique index if not exists group_split_presets_name_key on group_split_presets (group_id, lower(btrim(name)));
create index if not exists group_split_presets_created_by_idx on group_split_presets (created_by) where created_by is not null;

drop trigger if exists touch_updated_at on group_split_presets;
create trigger touch_updated_at before update on group_split_presets for each row execute function montra.touch_updated_at();

create table if not exists group_split_preset_members (
  preset_id  uuid not null references group_split_presets(id) on delete cascade,
  group_id   uuid not null references groups(id) on delete cascade,
  user_id    uuid not null references users(id) on delete cascade,
  value      bigint not null check (value > 0 and value <= 1000000),
  position   integer not null check (position > 0),
  primary key (preset_id, user_id)
);
comment on table group_split_preset_members is
  'Group split presets: a person in the split and their value (basis points for percentage, a whole weight for shares).';
create index if not exists group_split_preset_members_user_idx on group_split_preset_members (user_id);

alter table group_split_presets enable row level security;
drop policy if exists worker_all on group_split_presets;
create policy worker_all on group_split_presets for all to montra_worker using (true) with check (true);
drop policy if exists app_member_read on group_split_presets;
create policy app_member_read on group_split_presets for select to montra_app using (montra.is_group_member(group_id));
drop policy if exists app_member_insert on group_split_presets;
create policy app_member_insert on group_split_presets for insert to montra_app
  with check (montra.is_group_member(group_id) and created_by = montra.current_user_id());
drop policy if exists app_manager_update on group_split_presets;
create policy app_manager_update on group_split_presets for update to montra_app
  using (montra.is_group_member(group_id) and (created_by = montra.current_user_id() or montra.is_group_admin(group_id)))
  with check (montra.is_group_member(group_id));
drop policy if exists app_manager_delete on group_split_presets;
create policy app_manager_delete on group_split_presets for delete to montra_app
  using (montra.is_group_member(group_id) and (created_by = montra.current_user_id() or montra.is_group_admin(group_id)));

alter table group_split_preset_members enable row level security;
drop policy if exists worker_all on group_split_preset_members;
create policy worker_all on group_split_preset_members for all to montra_worker using (true) with check (true);
drop policy if exists app_member_read on group_split_preset_members;
create policy app_member_read on group_split_preset_members for select to montra_app using (montra.is_group_member(group_id));
-- Rows are written only together with their preset, by someone who may manage it.
drop policy if exists app_manager_insert on group_split_preset_members;
create policy app_manager_insert on group_split_preset_members for insert to montra_app
  with check (exists (select 1 from group_split_presets p where p.id = preset_id and p.group_id = group_split_preset_members.group_id
    and montra.is_group_member(p.group_id) and (p.created_by = montra.current_user_id() or montra.is_group_admin(p.group_id))));
drop policy if exists app_manager_delete on group_split_preset_members;
create policy app_manager_delete on group_split_preset_members for delete to montra_app
  using (exists (select 1 from group_split_presets p where p.id = preset_id
    and montra.is_group_member(p.group_id) and (p.created_by = montra.current_user_id() or montra.is_group_admin(p.group_id))));
revoke update on group_split_preset_members from montra_app;
