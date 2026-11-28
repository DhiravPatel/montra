package finance

// Personal spending in SQL for the features that read it outside Analytics
// (budgets, insights, My Price Book, the Cash Drawer leak report, label
// spending and the assist summary), so they agree with Dashboard, Analytics
// and Reports (ADR-060):
//
//   - expenses and the person's share of group expenses are spending;
//   - refunds, and reimbursements that pay back one expense (refund-like,
//     original_transaction_id set), reduce it;
//   - a reimbursement that settles reimbursement claims
//     (claim_settled_minor > 0) never reduces spending: the employer's money
//     already leaves spending through the expenses it pays back, and the
//     rest of it is other income;
//   - in the person's net-of-reimbursements view (Reimbursement Claims
//     setting, on unless turned off) what employers paid back of an expense
//     through claims (claim_reimbursed_minor) leaves spending at the
//     expense's own date, category and merchant, exactly like
//     analytics' net view.
//
// The view is read from the row owner's settings only for rows with a
// reimbursed amount (CASE evaluates the lookup lazily), so the expressions
// stay cheap on large scans. alias is the transactions alias of the query.

// SQLNetView is true when the row owner's spending is net of
// reimbursements (no settings row = net).
func SQLNetView(alias string) string {
	return `coalesce((select rs.net_of_reimbursements from reimbursement_settings rs where rs.user_id = ` + alias + `.user_id), true)`
}

// SQLSpendingContra is what reduces spending for a transaction row: a
// refund, a refund-like reimbursement, or (net view) what employers paid
// back of an expense through claims. Claim settlements are never included.
func SQLSpendingContra(alias string) string {
	a := alias + "."
	return `(case when ` + a + `type = 'refund' or (` + a + `type = 'reimbursement' and ` + a + `claim_settled_minor = 0) then ` + a + `amount_minor
		when ` + a + `type = 'expense' and ` + a + `claim_reimbursed_minor > 0 and ` + SQLNetView(alias) + ` then ` + a + `claim_reimbursed_minor else 0 end)`
}

// SQLGrossSpending is a row's spending before refunds and reimbursements:
// an expense, or the person's share of a group expense.
func SQLGrossSpending(alias string) string {
	a := alias + "."
	return `(case when ` + a + `type = 'expense' then ` + a + `amount_minor when ` + a + `type = 'group_expense' then coalesce(` + a +
		`personal_share_minor, ` + a + `amount_minor) else 0 end)`
}

// SQLNetSpending is a row's net personal spending: SQLGrossSpending less
// SQLSpendingContra (negative for a refund).
func SQLNetSpending(alias string) string {
	return `(` + SQLGrossSpending(alias) + ` - ` + SQLSpendingContra(alias) + `)`
}
