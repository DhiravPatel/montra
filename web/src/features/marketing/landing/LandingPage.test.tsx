import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import en from '@/shared/i18n/locales/en/landing';
import hi from '@/shared/i18n/locales/hi/landing';
import { readPreference, writePreference } from '@/shared/utils/preferences';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  bill,
  cabSplit,
  dinnerSplit,
  foodBudget,
  monthRows,
  monthTotal,
  overlapInsight,
  quickEntry,
  receiptExample,
  tripGoal,
} from './figures';

/** Integer paisa of a "₹1,23,456.78"-style constant (test-only arithmetic). */
function paise(amount: string): number {
  const digits = amount.replace(/[^\d.]/g, '');
  const [rupees = '0', fraction = '00'] = digits.split('.');
  return Number(rupees) * 100 + Number(fraction.padEnd(2, '0'));
}

describe('landing page', () => {
  it('has one h1, landmarks for every chapter, and the real sign-up and sign-in routes', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);

    const main = screen.getByRole('main');
    for (const id of [
      'track',
      'budgets',
      'plan',
      'goals',
      'groups',
      'insights',
      'privacy',
      'faq',
    ]) {
      expect(main.querySelector(`#${id}`), id).not.toBeNull();
    }
    // The top bar is only the logo (home) and the theme toggle; no public header on this route.
    expect(screen.queryByRole('banner')).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Site' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Montra.*\(home\)/ })).toHaveAttribute('href', '/');

    const signUp = screen.getAllByRole('link', { name: /Create your free account/ });
    expect(signUp.length).toBeGreaterThanOrEqual(2);
    for (const link of signUp) expect(link).toHaveAttribute('href', '/sign-up');
    expect(screen.getAllByRole('link', { name: 'Sign in' })[0]).toHaveAttribute('href', '/sign-in');
  });

  it('is honest: no testimonials, ratings, store badges or claims of bank linking and AI', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const text = screen.getByRole('main').textContent;
    expect(text).not.toMatch(/trusted by|testimonial|★|App Store|Google Play|download the app/i);
    expect(text).not.toMatch(/\d+[,.]?\d*\s*(k|\+)?\s*(users|customers|downloads)/i);
    expect(text).not.toMatch(/₹\s?0(?!\d)|per month|\/month|pricing/i);
    expect(text).toMatch(/Not yet\. You add transactions by hand/);
    expect(text).toMatch(/Not in this version/);
    expect(text).toMatch(/Bank linking is not available yet/);
    // Every demo is labelled as an example.
    expect(screen.getAllByText('Example figures, not real data.').length).toBeGreaterThanOrEqual(8);
    expect(
      screen.getByText('Screens from the Android app, with example figures, not real data.'),
    ).toBeInTheDocument();
  });

  it('keeps decorative demos out of the accessibility tree but describes them in text', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const demos = document.querySelectorAll('.ld-demo, .ld-split-visual, .ld-sat');
    expect(demos.length).toBeGreaterThanOrEqual(12);
    for (const demo of demos) {
      expect(demo.closest('[aria-hidden="true"]'), demo.className).not.toBeNull();
      expect(demo.querySelector('a, button, input, [tabindex]')).toBeNull();
    }
    expect(screen.getByText(/a ₹1,000\.00 cab for three splits into/)).toBeInTheDocument();
    expect(screen.getByText(/Four shares: Riya ₹1,200\.26/)).toBeInTheDocument();
    expect(screen.getByText(/five expenses tally up to ₹5,874\.84/)).toBeInTheDocument();
  });

  it('reveals FAQ answers with the pointer and the keyboard', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const bank = screen.getByRole('button', { name: /Does Montra connect to my bank\?/ });
    expect(bank).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText(/Not yet\. You add transactions by hand/)).not.toBeVisible();

    await user.click(bank);
    expect(bank).toHaveAttribute('aria-expanded', 'true');
    const answer = document.getElementById(bank.getAttribute('aria-controls') ?? '');
    expect(answer).not.toBeNull();
    expect(within(answer!).getByText(/Not yet\. You add transactions by hand/)).toBeVisible();

    const ai = screen.getByRole('button', { name: /Is there an AI assistant\?/ });
    ai.focus();
    await user.keyboard('{Enter}');
    expect(ai).toHaveAttribute('aria-expanded', 'true');
    await user.keyboard(' ');
    expect(ai).toHaveAttribute('aria-expanded', 'false');
  });

  it('lets the ticker be paused and resumed', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const ticker = screen.getByRole('region', { name: 'Montra in a few words' });
    const pause = within(ticker).getByRole('button', { name: 'Pause ticker' });
    await user.click(pause);
    expect(ticker).toHaveAttribute('data-paused', 'true');
    expect(within(ticker).getByRole('button', { name: 'Play ticker' })).toBeInTheDocument();
    await user.click(within(ticker).getByRole('button', { name: 'Play ticker' }));
    expect(ticker).not.toHaveAttribute('data-paused');
  });

  it('switches the whole page to Hindi with the visible language toggle', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const toggle = screen.getByRole('group', { name: 'Language' });
    const hindi = within(toggle).getByRole('button', { name: 'हिन्दी' });
    expect(within(toggle).getByRole('button', { name: 'English' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    await user.click(hindi);
    await waitFor(() => {
      expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('पैसा समझो।');
    });
    expect(hindi).toHaveAttribute('aria-pressed', 'true');
    expect(document.documentElement.lang).toBe('hi');
    expect(
      screen.getByRole('button', { name: /क्या Montra मेरे बैंक से जुड़ता है\?/ }),
    ).toBeVisible();
  });

  it('switches the theme with the visible toggle and remembers it on the device', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    // No choice yet: follows the system (light in jsdom), so it offers dark.
    const toggle = screen.getByRole('button', { name: 'Switch to dark theme' });
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    expect(document.documentElement).not.toHaveAttribute('data-theme');

    await user.click(toggle);
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark');
    expect(readPreference('theme')).toBe('dark');
    expect(screen.getByRole('button', { name: 'Switch to light theme' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );

    await user.click(screen.getByRole('button', { name: 'Switch to light theme' }));
    expect(document.documentElement).toHaveAttribute('data-theme', 'light');
    expect(readPreference('theme')).toBe('light');
    expect(screen.getByRole('button', { name: 'Switch to dark theme' })).toBeInTheDocument();
    writePreference('theme', null);
  });

  it('is the only place with theme and language controls; other public pages keep the header menu', async () => {
    const { unmount } = renderRoute('/');
    await findPageHeading(/Know your money/);
    expect(screen.queryByRole('button', { name: 'Display and language' })).not.toBeInTheDocument();
    expect(screen.getAllByRole('group', { name: 'Language' })).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: /Switch to (dark|light) theme/ })).toHaveLength(1);
    // The language toggle lives in the closing band, next to the footer links.
    expect(
      screen.getByRole('navigation', { name: 'Learn more' }).querySelector('[role="group"]'),
    ).not.toBeNull();
    unmount();

    renderRoute('/privacy');
    await findPageHeading(/Privacy/);
    expect(screen.getByRole('button', { name: 'Display and language' })).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Language' })).not.toBeInTheDocument();
  });

  it('shows real app screens in phone frames: described, lazy, sized, theme- and language-aware', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const screens = screen.getAllByRole('img', { name: /screen/ });
    // One per chapter plus the pinned phone's visible screen; the hero's
    // composition is decorative (aria-hidden) and described in text.
    expect(screens.length).toBeGreaterThanOrEqual(9);
    const hero = document.querySelector<HTMLImageElement>('.ld-hero img[data-screen="home"]')!;
    expect(hero.closest('[aria-hidden="true"]')).not.toBeNull();
    expect(
      screen.getByText(
        /A phone shows the app’s Home, Budget, Balances and Insight screens in turn/,
      ),
    ).toBeInTheDocument();
    for (const image of screens) {
      expect(image).toHaveAttribute('width', '390');
      expect(image).toHaveAttribute('height', '870');
      expect(image).toHaveAttribute('decoding', 'async');
      expect(image.getAttribute('src')).toMatch(
        /^\/landing\/app\/[a-z-]+-(light|dark)(-hi)?\.png$/,
      );
    }
    expect(hero).toHaveAttribute('loading', 'eager');
    expect(hero).toHaveAttribute('src', '/landing/app/home-light.png');
    expect(screens.every((image) => image.getAttribute('loading') === 'lazy')).toBe(true);
    // The hero cycles through four screens; one is visible at a time, with a pause control.
    expect(document.querySelectorAll('.ld-hero .ld-phone-img')).toHaveLength(4);
    expect(document.querySelectorAll('.ld-hero .ld-phone-img[data-active]')).toHaveLength(1);
    const pause = screen.getByRole('button', { name: 'Pause app screens' });
    await user.click(pause);
    expect(screen.getByRole('button', { name: 'Play app screens' })).toBeInTheDocument();
    expect(
      screen.getAllByText('Screens from the Android app, with example data.').length,
    ).toBeGreaterThanOrEqual(2);
    // Inactive screens in the pinned stack are hidden from assistive technology.
    for (const image of document.querySelectorAll('.ld-phone-img:not([data-active])')) {
      expect(image).toHaveAttribute('aria-hidden', 'true');
    }

    await user.click(screen.getByRole('button', { name: 'Switch to dark theme' }));
    expect(hero).toHaveAttribute('src', '/landing/app/home-dark.png');
    await user.click(screen.getByRole('button', { name: 'Switch to light theme' }));
    writePreference('theme', null);

    await user.click(screen.getByRole('group', { name: 'Language' }).querySelector('[lang="hi"]')!);
    await waitFor(() => {
      expect(hero).toHaveAttribute('src', '/landing/app/home-light-hi.png');
    });
    // Only Home has a Hindi capture; the others stay English.
    expect(screens[0]!.getAttribute('src')).not.toContain('-hi');
  });

  it('tells the receipt split honestly: described steps, exact figures, a decorative visual', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    const split = screen.getByRole('region', { name: 'One bill, four shares, all settled' });
    expect(split.querySelector('.ld-split-visual')).toHaveAttribute('aria-hidden', 'true');
    expect(split.querySelector('.ld-split-heads')).toHaveAttribute('aria-hidden', 'true');
    expect(split.querySelectorAll('.ld-strip')).toHaveLength(4);
    expect(split.querySelectorAll('.ld-split-stamp')).toHaveLength(4);
    // The three steps and every figure are the screen-reader equivalent, not on screen.
    const steps = split.querySelector('ol')!;
    expect(steps).toHaveClass('sr-only');
    expect([...steps.querySelectorAll('li')].map((step) => step.textContent)).toEqual([
      expect.stringContaining('₹104.37 CGST, ₹104.37 SGST'),
      expect.stringContaining('Kabir ₹1,200.25'),
      expect.stringContaining('Montra never moves money'),
    ]);
    expect(within(split).getByText('Example figures, not real data.')).toBeVisible();
    expect(split.textContent).not.toMatch(/paid (via|with|through) Montra/i);

    // No "show why" buttons: every proof is readable as text.
    expect(screen.queryByRole('button', { name: 'Show why' })).not.toBeInTheDocument();
    const privacy = screen.getByRole('region', { name: /Private by default/ });
    expect(within(privacy).getAllByRole('heading', { level: 3 })).toHaveLength(6);
    expect(within(privacy).getByText(/row-level security/)).toBeVisible();
    expect(privacy.querySelector('svg.ld-flow')).toHaveAttribute('aria-hidden', 'true');
  });

  it('shows typing dots before an answer, except under reduced motion', async () => {
    const user = userEvent.setup();
    const { unmount } = renderRoute('/');
    await findPageHeading(/Know your money/);
    await user.click(screen.getByRole('button', { name: /Is it really free\?/ }));
    expect(document.querySelector('.ld-typing')).not.toBeNull();
    // The answer is in the document meanwhile (visually hidden), then the dots go.
    expect(screen.getByText(/Every feature is available to everyone/)).toBeInTheDocument();
    await waitFor(() => {
      expect(document.querySelector('.ld-typing')).toBeNull();
    });
    expect(screen.getByText(/Every feature is available to everyone/)).toBeVisible();
    unmount();

    document.documentElement.setAttribute('data-motion', 'reduce');
    try {
      renderRoute('/');
      await findPageHeading(/Know your money/);
      await user.click(screen.getByRole('button', { name: /Is it really free\?/ }));
      expect(document.querySelector('.ld-typing')).toBeNull();
      expect(screen.getByText(/Every feature is available to everyone/)).toBeVisible();
    } finally {
      document.documentElement.removeAttribute('data-motion');
    }
  });

  it('marks stages in view once the observer fires (or immediately without one)', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    // jsdom has no IntersectionObserver: every stage is shown at once.
    const stages = document.querySelectorAll('.ld-stage');
    expect(stages.length).toBeGreaterThan(10);
    for (const stage of stages) expect(stage).toHaveAttribute('data-inview');
  });
});

describe('landing example figures', () => {
  it('are exact: shares add up to their bills and running totals to the month', () => {
    const sum = (values: readonly number[]) => values.reduce((a, b) => a + b, 0);
    expect(sum(dinnerSplit.shares.map((s) => s.amountPaise))).toBe(dinnerSplit.totalPaise);
    expect(sum(cabSplit.shares.map((s) => s.amountPaise))).toBe(cabSplit.totalPaise);
    expect(sum(monthRows.map((r) => r.amountPaise))).toBe(monthTotal.amountPaise);
    let running = 0;
    for (const row of monthRows) {
      running += row.amountPaise;
      expect(paise(row.runningTotal)).toBe(running);
      expect(paise(row.amount)).toBe(row.amountPaise);
    }
    expect(paise(monthTotal.amount)).toBe(monthTotal.amountPaise);
    for (const share of [...dinnerSplit.shares, ...cabSplit.shares]) {
      expect(paise(share.amount)).toBe(share.amountPaise);
    }
  });

  it('add up on the restaurant bill: items + GST + service = total, four shares = total', () => {
    const items = bill.lines.reduce((sum, line) => sum + line.amountPaise, 0);
    expect(items).toBe(bill.subtotalPaise);
    expect(Math.round((bill.subtotalPaise * bill.gstRateBp) / 10_000)).toBe(bill.gstPaise);
    expect(bill.cgstPaise + bill.sgstPaise).toBe(bill.gstPaise);
    expect(bill.cgstPaise).toBe(bill.sgstPaise);
    for (const line of bill.lines) expect(line.qty * line.ratePaise).toBe(line.amountPaise);
    expect(Math.round((bill.subtotalPaise * bill.serviceRateBp) / 10_000)).toBe(bill.servicePaise);
    expect(bill.subtotalPaise + bill.gstPaise + bill.servicePaise).toBe(bill.totalPaise);
    expect(bill.shares.reduce((sum, share) => sum + share.amountPaise, 0)).toBe(bill.totalPaise);
    const [a, b, c, d] = bill.shares.map((share) => share.amountPaise);
    expect(Math.max(a!, b!, c!, d!) - Math.min(a!, b!, c!, d!)).toBe(1);
    for (const line of bill.lines) {
      expect(paise(line.amount)).toBe(line.amountPaise);
      expect(paise(line.rate)).toBe(line.ratePaise);
    }
    expect(paise(bill.cgst)).toBe(bill.cgstPaise);
    expect(paise(bill.sgst)).toBe(bill.sgstPaise);
    for (const share of bill.shares) expect(paise(share.amount)).toBe(share.amountPaise);
    expect(paise(bill.total)).toBe(bill.totalPaise);
    expect(paise(bill.totalLabel)).toBe(bill.totalPaise);
    expect(paise(bill.subtotal)).toBe(bill.subtotalPaise);
    expect(paise(bill.service)).toBe(bill.servicePaise);
  });

  it('are consistent with their percentages and horizons', () => {
    expect(foodBudget.limitPaise - foodBudget.spentPaise).toBe(foodBudget.remainingPaise);
    expect(Math.round((foodBudget.spentPaise / foodBudget.limitPaise) * 10_000)).toBe(
      foodBudget.percentBp,
    );
    expect(Math.round((14 / 30) * 10_000)).toBe(foodBudget.expectedBp);
    expect((foodBudget.alertSpentPaise * 100) / foodBudget.limitPaise).toBe(
      foodBudget.alertThreshold,
    );
    expect(Math.round((tripGoal.savedPaise / tripGoal.targetPaise) * 10_000)).toBe(
      tripGoal.percentBp,
    );
    for (const horizon of overlapInsight.horizons) {
      expect(horizon.amountPaise).toBe(overlapInsight.cancelPaise * horizon.months);
      expect(paise(horizon.amount)).toBe(horizon.amountPaise);
    }
    expect(quickEntry.balanceBeforePaise - quickEntry.amountPaise).toBe(
      quickEntry.balanceAfterPaise,
    );
    const lines = receiptExample.lines.reduce((a, line) => a + line.amountPaise, 0);
    expect(lines).toBe(receiptExample.totalPaise);
  });

  it('are translated completely, with the same amounts in both languages', () => {
    const missing = Object.keys(en).filter((key) => !(key in hi));
    expect(missing).toEqual([]);
    const amounts = (text: string) => text.match(/₹[\d,]+\.\d{2}/g) ?? [];
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(amounts(hi[key] as string).sort(), key).toEqual(amounts(en[key]).sort());
    }
  });
});
