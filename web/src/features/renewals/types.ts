import type { components } from '@/shared/api/schema';

type Schemas = components['schemas'];

export type RenewalDocument = Schemas['RenewalDocument'];
export type RenewalDocumentInput = Schemas['RenewalDocumentInput'];
export type RenewalDocumentPatch = Schemas['RenewalDocumentPatch'];
export type RenewalRenewInput = Schemas['RenewalRenewInput'];
export type DocumentKind = RenewalDocument['kind'];
export type DocumentState = RenewalDocument['state'];
export type RemindDays = RenewalDocument['remind_days_before'];
export type ListShow = 'current' | 'archived';
