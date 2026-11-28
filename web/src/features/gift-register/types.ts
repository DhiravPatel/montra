import type { components } from '@/shared/api/schema';

/** Gift Register types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type GiftRegister = Schemas['GiftRegister'];
export type GiftRegisterSummary = Schemas['GiftRegisterSummary'];
export type GiftRegisterPatch = Schemas['GiftRegisterPatch'];
export type GiftPerson = Schemas['GiftPerson'];
export type GiftCoEditor = Schemas['GiftCoEditor'];
/** The owner's pending co-editor invitation (access starts when the friend accepts). */
export type GiftOwnerInvitation = Schemas['GiftOwnerInvitation'];
/** A co-editor invitation addressed to you (the invitee's inbox). */
export type GiftInvitation = Schemas['GiftInvitation'];
export type GiftRule = Schemas['GiftRule'];
export type GiftAddedBy = Schemas['GiftAddedBy'];
export type GiftFamily = Schemas['GiftFamily'];
export type GiftFamilyDetail = Schemas['GiftFamilyDetail'];
export type GiftFamilyInput = Schemas['GiftFamilyInput'];
export type GiftFamilyPatch = Schemas['GiftFamilyPatch'];
export type GiftFamilyMember = Schemas['GiftFamilyMember'];
export type GiftEvent = Schemas['GiftEvent'];
export type GiftEventDetail = Schemas['GiftEventDetail'];
export type GiftEventInput = Schemas['GiftEventInput'];
export type GiftEventPatch = Schemas['GiftEventPatch'];
export type Gift = Schemas['Gift'];
export type GiftInput = Schemas['GiftInput'];
export type GiftPatch = Schemas['GiftPatch'];
export type GiftVoidInput = Schemas['GiftVoidInput'];
export type GiftMarkGivenInput = Schemas['GiftMarkGivenInput'];
export type GiftReciprocity = Schemas['GiftReciprocity'];
export type GiftHistoryEntry = Schemas['GiftHistoryEntry'];
export type GiftTotals = Schemas['GiftTotals'];
export type GiftSuggestion = Schemas['GiftSuggestion'];
export type GiftSuggestionStep = Schemas['GiftSuggestionStep'];
export type GiftEnvelopeSession = Schemas['GiftEnvelopeSession'];
export type GiftEnvelopeInput = Schemas['GiftEnvelopeInput'];
export type GiftEnvelopeEntryResult = Schemas['GiftEnvelopeEntryResult'];
export type GiftEnvelopeTotals = Schemas['GiftEnvelopeTotals'];
export type GiftEnvelopeCount = Schemas['GiftEnvelopeCount'];
export type GiftCountInput = Schemas['GiftCountInput'];
export type GiftDepositInput = Schemas['GiftDepositInput'];
export type GiftSeason = Schemas['GiftSeason'];
export type GiftSeasonInput = Schemas['GiftSeasonInput'];
export type GiftSeasonPatch = Schemas['GiftSeasonPatch'];
export type GiftSeasonUsage = Schemas['GiftSeasonUsage'];
export type GiftSeasonAlert = Schemas['GiftSeasonAlert'];
export type GiftUpcoming = Schemas['GiftUpcoming'];
export type FriendProfile = Schemas['PublicProfile'];
export type DenominationSet = Schemas['CashDenominationSetDTO'];

export type GiftEventType = GiftEvent['event_type'];
export type GiftRelation = NonNullable<GiftFamily['relation']>;
export type GiftRuleKind = GiftRule['kind'];
export type GiftDirection = Gift['direction'];
export type EventTab = 'upcoming' | 'past' | 'all';
