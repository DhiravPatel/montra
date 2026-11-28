import type { components, operations } from '@/shared/api/schema';

/** Think Twice types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type WishlistItem = Schemas['WishlistItem'];
export type WishlistItemDetail = Schemas['WishlistItemDetail'];
export type WishlistStatus = WishlistItem['status'];
export type WishlistItemInput = Schemas['WishlistItemInput'];
export type WishlistItemPatch = Schemas['WishlistItemPatch'];
export type WishlistClearField = NonNullable<WishlistItemPatch['clear']>[number];
export type WishlistWait = Schemas['WishlistWait'];
export type WishlistWaitSource = WishlistWait['source'];
export type WishlistWaitBasis = Schemas['WishlistWaitBasis'];
export type WishlistWaitPreview = Schemas['WishlistWaitPreview'];
export type WishlistPricePoint = Schemas['WishlistPricePoint'];
export type WishlistBuddy = Schemas['WishlistBuddy'];
export type WishlistReviewAnswer = Schemas['WishlistReviewInput']['answer'];
export type WishlistDecision = Schemas['WishlistDecision'];
export type WishlistBudgetCheck = Schemas['WishlistBudgetCheck'];
export type WishlistBudgetFigures = Schemas['WishlistBudgetFigures'];
export type WishlistBudgetPace = WishlistBudgetFigures['pace'];
export type WishlistBeforeIncome = Schemas['WishlistBeforeIncome'];
export type WishlistUpcomingItem = Schemas['WishlistUpcomingItem'];
export type WishlistHistory = Schemas['WishlistHistory'];
export type WishlistDecisionNoteCode = WishlistDecision['note_codes'][number];
export type WishlistPurchaseMatch = Schemas['WishlistPurchaseMatch'];
export type WishlistMatchReason = WishlistPurchaseMatch['reason_codes'][number];
export type WishlistPurchaseInput = Schemas['WishlistPurchaseInput'];
export type WishlistBuddyAskInput = Schemas['WishlistBuddyAskInput'];
export type WishlistBuddyRequest = Schemas['WishlistBuddyRequest'];
export type WishlistBuddyAnswer = Schemas['WishlistBuddyAnswerInput']['answer'];
export type WishlistSettings = Schemas['WishlistSettings'];
export type WishlistSettingsInput = Schemas['WishlistSettingsInput'];
export type WishlistTier = Schemas['WishlistTier'];
export type WishlistCategoryWait = Schemas['WishlistCategoryWait'];
export type WishlistCategoryWaitInput = Schemas['WishlistCategoryWaitInput'];
export type RegretCheckDays = WishlistSettings['regret_check_days'];
export type WishlistStats = Schemas['WishlistStats'];
export type WishlistKept = Schemas['WishlistKept'];
export type WishlistCategoryRegret = Schemas['WishlistCategoryRegret'];
export type WishlistSummary = Schemas['WishlistSummary'];

type ListQuery = NonNullable<operations['think-twice-list']['parameters']['query']>;
/** A list tab (`''` means `all` to the API; this client always sends a value). */
export type WishlistTab = Exclude<NonNullable<ListQuery['tab']>, ''>;

/** A friend who can be asked for an opinion (GET /connections). */
export type FriendProfile = Schemas['PublicProfile'];
/** A goal the kept amount can be planned into (GET /goals). */
export type PlanGoal = Schemas['GoalDTO'];
/** An account a purchase can be recorded in (GET /accounts). */
export type PurchaseAccount = Schemas['AccountDTO'];
