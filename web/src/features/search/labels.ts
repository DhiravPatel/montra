import type { components } from '@/shared/api/schema';
import type { IconName } from '@/shared/components/Icon';
import { accountTypeLabel, isAccountType } from '@/shared/finance/labels';
import type { MessageKey } from '@/shared/i18n/types';
import type { NamedSection, SearchScope, SearchSection, SearchSort } from './types';

type GroupType = components['schemas']['GroupDTO']['group_type'];
type GoalStatus = components['schemas']['GoalDTO']['status'];
type CategoryKind = components['schemas']['CategoryDTO']['kind'];
type BillStatus = components['schemas']['BillDTO']['status'];
type SubscriptionStatus = components['schemas']['SubscriptionDTO']['status'];
type RecurringKind = components['schemas']['RecurringRuleDTO']['kind'];
type BudgetType = components['schemas']['BudgetDTO']['budget_type'];
type WishlistStatus = components['schemas']['WishlistItem']['status'];
type IouStatus = components['schemas']['IOUDTO']['status'];
type OwnedStatus = components['schemas']['OwnedItemHit']['status'];
type ClaimHit = components['schemas']['ClaimHit'];
type LoanHitState = components['schemas']['LoanHit']['state'];
type LoanHitType = components['schemas']['LoanHit']['loan_type'];
type TaxEntryCategory = components['schemas']['TaxEntryHit']['category'];
type GiftRelation = NonNullable<components['schemas']['GiftFamily']['relation']>;
type GiftEventType = components['schemas']['GiftEvent']['event_type'];

export const scopeLabel: Readonly<Record<SearchScope, MessageKey>> = {
  all: 'search.scope.all',
  transactions: 'search.section.transactions',
  accounts: 'search.section.accounts',
  merchants: 'search.section.merchants',
  categories: 'search.section.categories',
  budgets: 'search.section.budgets',
  bills: 'search.section.bills',
  subscriptions: 'search.section.subscriptions',
  recurring_rules: 'search.section.recurring_rules',
  goals: 'search.section.goals',
  wishlist_items: 'search.section.wishlist_items',
  ious: 'search.section.ious',
  gift_families: 'search.section.gift_families',
  gift_events: 'search.section.gift_events',
  owned_items: 'search.section.owned_items',
  tracked_products: 'search.section.tracked_products',
  loans: 'search.section.loans',
  claims: 'search.section.claims',
  holdings: 'search.section.holdings',
  cards: 'search.section.cards',
  tax_entries: 'search.section.tax_entries',
  policies: 'search.section.policies',
  documents: 'search.section.documents',
  groups: 'search.section.groups',
  posts: 'search.section.posts',
  users: 'search.section.users',
};

export const sectionIcon: Readonly<Record<SearchSection, IconName>> = {
  transactions: 'list',
  accounts: 'wallet',
  merchants: 'shopping-bag',
  categories: 'tag',
  budgets: 'pie-chart',
  bills: 'calendar',
  subscriptions: 'repeat',
  recurring_rules: 'clock',
  goals: 'target',
  wishlist_items: 'shopping-bag',
  ious: 'handshake',
  gift_families: 'gift',
  gift_events: 'gift',
  owned_items: 'package',
  tracked_products: 'tag',
  loans: 'landmark',
  claims: 'receipt',
  holdings: 'line-chart',
  cards: 'credit-card',
  tax_entries: 'shield-check',
  policies: 'shield',
  documents: 'file-text',
  groups: 'users',
  posts: 'message-square',
  users: 'user',
};

export const sortLabel: Readonly<Record<SearchSort, MessageKey>> = {
  relevance: 'search.sort.relevance',
  name: 'search.sort.name',
  recent: 'search.sort.recent',
};

const groupTypeLabel: Readonly<Record<GroupType, MessageKey>> = {
  household: 'groups.type.household',
  roommates: 'groups.type.roommates',
  trip: 'groups.type.trip',
  event: 'groups.type.event',
  friends: 'groups.type.friends',
  custom: 'groups.type.custom',
};

const goalStatusLabel: Readonly<Record<GoalStatus, MessageKey>> = {
  active: 'goals.status.active',
  paused: 'goals.status.paused',
  achieved: 'goals.status.achieved',
  cancelled: 'goals.status.cancelled',
  archived: 'goals.status.archived',
};

const categoryKindLabel: Readonly<Record<CategoryKind, MessageKey>> = {
  expense: 'categories.kind.expense',
  income: 'categories.kind.income',
  both: 'categories.kind.both',
};

const billStatusLabel: Readonly<Record<BillStatus, MessageKey>> = {
  active: 'search.kind.bill.active',
  paused: 'search.kind.bill.paused',
  archived: 'search.kind.bill.archived',
};

const subscriptionStatusLabel: Readonly<Record<SubscriptionStatus, MessageKey>> = {
  trial: 'subscriptions.status.trial',
  active: 'subscriptions.status.active',
  paused: 'subscriptions.status.paused',
  cancellation_pending: 'subscriptions.status.cancellation_pending',
  cancelled: 'subscriptions.status.cancelled',
};

const recurringKindLabel: Readonly<Record<RecurringKind, MessageKey>> = {
  expense: 'recurring.kind.expense',
  income: 'recurring.kind.income',
  transfer: 'recurring.kind.transfer',
  bill: 'recurring.kind.bill',
  group_expense: 'recurring.kind.group_expense',
};

const budgetTypeLabel: Readonly<Record<BudgetType, MessageKey>> = {
  total: 'budgets.type.total',
  category: 'budgets.type.category',
  merchant: 'budgets.type.merchant',
  account: 'budgets.type.account',
  envelope: 'budgets.type.envelope',
  zero_based: 'budgets.type.zero_based',
};

const wishlistStatusLabel: Readonly<Record<Exclude<WishlistStatus, 'removed'>, MessageKey>> = {
  waiting: 'search.kind.wishlist.waiting',
  ready_to_decide: 'search.kind.wishlist.ready_to_decide',
  bought: 'search.kind.wishlist.bought',
  reviewed: 'search.kind.wishlist.reviewed',
  skipped: 'search.kind.wishlist.skipped',
};

const giftRelationLabel: Readonly<Record<GiftRelation, MessageKey>> = {
  close_family: 'search.kind.gift.close_family',
  relative: 'search.kind.gift.relative',
  friend: 'search.kind.gift.friend',
  colleague: 'search.kind.gift.colleague',
  neighbour: 'search.kind.gift.neighbour',
  other: 'search.kind.gift.other',
};

const giftEventTypeLabel: Readonly<Record<GiftEventType, MessageKey>> = {
  wedding: 'search.kind.giftEvent.wedding',
  engagement: 'search.kind.giftEvent.engagement',
  housewarming: 'search.kind.giftEvent.housewarming',
  birthday: 'search.kind.giftEvent.birthday',
  festival: 'search.kind.giftEvent.festival',
  naming_ceremony: 'search.kind.giftEvent.naming_ceremony',
  condolence: 'search.kind.giftEvent.condolence',
  other: 'search.kind.giftEvent.other',
};

export const iouStatusLabel: Readonly<Record<IouStatus, MessageKey>> = {
  draft: 'search.kind.iou.draft',
  pending_confirmation: 'search.kind.iou.pending_confirmation',
  open: 'search.kind.iou.open',
  settled: 'search.kind.iou.settled',
  declined: 'search.kind.iou.declined',
  forgiven: 'search.kind.iou.forgiven',
};

/** Things I Own item statuses (ended items are found too). */
export const ownedStatusLabel: Readonly<Record<OwnedStatus, MessageKey>> = {
  owned: 'search.kind.owned.owned',
  lent: 'search.kind.owned.lent',
  in_repair: 'search.kind.owned.in_repair',
  sold: 'search.kind.owned.sold',
  given_away: 'search.kind.owned.given_away',
  discarded: 'search.kind.owned.discarded',
  lost: 'search.kind.owned.lost',
  stolen: 'search.kind.owned.stolen',
};

/** Reimbursement Claims statuses (cancelled claims are found too). */
export const claimStatusLabel: Readonly<Record<ClaimHit['status'], MessageKey>> = {
  draft: 'search.kind.claim.draft',
  submitted: 'search.kind.claim.submitted',
  approved: 'search.kind.claim.approved',
  paid: 'search.kind.claim.paid',
  closed: 'search.kind.claim.closed',
  cancelled: 'search.kind.claim.cancelled',
};

/** Loans & EMI Planner loan states (closed and archived loans are found too). */
export const loanStateLabel: Readonly<Record<LoanHitState, MessageKey>> = {
  active: 'search.kind.loan.active',
  closed: 'search.kind.loan.closed',
  archived: 'search.kind.loan.archived',
};

/** Loan types, as the loan's label in a result. */
export const loanTypeLabel: Readonly<Record<LoanHitType, MessageKey>> = {
  home: 'search.kind.loanType.home',
  car: 'search.kind.loanType.car',
  two_wheeler: 'search.kind.loanType.two_wheeler',
  education: 'search.kind.loanType.education',
  personal: 'search.kind.loanType.personal',
  gold: 'search.kind.loanType.gold',
  consumer_durable: 'search.kind.loanType.consumer_durable',
  no_cost_emi: 'search.kind.loanType.no_cost_emi',
  loan_against_property: 'search.kind.loanType.loan_against_property',
  other: 'search.kind.loanType.other',
};

/** Tax Saver categories, as an entry's label in a result. */
export const taxCategoryLabel: Readonly<Record<TaxEntryCategory, MessageKey>> = {
  investments_and_insurance: 'search.kind.taxCategory.investments_and_insurance',
  home_loan_principal: 'search.kind.taxCategory.home_loan_principal',
  nps_additional: 'search.kind.taxCategory.nps_additional',
  health_insurance_self_family: 'search.kind.taxCategory.health_insurance_self_family',
  health_insurance_parents: 'search.kind.taxCategory.health_insurance_parents',
  preventive_health_checkup: 'search.kind.taxCategory.preventive_health_checkup',
  education_loan_interest: 'search.kind.taxCategory.education_loan_interest',
  home_loan_interest_self_occupied: 'search.kind.taxCategory.home_loan_interest_self_occupied',
  savings_interest: 'search.kind.taxCategory.savings_interest',
  donations: 'search.kind.taxCategory.donations',
  rent_paid: 'search.kind.taxCategory.rent_paid',
};

function hasKey<K extends string>(map: Readonly<Record<K, MessageKey>>, key: string): key is K {
  return Object.prototype.hasOwnProperty.call(map, key);
}

/**
 * The label for a hit's `kind` (account type, group type, goal status,
 * category kind, bill or subscription status, recurring rule kind or
 * budget type). Values this client does not know are not shown rather
 * than shown raw.
 */
export function hitKindLabel(section: NamedSection, kind: string | undefined): MessageKey | null {
  if (!kind) return null;
  switch (section) {
    case 'accounts':
      return isAccountType(kind) ? accountTypeLabel[kind] : null;
    case 'groups':
      return hasKey(groupTypeLabel, kind) ? groupTypeLabel[kind] : null;
    case 'goals':
      return hasKey(goalStatusLabel, kind) ? goalStatusLabel[kind] : null;
    case 'categories':
      return hasKey(categoryKindLabel, kind) ? categoryKindLabel[kind] : null;
    case 'bills':
      return hasKey(billStatusLabel, kind) ? billStatusLabel[kind] : null;
    case 'subscriptions':
      return hasKey(subscriptionStatusLabel, kind) ? subscriptionStatusLabel[kind] : null;
    case 'recurring_rules':
      return hasKey(recurringKindLabel, kind) ? recurringKindLabel[kind] : null;
    case 'budgets':
      return hasKey(budgetTypeLabel, kind) ? budgetTypeLabel[kind] : null;
    case 'wishlist_items':
      return hasKey(wishlistStatusLabel, kind) ? wishlistStatusLabel[kind] : null;
    case 'gift_families':
      return hasKey(giftRelationLabel, kind) ? giftRelationLabel[kind] : null;
    case 'gift_events':
      return hasKey(giftEventTypeLabel, kind) ? giftEventTypeLabel[kind] : null;
    case 'merchants':
      return null;
  }
}
