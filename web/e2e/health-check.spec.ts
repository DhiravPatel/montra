import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Money Health Check (WAVE4 §5) against the local Go API, through the UI:
 * open it from the Plan navigation with nothing recorded (each measure says
 * which input is missing, the cushion asks for essential categories), record
 * three full months of income and spending, choose the essential categories
 * in Settings, read the savings rate and the cushion with their formulas and
 * inputs, change a threshold (only the band changes), save a snapshot (a
 * second one the same day is refused), open a measure's history with its
 * table, and see the dashboard card. Nothing is written to the database
 * directly. Run with: E2E_PORT=5205 PW_CHANNEL=chrome pnpm exec playwright test health-check.spec.ts
 */

/** The first day of the month `back` months before this one (Kolkata), plus `day − 1` days. */
function monthDay(back: number, day: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  const d = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - back, day));
  return d.toISOString().slice(0, 10);
}

interface Category {
  id: string;
  name: string;
  system_key?: string;
}

test('open the health check, choose essentials, read each formula, change a threshold, save a snapshot and see its history', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'hlth', { name: 'E2E Health' });

  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Health check');
  await expect(pageHeading(page, 'Money health check')).toBeVisible();
  await expect(page.getByTestId('health-hero')).toContainText('0 of 8 in the good band');
  const cushion = page.getByRole('article', { name: 'Cushion' });
  await expect(cushion.getByText('Not enough data')).toBeVisible();
  await expect(cushion.getByRole('link', { name: 'Choose essential categories' })).toBeVisible();
  await expect(page.getByRole('article', { name: 'Card utilization' })).toContainText(
    'No credit card is managed in Cards.',
  );

  // Three full months: ₹1,00,000 income, ₹30,000 rent and ₹10,000 groceries each.
  const account = await api<{ id: string }>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000',
    opening_date: monthDay(4, 1),
  });
  const categories = await api<Category[]>(page, 'GET', '/categories');
  const byKey = (key: string) => categories.find((c) => c.system_key === key)?.id;
  for (const back of [1, 2, 3]) {
    await api(page, 'POST', '/transactions', {
      type: 'income',
      account_id: account.id,
      amount: '100000',
      local_date: monthDay(back, 3),
      category_id: byKey('salary'),
    });
    await api(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: account.id,
      amount: '30000',
      local_date: monthDay(back, 4),
      category_id: byKey('housing_rent'),
    });
    await api(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: account.id,
      amount: '10000',
      local_date: monthDay(back, 5),
      category_id: byKey('groceries'),
    });
  }

  // Choose essential categories in Settings.
  await page.getByRole('link', { name: 'Choose essential categories' }).click();
  await expect(pageHeading(page, 'Health check settings')).toBeVisible();
  const nameOf = (key: string) => categories.find((c) => c.system_key === key)?.name ?? key;
  await page.getByRole('checkbox', { name: nameOf('housing_rent'), exact: true }).check();
  await page.getByRole('checkbox', { name: nameOf('groceries'), exact: true }).check();
  await page.getByRole('button', { name: 'Save settings' }).click();
  await expect(page.getByText('Health check settings saved')).toBeVisible();

  // Savings rate (₹3,00,000 − ₹1,20,000) ÷ ₹3,00,000 = 60.00 %, good;
  // cushion (₹50,000 + ₹3,00,000 − ₹1,20,000) ÷ (₹1,20,000 ÷ 3) = 5.75 months, watch.
  await page.goto('/health');
  await expect(pageHeading(page, 'Money health check')).toBeVisible();
  const savings = page.getByRole('article', { name: 'Savings rate' });
  await expect(savings).toContainText('60.00%');
  await expect(savings.getByText('Good', { exact: true })).toBeVisible();
  await expect(cushion).toContainText('5.75 months');
  await expect(cushion.getByText('Watch', { exact: true })).toBeVisible();
  await cushion.getByRole('button', { name: 'How this is worked out' }).click();
  await expect(cushion.getByText(/Balances of your liquid accounts today/)).toBeVisible();
  await expect(cushion.getByRole('link', { name: 'Liquid balances today' })).toHaveAttribute(
    'href',
    '/accounts',
  );

  // A threshold of 5 months for good: the figure stays, the band changes.
  await page.goto('/health/settings');
  await expect(pageHeading(page, 'Health check settings')).toBeVisible();
  const good = page.getByRole('textbox', { name: 'Cushion: good at (months) or more' });
  await good.fill('5');
  await page.getByRole('button', { name: 'Save settings' }).click();
  await expect(page.getByText('Health check settings saved')).toBeVisible();
  await page.goto('/health');
  await expect(cushion).toContainText('5.75 months');
  await expect(cushion.getByText('Good', { exact: true })).toBeVisible();
  await expect(cushion).toContainText('(your own threshold)');

  // A snapshot, at most once a day.
  const save = page.getByRole('button', { name: 'Save snapshot' });
  await save.click();
  await expect(page.getByText('Snapshot saved')).toBeVisible();
  await expect(save).toBeDisabled();
  await expect(
    page.getByText(/You saved a snapshot today; you can save another tomorrow/),
  ).toBeVisible();

  // The measure's history: the chart's table equivalent lists the snapshot.
  await savings.getByRole('link', { name: 'History of Savings rate' }).click();
  await expect(pageHeading(page, 'Savings rate')).toBeVisible();
  const list = page.getByRole('list', { name: 'Snapshots, newest first' });
  await expect(list.getByRole('listitem')).toHaveCount(1);
  await expect(list).toContainText('60.00%');
  await expect(page.getByRole('table')).toContainText('By you');

  // The dashboard card: x of y in the good band.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  const card = page.getByRole('region', { name: 'Money health check' });
  await expect(card).toContainText('in the good band');
  await card.getByRole('link', { name: /Open the health check/ }).click();
  await expect(pageHeading(page, 'Money health check')).toBeVisible();
});
