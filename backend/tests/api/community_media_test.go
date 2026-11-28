package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"montra/backend/internal/platform/filescan/clamdtest"
	"montra/backend/internal/testutil/apitest"
)

// Images in community posts (STOR-010): community_media uploads attached to
// posts in order with alt text; reading them follows the post's visibility
// and moderation state (RLS app_files_community_read).

// uploadMedia uploads body as a ready community_media file.
func uploadMedia(t *testing.T, c *apitest.Client, name string, body []byte) string {
	t.Helper()
	intent := intentFor(t, c, "community_media", name, body)
	putContent(t, c, intent, body).Expect(t, http.StatusOK)
	id := intent["file"].(map[string]any)["id"].(string)
	c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK)
	return id
}

// mediaPNG is a distinct small PNG (the size changes the bytes).
func mediaPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// gpsJPEG is a JPEG whose Exif records a latitude (as a phone camera writes it).
func gpsJPEG(t *testing.T) []byte {
	t.Helper()
	var img bytes.Buffer
	if err := jpeg.Encode(&img, image.NewGray(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	var tiff bytes.Buffer
	le := binary.LittleEndian
	tiff.WriteString("II")
	_ = binary.Write(&tiff, le, uint16(42))
	_ = binary.Write(&tiff, le, uint32(8))
	_ = binary.Write(&tiff, le, uint16(1)) // IFD0: one entry, the GPS pointer
	_ = binary.Write(&tiff, le, []uint16{0x8825, 4})
	_ = binary.Write(&tiff, le, []uint32{1, 26})
	_ = binary.Write(&tiff, le, uint32(0))
	_ = binary.Write(&tiff, le, uint16(1)) // GPS IFD at 26: GPSLatitude
	_ = binary.Write(&tiff, le, []uint16{0x0002, 5})
	_ = binary.Write(&tiff, le, []uint32{3, 0})
	_ = binary.Write(&tiff, le, uint32(0))
	seg := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	raw := img.Bytes()
	out := append([]byte{}, raw[:2]...)
	out = append(out, 0xFF, 0xE1, byte((len(seg)+2)>>8), byte(len(seg)+2))
	out = append(out, seg...)
	return append(out, raw[2:]...)
}

func accessStatus(t *testing.T, c *apitest.Client, fileID string) int {
	t.Helper()
	return c.Do(t, http.MethodGet, "/files/"+fileID+"/access", nil).Status
}

func images(p map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range p["images"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func feedPost(t *testing.T, c *apitest.Client, cid, pid string) map[string]any {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/communities/"+cid+"/posts", nil).Expect(t, http.StatusOK).List() {
		if p := x.(map[string]any); p["id"] == pid {
			return p
		}
	}
	return nil
}

func TestCommunityMediaAttachOrderAltTextAndVisibility(t *testing.T) {
	s := apitest.New(t, nil)
	o := newPerson(t, s, "mediaowner", nil)
	m := newPerson(t, s, "mediaauthor", nil)
	out := newPerson(t, s, "mediavisitor", nil)
	blocker := newPerson(t, s, "mediablocker", nil)
	seasoned(t, s, m)
	seasoned(t, s, o)

	cid := createCommunity(t, o, map[string]any{"name": "Frugal Kitchens"})["id"].(string)
	m.c.Do(t, http.MethodPost, "/communities/"+cid+"/join", nil).Expect(t, http.StatusOK)

	a := uploadMedia(t, m.c, "a.png", mediaPNG(t, 4, 3))
	b := uploadMedia(t, m.c, "b.png", mediaPNG(t, 5, 3))
	c := uploadMedia(t, m.c, "c.png", mediaPNG(t, 6, 2))
	// Before it is on a post, only the uploader can read it.
	if st := accessStatus(t, out.c, a); st != http.StatusNotFound {
		t.Fatalf("unattached image readable by others: %d", st)
	}

	// Order and alt text are kept; alt text is cleaned plain text.
	p := post(t, m, cid, map[string]any{"title": "Weekly meal prep", "images": []map[string]any{
		{"file_id": b, "alt_text": "  Five \u202Elunch\u202C boxes on a shelf "}, {"file_id": a}, {"file_id": c, "alt_text": "Shopping list"}}})
	pid := p["id"].(string)
	got := images(p)
	if len(got) != 3 || p["image_count"].(float64) != 3 || got[0]["file_id"] != b || got[1]["file_id"] != a || got[2]["file_id"] != c ||
		got[0]["position"].(float64) != 1 || got[2]["position"].(float64) != 3 {
		t.Fatalf("images = %v", p["images"])
	}
	if got[0]["alt_text"] != "Five lunch boxes on a shelf" || got[1]["alt_text"] != nil || got[0]["content_type"] != "image/png" ||
		got[0]["width"].(float64) != 5 || got[0]["height"].(float64) != 3 {
		t.Fatalf("image fields = %v", got)
	}

	// Public community: members and anyone signed in read them (feed and
	// signed access); the detail view carries them too.
	for who, viewer := range map[string]person{"owner": o, "visitor": out} {
		if fp := feedPost(t, viewer.c, cid, pid); fp == nil || len(images(fp)) != 3 {
			t.Fatalf("%s feed images = %v", who, fp)
		}
		if st := accessStatus(t, viewer.c, b); st != http.StatusOK {
			t.Fatalf("%s access to a public post's image: %d", who, st)
		}
	}
	if d := out.c.Do(t, http.MethodGet, "/posts/"+pid, nil).Expect(t, http.StatusOK).Data(); len(images(d)) != 3 {
		t.Fatalf("detail images = %v", d["images"])
	}
	acc := out.c.Do(t, http.MethodGet, "/files/"+a+"/access", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1)) //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("signed image download: %d %v", resp.StatusCode, resp.Header)
	}
	// Blocks hide the author's images both ways.
	blocker.c.Do(t, http.MethodPost, "/users/"+m.id+"/block", nil).Expect(t, http.StatusOK)
	if st := accessStatus(t, blocker.c, a); st != http.StatusNotFound {
		t.Fatalf("blocked viewer reads the image: %d", st)
	}

	// Refusals, each with its code (another member, so the per-person
	// upload and social rate limits leave room).
	x := newPerson(t, s, "mediacheck", nil)
	x.c.Do(t, http.MethodPost, "/communities/"+cid+"/join", nil).Expect(t, http.StatusOK)
	expectDetail(t, m.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Reusing an image",
		"images": []map[string]any{{"file_id": a}}}), http.StatusConflict, "media_in_use")
	other := uploadMedia(t, o.c, "other.png", mediaPNG(t, 7, 7))
	expectDetail(t, x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Someone else's photo",
		"images": []map[string]any{{"file_id": other}}}), http.StatusUnprocessableEntity, "media_file_invalid")
	receipt := intentFor(t, x.c, "receipt", "r.png", mediaPNG(t, 3, 3))
	putContent(t, x.c, receipt, mediaPNG(t, 3, 3)).Expect(t, http.StatusOK)
	rid := receipt["file"].(map[string]any)["id"].(string)
	x.c.Do(t, http.MethodPost, "/files/"+rid+"/complete", nil).Expect(t, http.StatusOK)
	expectDetail(t, x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "A receipt photo",
		"images": []map[string]any{{"file_id": rid}}}), http.StatusUnprocessableEntity, "media_file_invalid")
	pending := intentFor(t, x.c, "community_media", "late.png", mediaPNG(t, 2, 9))["file"].(map[string]any)["id"].(string)
	expectDetail(t, x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Not uploaded yet",
		"images": []map[string]any{{"file_id": pending}}}), http.StatusConflict, "media_not_ready")
	dx := uploadMedia(t, x.c, "dx.png", mediaPNG(t, 8, 3))
	expectDetail(t, x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Twice the same",
		"images": []map[string]any{{"file_id": dx}, {"file_id": dx}}}), http.StatusUnprocessableEntity, "duplicate_image")
	five := []map[string]any{}
	for range 5 {
		five = append(five, map[string]any{"file_id": dx})
	}
	if r := x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Too many images", "images": five}); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("five images: %s", r.Raw)
	}
	if r := x.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Secret in alt",
		"images": []map[string]any{{"file_id": dx, "alt_text": "card 4111 1111 1111 1111"}}}); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("card number in alt text: %s", r.Raw)
	}
	// The server refuses a photo that still records where it was taken.
	gps := gpsJPEG(t)
	intent := intentFor(t, x.c, "community_media", "holiday.jpg", gps)
	expectDetail(t, putContent(t, x.c, intent, gps), http.StatusUnprocessableEntity, "location_metadata")
	// community_media takes images only.
	if r := x.c.Do(t, http.MethodPost, "/files/upload-intent", map[string]any{"purpose": "community_media", "filename": "doc.pdf",
		"content_type": "application/pdf", "size_bytes": 100}); r.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("pdf community media: %d", r.Status)
	}

	d1 := uploadMedia(t, m.c, "d.png", mediaPNG(t, 8, 2))

	// Editing: leaving images out keeps them; a list replaces them (order,
	// alt text) and images taken off are deleted.
	e := m.c.Do(t, http.MethodPatch, "/posts/"+pid, map[string]any{"title": "Weekly meal prep (updated)"}).Expect(t, http.StatusOK).Data()
	if len(images(e)) != 3 {
		t.Fatalf("edit without images changed them: %v", e["images"])
	}
	e = m.c.Do(t, http.MethodPatch, "/posts/"+pid, map[string]any{"title": "Weekly meal prep (updated)", "images": []map[string]any{
		{"file_id": c, "alt_text": "Shopping list"}, {"file_id": a, "alt_text": "Rice and dal"}, {"file_id": d1}}}).Expect(t, http.StatusOK).Data()
	got = images(e)
	if len(got) != 3 || got[0]["file_id"] != c || got[1]["file_id"] != a || got[1]["alt_text"] != "Rice and dal" || got[2]["file_id"] != d1 {
		t.Fatalf("edited images = %v", got)
	}
	s.RunJobs(t)
	m.c.Do(t, http.MethodGet, "/files/"+b, nil).Expect(t, http.StatusNotFound) // taken off → deleted
	if st := accessStatus(t, out.c, b); st != http.StatusNotFound {
		t.Fatalf("removed image still readable: %d", st)
	}
	e = m.c.Do(t, http.MethodPatch, "/posts/"+pid, map[string]any{"title": "Weekly meal prep (text only)", "images": []any{}}).Expect(t, http.StatusOK).Data()
	if len(images(e)) != 0 || e["image_count"].(float64) != 0 {
		t.Fatalf("[] kept images: %v", e)
	}

	// Private community: members only.
	priv := createCommunity(t, o, map[string]any{"name": "Private Pantry", "visibility": "private"})["id"].(string)
	pm := uploadMedia(t, o.c, "pantry.png", mediaPNG(t, 9, 9))
	pp := post(t, o, priv, map[string]any{"title": "Pantry shelves", "images": []map[string]any{{"file_id": pm, "alt_text": "Jars"}}})
	if st := accessStatus(t, out.c, pm); st != http.StatusNotFound {
		t.Fatalf("outsider reads a private community's image: %d", st)
	}
	out.c.Do(t, http.MethodPost, "/communities/"+priv+"/join", nil).Expect(t, http.StatusOK)
	if st := accessStatus(t, out.c, pm); st != http.StatusNotFound {
		t.Fatalf("pending member reads a private community's image: %d", st)
	}
	o.c.Do(t, http.MethodPost, "/communities/"+priv+"/members/"+out.id+"/approve", nil).Expect(t, http.StatusOK)
	if st := accessStatus(t, out.c, pm); st != http.StatusOK {
		t.Fatalf("approved member cannot read the image: %d", st)
	}
	out.c.Do(t, http.MethodPost, "/communities/"+priv+"/leave", nil).Expect(t, http.StatusOK)
	if st := accessStatus(t, out.c, pm); st != http.StatusNotFound {
		t.Fatalf("former member still reads the image: %d", st)
	}
	_ = pp
}

func TestCommunityMediaModerationHideRemoveRestore(t *testing.T) {
	s := apitest.New(t, nil)
	o := newPerson(t, s, "modowner", nil)
	m := newPerson(t, s, "modauthor", nil)
	viewer := newPerson(t, s, "modviewer", nil)
	reporter := newPerson(t, s, "modreporter", nil)
	staff := newPerson(t, s, "modstaff", nil)
	s.Env.ExecWorker(t, `update users set platform_role = 'support' where id = $1`, staff.id)
	seasoned(t, s, m)
	cid := createCommunity(t, o, map[string]any{"name": "Debt Snowball Club"})["id"].(string)
	for _, p := range []person{m, viewer, reporter} {
		p.c.Do(t, http.MethodPost, "/communities/"+cid+"/join", nil).Expect(t, http.StatusOK)
	}
	img := uploadMedia(t, m.c, "proof.png", mediaPNG(t, 4, 4))
	img2 := uploadMedia(t, m.c, "proof2.png", mediaPNG(t, 4, 5))
	pid := post(t, m, cid, map[string]any{"title": "Paid off my card", "images": []map[string]any{
		{"file_id": img, "alt_text": "Statement showing zero"}, {"file_id": img2}}})["id"].(string)

	// A report: moderators see the post's images in the queue; the reporter does not.
	reporter.c.Do(t, http.MethodPost, "/posts/"+pid+"/reports", map[string]any{"reason": "spam"}).Expect(t, http.StatusCreated)
	q := o.c.Do(t, http.MethodGet, "/communities/"+cid+"/moderation/reports", nil).Expect(t, http.StatusOK).List()
	if len(q) != 1 {
		t.Fatalf("queue = %v", q)
	}
	ri, _ := q[0].(map[string]any)["images"].([]any)
	if len(ri) != 2 || ri[0].(map[string]any)["file_id"] != img || ri[0].(map[string]any)["alt_text"] != "Statement showing zero" {
		t.Fatalf("report images = %v", q[0])
	}
	if mine := reporter.c.Do(t, http.MethodGet, "/content-reports", nil).Expect(t, http.StatusOK).List(); mine[0].(map[string]any)["images"] != nil {
		t.Fatalf("reporter sees report images: %v", mine[0])
	}

	act := func(action string) {
		t.Helper()
		o.c.Do(t, http.MethodPost, "/communities/"+cid+"/moderation/actions", map[string]any{"action": action, "target_type": "post",
			"target_id": pid, "reason": "Under review"}).Expect(t, http.StatusOK)
	}
	expect := func(state string, want map[string]int) {
		t.Helper()
		for who, p := range map[string]person{"author": m, "viewer": viewer, "moderator": o, "staff": staff} {
			if st := accessStatus(t, p.c, img); st != want[who] {
				t.Fatalf("%s: %s access = %d, want %d", state, who, st, want[who])
			}
		}
	}
	expect("published", map[string]int{"author": 200, "viewer": 200, "moderator": 200, "staff": 200})

	// Hidden: the author and moderators only.
	act("hide")
	expect("hidden", map[string]int{"author": 200, "viewer": 404, "moderator": 200, "staff": 200})
	if p := m.c.Do(t, http.MethodGet, "/posts/"+pid, nil).Expect(t, http.StatusOK).Data(); len(images(p)) != 2 || p["status"] != "hidden" {
		t.Fatalf("author's hidden post = %v", p)
	}
	if fp := feedPost(t, viewer.c, cid, pid); fp != nil {
		t.Fatalf("viewer sees the hidden post: %v", fp)
	}
	if r := m.c.Do(t, http.MethodPatch, "/posts/"+pid, map[string]any{"title": "Paid off my card", "images": []any{}}); r.ErrorCode() != "DOMAIN_RULE_VIOLATION" {
		t.Fatalf("editing images of a hidden post: %s", r.Raw)
	}

	// Removed: moderators and staff only. The author's post shows the count
	// without the images (they keep their own upload as its owner).
	act("restore")
	act("remove")
	expect("removed", map[string]int{"author": 200, "viewer": 404, "moderator": 200, "staff": 200})
	ap := m.c.Do(t, http.MethodGet, "/posts/"+pid, nil).Expect(t, http.StatusOK).Data()
	if len(images(ap)) != 0 || ap["image_count"].(float64) != 2 {
		t.Fatalf("author's removed post = %v", ap)
	}
	if mp := o.c.Do(t, http.MethodGet, "/posts/"+pid, nil).Expect(t, http.StatusOK).Data(); len(images(mp)) != 2 {
		t.Fatalf("moderator's removed post = %v", mp)
	}
	if fp := feedPost(t, staff.c, cid, pid); fp == nil || len(images(fp)) != 2 {
		t.Fatalf("staff view of the removed post = %v", fp)
	}
	resp, _ := signedDownload(t, s, img, viewer.id)
	if resp.StatusCode == http.StatusOK {
		t.Fatal("removed post's image downloadable by a member with a signed link")
	}

	// Restored: everyone who sees the post reads the images again.
	act("restore")
	expect("restored", map[string]int{"author": 200, "viewer": 200, "moderator": 200, "staff": 200})
	if fp := feedPost(t, viewer.c, cid, pid); fp == nil || len(images(fp)) != 2 {
		t.Fatalf("restored post images = %v", fp)
	}
}

func TestCommunityMediaDeletionAndExport(t *testing.T) {
	s := apitest.New(t, nil)
	o := newPerson(t, s, "delowner", nil)
	m := newPerson(t, s, "delauthor", nil)
	seasoned(t, s, m)
	cid := createCommunity(t, o, map[string]any{"name": "Thrift Finds"})["id"].(string)
	m.c.Do(t, http.MethodPost, "/communities/"+cid+"/join", nil).Expect(t, http.StatusOK)
	keep := uploadMedia(t, m.c, "keep.png", mediaPNG(t, 3, 4))
	gone := uploadMedia(t, m.c, "gone.png", mediaPNG(t, 4, 6))
	post(t, m, cid, map[string]any{"title": "Second-hand desk", "images": []map[string]any{{"file_id": keep, "alt_text": "Oak desk"}}})
	pid := post(t, m, cid, map[string]any{"title": "Free bookshelf", "images": []map[string]any{{"file_id": gone, "alt_text": "Bookshelf"}}})["id"].(string)

	// The export lists the images (order, alt text) and their files.
	m.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := m.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := m.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := m.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1)) //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	sections := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		sections[f.Name] = string(b)
	}
	if media := sections["community_post_media.json"]; !strings.Contains(media, "Oak desk") || !strings.Contains(media, keep) || !strings.Contains(media, gone) {
		t.Fatalf("community_post_media.json = %s", media)
	}
	if !strings.Contains(sections["files.json"], keep) || strings.Contains(sections["files.json"], "object_key") {
		t.Fatalf("files.json = %s", sections["files.json"])
	}

	// Deleting the post deletes its images (durable files.delete job).
	m.c.Do(t, http.MethodDelete, "/posts/"+pid, nil).Expect(t, http.StatusOK)
	if st := accessStatus(t, o.c, gone); st != http.StatusNotFound {
		t.Fatalf("deleted post's image readable: %d", st)
	}
	s.RunJobs(t)
	m.c.Do(t, http.MethodGet, "/files/"+gone, nil).Expect(t, http.StatusNotFound)
	var status string
	if err := s.Env.Worker.Pool.QueryRow(t.Context(), `select status from files where id = $1`, gone).Scan(&status); err != nil || status != "deleted" {
		t.Fatalf("file status after the job = %q (%v)", status, err)
	}
	if st := accessStatus(t, o.c, keep); st != http.StatusOK {
		t.Fatalf("other post's image lost: %d", st)
	}
}

func TestCommunityMediaRequiresCleanScan(t *testing.T) {
	clamd := clamdtest.Start(t)
	s := apitest.New(t, map[string]string{"FILE_SCAN_CLAMD_ADDR": clamd.Addr})
	o := newPerson(t, s, "scanmediaowner", nil)
	cid := createCommunity(t, o, map[string]any{"name": "Scanned Snaps"})["id"].(string)

	clean := uploadMedia(t, o.c, "clean.png", mediaPNG(t, 5, 5))
	expectDetail(t, o.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Still scanning",
		"images": []map[string]any{{"file_id": clean}}}), http.StatusConflict, "file_scan_pending")
	// The EICAR test string after a valid PNG: an image to the sniffer, malware to clamd.
	infected := uploadMedia(t, o.c, "infected.png", append(mediaPNG(t, 6, 6), []byte(clamdtest.EICAR)...))
	s.RunJobs(t)
	expectDetail(t, o.c.Do(t, http.MethodPost, "/communities/"+cid+"/posts", map[string]any{"title": "Infected image",
		"images": []map[string]any{{"file_id": infected}}}), http.StatusConflict, "file_infected")
	p := post(t, o, cid, map[string]any{"title": "Clean image", "images": []map[string]any{{"file_id": clean}}})
	if len(images(p)) != 1 {
		t.Fatalf("clean image not attached: %v", p)
	}
}
