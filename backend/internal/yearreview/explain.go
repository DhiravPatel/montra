package yearreview

import "montra/backend/internal/domain/recap"

// rule is how one figure is counted (English; clients localize by figure).
type rule struct {
	figure, section, text, source string
}

var rules = []rule{
	{"money_in", recap.SectionMoney, "Income dated in the period, plus the part of a reimbursement that is not a claim payment. Transfers between your accounts, " +
		"balance adjustments and opening balances never count. Each currency is shown on its own and never added to another.", "/analytics/cash-flow"},
	{"money_out", recap.SectionMoney, "Expenses and your share of group expenses dated in the period, minus refunds and reimbursements (net spending, in your " +
		"reimbursement view). Transfers never count. Each currency is shown on its own.", "/analytics/cash-flow"},
	{"savings_rate", recap.SectionMoney, "(Money in − money out) ÷ money in, in the same currency, rounded to two decimal places of a percent. Shown only when there " +
		"was income.", "/analytics/cash-flow"},
	{"top_categories", recap.SectionCategories, "Your five categories with the most net spending in each currency, subcategories counted in their parent, with " +
		"each one's share of that currency's spending.", "/analytics/categories"},
	{"top_merchants", recap.SectionMerchants, "Your five merchants with the most net spending in each currency.", "/analytics/merchants"},
	{"biggest_month", recap.SectionMonths, "The month with the most net spending in each currency (the earlier month wins a tie).", "/analytics/cash-flow?granularity=month"},
	{"quietest_month", recap.SectionMonths, "The month with the least net spending in each currency, among months that had spending.", "/analytics/cash-flow?granularity=month"},
	{"no_spend_days", recap.SectionNoSpend, "Days in your time zone with no expense and no share of a group expense in any currency, from the period's first day " +
		"(or your first recorded transaction) up to its last day or today. Transfers, refunds and adjustments are not spending.", "/analytics/cash-flow?granularity=day"},
	{"longest_streak", recap.SectionNoSpend, "The longest run of no-spend days in a row (the earliest one when two are as long).", "/analytics/cash-flow?granularity=day"},
	{"subscription_cost", recap.SectionSubscriptions, "Payments linked to your subscriptions and dated in the period, per currency.", "/subscriptions/{id}"},
	{"subscriptions_cancelled", recap.SectionSubscriptions, "Subscriptions whose cancellation date is in the period.", "/subscriptions?status=cancelled"},
	{"goals_reached", recap.SectionGoals, "Your goals marked reached during the period (cancelled goals do not count).", "/goals"},
	{"kept", recap.SectionThinkTwice, "Think Twice items you decided to skip during the period, at their price when you skipped them. Kept is not income or " +
		"savings anywhere else.", "/think-twice/stats"},
	{"group_expenses", recap.SectionGroups, "Group expenses dated in the period in which you had a share or paid (deleted expenses do not count).", "/groups/{id}/expenses"},
	{"settle_ups", recap.SectionGroups, "Confirmed settle-ups dated in the period that you paid or received.", "/groups/{id}/settlements"},
	{"unexplained_cash", recap.SectionCashDrawer, "Cash Drawer counts recorded as unexplained: missing cash, net of extra cash found. It is never part of spending.",
		"/analytics/cash-flow"},
	{"loan_interest", recap.SectionLoanInterest, "The interest of loan installments due in the period that is paid (payments cover interest first), as each loan's " +
		"financial years show it.", "/loans/{id}/financial-years"},
	{"card_interest", recap.SectionCardInterest, "Interest charged on your credit cards in the period, as Credit Card Manager records it.", "/cards"},
	{"net_worth_change", recap.SectionNetWorth, "Net worth at the end (today while the period is running, otherwise the last daily snapshot in it) minus net worth " +
		"at your first daily snapshot in the period, per currency.", "/net-worth/breakdown"},
	{"reimbursements_recovered", recap.SectionReimbursements, "Payments received on your reimbursement claims during the period, per currency.", "/claims/{id}"},
}

// explain lists the rule of every figure the recap shows.
func explain(r *YearReviewRecap) []YearReviewExplanation {
	shown := map[string]bool{}
	for _, s := range r.Sections {
		shown[s] = true
	}
	hasSavings := false
	for _, m := range r.Money {
		if m.SavingsRateBP != nil {
			hasSavings = true
		}
	}
	out := []YearReviewExplanation{}
	for _, x := range rules {
		if !shown[x.section] {
			continue
		}
		switch {
		case x.figure == "savings_rate" && !hasSavings,
			x.figure == "subscription_cost" && len(r.Subscriptions.Cost) == 0,
			x.figure == "subscriptions_cancelled" && r.Subscriptions.Cancelled == 0,
			x.figure == "group_expenses" && r.Groups.ExpensesSplit == 0,
			x.figure == "settle_ups" && r.Groups.SettleUps == 0:
			continue
		}
		out = append(out, YearReviewExplanation{Figure: x.figure, Section: x.section, Rule: x.text, Source: x.source})
	}
	return out
}
