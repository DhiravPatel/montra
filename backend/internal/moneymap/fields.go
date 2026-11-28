package moneymap

import (
	"strings"
	"time"

	"github.com/google/uuid"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/platform/apperr"
)

// MoneyMapFields is what a person types for one entry. Only the fields
// that fit the section are accepted; every text field is checked for
// secrets (422 contains_secret) and references keep the last 4 characters
// only (422 masked_only). The whole object is encrypted at rest.
type MoneyMapFields struct {
	Type        *string `json:"type,omitempty" maxLength:"40" doc:"Kind within the section, e.g. life (insurance), ppf (investments), home_loan (liabilities), locker (valuables), ca (people). See the section rules."`
	Label       *string `json:"label,omitempty" maxLength:"120" doc:"Name or label: account or policy label, what it is, or the person's name (people). Never a full number."`
	Institution *string `json:"institution,omitempty" maxLength:"120" doc:"Bank, insurer, platform or lender"`
	Branch      *string `json:"branch,omitempty" maxLength:"120" doc:"Branch label (lockers, accounts)"`
	Last4       *string `json:"last4,omitempty" maxLength:"40" doc:"Last 4 letters or digits of an account, card or policy number. Longer values answer 422 masked_only."`
	Nominee     *string `json:"nominee,omitempty" maxLength:"120" doc:"Nominee's name"`
	SumAssured  *string `json:"sum_assured,omitempty" maxLength:"60" doc:"Sum assured as a label, e.g. \"50 lakh\""`
	RenewalOn   *string `json:"renewal_on,omitempty" format:"date" doc:"Renewal date (insurance)"`
	Location    *string `json:"location,omitempty" maxLength:"200" doc:"Where the document or item is kept"`
	Role        *string `json:"role,omitempty" maxLength:"40" doc:"People: ca, insurance_agent, lawyer, employer_hr, financial_advisor, family, other"`
	Phone       *string `json:"phone,omitempty" maxLength:"24" doc:"People: a phone number they can be reached on"`
	Email       *string `json:"email,omitempty" maxLength:"254" doc:"People: an email address they can be reached on"`
	Frequency   *string `json:"frequency,omitempty" maxLength:"60" doc:"Recurring commitments you add by hand: how often, as a label"`
	Decision    *string `json:"decision,omitempty" enum:"continue,cancel,decide_later" doc:"Recurring commitments: what should happen to it"`
	Note        *string `json:"note,omitempty" maxLength:"1000" doc:"A note for your contacts"`
}

// Source types of pulled (live) entries.
const (
	SrcAccount       = "account"
	SrcBill          = "bill"
	SrcSubscription  = "subscription"
	SrcRecurringRule = "recurring_rule"
	SrcOwnedItem     = "owned_item"
	// SrcLoan is an open Loans & EMI Planner loan, included automatically
	// in Loans and liabilities (never pulled as an entry).
	SrcLoan = "loan"
	// SrcHolding is an active Investments & Net Worth holding, included
	// automatically in Investments (never pulled as an entry).
	SrcHolding = "holding"
	// SrcPolicy is an Insurance Tracker policy that has not ended, included
	// automatically in Insurance (never pulled as an entry).
	SrcPolicy = "policy"
)

// Types per section (manual entries).
var sectionTypes = map[string][]string{
	mm.SecAccounts:    {"savings", "current", "salary", "nri", "post_office", "wallet", "other"},
	mm.SecInsurance:   {"life", "health", "vehicle", "home", "other"},
	mm.SecInvestments: {"fd", "ppf", "epf", "mutual_funds", "stocks", "gold", "real_estate", "nps", "bonds", "other"},
	mm.SecLiabilities: {"home_loan", "car_loan", "personal_loan", "education_loan", "gold_loan", "credit_card", "informal", "other"},
	mm.SecOwedToMe:    {"informal", "deposit", "other"},
	mm.SecRecurring:   {"bill", "subscription", "premium", "rent", "sip", "other"},
	mm.SecValuables:   {"locker", "property_papers", "jewellery", "vehicle_papers", "documents", "other"},
}

var roles = []string{"ca", "insurance_agent", "lawyer", "employer_hr", "financial_advisor", "family", "other"}

// Fields each section accepts on manual entries.
var manualFields = map[string][]string{
	mm.SecAccounts:    {"type", "label", "institution", "branch", "last4", "nominee", "note"},
	mm.SecInsurance:   {"type", "label", "institution", "last4", "sum_assured", "nominee", "renewal_on", "location", "note"},
	mm.SecInvestments: {"type", "label", "institution", "last4", "nominee", "location", "note"},
	mm.SecLiabilities: {"type", "label", "institution", "last4", "note"},
	mm.SecOwedToMe:    {"type", "label", "note"},
	mm.SecRecurring:   {"type", "label", "frequency", "decision", "note"},
	mm.SecValuables:   {"type", "label", "institution", "branch", "location", "note"},
	mm.SecPeople:      {"role", "label", "phone", "email", "note"},
}

// Fields a pulled entry accepts (the live record supplies the rest).
var pulledFields = map[string][]string{
	SrcAccount:       {"nominee", "note"},
	SrcBill:          {"decision", "note"},
	SrcSubscription:  {"decision", "note"},
	SrcRecurringRule: {"decision", "note"},
	SrcOwnedItem:     {"location", "note"},
}

// Which source types a section can pull.
var sectionSources = map[string][]string{
	mm.SecAccounts:    {SrcAccount},
	mm.SecLiabilities: {SrcAccount},
	mm.SecRecurring:   {SrcBill, SrcSubscription, SrcRecurringRule},
	mm.SecValuables:   {SrcOwnedItem},
}

func in(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// set lists the fields that are present.
func (f MoneyMapFields) set() map[string]*string {
	return map[string]*string{"type": f.Type, "label": f.Label, "institution": f.Institution, "branch": f.Branch, "last4": f.Last4,
		"nominee": f.Nominee, "sum_assured": f.SumAssured, "renewal_on": f.RenewalOn, "location": f.Location, "role": f.Role,
		"phone": f.Phone, "email": f.Email, "frequency": f.Frequency, "decision": f.Decision, "note": f.Note}
}

func blank(p *string) bool { return p == nil || strings.TrimSpace(*p) == "" }

// validate cleans fields for a section (manual when sourceType is "").
func validate(section, sourceType string, f MoneyMapFields) (MoneyMapFields, error) {
	allowed := manualFields[section]
	if sourceType != "" {
		allowed = pulledFields[sourceType]
	}
	for name, v := range f.set() {
		if !blank(v) && !in(allowed, name) {
			return f, apperr.FieldCode("body.fields."+name, "field_not_allowed", "This section does not use this field.", map[string]string{"section": section})
		}
	}
	var out MoneyMapFields
	var err error
	text := func(name string, v *string, maxRunes int) *string {
		if err != nil {
			return nil
		}
		var c *string
		c, err = cleanText("body.fields."+name, v, maxRunes)
		return c
	}
	out.Label = text("label", f.Label, 120)
	out.Institution = text("institution", f.Institution, 120)
	out.Branch = text("branch", f.Branch, 120)
	out.Nominee = text("nominee", f.Nominee, 120)
	out.SumAssured = text("sum_assured", f.SumAssured, 60)
	out.Location = text("location", f.Location, 200)
	out.Frequency = text("frequency", f.Frequency, 60)
	out.Note = text("note", f.Note, 1000)
	if err != nil {
		return out, err
	}
	if !blank(f.Type) {
		t := strings.TrimSpace(*f.Type)
		if !in(sectionTypes[section], t) {
			return out, apperr.FieldCode("body.fields.type", "invalid_type", "Choose one of the kinds this section offers.", nil)
		}
		out.Type = &t
	}
	if !blank(f.Role) {
		r := strings.TrimSpace(*f.Role)
		if !in(roles, r) {
			return out, apperr.FieldCode("body.fields.role", "invalid_type", "Choose one of the roles offered.", nil)
		}
		out.Role = &r
	}
	if !blank(f.Last4) {
		l := strings.TrimSpace(*f.Last4)
		if !mm.Last4(l) {
			if mm.Secret(l) {
				return out, secretError("body.fields.last4")
			}
			return out, apperr.FieldCode("body.fields.last4", CodeMaskedOnly, "Keep only the last 4 letters or digits.", map[string]string{"max": "4"})
		}
		out.Last4 = &l
	}
	if !blank(f.Phone) {
		p := strings.TrimSpace(*f.Phone)
		if !mm.Phone(p) {
			// An identity, card or labelled number is a secret; anything else is
			// the wrong shape (9 or 11+ digits without a + could be an account
			// number, so they are refused too).
			if mm.PhoneSecret(p) {
				return out, secretError("body.fields.phone")
			}
			return out, apperr.FieldCode("body.fields.phone", "invalid_phone",
				"Enter 10 digits, or + and the country code (e.g. +91 22 2345 6789).", nil)
		}
		out.Phone = &p
	}
	if !blank(f.Email) {
		e := strings.TrimSpace(*f.Email)
		if !mm.Email(e) {
			return out, apperr.FieldCode("body.fields.email", "invalid_email", "Enter an email address.", nil)
		}
		if mm.Secret(e) {
			return out, secretError("body.fields.email")
		}
		out.Email = &e
	}
	if !blank(f.RenewalOn) {
		d := strings.TrimSpace(*f.RenewalOn)
		if _, err := parseDay(d); err != nil {
			return out, apperr.FieldCode("body.fields.renewal_on", "invalid_date", "Use a date like 2027-03-31.", nil)
		}
		out.RenewalOn = &d
	}
	if !blank(f.Decision) {
		d := strings.TrimSpace(*f.Decision)
		if !in([]string{"continue", "cancel", "decide_later"}, d) {
			return out, apperr.FieldCode("body.fields.decision", "invalid_type", "Choose continue, cancel or decide later.", nil)
		}
		out.Decision = &d
	}
	if sourceType == "" {
		switch section {
		case mm.SecPeople:
			if out.Label == nil {
				return out, apperr.FieldCode("body.fields.label", "required", "Enter their name.", nil)
			}
			if out.Phone == nil && out.Email == nil {
				return out, apperr.FieldCode("body.fields.phone", "required", "Enter a phone number or an email address.", nil)
			}
		case mm.SecInsurance, mm.SecInvestments, mm.SecValuables, mm.SecLiabilities:
			if out.Type == nil {
				return out, apperr.FieldCode("body.fields.type", "required", "Choose what kind it is.", nil)
			}
		default:
			if out.Label == nil {
				return out, apperr.FieldCode("body.fields.label", "required", "Enter a label.", nil)
			}
		}
	}
	if section == mm.SecRecurring && out.Decision == nil {
		out.Decision = ptr("decide_later")
	}
	return out, nil
}

// CodeMaskedOnly is the detail code for a reference longer than 4
// characters where only the last 4 may be kept.
const CodeMaskedOnly = "masked_only"

// checkSource validates a pulled entry's link: a section that pulls this
// type, and a record of the caller's that can be pulled (404 otherwise).
func checkSource(section, sourceType string, sourceID *uuid.UUID) error {
	if sourceType == "" && sourceID == nil {
		return nil
	}
	if sourceType == "" || sourceID == nil {
		return apperr.FieldError("body.source_id", "Send source_type and source_id together.")
	}
	if !in(sectionSources[section], sourceType) {
		return apperr.FieldCode("body.source_type", "invalid_type", "This section cannot pull this kind of record.", nil)
	}
	return nil
}

func parseDay(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }
