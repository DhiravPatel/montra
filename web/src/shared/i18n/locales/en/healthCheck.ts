import type { Message } from '../../types';

/** English `healthCheck` messages (source of truth for their keys). */
const messages = {
  // Area
  'healthCheck.title': 'Money health check',
  'healthCheck.description':
    'A short checklist of measures of your own money: each with its number, how it was worked out and how it has moved. You decide what matters.',
  'healthCheck.loading': 'Working out your health check…',
  'healthCheck.error': 'We couldn’t load your health check',
  'healthCheck.reloaded': 'This changed somewhere else',
  'healthCheck.nav.label': 'Health check',
  'healthCheck.nav.check': 'Health check',
  'healthCheck.nav.settings': 'Settings',
  'healthCheck.yes': 'Yes',
  'healthCheck.no': 'No',
  // Headline (no score)
  'healthCheck.hero.title': 'Measures in the good band',
  'healthCheck.hero.headline': '{good} of {shown} in the good band',
  'healthCheck.hero.watch': { one: '{count} to watch', other: '{count} to watch' },
  'healthCheck.hero.attention': {
    one: '{count} needs attention',
    other: '{count} need attention',
  },
  'healthCheck.hero.notEnough': {
    one: '{count} without enough data',
    other: '{count} without enough data',
  },
  'healthCheck.note.rules_of_thumb':
    'The bands are common rules of thumb, not targets: change any threshold in Settings.',
  'healthCheck.note.not_advice':
    'Nothing here is advice; each measure links to where its inputs live.',
  'healthCheck.note.base_currency_only':
    'Only figures in {currency}, your base currency, are counted; other currencies are listed as not included and never converted.',
  'healthCheck.liquidDefault':
    'Until you choose, your active cash, bank, savings and wallet accounts count as liquid.',
  'healthCheck.chooseLiquid': 'Choose liquid accounts',
  'healthCheck.empty.title': 'Most measures need more records',
  'healthCheck.empty.body':
    'The measures are worked out from your accounts, transactions, budgets, bills, loans, cards and policies.',
  'healthCheck.empty.action': 'Go to Accounts',
  'healthCheck.allHidden': 'Every measure is hidden.',
  'healthCheck.showMeasures': 'Show measures in Settings',
  'healthCheck.hidden.title': 'Hidden measures',
  'healthCheck.hidden.change': 'Change in Settings',
  'healthCheck.asOf': 'Worked out for {date}.',
  'healthCheck.viewNet':
    'Spending leaves out what employers paid back through claims (your reimbursement view).',
  'healthCheck.viewGross':
    'Spending includes what employers paid back through claims (your reimbursement view).',
  // Snapshots
  'healthCheck.snapshot.save': 'Save snapshot',
  'healthCheck.snapshot.saved': 'Snapshot saved',
  'healthCheck.snapshot.savedToday': 'You saved a snapshot today; you can save another tomorrow.',
  'healthCheck.snapshot.last': 'Last snapshot: {date}.',
  'healthCheck.snapshot.none': 'No snapshot saved yet.',
  'healthCheck.snapshot.nextMonthly': 'A snapshot is saved for you on {date}.',
  // Measures
  'healthCheck.measure.cushion': 'Cushion',
  'healthCheck.measure.savings_rate': 'Savings rate',
  'healthCheck.measure.debt_load': 'Debt load',
  'healthCheck.measure.card_utilization': 'Card utilization',
  'healthCheck.measure.budgets_kept': 'Budgets kept',
  'healthCheck.measure.bills_on_time': 'Bills on time',
  'healthCheck.measure.cover_on_record': 'Cover on record',
  'healthCheck.measure.records_up_to_date': 'Records up to date',
  'healthCheck.band.good': 'Good',
  'healthCheck.band.watch': 'Watch',
  'healthCheck.band.attention': 'Attention',
  'healthCheck.band.not_enough_data': 'Not enough data',
  'healthCheck.band.hidden': 'Hidden',
  'healthCheck.figure.months': '{value} months',
  'healthCheck.figure.records': {
    one: '{count} day since your last transaction · {share} uncategorized',
    other: '{count} days since your last transaction · {share} uncategorized',
  },
  'healthCheck.figure.cover': '{count} of {of} on record',
  'healthCheck.ruleOfThumb': '(the common rule of thumb)',
  'healthCheck.yourThreshold': '(your own threshold)',
  'healthCheck.thresholds.percentHigher':
    'Good at {good} or more · watch from {attention} up to {good} · attention below {attention}.',
  'healthCheck.thresholds.percentLower':
    'Good at {good} or less · watch above {good} up to {attention} · attention above {attention}.',
  'healthCheck.thresholds.monthsHigher':
    'Good at {good} months or more · watch from {attention} up to {good} · attention below {attention} months.',
  'healthCheck.thresholds.cover':
    'Good when every kind you want ({kinds}) is on record · watch when some are · attention when none is.',
  'healthCheck.thresholds.records':
    'Good within {goodDays} days and at most {share} uncategorized · attention after {attentionDays} days · watch otherwise.',
  'healthCheck.cover.health': 'health',
  'healthCheck.cover.life': 'life',
  'healthCheck.howWorkedOut': 'How this is worked out',
  'healthCheck.whereInputsLive': 'Where the inputs live',
  'healthCheck.historyLink': 'History',
  'healthCheck.historyOf': 'History of {name}',
  'healthCheck.goToInputs': 'Go to where it lives',
  'healthCheck.chooseEssentials': 'Choose essential categories',
  'healthCheck.notIncluded': 'Not included (other currencies): {currencies}.',
  'healthCheck.rounding.down':
    'Rounded down to the last place shown, so the figure never looks better than it is.',
  'healthCheck.rounding.up':
    'Rounded up to the last place shown, so the figure never looks better than it is.',
  'healthCheck.formula.cushion_v1':
    'Balances of your liquid accounts today ÷ (essential spending over the last 3 full months ÷ 3), in months.',
  'healthCheck.formula.savings_rate_v1':
    '(Income − spending) ÷ income over the last 3 full months. Transfers are never income or spending; refunds reduce spending.',
  'healthCheck.formula.debt_load_v1':
    '(Monthly EMIs of open loans + the minimum due of each card’s latest statement) ÷ (income over the last 3 full months ÷ 3). A card EMI is counted once, in its card’s minimum due.',
  'healthCheck.formula.card_utilization_v1':
    'Outstanding on cards that have a credit limit ÷ their limits.',
  'healthCheck.formula.budgets_kept_v1':
    'Budget periods that stayed within their limit ÷ budget periods, over the last 3 closed periods of each budget.',
  'healthCheck.formula.bills_on_time_v1':
    'Bills paid on or before their due date ÷ bills due, over the last 3 full months. Skipped bills were never due.',
  'healthCheck.formula.cover_on_record_v1':
    'The kinds of cover you want on record (health, life) that have an active policy recorded in Insurance.',
  'healthCheck.formula.records_up_to_date_v1':
    'Days since your latest transaction, and the share of the last 30 days’ income, expense and refund transactions without a category.',
  'healthCheck.period.last_3_full_months': 'Covers {from} to {to} (the last 3 full months).',
  'healthCheck.period.last_3_closed_periods':
    'Covers {from} to {to} (the last 3 closed periods of each budget).',
  'healthCheck.period.today': 'As of {from}.',
  'healthCheck.period.last_30_days': 'Covers {from} to {to} (the last 30 days).',
  'healthCheck.input.liquid_balance': 'Liquid balances today',
  'healthCheck.input.essential_spending': 'Essential spending, 3 months',
  'healthCheck.input.income': 'Income, 3 months',
  'healthCheck.input.spending': 'Spending, 3 months',
  'healthCheck.input.months_recorded': 'Months with records (of 3)',
  'healthCheck.input.months_counted': 'Months averaged over',
  'healthCheck.input.monthly_emis': 'Monthly EMIs',
  'healthCheck.input.card_minimum_dues': 'Card minimum dues',
  'healthCheck.input.cards_outstanding': 'Outstanding on cards with a limit',
  'healthCheck.input.cards_limits': 'Their credit limits',
  'healthCheck.input.cards_without_limit': 'Cards without a limit (left out)',
  'healthCheck.input.budget_periods_kept': 'Budget periods within limit',
  'healthCheck.input.budget_periods': 'Budget periods',
  'healthCheck.input.bills_paid_on_time': 'Bills paid on time',
  'healthCheck.input.bills_due': 'Bills due',
  'healthCheck.input.bills_payment_date_unknown': 'Paid bills with no linked payment (left out)',
  'healthCheck.input.health_cover_recorded': 'Active health policy recorded',
  'healthCheck.input.life_cover_recorded': 'Active life policy recorded',
  'healthCheck.input.days_since_last_transaction': 'Days since your last transaction',
  'healthCheck.input.last_transaction_on': 'Last transaction',
  'healthCheck.input.transactions_30_days': 'Transactions in the last 30 days',
  'healthCheck.input.uncategorized_30_days': 'Of those, without a category',
  'healthCheck.parts.title': 'Counted records',
  'healthCheck.parts.limit': 'Limit',
  'healthCheck.part.no_limit_recorded': 'No credit limit recorded: left out',
  'healthCheck.part.statement_not_recorded': 'Statement not recorded: the minimum due is missing',
  'healthCheck.part.billed_to_card': 'A card EMI: counted once, in the card’s minimum due',
  'healthCheck.part.moratorium': 'In a moratorium: no EMI is due now',
  'healthCheck.reason.essential_categories_not_chosen':
    'Choose which spending categories are essential first: the cushion does not guess.',
  'healthCheck.reason.no_liquid_accounts': 'No liquid account in your base currency.',
  'healthCheck.reason.no_essential_spending':
    'No essential spending was recorded in the last 3 full months.',
  'healthCheck.reason.months_not_recorded':
    'Not every one of the last 3 full months has records in your base currency.',
  'healthCheck.reason.no_income': 'No income was recorded in the last 3 full months.',
  'healthCheck.reason.card_statement_missing':
    'A card that owes money has no statement recorded, so its minimum due is missing.',
  'healthCheck.reason.no_cards': 'No credit card is managed in Cards.',
  'healthCheck.reason.no_card_limits': 'None of your cards has a credit limit recorded.',
  'healthCheck.reason.no_closed_budget_periods':
    'No budget has a closed period yet in your base currency.',
  'healthCheck.reason.no_bills_due': 'No bill fell due in the last 3 full months.',
  'healthCheck.reason.no_transactions': 'No transaction has been recorded yet.',
  'healthCheck.reason.source_unavailable': 'This measure’s inputs are not available right now.',
  // History
  'healthCheck.history.title': 'History',
  'healthCheck.history.description':
    'From the snapshots saved on the 1st of each month and the ones you saved. Snapshots keep figures, not records.',
  'healthCheck.history.pageDescription': 'This measure today and in every saved snapshot.',
  'healthCheck.history.loading': 'Loading the history…',
  'healthCheck.history.error': 'We couldn’t load this history',
  'healthCheck.history.empty': 'No snapshots yet',
  'healthCheck.history.emptyBody':
    'Save a snapshot on the health check, or wait for the one saved for you on the 1st.',
  'healthCheck.history.back': 'Back to the health check',
  'healthCheck.history.chart': '{name} over time',
  'healthCheck.history.summary': {
    one: '{count} snapshot from {from} to {to}.',
    other: '{count} snapshots from {from} to {to}.',
  },
  'healthCheck.history.caption': '{name} in each snapshot',
  'healthCheck.history.date': 'Date',
  'healthCheck.history.kind': 'Saved',
  'healthCheck.history.figure': 'Figure',
  'healthCheck.history.band': 'Band',
  'healthCheck.history.thresholds': 'Thresholds then',
  'healthCheck.history.monthly': 'Monthly',
  'healthCheck.history.manual': 'By you',
  'healthCheck.history.noFigure': 'No figure',
  'healthCheck.history.list': 'Snapshots, newest first',
  'healthCheck.history.days': { one: '{count} day', other: '{count} days' },
  'healthCheck.history.unknownTitle': 'Measure',
  'healthCheck.history.unknown': 'There is no such measure',
  'healthCheck.history.unknownBody': 'Open the health check to see every measure.',
  // Settings
  'healthCheck.settings.title': 'Health check settings',
  'healthCheck.settings.description':
    'Change any threshold, choose your liquid accounts and essential categories, hide measures and choose the monthly notice.',
  'healthCheck.settings.loading': 'Loading your settings…',
  'healthCheck.settings.error': 'We couldn’t load your settings',
  'healthCheck.settings.saved': 'Health check settings saved',
  'healthCheck.settings.save': 'Save settings',
  'healthCheck.settings.fixErrors': 'Check the highlighted fields.',
  'healthCheck.settings.invalidNumber': 'Enter a number with at most two decimals.',
  'healthCheck.settings.thresholdsTitle': 'Thresholds',
  'healthCheck.settings.thresholdsHelp':
    'Changing a threshold changes only the band, never the figure. Percentages are typed as numbers (30 means 30 %).',
  'healthCheck.settings.ruleOfThumbIs': 'Rule of thumb: {text}',
  'healthCheck.settings.useRuleOfThumb': 'Use the rule of thumb for {name}',
  'healthCheck.settings.usingRuleOfThumb': 'Using the rule of thumb.',
  'healthCheck.settings.goodAtLeast': '{name}: good at (%) or more',
  'healthCheck.settings.attentionBelow': '{name}: attention below (%)',
  'healthCheck.settings.goodAtMost': '{name}: good at (%) or less',
  'healthCheck.settings.attentionAbove': '{name}: attention above (%)',
  'healthCheck.settings.goodMonths': '{name}: good at (months) or more',
  'healthCheck.settings.attentionMonths': '{name}: attention below (months)',
  'healthCheck.settings.goodDays': '{name}: good within (days)',
  'healthCheck.settings.goodShare': '{name}: at most uncategorized (%)',
  'healthCheck.settings.attentionDays': '{name}: attention after (days)',
  'healthCheck.settings.requireCover': 'I want {kind} cover on record',
  'healthCheck.settings.liquidTitle': 'Liquid accounts',
  'healthCheck.settings.liquidHelp':
    'The balances the cushion counts: money you could use within days.',
  'healthCheck.settings.liquidSource': 'Which accounts are liquid',
  'healthCheck.settings.liquidDefault': 'The default accounts',
  'healthCheck.settings.liquidChosen': 'Accounts I choose',
  'healthCheck.settings.liquidChosenHelp': 'Only the accounts you tick below count.',
  'healthCheck.settings.liquidAccounts': 'Liquid accounts',
  'healthCheck.settings.noAccounts': 'You have no active accounts that can be liquid.',
  'healthCheck.settings.liabilitiesNever': 'Cards and loans are never liquid.',
  'healthCheck.settings.essentialTitle': 'Essential categories',
  'healthCheck.settings.essentialHelp':
    'The spending the cushion is measured against, such as rent, groceries and utilities. None is chosen for you. A category includes its subcategories.',
  'healthCheck.settings.noCategories': 'You have no active spending categories.',
  'healthCheck.settings.includedWithParent': 'Included with its parent category.',
  'healthCheck.settings.hiddenTitle': 'Hidden measures',
  'healthCheck.settings.hiddenHelp':
    'A hidden measure is left out of the headline and the snapshots keep it as hidden.',
  'healthCheck.settings.hide': 'Hide {name}',
  'healthCheck.settings.notifyTitle': 'Monthly notice',
  'healthCheck.settings.notify': 'Tell me when my monthly health check is ready',
  'healthCheck.settings.notifyHelp':
    'Off by default. Sent once a month after the snapshot on the 1st; it never carries a figure. You can also turn it off in notification settings.',
  'healthCheck.settings.exampleNote': 'For example, type 30 for {example}.',
  // Errors
  'healthCheck.errors.threshold_order':
    'The good boundary must be on the good side of the attention boundary.',
  'healthCheck.errors.threshold_out_of_range': 'This boundary is out of range.',
  'healthCheck.errors.cover_required_invalid': 'Choose health, life or both.',
  'healthCheck.errors.liability_not_liquid': 'Cards and loans are never liquid.',
  'healthCheck.errors.health_snapshot_saved_today':
    'You already saved a snapshot today. You can save another tomorrow.',
  'healthCheck.errors.notFound': 'This was not found.',
  'healthCheck.errors.changedElsewhere':
    'Your settings were changed somewhere else. We loaded what is saved now: make your changes again.',
} as const satisfies Record<string, Message>;

export default messages;
