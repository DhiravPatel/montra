import type { LoanExplanation } from './types';

/** The explanation of one figure, when the response carries it. */
export function findExplanation(
  explanations: readonly LoanExplanation[] | undefined,
  figure: LoanExplanation['figure'],
): LoanExplanation | undefined {
  return explanations?.find((item) => item.figure === figure);
}
