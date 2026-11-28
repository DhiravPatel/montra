import type { IconName } from '@/shared/components/Icon';
import { paths, withQuery } from '@/shared/config/paths';
import type { MessageKey } from '@/shared/i18n/types';
import type { QuickAddProblem, QuickAddProblemCode, QuickAddTemplate, QuickAddType } from './types';

export const typeIcon: Readonly<Record<QuickAddType, IconName>> = {
  expense: 'trending-down',
  income: 'trending-up',
  transfer: 'arrow-left-right',
};

export const typeLabel: Readonly<Record<QuickAddType, MessageKey>> = {
  expense: 'quickAdd.type.expense',
  income: 'quickAdd.type.income',
  transfer: 'quickAdd.type.transfer',
};

const problemLabel: Readonly<Record<QuickAddProblemCode, MessageKey>> = {
  account_inactive: 'quickAdd.problem.account_inactive',
  currency_changed: 'quickAdd.problem.currency_changed',
  category_unavailable: 'quickAdd.problem.category_unavailable',
  category_mismatch: 'quickAdd.problem.category_mismatch',
  merchant_unavailable: 'quickAdd.problem.merchant_unavailable',
  payment_method_unavailable: 'quickAdd.problem.payment_method_unavailable',
  tag_unavailable: 'quickAdd.problem.tag_unavailable',
};

/** The words for one reference a template can no longer use. */
export function problemKey(problem: QuickAddProblem): MessageKey {
  if (problem.field === 'to_account' && problem.code === 'account_inactive') {
    return 'quickAdd.problem.to_account_inactive';
  }
  return problemLabel[problem.code];
}

export function hasProblem(template: QuickAddTemplate, field: QuickAddProblem['field']): boolean {
  return template.problems.some((problem) => problem.field === field);
}

/**
 * The full add form prefilled from a template (`?template=<id>`): the form
 * page reads the template and keeps only its valid parts.
 */
export function fullFormPath(template: Pick<QuickAddTemplate, 'id' | 'type'>): string {
  if (template.type === 'transfer') return withQuery(paths.transferNew, { template: template.id });
  return withQuery(paths.transactionNew, { type: template.type, template: template.id });
}

/** The manage page with one template's edit dialog open. */
export function editTemplatePath(id: string): string {
  return withQuery(paths.quickAdd, { edit: id });
}
