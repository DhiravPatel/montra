package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

func presetPath(gid string) string { return "/groups/" + gid + "/split-presets" }

// A saved split fills in group expenses: members share it, only its creator
// or an admin changes it, and it says when someone in it has left.
func TestGroupSplitPresets(t *testing.T) {
	s := apitest.New(t, nil)
	o, a, b, x := lbNew(t, s, "presetowner"), lbNew(t, s, "preseta"), lbNew(t, s, "presetb"), lbNew(t, s, "presetout")
	gid := shGroup(t, o, a, b)
	create := func(u lbUser, body map[string]any) *apitest.Response {
		return shDo(t, u.c, http.MethodPost, presetPath(gid), body, "Idempotency-Key", "sp-"+uuid.NewString())
	}
	rent := map[string]any{"name": "Rent", "split_method": "percentage", "members": []map[string]any{
		{"user_id": o.id, "value": "40"}, {"user_id": a.id, "value": "30"}, {"user_id": b.id, "value": "30.00"}}}

	// Validation: totals, members, duplicates.
	bad := map[string]any{"name": "Bad", "split_method": "percentage", "members": []map[string]any{{"user_id": o.id, "value": "40"}, {"user_id": a.id, "value": "50"}}}
	if r := create(a, bad); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Raw), "percentages_must_total_100") {
		t.Fatalf("90 %% accepted: %s", r.Raw)
	}
	outsider := map[string]any{"name": "Out", "split_method": "shares", "members": []map[string]any{{"user_id": x.id, "value": "1"}}}
	if r := create(a, outsider); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("non-member accepted: %s", r.Raw)
	}
	twice := map[string]any{"name": "Twice", "split_method": "shares", "members": []map[string]any{{"user_id": a.id, "value": "1"}, {"user_id": a.id, "value": "2"}}}
	if r := create(a, twice); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("duplicate person accepted: %s", r.Raw)
	}

	// Any member creates; the same key replays; names are unique in the group.
	key := "sp-" + uuid.NewString()
	p := shDo(t, a.c, http.MethodPost, presetPath(gid), rent, "Idempotency-Key", key).Expect(t, http.StatusCreated).Data()
	again := shDo(t, a.c, http.MethodPost, presetPath(gid), rent, "Idempotency-Key", key).Expect(t, http.StatusCreated).Data()
	if again["id"] != p["id"] || p["usable"] != true || p["can_manage"] != true || p["split_method"] != "percentage" {
		t.Fatalf("created = %v / replay %v", p, again)
	}
	if ms := p["members"].([]any); len(ms) != 3 || ms[2].(map[string]any)["value"] != "30.00" || ms[0].(map[string]any)["active"] != true {
		t.Fatalf("members = %v", ms)
	}
	if r := create(o, map[string]any{"name": " rent ", "split_method": "shares", "members": []map[string]any{{"user_id": o.id, "value": "1"}}}); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("duplicate name accepted: %s", r.Raw)
	}
	id := p["id"].(string)

	// Every member sees it; outsiders get 404 for everything.
	list := shDo(t, b.c, http.MethodGet, presetPath(gid), nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 || list[0].(map[string]any)["can_manage"] != false {
		t.Fatalf("b's list = %v", list)
	}
	for _, r := range []*apitest.Response{
		shDo(t, x.c, http.MethodGet, presetPath(gid), nil),
		shDo(t, x.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"name": "Mine", "version": 1}),
		shDo(t, x.c, http.MethodDelete, presetPath(gid)+"/"+id+"?version=1", nil),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("outsider got %d: %s", r.Status, r.Raw)
		}
	}
	// Another plain member cannot change it; the creator and an admin can.
	if r := shDo(t, b.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"name": "Mine", "version": 1}); r.Status != http.StatusForbidden {
		t.Fatalf("b renamed it: %s", r.Raw)
	}
	p = shDo(t, a.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"name": "Rent (flat)", "version": 1}).Expect(t, http.StatusOK).Data()
	if p["name"] != "Rent (flat)" || p["version"] != float64(2) || len(p["members"].([]any)) != 3 {
		t.Fatalf("renamed = %v", p)
	}
	if r := shDo(t, o.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"name": "Stale", "version": 1}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit: %s", r.Raw)
	}
	if r := shDo(t, o.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"split_method": "shares", "version": 2}); r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("method change without members: %s", r.Raw)
	}
	p = shDo(t, o.c, http.MethodPatch, presetPath(gid)+"/"+id, map[string]any{"split_method": "shares", "version": 2,
		"members": []map[string]any{{"user_id": o.id, "value": "2"}, {"user_id": a.id, "value": "1"}, {"user_id": b.id, "value": "1"}}}).
		Expect(t, http.StatusOK).Data()
	if p["split_method"] != "shares" || p["members"].([]any)[0].(map[string]any)["value"] != "2" {
		t.Fatalf("owner's change = %v", p)
	}

	// A percentage split someone left can no longer be applied as saved.
	pct := create(o, map[string]any{"name": "Groceries", "split_method": "percentage", "members": []map[string]any{
		{"user_id": o.id, "value": "50"}, {"user_id": b.id, "value": "50"}}}).Expect(t, http.StatusCreated).Data()
	shDo(t, b.c, http.MethodDelete, "/groups/"+gid+"/members/"+b.id, nil).Expect(t, http.StatusOK)
	byName := map[string]map[string]any{}
	for _, v := range shDo(t, a.c, http.MethodGet, presetPath(gid), nil).Expect(t, http.StatusOK).List() {
		m := v.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if g := byName["Groceries"]; g["usable"] != false || g["unusable_reason"] != "member_left" {
		t.Fatalf("groceries after b left = %v", g)
	}
	if r := byName["Rent (flat)"]; r["usable"] != true { // shares still work for whoever is left
		t.Fatalf("rent after b left = %v", r)
	}
	if r := shDo(t, b.c, http.MethodGet, presetPath(gid), nil); r.Status != http.StatusNotFound {
		t.Fatalf("former member still reads presets: %d", r.Status)
	}

	// Delete is versioned; it is in its creator's export.
	if r := shDo(t, a.c, http.MethodDelete, presetPath(gid)+"/"+pct["id"].(string)+"?version=1", nil); r.Status != http.StatusForbidden {
		t.Fatalf("a deleted o's preset: %s", r.Raw)
	}
	shDo(t, o.c, http.MethodDelete, presetPath(gid)+"/"+pct["id"].(string)+"?version=1", nil).Expect(t, http.StatusOK)
	if n := len(shDo(t, a.c, http.MethodGet, presetPath(gid), nil).Expect(t, http.StatusOK).List()); n != 1 {
		t.Fatalf("%d presets after delete", n)
	}
	export := shDo(t, a.c, http.MethodGet, "/me/export", nil)
	if export.Status == http.StatusOK && !strings.Contains(string(export.Raw), "group_split_presets") {
		t.Fatalf("export has no presets: %s", export.Raw)
	}
}

// The cap holds per group.
func TestGroupSplitPresetCap(t *testing.T) {
	s := apitest.New(t, nil)
	o, a := lbNew(t, s, "presetcap"), lbNew(t, s, "presetcapa")
	gid := shGroup(t, o, a)
	body := func(i int) map[string]any {
		return map[string]any{"name": "Split " + string(rune('A'+i)), "split_method": "shares",
			"members": []map[string]any{{"user_id": o.id, "value": "1"}, {"user_id": a.id, "value": "1"}}}
	}
	for i := 0; i < 20; i++ {
		shDo(t, o.c, http.MethodPost, presetPath(gid), body(i), "Idempotency-Key", "sp-"+uuid.NewString()).Expect(t, http.StatusCreated)
	}
	if r := shDo(t, a.c, http.MethodPost, presetPath(gid), body(21), "Idempotency-Key", "sp-"+uuid.NewString()); !strings.Contains(string(r.Raw), "record_limit_reached") {
		t.Fatalf("21st preset: %s", r.Raw)
	}
}
