import { useQuickAddTemplate } from './api';
import { hasProblem } from './labels';

/** What the full add form starts with when it is opened from a template. */
export interface TemplatePrefill {
  /** The template's name (said above the form). */
  name: string;
  type: 'expense' | 'income' | 'transfer';
  /** Empty when the template's account can no longer be used. */
  accountId: string;
  toAccountId: string;
  /** Exact decimal ("45.50") or empty. */
  amount: string;
  categoryId: string;
  merchant: string;
  paymentMethodId: string;
  tagIds: string[];
  description: string;
  notes: string;
}

export type TemplatePrefillState =
  | { status: 'none' }
  | { status: 'loading' }
  | { status: 'unavailable' }
  | { status: 'ready'; prefill: TemplatePrefill };

/**
 * "Open in the full form" (W4 §3 R2): the template's valid parts only. The
 * API already leaves out a category, merchant, payment method or tag that
 * can no longer be used; an archived account (or a currency change, which
 * makes the amount meaningless) is left for the person to choose again.
 */
export function useTemplatePrefill(templateId: string | null): TemplatePrefillState {
  const query = useQuickAddTemplate(templateId ?? '');
  if (!templateId) return { status: 'none' };
  if (query.isPending) return { status: 'loading' };
  if (query.isError) return { status: 'unavailable' };
  const template = query.data;
  const accountOk = !hasProblem(template, 'account');
  return {
    status: 'ready',
    prefill: {
      name: template.name,
      type: template.type,
      accountId: accountOk ? template.account.id : '',
      toAccountId:
        template.to_account && !hasProblem(template, 'to_account') ? template.to_account.id : '',
      amount: accountOk && template.amount ? template.amount.amount : '',
      categoryId: template.category?.id ?? '',
      merchant: template.merchant?.name ?? '',
      paymentMethodId: template.payment_method?.id ?? '',
      tagIds: template.tags.map((tag) => tag.id),
      description: template.description ?? '',
      notes: template.notes ?? '',
    },
  };
}
