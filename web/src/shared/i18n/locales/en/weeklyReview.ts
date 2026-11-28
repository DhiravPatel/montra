import type { Message } from '../../types';

/** English `weeklyReview` messages (source of truth for their keys). */
const messages = {
  // Area
  'weeklyReview.title': 'Weekly review',
  'weeklyReview.description':
    'A few minutes a week to bring your records up to date. Every count comes from your own records and links to where it is.',
  'weeklyReview.loading': 'Loading this week’s review…',
  'weeklyReview.error': 'We couldn’t load this week’s review',
  'weeklyReview.reloaded': 'This changed somewhere else',
  'weeklyReview.actionFailed': 'That didn’t work',
  'weeklyReview.nav.label': 'Weekly review',
  'weeklyReview.nav.thisWeek': 'This week',
  'weeklyReview.nav.history': 'Past reviews',
  'weeklyReview.week': 'Week of {range}',
  // Streak (neutral: counts only)
  'weeklyReview.streak.weeks': {
    one: '{count} week in a row',
    other: '{count} weeks in a row',
  },
  'weeklyReview.streak.none': 'Weeks you finish in a row are counted here.',
  'weeklyReview.streak.includesThisWeek': 'Including this week.',
  'weeklyReview.streak.untilLastWeek': 'Up to last week.',
  'weeklyReview.streak.longest': {
    one: 'Longest: {count} week.',
    other: 'Longest: {count} weeks.',
  },
  'weeklyReview.finishedBadge': 'This week is finished',
  'weeklyReview.openTasks': {
    one: '{count} task with something to do',
    other: '{count} tasks with something to do',
  },
  // Tasks
  'weeklyReview.tasks.title': 'What needs attention',
  'weeklyReview.tasks.summary': '{open} open · {done} done · {skipped} not this week',
  'weeklyReview.tasks.listLabel': 'Tasks this week',
  'weeklyReview.tasks.emptyTitle': 'Nothing needs attention this week',
  'weeklyReview.tasks.emptyBody':
    'Tasks appear here when your records have something to tidy up, such as a transaction without a category.',
  'weeklyReview.tasks.doneBody': 'Nothing left to do here this week.',
  'weeklyReview.tasks.open': 'Open',
  'weeklyReview.tasks.skip': 'Not this week',
  'weeklyReview.tasks.unskip': 'Undo “not this week”',
  'weeklyReview.status.open': 'To do',
  'weeklyReview.status.done': 'Done',
  'weeklyReview.status.skipped': 'Not this week',
  'weeklyReview.task.uncategorized_transactions.title': 'Transactions without a category',
  'weeklyReview.task.uncategorized_transactions.body': {
    one: '{count} expense or income has no category.',
    other: '{count} expenses and incomes have no category.',
  },
  'weeklyReview.task.old_pending_transactions.title': 'Pending for a week or more',
  'weeklyReview.task.old_pending_transactions.body': {
    one: '{count} pending transaction is dated 7 or more days ago.',
    other: '{count} pending transactions are dated 7 or more days ago.',
  },
  'weeklyReview.task.receipts_to_review.title': 'Receipts to review',
  'weeklyReview.task.receipts_to_review.body': {
    one: '{count} receipt is waiting to be reviewed.',
    other: '{count} receipts are waiting to be reviewed.',
  },
  'weeklyReview.task.possible_transfers.title': 'Possible transfers',
  'weeklyReview.task.possible_transfers.body': {
    one: '{count} expense and income pair looks like a transfer between your accounts.',
    other: '{count} expense and income pairs look like transfers between your accounts.',
  },
  'weeklyReview.task.possible_duplicates.title': 'Possible duplicates',
  'weeklyReview.task.possible_duplicates.body': {
    one: '{count} pair of transactions looks alike.',
    other: '{count} pairs of transactions look alike.',
  },
  'weeklyReview.task.bills_due.title': 'Bills due soon or overdue',
  'weeklyReview.task.bills_due.body': {
    one: '{count} bill is due in the next 7 days or overdue.',
    other: '{count} bills are due in the next 7 days or overdue.',
  },
  'weeklyReview.task.budgets_near_limit.title': 'Budgets near their limit',
  'weeklyReview.task.budgets_near_limit.body': {
    one: '{count} budget has used 80 % or more of this period’s limit.',
    other: '{count} budgets have used 80 % or more of this period’s limit.',
  },
  'weeklyReview.task.subscriptions_renewing.title': 'Renewing this week',
  'weeklyReview.task.subscriptions_renewing.body': {
    one: '{count} subscription renews this week.',
    other: '{count} subscriptions renew this week.',
  },
  'weeklyReview.task.goals_behind.title': 'Goals behind their pace',
  'weeklyReview.task.goals_behind.body': {
    one: '{count} goal is not on track for its target date.',
    other: '{count} goals are not on track for their target dates.',
  },
  'weeklyReview.task.ious_waiting.title': 'Lend & Borrow: waiting for you',
  'weeklyReview.task.ious_waiting.body': {
    one: '{count} loan, change or repayment is waiting for your answer.',
    other: '{count} loans, changes or repayments are waiting for your answer.',
  },
  'weeklyReview.task.claim_drafts.title': 'Draft claims',
  'weeklyReview.task.claim_drafts.body': {
    one: '{count} reimbursement claim is still a draft.',
    other: '{count} reimbursement claims are still drafts.',
  },
  'weeklyReview.task.planned_past_due.title': 'Planned items past their date',
  'weeklyReview.task.planned_past_due.body': {
    one: '{count} planned item’s date has passed.',
    other: '{count} planned items’ dates have passed.',
  },
  'weeklyReview.task.forecast_low_days.title': 'Low days in the forecast',
  'weeklyReview.task.forecast_low_days.body': {
    one: '{count} day in the forecast has a balance under its buffer.',
    other: '{count} days in the forecast have a balance under its buffer.',
  },
  // The week in numbers
  'weeklyReview.numbers.title': 'The week in numbers',
  'weeklyReview.numbers.description': '{week}, against the week before ({previous}).',
  'weeklyReview.numbers.spending': 'Spending this week',
  'weeklyReview.numbers.previousSpending': 'Spending the week before',
  'weeklyReview.numbers.income': 'Income this week',
  'weeklyReview.numbers.previousIncome': 'Income the week before',
  'weeklyReview.numbers.change': 'Change',
  'weeklyReview.numbers.topCategories': 'Largest categories',
  'weeklyReview.numbers.noSpending': 'No spending recorded this week.',
  'weeklyReview.numbers.uncategorized': 'Uncategorized',
  'weeklyReview.numbers.largest': 'Largest transaction',
  'weeklyReview.numbers.aTransaction': 'A transaction',
  'weeklyReview.numbers.empty': 'No transactions recorded this week or the week before.',
  'weeklyReview.numbers.note.posted_only': 'Posted transactions only, as on the analytics screens.',
  'weeklyReview.numbers.note.excludes_transfers_adjustments':
    'Transfers and balance adjustments are not spending or income.',
  'weeklyReview.numbers.note.refunds_reduce_spending': 'Refunds reduce spending.',
  'weeklyReview.numbers.note.currencies_separate':
    'Each currency is shown on its own and never added to another.',
  // Finishing
  'weeklyReview.finish.title': 'Finish the review',
  'weeklyReview.finish.description':
    'Finishing keeps a snapshot of the counts and your note. You can finish once a week.',
  'weeklyReview.finish.action': 'Finish review',
  'weeklyReview.finish.finished': 'Review finished',
  'weeklyReview.finish.doneTitle': 'This week’s review is finished',
  'weeklyReview.finish.doneOn': 'Finished on {date}.',
  'weeklyReview.finish.view': 'View it',
  'weeklyReview.finish.openTasksNote': {
    one: '{count} task still has something to do; it is kept in the snapshot.',
    other: '{count} tasks still have something to do; they are kept in the snapshot.',
  },
  // Note
  'weeklyReview.note.label': 'Private note',
  'weeklyReview.note.help': '{count} of {max} characters. Only you can see it.',
  'weeklyReview.note.title': 'Your note',
  'weeklyReview.note.private':
    'Only you can see it. It is the only part of a finished review you can change.',
  'weeklyReview.note.updatedOn': 'Last changed on {date}.',
  'weeklyReview.note.save': 'Save note',
  'weeklyReview.note.saved': 'Note saved',
  // Reminder
  'weeklyReview.reminder.title': 'Weekly reminder',
  'weeklyReview.reminder.description':
    '“Your weekly review is ready”, once a week. It has no counts or names, and it is not sent for a week you already finished.',
  'weeklyReview.reminder.loading': 'Loading the reminder…',
  'weeklyReview.reminder.error': 'We couldn’t load the reminder',
  'weeklyReview.reminder.enable': 'Remind me every week',
  'weeklyReview.reminder.enableHelp':
    'Off by default. You can also turn it off in notification settings.',
  'weeklyReview.reminder.weekday': 'Day',
  'weeklyReview.reminder.time': 'Time',
  'weeklyReview.reminder.timeHelp': 'In your time zone ({zone}); sent within 15 minutes.',
  'weeklyReview.reminder.save': 'Save reminder',
  'weeklyReview.reminder.saved': 'Reminder saved',
  'weeklyReview.weekday.monday': 'Monday',
  'weeklyReview.weekday.tuesday': 'Tuesday',
  'weeklyReview.weekday.wednesday': 'Wednesday',
  'weeklyReview.weekday.thursday': 'Thursday',
  'weeklyReview.weekday.friday': 'Friday',
  'weeklyReview.weekday.saturday': 'Saturday',
  'weeklyReview.weekday.sunday': 'Sunday',
  // Errors
  'weeklyReview.errors.review_week_changed':
    'A new week has started (or your week start changed). The review has been reloaded.',
  'weeklyReview.errors.week_already_reviewed': 'This week’s review is already finished.',
  'weeklyReview.errors.task_nothing_to_do': 'This task has nothing to do this week.',
  'weeklyReview.errors.contains_secret':
    'Never store card or account numbers, CVVs, PINs, OTPs or passwords here.',
  'weeklyReview.errors.too_long': 'Keep the note to 1000 characters.',
  'weeklyReview.errors.notFound': 'This review isn’t available.',
  'weeklyReview.errors.changedElsewhere':
    'This review changed somewhere else. It has been reloaded.',
  // Past reviews
  'weeklyReview.history.title': 'Past reviews',
  'weeklyReview.history.description': 'Your finished weekly reviews, newest first.',
  'weeklyReview.history.loading': 'Loading your past reviews…',
  'weeklyReview.history.error': 'We couldn’t load your past reviews',
  'weeklyReview.history.empty': 'No finished reviews yet',
  'weeklyReview.history.emptyBody': 'Reviews you finish are listed here.',
  'weeklyReview.history.openThisWeek': 'Open this week’s review',
  'weeklyReview.history.listTitle': 'Finished reviews',
  'weeklyReview.history.finishedOn': 'Finished on {date}',
  'weeklyReview.history.tasks': { one: '{count} task', other: '{count} tasks' },
  'weeklyReview.history.open': {
    one: '{count} still to do',
    other: '{count} still to do',
  },
  'weeklyReview.history.hasNote': 'Note',
  'weeklyReview.history.more': 'Show more',
  'weeklyReview.record.title': 'Past review',
  'weeklyReview.record.description': 'The snapshot is kept as it was when you finished.',
  'weeklyReview.record.loading': 'Loading the review…',
  'weeklyReview.record.error': 'We couldn’t load this review',
  'weeklyReview.record.notFound': 'Review not found',
  'weeklyReview.record.notFoundBody': 'It may not exist, or it is not yours.',
  'weeklyReview.record.back': 'Back to past reviews',
  'weeklyReview.record.snapshot': 'Tasks when finished',
  'weeklyReview.record.countsFor':
    'Since you changed your week start, it counts for the week of {range}.',
  'weeklyReview.record.noTasks': 'Nothing needed attention that week.',
  'weeklyReview.record.task': 'Task',
  'weeklyReview.record.count': 'Count',
  'weeklyReview.record.status': 'Status',
} as const satisfies Record<string, Message>;

export default messages;
