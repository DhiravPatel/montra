import type { Message } from '../../types';

/** English `yearInReview` messages (source of truth for their keys). */
const messages = {
  // Shared
  'yearInReview.title': 'Year in Review',
  'yearInReview.description':
    'A recap of your money for a year, a financial year or a month. Every number comes from your own records, and you can see how each one was counted.',
  'yearInReview.backToOverview': 'Back to Year in Review',
  'yearInReview.soFar': 'So far',
  'yearInReview.loading': 'Loading your recaps…',
  'yearInReview.error': 'We couldn’t load your recaps',
  'yearInReview.transactions': { one: '{count} transaction', other: '{count} transactions' },
  'yearInReview.uncategorized': 'Uncategorized',

  // Periods (the server's labels are English)
  'yearInReview.period.calendarYear': '{year}',
  'yearInReview.period.financialYear': 'FY {from}-{to}',

  // Overview
  'yearInReview.empty.title': 'Nothing to recap yet',
  'yearInReview.empty.body':
    'Recaps are made only from your own transactions. Record some, and your first monthly recap opens on the 1st of the next month.',
  'yearInReview.empty.action': 'Add a transaction',
  'yearInReview.featured.title': 'Ready for you',
  'yearInReview.featured.body': 'Your {period} recap is ready.',
  'yearInReview.featured.bodySoFar': 'Your {period} recap so far.',
  'yearInReview.featured.open': 'Open {period}',
  'yearInReview.picker.title': 'All recaps',
  'yearInReview.picker.description':
    'Pick a calendar year, a financial year (April to March) or a month.',
  'yearInReview.picker.years': 'Calendar years',
  'yearInReview.picker.financialYears': 'Financial years',
  'yearInReview.picker.months': 'Months',
  'yearInReview.picker.none': 'None open yet.',
  'yearInReview.picker.soFarLabel': '{period} (so far)',
  'yearInReview.picker.nextYear': 'This year’s recap opens on {date}.',

  // Settings
  'yearInReview.settings.title': 'Recap settings',
  'yearInReview.settings.yearly': 'Tell me when my year in review is ready',
  'yearInReview.settings.yearlyHelp':
    'A notification on 1 January. Notifications never show amounts.',
  'yearInReview.settings.monthly': 'Tell me when my monthly recap is ready',
  'yearInReview.settings.monthlyHelp':
    'A notification on the 1st of each month for the month before. Off unless you turn it on.',
  'yearInReview.settings.pinned': 'Keep the recap card on my dashboard all year',
  'yearInReview.settings.pinnedHelp': 'Otherwise it shows from 1 December to 31 January.',
  'yearInReview.settings.save': 'Save settings',
  'yearInReview.settings.saved': 'Recap settings saved',
  'yearInReview.settings.changedElsewhere':
    'These settings were changed somewhere else. We loaded the latest ones: check them and save again.',

  // A recap
  'yearInReview.recap.title': 'Your {period} in review',
  'yearInReview.recap.loading': 'Loading your recap…',
  'yearInReview.recap.error': 'We couldn’t load this recap',
  'yearInReview.recap.timezone': 'Days are counted in {timezone}.',
  'yearInReview.recap.notOpen.title': 'This recap isn’t open yet',
  'yearInReview.recap.notOpen.body':
    'It opens on {date}. Until then its figures wouldn’t be complete.',
  'yearInReview.recap.notOpen.bodyNoDate': 'It opens once the period is over.',
  'yearInReview.recap.unknown.title': 'We don’t know that period',
  'yearInReview.recap.unknown.body':
    'A recap is for a year (2025), a financial year (FY2025) or a month (2025-10). Pick one from the list instead.',
  'yearInReview.recap.empty.title': 'Nothing recorded in this period',
  'yearInReview.recap.empty.body': 'There are no figures to show for {period}.',
  'yearInReview.view.label': 'How to show the recap',
  'yearInReview.view.story': 'Story',
  'yearInReview.view.summary': 'Summary',
  'yearInReview.view.reducedMotion':
    'Reduce motion is on, so the recap is shown on one page instead of as a story.',

  // Story
  'yearInReview.story.label': 'Story screens',
  'yearInReview.story.position': 'Screen {current} of {total}',
  'yearInReview.story.announce': 'Screen {current} of {total}: {title}',
  'yearInReview.story.previous': 'Previous',
  'yearInReview.story.next': 'Next',
  'yearInReview.story.keys':
    'Use Next and Previous, the left and right arrow keys, or swipe to move between screens.',
  'yearInReview.intro.title': 'Your {period}',
  'yearInReview.intro.body':
    'Here is what your own records say about {period}. Open “How we counted” beside a figure to see the rule behind it.',
  'yearInReview.intro.soFar': 'So far: this period hasn’t ended, so the figures run up to today.',
  'yearInReview.outro.title': 'That was your {period}',
  'yearInReview.outro.body':
    'Make a share card, see everything on one page, or pick another period.',
  'yearInReview.outro.summary': 'See the summary',

  // Sections
  'yearInReview.section.money': 'Money in and out',
  'yearInReview.section.top_categories': 'Top categories',
  'yearInReview.section.top_merchants': 'Top merchants',
  'yearInReview.section.months': 'Biggest and quietest months',
  'yearInReview.section.no_spend': 'No-spend days',
  'yearInReview.section.subscriptions': 'Subscriptions',
  'yearInReview.section.goals': 'Goals',
  'yearInReview.section.think_twice': 'Think Twice',
  'yearInReview.section.groups': 'Groups',
  'yearInReview.section.cash_drawer': 'Cash Drawer',
  'yearInReview.section.loan_interest': 'Loan interest',
  'yearInReview.section.card_interest': 'Card interest',
  'yearInReview.section.net_worth': 'Net worth',
  'yearInReview.section.reimbursements': 'Reimbursements',

  // Figures
  'yearInReview.figure.money_in': 'Money in',
  'yearInReview.figure.money_out': 'Money out',
  'yearInReview.figure.savings_rate': 'Savings rate',
  'yearInReview.figure.top_categories': 'Top categories',
  'yearInReview.figure.top_merchants': 'Top merchants',
  'yearInReview.figure.biggest_month': 'Biggest month',
  'yearInReview.figure.quietest_month': 'Quietest month',
  'yearInReview.figure.no_spend_days': 'No-spend days',
  'yearInReview.figure.longest_streak': 'Longest streak',
  'yearInReview.figure.subscription_cost': 'Subscription cost',
  'yearInReview.figure.subscriptions_cancelled': 'Subscriptions cancelled',
  'yearInReview.figure.goals_reached': 'Goals reached',
  'yearInReview.figure.kept': 'Kept with Think Twice',
  'yearInReview.figure.group_expenses': 'Group expenses split',
  'yearInReview.figure.settle_ups': 'Settle-ups',
  'yearInReview.figure.unexplained_cash': 'Unexplained cash',
  'yearInReview.figure.loan_interest': 'Loan interest paid',
  'yearInReview.figure.card_interest': 'Card interest paid',
  'yearInReview.figure.net_worth_change': 'Net-worth change',
  'yearInReview.figure.reimbursements_recovered': 'Reimbursements recovered',

  // How we counted
  'yearInReview.how.button': 'How we counted',
  'yearInReview.how.buttonFor': 'How we counted: {figure}',
  'yearInReview.rule.money_in':
    'Income dated in the period, plus the part of a reimbursement that is not a claim payment. Transfers between your accounts, balance adjustments and opening balances never count. Each currency is shown on its own and never added to another.',
  'yearInReview.rule.money_out':
    'Expenses and your share of group expenses dated in the period, minus refunds and reimbursements (net spending, in your reimbursement view). Transfers never count. Each currency is shown on its own.',
  'yearInReview.rule.savings_rate':
    '(Money in − money out) ÷ money in, in the same currency, rounded to two decimal places of a percent. Shown only when there was income.',
  'yearInReview.rule.top_categories':
    'Your five categories with the most net spending in each currency, subcategories counted in their parent, with each one’s share of that currency’s spending.',
  'yearInReview.rule.top_merchants':
    'Your five merchants with the most net spending in each currency.',
  'yearInReview.rule.biggest_month':
    'The month with the most net spending in each currency (the earlier month wins a tie).',
  'yearInReview.rule.quietest_month':
    'The month with the least net spending in each currency, among months that had spending.',
  'yearInReview.rule.no_spend_days':
    'Days in your time zone with no expense and no share of a group expense in any currency, from the period’s first day (or your first recorded transaction) up to its last day or today. Transfers, refunds and adjustments are not spending.',
  'yearInReview.rule.longest_streak':
    'The longest run of no-spend days in a row (the earliest one when two are as long).',
  'yearInReview.rule.subscription_cost':
    'Payments linked to your subscriptions and dated in the period, per currency.',
  'yearInReview.rule.subscriptions_cancelled':
    'Subscriptions whose cancellation date is in the period.',
  'yearInReview.rule.goals_reached':
    'Your goals marked reached during the period (cancelled goals do not count).',
  'yearInReview.rule.kept':
    'Think Twice items you decided to skip during the period, at their price when you skipped them. Kept is not income or savings anywhere else.',
  'yearInReview.rule.group_expenses':
    'Group expenses dated in the period in which you had a share or paid (deleted expenses do not count).',
  'yearInReview.rule.settle_ups':
    'Confirmed settle-ups dated in the period that you paid or received.',
  'yearInReview.rule.unexplained_cash':
    'Cash Drawer counts recorded as unexplained: missing cash, net of extra cash found. It is never part of spending.',
  'yearInReview.rule.loan_interest':
    'The interest of loan installments due in the period that is paid (payments cover interest first), as each loan’s financial years show it.',
  'yearInReview.rule.card_interest':
    'Interest charged on your credit cards in the period, as Credit Card Manager records it.',
  'yearInReview.rule.net_worth_change':
    'Net worth at the end (today while the period is running, otherwise the last daily snapshot in it) minus net worth at your first daily snapshot in the period, per currency.',
  'yearInReview.rule.reimbursements_recovered':
    'Payments received on your reimbursement claims during the period, per currency.',

  // Section details
  'yearInReview.money.currency': 'In {currency}',
  'yearInReview.ranked.share': '{share} of spending',
  'yearInReview.noSpend.days': {
    one: '{count} day without spending',
    other: '{count} days without spending',
  },
  'yearInReview.noSpend.share': {
    one: '{share} of the {count} day counted',
    other: '{share} of the {count} days counted',
  },
  'yearInReview.noSpend.streak': { one: '{count} day in a row', other: '{count} days in a row' },
  'yearInReview.noSpend.counted': 'Counted from {from} to {to}.',
  'yearInReview.subscriptions.payments': {
    one: '{count} payment',
    other: '{count} payments',
  },
  'yearInReview.subscriptions.count': {
    one: 'for {count} subscription',
    other: 'for {count} subscriptions',
  },
  'yearInReview.subscriptions.cancelled': {
    one: '{count} subscription cancelled',
    other: '{count} subscriptions cancelled',
  },
  'yearInReview.goals.count': { one: '{count} goal reached', other: '{count} goals reached' },
  'yearInReview.thinkTwice.items': { one: '{count} item skipped', other: '{count} items skipped' },
  'yearInReview.thinkTwice.note':
    'Kept is what you chose not to spend. It is not income or savings.',
  'yearInReview.groups.expenses': {
    one: '{count} group expense split',
    other: '{count} group expenses split',
  },
  'yearInReview.groups.settleUps': { one: '{count} settle-up', other: '{count} settle-ups' },
  'yearInReview.cash.note':
    'Missing cash in your Cash Drawer counts, net of extra cash found. It is never part of spending.',
  'yearInReview.interest.loans': { one: 'on {count} loan', other: 'across {count} loans' },
  'yearInReview.interest.cards': { one: 'on {count} card', other: 'across {count} cards' },
  'yearInReview.netWorth.changeShare': '{share} since the start',
  'yearInReview.netWorth.start': 'Start ({date}):',
  'yearInReview.netWorth.end': 'End ({date}):',
  'yearInReview.netWorth.endLive': 'Today ({date}):',
  'yearInReview.reimbursements.claims': { one: 'from {count} claim', other: 'from {count} claims' },

  // Share card
  'yearInReview.share.title': 'Share card',
  'yearInReview.share.description':
    'An image made on this device: nothing is uploaded. It shows counts and percentages only, unless you add amounts.',
  'yearInReview.share.make': 'Make a share card',
  'yearInReview.share.showAmounts': 'Show amounts on this card',
  'yearInReview.share.showAmountsHelp':
    'Adds money in and money out for each currency. Only for this card: it is not saved.',
  'yearInReview.share.download': 'Download PNG',
  'yearInReview.share.share': 'Share',
  'yearInReview.share.image': 'Share card image',
  'yearInReview.share.textTitle': 'What the card says',
  'yearInReview.share.failed': 'We couldn’t make the image on this device.',
  'yearInReview.share.unsupported':
    'This browser can’t draw the image. The list below is what the card would say.',
  'yearInReview.card.heading': 'My {period} with Montra',
  'yearInReview.card.soFar': 'So far',
  'yearInReview.card.saved': 'Saved {share} of income',
  'yearInReview.card.noSpend': { one: '{count} no-spend day', other: '{count} no-spend days' },
  'yearInReview.card.streak': {
    one: 'Longest streak: {count} day',
    other: 'Longest streak: {count} days',
  },
  'yearInReview.card.goals': { one: '{count} goal reached', other: '{count} goals reached' },
  'yearInReview.card.cancelled': {
    one: '{count} subscription cancelled',
    other: '{count} subscriptions cancelled',
  },
  'yearInReview.card.skipped': {
    one: '{count} item skipped (Think Twice)',
    other: '{count} items skipped (Think Twice)',
  },
  'yearInReview.card.groupExpenses': {
    one: '{count} group expense split',
    other: '{count} group expenses split',
  },
  'yearInReview.card.settleUps': { one: '{count} settle-up', other: '{count} settle-ups' },
  'yearInReview.card.transactions': {
    one: '{count} transaction recorded',
    other: '{count} transactions recorded',
  },
  'yearInReview.card.moneyIn': 'Money in: {amount}',
  'yearInReview.card.moneyOut': 'Money out: {amount}',
  'yearInReview.card.footer': 'Made on my device with Montra',

  // Dashboard entry card
  'yearInReview.dashboard.title': 'Year in Review',
  'yearInReview.dashboard.body': 'Your {period} recap is ready.',
  'yearInReview.dashboard.bodySoFar': 'Your {period} recap so far.',
  'yearInReview.dashboard.open': 'Open your {period} recap',
} as const satisfies Record<string, Message>;

export default messages;
