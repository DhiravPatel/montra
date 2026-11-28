-- Community media (STOR-010): up to four images on a community post.
--
-- An image is a file the author uploaded with purpose community_media
-- (JPEG, PNG or WebP, sniffed from the content; location metadata refused;
-- private storage). community_post_media links it to one post, in order,
-- with optional alt text. A file belongs to at most one post.
--
-- Who may read an image follows the post (montra.can_view_community_media):
--   published  anyone who may see the community's content (public
--              communities: anyone signed in; otherwise active members),
--              except people the author blocked or who blocked the author;
--   hidden     the author and the community's moderators (and staff);
--   removed    moderators and staff only (to review, decide appeals and
--              restore); the author keeps reading their own upload as the
--              owner of the file, as with every file they own;
--   deleted    nobody (the files are queued for durable deletion).
-- Restoring a post (published again) restores access. Reading still goes
-- through the API's short-lived signed URL, which re-checks this policy.
--
-- Idempotent and forward-only.
set local search_path = montra, extensions, public;

create table if not exists community_post_media (
  post_id      uuid not null references community_posts(id) on delete cascade,
  file_id      uuid not null references files(id) on delete cascade,
  community_id uuid not null references communities(id) on delete cascade,
  position     smallint not null check (position between 1 and 4),
  alt_text     text check (char_length(alt_text) <= 300),
  created_at   timestamptz not null default now(),
  primary key (post_id, position)
);
-- One post per file; also serves the read helper's lookup by file.
create unique index if not exists community_post_media_file_key on community_post_media (file_id);

alter table community_post_media enable row level security;
drop policy if exists worker_all on community_post_media;
create policy worker_all on community_post_media for all to montra_worker using (true) with check (true);

-- Rows are visible with their post (the community_posts policies apply
-- inside the subquery: moderators and the author also see hidden and
-- removed posts; the API withholds removed posts' images from the author).
drop policy if exists app_cpm_select on community_post_media;
create policy app_cpm_select on community_post_media for select to montra_app
  using (exists (select 1 from community_posts p where p.id = community_post_media.post_id));

-- The author attaches their own ready community_media uploads to their own
-- published post in the same community.
drop policy if exists app_cpm_insert on community_post_media;
create policy app_cpm_insert on community_post_media for insert to montra_app
  with check (
    exists (select 1 from community_posts p where p.id = community_post_media.post_id
            and p.community_id = community_post_media.community_id
            and p.author_id = montra.current_user_id() and p.status = 'published')
    and exists (select 1 from files f where f.id = community_post_media.file_id
                and f.owner_user_id = montra.current_user_id() and f.purpose = 'community_media' and f.status = 'ready'));

-- Editing a published post replaces its images (delete and insert);
-- moderated posts cannot be edited.
drop policy if exists app_cpm_delete on community_post_media;
create policy app_cpm_delete on community_post_media for delete to montra_app
  using (exists (select 1 from community_posts p where p.id = community_post_media.post_id
                 and p.author_id = montra.current_user_id() and p.status = 'published'));
revoke update on community_post_media from montra_app;

-- Whether the current user may read a community_media file: it is attached
-- to a post they may see in its current state (see the header). Modelled on
-- app_files_group_read (membership) and montra.can_view_profile (blocks).
create or replace function montra.can_view_community_media(p_file uuid) returns boolean
language sql stable security definer set search_path = montra, pg_temp as $$
  select montra.current_user_id() is not null and exists (
    select 1 from montra.community_post_media m
    join montra.community_posts p on p.id = m.post_id
    where m.file_id = p_file
      and p.status in ('published', 'hidden', 'removed')
      and montra.can_view_community_content(p.community_id)
      and (p.author_id is null or p.author_id = montra.current_user_id()
           or not montra.is_blocked_between(montra.current_user_id(), p.author_id))
      and (p.status = 'published'
           or montra.is_community_moderator(p.community_id)
           or (p.status = 'hidden' and p.author_id = montra.current_user_id())))
$$;
revoke all on function montra.can_view_community_media(uuid) from public;
grant execute on function montra.can_view_community_media(uuid) to montra_app, montra_worker;

drop policy if exists app_files_community_read on files;
create policy app_files_community_read on files for select to montra_app
  using (purpose = 'community_media' and status = 'ready' and montra.can_view_community_media(id));
