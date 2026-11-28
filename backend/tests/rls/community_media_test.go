package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Community media (migration 000032): a community_media file is readable
// by other people only through app_files_community_read, which mirrors the
// post's visibility and moderation state (montra.can_view_community_media);
// links are written only by the author, for their own ready uploads.
func TestCommunityMediaFollowsPostVisibility(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "Media Owner")
	author := env.CreateUser(t, "Media Author")
	member := env.CreateUser(t, "Media Member")
	outsider := env.CreateUser(t, "Media Outsider")
	blocked := env.CreateUser(t, "Media Blocked")
	staff := env.CreateUser(t, "Media Staff")
	env.ExecWorker(t, `update users set platform_role = 'support' where id = $1`, staff.ID)

	pub, priv := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into communities (id, slug, name, created_by, visibility) values ($1,'media-public','Media Public',$3,'public'),
		($2,'media-private','Media Private',$3,'private')`, pub, priv, owner.ID)
	for _, c := range []uuid.UUID{pub, priv} {
		env.ExecWorker(t, `insert into community_members (community_id, user_id, role) values ($1,$2,'owner'),($1,$3,'member'),($1,$4,'member'),($1,$5,'member')`,
			c, owner.ID, author.ID, member.ID, blocked.ID)
	}
	env.ExecWorker(t, `insert into user_blocks (blocker_id, blocked_id) values ($1,$2)`, blocked.ID, author.ID)

	file := func(owner uuid.UUID, purpose, status string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status, detected_mime)
			values ($1,$2,'private','local_disk','private',$3,$4,$5,'image/png')`, id, owner, uuid.NewString()[:30], purpose, status)
		return id
	}
	postIn := func(c uuid.UUID, status string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		env.ExecWorker(t, `insert into community_posts (id, community_id, author_id, title, body, status) values ($1,$2,$3,'Photo post','',$4)`,
			id, c, author.ID, status)
		return id
	}
	attach := func(post, c, f uuid.UUID) {
		t.Helper()
		env.ExecWorker(t, `insert into community_post_media (post_id, file_id, community_id, position) values ($1,$2,$3,1)`, post, f, c)
	}
	sees := func(user, f uuid.UUID) bool {
		t.Helper()
		return countAsUser(t, env, user, `select count(*) from files where id = $1`, f) == 1
	}

	pubPost, privPost := postIn(pub, "published"), postIn(priv, "published")
	pubImg, privImg := file(author.ID, "community_media", "ready"), file(author.ID, "community_media", "ready")
	attach(pubPost, pub, pubImg)
	attach(privPost, priv, privImg)
	loose := file(author.ID, "community_media", "ready") // uploaded, on no post

	type who struct {
		name string
		id   uuid.UUID
	}
	people := []who{{"author", author.ID}, {"owner", owner.ID}, {"member", member.ID}, {"outsider", outsider.ID}, {"blocked", blocked.ID}, {"staff", staff.ID}}
	expect := func(label string, f uuid.UUID, want map[string]bool) {
		t.Helper()
		for _, p := range people {
			if got := sees(p.id, f); got != want[p.name] {
				t.Errorf("%s: %s sees the image = %v, want %v", label, p.name, got, want[p.name])
			}
		}
	}
	all := map[string]bool{"author": true, "owner": true, "member": true, "outsider": true, "staff": true}
	expect("public post", pubImg, all)
	expect("private post", privImg, map[string]bool{"author": true, "owner": true, "member": true, "staff": true})
	expect("not attached", loose, map[string]bool{"author": true})

	// Moderation states of the public post.
	env.ExecWorker(t, `update community_posts set status = 'hidden' where id = $1`, pubPost)
	expect("hidden", pubImg, map[string]bool{"author": true, "owner": true, "staff": true})
	env.ExecWorker(t, `update community_posts set status = 'removed' where id = $1`, pubPost)
	// The author still owns the file (owner policy); the API withholds it from the post.
	expect("removed", pubImg, map[string]bool{"author": true, "owner": true, "staff": true})
	if countAsUser(t, env, author.ID, `select montra.can_view_community_media($1)::int`, pubImg) != 0 {
		t.Error("the media helper lets the author read a removed post's image")
	}
	env.ExecWorker(t, `update community_posts set status = 'published' where id = $1`, pubPost)
	expect("restored", pubImg, all)
	env.ExecWorker(t, `update files set status = 'quarantined' where id = $1`, pubImg)
	expect("not ready", pubImg, map[string]bool{"author": true})
	env.ExecWorker(t, `update files set status = 'ready' where id = $1`, pubImg)
	env.ExecWorker(t, `update community_posts set status = 'deleted' where id = $1`, pubPost)
	expect("deleted", pubImg, map[string]bool{"author": true})
	// Leaving a private community ends access.
	env.ExecWorker(t, `update community_members set status = 'left' where community_id = $1 and user_id = $2`, priv, member.ID)
	if sees(member.ID, privImg) {
		t.Error("a former member reads a private community's image")
	}
	// Links rows follow the post.
	if n := countAsUser(t, env, outsider.ID, `select count(*) from community_post_media where post_id = $1`, privPost); n != 0 {
		t.Errorf("outsider sees %d private media rows", n)
	}

	// Writes: only the author, own ready community_media uploads, own published post.
	mine := postIn(pub, "published")
	denied := func(label string, user uuid.UUID, sql string, args ...any) {
		t.Helper()
		if _, err := execAsUser(env, user, sql, args...); pgCode(err) != "42501" {
			t.Errorf("%s: expected insufficient_privilege, got %v", label, err)
		}
	}
	ins := `insert into community_post_media (post_id, file_id, community_id, position) values ($1,$2,$3,1)`
	foreign := file(member.ID, "community_media", "ready")
	denied("another user's file", author.ID, ins, mine, foreign, pub)
	denied("someone else's post", member.ID, ins, mine, foreign, pub)
	denied("wrong purpose", author.ID, ins, mine, file(author.ID, "receipt", "ready"), pub)
	denied("not ready", author.ID, ins, mine, file(author.ID, "community_media", "processing"), pub)
	denied("wrong community", author.ID, ins, mine, loose, priv)
	if _, err := execAsUser(env, author.ID, ins, mine, loose, pub); err != nil {
		t.Fatalf("author attaching their own upload: %v", err)
	}
	if _, err := execAsUser(env, author.ID, `update community_post_media set alt_text = 'x' where post_id = $1`, mine); pgCode(err) != "42501" {
		t.Errorf("updating a media row: expected 42501 (no update grant), got %v", err)
	}
	if n, err := execAsUser(env, member.ID, `delete from community_post_media where post_id = $1`, mine); err != nil || n != 0 {
		t.Errorf("another member deleting media rows: rows=%d err=%v", n, err)
	}
	env.ExecWorker(t, `update community_posts set status = 'removed' where id = $1`, mine)
	if n, err := execAsUser(env, author.ID, `delete from community_post_media where post_id = $1`, mine); err != nil || n != 0 {
		t.Errorf("author changing a removed post's images: rows=%d err=%v", n, err)
	}
}
