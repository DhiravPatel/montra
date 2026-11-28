import type { components } from '@/shared/api/schema';

/** Weekly Review types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type WeeklyReview = Schemas['WeeklyReview'];
export type ReviewTask = Schemas['WeeklyReviewTask'];
export type ReviewWeek = Schemas['WeeklyReviewWeek'];
export type ReviewStreak = Schemas['WeeklyReviewStreak'];
export type ReviewSummary = Schemas['WeeklyReviewSummary'];
export type ReviewRecord = Schemas['WeeklyReviewRecord'];
export type ReviewListItem = Schemas['WeeklyReviewListItem'];
export type SnapshotTask = Schemas['WeeklyReviewSnapshotTask'];
export type ReviewSettings = Schemas['WeeklyReviewSettings'];
export type ReviewSettingsInput = Schemas['WeeklyReviewSettingsInput'];
export type WeekNumbers = Schemas['WeekNumbers'];
export type WeekCurrencyNumbers = Schemas['WeekCurrencyNumbers'];
export type WeekCategoryNumbers = Schemas['WeekCategoryNumbers'];
export type WeekLargestTransaction = Schemas['WeekLargestTransaction'];

export type TaskCode = ReviewTask['code'];
export type TaskStatus = ReviewTask['status'];
export type Weekday = ReviewSettings['reminder_weekday'];
export type NumbersNoteCode = WeekNumbers['note_codes'][number];

/** The task codes this client can name, in the API's fixed order. */
export const TASK_CODES: readonly TaskCode[] = [
  'uncategorized_transactions',
  'old_pending_transactions',
  'receipts_to_review',
  'possible_transfers',
  'possible_duplicates',
  'bills_due',
  'budgets_near_limit',
  'subscriptions_renewing',
  'goals_behind',
  'ious_waiting',
  'claim_drafts',
  'planned_past_due',
  'forecast_low_days',
];

export const WEEKDAYS: readonly Weekday[] = [
  'monday',
  'tuesday',
  'wednesday',
  'thursday',
  'friday',
  'saturday',
  'sunday',
];

/** The longest private note (characters). */
export const NOTE_MAX = 1000;
