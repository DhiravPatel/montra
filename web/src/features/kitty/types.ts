import type { components } from '@/shared/api/schema';

/** Kitty types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Money = Schemas['Money'];
export type Kitty = Schemas['KittyDTO'];
export type KittyDetail = Schemas['KittyDetailDTO'];
export type KittyState = Kitty['state'];
export type KittyRole = Kitty['my_role'];
export type PledgeMethod = Kitty['pledge_method'];
export type CloseRule = Kitty['close_rule'];
export type UnexplainedTreatment = Kitty['unexplained_treatment'];
export type TopUpBasis = Kitty['top_up_basis'];
export type RepeatRule = Kitty['repeat'];
export type RepeatLeftover = Kitty['repeat_leftover'];
export type KittyPerson = Schemas['KittyPersonRef'];
export type KittyPermissions = Schemas['KittyPermissions'];
export type KittyMember = Schemas['KittyMemberDTO'];
export type KittyContribution = Schemas['KittyContributionDTO'];
export type ContributionMethod = KittyContribution['method'];
export type KittyExpense = Schemas['KittyExpenseDTO'];
export type KittyEvent = Schemas['KittyEventDTO'];
export type KittyHandover = Schemas['KittyHandoverDTO'];
export type KittyDiscrepancy = Schemas['KittyDiscrepancyDTO'];
export type KittyCashCount = Schemas['KittyCashCountDTO'];
export type KittyTopUp = Schemas['KittyTopUpDTO'];
export type KittySettlement = Schemas['KittySettlementDTO'];
export type SettlementMethod = KittySettlement['method'];
export type ClosePlan = Schemas['KittyClosePlanDTO'];
export type ClosePlanLine = Schemas['KittyPlanLineDTO'];
export type ClosePlanTransfer = Schemas['KittyPlanTransfer'];
export type KittyHeld = Schemas['KittyHeldDTO'];
export type TopUpPreview = Schemas['KittyTopUpPreviewDTO'];

export type KittyInput = Schemas['KittyInput'];
export type KittyPatch = Schemas['KittyPatch'];
export type KittyMemberInput = Schemas['KittyMemberInput'];
export type ContributionInput = Schemas['KittyContributionInput'];
export type ContributionAction = Schemas['KittyContributionAction'];
export type CashCountInput = Schemas['KittyCashCountInput'];
export type CountReason = NonNullable<CashCountInput['reason']>;
export type HandoverAction = Schemas['KittyHandoverAction'];
export type CloseInput = Schemas['KittyCloseInput'];
export type SettlementActionInput = Schemas['KittySettlementAction'];
export type MoveInput = Schemas['KittyMoveInput'];
export type TreatFX = Schemas['KittyTreatFXDTO'];
export type TopUpInput = Schemas['KittyTopUpInput'];
export type AddMemberInput = Schemas['KittyAddMemberInput'];

export type GroupDetail = Schemas['GroupDetail'];
export type GroupMember = Schemas['GroupMemberDTO'];

/** Which kitties of a group to list. */
export type KittyListState = 'open' | 'closed' | 'all';

/** State changes that only carry the version (POST /kitties/{id}/{action}). */
export type VersionAction =
  | 'start'
  | 'accept-holding'
  | 'decline-holding'
  | 'start-spending'
  | 'cancel'
  | 'approve-treat'
  | 'decline-treat'
  | 'move-position';

export type ContributionVerb = 'confirm' | 'dispute' | 'void';
export type HandoverVerb = 'accept' | 'decline' | 'cancel';
export type SettlementVerb = 'report' | 'confirm' | 'dispute' | 'waive' | 'move';

/** The detail page's tabs (in the URL as ?tab=). */
export type KittyTab = 'overview' | 'contributions' | 'expenses' | 'members' | 'history';
