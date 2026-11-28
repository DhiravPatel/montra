import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { makeRecap, PRIVATE_TEXT } from '@/tests/yearInReviewFixtures';
import { figureLabel, figureName, ruleText, visibleSections } from './labels';
import { cardLines, shareCardText } from './shareCard';
import type { RecapFigure, YearReviewExplanation } from './types';

const en = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

const explanation = (figure: RecapFigure): YearReviewExplanation => ({
  figure,
  section: 'money',
  rule: `Server English rule for ${figure}.`,
  source: '/analytics/cash-flow',
});

describe('Year in Review labels', () => {
  it('names and explains every figure in English and Hindi, never with the server’s English', () => {
    for (const figure of Object.keys(figureName) as RecapFigure[]) {
      const english = ruleText(explanation(figure), en);
      const hindi = ruleText(explanation(figure), hi);
      expect(english, figure).not.toBe(explanation(figure).rule);
      expect(hindi, figure).not.toBe(explanation(figure).rule);
      expect(hindi, figure).not.toBe(english);
      expect(hindi, figure).toMatch(/[ऀ-ॿ]/);
      expect(figureLabel(figure, hi), figure).not.toBe(figureLabel(figure, en));
    }
  });

  it('keeps only the listed sections that carry data, in the server’s order', () => {
    expect(
      visibleSections(
        makeRecap({
          sections: ['goals', 'money', 'net_worth', 'groups'],
          groups: { expenses_split: 0, settle_ups: 0 },
        }),
      ),
    ).toEqual(['goals', 'money']);
  });

  it('writes the Hindi share card with counts and percentages only', () => {
    const card = shareCardText(
      makeRecap(),
      '2025',
      { showAmounts: false },
      hi,
      'hi-IN',
      (money) => `${money.currency} ${money.amount}`,
    );
    const lines = cardLines(card);
    expect(lines[0]).toBe('Montra के साथ मेरा 2025');
    expect(lines).toContain('41 दिन बिना ख़र्च');
    for (const line of lines) {
      for (const secret of PRIVATE_TEXT) expect(line).not.toContain(secret);
    }
  });
});
