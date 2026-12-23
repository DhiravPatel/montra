import {
  accountCashPath,
  accountPath,
  automationRunPath,
  billPath,
  budgetPath,
  cardPath,
  challengePath,
  giftEventPath,
  giftSeasonPath,
  communityModerationPath,
  communityPath,
  communitySettingsPath,
  goalPath,
  groupBalancesPath,
  groupExpensePath,
  groupPath,
  groupRecurringPath,
  groupSettingsPath,
  holdingPath,
  policyPath,
  renewalPath,
  claimPath,
  groupSplitwiseImportPath,
  importPath,
  insightPath,
  iouPath,
  itemLoanPath,
  kittyPath,
  loanPath,
  ownedItemPath,
  paths,
  postPath,
  receiptPath,
  recurringPath,
  settlementPath,
  subscriptionPath,
  supportRequestPath,
  thinkTwiceBuddyRequestPath,
  thinkTwiceDecidePath,
  thinkTwiceItemPath,
  transactionPath,
  withQuery,
  yearInReviewPath,
} from '@/shared/config/paths';
import type { AppNotification } from './types';

/** Entity IDs are opaque UUIDs; anything else is ignored (links carry IDs only). */
const OPAQUE_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function opaqueId(value: string | undefined): string | null {
  return value && OPAQUE_ID.test(value) ? value : null;
}

/** Money Map notices sent to the map's owner (the others go to its trusted contacts). */
const MONEY_MAP_OWNER_EVENTS: ReadonlySet<string> = new Set([
  'money_map_check_in',
  'money_map_requested',
  'money_map_review',
  'money_map_mode_changed',
]);

/** A recap period key: 2025 (year), FY2025 (financial year) or 2025-10 (month). */
const RECAP_PERIOD = /^\/year-in-review\/(\d{4}|FY\d{4}|\d{4}-(?:0[1-9]|1[0-2]))$/;

/**
 * Year in Review notifications (year_review_ready, month_review_ready)
 * carry the period key only in their deep link (/year-in-review/{period}):
 * open that recap, or the overview when the link is anything else.
 */
function yearReviewLink(notification: AppNotification): string {
  const period = RECAP_PERIOD.exec(notification.deep_link ?? '')?.[1];
  return period ? yearInReviewPath(period) : paths.yearInReview;
}

/** Where a category's notifications lead when they name no specific record. */
const categoryHome: Readonly<Record<string, string>> = {
  budget: paths.budgets,
  bill: paths.bills,
  subscription: paths.subscriptions,
  recurring: paths.recurring,
  goal: paths.goals,
  think_twice: paths.thinkTwice,
  loans: paths.loans,
  cards: paths.cards,
  claims: paths.claims,
  import: paths.imports,
  receipt: paths.receipts,
  insight: paths.insights,
  automation: paths.automation,
  group: paths.groups,
  settlement: paths.groups,
  lend_borrow: paths.lendBorrow,
  kitty: paths.groups,
  gift_register: paths.gifts,
  ownership: paths.thingsIOwn,
  money_map: paths.moneyMap,
  investments: paths.investments,
  // "A balance may run low…" and "A planned item's date has passed.": the forecast.
  forecast: paths.forecast,
  // "Time to gather your investment proofs." (tax_saver_proofs_reminder): the deep link carries no IDs.
  tax_saver: paths.taxSaver,
  insurance: paths.insurance,
  // "A document expires in 30 days." and the like: Renewals (the entity link opens the document).
  renewals: paths.renewals,
  // "Your monthly health check is ready.": the health check.
  health_check: paths.healthCheck,
  // "Your weekly review is ready" (review_ready): this week's review.
  weekly_review: paths.review,
  // "Your year in review is ready." / "Your monthly recap is ready.": the recap (see yearReviewLink).
  year_in_review: paths.yearInReview,
  trip: paths.groups,
  social: paths.friends,
  community: paths.communities,
  challenge: paths.challenges,
  security: paths.securitySettings,
  account: paths.account,
  export: paths.privacySettings,
};

/**
 * The in-app page for a notification, built from its entity type and IDs
 * with the route helpers (never from free text). The destination re-checks
 * access, so a link to something the user can no longer see is safe.
 * Returns null when there is nowhere specific to go.
 *
 * Server deep links (IDs only) this mirrors: /planning/bills/{id},
 * /planning/recurring/{id}, /groups, /groups/{id}, /groups/{id}/settings,
 * /groups/{id}/recurring, /groups/{id}/expenses/{id},
 * /groups/{id}/settlements/{id}, /groups/{id}/balances,
 * /communities/{id}, /communities/{id}/settings,
 * /communities/{id}/moderation, /posts/{id}, /challenges/{id},
 * /settings/moderation, /settings/privacy?export={id},
 * /help/requests/{id}, /reports, /insights/{id}, /settings/integrations,
 * /think-twice/items/{id}, /think-twice/items/{id}/decide,
 * /groups/{id}/kitties/{id}, /groups/{id}/splitwise-import, /think-twice/buddy/{requestId}, /lend-borrow/ious/{id}, /lend-borrow/items/{id},
 * /gifts/events/{id}, /gifts/seasons/{id}, /gifts?register={id},
 * /gifts/invitations, /gifts/settings, /things-i-own/items/{id}, /loans/{id}, /cards/{id}, /claims/{id}.
 */
export function notificationLink(notification: AppNotification): string | null {
  const id = opaqueId(notification.entity_id);
  const groupId = opaqueId(notification.group_id);
  const inGroup = (path: (group: string) => string) => (groupId ? path(groupId) : paths.groups);
  switch (notification.entity_type) {
    case 'account':
      // "A balance may run low in the coming days." (forecast low_balance) opens the forecast.
      if (notification.category === 'forecast') return paths.forecast;
      // The cash count reminder (cash_count_due) opens that account's Cash Drawer.
      if (!id) break;
      return notification.event_type === 'cash_count_due' ? accountCashPath(id) : accountPath(id);
    case 'transaction':
      return id ? transactionPath(id) : paths.transactions;
    case 'receipt':
      return id ? receiptPath(id) : paths.receipts;
    case 'goal':
      return id ? goalPath(id) : paths.goals;
    case 'wishlist_item':
      if (!id) return paths.thinkTwice;
      // "Ready for a decision" opens the decision screen; the others the item.
      return notification.event_type === 'think_twice_ready'
        ? thinkTwiceDecidePath(id)
        : thinkTwiceItemPath(id);
    case 'wishlist_buddy_request':
      return id ? thinkTwiceBuddyRequestPath(id) : paths.thinkTwiceBuddy;
    case 'kitty':
      return groupId && id ? kittyPath(groupId, id) : inGroup(groupPath);
    case 'iou':
      return id ? iouPath(id) : paths.lendBorrow;
    case 'item_loan':
      return id ? itemLoanPath(id) : paths.lendBorrow;
    case 'gift_event':
      return id ? giftEventPath(id) : paths.gifts;
    case 'gift_season':
      return id ? giftSeasonPath(id) : paths.gifts;
    case 'gift_register_invitation':
      // An invitation to co-edit someone's register: the invitee's inbox (accept or decline).
      return paths.giftInvitations;
    case 'gift_register':
      // The owner learns their invitation was answered: the co-editor settings.
      if (notification.event_type.startsWith('gift_register_invitation_')) {
        return paths.giftSettings;
      }
      // A register shared with you opens that register (the owner's own opens as usual).
      return id ? withQuery(paths.gifts, { register: id }) : paths.gifts;
    case 'owned_item':
      return id ? ownedItemPath(id) : paths.thingsIOwn;
    case 'loan':
      return id ? loanPath(id) : paths.loans;
    case 'credit_card':
      return id ? cardPath(id) : paths.cards;
    case 'reimbursement_claim':
      return id ? claimPath(id) : paths.claims;
    case 'investment_holding':
      return id ? holdingPath(id) : paths.investments;
    case 'investments':
      return paths.investments;
    case 'forecast_planned_item':
      // "A planned item's date has passed." (planned_item_overdue): the planned items.
      return paths.forecastPlanned;
    case 'insurance_policy':
      // Premium due in 30, 7 and 1 days, in grace, policy ends in 30 days: the policy.
      return id ? policyPath(id) : paths.insurance;
    case 'renewal_document':
      // A document expires soon, in 7 days or today, or has expired: the document.
      return id ? renewalPath(id) : paths.renewals;
    case 'health_check_snapshot':
      // "Your monthly health check is ready.": the health check (the snapshot is in each measure's history).
      return paths.healthCheck;
    case 'weekly_review':
      // "Your weekly review is ready" (review_ready): this week's review (no counts in the notice).
      return paths.review;
    case 'budget':
      return id ? budgetPath(id) : paths.budgets;
    case 'bill':
      return id ? billPath(id) : paths.bills;
    case 'recurring_rule':
      return id ? recurringPath(id) : paths.recurring;
    case 'subscription':
      return id ? subscriptionPath(id) : paths.subscriptions;
    case 'import_batch':
      return id ? importPath(id) : paths.imports;
    case 'report':
    case 'scheduled_report':
      return paths.reports;
    case 'insight':
      return id ? insightPath(id) : paths.insights;
    case 'automation_suggestion':
      // A rule's group proposal waits in the inbox (nothing is shared until confirmed).
      return paths.automationSuggestions;
    case 'automation_run':
      return id ? automationRunPath(id) : paths.automation;
    case 'data_export':
      // The privacy page opens the exports list at this export.
      return id ? withQuery(paths.privacySettings, { export: id }) : paths.privacySettings;
    case 'support_request':
      return id ? supportRequestPath(id) : paths.help;
    case 'integration_connection':
      return paths.integrations;
    case 'friend_request':
    case 'connection':
      return paths.friends;
    case 'group':
      if (!id) return paths.groups;
      return notification.event_type === 'trip_ended_unsettled'
        ? groupBalancesPath(id)
        : groupPath(id);
    case 'group_member':
      return inGroup(groupPath);
    case 'group_expense':
      return groupId && id ? groupExpensePath(groupId, id) : inGroup(groupPath);
    case 'settlement':
      return groupId && id ? settlementPath(groupId, id) : inGroup(groupPath);
    case 'group_invitation':
      return paths.groups;
    case 'group_join_request':
      return inGroup(groupSettingsPath);
    case 'group_recurring_expense':
      return inGroup(groupRecurringPath);
    case 'splitwise_import':
      // An import or undo in the group: its import history.
      return inGroup(groupSplitwiseImportPath);
    case 'community':
      if (!id) return paths.communities;
      if (notification.event_type === 'community_report') return communityModerationPath(id);
      if (notification.event_type === 'community_join_request') return communitySettingsPath(id);
      return communityPath(id);
    case 'community_post':
      return id ? postPath(id) : paths.communities;
    case 'challenge':
      return id ? challengePath(id) : paths.challenges;
    case 'moderation_action':
    case 'moderation_appeal':
      return paths.myModeration;
    default:
      break;
  }
  // Money Map: the owner's own notices open the map; a contact's open "People who trust you".
  if (notification.category === 'money_map') {
    return MONEY_MAP_OWNER_EVENTS.has(notification.event_type)
      ? paths.moneyMap
      : paths.moneyMapTrusted;
  }
  if (notification.category === 'year_in_review') return yearReviewLink(notification);
  if (notification.category === 'account' && notification.event_type === 'deletion_scheduled') {
    return paths.privacySettings;
  }
  return categoryHome[notification.category] ?? null;
}
