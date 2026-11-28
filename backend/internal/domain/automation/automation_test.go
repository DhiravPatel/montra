package automation

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ref() *uuid.UUID {
	id := uuid.New()
	return &id
}

func txn() Txn {
	acct, merchant, cat, pm, tag := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	return Txn{ID: uuid.New(), Type: "expense", Source: "manual", Currency: "INR", Amount: 45000, Description: "SWIGGY  Order 123",
		AccountID: acct, MerchantID: &merchant, CategoryID: &cat, PaymentMethodID: &pm, Tags: []uuid.UUID{tag},
		LocalDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), // a Saturday
		Manual:    map[string]bool{}}
}

func TestConditionMatchingIsLiteralAndCaseInsensitive(t *testing.T) {
	x := txn()
	other := uuid.New()
	cases := []struct {
		name string
		c    Condition
		want bool
	}{
		{"contains folds case and spaces", Condition{Field: FieldDescription, Operator: OpContains, Text: "swiggy order"}, true},
		{"contains misses", Condition{Field: FieldDescription, Operator: OpContains, Text: "zomato"}, false},
		{"starts with", Condition{Field: FieldDescription, Operator: OpStartsWith, Text: "Swig"}, true},
		{"starts with is not contains", Condition{Field: FieldDescription, Operator: OpStartsWith, Text: "order"}, false},
		{"equals whole text", Condition{Field: FieldDescription, Operator: OpEquals, Text: "swiggy order 123"}, true},
		{"equals partial", Condition{Field: FieldDescription, Operator: OpEquals, Text: "swiggy"}, false},
		{"regex characters are literal", Condition{Field: FieldDescription, Operator: OpContains, Text: "s.*y"}, false},
		{"merchant is", Condition{Field: FieldMerchant, Operator: OpIs, RefID: x.MerchantID}, true},
		{"merchant is other", Condition{Field: FieldMerchant, Operator: OpIs, RefID: &other}, false},
		{"merchant is not", Condition{Field: FieldMerchant, Operator: OpIsNot, RefID: &other}, true},
		{"amount between inclusive", Condition{Field: FieldAmount, Operator: OpBetween, Currency: "INR", Amount: 45000, AmountTo: 50000}, true},
		{"amount between other currency", Condition{Field: FieldAmount, Operator: OpBetween, Currency: "USD", Amount: 1, AmountTo: 900000}, false},
		{"amount equals", Condition{Field: FieldAmount, Operator: OpEquals, Currency: "INR", Amount: 45000}, true},
		{"amount above is strict", Condition{Field: FieldAmount, Operator: OpAbove, Currency: "INR", Amount: 45000}, false},
		{"amount below", Condition{Field: FieldAmount, Operator: OpBelow, Currency: "INR", Amount: 45001}, true},
		{"type is", Condition{Field: FieldType, Operator: OpIs, Value: "expense"}, true},
		{"type is income", Condition{Field: FieldType, Operator: OpIs, Value: "income"}, false},
		{"account is", Condition{Field: FieldAccount, Operator: OpIs, RefID: &x.AccountID}, true},
		{"category is", Condition{Field: FieldCategory, Operator: OpIs, RefID: x.CategoryID}, true},
		{"category is uncategorized", Condition{Field: FieldCategory, Operator: OpIsUncategorized}, false},
		{"tag has", Condition{Field: FieldTag, Operator: OpHas, RefID: &x.Tags[0]}, true},
		{"tag lacks", Condition{Field: FieldTag, Operator: OpLacks, RefID: &other}, true},
		{"payment method is", Condition{Field: FieldPaymentMethod, Operator: OpIs, RefID: x.PaymentMethodID}, true},
		{"saturday is 6", Condition{Field: FieldDayOfWeek, Operator: OpIs, Day: 6}, true},
		{"not sunday", Condition{Field: FieldDayOfWeek, Operator: OpIs, Day: 7}, false},
		{"day of month", Condition{Field: FieldDayOfMonth, Operator: OpIs, Day: 14}, true},
		{"day of month between", Condition{Field: FieldDayOfMonth, Operator: OpBetween, Day: 10, DayTo: 15}, true},
		{"day of month outside", Condition{Field: FieldDayOfMonth, Operator: OpBetween, Day: 1, DayTo: 5}, false},
		{"currency is", Condition{Field: FieldCurrency, Operator: OpIs, Value: "INR"}, true},
		{"source is", Condition{Field: FieldSource, Operator: OpIs, Value: "manual"}, true},
		{"source is import", Condition{Field: FieldSource, Operator: OpIs, Value: "import"}, false},
	}
	for _, tc := range cases {
		if got := tc.c.Matches(&x); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	none := txn()
	none.CategoryID, none.MerchantID, none.Description = nil, nil, ""
	if !(Condition{Field: FieldCategory, Operator: OpIsUncategorized}).Matches(&none) {
		t.Error("uncategorized must match a transaction without a category")
	}
	if !(Condition{Field: FieldMerchant, Operator: OpIsNot, RefID: &other}).Matches(&none) {
		t.Error("merchant is not must match a transaction without a merchant")
	}
	if (Condition{Field: FieldDescription, Operator: OpContains, Text: "a"}).Matches(&none) {
		t.Error("an empty description never matches")
	}
}

func TestAllAndAny(t *testing.T) {
	x := txn()
	yes := Condition{Field: FieldType, Operator: OpIs, Value: "expense"}
	no := Condition{Field: FieldType, Operator: OpIs, Value: "income"}
	if !(Definition{MatchMode: MatchAll, Conditions: []Condition{yes, yes}}).Matches(&x) {
		t.Error("all true must match")
	}
	if (Definition{MatchMode: MatchAll, Conditions: []Condition{yes, no}}).Matches(&x) {
		t.Error("all with one false must not match")
	}
	if !(Definition{MatchMode: MatchAny, Conditions: []Condition{no, yes}}).Matches(&x) {
		t.Error("any with one true must match")
	}
	if (Definition{MatchMode: MatchAny, Conditions: []Condition{no, no}}).Matches(&x) {
		t.Error("any with none true must not match")
	}
	if (Definition{MatchMode: MatchAll}).Matches(&x) {
		t.Error("a rule without conditions never matches")
	}
}

func env(x Txn, cats ...uuid.UUID) Env {
	e := Env{Categories: map[uuid.UUID]CategoryInfo{}, Merchants: map[uuid.UUID]bool{}, Tags: map[uuid.UUID]bool{},
		Envelopes: map[uuid.UUID]EnvelopeInfo{}, Groups: map[uuid.UUID]bool{}, Reimbursements: true, EnvelopesOn: true, GroupsOn: true}
	for _, c := range cats {
		e.Categories[c] = CategoryInfo{Kind: "expense", Active: true}
	}
	_ = x
	return e
}

func always() []Condition { return []Condition{{Field: FieldType, Operator: OpIs, Value: "expense"}} }

func TestPlanChangesOnlyWhatDiffersAndUpdatesState(t *testing.T) {
	x := txn()
	groceries, food := uuid.New(), *x.CategoryID
	newMerchant, tagNew := uuid.New(), uuid.New()
	e := env(x, groceries, food)
	e.Merchants[newMerchant] = true
	e.Tags[tagNew] = true
	d := Definition{MatchMode: MatchAll, Conditions: always(), Sources: Sources, Actions: []Action{
		{Kind: ActSetCategory, RefID: &groceries},
		{Kind: ActSetMerchant, RefID: &newMerchant},
		{Kind: ActAddTags, TagIDs: []uuid.UUID{tagNew, x.Tags[0]}},
		{Kind: ActAppendNote, Text: "Checked"},
	}}
	o := Plan(d, &x, e)
	if !o.Matched || len(o.Changes) != 4 || len(o.Skips) != 0 {
		t.Fatalf("outcome = %+v", o)
	}
	if *o.Changes[0].Old.ID != food || *o.Changes[0].New.ID != groceries || *x.CategoryID != groceries {
		t.Fatalf("category change = %+v", o.Changes[0])
	}
	if o.Changes[2].Field != ChangeTag || *o.Changes[2].TagID != tagNew || !slices.Contains(x.Tags, tagNew) || !x.RuleTags[tagNew] {
		t.Fatalf("tag change = %+v", o.Changes[2])
	}
	if x.Notes != "Checked" || o.Changes[3].Old.Text != nil || *o.Changes[3].New.Text != "Checked" {
		t.Fatalf("notes = %q (%+v)", x.Notes, o.Changes[3])
	}
	// The same rule again changes nothing: values already match and the
	// note is already there.
	again := Plan(d, &x, e)
	if !again.Matched || again.Changed() || len(again.Skips) != 0 {
		t.Fatalf("second plan = %+v", again)
	}
	// Appending to existing notes keeps them.
	x.Notes = "Dinner with Asha"
	d2 := Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{{Kind: ActAppendNote, Text: "Work"}}}
	o2 := Plan(d2, &x, e)
	if x.Notes != "Dinner with Asha\nWork" || *o2.Changes[0].Old.Text != "Dinner with Asha" {
		t.Fatalf("appended notes = %q", x.Notes)
	}
	x.Notes = strings.Repeat("a", MaxNotesRunes-2)
	if o3 := Plan(Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{{Kind: ActAppendNote, Text: "long"}}}, &x, e); len(o3.Skips) != 1 ||
		o3.Skips[0].Reason != SkipNotesTooLong {
		t.Fatalf("notes over the limit = %+v", o3)
	}
}

func TestManualValuesArePreservedUnlessTheRuleOverwrites(t *testing.T) {
	x := txn()
	groceries, newMerchant := uuid.New(), uuid.New()
	e := env(x, groceries)
	e.Merchants[newMerchant] = true
	x.Manual = map[string]bool{ManualCategory: true, ManualMerchant: true, ManualTags: true, ManualNotes: true}
	d := Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{
		{Kind: ActSetCategory, RefID: &groceries},
		{Kind: ActSetMerchant, RefID: &newMerchant},
		{Kind: ActRemoveTags, TagIDs: []uuid.UUID{x.Tags[0]}},
		{Kind: ActAppendNote, Text: "Note"}, // appending never loses the person's text
	}}
	before := x.Clone()
	o := Plan(d, &x, e)
	if len(o.Skips) != 3 || len(o.Changes) != 1 || o.Changes[0].Field != ChangeNotes {
		t.Fatalf("manual outcome = %+v", o)
	}
	for _, s := range o.Skips {
		if s.Reason != SkipManualValue {
			t.Fatalf("skip = %+v", s)
		}
	}
	if *x.CategoryID != *before.CategoryID || *x.MerchantID != *before.MerchantID || len(x.Tags) != 1 {
		t.Fatal("manual values changed")
	}
	d.OverwriteManual = true
	y := before.Clone()
	o = Plan(d, &y, e)
	if len(o.Skips) != 0 || len(o.Changes) != 4 || *y.CategoryID != groceries || len(y.Tags) != 0 {
		t.Fatalf("overwrite outcome = %+v", o)
	}
	// A tag a rule added may be removed by a rule even after a manual tag edit.
	z := before.Clone()
	z.RuleTags = map[uuid.UUID]bool{z.Tags[0]: true}
	d.OverwriteManual = false
	if o := Plan(Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{{Kind: ActRemoveTags, TagIDs: z.Tags}}}, &z, e); len(o.Changes) != 1 {
		t.Fatalf("rule tag removal = %+v", o)
	}
}

func TestUnavailableTargetsAreSkippedWithReasons(t *testing.T) {
	x := txn()
	archived, income, gone, tagArchived := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e := env(x)
	e.Categories[archived] = CategoryInfo{Kind: "expense", Active: false}
	e.Categories[income] = CategoryInfo{Kind: "income", Active: true}
	cases := []struct {
		a      Action
		reason string
	}{
		{Action{Kind: ActSetCategory, RefID: &archived}, SkipCategoryUnavailable},
		{Action{Kind: ActSetCategory, RefID: &income}, SkipCategoryTypeMismatch},
		{Action{Kind: ActSetMerchant, RefID: &gone}, SkipMerchantUnavailable},
		{Action{Kind: ActAddTags, TagIDs: []uuid.UUID{tagArchived}}, SkipTagUnavailable},
	}
	for _, tc := range cases {
		y := x.Clone()
		o := Plan(Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{tc.a}}, &y, e)
		if len(o.Skips) != 1 || o.Skips[0].Reason != tc.reason || o.Changed() {
			t.Errorf("%s: %+v", tc.a.Kind, o)
		}
	}
}

func TestReimbursableEnvelopeGroupAndNotify(t *testing.T) {
	x := txn()
	envelope, otherEnvelope, group := uuid.New(), uuid.New(), uuid.New()
	e := env(x)
	e.Envelopes[envelope] = EnvelopeInfo{AccountID: x.AccountID, Active: true}
	e.Envelopes[otherEnvelope] = EnvelopeInfo{AccountID: uuid.New(), Active: true}
	e.Groups[group] = true
	d := Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{
		{Kind: ActMarkReimbursable, Text: "Acme Corp"},
		{Kind: ActAssignEnvelope, RefID: &envelope},
		{Kind: ActProposeGroup, RefID: &group, Split: SplitEqual},
		{Kind: ActNotify},
	}}
	// Without the hooks' state the actions are unavailable; not cash: no envelope.
	y := x.Clone()
	o := Plan(d, &y, Env{Categories: e.Categories, Groups: e.Groups, GroupsOn: true, Envelopes: e.Envelopes})
	if len(o.Skips) != 2 || o.Skips[0].Reason != SkipActionUnavailable || o.Skips[1].Reason != SkipActionUnavailable || len(o.Effects) != 2 {
		t.Fatalf("unavailable outcome = %+v", o)
	}
	y = x.Clone()
	y.Reimbursable, y.Envelope = &Reimbursable{}, &Envelope{}
	o = Plan(d, &y, e)
	if len(o.Skips) != 1 || o.Skips[0].Reason != SkipNotCashAccount {
		t.Fatalf("non-cash outcome = %+v", o)
	}
	y = x.Clone()
	y.CashAccount = true
	y.Reimbursable, y.Envelope = &Reimbursable{}, &Envelope{}
	o = Plan(d, &y, e)
	if len(o.Skips) != 0 || len(o.Changes) != 2 || len(o.Effects) != 2 {
		t.Fatalf("cash outcome = %+v", o)
	}
	if !y.Reimbursable.Marked || y.Reimbursable.Payer != "Acme Corp" || !y.Envelope.ByRule || *y.Envelope.ID != envelope {
		t.Fatalf("state = %+v %+v", y.Reimbursable, y.Envelope)
	}
	if o.Effects[0].Kind != ActProposeGroup || *o.Effects[0].GroupID != group || o.Effects[1].Kind != ActNotify {
		t.Fatalf("effects = %+v", o.Effects)
	}
	// Proposed once: the same group is not proposed again.
	o = Plan(d, &y, e)
	if len(o.Effects) != 1 || o.Skips[0].Reason != SkipAlreadyProposed {
		t.Fatalf("second outcome = %+v", o)
	}
	// A mark or envelope the person chose is kept.
	z := x.Clone()
	z.CashAccount = true
	z.Reimbursable = &Reimbursable{Marked: true, Payer: "Client X"}
	z.Envelope = &Envelope{Explicit: true}
	o = Plan(Definition{MatchMode: MatchAll, Conditions: always(), Actions: d.Actions[:2]}, &z, e)
	if len(o.Skips) != 2 || o.Skips[0].Reason != SkipManualValue || o.Skips[1].Reason != SkipManualValue {
		t.Fatalf("manual mark outcome = %+v", o)
	}
	// The envelope must belong to the transaction's account; income can't be reimbursable.
	w := x.Clone()
	w.CashAccount, w.Type = true, "income"
	w.Reimbursable, w.Envelope = &Reimbursable{}, &Envelope{}
	o = Plan(Definition{MatchMode: MatchAll, Conditions: []Condition{{Field: FieldType, Operator: OpIs, Value: "income"}}, Actions: []Action{
		{Kind: ActMarkReimbursable, Text: "Acme"}, {Kind: ActAssignEnvelope, RefID: &otherEnvelope}, {Kind: ActProposeGroup, RefID: &group}}}, &w, e)
	if len(o.Skips) != 3 || o.Skips[0].Reason != SkipNotAnExpense || o.Skips[1].Reason != SkipEnvelopeOtherAccount || o.Skips[2].Reason != SkipNotAnExpense {
		t.Fatalf("income outcome = %+v", o)
	}
	// Past runs never notify.
	e.Past = true
	p := x.Clone()
	if o := Plan(Definition{MatchMode: MatchAll, Conditions: always(), Actions: []Action{{Kind: ActNotify}}}, &p, e); len(o.Effects) != 0 ||
		o.Skips[0].Reason != SkipNotForPast {
		t.Fatalf("past notify = %+v", o)
	}
}

func TestRunRespectsOrderSourcesTriggersAndStop(t *testing.T) {
	x := txn()
	a, b := uuid.New(), uuid.New()
	e := env(x, a, b)
	first := Rule{ID: uuid.New(), Name: "first", Definition: Definition{MatchMode: MatchAll, Conditions: always(), Sources: Sources,
		Actions: []Action{{Kind: ActSetCategory, RefID: &a}}}}
	second := Rule{ID: uuid.New(), Name: "second", Definition: Definition{MatchMode: MatchAll, Sources: Sources,
		Conditions: []Condition{{Field: FieldCategory, Operator: OpIs, RefID: &a}}, // sees the first rule's change
		Actions:    []Action{{Kind: ActSetCategory, RefID: &b}}}}
	y := x.Clone()
	got := Run([]Rule{first, second}, &y, TriggerCreated, e)
	if len(got) != 2 || *y.CategoryID != b || *got[1].Outcome.Changes[0].Old.ID != a {
		t.Fatalf("ordered run = %+v", got)
	}
	// Reversed order: the second rule no longer matches when it runs first.
	y = x.Clone()
	got = Run([]Rule{second, first}, &y, TriggerCreated, e)
	if len(got) != 1 || got[0].Rule.Name != "first" || *y.CategoryID != a {
		t.Fatalf("reversed run = %+v", got)
	}
	// Stop processing skips the remaining rules.
	stop := first
	stop.Actions = append(slices.Clone(first.Actions), Action{Kind: ActStopProcessing})
	y = x.Clone()
	got = Run([]Rule{stop, second}, &y, TriggerCreated, e)
	if len(got) != 1 || !got[0].Outcome.Stop || *y.CategoryID != a {
		t.Fatalf("stopped run = %+v", got)
	}
	// Source filters and the edit trigger.
	imp := first
	imp.Sources = []string{"import"}
	y = x.Clone()
	if got := Run([]Rule{imp}, &y, TriggerCreated, e); len(got) != 0 {
		t.Fatal("a rule for imports must not run on a manual transaction")
	}
	if got := Run([]Rule{first}, &y, TriggerEdited, e); len(got) != 0 {
		t.Fatal("a rule without run_on_edit must not run on edits")
	}
	onEdit := first
	onEdit.RunOnEdit = true
	if got := Run([]Rule{onEdit}, &y, TriggerEdited, e); len(got) != 1 {
		t.Fatal("run_on_edit rules run on edits")
	}
}

func TestValidate(t *testing.T) {
	cat := ref()
	good := Definition{Conditions: []Condition{{Field: FieldDescription, Operator: OpContains, Text: "  Uber  ", RefID: ref()}},
		Actions: []Action{{Kind: ActSetCategory, RefID: cat, Text: "ignored"}, {Kind: ActStopProcessing}}, Sources: []string{"manual", "import"}}
	if p := good.Validate(); len(p) != 0 {
		t.Fatalf("problems = %+v", p)
	}
	if good.MatchMode != MatchAll || good.Conditions[0].Text != "Uber" || good.Conditions[0].RefID != nil || good.Actions[0].Text != "" {
		t.Fatalf("normalized = %+v", good)
	}
	bad := Definition{MatchMode: "most", Sources: []string{"manual", "manual", "email"},
		Conditions: []Condition{
			{Field: FieldDescription, Operator: OpIs, Text: "x"},
			{Field: FieldAmount, Operator: OpBetween, Currency: "INR", Amount: 500, AmountTo: 100},
			{Field: FieldDayOfMonth, Operator: OpIs, Day: 32},
			{Field: FieldDescription, Operator: OpContains, Text: "4111 1111 1111 1111"},
			{Field: "colour", Operator: OpIs},
		},
		Actions: []Action{{Kind: ActStopProcessing}, {Kind: ActSetCategory}, {Kind: ActSetCategory, RefID: cat}, {Kind: ActProposeGroup, RefID: ref(), Split: "shares"},
			{Kind: ActAppendNote, Text: strings.Repeat("n", MaxNoteRunes+1)}}}
	got := map[string]string{}
	for _, p := range bad.Validate() {
		got[p.Field] = p.Code
	}
	want := map[string]string{
		"match_mode": CodeInvalid, "sources[1]": CodeInvalid, "sources[2]": CodeInvalid,
		"conditions[0].operator": CodeUnsupported, "conditions[1].amount_to": CodeRangeOrder, "conditions[2].day": CodeOutOfRange,
		"conditions[3].text": CodeContainsSecret, "conditions[4].field": CodeInvalid,
		"actions[0].kind": CodeStopNotLast, "actions[1].ref_id": CodeRequired, "actions[2].kind": CodeDuplicateAction,
		"actions[3].split": CodeInvalid, "actions[4].text": CodeTooLong,
	}
	for f, c := range want {
		if got[f] != c {
			t.Errorf("%s: got %q, want %q (all: %v)", f, got[f], c, got)
		}
	}
	tooMany := Definition{Sources: Sources, Actions: []Action{{Kind: ActNotify}}}
	for i := 0; i <= MaxConditions; i++ {
		tooMany.Conditions = append(tooMany.Conditions, Condition{Field: FieldType, Operator: OpIs, Value: "expense"})
	}
	if p := tooMany.Validate(); len(p) != 1 || p[0].Code != CodeTooMany {
		t.Fatalf("too many conditions = %+v", p)
	}
	empty := Definition{Sources: nil}
	codes := map[string]string{}
	for _, p := range empty.Validate() {
		codes[p.Field] = p.Code
	}
	if codes["sources"] != CodeRequired || codes["conditions"] != CodeRequired || codes["actions"] != CodeRequired {
		t.Fatalf("empty = %v", codes)
	}
}

func TestValueEqual(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	s := "x"
	if !(Value{ID: &a}).Equal(Value{ID: &a}) || (Value{ID: &a}).Equal(Value{ID: &b}) || (Value{ID: &a}).Equal(Value{}) {
		t.Fatal("id equality")
	}
	if !(Value{Text: &s}).Equal(Value{Text: &s}) || (Value{Text: &s}).Equal(Value{}) || !(Value{}).Equal(Value{}) {
		t.Fatal("text equality")
	}
}
