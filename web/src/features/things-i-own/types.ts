import type { components, operations } from '@/shared/api/schema';

/** Things I Own types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type OwnedItem = Schemas['OwnedItem'];
export type OwnedItemDetail = Schemas['OwnedItemDetail'];
export type OwnedStatus = OwnedItem['status'];
export type OwnedBadge = OwnedItem['badges'][number];
export type OwnedSource = OwnedItem['source'];
export type OwnedWarning = OwnedItem['warnings'][number];
export type OwnedItemInput = Schemas['OwnedItemInput'];
export type OwnedItemPatch = Schemas['OwnedItemPatch'];
export type OwnedClearField = NonNullable<OwnedItemPatch['clear']>[number];
export type OwnedItemPrefill = Schemas['OwnedItemPrefill'];
export type OwnedItemRef = Schemas['OwnedItemRef'];
export type OwnedValue = Schemas['OwnedValue'];
export type OwnedWarranty = Schemas['OwnedWarranty'];
export type OwnedCoverage = Schemas['OwnedCoverage'];
export type OwnedCoverageKind = OwnedCoverage['kind'];
export type OwnedCoverageInput = Schemas['OwnedCoverageInput'];
export type OwnedCoverageWrite = Schemas['OwnedCoverageWrite'];
export type OwnedDocument = Schemas['OwnedDocument'];
export type OwnedDocumentKind = OwnedDocument['kind'];
export type OwnedDocumentInput = Schemas['OwnedDocumentInput'];
export type OwnedSchedule = Schemas['OwnedSchedule'];
export type OwnedScheduleWrite = Schemas['OwnedScheduleWrite'];
export type OwnedService = Schemas['OwnedService'];
export type OwnedServiceKind = OwnedService['kind'];
export type OwnedServiceInput = Schemas['OwnedServiceInput'];
export type OwnedReadingInput = Schemas['OwnedReadingInput'];
export type OwnedCheckInInput = Schemas['OwnedCheckInInput'];
export type OwnedUsageEntry = Schemas['OwnedUsageEntry'];
export type OwnedUsageSettings = Schemas['OwnedUsageSettings'];
export type OwnedUsageMethod = OwnedUsageSettings['method'];
export type OwnedUsageUnit = NonNullable<OwnedUsageSettings['unit']>;
export type OwnedUsagePeriod = NonNullable<OwnedUsageSettings['estimate_period']>;
export type OwnedClaim = Schemas['OwnedClaim'];
export type OwnedClaimStatus = OwnedClaim['status'];
export type OwnedClaimKind = OwnedClaim['kind'];
export type OwnedClaimInput = Schemas['OwnedClaimInput'];
export type OwnedClaimPatch = Schemas['OwnedClaimPatch'];
export type OwnedReplacementInput = Schemas['OwnedReplacementInput'];
export type OwnedClaimPack = Schemas['OwnedClaimPack'];
export type OwnedClaimPart = OwnedClaimPack['parts'][number];
export type OwnedClaimPackInput = Schemas['OwnedClaimPackInput'];
export type OwnedEndInput = Schemas['OwnedEndInput'];
export type OwnedEndKind = OwnedEndInput['kind'];
export type OwnedDisposal = Schemas['OwnedDisposal'];
export type OwnedEndGift = Schemas['OwnedEndGift'];
/** The Gift Register gift recording an item given away (read for its link). */
export type OwnedGift = Schemas['Gift'];
export type OwnedCostTotal = Schemas['OwnedCostTotal'];
export type OwnedCostPart = Schemas['OwnedCostPart'];
export type OwnedCostPartKind = OwnedCostPart['kind'];
export type OwnedCostPerUse = Schemas['OwnedCostPerUse'];
export type OwnedCurvePoint = Schemas['OwnedCurvePoint'];
export type OwnedTimelineEntry = Schemas['OwnedTimelineEntry'];
export type OwnedTimelineKind = OwnedTimelineEntry['kind'];
export type OwnedCheckItNow = Schemas['OwnedCheckItNow'];
export type OwnedCheckItem = OwnedCheckItNow['items'][number];
export type OwnedLoanLink = Schemas['OwnedLoanLink'];
export type OwnedWishlistLink = Schemas['OwnedWishlistLink'];
export type RegretAnswer = NonNullable<OwnedWishlistLink['regret_answer']>;
export type Inventory = Schemas['Inventory'];
export type InventoryGroup = Schemas['InventoryGroup'];
export type InventoryItem = Schemas['InventoryItem'];
export type InventoryTotal = Schemas['InventoryTotal'];
export type InventoryExport = Schemas['InventoryExport'];
export type InventoryExportInput = Schemas['InventoryExportInput'];
export type InventoryGroupBy = Inventory['group_by'];
export type InventoryValuation = Inventory['valuation'];
export type OwnershipSummary = Schemas['OwnershipSummary'];
export type OwnershipSettings = Schemas['OwnershipSettings'];
export type OwnershipSettingsInput = Schemas['OwnershipSettingsInput'];
export type FileAccess = Schemas['Access'];

type ListQuery = NonNullable<operations['owned-items-list']['parameters']['query']>;
/** A list filter (`''` means `active` to the API; this client always sends a value). */
export type OwnedFilter = Exclude<NonNullable<ListQuery['filter']>, ''>;

/** What the list asks for: a filter plus optional room, category and search. */
export interface OwnedListQuery {
  filter: OwnedFilter;
  room: string;
  categoryId: string;
  q: string;
}

/** One source a new item can start from (`?transaction_id=`, `?receipt_id=`, `?wishlist_item_id=`). */
export type OwnedSourceRef =
  | { kind: 'transaction'; id: string }
  | { kind: 'receipt'; id: string }
  | { kind: 'wishlist'; id: string };
