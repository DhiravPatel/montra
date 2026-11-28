import type { components } from '@/shared/api/schema';

/** Quick Add types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type QuickAddTemplate = Schemas['QuickAddTemplate'];
export type QuickAddTemplateList = Schemas['QuickAddTemplateList'];
export type QuickAddTemplateInput = Schemas['QuickAddTemplateInput'];
export type QuickAddTemplatePatch = Schemas['QuickAddTemplatePatch'];
export type QuickAddFromTransactionInput = Schemas['QuickAddFromTransactionInput'];
export type QuickAddFavourites = Schemas['QuickAddFavourites'];
export type QuickAddSuggestion = Schemas['QuickAddSuggestion'];
export type QuickAddUseInput = Schemas['QuickAddUseInput'];
export type QuickAddUseResult = Schemas['QuickAddUseResult'];
export type QuickAddDismissInput = Schemas['QuickAddDismissInput'];
export type QuickAddProblem = Schemas['QuickAddProblem'];
export type QuickAddProblemCode = QuickAddProblem['code'];
export type QuickAddType = QuickAddTemplate['type'];
export type QuickAddSort = 'pinned' | 'most_used' | 'recent' | 'name';
