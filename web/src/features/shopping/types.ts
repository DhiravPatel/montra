import type { components } from '@/shared/api/schema';

/** Shopping Lists types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type ShoppingList = Schemas['ShoppingList'];
export type ShoppingListDetail = Schemas['ShoppingListDetail'];
export type ShoppingListInput = Schemas['ShoppingListInput'];
export type ShoppingListPatch = Schemas['ShoppingListPatch'];
export type ShoppingItem = Schemas['ShoppingItem'];
export type ShoppingItemInput = Schemas['ShoppingItemInput'];
export type ShoppingItemPatch = Schemas['ShoppingItemPatch'];
export type ShoppingTotals = Schemas['ShoppingTotals'];
export type ShoppingTickResult = Schemas['ShoppingTickResult'];
export type ShoppingFinishInput = Schemas['ShoppingFinishInput'];
export type ShoppingSuggestions = Schemas['ShoppingSuggestions'];
export type ShoppingPerson = Schemas['ShoppingPerson'];
export type ShoppingMember = Schemas['ShoppingMember'];
export type ShoppingEstimate = Schemas['ShoppingEstimate'];
export type ShoppingBudgetLeft = Schemas['ShoppingBudgetLeft'];
export type ShoppingStatus = ShoppingList['status'];
export type ShoppingUnit = NonNullable<ShoppingItem['unit']>;
export type NoEstimateReason = NonNullable<ShoppingItem['no_estimate_reason']>;
export type ShoppingBudget = Schemas['BudgetDTO'];

export type ListFilter = 'active' | 'done' | 'archived';
export type StatusAction = 'start' | 'reopen' | 'archive' | 'restore';

export const UNITS: readonly ShoppingUnit[] = [
  'piece',
  'pack',
  'kg',
  'g',
  'L',
  'ml',
  'km',
  'hour',
  'visit',
  'month',
];
