// Package search is global search across the caller's authorized data
// (spec §4.20, §20B.21): transactions, merchants, accounts, groups,
// community posts, people who opted into discovery, goals, categories,
// bills, subscriptions, recurring rules, budgets and wishlist items. Every section is
// scoped by explicit ownership/membership rules inside an RLS-enforced
// transaction, so results, counts and snippets never come from records
// the caller may not see. Recent searches can be listed and cleared.
package search

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/observability"
)

// Service implements search.
type Service struct {
	DB *database.DB
	// Metrics is optional (nil when generating the contract); the index job
	// publishes the rows still without a search document.
	Metrics *observability.Metrics
}

// Scopes lists the searchable sections.
var Scopes = []string{"transactions", "merchants", "accounts", "groups", "posts", "users", "goals", "categories", "bills", "subscriptions",
	"recurring_rules", "budgets", "wishlist_items", "ious", "gift_families", "gift_events", "owned_items", "tracked_products", "loans", "claims", "holdings", "cards", "tax_entries", "policies", "documents"}

// historyKeep is how many recent searches are kept per user.
const historyKeep = 20

// TransactionHit is a matching transaction.
type TransactionHit struct {
	ID          uuid.UUID      `json:"id"`
	Description *string        `json:"description,omitempty"`
	Merchant    *string        `json:"merchant,omitempty"`
	Amount      apitypes.Money `json:"amount"`
	Type        string         `json:"type"`
	LocalDate   string         `json:"local_date"`
	AccountID   uuid.UUID      `json:"account_id"`
	Shared      bool           `json:"shared" doc:"In a household account shared with you"`
}

// NamedHit is a merchant, account, group, goal, category, bill,
// subscription, recurring rule or budget.
type NamedHit struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind,omitempty" doc:"Account type, group type, goal status, category kind (expense/income/both), bill or subscription status, recurring rule kind (expense/income/transfer), budget type, wishlist item status, gift family relation or gift event type"`
}

// PostHit is a community post the caller may read.
type PostHit struct {
	ID            uuid.UUID `json:"id"`
	CommunityID   uuid.UUID `json:"community_id"`
	CommunityName string    `json:"community_name"`
	Title         string    `json:"title"`
	CreatedAt     time.Time `json:"created_at"`
}

// UserHit is a person who opted into discovery (minimal profile).
type UserHit struct {
	UserID       uuid.UUID  `json:"user_id"`
	DisplayName  string     `json:"display_name"`
	Username     *string    `json:"username,omitempty"`
	AvatarFileID *uuid.UUID `json:"avatar_file_id,omitempty"`
}

// Results groups hits by section; sections outside the requested scope
// are empty.
type Results struct {
	Query           string               `json:"query"`
	Scope           string               `json:"scope"`
	Sort            string               `json:"sort" enum:"relevance,name,recent"`
	Transactions    []TransactionHit     `json:"transactions"`
	Merchants       []NamedHit           `json:"merchants"`
	Accounts        []NamedHit           `json:"accounts"`
	Groups          []NamedHit           `json:"groups"`
	Posts           []PostHit            `json:"posts"`
	Users           []UserHit            `json:"users"`
	Goals           []NamedHit           `json:"goals"`
	Categories      []NamedHit           `json:"categories" doc:"Your active categories"`
	Bills           []NamedHit           `json:"bills" doc:"Your bills that are not archived (name or provider)"`
	Subscriptions   []NamedHit           `json:"subscriptions" doc:"Your subscriptions that are not cancelled (name or plan)"`
	RecurringRules  []NamedHit           `json:"recurring_rules" doc:"Your recurring income, expenses and transfers that have not ended"`
	Budgets         []NamedHit           `json:"budgets" doc:"Your budgets that are not archived"`
	WishlistItems   []NamedHit           `json:"wishlist_items" doc:"Your Think Twice items that are not removed (name or shop); kind is the status"`
	IOUs            []IOUHit             `json:"ious" doc:"Lend & Borrow IOUs you can see, matched on the other person's name"`
	GiftFamilies    []NamedHit           `json:"gift_families" doc:"Gift Register family cards in registers you own or co-edit that are not archived (name, city or a member's name); kind is the relation, when set"`
	GiftEvents      []NamedHit           `json:"gift_events" doc:"Gift Register events in registers you own or co-edit (title or host family); kind is the event type"`
	OwnedItems      []OwnedItemHit       `json:"owned_items" doc:"Your Things I Own items (name, model or serial number), those that ended their life included"`
	TrackedProducts []TrackedProductHit  `json:"tracked_products" doc:"Your My Price Book products (name or group), archived ones included"`
	Holdings        []HoldingHit         `json:"holdings" doc:"Your Investments holdings (label or institution), ended ones included; archived ones left out"`
	Loans           []LoanHit            `json:"loans" doc:"Your Loans & EMI Planner loans by lender label (closed and archived ones included)"`
	Claims          []ClaimHit           `json:"claims" doc:"Your Reimbursement Claims by title, payer or reference (cancelled ones included)"`
	Cards           []CardHit            `json:"cards" doc:"Your Credit Card Manager cards by label (account name or bank label; archived ones included)"`
	TaxEntries      []TaxEntryHit        `json:"tax_entries" doc:"Your Tax Saver entries by description (removed ones included)"`
	Policies        []PolicyHit          `json:"policies" doc:"Your Insurance Tracker policies by label or insurer label (ended ones included); never by a policy number"`
	Documents       []RenewalDocumentHit `json:"documents" doc:"Your Renewals and Documents by label or holder (archived ones included); never by a document number"`
}

// TaxEntryHit is a Tax Saver entry, found by its description.
type TaxEntryHit struct {
	ID          uuid.UUID `json:"id"`
	StartYear   int       `json:"start_year" doc:"The financial year (2025 = FY 2025-26)"`
	Category    string    `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	Description string    `json:"description"`
	Removed     bool      `json:"removed"`
}

// CardHit is a Credit Card Manager card, found by its label.
type CardHit struct {
	ID       uuid.UUID `json:"id" doc:"The card's account ID"`
	Name     string    `json:"name"`
	Last4    *string   `json:"last4,omitempty" doc:"The last 4 digits (a label; never the full number)"`
	Archived bool      `json:"archived"`
}

// ClaimHit is a Reimbursement Claims claim.
type ClaimHit struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	PayerName string    `json:"payer_name"`
	Status    string    `json:"status" enum:"draft,submitted,approved,paid,closed,cancelled"`
}

// LoanHit is a Loans & EMI Planner loan, found by its lender label.
type LoanHit struct {
	ID          uuid.UUID `json:"id"`
	LenderLabel string    `json:"lender_label"`
	LoanType    string    `json:"loan_type" enum:"home,car,two_wheeler,education,personal,gold,consumer_durable,no_cost_emi,loan_against_property,other"`
	State       string    `json:"state" enum:"active,closed,archived"`
}

// RenewalDocumentHit is a Renewals and Documents document, found by its label or
// holder label.
type RenewalDocumentHit struct {
	ID        uuid.UUID `json:"id"`
	Label     string    `json:"label"`
	Holder    *string   `json:"holder_label,omitempty"`
	Kind      string    `json:"kind" enum:"passport,driving_licence,vehicle_registration,puc,rent_agreement,membership,visa,id_card,other"`
	ExpiresOn string    `json:"expires_on"`
	Archived  bool      `json:"archived"`
}

// PolicyHit is an Insurance Tracker policy, found by its label or insurer
// label.
type PolicyHit struct {
	ID      uuid.UUID `json:"id"`
	Label   string    `json:"label"`
	Insurer *string   `json:"insurer_label,omitempty"`
	Kind    string    `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	Status  string    `json:"status" enum:"active,matured,surrendered,claimed_out,closed" doc:"As recorded (in grace and lapsed are computed on the policy's page)"`
}

// HoldingHit is an Investments holding.
type HoldingHit struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	Institution *string   `json:"institution_label,omitempty"`
	HoldingType string    `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	Status      string    `json:"status" enum:"active,matured,closed,renewed"`
}

// TrackedProductHit is a My Price Book product.
type TrackedProductHit struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Group    *string   `json:"group,omitempty"`
	Unit     string    `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	Archived bool      `json:"archived"`
}

// OwnedItemHit is a Things I Own item.
type OwnedItemHit struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Model  *string   `json:"model,omitempty"`
	Status string    `json:"status" enum:"owned,lent,in_repair,sold,given_away,discarded,lost,stolen"`
}

// IOUHit is a Lend & Borrow IOU found by the other person's name. The
// server returns no display text of its own: party_kind says what the
// client shows ("named": name; "deleted": a deleted member; "montra_user":
// a member whose name you may not see).
type IOUHit struct {
	ID        uuid.UUID `json:"id"`
	PartyKind string    `json:"party_kind" enum:"named,deleted,montra_user"`
	Name      *string   `json:"name,omitempty" doc:"Only when party_kind is named"`
	Status    string    `json:"status" enum:"draft,pending_confirmation,open,settled,declined,forgiven"`
}

// Input is a search request.
type Input struct {
	Q     string `query:"q" minLength:"2" maxLength:"100" doc:"At least 2 characters"`
	Scope string `query:"scope" enum:"all,transactions,merchants,accounts,groups,posts,users,goals,categories,bills,subscriptions,recurring_rules,budgets,wishlist_items,ious,gift_families,gift_events,owned_items,tracked_products,loans,claims,holdings,cards,tax_entries,policies,documents," doc:"Default all"`
	Limit int    `query:"limit" minimum:"1" maximum:"20" default:"5" doc:"Results per section"`
	Save  bool   `query:"save" doc:"Remember in recent searches (default false: send save=true when the person submits the search, not while typing)"`
	Sort  string `query:"sort" enum:"relevance,name,recent," doc:"relevance (default): names starting with the query first, then by name; transactions and posts newest first. name: alphabetical everywhere. recent: newest first everywhere (names by creation)"`
}

// order returns the ORDER BY for a named section: col is the name column,
// created the creation timestamp column and prefixParam the placeholder of
// the prefix pattern, which only relevance uses (see args).
func order(sort, col, created, prefixParam string) string {
	switch sort {
	case "name":
		return col
	case "recent":
		return created + " desc, " + col
	}
	return "(" + col + " ilike " + prefixParam + " escape '\\') desc, " + col
}

// args appends the prefix pattern when the sort references it.
func args(sort, prefix string, base ...any) []any {
	if sort == "relevance" {
		return append(base, prefix)
	}
	return base
}

// likePattern escapes LIKE wildcards so user input matches literally.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// Search runs the query across the requested sections.
func (s *Service) Search(ctx context.Context, in Input) (*Results, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	q := strings.Join(strings.Fields(in.Q), " ")
	if utf8.RuneCountInString(q) < 2 {
		return nil, apperr.FieldError("query.q", "Enter at least 2 characters.")
	}
	scope := in.Scope
	if scope == "" {
		scope = "all"
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	sort := in.Sort
	if sort == "" {
		sort = "relevance"
	}
	want := func(sec string) bool { return scope == "all" || scope == sec }
	pat := likePattern(q)
	prefix := strings.TrimPrefix(pat, "%") // names starting with the query rank first
	out := &Results{Query: q, Scope: scope, Sort: sort, Transactions: []TransactionHit{}, Merchants: []NamedHit{}, Accounts: []NamedHit{},
		Groups: []NamedHit{}, Posts: []PostHit{}, Users: []UserHit{}, Goals: []NamedHit{}, Categories: []NamedHit{}, Bills: []NamedHit{},
		Subscriptions: []NamedHit{}, RecurringRules: []NamedHit{}, Budgets: []NamedHit{}, WishlistItems: []NamedHit{}, IOUs: []IOUHit{},
		GiftFamilies: []NamedHit{}, GiftEvents: []NamedHit{}, OwnedItems: []OwnedItemHit{}, TrackedProducts: []TrackedProductHit{}, Loans: []LoanHit{},
		Claims: []ClaimHit{}, Holdings: []HoldingHit{}, Cards: []CardHit{}, TaxEntries: []TaxEntryHit{}, Policies: []PolicyHit{}, Documents: []RenewalDocumentHit{}}
	txOrder, postOrder := "t.local_date desc, t.created_at desc", "p.created_at desc"
	if sort == "name" {
		txOrder, postOrder = "coalesce(m.name, t.description, ''), t.local_date desc", "p.title, p.created_at desc"
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if want("transactions") {
			// Driven from the caller's visible accounts (as the transaction list is):
			// an OR around t.user_id kept it from bounding the scan, which then
			// walked every user's transactions (docs/QUERY_PLAN_REVIEW.md, R-A).
			// Transactions are only ever recorded in their owner's accounts, so the
			// inner join drops nothing RLS would show. Rows match through their
			// stored search_document (word prefixes over description, notes and
			// merchant name; index.go); rows the search.index job has not reached
			// yet fall back to the ILIKE match.
			rows, err := tx.Query(ctx, `select t.id, t.description, m.name, t.amount_minor, t.currency, t.type, t.local_date, t.account_id, t.user_id <> $1
				from transactions t join financial_accounts a on a.id = t.account_id
				left join merchants m on m.id = t.merchant_id
				where t.deleted_at is null
				  and (t.user_id = $1 or (a.shared_with_group and a.group_id is not null and montra.is_group_member(a.group_id)))
				  and ((t.search_document is not null and $4 <> '' and t.search_document @@ to_tsquery('simple', $4))
				    or (t.search_document is null and (t.description ilike $2 escape '\' or t.notes ilike $2 escape '\' or m.name ilike $2 escape '\')))
				order by `+txOrder+` limit $3`, uid, pat, limit, tsQuery(q))
			if err != nil {
				return err
			}
			for rows.Next() {
				var h TransactionHit
				var minor int64
				var cur string
				var d time.Time
				if err := rows.Scan(&h.ID, &h.Description, &h.Merchant, &minor, &cur, &h.Type, &d, &h.AccountID, &h.Shared); err != nil {
					rows.Close()
					return err
				}
				h.Amount, h.LocalDate = apitypes.M(minor, cur), d.Format("2006-01-02")
				out.Transactions = append(out.Transactions, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		named := func(dst *[]NamedHit, sql string, args ...any) error {
			rows, err := tx.Query(ctx, sql, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var h NamedHit
				if err := rows.Scan(&h.ID, &h.Name, &h.Kind); err != nil {
					return err
				}
				*dst = append(*dst, h)
			}
			return rows.Err()
		}
		// Named sections take ($1 user, $2 pattern, $3 limit, $4 prefix pattern); groups need no user.
		if want("merchants") {
			if err := named(&out.Merchants, `select id, name, '' from merchants where user_id = $1 and status = 'active' and name ilike $2 escape '\'
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("accounts") {
			if err := named(&out.Accounts, `select id, name, account_type from financial_accounts
				where (user_id = $1 or (shared_with_group and group_id is not null and montra.is_group_member(group_id)))
				and status <> 'closed' and name ilike $2 escape '\' order by `+order(sort, "name", "created_at", "$4")+` limit $3`,
				args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("groups") {
			if err := named(&out.Groups, `select g.id, g.name, g.group_type from groups g
				where montra.is_group_member(g.id) and g.status <> 'deleted' and g.name ilike $1 escape '\'
				order by `+order(sort, "g.name", "g.created_at", "$3")+` limit $2`, args(sort, prefix, pat, limit)...); err != nil {
				return err
			}
		}
		if want("goals") {
			if err := named(&out.Goals, `select g.id, g.name, g.status from goals g
				where (g.owner_user_id = $1 or montra.goal_access(g.id) is not null) and g.name ilike $2 escape '\'
				order by `+order(sort, "g.name", "g.created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		// The planning sections are the caller's own records (RLS enforces
		// ownership; shared group records have their own pages).
		if want("categories") {
			if err := named(&out.Categories, `select id, name, kind from categories where user_id = $1 and status = 'active' and name ilike $2 escape '\'
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("bills") {
			if err := named(&out.Bills, `select id, name, status from bills where user_id = $1 and group_id is null and status <> 'archived'
				and (name ilike $2 escape '\' or provider_name ilike $2 escape '\')
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("subscriptions") {
			if err := named(&out.Subscriptions, `select id, name, status from subscriptions where user_id = $1 and group_id is null and status <> 'cancelled'
				and (name ilike $2 escape '\' or plan_name ilike $2 escape '\')
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("recurring_rules") {
			if err := named(&out.RecurringRules, `select id, name, kind from recurring_rules where user_id = $1 and group_id is null
				and kind in ('expense','income','transfer') and status <> 'ended' and name ilike $2 escape '\'
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("budgets") {
			if err := named(&out.Budgets, `select id, name, budget_type from budgets where owner_user_id = $1 and status <> 'archived' and name ilike $2 escape '\'
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("owned_items") {
			// Things I Own: the caller's items by name, model or serial number.
			rows, err := tx.Query(ctx, `select id, name, model, status from owned_items where user_id = $1
				and (name ilike $2 escape '\' or model ilike $2 escape '\' or serial_number ilike $2 escape '\')
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h OwnedItemHit
				if err := rows.Scan(&h.ID, &h.Name, &h.Model, &h.Status); err != nil {
					rows.Close()
					return err
				}
				out.OwnedItems = append(out.OwnedItems, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("holdings") {
			// Investments: the caller's holdings that are not archived, by label or institution.
			rows, err := tx.Query(ctx, `select id, label, institution_label, holding_type, status from investment_holdings where user_id = $1
				and archived_at is null and (label ilike $2 escape '\' or institution_label ilike $2 escape '\')
				order by `+order(sort, "label", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h HoldingHit
				if err := rows.Scan(&h.ID, &h.Label, &h.Institution, &h.HoldingType, &h.Status); err != nil {
					rows.Close()
					return err
				}
				out.Holdings = append(out.Holdings, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("tracked_products") {
			// My Price Book: the caller's tracked products by name or group.
			rows, err := tx.Query(ctx, `select id, name, group_name, unit, archived_at is not null from price_book_products where user_id = $1
				and (name ilike $2 escape '\' or group_name ilike $2 escape '\')
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h TrackedProductHit
				if err := rows.Scan(&h.ID, &h.Name, &h.Group, &h.Unit, &h.Archived); err != nil {
					rows.Close()
					return err
				}
				out.TrackedProducts = append(out.TrackedProducts, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("cards") {
			// Credit Card Manager: the caller's managed cards by label (private; RLS).
			rows, err := tx.Query(ctx, `select a.id, a.name, a.masked_number, c.archived_at is not null
				from credit_cards c join financial_accounts a on a.id = c.account_id
				where c.user_id = $1 and (a.name ilike $2 escape '\' or a.institution_label ilike $2 escape '\')
				order by `+order(sort, "a.name", "c.created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h CardHit
				if err := rows.Scan(&h.ID, &h.Name, &h.Last4, &h.Archived); err != nil {
					rows.Close()
					return err
				}
				out.Cards = append(out.Cards, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("loans") {
			// Loans & EMI Planner: the caller's loans by lender label (private; RLS).
			rows, err := tx.Query(ctx, `select id, lender_label, loan_type, case when archived_at is not null then 'archived' else status end
				from loans where user_id = $1 and lender_label ilike $2 escape '\'
				order by `+order(sort, "lender_label", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h LoanHit
				if err := rows.Scan(&h.ID, &h.LenderLabel, &h.LoanType, &h.State); err != nil {
					rows.Close()
					return err
				}
				out.Loans = append(out.Loans, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("policies") {
			// Insurance Tracker: the caller's policies by label or insurer label (private; RLS).
			rows, err := tx.Query(ctx, `select id, label, insurer_label, kind, status from insurance_policies where user_id = $1
				and (label ilike $2 escape '\' or insurer_label ilike $2 escape '\')
				order by `+order(sort, "label", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h PolicyHit
				if err := rows.Scan(&h.ID, &h.Label, &h.Insurer, &h.Kind, &h.Status); err != nil {
					rows.Close()
					return err
				}
				out.Policies = append(out.Policies, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("documents") {
			// Renewals and Documents: the caller's documents by label or holder (private; RLS).
			rows, err := tx.Query(ctx, `select id, label, holder_label, kind, to_char(expires_on, 'YYYY-MM-DD'), archived_at is not null
				from renewal_documents where user_id = $1 and (label ilike $2 escape '\' or holder_label ilike $2 escape '\')
				order by `+order(sort, "label", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h RenewalDocumentHit
				if err := rows.Scan(&h.ID, &h.Label, &h.Holder, &h.Kind, &h.ExpiresOn, &h.Archived); err != nil {
					rows.Close()
					return err
				}
				out.Documents = append(out.Documents, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("tax_entries") {
			// Tax Saver: the caller's entries by description (private; RLS).
			rows, err := tx.Query(ctx, `select id, fy_start, category, description, removed_at is not null from tax_saver_entries
				where user_id = $1 and description ilike $2 escape '\'
				order by `+order(sort, "description", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h TaxEntryHit
				var fy int16
				if err := rows.Scan(&h.ID, &fy, &h.Category, &h.Description, &h.Removed); err != nil {
					rows.Close()
					return err
				}
				h.StartYear = int(fy)
				out.TaxEntries = append(out.TaxEntries, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("claims") {
			// Reimbursement Claims: the caller's claims by title, payer label or
			// reference (private; RLS).
			rows, err := tx.Query(ctx, `select id, title, payer_name, status from (select c.id, c.title, p.name as payer_name, c.status, c.created_at
				from reimbursement_claims c join reimbursement_payers p on p.id = c.payer_id where c.user_id = $1
				and (c.title ilike $2 escape '\' or p.name ilike $2 escape '\' or c.reference_label ilike $2 escape '\')) q
				order by `+order(sort, "title", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h ClaimHit
				if err := rows.Scan(&h.ID, &h.Title, &h.PayerName, &h.Status); err != nil {
					rows.Close()
					return err
				}
				out.Claims = append(out.Claims, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("wishlist_items") {
			// A waiting item whose wait has ended is shown as ready_to_decide,
			// as everywhere else.
			if err := named(&out.WishlistItems, `select id, name, case when status = 'waiting' and wait_ends_at <= now() then 'ready_to_decide'
				else status end from wishlist_items where user_id = $1 and status <> 'removed'
				and (name ilike $2 escape '\' or merchant_name ilike $2 escape '\')
				order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("ious") {
			// Lend & Borrow: IOUs the caller sees (their own and those shared
			// with them; RLS), matched on the other person's name as shown to
			// the caller (montra.lend_borrow_party_name, or the typed name).
			// Deleted members and hidden names never match a query.
			rows, err := tx.Query(ctx, `select id, kind, name, status from (select i.id, i.status, i.created_at,
				case when i.owner_user_id = $1 and i.counterpart_deleted then 'deleted'
				  when i.owner_user_id = $1 or montra.lend_borrow_party_name(i.owner_user_id) is not null then 'named'
				  else 'montra_user' end as kind,
				case when i.owner_user_id = $1 then case when i.counterpart_deleted then null
				  else coalesce(montra.lend_borrow_party_name(i.counterpart_user_id), i.counterpart_name) end
				  else montra.lend_borrow_party_name(i.owner_user_id) end as name from ious i) q
				where name ilike $2 escape '\' order by `+order(sort, "name", "created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h IOUHit
				if err := rows.Scan(&h.ID, &h.PartyKind, &h.Name, &h.Status); err != nil {
					rows.Close()
					return err
				}
				out.IOUs = append(out.IOUs, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("gift_families") {
			// Gift Register: the private address book of registers the caller
			// owns or co-edits (RLS); never matched to Montra users.
			if err := named(&out.GiftFamilies, `select f.id, f.name, coalesce(f.relation, '') from gift_families f where f.status = 'active'
				and $1::uuid is not null and (f.name ilike $2 escape '\' or f.city ilike $2 escape '\'
				or exists (select 1 from jsonb_array_elements(f.members) m where m->>'name' ilike $2 escape '\'))
				order by `+order(sort, "f.name", "f.created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("gift_events") {
			if err := named(&out.GiftEvents, `select e.id, e.title, e.event_type from gift_events e left join gift_families f on f.id = e.host_family_id
				where $1::uuid is not null and (e.title ilike $2 escape '\' or f.name ilike $2 escape '\')
				order by `+order(sort, "e.title", "e.created_at", "$4")+` limit $3`, args(sort, prefix, uid, pat, limit)...); err != nil {
				return err
			}
		}
		if want("posts") {
			rows, err := tx.Query(ctx, `select p.id, p.community_id, c.name, p.title, p.created_at from community_posts p join communities c on c.id = p.community_id
				where p.status = 'published' and montra.can_view_community_content(p.community_id)
				and (p.author_id is null or not montra.is_blocked_between($1, p.author_id))
				and (p.title ilike $2 escape '\' or p.body ilike $2 escape '\') order by `+postOrder+` limit $3`, uid, pat, limit)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h PostHit
				if err := rows.Scan(&h.ID, &h.CommunityID, &h.CommunityName, &h.Title, &h.CreatedAt); err != nil {
					rows.Close()
					return err
				}
				out.Posts = append(out.Posts, h)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if want("users") {
			rows, err := tx.Query(ctx, `select user_id, display_name, username, avatar_file_id from montra.search_discoverable($1, $2)`, q, limit)
			if err != nil {
				return err
			}
			for rows.Next() {
				var h UserHit
				if err := rows.Scan(&h.UserID, &h.DisplayName, &h.Username, &h.AvatarFileID); err != nil {
					rows.Close()
					return err
				}
				if h.UserID != uid {
					out.Users = append(out.Users, h)
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if in.Save {
			if _, err := tx.Exec(ctx, `delete from search_history where user_id = $1 and lower(query) = lower($2) and scope = $3`, uid, q, scope); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into search_history (user_id, query, scope) values ($1,$2,$3)`, uid, q, scope); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `delete from search_history where user_id = $1 and id not in
				(select id from search_history where user_id = $1 order by created_at desc limit $2)`, uid, historyKeep); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// RecentDTO is a remembered search.
type RecentDTO struct {
	Query     string    `json:"query"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}

// Recent lists the caller's recent searches, newest first.
func (s *Service) Recent(ctx context.Context) ([]RecentDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []RecentDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select query, scope, created_at from search_history where user_id = $1 order by created_at desc limit $2`, uid, historyKeep)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (RecentDTO, error) {
			var d RecentDTO
			err := r.Scan(&d.Query, &d.Scope, &d.CreatedAt)
			return d, err
		})
		return err
	})
	return out, database.MapError(err)
}

// ClearRecent deletes the caller's search history.
func (s *Service) ClearRecent(ctx context.Context) (int64, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from search_history where user_id = $1`, uid)
		n = tag.RowsAffected()
		return err
	})
	return n, database.MapError(err)
}
