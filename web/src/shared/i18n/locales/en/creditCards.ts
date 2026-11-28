import type { Message } from '../../types';

/** English `creditCards` messages (source of truth for their keys). */
const messages = {
  // Shared
  'creditCards.title': 'Credit cards',
  'creditCards.description':
    'Billing cycles, your statement next to what Montra recorded, due dates, minimum due and how much of each limit you use. All from your own statements: Montra never moves money and never stores a card number.',
  'creditCards.backToList': 'Back to cards',
  'creditCards.notFound': 'Card not found',
  'creditCards.notFoundBody': 'It may no longer be managed here, or the link is wrong.',
  'creditCards.nameLast4': '{name} ending {last4}',
  'creditCards.last4Label': 'Ending {last4}',
  'creditCards.balance': 'Balance today:',
  'creditCards.needsDays':
    'Set this card’s statement day and due day to see its billing cycles and due dates.',
  'creditCards.openSettings': 'Open card settings',
  'creditCards.nextDue': 'Next due on {date}',
  'creditCards.nextDueEstimated': 'Next due on {date} (estimate from the due day)',
  'creditCards.interestFree': {
    one: 'Spend today, pay by {date} — {count} day',
    other: 'Spend today, pay by {date} — {count} days',
  },
  'creditCards.privacyNote':
    'Only the last 4 digits are kept, as a label. Montra never asks for a full card number, CVV, PIN or OTP.',
  'creditCards.restore': 'Manage again',
  'creditCards.restoreLabel': 'Manage {name} again',
  'creditCards.restored': 'The card is managed here again.',

  // Statuses
  'creditCards.status.paid_in_full': 'Paid in full',
  'creditCards.status.minimum_paid': 'Minimum paid',
  'creditCards.status.partially_paid': 'Partially paid',
  'creditCards.status.unpaid': 'Unpaid',
  'creditCards.status.overdue': 'Overdue',
  'creditCards.status.paid_late': 'Paid late',
  'creditCards.status.paid_lateHelp':
    'Paid after the due date. Your bank may charge a late fee and interest.',
  'creditCards.status.not_recorded': 'Statement not recorded',

  // Estimates
  'creditCards.estimate.badge': 'Estimate',
  'creditCards.estimate.note': 'Estimate — record your statement for exact figures.',
  'creditCards.estimate.noMinimum':
    'The minimum due is never estimated: it comes only from your statement.',

  // Utilization
  'creditCards.utilization.label': 'Credit limit used on {name}',
  'creditCards.utilization.used': '{percent} % of limit used',
  'creditCards.utilization.valueText': '{percent} % of limit used: {outstanding} of {limit}',
  'creditCards.utilization.ofLimit': '{outstanding} of {limit}',
  'creditCards.utilization.note': 'Using more than 30 % of a limit can lower credit scores.',
  'creditCards.utilization.noLimit': 'No credit limit set, so utilization isn’t shown.',
  'creditCards.utilization.setLimit': 'Set the limit',
  'creditCards.utilization.how': 'How is this calculated?',
  'creditCards.utilization.howBody':
    'Outstanding ÷ credit limit × 100 = {outstanding} ÷ {limit} × 100 = {percent} %.',
  'creditCards.utilization.rounding':
    'Outstanding is what the card account owes today. Rounded half up to 2 decimals.',
  'creditCards.explain.formula': 'Formula:',

  // List
  'creditCards.list.title': 'Your cards',
  'creditCards.list.count': {
    one: '{count} of up to {max} card managed',
    other: '{count} of up to {max} cards managed',
  },
  'creditCards.list.loading': 'Loading your cards…',
  'creditCards.list.error': 'We couldn’t load your cards',
  'creditCards.list.empty': 'No cards managed yet',
  'creditCards.list.emptyBody':
    'Pick one of your credit-card accounts to see its billing cycles, due dates and utilization.',
  'creditCards.list.emptyNoAccounts':
    'Add a credit-card account in Accounts first, then manage it here.',
  'creditCards.archived.title': 'No longer managed',
  'creditCards.archived.description':
    'Their statements, fee tags and EMIs are kept. Manage a card again to see it above.',
  'creditCards.archived.badge': 'Not managed',
  'creditCards.archived.notice':
    'This card is no longer managed here. Its history is kept; manage it again to record statements or change settings.',
  'creditCards.archived.archive': 'Stop managing',
  'creditCards.archived.archiveTitle': 'Stop managing this card?',
  'creditCards.archived.archiveBody':
    'It leaves the overview, reminders, the calendar and the debt-free planner. Statements, fee tags and EMIs are kept, and the account is not changed.',
  'creditCards.archived.restoreTitle': 'Manage this card again?',
  'creditCards.archived.restoreBody':
    'It comes back to the overview, reminders and the calendar, and counts toward your card limit again.',
  'creditCards.archived.done': 'The card is no longer managed here.',

  // Manage a card
  'creditCards.manage.open': 'Manage a card',
  'creditCards.manage.title': 'Manage a card',
  'creditCards.manage.description':
    'Pick one of your credit-card accounts. Montra works out its cycles from the statement day and due day.',
  'creditCards.manage.account': 'Credit-card account',
  'creditCards.manage.accountOption': '{name} ({currency})',
  'creditCards.manage.accountOptionLast4': '{name} ending {last4} ({currency})',
  'creditCards.manage.createAccount': 'Create a credit-card account in Accounts',
  'creditCards.manage.daysNeeded':
    'This account has no statement day or due day yet. Enter them from your statement.',
  'creditCards.manage.noAccounts':
    'Every credit-card account you have is already managed here, or you have none yet.',
  'creditCards.manage.submit': 'Manage card',
  'creditCards.manage.done': 'The card is managed here now.',

  // Card detail
  'creditCards.detail.title': 'Card',
  'creditCards.detail.loading': 'Loading the card…',
  'creditCards.detail.error': 'We couldn’t load this card',
  'creditCards.detail.overview': 'At a glance',
  'creditCards.actions.recordStatement': 'Record statement',
  'creditCards.actions.recordPayment': 'Record payment',
  'creditCards.actions.addFee': 'Add fee',
  'creditCards.actions.emi': 'Turn a purchase into an EMI',
  'creditCards.actions.settings': 'Settings',

  // Current cycle: billed vs unbilled
  'creditCards.current.title': 'Billed and unbilled',
  'creditCards.current.description':
    'Billed is your last statement (or Montra’s estimate). Unbilled is what you have spent since, which will be on the next statement.',
  'creditCards.current.transactions': 'Unbilled transactions',
  'creditCards.current.caption': 'Unbilled transactions in the current cycle, oldest first',
  'creditCards.current.empty': 'Nothing on this card in the current cycle yet.',
  'creditCards.billed.title': 'Billed (last statement)',
  'creditCards.billed.cycle': 'Cycle {range}',
  'creditCards.billed.estimate': 'Montra’s cycle total',
  'creditCards.billed.dueEstimated': 'Due date (from the due day)',
  'creditCards.billed.paidOnTime': 'Paid by the due date',
  'creditCards.billed.paidAfterDue': 'Paid after the due date',
  'creditCards.billed.remaining': 'Left to pay',
  'creditCards.billed.montraTotal': 'Montra’s cycle total',
  'creditCards.billed.difference': 'Statement − Montra',
  'creditCards.billed.compare': 'Compare this statement with Montra',
  'creditCards.unbilled.title': 'Unbilled (current cycle)',
  'creditCards.unbilled.cycle': 'Cycle {range}',
  'creditCards.unbilled.total': 'Unbilled total',
  'creditCards.unbilled.spends': 'Spends',
  'creditCards.unbilled.credits': 'Refunds and credits',
  'creditCards.unbilled.payments': 'Payments (not counted)',
  'creditCards.unbilled.statementOn': 'Statement date',
  'creditCards.unbilled.dueOn': 'Due date (estimate from the due day)',
  'creditCards.cycleTotal.how': 'How is the cycle total calculated?',
  'creditCards.cycleTotal.howBody': {
    one: 'Spends − refunds and credits = {spends} − {credits} = {total}, from {count} transaction.',
    other:
      'Spends − refunds and credits = {spends} − {credits} = {total}, from {count} transactions.',
  },
  'creditCards.cycleTotal.payments':
    'Payments to the card ({payments}) are shown but never counted as spend.',

  // Transactions
  'creditCards.txn.date': 'Date',
  'creditCards.txn.description': 'Transaction',
  'creditCards.txn.kind': 'Counts as',
  'creditCards.txn.amount': 'Amount',
  'creditCards.txn.counted': 'Counted',
  'creditCards.txn.total': 'Total',
  'creditCards.txn.untitled': 'Untitled transaction',
  'creditCards.txn.pending': 'Pending',
  'creditCards.txnKind.spend': 'Spend',
  'creditCards.txnKind.credit': 'Refund or credit',
  'creditCards.txnKind.payment': 'Payment (not counted)',
  'creditCards.txnKind.not_counted': 'Not counted',

  // Statements list
  'creditCards.statements.title': 'Statements',
  'creditCards.statements.description':
    'The last 12 closed cycles. A statement you recorded is compared with Montra’s cycle total; without one, Montra shows its estimate.',
  'creditCards.statements.caption': 'Statements, newest first',
  'creditCards.statements.empty': 'No closed cycles yet.',
  'creditCards.statements.date': 'Statement date',
  'creditCards.statements.statement': 'Statement',
  'creditCards.statements.montra': 'Montra',
  'creditCards.statements.difference': 'Difference',
  'creditCards.statements.status': 'Status',
  'creditCards.statements.actions': 'Actions',
  'creditCards.statements.noDifference': 'None shown',
  'creditCards.statements.compare': 'Compare',
  'creditCards.statements.compareLabel': 'Compare the {date} statement with Montra',
  'creditCards.statements.edit': 'Edit',
  'creditCards.statements.editLabel': 'Edit the {date} statement',
  'creditCards.statements.history': 'History',
  'creditCards.statements.historyLabel': 'History of the {date} statement',
  'creditCards.statements.void': 'Void',
  'creditCards.statements.voidLabel': 'Void the {date} statement',
  'creditCards.statements.record': 'Record',
  'creditCards.statements.recordLabel': 'Record the {date} statement',
  'creditCards.voided.title': 'Voided statements',
  'creditCards.voided.description': 'Statements you voided. Their history is kept.',
  'creditCards.voided.statement': 'Statement of {date}',
  'creditCards.voided.at': 'Voided on {when}',
  'creditCards.voided.historyLabel': 'History of the voided {date} statement',

  // Record a statement
  'creditCards.statement.title': 'Record a statement',
  'creditCards.statement.editTitle': 'Edit a statement',
  'creditCards.statement.description':
    'Copy the figures from your bank’s statement PDF or SMS. Edits keep the earlier values in the history.',
  'creditCards.statement.date': 'Statement date',
  'creditCards.statement.dateHelp': 'Closed cycles without a recorded statement.',
  'creditCards.statement.dateOption': '{date} (cycle {range})',
  'creditCards.statement.dateRequired': 'Choose the statement date.',
  'creditCards.statement.amount': 'Statement amount',
  'creditCards.statement.amountHelp': 'The total amount due on the statement.',
  'creditCards.statement.minimum': 'Minimum due',
  'creditCards.statement.minimumHelp': 'As printed on the statement; at most the statement amount.',
  'creditCards.statement.dueDate': 'Due date',
  'creditCards.statement.dueDateHelp':
    'The payment due date on the statement (after the statement date, within 90 days).',
  'creditCards.statement.dueRequired': 'Enter the due date.',
  'creditCards.statement.points': 'Reward points',
  'creditCards.statement.pointsInvalid': 'Enter whole points, or leave it empty.',
  'creditCards.statement.submit': 'Record statement',
  'creditCards.statement.save': 'Save changes',
  'creditCards.statement.recorded': 'Statement recorded.',
  'creditCards.statement.edited': 'Statement updated. The earlier values are in its history.',
  'creditCards.statement.gone': 'This statement is no longer recorded. Close this and try again.',
  'creditCards.statement.nothingToRecord':
    'Every closed cycle already has a recorded statement. Edit one from the statements list instead.',
  'creditCards.statement.voidTitle': 'Void this statement?',
  'creditCards.statement.voidBody':
    'It is kept in the history, and the cycle shows Montra’s estimate again until you record a statement.',
  'creditCards.statement.voided': 'Statement voided.',
  'creditCards.history.title': 'Statement history',
  'creditCards.history.description': 'Every version, newest first.',
  'creditCards.history.loading': 'Loading the history…',
  'creditCards.history.error': 'We couldn’t load the history',
  'creditCards.history.for': 'Statement of {date}.',
  'creditCards.history.voided': 'It is voided.',
  'creditCards.history.revision': 'Version {number}: {change}',
  'creditCards.history.change.recorded': 'recorded',
  'creditCards.history.change.edited': 'edited',
  'creditCards.history.change.voided': 'voided',

  // Record a payment
  'creditCards.payment.title': 'Record a card payment',
  'creditCards.payment.description':
    'Records a payment you already made from one of your accounts to this card, as a transfer. Montra never moves money.',
  'creditCards.payment.from': 'Paid from',
  'creditCards.payment.fromHelp': 'Your accounts in the card’s currency.',
  'creditCards.payment.fromRequired': 'Choose the account you paid from.',
  'creditCards.payment.noSources':
    'Add a bank or savings account in the card’s currency to record a payment.',
  'creditCards.payment.amount': 'Amount paid',
  'creditCards.payment.date': 'Paid on',
  'creditCards.payment.dateRequired': 'Enter the date you paid.',
  'creditCards.payment.noMoneyMoves':
    'This only records the payment. The status counts payments between the statement date and the due date.',
  'creditCards.payment.submit': 'Record payment',
  'creditCards.payment.done': 'Payment recorded.',
  'creditCards.payment.transferDescription': 'Card payment: {name}',

  // Fees
  'creditCards.fees.title': 'Fees and interest',
  'creditCards.fees.description':
    'Charges you tagged as fees, per cycle (the last 12 months), by kind.',
  'creditCards.fees.empty': 'No fees recorded.',
  'creditCards.fees.cycle': 'Cycle {range}',
  'creditCards.feeKind.finance_charge': 'Finance charges',
  'creditCards.feeKind.late_fee': 'Late fee',
  'creditCards.feeKind.gst': 'GST',
  'creditCards.feeKind.annual_fee': 'Annual fee',
  'creditCards.feeKind.other': 'Other fee',
  'creditCards.fee.title': 'Add a fee',
  'creditCards.fee.description':
    'Tag a charge already on the card, or record a new one from your statement.',
  'creditCards.fee.kind': 'Kind of fee',
  'creditCards.fee.mode': 'The charge',
  'creditCards.fee.modeTag': 'It’s already on the card',
  'creditCards.fee.modeNew': 'Record a new charge',
  'creditCards.fee.charge': 'Charge on the card',
  'creditCards.fee.chargeHelp': 'Spends in the current and the last cycle.',
  'creditCards.fee.loading': 'Loading the charges…',
  'creditCards.fee.noCharges': 'No untagged charges in the current or last cycle.',
  'creditCards.fee.pickRequired': 'Choose the charge.',
  'creditCards.fee.amount': 'Amount charged',
  'creditCards.fee.date': 'Charged on',
  'creditCards.fee.dateRequired': 'Enter the date it was charged.',
  'creditCards.fee.note': 'Note',
  'creditCards.fee.noteHelp': 'Never a card number.',
  'creditCards.fee.submit': 'Add fee',
  'creditCards.fee.done': 'Fee recorded.',
  'creditCards.fee.remove': 'Remove tag',
  'creditCards.fee.removeLabel': 'Remove the {kind} tag of {amount}',
  'creditCards.fee.removeTitle': 'Remove this fee tag?',
  'creditCards.fee.removeBody':
    'The transaction stays on the card; only the fee tag is removed (and kept in the history).',
  'creditCards.fee.removed': 'Fee tag removed.',

  // EMIs
  'creditCards.emis.title': 'Card EMIs',
  'creditCards.emis.description':
    'Purchases turned into EMIs. Each is a loan in Loans & EMIs; balances never change.',
  'creditCards.emis.empty': 'No card EMIs.',
  'creditCards.emis.months': { one: '{count} month', other: '{count} months' },
  'creditCards.emis.openLoan': 'Open the loan',
  'creditCards.emi.title': 'Turn a purchase into an EMI',
  'creditCards.emi.description':
    'Creates one loan in Loans & EMIs, linked to the purchase, with its first EMI on the due date of the statement that includes it.',
  'creditCards.emi.purchase': 'Purchase',
  'creditCards.emi.kindLabel': 'Kind of EMI',
  'creditCards.emi.kind.no_cost': 'No-cost EMI',
  'creditCards.emi.kind.standard': 'Standard EMI (with interest)',
  'creditCards.emi.tenure': 'Number of EMIs (months)',
  'creditCards.emi.tenureInvalid': 'Enter 1 to {max} months.',
  'creditCards.emi.tenureHelp':
    'Up to {max} months: a no-cost EMI runs for at most 60, a standard one for at most 120.',
  'creditCards.emi.firstDue': 'First EMI on',
  'creditCards.emi.firstDueHelp':
    'Filled in with the due date of the statement that includes the purchase. Leave it empty and Montra works it out.',
  'creditCards.emi.firstDueInvalid':
    'Pick a date after the purchase ({date}) and no more than a year after it.',
  'creditCards.emi.rate': 'Interest rate (% a year)',
  'creditCards.emi.rateInvalid': 'Enter the rate as a number, up to 4 decimals.',
  'creditCards.emi.processingFee': 'Processing fee',
  'creditCards.emi.gst': 'GST on the interest',
  'creditCards.emi.gstHelp': 'As shown on your statement for a no-cost EMI.',
  'creditCards.emi.noBalanceChange': 'No balance changes: this only adds the loan plan.',
  'creditCards.emi.noPurchases':
    'No posted purchases in the current or last cycle that aren’t EMIs already.',
  'creditCards.emi.loading': 'Loading purchases…',
  'creditCards.emi.submit': 'Create EMI',
  'creditCards.emi.done': 'EMI created in Loans & EMIs.',

  // Cycle comparison
  'creditCards.cycle.title': 'Statement vs Montra',
  'creditCards.cycle.heading': 'Statement of {date} vs Montra',
  'creditCards.cycle.range': 'Cycle {range}',
  'creditCards.cycle.back': 'Back to the card',
  'creditCards.cycle.loading': 'Loading the cycle…',
  'creditCards.cycle.error': 'We couldn’t load this cycle',
  'creditCards.cycle.invalid': 'This cycle can’t be shown',
  'creditCards.cycle.summary': 'The two totals',
  'creditCards.cycle.statementAmount': 'Statement amount',
  'creditCards.cycle.notRecorded': 'Not recorded',
  'creditCards.cycle.montraTotal': 'Montra’s cycle total',
  'creditCards.cycle.difference': 'Statement − Montra',
  'creditCards.cycle.carried': 'Left unpaid from the previous statement by this statement date:',
  'creditCards.cycle.explainsDifference': 'Explains the difference',
  'creditCards.cycle.explanation.matches': 'The statement matches Montra’s cycle total.',
  'creditCards.cycle.explanation.difference_shown':
    'The statement differs from Montra’s total. The transactions on each side are listed below.',
  'creditCards.cycle.explanation.carried_balance_possible':
    'Part of the previous statement was unpaid; banks include it in the statement amount.',
  'creditCards.cycle.explanation.boundary_transaction_matches':
    'A transaction just outside the cycle equals the difference: your bank may have billed it in this statement.',
  'creditCards.cycle.explanation.not_recorded':
    'No statement is recorded for this cycle, so there is nothing to compare yet.',
  'creditCards.cycle.montraSide': 'Montra’s side',
  'creditCards.cycle.montraSideHelp':
    'Every transaction counted in Montra’s cycle total. They add up to it exactly.',
  'creditCards.cycle.montraCaption': 'Transactions counted in Montra’s cycle total',
  'creditCards.cycle.noneInCycle': 'No counted transactions in this cycle.',
  'creditCards.cycle.payments': 'Payments in the cycle',
  'creditCards.cycle.paymentsHelp':
    'Payments and corrections are shown but never counted as spend.',
  'creditCards.cycle.paymentsCaption': 'Payments in the cycle (not counted)',
  'creditCards.cycle.nonePayments': 'No payments in this cycle.',
  'creditCards.cycle.beforeStart': 'Just before the cycle',
  'creditCards.cycle.beforeStartHelp':
    'Counted transactions in the 5 days before the cycle start. Your bank may have billed them in this statement.',
  'creditCards.cycle.beforeStartCaption': 'Transactions in the 5 days before the cycle',
  'creditCards.cycle.afterEnd': 'Just after the statement date',
  'creditCards.cycle.afterEndHelp':
    'Counted transactions in the 5 days after the statement date. Your bank may have billed them in this statement.',
  'creditCards.cycle.afterEndCaption': 'Transactions in the 5 days after the statement date',
  'creditCards.cycle.noneBoundary': 'None.',

  // Settings
  'creditCards.settings.title': 'Card settings',
  'creditCards.settings.description': 'Settings for {name}.',
  'creditCards.settings.back': 'Back to the card',
  'creditCards.settings.cardTitle': 'Card details',
  'creditCards.settings.limit': 'Credit limit',
  'creditCards.settings.limitHelp': 'Leave empty to clear it. Saved on the account.',
  'creditCards.settings.statementDay': 'Statement day',
  'creditCards.settings.statementDayHelp':
    'Day of the month the statement is generated (1–31; the month’s last day when shorter).',
  'creditCards.settings.dueDay': 'Payment due day',
  'creditCards.settings.dueDayHelp': 'Day of the month the payment is due (1–31).',
  'creditCards.settings.dayInvalid': 'Enter a day from 1 to 31.',
  'creditCards.settings.last4': 'Last 4 digits',
  'creditCards.settings.last4Help':
    'Exactly 4 digits, as a label to tell your cards apart. The full card number is never stored.',
  'creditCards.settings.last4Invalid': 'Enter exactly 4 digits, never the full card number.',
  'creditCards.settings.plannerTitle': 'For the debt-free planner',
  'creditCards.settings.plannerHelp':
    'Used only by the debt-free planner in Loans & EMIs. Montra never uses them to estimate a statement.',
  'creditCards.settings.apr': 'Annual percentage rate (APR, %)',
  'creditCards.settings.aprHelp':
    'As on your statement, up to 4 decimals. Leave empty to clear it.',
  'creditCards.settings.percentInvalid': 'Enter a percentage as a number.',
  'creditCards.settings.minRule': 'Minimum-due rule',
  'creditCards.settings.minRuleNow': 'Now: {percent} % of the balance, at least {floor}.',
  'creditCards.settings.minRuleNone': 'No rule set.',
  'creditCards.settings.minPercent': 'Percent of the balance',
  'creditCards.settings.minFloor': 'At least',
  'creditCards.settings.minRuleHelp':
    'For example, 5 % of the balance, at least ₹200. Enter both, or clear both.',
  'creditCards.settings.remindersTitle': 'Reminders',
  'creditCards.settings.remindDue': 'A card payment is due in 3 days',
  'creditCards.settings.remindStatement': 'A card statement is ready to record',
  'creditCards.settings.remindOverdue': 'A card payment is overdue',
  'creditCards.settings.remindersHelp':
    'Reminders never include amounts or merchants. Turn the whole category off in notification settings.',
  'creditCards.settings.save': 'Save settings',
  'creditCards.settings.saved': 'Card settings saved.',

  // Errors
  'creditCards.errors.card_account_not_credit_card':
    'Only credit-card accounts can be managed as cards.',
  'creditCards.errors.card_account_inactive':
    'This account is archived or closed. Restore it in Accounts first.',
  'creditCards.errors.card_cycle_days_missing':
    'Enter the card’s statement day and payment due day.',
  'creditCards.errors.card_archived': 'This card is no longer managed here. Manage it again first.',
  'creditCards.errors.card_min_due_rule_incomplete':
    'Enter both the minimum-due percent and the amount it is at least, or clear both.',
  'creditCards.errors.card_not_statement_date':
    'That isn’t one of this card’s statement dates. Check the statement day in card settings.',
  'creditCards.errors.card_not_statement_date_near':
    'That isn’t one of this card’s statement dates. The nearest are {before} and {after}.',
  'creditCards.errors.card_statement_in_future': 'This statement hasn’t been generated yet.',
  'creditCards.errors.card_minimum_above_amount':
    'The minimum due can’t be more than the statement amount.',
  'creditCards.errors.card_due_date_invalid':
    'The due date must be after the statement date and within 90 days of it.',
  'creditCards.errors.card_statement_exists':
    'A statement is already recorded for this date. Edit it from the statements list instead.',
  'creditCards.errors.card_statement_voided':
    'This statement was voided. Record a new one instead.',
  'creditCards.errors.card_fee_not_spend': 'Only a spend on this card can be tagged as a fee.',
  'creditCards.errors.card_fee_exists': 'That charge is already tagged as a fee.',
  'creditCards.errors.card_emi_not_purchase':
    'Only a posted purchase on this card can be turned into an EMI.',
  'creditCards.errors.card_emi_exists': 'That purchase is already an EMI.',
  'creditCards.errors.card_emi_rate_not_allowed':
    'A no-cost EMI has no interest rate. Choose a standard EMI to enter one.',
  'creditCards.errors.card_emi_tenure_too_long': 'This kind of EMI runs for at most {max} months.',
  'creditCards.errors.card_emi_tenure_too_long_generic':
    'A no-cost EMI runs for at most 60 months, a standard one for at most 120.',
  'creditCards.errors.card_emi_first_due_invalid':
    'The first EMI must fall after the purchase ({date}) and within a year of it.',
  'creditCards.errors.card_emi_first_due_invalid_generic':
    'The first EMI must fall after the purchase date and within a year of it.',
  'creditCards.errors.card_emi_loan_limit': {
    one: 'You have {count} active loan, as many as Montra keeps. Close or archive one in Loans & EMIs first.',
    other:
      'You have {count} active loans, as many as Montra keeps. Close or archive one in Loans & EMIs first.',
  },
  'creditCards.errors.card_emi_loan_limit_generic':
    'You have as many active loans as Montra keeps. Close or archive one in Loans & EMIs first.',
  'creditCards.errors.card_emi_terms_invalid':
    'Loans & EMIs can’t use these EMI terms. Check the tenure, rate and amounts.',
  'creditCards.errors.card_emi_terms_invalid_field':
    'Loans & EMIs can’t use these EMI terms. Check “{field}”.',
  'creditCards.errors.masked_only': 'Enter only the last 4 digits, never the full card number.',
  'creditCards.errors.contains_secret':
    'Remove the card or account number. Montra never stores full numbers.',
  'creditCards.errors.record_limit_reached': {
    one: 'You can manage up to {count} card. Stop managing one you no longer need.',
    other: 'You can manage up to {count} cards. Stop managing ones you no longer need.',
  },
  'creditCards.errors.limitGeneric': 'You have reached the limit of managed cards.',
  'creditCards.errors.changedElsewhere':
    'This card changed elsewhere. We reloaded it: check the figures and try again.',
  'creditCards.errors.emiUnavailable': 'Card EMIs aren’t available here yet.',
  'creditCards.errors.notFound': 'This card or statement wasn’t found.',
} as const satisfies Record<string, Message>;

export default messages;
