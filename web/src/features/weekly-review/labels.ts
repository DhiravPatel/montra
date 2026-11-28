import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type { NumbersNoteCode, TaskCode, TaskStatus, Weekday } from './types';

interface TaskLook {
  title: MessageKey;
  /** Plural message with {count}. */
  body: MessageKey;
  icon: IconName;
}

/** What each task is about, in neutral words (counts and links only). */
export const taskLook: Readonly<Record<TaskCode, TaskLook>> = {
  uncategorized_transactions: {
    title: 'weeklyReview.task.uncategorized_transactions.title',
    body: 'weeklyReview.task.uncategorized_transactions.body',
    icon: 'tag',
  },
  old_pending_transactions: {
    title: 'weeklyReview.task.old_pending_transactions.title',
    body: 'weeklyReview.task.old_pending_transactions.body',
    icon: 'clock',
  },
  receipts_to_review: {
    title: 'weeklyReview.task.receipts_to_review.title',
    body: 'weeklyReview.task.receipts_to_review.body',
    icon: 'receipt',
  },
  possible_transfers: {
    title: 'weeklyReview.task.possible_transfers.title',
    body: 'weeklyReview.task.possible_transfers.body',
    icon: 'arrow-left-right',
  },
  possible_duplicates: {
    title: 'weeklyReview.task.possible_duplicates.title',
    body: 'weeklyReview.task.possible_duplicates.body',
    icon: 'copy',
  },
  bills_due: {
    title: 'weeklyReview.task.bills_due.title',
    body: 'weeklyReview.task.bills_due.body',
    icon: 'calendar',
  },
  budgets_near_limit: {
    title: 'weeklyReview.task.budgets_near_limit.title',
    body: 'weeklyReview.task.budgets_near_limit.body',
    icon: 'pie-chart',
  },
  subscriptions_renewing: {
    title: 'weeklyReview.task.subscriptions_renewing.title',
    body: 'weeklyReview.task.subscriptions_renewing.body',
    icon: 'repeat',
  },
  goals_behind: {
    title: 'weeklyReview.task.goals_behind.title',
    body: 'weeklyReview.task.goals_behind.body',
    icon: 'target',
  },
  ious_waiting: {
    title: 'weeklyReview.task.ious_waiting.title',
    body: 'weeklyReview.task.ious_waiting.body',
    icon: 'handshake',
  },
  claim_drafts: {
    title: 'weeklyReview.task.claim_drafts.title',
    body: 'weeklyReview.task.claim_drafts.body',
    icon: 'file-text',
  },
  planned_past_due: {
    title: 'weeklyReview.task.planned_past_due.title',
    body: 'weeklyReview.task.planned_past_due.body',
    icon: 'history',
  },
  forecast_low_days: {
    title: 'weeklyReview.task.forecast_low_days.title',
    body: 'weeklyReview.task.forecast_low_days.body',
    icon: 'line-chart',
  },
};

/** A task code this client can name (the API may add codes later). */
export function isKnownTask(code: string): code is TaskCode {
  return Object.prototype.hasOwnProperty.call(taskLook, code);
}

/** Status words and icons: never colour alone. */
export const statusLook: Readonly<
  Record<TaskStatus, { label: MessageKey; tone: Tone; icon: IconName }>
> = {
  open: { label: 'weeklyReview.status.open', tone: 'info', icon: 'circle' },
  done: { label: 'weeklyReview.status.done', tone: 'success', icon: 'check-circle' },
  skipped: { label: 'weeklyReview.status.skipped', tone: 'neutral', icon: 'skip-forward' },
};

export const weekdayLabel: Readonly<Record<Weekday, MessageKey>> = {
  monday: 'weeklyReview.weekday.monday',
  tuesday: 'weeklyReview.weekday.tuesday',
  wednesday: 'weeklyReview.weekday.wednesday',
  thursday: 'weeklyReview.weekday.thursday',
  friday: 'weeklyReview.weekday.friday',
  saturday: 'weeklyReview.weekday.saturday',
  sunday: 'weeklyReview.weekday.sunday',
};

export const numbersNote: Readonly<Record<NumbersNoteCode, MessageKey>> = {
  posted_only: 'weeklyReview.numbers.note.posted_only',
  excludes_transfers_adjustments: 'weeklyReview.numbers.note.excludes_transfers_adjustments',
  refunds_reduce_spending: 'weeklyReview.numbers.note.refunds_reduce_spending',
  currencies_separate: 'weeklyReview.numbers.note.currencies_separate',
};

/** Quarter-hour reminder times, 00:00 to 23:45. */
export const REMINDER_TIMES: readonly string[] = Array.from({ length: 96 }, (_, i) => {
  const hours = String(Math.floor(i / 4)).padStart(2, '0');
  const minutes = String((i % 4) * 15).padStart(2, '0');
  return `${hours}:${minutes}`;
});
