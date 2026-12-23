import type { components } from '@/shared/api/schema';

type Schemas = components['schemas'];

export type HisaabItem = Schemas['HisaabItem'];
export type HisaabItemInput = Schemas['HisaabItemInput'];
export type HisaabItemPatch = Schemas['HisaabItemPatch'];
export type HisaabMonth = Schemas['HisaabMonth'];
export type HisaabDay = Schemas['HisaabDay'];
export type HisaabLine = Schemas['HisaabLine'];
export type HisaabEntry = Schemas['HisaabEntry'];
export type HisaabEntryInput = Schemas['HisaabEntryInput'];
export type HisaabDayInput = Schemas['HisaabDayInput'];
export type HisaabCandidate = Schemas['HisaabCandidate'];
export type HisaabKind = HisaabItem['kind'];
export type HisaabRole = HisaabItem['role'];
export type HisaabUnit = NonNullable<HisaabItem['unit']>;
export type DayStatus = HisaabDay['status'];
export type MarkStatus = HisaabDayInput['status'];
export type EntryKind = HisaabEntry['kind'];
export type ListShow = 'current' | 'archived';
