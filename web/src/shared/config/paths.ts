/**
 * Route paths. Features link to each other only through these constants.
 * Add new feature routes here when the feature (UI + API) actually exists.
 */
export const paths = Object.freeze({
  landing: '/',
  privacy: '/privacy',
  securityInfo: '/security',
  terms: '/terms',
  signIn: '/sign-in',
  signUp: '/sign-up',
  verifyEmail: '/verify-email',
  forgotPassword: '/forgot-password',
  resetPassword: '/reset-password',
  /** Where Google sends the browser back after Continue with Google (AUTH-014). */
  googleCallback: '/auth/google/callback',
  account: '/account',
  /** Profile and preferences (SET-001). */
  profileSettings: '/settings/profile',
  securitySettings: '/settings/security',
  onboarding: '/onboarding',
  dashboard: '/dashboard',
  accounts: '/accounts',
  accountNew: '/accounts/new',
  paymentMethods: '/accounts/payment-methods',
  transactions: '/transactions',
  transactionNew: '/transactions/new',
  transferNew: '/transfers/new',
  transferSuggestions: '/transactions/transfer-suggestions',
  categories: '/categories',
  categoryRules: '/categories/rules',
  /** Automation Rules (WAVE3 §5): when a transaction looks like this, do that. */
  automation: '/automation',
  automationNew: '/automation/new',
  automationSuggestions: '/automation/suggestions',
  tags: '/categories/tags',
  merchants: '/categories/merchants',
  budgets: '/budgets',
  budgetNew: '/budgets/new',
  planning: '/planning',
  bills: '/planning/bills',
  billNew: '/planning/bills/new',
  recurring: '/planning/recurring',
  recurringNew: '/planning/recurring/new',
  subscriptions: '/subscriptions',
  subscriptionNew: '/subscriptions/new',
  subscriptionReview: '/subscriptions/review',
  goals: '/goals',
  goalNew: '/goals/new',
  receipts: '/receipts',
  imports: '/imports',
  importNew: '/imports/new',
  analytics: '/analytics',
  reports: '/reports',
  exchangeRates: '/settings/exchange-rates',
  friends: '/friends',
  groups: '/groups',
  groupNew: '/groups/new',
  groupJoin: '/groups/join',
  communities: '/communities',
  communityNew: '/communities/new',
  communityJoin: '/communities/join',
  challenges: '/challenges',
  challengeNew: '/challenges/new',
  myModeration: '/settings/moderation',
  staffModeration: '/staff/moderation',
  notifications: '/notifications',
  notificationSettings: '/settings/notifications',
  unsubscribe: '/unsubscribe',
  integrations: '/settings/integrations',
  search: '/search',
  insights: '/insights',
  help: '/help',
  contact: '/contact',
  staffSupport: '/staff/support',
  staffUsage: '/staff/usage',
  /** Product analytics daily counts (PA-001, platform admins). */
  staffProductAnalytics: '/staff/product-analytics',
  /** Background jobs (JOB-007, platform admins). */
  staffJobs: '/staff/jobs',
  privacySettings: '/settings/privacy',
  limits: '/settings/limits',
  /** Think Twice, the cooling-off wishlist (PENDING_FEATURE §4). */
  thinkTwice: '/think-twice',
  thinkTwiceNew: '/think-twice/new',
  thinkTwiceStats: '/think-twice/stats',
  thinkTwiceSettings: '/think-twice/settings',
  thinkTwiceBuddy: '/think-twice/buddy',
  /** Lend & Borrow: one-to-one IOUs for money and things (PENDING_FEATURE §2). */
  lendBorrow: '/lend-borrow',
  lendBorrowNew: '/lend-borrow/new',
  lendBorrowPerson: '/lend-borrow/person',
  /** Shagun & Gift Register (PENDING_FEATURE §3). `?register=` opens a co-edited register. */
  gifts: '/gifts',
  giftsNew: '/gifts/new',
  giftFamilies: '/gifts/families',
  giftEvents: '/gifts/events',
  giftEventNew: '/gifts/events/new',
  giftSeasons: '/gifts/seasons',
  giftSettings: '/gifts/settings',
  /** Co-editor invitations addressed to you (accept or decline). */
  giftInvitations: '/gifts/invitations',
  /** Reimbursement Claims: work expenses claimed back (WAVE3 §4). */
  claims: '/claims',
  claimsNew: '/claims/new',
  /** Things I Own: warranty, service log, cost per use and inventory (PENDING_FEATURE §5). */
  thingsIOwn: '/things-i-own',
  thingsIOwnNew: '/things-i-own/new',
  thingsIOwnInventory: '/things-i-own/inventory',
  thingsIOwnSettings: '/things-i-own/settings',
  /** My Price Book: prices you paid, your own inflation and fuel mode (PENDING_FEATURE §6). */
  priceBook: '/price-book',
  priceBookNew: '/price-book/new',
  priceBookInflation: '/price-book/inflation',
  priceBookSettings: '/price-book/settings',
  /** Shopping Lists (WAVE4 §4): estimated from the Price Book, shared, finished as one purchase. */
  shopping: '/shopping',
  /** Cash-flow Forecast & Safe to Spend (WAVE4 §1): projected balances, planned items, settings. */
  forecast: '/forecast',
  forecastPlanned: '/forecast/planned',
  forecastSettings: '/forecast/settings',
  /** Money Health Check (WAVE4 §5): measures with their formulas, settings and each measure's history. */
  healthCheck: '/health',
  healthCheckSettings: '/health/settings',
  /** Weekly Review (WAVE4 §6): this week's tasks, the streak and past reviews. */
  review: '/review',
  reviewHistory: '/review/history',
  /** Investments & Net Worth (WAVE3 §3): holdings, maturity maths, XIRR and the net-worth timeline. */
  investments: '/investments',
  /** Quick Add (WAVE4 §3): manage templates and pinned favourites. */
  quickAdd: '/quick-add',
  investmentsNew: '/investments/new',
  netWorth: '/net-worth',
  /** Loans & EMI Planner (WAVE3 §1): schedules, what-ifs and the debt-free planner. */
  loans: '/loans',
  loanNew: '/loans/new',
  loanPlanner: '/loans/planner',
  /** Credit Card Manager (WAVE3 §2): billing cycles, statements vs Montra, due dates and utilization. */
  cards: '/cards',
  /** Tax Saver Tracker (WAVE3 §6): deductions per financial year against the limits, proofs, rent receipts. */
  taxSaver: '/tax-saver',
  /** Insurance Tracker (WAVE4 §2): policies, premiums and renewals, cover on record, claims. */
  insurance: '/insurance',
  insuranceNew: '/insurance/new',
  /** Renewals and Documents (FEATURES §3.55): expiry dates and reminders, labels and last 4 characters only. */
  renewals: '/renewals',
  renewalsNew: '/renewals/new',
  /** Household Help and Daily Hisaab (§3.56): helpers' attendance and salary, daily supplies. */
  hisaab: '/hisaab',
  hisaabNew: '/hisaab/new',
  /** Year in Review (WAVE3 §8): monthly and yearly recaps with a privacy-safe share card. */
  yearInReview: '/year-in-review',
  /** Money Map & Trusted Contact (PENDING_FEATURE §8): your map, and people who trust you. */
  moneyMap: '/money-map',
  moneyMapTrusted: '/money-map/trusted',
});

/** Where a signed-in user lands by default. */
export const defaultSignedInPath = paths.dashboard;

/*
 * Record paths carry only opaque IDs: never amounts, names, merchants or
 * descriptions (spec §20B.23).
 */
export const accountPath = (id: string) => `${paths.accounts}/${encodeURIComponent(id)}`;
export const accountEditPath = (id: string) => `${accountPath(id)}/edit`;
export const transactionPath = (id: string) => `${paths.transactions}/${encodeURIComponent(id)}`;
export const transactionEditPath = (id: string) => `${transactionPath(id)}/edit`;
export const merchantPath = (id: string) => `${paths.merchants}/${encodeURIComponent(id)}`;
export const automationRulePath = (id: string) => `${paths.automation}/${encodeURIComponent(id)}`;
export const automationRunPath = (id: string) =>
  `${paths.automation}/runs/${encodeURIComponent(id)}`;
export const budgetPath = (id: string) => `${paths.budgets}/${encodeURIComponent(id)}`;
export const budgetEditPath = (id: string) => `${budgetPath(id)}/edit`;
/** The create form, filled in from one of your own budgets. */
export const budgetCopyPath = (id: string) => `${paths.budgetNew}?from=${encodeURIComponent(id)}`;
export const billPath = (id: string) => `${paths.bills}/${encodeURIComponent(id)}`;
export const billEditPath = (id: string) => `${billPath(id)}/edit`;
export const recurringPath = (id: string) => `${paths.recurring}/${encodeURIComponent(id)}`;
export const recurringEditPath = (id: string) => `${recurringPath(id)}/edit`;
export const subscriptionPath = (id: string) => `${paths.subscriptions}/${encodeURIComponent(id)}`;
export const subscriptionEditPath = (id: string) => `${subscriptionPath(id)}/edit`;
export const goalPath = (id: string) => `${paths.goals}/${encodeURIComponent(id)}`;
export const goalEditPath = (id: string) => `${goalPath(id)}/edit`;
export const thinkTwiceItemPath = (id: string) =>
  `${paths.thinkTwice}/items/${encodeURIComponent(id)}`;
export const thinkTwiceEditPath = (id: string) => `${thinkTwiceItemPath(id)}/edit`;
export const thinkTwiceDecidePath = (id: string) => `${thinkTwiceItemPath(id)}/decide`;
export const thinkTwiceBuddyRequestPath = (id: string) =>
  `${paths.thinkTwiceBuddy}/${encodeURIComponent(id)}`;
export const claimPath = (id: string) => `${paths.claims}/${encodeURIComponent(id)}`;
export const iouPath = (id: string) => `${paths.lendBorrow}/ious/${encodeURIComponent(id)}`;
export const itemLoanPath = (id: string) => `${paths.lendBorrow}/items/${encodeURIComponent(id)}`;
export const giftFamilyPath = (id: string) => `${paths.giftFamilies}/${encodeURIComponent(id)}`;
export const giftEventPath = (id: string) => `${paths.giftEvents}/${encodeURIComponent(id)}`;
export const giftEnvelopesPath = (id: string) => `${giftEventPath(id)}/envelopes`;
export const giftSeasonPath = (id: string) => `${paths.giftSeasons}/${encodeURIComponent(id)}`;
export const ownedItemPath = (id: string) => `${paths.thingsIOwn}/items/${encodeURIComponent(id)}`;
export const ownedItemEditPath = (id: string) => `${ownedItemPath(id)}/edit`;
export const ownedItemClaimPath = (id: string) => `${ownedItemPath(id)}/claim`;
export const loanPath = (id: string) => `${paths.loans}/${encodeURIComponent(id)}`;
export const loanEditPath = (id: string) => `${loanPath(id)}/edit`;
export const cardPath = (id: string) => `${paths.cards}/${encodeURIComponent(id)}`;
/** One health check measure today and in every snapshot (`key` is the measure key). */
export const healthMeasurePath = (key: string) => `/health/measures/${encodeURIComponent(key)}`;
/** One finished weekly review. */
export const reviewRecordPath = (id: string) => `/review/${encodeURIComponent(id)}`;
/** A financial year's overview (`year` is the start year: 2026 = FY 2026-27). */
export const taxYearPath = (year: number) => withQuery(paths.taxSaver, { year: String(year) });
const taxYearBase = (year: number) => `${paths.taxSaver}/years/${encodeURIComponent(String(year))}`;
export const taxCategoryPath = (year: number, category: string) =>
  `${taxYearBase(year)}/categories/${encodeURIComponent(category)}`;
export const taxEntryNewPath = (year: number, category?: string, transactionId?: string) =>
  withQuery(`${taxYearBase(year)}/entries/new`, { category, transaction_id: transactionId });
export const taxRentReceiptsPath = (year: number) => `${taxYearBase(year)}/rent-receipts`;
export const taxProofPackPath = (year: number) => `${taxYearBase(year)}/proof-pack`;
export const taxEntryPath = (id: string) => `${paths.taxSaver}/entries/${encodeURIComponent(id)}`;
export const taxEntryEditPath = (id: string) => `${taxEntryPath(id)}/edit`;
/** A recap (`period` is 2025, FY2025 or 2025-10: a period key, never an amount). */
export const yearInReviewPath = (period: string) =>
  `${paths.yearInReview}/${encodeURIComponent(period)}`;
export const cardSettingsPath = (id: string) => `${cardPath(id)}/settings`;
/** A cycle's statement vs Montra comparison (`statementDate` is YYYY-MM-DD). */
export const cardCyclePath = (id: string, statementDate: string) =>
  `${cardPath(id)}/cycles/${encodeURIComponent(statementDate)}`;
export const moneyMapSectionPath = (section: string) =>
  `${paths.moneyMap}/sections/${encodeURIComponent(section)}`;
export const moneyMapPreviewPath = (contactId: string) =>
  `${paths.moneyMap}/contacts/${encodeURIComponent(contactId)}/preview`;
export const moneyMapSnapshotPath = (snapshotId: string) =>
  `${paths.moneyMapTrusted}/snapshots/${encodeURIComponent(snapshotId)}`;
export const holdingPath = (id: string) =>
  `${paths.investments}/holdings/${encodeURIComponent(id)}`;
export const policyPath = (id: string) => `${paths.insurance}/policies/${encodeURIComponent(id)}`;
export const policyEditPath = (id: string) => `${policyPath(id)}/edit`;
export const renewalPath = (id: string) => `${paths.renewals}/${encodeURIComponent(id)}`;
export const hisaabItemPath = (id: string) => `${paths.hisaab}/${encodeURIComponent(id)}`;
export const hisaabEditPath = (id: string) => `${hisaabItemPath(id)}/edit`;
export const renewalEditPath = (id: string) => `${renewalPath(id)}/edit`;
export const shoppingListPath = (id: string) => `${paths.shopping}/${encodeURIComponent(id)}`;
/**
 * Where a list is finished. The add-expense and group add-expense forms
 * return here with the purchase they recorded (`transaction_id` or
 * `group_expense_id`, IDs only), so retrying never records it twice.
 */
export const shoppingFinishPath = (
  id: string,
  purchase: { transaction_id?: string; group_expense_id?: string } = {},
) => {
  const query = new URLSearchParams();
  if (purchase.transaction_id) query.set('transaction_id', purchase.transaction_id);
  if (purchase.group_expense_id) query.set('group_expense_id', purchase.group_expense_id);
  const qs = query.toString();
  return `${shoppingListPath(id)}/finish${qs ? `?${qs}` : ''}`;
};
export const priceBookProductPath = (id: string) =>
  `${paths.priceBook}/products/${encodeURIComponent(id)}`;
export const priceBookProductEditPath = (id: string) => `${priceBookProductPath(id)}/edit`;
/** A fuel product's page with its fill-up form open (IDs only: a receipt's fuel line). */
export const priceBookFillUpPath = (id: string) => `${priceBookProductPath(id)}?fill=1`;
export const priceBookVehiclePath = (id: string) =>
  `${paths.priceBook}/vehicles/${encodeURIComponent(id)}`;
/** Add a reviewed receipt's prices (its line items matched to tracked products). */
export const priceBookReceiptPath = (id: string) =>
  `${paths.priceBook}/receipts/${encodeURIComponent(id)}`;
/** "Add to Price Book" from one of your expenses. */
export const priceBookTransactionPath = (id: string) =>
  `${paths.priceBook}/transactions/${encodeURIComponent(id)}`;
export const receiptPath = (id: string) => `${paths.receipts}/${encodeURIComponent(id)}`;
export const importPath = (id: string) => `${paths.imports}/${encodeURIComponent(id)}`;
export const accountReconcilePath = (id: string) => `${accountPath(id)}/reconcile`;
export const accountCashPath = (id: string) => `${accountPath(id)}/cash`;
export const accountCashCountPath = (id: string) => `${accountCashPath(id)}/count`;
/** One saved count of a cash account (opened from its count history). */
export const accountCashCountDetailPath = (accountId: string, countId: string) =>
  `${accountCashPath(accountId)}/counts/${encodeURIComponent(countId)}`;
export const groupPath = (id: string) => `${paths.groups}/${encodeURIComponent(id)}`;
export const groupSettingsPath = (id: string) => `${groupPath(id)}/settings`;
export const groupExpensesPath = (id: string) => `${groupPath(id)}/expenses`;
export const groupExpenseNewPath = (id: string) => `${groupExpensesPath(id)}/new`;
export const groupExpensePath = (groupId: string, expenseId: string) =>
  `${groupExpensesPath(groupId)}/${encodeURIComponent(expenseId)}`;
export const groupExpenseEditPath = (groupId: string, expenseId: string) =>
  `${groupExpensePath(groupId, expenseId)}/edit`;
export const groupBalancesPath = (id: string) => `${groupPath(id)}/balances`;
export const settlementPath = (groupId: string, settlementId: string) =>
  `${groupPath(groupId)}/settlements/${encodeURIComponent(settlementId)}`;
export const groupRecurringPath = (id: string) => `${groupPath(id)}/recurring`;
export const groupReportsPath = (id: string) => `${groupPath(id)}/reports`;
export const groupKittiesPath = (id: string) => `${groupPath(id)}/kitties`;
export const groupKittyNewPath = (id: string) => `${groupKittiesPath(id)}/new`;
export const kittyPath = (groupId: string, kittyId: string) =>
  `${groupKittiesPath(groupId)}/${encodeURIComponent(kittyId)}`;
export const kittyClosePath = (groupId: string, kittyId: string) =>
  `${kittyPath(groupId, kittyId)}/close`;
/** Import from Splitwise: the group's import history and the import wizard. */
export const groupSplitwiseImportPath = (id: string) => `${groupPath(id)}/splitwise-import`;
export const communityPath = (ref: string) => `${paths.communities}/${encodeURIComponent(ref)}`;
export const communitySettingsPath = (ref: string) => `${communityPath(ref)}/settings`;
export const communityModerationPath = (ref: string) => `${communityPath(ref)}/moderation`;
export const postPath = (id: string) => `/posts/${encodeURIComponent(id)}`;
export const challengePath = (id: string) => `${paths.challenges}/${encodeURIComponent(id)}`;
/** One insight on the insights page (highlighted there). */
export const insightPath = (id: string) => `${paths.insights}/${encodeURIComponent(id)}`;
export const staffJobPath = (id: string) => `${paths.staffJobs}/${encodeURIComponent(id)}`;
export const supportRequestPath = (id: string) =>
  `${paths.help}/requests/${encodeURIComponent(id)}`;
export const integrationCallbackPath = (provider: string) =>
  `${paths.integrations}/${encodeURIComponent(provider)}/callback`;
/** Shareable community invitation link (one-time token in the URL fragment). */
export const communityJoinLink = (origin: string, token: string) =>
  `${origin}${paths.communityJoin}#token=${encodeURIComponent(token)}`;

/**
 * Shareable group invitation link. The one-time token travels in the URL
 * fragment, which browsers never send to servers (no logs, no referrers).
 */
export const groupJoinLink = (origin: string, token: string) =>
  `${origin}${paths.groupJoin}#token=${encodeURIComponent(token)}`;

/** A path with non-sensitive query parameters (IDs, dates, enum values). */
export function withQuery(path: string, query: Readonly<Record<string, string | undefined>>) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value) params.set(key, value);
  }
  const search = params.toString();
  return search ? `${path}?${search}` : path;
}

/**
 * Accepts only in-app absolute paths, so a `from` value can never redirect
 * the user to another site (no `//host`, schemes, or backslash tricks).
 */
export function isSafeInternalPath(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.startsWith('/') &&
    !value.startsWith('//') &&
    !value.includes('\\') &&
    !value.includes(':')
  );
}
