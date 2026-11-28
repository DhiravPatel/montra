import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Cash-flow Forecast & Safe to Spend (WAVE4 §1) against the local Go API,
 * through the UI: the empty state without accounts; one bank account (API
 * setup); a planned expense and a planned income; the forecast's safe to
 * spend with its formula and the day-by-day table; a buffer in settings
 * that makes low days and a shortfall; a what-if that switches the expense
 * off and is reset (nothing saved); and marking the expense done.
 * Nothing is written to the database directly.
 * Run with: E2E_PORT=5201 PW_CHANNEL=chrome pnpm exec playwright test forecast.spec.ts
 */

function daysAhead(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() + days);
  return today.toISOString().slice(0, 10);
}

interface Forecast {
  low_days: number;
  safe_to_spend: { amount: { amount: string }; short: boolean; short_by?: { amount: string } }[];
}

test('plan items, read safe to spend and low days, try a what-if, mark an item done', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'fc', { name: 'E2E Forecaster' });

  // No accounts yet: the forecast says so and links to Accounts.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Forecast');
  await expect(pageHeading(page, 'Forecast')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'No accounts to forecast' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Go to Accounts' })).toHaveAttribute(
    'href',
    '/accounts',
  );

  // One bank account with ₹10,000 today.
  await api(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '10000.00',
  });

  // 1. Planned items: an expense in 3 days and an income in 10 days.
  const forecastNav = page.getByRole('navigation', { name: 'Forecast' });
  await page.reload();
  await expect(pageHeading(page, 'Forecast')).toBeVisible();
  await forecastNav.getByRole('link', { name: 'Planned items', exact: true }).click();
  await expect(pageHeading(page, 'Planned items')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'No planned items' })).toBeVisible();

  async function addPlanned(label: string, kind: 'Income' | 'Expense', amount: string, on: string) {
    await page.getByRole('button', { name: 'Add a planned item', exact: true }).first().click();
    const dialog = page.getByRole('dialog', { name: 'Add a planned item' });
    await dialog.getByLabel(/^Label/).fill(label);
    await dialog.getByRole('radio', { name: kind, exact: true }).check();
    await dialog.getByLabel(/^Amount/).fill(amount);
    await dialog.getByLabel(/^Expected on/).fill(on);
    await dialog.getByRole('button', { name: 'Add planned item', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible();
  }
  const expenseOn = daysAhead(3);
  const incomeOn = daysAhead(10);
  await addPlanned('Rent top-up', 'Expense', '8000', expenseOn);
  await addPlanned('Diwali bonus', 'Income', '20000', incomeOn);
  await expect(page.getByTestId('planned-item')).toHaveCount(2);

  // 2. The forecast: ₹10,000 − ₹8,000 (before the income) − no buffer = ₹2,000.
  await forecastNav.getByRole('link', { name: 'Forecast', exact: true }).click();
  await expect(pageHeading(page, 'Forecast')).toBeVisible();
  const hero = page.getByTestId('safe-to-spend-INR');
  await expect(hero.getByText('Safe to spend · INR')).toBeVisible();
  await expect(hero.getByText('₹2,000.00', { exact: true })).toBeVisible();
  await expect(hero.getByText(/^Before your next income on /)).toBeVisible();
  await hero.getByRole('button', { name: 'Show how this is worked out (INR)' }).click();
  await expect(hero.getByTestId('safe-formula-INR')).toHaveText(
    '₹10,000.00 − ₹8,000.00 − ₹0.00 = ₹2,000.00',
  );
  await expect(hero.getByRole('link', { name: 'Rent top-up' })).toBeVisible();
  await expect(page.getByTestId('only-scheduled')).toHaveText(
    'Only scheduled and planned items are counted; everyday spending is not predicted.',
  );
  await expect(page.getByText('No low days', { exact: true })).toBeVisible();

  const figure = page.getByRole('figure', { name: 'Projected balance of Salary account' });
  await figure.getByRole('button', { name: 'Show as table' }).click();
  const table = figure.getByRole('table', { name: 'Day by day: Salary account' });
  // Today plus 30 days ahead, after the header row.
  await expect(table.getByRole('row')).toHaveCount(32);
  await expect(table.getByText('Low: under the buffer')).toHaveCount(0);

  // 3. A ₹5,000 buffer: the days after the expense fall under it.
  await forecastNav.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(pageHeading(page, 'Forecast settings')).toBeVisible();
  const account = page.getByRole('group', { name: /^Salary account ·/ });
  await expect(account.getByRole('checkbox', { name: /^Spending account/ })).toBeChecked();
  await account.getByLabel(/^Buffer for Salary account/).fill('5000');
  await page.getByRole('button', { name: 'Save settings', exact: true }).click();
  await expect(page.getByText('Forecast settings saved')).toBeVisible();

  await forecastNav.getByRole('link', { name: 'Forecast', exact: true }).click();
  await expect(pageHeading(page, 'Forecast')).toBeVisible();
  const saved = await api<Forecast>(page, 'GET', '/forecast');
  // From the expense day to the day before the income: 7 low days.
  expect(saved.low_days).toBe(7);
  await expect(page.getByTestId('low-days').getByText('7 low days')).toBeVisible();
  await expect(hero.getByTestId('safe-short-INR')).toHaveText(/^Short by ₹3,000\.00 before /);
  await figure.getByRole('button', { name: 'Show as table' }).click();
  await expect(table.getByText('Low: under the buffer')).toHaveCount(7);

  // 4. What-if: switch the expense off (nothing saved), then Reset.
  await page.getByRole('button', { name: /^Switch off ?: Rent top-up$/ }).click();
  const banner = page.getByTestId('what-if-banner');
  await expect(banner.getByText('What-if: nothing is saved')).toBeVisible();
  await expect(hero.getByText('₹5,000.00', { exact: true })).toBeVisible();
  await expect(page.getByText('Switched off in this what-if')).toBeVisible();
  await banner.getByRole('button', { name: 'Reset', exact: true }).click();
  await expect(banner).toBeHidden();
  await expect(hero.getByTestId('safe-short-INR')).toHaveText(/^Short by ₹3,000\.00 before /);
  // The what-if changed nothing on the server.
  const after = await api<Forecast>(page, 'GET', '/forecast');
  expect(after.low_days).toBe(7);
  expect(after.safe_to_spend[0]?.short).toBe(true);

  // 5. Mark the expense done: it leaves the forecast.
  await forecastNav.getByRole('link', { name: 'Planned items', exact: true }).click();
  await expect(pageHeading(page, 'Planned items')).toBeVisible();
  await page.getByRole('button', { name: /^Mark done ?: Rent top-up$/ }).click();
  await expect(page.getByText('Marked done', { exact: true })).toBeVisible();
  await expect(page.getByTestId('planned-item')).toHaveCount(1);
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Rent top-up', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Reopen ?: Rent top-up$/ })).toBeVisible();

  await forecastNav.getByRole('link', { name: 'Forecast', exact: true }).click();
  await expect(pageHeading(page, 'Forecast')).toBeVisible();
  await expect(hero.getByText('₹5,000.00', { exact: true })).toBeVisible();
  await expect(page.getByText('No low days', { exact: true })).toBeVisible();
});
