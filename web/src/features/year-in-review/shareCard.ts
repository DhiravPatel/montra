import type { Money } from '@/shared/api/types';
import { formatBasisPoints } from '@/shared/formatting/dates';
import type { Translate } from '@/shared/i18n/types';
import { visibleSections } from './labels';
import type { YearReviewRecap } from './types';

export interface ShareCardText {
  heading: string;
  /** "So far" while the period is running, else null. */
  status: string | null;
  lines: string[];
  footer: string;
}

/** Every line drawn on the card, in drawing order (its text equivalent). */
export function cardLines(card: ShareCardText): string[] {
  return [card.heading, ...(card.status ? [card.status] : []), ...card.lines, card.footer];
}

/**
 * What the share card says (WAVE3 §8.3). By default only counts and
 * percentages: no amounts, no currencies, no merchant, category or person
 * names. Amounts (money in and money out, each currency on its own line,
 * never added together) appear only when the person turns them on for
 * this card. Sections the recap hides are never mentioned.
 */
export function shareCardText(
  recap: YearReviewRecap,
  period: string,
  options: { showAmounts: boolean },
  t: Translate,
  locale: string,
  money: (value: Pick<Money, 'amount' | 'currency'>) => string,
): ShareCardText {
  const shown = new Set(visibleSections(recap));
  const lines: string[] = [];
  if (shown.has('money')) {
    const saved = recap.money.find((row) => (row.savings_rate_bp ?? 0) > 0);
    if (saved?.savings_rate_bp !== undefined) {
      lines.push(
        t('yearInReview.card.saved', { share: formatBasisPoints(saved.savings_rate_bp, locale) }),
      );
    }
  }
  const noSpend = shown.has('no_spend') ? recap.no_spend : undefined;
  if (noSpend && noSpend.days > 0) {
    lines.push(t('yearInReview.card.noSpend', { count: noSpend.days }));
  }
  if (noSpend && noSpend.longest_streak > 0) {
    lines.push(t('yearInReview.card.streak', { count: noSpend.longest_streak }));
  }
  const goals = shown.has('goals') ? recap.goals : undefined;
  if (goals && goals.count > 0) lines.push(t('yearInReview.card.goals', { count: goals.count }));
  const subscriptions = shown.has('subscriptions') ? recap.subscriptions : undefined;
  if (subscriptions && subscriptions.cancelled > 0) {
    lines.push(t('yearInReview.card.cancelled', { count: subscriptions.cancelled }));
  }
  const kept = shown.has('think_twice') ? recap.think_twice : undefined;
  if (kept && kept.items > 0) lines.push(t('yearInReview.card.skipped', { count: kept.items }));
  const groups = shown.has('groups') ? recap.groups : undefined;
  if (groups && groups.expenses_split > 0) {
    lines.push(t('yearInReview.card.groupExpenses', { count: groups.expenses_split }));
  }
  if (groups && groups.settle_ups > 0) {
    lines.push(t('yearInReview.card.settleUps', { count: groups.settle_ups }));
  }
  if (lines.length === 0 && shown.has('money')) {
    // A count of records, never of money: transactions in every currency.
    const count = recap.money.reduce((sum, row) => sum + row.transaction_count, 0);
    if (count > 0) lines.push(t('yearInReview.card.transactions', { count }));
  }
  if (options.showAmounts && shown.has('money')) {
    for (const row of recap.money) {
      if (row.money_in.amount_minor !== 0) {
        lines.push(t('yearInReview.card.moneyIn', { amount: money(row.money_in) }));
      }
      if (row.money_out.amount_minor !== 0) {
        lines.push(t('yearInReview.card.moneyOut', { amount: money(row.money_out) }));
      }
    }
  }
  return {
    heading: t('yearInReview.card.heading', { period }),
    status: recap.period.complete ? null : t('yearInReview.card.soFar'),
    lines,
    footer: t('yearInReview.card.footer'),
  };
}

export const CARD_WIDTH = 1080;
export const CARD_HEIGHT = 1350;

/** Fixed, high-contrast colours: the image looks the same in every theme. */
const COLORS = {
  background: '#10213f',
  band: '#1d3b6e',
  heading: '#ffffff',
  status: '#ffd78a',
  line: '#eef3ff',
  bullet: '#7fd3ff',
  footer: '#c9d6f2',
};

const FONT =
  'system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans", "Noto Sans Devanagari", sans-serif';

/** Splits text into lines that fit `width` (by words; a single long word is kept whole). */
function wrap(ctx: CanvasRenderingContext2D, text: string, width: number): string[] {
  const words = text.split(/\s+/).filter(Boolean);
  const out: string[] = [];
  let current = '';
  for (const word of words) {
    const next = current ? `${current} ${word}` : word;
    if (current && ctx.measureText(next).width > width) {
      out.push(current);
      current = word;
    } else {
      current = next;
    }
  }
  if (current) out.push(current);
  return out;
}

function context2d(canvas: HTMLCanvasElement): CanvasRenderingContext2D | null {
  try {
    return canvas.getContext('2d');
  } catch {
    return null;
  }
}

/**
 * Draws the card on the device (nothing is fetched or uploaded: system
 * fonts, no images). Every line of `card` is drawn: the card grows taller
 * rather than drop one. Returns false when this browser cannot draw.
 */
export function drawShareCard(canvas: HTMLCanvasElement, card: ShareCardText): boolean {
  const ctx = context2d(canvas);
  if (!ctx) return false;
  const margin = 96;
  const width = CARD_WIDTH - margin * 2;
  const lineHeight = 60;
  const fonts = {
    heading: `700 72px ${FONT}`,
    status: `600 40px ${FONT}`,
    line: `500 46px ${FONT}`,
    footer: `500 34px ${FONT}`,
  };

  // Lay out first (wrapping needs the fonts), then size the canvas to fit.
  ctx.font = fonts.heading;
  const heading = wrap(ctx, card.heading, width);
  ctx.font = fonts.line;
  const lines = card.lines.map((line) => wrap(ctx, line, width - 56));
  const top = 120 + heading.length * 88 + (card.status ? 64 : 0) + 48;
  const body = lines.reduce((sum, parts) => sum + parts.length * lineHeight + 24, 0);
  canvas.width = CARD_WIDTH;
  canvas.height = Math.max(CARD_HEIGHT, top + body + 200);

  ctx.fillStyle = COLORS.background;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.fillStyle = COLORS.band;
  ctx.fillRect(0, 0, canvas.width, 24);
  ctx.textBaseline = 'top';
  ctx.textAlign = 'start';

  let y = 120;
  ctx.font = fonts.heading;
  ctx.fillStyle = COLORS.heading;
  for (const part of heading) {
    ctx.fillText(part, margin, y);
    y += 88;
  }
  if (card.status) {
    ctx.font = fonts.status;
    ctx.fillStyle = COLORS.status;
    ctx.fillText(card.status, margin, y + 8);
    y += 64;
  }
  y += 48;
  ctx.font = fonts.line;
  for (const parts of lines) {
    ctx.fillStyle = COLORS.bullet;
    ctx.fillRect(margin, y + 18, 20, 20);
    ctx.fillStyle = COLORS.line;
    for (const part of parts) {
      ctx.fillText(part, margin + 56, y);
      y += lineHeight;
    }
    y += 24;
  }
  ctx.font = fonts.footer;
  ctx.fillStyle = COLORS.footer;
  ctx.fillText(card.footer, margin, canvas.height - 120);
  return true;
}
