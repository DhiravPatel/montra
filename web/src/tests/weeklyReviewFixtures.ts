import type {
  ReviewListItem,
  ReviewRecord,
  ReviewSettings,
  ReviewSummary,
  ReviewTask,
  WeekNumbers,
  WeeklyReview,
} from '@/features/weekly-review/types';
import { money } from './financeFixtures';

/** Weekly Review fixtures shaped like the contract (tests only). */

export const WEEK_START = '2026-11-23';
export const WEEK_END = '2026-11-29';
export const REVIEW_ID = 'a1a1a1a1-0000-4000-8000-000000000001';
export const PAST_REVIEW_ID = 'a1a1a1a1-0000-4000-8000-000000000002';

export function makeTask(overrides: Partial<ReviewTask> = {}): ReviewTask {
  return {
    code: 'uncategorized_transactions',
    count: 3,
    status: 'open',
    link: '/transactions?type=expense,income&uncategorized=true',
    ...overrides,
  };
}

export function makeNumbers(overrides: Partial<WeekNumbers> = {}): WeekNumbers {
  return {
    from: WEEK_START,
    to: WEEK_END,
    previous_from: '2026-11-16',
    previous_to: '2026-11-22',
    currencies: [
      {
        currency: 'INR',
        spending: money('1800.00'),
        previous_spending: money('900.00'),
        spending_change: money('900.00'),
        income: money('5000.00'),
        previous_income: money('0.00'),
        income_change: money('5000.00'),
        top_categories: [
          {
            category_id: 'c0c0c0c0-0000-4000-8000-000000000001',
            name: 'Groceries',
            amount: money('1200.00'),
            share_bp: 6667,
            link: '/transactions?from=2026-11-23&to=2026-11-29&category_id=c0c0c0c0-0000-4000-8000-000000000001&type=expense,group_expense,refund,reimbursement',
          },
        ],
        largest_transaction: {
          transaction_id: 'd0d0d0d0-0000-4000-8000-000000000001',
          local_date: '2026-11-26',
          description: 'Big shop',
          merchant_name: 'FreshMart',
          amount: money('1200.00'),
          link: '/transactions/d0d0d0d0-0000-4000-8000-000000000001',
        },
      },
    ],
    notes: [],
    note_codes: [
      'posted_only',
      'excludes_transfers_adjustments',
      'refunds_reduce_spending',
      'currencies_separate',
    ],
    ...overrides,
  };
}

export function makeRecord(overrides: Partial<ReviewRecord> = {}): ReviewRecord {
  const week = {
    start: WEEK_START,
    end: WEEK_END,
    timezone: 'Asia/Kolkata',
    week_starts_on: 'monday' as const,
  };
  return {
    id: REVIEW_ID,
    week,
    counts_for_week: week,
    finished_at: '2026-11-27T12:00:00Z',
    tasks: [{ code: 'uncategorized_transactions', count: 3, status: 'open' }],
    open_tasks: 1,
    note: 'Sorted the receipts.',
    note_updated_at: '2026-11-27T12:00:00Z',
    version: 1,
    ...overrides,
  };
}

export function makeReview(overrides: Partial<WeeklyReview> = {}): WeeklyReview {
  const tasks = overrides.tasks ?? [
    makeTask(),
    makeTask({ code: 'bills_due', count: 1, link: '/planning/bills?due_within_days=7' }),
    makeTask({
      code: 'receipts_to_review',
      count: 0,
      status: 'done',
      link: '/receipts?status=needs_review',
    }),
  ];
  return {
    week: { start: WEEK_START, end: WEEK_END, timezone: 'Asia/Kolkata', week_starts_on: 'monday' },
    today: '2026-11-26',
    status: 'open',
    tasks,
    open_tasks: tasks.filter((task) => task.status === 'open').length,
    done_tasks: tasks.filter((task) => task.status === 'done').length,
    skipped_tasks: tasks.filter((task) => task.status === 'skipped').length,
    streak: { weeks: 2, finished_this_week: false, since: '2026-11-09', longest: 4 },
    numbers: makeNumbers(),
    ...overrides,
  };
}

export function makeSummary(overrides: Partial<ReviewSummary> = {}): ReviewSummary {
  return {
    week: { start: WEEK_START, end: WEEK_END, timezone: 'Asia/Kolkata', week_starts_on: 'monday' },
    status: 'open',
    open_tasks: 2,
    streak: { weeks: 3, finished_this_week: false, longest: 3 },
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<ReviewSettings> = {}): ReviewSettings {
  return {
    reminder_enabled: false,
    reminder_weekday: 'sunday',
    reminder_time: '18:00',
    timezone: 'Asia/Kolkata',
    version: 0,
    ...overrides,
  };
}

export function makeListItem(overrides: Partial<ReviewListItem> = {}): ReviewListItem {
  return {
    id: REVIEW_ID,
    week_start: WEEK_START,
    week_end: WEEK_END,
    finished_at: '2026-11-27T12:00:00Z',
    task_count: 2,
    open_tasks: 1,
    has_note: true,
    ...overrides,
  };
}
