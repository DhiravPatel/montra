package lendborrow

import "testing"

// The server never sends display text of its own for the other person:
// party_kind says what to show and the name comes only when one exists.
func TestPartyRef(t *testing.T) {
	asha := "Asha"
	for _, c := range []struct {
		name     *string
		deleted  bool
		kind     string
		wantName bool
		fallback string
	}{
		{&asha, false, PartyNamed, true, "Asha"},
		{nil, false, PartyMontraUser, false, unknownName},
		{nil, true, PartyDeleted, false, deletedName},
		{&asha, true, PartyDeleted, false, deletedName},
	} {
		r := partyRef(c.name, c.deleted)
		if r.PartyKind != c.kind || (r.Name != nil) != c.wantName || r.Deleted != c.deleted {
			t.Fatalf("partyRef(%v, %v) = %+v", c.name, c.deleted, r)
		}
		if c.wantName && *r.Name != *c.name {
			t.Fatalf("name: %q", *r.Name)
		}
		if got := fallbackName(c.name, c.deleted); got != c.fallback {
			t.Fatalf("fallbackName(%v, %v) = %q", c.name, c.deleted, got)
		}
	}
	e := LendBorrowTimelineEntryDTO{ActorName: &asha}
	e.setActor(true)
	if e.ActorKind != PartyDeleted || e.ActorName != nil {
		t.Fatalf("deleted actor: %+v", e)
	}
	e = LendBorrowTimelineEntryDTO{}
	e.setActor(false)
	if e.ActorKind != PartyMontraUser || e.ActorName != nil {
		t.Fatalf("hidden actor: %+v", e)
	}
}
