import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type {
  RegretCheckDays,
  WishlistBudgetCheck,
  WishlistBudgetPace,
  WishlistBuddy,
  WishlistBuddyAnswer,
  WishlistDecision,
  WishlistDecisionNoteCode,
  WishlistMatchReason,
  WishlistReviewAnswer,
  WishlistStatus,
  WishlistTab,
  WishlistUpcomingItem,
} from './types';

export interface StatusLook {
  label: MessageKey;
  icon: IconName;
  tone: Tone;
}

/** Item statuses (typed against the contract enum). */
export const statusLook: Readonly<Record<WishlistStatus, StatusLook>> = {
  waiting: { label: 'thinkTwice.status.waiting', icon: 'clock', tone: 'info' },
  ready_to_decide: { label: 'thinkTwice.status.ready_to_decide', icon: 'flag', tone: 'warning' },
  bought: { label: 'thinkTwice.status.bought', icon: 'shopping-bag', tone: 'neutral' },
  reviewed: { label: 'thinkTwice.status.reviewed', icon: 'check-circle', tone: 'neutral' },
  skipped: { label: 'thinkTwice.status.skipped', icon: 'check-circle', tone: 'success' },
  removed: { label: 'thinkTwice.status.removed', icon: 'archive', tone: 'neutral' },
};

/** The list's tabs (Waiting, Decide, Bought, Skipped), in order. */
export const LIST_TABS = [
  'waiting',
  'decide',
  'bought',
  'skipped',
] as const satisfies readonly WishlistTab[];
export type ListTab = (typeof LIST_TABS)[number];

export function isListTab(value: string | null): value is ListTab {
  return value !== null && (LIST_TABS as readonly string[]).includes(value);
}

export const tabLabel: Readonly<Record<ListTab, MessageKey>> = {
  waiting: 'thinkTwice.tab.waiting',
  decide: 'thinkTwice.tab.decide',
  bought: 'thinkTwice.tab.bought',
  skipped: 'thinkTwice.tab.skipped',
};

export const tabEmpty: Readonly<Record<ListTab, { title: MessageKey; body: MessageKey }>> = {
  waiting: { title: 'thinkTwice.empty.waiting', body: 'thinkTwice.empty.waitingBody' },
  decide: { title: 'thinkTwice.empty.decide', body: 'thinkTwice.empty.decideBody' },
  bought: { title: 'thinkTwice.empty.bought', body: 'thinkTwice.empty.boughtBody' },
  skipped: { title: 'thinkTwice.empty.skipped', body: 'thinkTwice.empty.skippedBody' },
};

export const REVIEW_ANSWERS = [
  'worth_it',
  'meh',
  'regret',
] as const satisfies readonly WishlistReviewAnswer[];

export const reviewLabel: Readonly<Record<WishlistReviewAnswer, MessageKey>> = {
  worth_it: 'thinkTwice.review.worth_it',
  meh: 'thinkTwice.review.meh',
  regret: 'thinkTwice.review.regret',
};

export const buddyAnswerLabel: Readonly<Record<WishlistBuddyAnswer, MessageKey>> = {
  yes: 'thinkTwice.buddy.answerYes',
  no: 'thinkTwice.buddy.answerNo',
};

/** What the API says to show for a person (it sends a name only for "named"). */
export type PartyKind = WishlistBuddy['party_kind'];

/**
 * A person's name in the interface language: their name when the API sends
 * one (party_kind "named"), "Deleted member" once their account is gone, or
 * "Montra member" when you may not see their name.
 */
export function partyName(kind: PartyKind, name: string | undefined, t: Translate): string {
  if (kind === 'deleted') return t('thinkTwice.party.deleted');
  if (kind === 'named' && name) return name;
  return t('thinkTwice.party.montraUser');
}

/** The owner's decision as a buddy sees it while it is shared (nothing else). */
export type SharedDecision = NonNullable<WishlistBuddy['shared_decision']>;

export const sharedDecisionLabel: Readonly<Record<SharedDecision, MessageKey>> = {
  waiting: 'thinkTwice.sharedDecision.waiting',
  bought: 'thinkTwice.sharedDecision.bought',
  skipped: 'thinkTwice.sharedDecision.skipped',
};

/** The shared decision in words; null for a value newer than this client (never shown raw). */
export function sharedDecisionText(decision: string | undefined, t: Translate): string | null {
  if (!decision || !Object.hasOwn(sharedDecisionLabel, decision)) return null;
  return t(sharedDecisionLabel[decision as SharedDecision]);
}

export const matchReasonLabel: Readonly<Record<WishlistMatchReason, MessageKey>> = {
  amount_within_10_percent: 'thinkTwice.purchase.reason.amount_within_10_percent',
  same_category: 'thinkTwice.purchase.reason.same_category',
  merchant_matches: 'thinkTwice.purchase.reason.merchant_matches',
  within_14_days: 'thinkTwice.purchase.reason.within_14_days',
};

/** Reasons a code newer than this client is not shown (rather than shown raw). */
export function matchReasons(codes: readonly string[], t: Translate): string[] {
  return codes
    .filter((code): code is WishlistMatchReason => Object.hasOwn(matchReasonLabel, code))
    .map((code) => t(matchReasonLabel[code]));
}

export const paceLabel: Readonly<Record<WishlistBudgetPace, MessageKey>> = {
  under_pace: 'budgets.pace.under_pace',
  on_track: 'budgets.pace.on_track',
  ahead_of_pace: 'budgets.pace.ahead_of_pace',
  over_budget: 'budgets.pace.over_budget',
};

export const paceTone: Readonly<Record<WishlistBudgetPace, Tone>> = {
  under_pace: 'success',
  on_track: 'success',
  ahead_of_pace: 'warning',
  over_budget: 'danger',
};

/** Why the budget check shows no figures (or no "after"). */
export const budgetStatusNote: Readonly<
  Record<Exclude<WishlistBudgetCheck['status'], 'ok'>, MessageKey>
> = {
  no_category: 'thinkTwice.decide.budget.no_category',
  no_budget: 'thinkTwice.decide.budget.no_budget',
  different_currency: 'thinkTwice.decide.budget.different_currency',
};

type UpcomingKind = WishlistUpcomingItem['kind'];

export const upcomingKindLabel: Readonly<Record<UpcomingKind, MessageKey>> = {
  recurring: 'calendar.kind.recurring',
  bill: 'calendar.kind.bill',
  subscription_renewal: 'calendar.kind.subscription_renewal',
  trial_end: 'calendar.kind.trial_end',
};

export function upcomingLabel(kind: string): MessageKey | null {
  return Object.hasOwn(upcomingKindLabel, kind) ? upcomingKindLabel[kind as UpcomingKind] : null;
}

const decisionNoteLabel: Readonly<Record<WishlistDecisionNoteCode, MessageKey>> = {
  budget_same_as_budgets_screen: 'thinkTwice.decide.note.budget_same_as_budgets_screen',
  bills_same_as_calendar: 'thinkTwice.decide.note.bills_same_as_calendar',
  currencies_separate: 'thinkTwice.decide.note.currencies_separate',
};

/** How the decision figures are calculated, localized by code (the API's text otherwise). */
export function decisionNotes(
  decision: Pick<WishlistDecision, 'notes' | 'note_codes'>,
  t: Translate,
): string[] {
  if (decision.note_codes.length === 0) return decision.notes;
  return decision.note_codes.map((code, index) =>
    Object.hasOwn(decisionNoteLabel, code)
      ? t(decisionNoteLabel[code])
      : (decision.notes[index] ?? code),
  );
}

export const REGRET_CHECK_DAYS = [7, 30, 90] as const satisfies readonly RegretCheckDays[];

export function isRegretCheckDays(value: number): value is RegretCheckDays {
  return (REGRET_CHECK_DAYS as readonly number[]).includes(value);
}

/** Items that can still be edited, re-timed, removed or shared with a buddy. */
export function isOpen(status: WishlistStatus): boolean {
  return status === 'waiting' || status === 'ready_to_decide';
}
