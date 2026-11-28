import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Things I Own (PENDING_FEATURE §5) against the local Go API, through the
 * UI: track an item by hand (badges, an estimated cost per use) and one
 * from an expense on its transaction page, log a service and "Used it",
 * create a claim pack with only some parts ticked and download it through
 * its short-lived link, sell the item, and export the home inventory.
 * Setup that is not the subject (an account and an expense) goes through
 * the API; nothing is written to the database directly.
 * Run with: E2E_PORT=5199 PW_CHANNEL=chrome pnpm exec playwright test e2e/things-i-own.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

/** A local date `days` before today in Asia/Kolkata (the test user's timezone). */
function daysAgo(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() - days);
  return today.toISOString().slice(0, 10);
}

test('track items by hand and from an expense, service, use, claim pack, sell and export', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'own', { name: 'E2E Owner' });
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '100000.00',
  });
  const expense = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '32000.00',
    merchant_name: 'Croma',
    description: 'Washing machine',
    local_date: daysAgo(2),
  });

  // 1. By hand: a 10-day return window, a 12-month warranty and estimated uses.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Things I own');
  await expect(pageHeading(page, 'Things I own')).toBeVisible();
  await expect(page.getByText('No items tracked yet')).toBeVisible();
  await page.getByRole('link', { name: 'Track an item', exact: true }).first().click();
  await expect(pageHeading(page, 'Track an item')).toBeVisible();
  await page.getByLabel('What is it?').fill('Mirrorless camera');
  await page.getByLabel(/^Price/).fill('45000');
  await page.getByLabel('Bought on').fill(daysAgo(3));
  await page.getByLabel(/^Model/).fill('Alpha 7');
  await page.getByLabel(/^Serial number/).fill('CAM-778899');
  await page.getByLabel(/^Room/).fill('Study');
  await page.getByRole('radio', { name: '10 days', exact: true }).check();
  await page.getByLabel(/^Warranty \(months\)/).fill('12');
  await page.getByRole('radio', { name: /^Estimated frequency/ }).check();
  await page.getByLabel('About how many times').fill('5');
  await page.getByRole('button', { name: 'Save item', exact: true }).click();
  await expect(pageHeading(page, 'Mirrorless camera')).toBeVisible();
  const badges = page.getByRole('list', { name: 'Status and cover' }).first();
  await expect(badges.getByText('Returnable', { exact: true })).toBeVisible();
  await expect(badges.getByText('In warranty', { exact: true })).toBeVisible();
  const perUse = page.getByRole('region', { name: 'Cost per use' });
  await expect(perUse.getByText('Estimated', { exact: true })).toBeVisible();
  const cost = page.getByRole('region', { name: 'Total cost of ownership' });
  await expect(cost.getByRole('table', { name: 'In INR' })).toBeVisible();

  // 2. From the expense, through its transaction page.
  await page.goto(`/transactions/${expense.transaction.id}`);
  await page.getByRole('link', { name: 'Track this item', exact: true }).first().click();
  await expect(pageHeading(page, 'Track an item')).toBeVisible();
  await expect(page.getByText('Filled in from your purchase')).toBeVisible();
  await expect(page.getByLabel(/^Price/)).toHaveValue(/32,?000/);
  await page.getByLabel('What is it?').fill('Washing machine');
  await page.getByLabel(/^Serial number/).fill('WM-12345');
  await page.getByLabel(/^Warranty \(months\)/).fill('24');
  await page.getByRole('radio', { name: /^Check-ins/ }).check();
  await page.getByRole('button', { name: 'Save item', exact: true }).click();
  await expect(pageHeading(page, 'Washing machine')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open the purchase' })).toBeVisible();
  await expect(
    page.getByRole('list', { name: 'Status and cover' }).first().getByText('In warranty'),
  ).toBeVisible();
  const itemUrl = page.url();

  // 3. "Used it" and a service with a typed cost (added to the cost of ownership).
  await page.getByRole('button', { name: 'Used it', exact: true }).click();
  await expect(page.getByText('Use recorded')).toBeVisible();
  await expect(page.getByText('Used 1 time')).toBeVisible();
  await page.getByRole('button', { name: 'Add service or repair', exact: true }).click();
  const service = page.getByRole('dialog', { name: 'Add a service or repair' });
  await service.getByLabel('Provider').fill('Croma Care');
  await service.getByRole('radio', { name: 'Type the cost', exact: true }).check();
  await service.getByLabel(/^Cost/).fill('1500');
  await service.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText('Service added')).toBeVisible();
  const total = page
    .getByRole('region', { name: 'Total cost of ownership' })
    .getByRole('table', { name: 'In INR' });
  await expect(total.getByRole('rowheader', { name: 'Service or repair' })).toBeVisible();
  await expect(total.getByText('₹33,500.00')).toBeVisible();

  // 4. Claim pack: only the ticked parts go in; the file comes through a short-lived link.
  await page.getByRole('link', { name: 'Warranty claim', exact: true }).first().click();
  await expect(pageHeading(page, 'Warranty claim')).toBeVisible();
  await expect(page.getByText(/^Always included:/)).toBeVisible();
  const serial = page.getByRole('checkbox', { name: /Serial number/ });
  await expect(serial).toBeChecked();
  await expect(page.getByRole('checkbox', { name: /Service history/ })).toBeChecked();
  await page.getByRole('checkbox', { name: /Service history/ }).uncheck();
  await page.getByRole('checkbox', { name: /Description of the issue/ }).check();
  await page.getByLabel('Describe the issue').fill('Drum makes a grinding noise');
  const [packResponse] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().includes('/claim-packs') && response.request().method() === 'POST',
    ),
    page.getByRole('button', { name: 'Create claim pack', exact: true }).click(),
  ]);
  const packBody = packResponse.request().postDataJSON() as { parts: string[] };
  expect(packBody.parts).toEqual(['serial', 'issue_description']);
  expect(JSON.stringify(await packResponse.json())).not.toContain('"url"');
  const ready = page.getByRole('region', { name: 'Claim pack ready' });
  await expect(ready.getByText(/Serial number, Description of the issue/)).toBeVisible();
  const [access, download] = await Promise.all([
    page.waitForResponse((response) => response.url().endsWith('/access')),
    page.waitForEvent('download'),
    ready.getByRole('button', { name: 'Download', exact: true }).click(),
  ]);
  expect(access.ok()).toBe(true);
  expect(download.suggestedFilename()).toMatch(/\.pdf$/);

  // 5. Sell it: its life ends and the cost of ownership becomes net.
  await page.goto(itemUrl);
  await expect(pageHeading(page, 'Washing machine')).toBeVisible();
  await page.getByRole('button', { name: 'End of life', exact: true }).click();
  const end = page.getByRole('dialog', { name: 'End of life' });
  await end.getByRole('radio', { name: 'Sold', exact: true }).check();
  await end.getByLabel(/^Sale price/).fill('12000');
  await end.getByRole('button', { name: 'End its life', exact: true }).click();
  await expect(page.getByText('Item’s life ended')).toBeVisible();
  await expect(page.getByText('This item’s life has ended').first()).toBeVisible();
  await expect(
    page.getByRole('region', { name: 'Total cost of ownership' }).getByText('₹21,500.00'),
  ).toBeVisible();

  // 6. Home inventory: what is still yours, exported as CSV.
  await page.goto('/things-i-own/inventory');
  await expect(pageHeading(page, 'Home inventory')).toBeVisible();
  await expect(page.getByRole('table', { name: 'Study' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Mirrorless camera' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Washing machine' })).toHaveCount(0);
  await page.getByRole('radio', { name: 'CSV', exact: true }).check();
  await page.getByRole('button', { name: 'Create export', exact: true }).click();
  const exportReady = page.getByRole('region', { name: 'Export ready' });
  await expect(exportReady).toBeVisible();
  const [csv] = await Promise.all([
    page.waitForEvent('download'),
    exportReady.getByRole('button', { name: 'Download export', exact: true }).click(),
  ]);
  expect(csv.suggestedFilename()).toMatch(/\.csv$/);
});

test('give an item away and record it as a gift given in the Gift register', async ({ page }) => {
  await newUser(page, 'owngift', { name: 'E2E Giver' });
  const item = await api<Created>(page, 'POST', '/owned-items', {
    name: 'Rocking chair',
    price: '4500.00',
    currency: 'INR',
  });
  await page.goto(`/things-i-own/items/${item.id}`);
  await expect(pageHeading(page, 'Rocking chair')).toBeVisible();
  await page.getByRole('button', { name: 'End of life', exact: true }).click();
  const end = page.getByRole('dialog', { name: 'End of life' });
  await end.getByRole('radio', { name: 'Given away', exact: true }).check();
  await end.getByRole('checkbox', { name: /record it as a gift given/i }).check();
  // The estimate starts from the purchase price and is labelled as an estimate.
  await expect(end.getByLabel(/^Estimated value/)).toHaveValue('4500.00');
  await end.getByRole('combobox', { name: 'Given to' }).fill('Sharma family');
  await end.getByLabel(/^Note on the gift/).click();
  await end.getByLabel(/^Note on the gift/).fill('For their new flat');
  await end.getByRole('button', { name: 'End its life', exact: true }).click();
  await expect(page.getByText('Item’s life ended')).toBeVisible();

  // The end-of-life record links to the gift; the gift links back to the item.
  const link = page.getByRole('link', { name: 'Recorded as a gift to Sharma family' });
  await expect(link).toBeVisible();
  await expect(page.getByText('(estimated)')).toBeVisible();
  await link.click();
  await expect(pageHeading(page, 'Sharma family')).toBeVisible();
  await expect(page.getByText(/Rocking chair/).first()).toBeVisible();
  // Recent gifts on the Gift register link back to the item.
  await page.goto('/gifts');
  await page.getByRole('link', { name: 'Open the item in Things I own' }).first().click();
  await expect(pageHeading(page, 'Rocking chair')).toBeVisible();
});
