import type { Message } from '../../types';

/** English `forecast` messages (source of truth for their keys). */
const messages = {
  // Area
  'forecast.title': 'Forecast',
  'forecast.description':
    'Your projected balance for each day ahead, built only from what is scheduled and planned, and what is safe to spend.',
  'forecast.loading': 'Loading your forecast…',
  'forecast.error': 'We couldn’t load your forecast',
  'forecast.retry': 'Try again',
  'forecast.cancel': 'Cancel',
  'forecast.reloaded': 'This changed somewhere else',
  'forecast.actionFailed': 'That didn’t work',
  'forecast.nav.label': 'Forecast',
  'forecast.nav.forecast': 'Forecast',
  'forecast.nav.planned': 'Planned items',
  'forecast.nav.settings': 'Settings',
  'forecast.empty.title': 'No accounts to forecast',
  'forecast.empty.body': 'Add an account first: the forecast starts from your accounts’ balances.',
  'forecast.empty.action': 'Go to Accounts',
  'forecast.spendingDefault':
    'Using your everyday accounts until you choose your spending accounts.',
  // Controls
  'forecast.horizon.label': 'Days ahead',
  'forecast.horizon.days': '{count} days',
  'forecast.pending.label': 'Include pending transactions',
  'forecast.pending.help': {
    one: 'Today’s balances include {count} pending transaction unless you turn this off.',
    other: 'Today’s balances include {count} pending transactions unless you turn this off.',
  },
  // Safe to spend
  'forecast.safe.title': 'Safe to spend',
  'forecast.safe.eyebrow': 'Safe to spend · {currency}',
  'forecast.safe.shortBy': 'Short by {amount} before {date}',
  'forecast.safe.untilIncome': 'Before your next income on {date}.',
  'forecast.safe.until': 'Up to {date}.',
  'forecast.safe.noIncome':
    'No income is scheduled in the next {days} days, so everything up to {date} is counted.',
  'forecast.safe.showFormula': 'Show how this is worked out ({currency})',
  'forecast.safe.formula': '{balance} − {outflows} − {buffers} = {result}',
  'forecast.safe.formulaWords':
    'Today’s balances of your spending accounts − what is scheduled or planned to leave them in the window − their buffers.',
  'forecast.safe.window': 'Window: {from} to {to}',
  'forecast.safe.accounts': 'Spending accounts',
  'forecast.safe.noAccounts': 'No spending accounts in this currency.',
  'forecast.safe.accountBuffer': 'Buffer {amount}',
  'forecast.safe.itemsCounted': {
    one: '{count} outflow counted',
    other: '{count} outflows counted',
  },
  'forecast.safe.noOutflows': 'Nothing is scheduled to leave these accounts in the window.',
  'forecast.safe.incomeNotCounted': 'Expected today or overdue',
  'forecast.safe.incomeNotCountedHelp': 'Not counted until you record it.',
  'forecast.safe.noSpendingAccounts': 'No spending accounts are chosen, so nothing is worked out.',
  'forecast.safe.chooseAccounts': 'Choose your spending accounts',
  // Low days
  'forecast.low.title': 'Low days',
  'forecast.low.noneBadge': 'No low days',
  'forecast.low.none': 'No account goes under its buffer in the next {count} days.',
  'forecast.low.badge': {
    one: '{count} low day',
    other: '{count} low days',
  },
  'forecast.low.first': 'The first is {date}.',
  'forecast.low.stretch': {
    one: '{from} to {to} ({count} day): lowest {lowest} on {on}',
    other: '{from} to {to} ({count} days): lowest {lowest} on {on}',
  },
  // Chart and table
  'forecast.chart.cardTitle': 'Projected balance',
  'forecast.chart.show': 'Show',
  'forecast.chart.currencyTotal': 'All {currency} accounts (cards and loans not included)',
  'forecast.chart.title': 'Projected balance of {name}',
  'forecast.chart.balance': 'Projected balance',
  'forecast.chart.buffer': 'Buffer',
  'forecast.chart.bufferLegend': 'Buffer {amount}',
  'forecast.chart.today': 'Today',
  'forecast.chart.lastDay': 'On {date}',
  'forecast.chart.lowest': 'Lowest point',
  'forecast.chart.on': 'on {date}',
  'forecast.chart.noBuffer': 'None set',
  'forecast.chart.noBufferLiability': 'Cards and loans have no buffer',
  'forecast.chart.noBufferTotal': 'Buffers are set per account',
  'forecast.chart.pendingIncluded': 'Includes {amount} pending',
  'forecast.chart.pendingExcluded': '{amount} pending taken out',
  'forecast.chart.summary': '{name}: {opening} today, {closing} on {to} (from {from}).',
  'forecast.chart.lowSummary': {
    one: '{count} day is under the buffer.',
    other: '{count} days are under the buffer.',
  },
  'forecast.chart.noLowSummary': 'No day is under the buffer.',
  'forecast.table.caption': 'Day by day: {name}',
  'forecast.table.date': 'Date',
  'forecast.table.balance': 'Balance',
  'forecast.table.change': 'Change',
  'forecast.table.status': 'Buffer',
  'forecast.table.low': 'Low: under the buffer',
  'forecast.table.ok': 'OK',
  'forecast.table.noChange': 'No change',
  // Counted items
  'forecast.items.title': {
    one: 'Counted items ({count})',
    other: 'Counted items ({count})',
  },
  'forecast.items.description': 'Every scheduled and planned item from {from} to {to}, once.',
  'forecast.items.addPlanned': 'Add a planned item',
  'forecast.items.none': 'Nothing is scheduled or planned in the next {count} days.',
  'forecast.items.weekOf': 'Week of {date}',
  'forecast.items.in': 'Money in',
  'forecast.items.out': 'Money out',
  'forecast.items.transfer': 'Transfer',
  'forecast.items.transferAccounts': '{from} → {to}',
  'forecast.items.overdue': 'Overdue since {date}: counts today',
  'forecast.accountSource.default': 'taken from your default account',
  'forecast.basis.estimate_last_amount': 'estimate, last amount',
  'forecast.basis.estimate_expected': 'estimate, expected amount',
  'forecast.source.bill': 'Bill',
  'forecast.source.recurring': 'Recurring',
  'forecast.source.subscription': 'Subscription',
  'forecast.source.loan_emi': 'Loan EMI',
  'forecast.source.card_due': 'Card payment due',
  'forecast.source.sip': 'SIP',
  'forecast.source.deposit_maturity': 'Deposit maturity',
  'forecast.source.insurance_premium': 'Insurance premium',
  'forecast.source.planned': 'Planned item',
  'forecast.source.what_if': 'What-if item',
  // What-if
  'forecast.whatIf.title': 'What if…',
  'forecast.whatIf.description':
    'Switch items off or add a hypothetical one to see the effect. Nothing is saved.',
  'forecast.whatIf.add': 'Add a hypothetical item',
  'forecast.whatIf.addTitle': 'Add a hypothetical item',
  'forecast.whatIf.addHelp': 'It is only used on this screen. Nothing is saved.',
  'forecast.whatIf.addSubmit': 'Add to the what-if',
  'forecast.whatIf.direction': 'Money in or out',
  'forecast.whatIf.noneAdded': 'No hypothetical items added.',
  'forecast.whatIf.remove': 'Remove',
  'forecast.whatIf.switchOff': 'Switch off',
  'forecast.whatIf.countAgain': 'Count again',
  'forecast.whatIf.banner': 'What-if: nothing is saved',
  'forecast.whatIf.bannerBody': 'Switched off: {off}. Hypothetical items: {added}.',
  'forecast.whatIf.updating': 'Updating…',
  'forecast.whatIf.reset': 'Reset',
  'forecast.whatIf.failed': 'The what-if could not be worked out',
  'forecast.whatIf.labelRequired': 'Enter a label.',
  'forecast.whatIf.labelTooLong': 'Use at most 80 characters.',
  'forecast.whatIf.accountRequired': 'Choose an account.',
  'forecast.whatIf.dateRange': 'Choose a date from {min} to {max}.',
  // Excluded
  'forecast.excluded.title': {
    one: 'Not counted ({count})',
    other: 'Not counted ({count})',
  },
  'forecast.excluded.none': 'Every item found is counted.',
  'forecast.excluded.count': {
    one: '{count} item is not counted in the totals.',
    other: '{count} items are not counted in the totals.',
  },
  'forecast.excluded.due': 'due {date}',
  'forecast.excluded.noAmount': 'Amount unknown',
  'forecast.excluded.chooseDefault': 'Choose a default account in Forecast settings',
  'forecast.excluded.reason.amount_unknown': 'Amount unknown',
  'forecast.excluded.reason.no_account':
    'It names no account, and you have no default account in its currency',
  'forecast.excluded.reason.account_inactive': 'Its account is archived or closed',
  'forecast.excluded.reason.currency_mismatch': 'Its currency is not its account’s currency',
  'forecast.excluded.reason.billed_to_card':
    'Billed to a credit card: counted once in that card’s due',
  'forecast.excluded.reason.switched_off': 'Switched off in this what-if',
  // Notes
  'forecast.notes.title': 'How this forecast is built',
  'forecast.notes.defaultAccount':
    'Items that name no account are taken from your default account.',
  'forecast.note.only_scheduled_counted':
    'Only scheduled and planned items are counted; everyday spending is not predicted.',
  'forecast.note.currencies_separate': 'Currencies are kept separate and never added together.',
  'forecast.note.pending_included': {
    one: 'Today’s balances include {count} pending transaction.',
    other: 'Today’s balances include {count} pending transactions.',
  },
  'forecast.note.pending_excluded': {
    one: '{count} pending transaction is taken out of today’s balances.',
    other: '{count} pending transactions are taken out of today’s balances.',
  },
  'forecast.note.estimates_labelled':
    'Amounts that vary use the last amount paid, labelled as an estimate.',
  'forecast.note.overdue_counts_today': 'An overdue unpaid item counts today.',
  // Fields
  'forecast.field.label': 'Label',
  'forecast.field.account': 'Account',
  'forecast.field.amount': 'Amount',
  'forecast.field.date': 'Date',
  'forecast.field.plannedOn': 'Expected on',
  'forecast.field.notes': 'Notes',
  // Planned items
  'forecast.planned.title': 'Planned items',
  'forecast.planned.description':
    'One-off incomes and expenses you expect, such as a bonus or school fees. They are not transactions and never change a balance.',
  'forecast.planned.loading': 'Loading your planned items…',
  'forecast.planned.error': 'We couldn’t load your planned items',
  'forecast.planned.add': 'Add a planned item',
  'forecast.planned.show': 'Show',
  'forecast.planned.tabOpen': 'Open',
  'forecast.planned.tabDone': 'Done',
  'forecast.planned.empty': 'No planned items',
  'forecast.planned.emptyBody': 'Add an income or expense you expect, so the forecast counts it.',
  'forecast.planned.emptyDone': 'Nothing marked done yet',
  'forecast.planned.emptyDoneBody': 'Items you mark done are listed here.',
  'forecast.planned.pastDueTitle': {
    one: 'Did this happen? ({count})',
    other: 'Did these happen? ({count})',
  },
  'forecast.planned.pastDueHelp':
    'Their date has passed. They count today until you mark them done or remove them.',
  'forecast.planned.upcomingTitle': 'Coming up',
  'forecast.planned.doneTitle': 'Done',
  'forecast.planned.didThisHappen': 'Did this happen?',
  'forecast.planned.income': 'Income',
  'forecast.planned.expense': 'Expense',
  'forecast.planned.state.upcoming': 'Upcoming',
  'forecast.planned.state.due_today': 'Due today',
  'forecast.planned.state.past_due': 'Date has passed',
  'forecast.planned.state.done': 'Done',
  'forecast.planned.doneOn': 'Marked done on {date}.',
  'forecast.planned.linkedTransaction': 'See the linked transaction',
  'forecast.planned.accountInactive':
    'Its account is archived or closed, so it is out of the forecast until you choose another account.',
  'forecast.planned.markDone': 'Mark done',
  'forecast.planned.link': 'Link a transaction',
  'forecast.planned.edit': 'Edit',
  'forecast.planned.reopen': 'Reopen',
  'forecast.planned.remove': 'Remove',
  'forecast.planned.removeTitle': 'Remove this planned item?',
  'forecast.planned.removeBody':
    '“{label}” leaves the forecast and this list. It stays in your data export.',
  'forecast.planned.removed': 'Planned item removed',
  'forecast.planned.markedDone': 'Marked done',
  'forecast.planned.reopened': 'Reopened',
  'forecast.planned.added': 'Planned item added',
  'forecast.planned.saved': 'Changes saved',
  'forecast.planned.addTitle': 'Add a planned item',
  'forecast.planned.editTitle': 'Edit planned item',
  'forecast.planned.formHelp': 'A planned item is not a transaction and never changes a balance.',
  'forecast.planned.labelHelp':
    'For example “bonus” or “school fees”. Never a card or account number.',
  'forecast.planned.direction': 'Income or expense',
  'forecast.planned.dateHelp': 'From today to two years ahead.',
  'forecast.planned.labelRequired': 'Enter a label.',
  'forecast.planned.accountRequired': 'Choose an account.',
  'forecast.planned.dateRequired': 'Choose a date.',
  'forecast.planned.addSubmit': 'Add planned item',
  'forecast.planned.saveChanges': 'Save changes',
  // Link a transaction
  'forecast.link.title': 'Link the transaction that happened',
  'forecast.link.help':
    'Choose the transaction that was “{label}”. The item is marked done and leaves the forecast.',
  'forecast.link.loading': 'Looking for matching transactions…',
  'forecast.link.error': 'We couldn’t look for matching transactions',
  'forecast.link.none':
    'No transaction in the same currency and direction within 30 days of its date. You can mark it done without one.',
  'forecast.link.legend': 'Transactions that could match',
  'forecast.link.untitled': 'Transaction',
  'forecast.link.sameAmount': 'Same amount',
  'forecast.link.sameAccount': 'Same account',
  'forecast.link.chooseOne': 'Choose a transaction.',
  'forecast.link.submit': 'Link and mark done',
  // Settings
  'forecast.settings.title': 'Forecast settings',
  'forecast.settings.description':
    'How far ahead to look, which accounts you spend from, the balance you don’t want to go below, and alerts.',
  'forecast.settings.loading': 'Loading your forecast settings…',
  'forecast.settings.error': 'We couldn’t load your forecast settings',
  'forecast.settings.defaultSource':
    'You haven’t chosen spending accounts yet, so your cash, bank, wallet, UPI, debit and prepaid accounts are ticked. Saving keeps what is ticked.',
  'forecast.settings.forecastTitle': 'Forecast',
  'forecast.settings.pendingHelp':
    'Today’s balances are your tracked balances, which include pending transactions. Turn this off to take them out.',
  'forecast.settings.accountsTitle': 'Accounts',
  'forecast.settings.accountsHelp':
    'Safe to spend counts your spending accounts. A buffer is a balance you don’t want to go below: a day under it is a low day.',
  'forecast.settings.liability':
    'Cards and loans are shown in the forecast, but they cannot be spending accounts and have no buffer.',
  'forecast.settings.spending': 'Spending account',
  'forecast.settings.spendingHelp': 'Counts towards safe to spend.',
  'forecast.settings.default': 'Default {currency} account',
  'forecast.settings.defaultHelp':
    'Loan EMIs, card dues and bills or subscriptions that name no account are taken from it. One per currency.',
  'forecast.settings.buffer': 'Buffer for {name}',
  'forecast.settings.bufferHelp': 'Leave empty for none.',
  'forecast.settings.alertsTitle': 'Alerts',
  'forecast.settings.alertsHelp':
    'Both are off until you turn them on. They never show an amount or a name.',
  'forecast.settings.alertLow': 'Tell me when a balance may run low',
  'forecast.settings.alertLowText':
    'You will get: “A balance may run low in the coming days.” At most once per account for each low stretch.',
  'forecast.settings.alertPlanned': 'Tell me when a planned item’s date has passed',
  'forecast.settings.alertPlannedText':
    'You will get: “A planned item’s date has passed.” Once per item.',
  'forecast.settings.save': 'Save settings',
  'forecast.settings.saved': 'Forecast settings saved',
  // Errors
  'forecast.errors.notFound': 'It wasn’t found. It may have been removed, or it isn’t yours.',
  'forecast.errors.changedElsewhere':
    'It was changed somewhere else, so we’ve loaded the latest version. Check it and try again.',
  'forecast.errors.contains_secret':
    'Remove the card number, PIN or password: Montra never stores them.',
  'forecast.errors.date_out_of_range': 'Choose a date from {min} to {max}.',
  'forecast.errors.date_out_of_range_generic': 'Choose a date from today to two years ahead.',
  'forecast.errors.amount_required_for_currency':
    'This account uses another currency. Enter the amount again.',
  'forecast.errors.planned_transaction_mismatch.currency':
    'That transaction is in another currency than the planned item.',
  'forecast.errors.planned_transaction_mismatch.direction':
    'That transaction goes the other way: an income needs money in, an expense money out.',
  'forecast.errors.planned_transaction_mismatch.status':
    'That transaction can’t be linked (it is voided or not posted).',
  'forecast.errors.planned_transaction_mismatch.generic':
    'That transaction doesn’t match the planned item.',
  'forecast.errors.planned_transaction_already_linked':
    'That transaction is already linked to another planned item.',
  'forecast.errors.planned_item_done': 'This planned item is marked done. Reopen it to change it.',
  'forecast.errors.planned_item_open': 'This planned item is already open.',
  'forecast.errors.liability_account_no_buffer':
    'Cards and loans can’t be spending or default accounts and have no buffer.',
  'forecast.errors.one_default_account_per_currency': 'Choose one default {currency} account.',
  'forecast.errors.one_default_account_per_currency_generic':
    'Choose one default account per currency.',
  'forecast.errors.record_limit_reached':
    'You can keep up to {limit} open planned items. Mark done or remove ones you no longer need.',
  'forecast.errors.record_limit_reached_generic':
    'You have reached the limit of open planned items. Mark done or remove ones you no longer need.',
} as const satisfies Record<string, Message>;

export default messages;
