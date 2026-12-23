// Package caps holds Montra's fair-use record caps. They are the same for
// every user, generous for real use, shown in GET /limits, and keep
// unpaginated lists bounded (spec §0.2: no paid tiers or artificial
// restrictions; these exist only to keep the service fast and affordable).
package caps

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
)

// Caps on records that are still open (not ended, archived or cancelled).
const (
	OpenRecurringRules = 500  // personal rules not ended (bills' schedules included)
	OpenBills          = 200  // bills not archived
	OpenSubscriptions  = 500  // subscriptions not cancelled
	OpenGoals          = 200  // goals not archived
	OpenWishlistItems  = 300  // Think Twice items waiting or ready to decide
	OpenIOUs           = 500  // Lend & Borrow IOUs drafted, waiting or open (yours and shared with you)
	OpenItemLoans      = 500  // Lend & Borrow item loans still lent
	OwnedItems         = 1000 // Things I Own items (ended ones included: they keep their history)
	ActiveLoans        = 50   // Loans & EMI Planner loans that are active (closed and archived ones do not count)
	Holdings           = 500  // Investments holdings that are not archived
	Cards              = 30   // Credit Card Manager cards that are not archived
	OpenPlannedItems   = 200  // Cash-flow Forecast planned items that are still open (done and removed ones do not count)
	Policies           = 200  // Insurance Tracker policies (ended ones included until deleted)
	RenewalDocuments   = 300  // Renewals and Documents (archived ones included until deleted)
	HisaabItems        = 50   // Household Help and Daily Hisaab helpers and supplies (archived ones included until deleted)
)

// Caps on Investments records kept as history, per holding (voided ones
// count).
const (
	HoldingFlows  = 2000 // cash flows
	HoldingValues = 2000 // recorded values
)

// Caps on My Price Book records kept as history (archived products and
// every price point count).
const (
	TrackedProducts = 500   // tracked products
	PricePoints     = 20000 // price points (bought and seen)
)

// Caps on Gift Register records kept as history (counted whether archived
// or not), per register.
const (
	GiftRecords  = 5000 // gifts
	GiftFamilies = 2000 // family and person cards
)

// Caps on Reimbursement Claims records: open claims (draft, submitted or
// approved; paid, closed and cancelled ones keep their history and do not
// count) and payer labels (archived ones included).
const (
	OpenClaims          = 200
	ReimbursementPayers = 200
)

// Tax Saver: live entries per financial year (removed ones are kept as
// history and do not count).
const TaxSaverEntriesPerYear = 2000

// Caps on Import from Splitwise: exports read per user in a rolling 24
// hours (each becomes a draft), and rows per export (every row is written
// in one transaction so the balances always match the file).
const (
	SplitwiseUploadsPerDay = 30
	SplitwiseImportRows    = 5000
)

// Quick Add (W4 §3): templates per person (pinned or not; R3) and how many
// of them can be pinned as favourites.
const (
	QuickAddTemplates = 100
	QuickAddPins      = 8
)

// Check refuses to open another record once the user has limit open ones.
// count must be a query with one parameter (the user ID) returning the
// number of open records. Run it in the transaction that creates or
// reopens the record.
func Check(ctx context.Context, tx pgx.Tx, uid uuid.UUID, resource, count string, limit int) error {
	var n int
	if err := tx.QueryRow(ctx, count, uid).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return apperr.Rule("record_limit_reached",
			fmt.Sprintf("You can keep up to %d of these. End, archive or delete ones you no longer need.", limit),
			map[string]string{"resource": resource, "limit": strconv.Itoa(limit)})
	}
	return nil
}
