package finance

// Description codes (transactions.description_code): a transaction Montra
// records for the person names itself with one of these instead of stored
// English text, and clients show the code's label in the person's language
// when the transaction has no merchant and no description of its own
// (description keeps only text the person typed). Extend the check
// constraint, the DTO enums and every web and mobile label switch together.
const (
	DescATMWithdrawal   = "atm_withdrawal"         // Cash Drawer: both legs of an ATM withdrawal (bank → cash)
	DescCashDeposit     = "cash_deposit"           // Cash Drawer: both legs of a cash deposit (cash → bank)
	DescATMFee          = "atm_fee"                // Cash Drawer: the ATM fee expense on the bank account
	DescCashUnexplained = "cash_count_unexplained" // Cash Drawer: a count's unexplained difference (balance adjustment)
)
