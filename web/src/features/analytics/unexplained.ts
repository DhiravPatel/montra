import type { Money } from '@/shared/api/types';
import { amountSign } from '@/shared/formatting/money';

/**
 * True when the API reported unexplained cash from cash counts that is not
 * zero (missing cash positive, extra cash negative). It is shown as its own
 * line, never as spending, net cash flow or a category.
 */
export function hasUnexplainedCash(money: Money | undefined): money is Money {
  return money !== undefined && amountSign(money.amount) !== 0;
}
