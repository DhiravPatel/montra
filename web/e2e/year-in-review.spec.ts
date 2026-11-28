import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading } from './support/session';

/**
 * Year in Review (WAVE3 §8) against the local Go API, through the UI. A
 * year of 2025 money is recorded through the API (income and expenses in
 * several categories and merchants, with days without spending): the
 * calendar year 2026 is not open yet (it opens on 1 December), so the
 * journey opens 2025. It steps through the story with Next and the arrow
 * keys, opens the summary and a "How we counted", and makes the share
 * card on the device: its text shows no amounts by default, and making it
 * sends no request at all. Nothing touches the database.
 * Run with: E2E_PORT=5214 PW_CHANNEL=chrome pnpm exec playwright test e2e/year-in-review.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

interface Recap {
  sections: string[];
  money: { currency: string; money_in: { amount: string }; money_out: { amount: string } }[];
}

const MERCHANTS = ['Sharma Kirana', 'Metro Rail', 'Landlord Mehta'];

async function seedYear(page: Page) {
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '10000.00',
  });
  const rent = await api<Created>(page, 'POST', '/categories', {
    name: 'Home rent',
    kind: 'expense',
  });
  const food = await api<Created>(page, 'POST', '/categories', {
    name: 'Weekly groceries',
    kind: 'expense',
  });
  const travel = await api<Created>(page, 'POST', '/categories', {
    name: 'Commute',
    kind: 'expense',
  });
  // Income in four months, expenses on a few days of several months (the
  // rest of 2025 has no spending).
  for (const month of ['01', '04', '07', '10']) {
    await api(page, 'POST', '/transactions', {
      type: 'income',
      account_id: account.id,
      amount: '50000.00',
      description: 'Salary',
      local_date: `2025-${month}-01`,
    });
  }
  const expenses: [string, string, string, string][] = [
    ['2025-01-03', '18000.00', rent.id, 'Landlord Mehta'],
    ['2025-02-03', '18000.00', rent.id, 'Landlord Mehta'],
    ['2025-03-10', '2400.00', food.id, 'Sharma Kirana'],
    ['2025-03-24', '1800.50', food.id, 'Sharma Kirana'],
    ['2025-05-15', '640.00', travel.id, 'Metro Rail'],
    ['2025-08-08', '3100.00', food.id, 'Sharma Kirana'],
    ['2025-11-20', '720.00', travel.id, 'Metro Rail'],
  ];
  for (const [date, amount, category, merchant] of expenses) {
    await api(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: account.id,
      amount,
      category_id: category,
      merchant_name: merchant,
      local_date: date,
    });
  }
}

test('step through the 2025 story, open the summary and a rule, and make a share card on the device', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'yearreview', { name: 'E2E Reviewer' });
  await seedYear(page);
  const recap = await api<Recap>(page, 'GET', '/year-in-review/recaps/2025');
  expect(recap.sections).toEqual(
    expect.arrayContaining(['money', 'top_categories', 'top_merchants', 'months', 'no_spend']),
  );
  const amounts = recap.money.flatMap((row) => [row.money_in.amount, row.money_out.amount]);

  // The overview lists 2025 (2026 opens on 1 December).
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Year in Review');
  await expect(pageHeading(page, 'Year in Review')).toBeVisible();
  const picker = page.getByRole('region', { name: 'All recaps' });
  await expect(picker.getByText(/This year’s recap opens on/)).toBeVisible();
  await picker.getByRole('link', { name: '2025', exact: true }).click();

  // 1. The story: the intro, then Next and the arrow keys.
  await expect(pageHeading(page, 'Your 2025 in review')).toBeVisible();
  const total = recap.sections.length + 2;
  await expect(
    page.getByRole('heading', { level: 2, name: 'Your 2025', exact: true }),
  ).toBeVisible();
  await expect(page.getByText(`Screen 1 of ${total}`, { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  const money = page.getByRole('heading', { level: 2, name: 'Money in and out', exact: true });
  await expect(money).toBeFocused();
  await expect(page.getByRole('status').filter({ hasText: /^Screen 2 of/ })).toHaveText(
    `Screen 2 of ${total}: Money in and out`,
  );
  await page.keyboard.press('ArrowRight');
  await expect(
    page.getByRole('heading', { level: 2, name: 'Top categories', exact: true }),
  ).toBeFocused();
  await expect(page.getByRole('region', { name: 'Top categories' })).toContainText('Home rent');
  await page.keyboard.press('ArrowLeft');
  await expect(money).toBeFocused();

  // 2. The summary: every visible section on one page, and a "How we counted".
  await page.getByRole('button', { name: 'Summary', exact: true }).click();
  await expect(page).toHaveURL(/\/year-in-review\/2025\?view=summary$/);
  for (const name of ['Money in and out', 'Top categories', 'Top merchants', 'No-spend days']) {
    await expect(page.getByRole('region', { name, exact: true })).toBeVisible();
  }
  await expect(page.getByRole('region', { name: 'Top merchants' })).toContainText('Sharma Kirana');
  const how = page.getByRole('button', { name: 'How we counted: Money in', exact: true });
  await how.click();
  await expect(how).toHaveAttribute('aria-expanded', 'true');
  await expect(page.getByText(/^Income dated in the period, plus the part/)).toBeVisible();

  // 3. The share card, made on this device: no request while it is made.
  const requests: string[] = [];
  page.on('request', (request) => {
    requests.push(`${request.method()} ${request.url()}`);
  });
  const card = page.getByRole('region', { name: 'Share card', exact: true });
  await card.getByRole('button', { name: 'Make a share card', exact: true }).click();
  await expect(card.getByRole('img', { name: 'Share card image' })).toBeVisible();
  const lines = card.getByRole('list').getByRole('listitem');
  await expect(lines.first()).toHaveText('My 2025 with Montra');
  await expect(lines.last()).toHaveText('Made on my device with Montra');
  await expect(card.getByRole('list')).toContainText(/\d+ no-spend days/);
  const text = (await lines.allTextContents()).join('\n');
  expect(text).not.toMatch(/₹|INR|Rs\.?/);
  for (const amount of amounts) {
    expect(text).not.toContain(amount);
    expect(text).not.toContain(Number(amount).toLocaleString('en-IN'));
  }
  for (const name of [...MERCHANTS, 'Home rent', 'Weekly groceries', 'Commute', 'E2E Reviewer']) {
    expect(text).not.toContain(name);
  }
  // The canvas really drew something (pixels, not just the list).
  const drawn = await card.locator('canvas').evaluate((canvas: HTMLCanvasElement) => ({
    width: canvas.width,
    height: canvas.height,
    png: canvas.toDataURL('image/png').length,
  }));
  expect(drawn.width).toBe(1080);
  expect(drawn.png).toBeGreaterThan(5000);

  // Amounts only after the toggle (and the card is redrawn on the device).
  await card.getByRole('checkbox', { name: 'Show amounts on this card', exact: true }).check();
  await expect(card.getByRole('list')).toContainText('Money in: ₹');
  await expect(card.getByRole('list')).toContainText('Money out: ₹');
  expect(requests).toEqual([]);

  // Download PNG saves the image made here.
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    card.getByRole('button', { name: 'Download PNG', exact: true }).click(),
  ]);
  expect(download.suggestedFilename()).toBe('montra-2025.png');
  expect(requests.filter((item) => !item.startsWith('GET blob:'))).toEqual([]);
});

test('a recap that has not opened yet says when it opens', async ({ page }) => {
  await newUser(page, 'yearreviewsoon', { name: 'E2E Early' });
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '1000.00',
  });
  await api(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '250.00',
    merchant_name: 'Corner cafe',
    local_date: '2025-06-01',
  });
  await page.goto('/year-in-review/2099');
  await expect(
    page.getByRole('heading', { name: 'This recap isn’t open yet', exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/^It opens on .*2099\./)).toBeVisible();
});

/*
 * The same screens against a mocked API (page.route): nothing reaches the
 * Go API or the database, and nothing may be written. Covers what a live
 * stack cannot stage on demand: a notification's deep link to a month, a
 * section with data that the server hides, a recap whose amounts must not
 * reach the canvas, a swipe, and the not-open and unknown-period states.
 */
test.describe('with a mocked API', () => {
  const meta = { request_id: 'e2e-mock', timestamp: '2026-11-19T06:00:00Z' };
  const json = (data: unknown, status = 200) => ({
    status,
    contentType: 'application/json',
    body: JSON.stringify(status < 400 ? { data, meta } : data),
  });
  const failure = (code: string, details: unknown[] = []) => ({
    error: { code, message: 'Request failed.', details, request_id: 'e2e-mock' },
  });
  const inr = (amount: string) => ({
    amount,
    amount_minor: Math.round(Number(amount) * 100),
    currency: 'INR',
  });
  const october = {
    key: '2026-10',
    kind: 'month',
    year: 2026,
    month: 10,
    label: 'October 2026',
    from: '2026-10-01',
    to: '2026-10-31',
    available_from: '2026-11-01',
    complete: true,
  };
  /** Subscriptions carry data but are not listed: the server hides them. */
  const recap = {
    period: october,
    timezone: 'Asia/Kolkata',
    generated_at: '2026-11-19T06:00:00Z',
    reimbursement_view: 'net',
    sections: ['money', 'top_merchants', 'no_spend', 'groups'],
    money: [
      {
        currency: 'INR',
        money_in: inr('98765.00'),
        money_out: inr('76049.00'),
        net: inr('22716.00'),
        savings_rate_bp: 2300,
        transaction_count: 37,
      },
    ],
    top_categories: [],
    top_merchants: [
      { rank: 1, currency: 'INR', name: 'Sharma Kirana', amount: inr('12345.00'), count: 9 },
    ],
    months: [],
    no_spend: {
      days: 11,
      tracked_days: 31,
      spend_days: 20,
      no_spend_bp: 3548,
      longest_streak: 4,
      streak_from: '2026-10-12',
      streak_to: '2026-10-15',
      counted_from: '2026-10-01',
      counted_to: '2026-10-31',
    },
    groups: { expenses_split: 6, settle_ups: 2 },
    subscriptions: { cost: [inr('1499.00')], payments: 3, subscriptions: 3, cancelled: 2 },
    how_we_counted: [
      ['money_in', 'money'],
      ['money_out', 'money'],
      ['savings_rate', 'money'],
      ['top_merchants', 'top_merchants'],
      ['no_spend_days', 'no_spend'],
      ['longest_streak', 'no_spend'],
      ['group_expenses', 'groups'],
      ['settle_ups', 'groups'],
    ].map(([figure, section]) => ({
      figure,
      section,
      rule: 'Server English rule.',
      source: '/analytics/cash-flow',
    })),
  };
  const PRIVATE = ['98,765', '98765', '76,049', '76049', '12,345', '₹', 'INR', 'Sharma Kirana'];

  async function mockApi(page: Page): Promise<{ recaps: string[]; writes: string[] }> {
    const seen = { recaps: [] as string[], writes: [] as string[] };
    const user = {
      id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
      email: 'mock@example.com',
      email_verified: true,
      display_name: 'E2E Mock',
      locale: 'en-IN',
      timezone: 'Asia/Kolkata',
      base_currency: 'INR',
      mfa_enabled: false,
      has_password: true,
      passkey_count: 0,
      onboarding_completed: true,
      platform_role: 'user',
      created_at: '2026-10-01T08:30:00Z',
    };
    const session = {
      id: '3f1c2d4e-5b6a-4c7d-8e9f-0a1b2c3d4e5f',
      client_kind: 'web',
      device_name: 'Chrome',
      created_at: '2026-11-01T09:00:00Z',
      last_seen_at: '2026-11-19T05:55:00Z',
    };
    // Registered after the fixture's read-retry route, so it answers first.
    await page.route('**/api/v1/**', async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname.replace(/^\/api\/v1/, '');
      const recapPath = /^\/year-in-review\/recaps\/(.+)$/.exec(path);
      if (path === '/auth/session') {
        await route.fulfill(json({ status: 'authenticated', user, session, csrf_token: 'mock' }));
      } else if (request.method() !== 'GET') {
        // Nothing may be written, even by accident.
        seen.writes.push(`${request.method()} ${path}`);
        await route.fulfill(json(failure('FORBIDDEN'), 403));
      } else if (recapPath) {
        const period = decodeURIComponent(recapPath[1] ?? '');
        seen.recaps.push(period);
        if (period === '2026-10') {
          await route.fulfill(json(recap));
        } else if (/^(\d{4}|FY\d{4}|\d{4}-(0[1-9]|1[0-2]))$/.test(period)) {
          await route.fulfill(
            json(
              failure('DOMAIN_RULE_VIOLATION', [
                {
                  code: 'recap_not_available',
                  message: 'This recap is not available yet.',
                  params: { available_from: '2026-12-01' },
                },
              ]),
              422,
            ),
          );
        } else {
          await route.fulfill(
            json(
              failure('VALIDATION_ERROR', [
                { field: 'path.period', message: 'Use 2026, FY2026 or 2026-10.' },
              ]),
              422,
            ),
          );
        }
      } else if (
        /^\/(accounts|categories|tags|merchants|payment-methods|notifications)\b/.test(path)
      ) {
        await route.fulfill(json([]));
      } else {
        await route.fulfill(json(failure('NOT_FOUND'), 404));
      }
    });
    // Every string drawn on any canvas, as drawn.
    await page.addInitScript(() => {
      const drawn: string[] = [];
      (window as unknown as { drawnText: string[] }).drawnText = drawn;
      const proto = CanvasRenderingContext2D.prototype;
      const fillText = Reflect.get(proto, 'fillText');
      proto.fillText = function (text, x, y, maxWidth) {
        drawn.push(text);
        if (maxWidth === undefined) fillText.call(this, text, x, y);
        else fillText.call(this, text, x, y, maxWidth);
      };
    });
    return seen;
  }

  test('a deep link opens that month; hidden sections stay hidden and the card draws no amounts', async ({
    page,
  }) => {
    const seen = await mockApi(page);
    await page.goto('/year-in-review/2026-10');
    await expect(pageHeading(page, 'Your October 2026 in review')).toBeVisible();
    expect(seen.recaps).toEqual(['2026-10']);
    // Intro, the four listed sections, outro.
    await expect(page.getByText('Screen 1 of 6', { exact: true })).toBeVisible();

    // A swipe to the left moves on; focus is on the new screen's heading.
    const story = page.locator('.touch-pan-y');
    const box = await story.boundingBox();
    if (!box) throw new Error('The story has no box.');
    const y = box.y + box.height / 2;
    await page.mouse.move(box.x + box.width * 0.85, y);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.15, y, { steps: 6 });
    await page.mouse.up();
    await expect(
      page.getByRole('heading', { level: 2, name: 'Money in and out', exact: true }),
    ).toBeFocused();
    await expect(page.getByRole('status').filter({ hasText: /^Screen 2 of/ })).toHaveText(
      'Screen 2 of 6: Money in and out',
    );

    // The summary: only the listed sections, never subscriptions (hidden, though sent).
    await page.getByRole('button', { name: 'Summary', exact: true }).click();
    for (const name of ['Money in and out', 'Top merchants', 'No-spend days', 'Groups']) {
      await expect(page.getByRole('region', { name, exact: true })).toBeVisible();
    }
    for (const name of ['Subscriptions', 'Top categories', 'Biggest and quietest months']) {
      await expect(page.getByRole('region', { name, exact: true })).toHaveCount(0);
    }
    await expect(page.getByText(/subscriptions? cancelled/i)).toHaveCount(0);

    // The card: counts and percentages only, on the canvas and in its text.
    const requests: string[] = [];
    page.on('request', (request) => {
      requests.push(`${request.method()} ${request.url()}`);
    });
    const card = page.getByRole('region', { name: 'Share card', exact: true });
    await card.getByRole('button', { name: 'Make a share card', exact: true }).click();
    await expect(card.getByRole('img', { name: 'Share card image' })).toBeVisible();
    const lines = card.getByRole('list').getByRole('listitem');
    await expect(lines).toHaveText([
      'My October 2026 with Montra',
      'Saved 23% of income',
      '11 no-spend days',
      'Longest streak: 4 days',
      '6 group expenses split',
      '2 settle-ups',
      'Made on my device with Montra',
    ]);
    const drawn = await page.evaluate(
      () => (window as unknown as { drawnText: string[] }).drawnText,
    );
    // Exactly the text equivalent, word for word (the canvas wraps long lines).
    expect(drawn.join(' ')).toBe((await lines.allTextContents()).join(' '));
    for (const secret of PRIVATE) {
      expect(drawn.join('\n')).not.toContain(secret);
    }
    await card.getByRole('checkbox', { name: 'Show amounts on this card', exact: true }).check();
    await expect(card.getByRole('list')).toContainText('Money in: ₹');
    expect(requests).toEqual([]);
    expect(seen.writes).toEqual([]);
  });

  test('a period that has not opened says when, and an unknown one says so', async ({ page }) => {
    const seen = await mockApi(page);
    await page.goto('/year-in-review/2026');
    await expect(
      page.getByRole('heading', { name: 'This recap isn’t open yet', exact: true }),
    ).toBeVisible();
    await expect(page.getByText(/^It opens on December 1, 2026\./)).toBeVisible();
    await page.goto('/year-in-review/last-year');
    await expect(
      page.getByRole('heading', { name: 'We don’t know that period', exact: true }),
    ).toBeVisible();
    expect(seen.writes).toEqual([]);
  });
});
