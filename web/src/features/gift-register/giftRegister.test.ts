import { describe, expect, it } from 'vitest';
import enBudgets from '@/shared/i18n/locales/en/budgets';
import en from '@/shared/i18n/locales/en/gifts';
import hiBudgets from '@/shared/i18n/locales/hi/budgets';
import hi from '@/shared/i18n/locales/hi/gifts';
import { makeSuggestion } from '@/tests/giftRegisterFixtures';
import { readAmount } from './amount';
import { addedByText, eventIcon, noSuggestionText, stepText } from './labels';
import type { MessageKey, TranslateParams } from '@/shared/i18n/types';

const messages: Readonly<Record<string, unknown>> = en;

/** A tiny English translator over the gifts catalog (plural: `other`). */
function t(key: MessageKey, params: TranslateParams = {}): string {
  const raw = messages[key];
  const text =
    typeof raw === 'string' ? raw : ((raw as { other: string } | undefined)?.other ?? key);
  return text.replace(/\{(\w+)\}/g, (_, name: string) => String(params[name] ?? ''));
}

const FORBIDDEN = /\b(owe|due|debt)\b/i;

/** Hindi words for a debt or money owed: reciprocity is a record, never a debt. */
const HINDI_DEBT_WORDS = ['बकाया', 'कर्ज़', 'कर्ज', 'ऋण', 'देय', 'देनदारी'];

function hindiDebtWord(text: string): string | undefined {
  // NFD: a nukta letter (ज़) matches whether it was typed precomposed or not.
  const plain = text.normalize('NFD');
  return HINDI_DEBT_WORDS.find((word) => plain.includes(word.normalize('NFD')));
}

function texts(catalog: Readonly<Record<string, unknown>>, prefix: string): [string, string][] {
  return Object.entries(catalog)
    .filter(([key]) => key.startsWith(prefix))
    .map(([key, value]) => [key, typeof value === 'string' ? value : JSON.stringify(value)]);
}

describe('gift register wording', () => {
  it('never uses the words owe, due or debt anywhere in the English catalog', () => {
    for (const [key, value] of Object.entries(messages)) {
      const text = typeof value === 'string' ? value : JSON.stringify(value);
      expect(FORBIDDEN.test(text), `${key}: ${text}`).toBe(false);
    }
    expect(messages['gifts.reciprocity.notice']).toBe('This is a record, not money owed.');
  });

  it('never uses a debt word in any Hindi gift register string', () => {
    const hindi: Readonly<Record<string, unknown>> = hi;
    const all = [...texts(hindi, 'gifts.'), ...texts(hiBudgets, 'budgets.alerts.giftSeason')];
    expect(all.length).toBeGreaterThan(300);
    for (const [key, text] of all) {
      expect(hindiDebtWord(text), `${key}: ${text}`).toBeUndefined();
    }
    // The mobile app's wording: only a record, no money to repay.
    expect(hindi['gifts.reciprocity.notice']).toBe(
      'यह सिर्फ़ एक रिकॉर्ड है, चुकाने के लिए कोई पैसा नहीं।',
    );
    // The check itself catches a debt word in either spelling of ज़.
    expect(hindiDebtWord('यह बकाया पैसा है')).toBe('बकाया');
    expect(hindiDebtWord('कर\u094d\u095b')).toBeDefined();
  });

  it('keeps the season budget alerts free of owe, due and debt too', () => {
    for (const [key, text] of texts(enBudgets, 'budgets.alerts.giftSeason')) {
      expect(FORBIDDEN.test(text), `${key}: ${text}`).toBe(false);
    }
  });

  it('translates every gift register string into Hindi', () => {
    const hindi: Readonly<Record<string, unknown>> = hi;
    expect(Object.keys(messages).filter((key) => !(key in hindi))).toEqual([]);
  });

  it('explains every suggestion step (Why this number)', () => {
    const money = (m: { amount: string; currency: string }) => `₹${m.amount}`;
    const lines = makeSuggestion().steps.map((s) => stepText(s, t, money, (d) => d, 'INR'));
    expect(lines).toEqual([
      'They last gave ₹2101.00 at Our wedding (2021-02-14).',
      '+ 10 % = ₹2311.10',
      'Shagun rounding: ₹2311.10 to the nearest ₹100.00, plus 1 = ₹2301.00',
      'Suggested: ₹2301.00',
    ]);
    for (const line of lines) expect(FORBIDDEN.test(line)).toBe(false);
  });

  it('says why there is no suggestion', () => {
    expect(
      noSuggestionText(makeSuggestion({ available: false, reason_code: 'suggestions_off' }), t),
    ).toBe('Suggestions are off for this event.');
    expect(
      noSuggestionText(
        makeSuggestion({ available: false, reason_code: 'no_history_no_relation' }),
        t,
      ),
    ).toMatch(/^No suggestion/);
  });

  it('labels who added an entry, including a former editor', () => {
    expect(addedByText({ kind: 'you' }, t)).toBe('Added by you');
    expect(addedByText({ kind: 'co_editor', display_name: 'Ravi' }, t)).toBe('Added by Ravi');
    expect(addedByText({ kind: 'former_editor' }, t)).toBe('Added by a former editor');
  });

  it('keeps condolence events quiet (no gift icon)', () => {
    expect(eventIcon('condolence')).toBe('calendar');
    expect(eventIcon('wedding')).toBe('gift');
  });

  it('reads amounts exactly, never as floats', () => {
    expect(readAmount('1,101', 'en-IN', 'INR', 2, t)).toEqual({ ok: true, value: '1101.00' });
    expect(readAmount('0.1', 'en-IN', 'INR', 2, t)).toEqual({ ok: true, value: '0.10' });
    expect(readAmount('abc', 'en-IN', 'INR', 2, t).ok).toBe(false);
  });
});
