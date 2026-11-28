import { expect, test } from './support/test';
import { receiptPng } from './support/files';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * My Price Book (PENDING_FEATURE §6) against the local Go API, through the
 * UI: track a product, add a purchase that triggers the usual-price hint
 * (with the earlier prices it used) and a price check, read the product
 * page's numbers (formula, rounding, cheapest store), My inflation with a
 * typed-in official figure and a saved snapshot, fuel mode (fill-ups,
 * full-to-full mileage, cost per km, an odometer out of order), "Add to
 * Price Book" from an expense and the search section. Setup that is not the
 * subject (earlier prices, a vehicle in Things I Own, an expense) goes
 * through the API; nothing is written to the database directly.
 * Run with: E2E_PORT=5199 PW_CHANNEL=chrome pnpm exec playwright test e2e/price-book.spec.ts --project=desktop-chromium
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

test('track a product, prices with the usual-price hint, inflation, fuel and an expense', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'price', { name: 'E2E Shopper' });

  // 1. Track a product by hand.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Price Book');
  await expect(pageHeading(page, 'My Price Book')).toBeVisible();
  await expect(page.getByText('No products tracked yet')).toBeVisible();
  await page.getByRole('link', { name: 'Add product', exact: true }).first().click();
  await expect(pageHeading(page, 'Track a product')).toBeVisible();
  await page.getByLabel(/^Name/).fill('Amul Taaza milk');
  await page.getByLabel(/^Group/).fill('Milk');
  await page.getByLabel(/^Compare prices per/).selectOption('L');
  await page.getByLabel(/^Usual pack size/).fill('500');
  await page.getByLabel(/^Pack unit/).selectOption('ml');
  await page.getByRole('button', { name: 'Add a rule', exact: true }).click();
  await page.getByLabel(/^Text/).fill('amul taaza');
  await page.getByRole('button', { name: 'Save product', exact: true }).click();
  await expect(pageHeading(page, 'Amul Taaza milk')).toBeVisible();
  const productId = page.url().split('/').pop() ?? '';
  expect(productId).toMatch(/^[0-9a-f-]{36}$/);

  // Earlier prices (setup): one a year ago, four in the last weeks (one rounds).
  const earlier = [
    { paid: '25.00', observed_on: daysAgo(380), store: 'Fresh Mart' },
    { paid: '27.00', observed_on: daysAgo(40), store: 'Fresh Mart' },
    { paid: '28.00', observed_on: daysAgo(30), store: 'Fresh Mart' },
    { paid: '27.50', observed_on: daysAgo(20), store: 'Fresh Mart' },
    {
      paid: '32.80',
      observed_on: daysAgo(10),
      store: 'Fresh Mart',
      quantity: '3',
      pack_size: '450',
      pack_unit: 'ml',
    },
  ];
  for (const point of earlier) {
    await api(page, 'POST', `/price-book/products/${productId}/points`, point);
  }
  await page.reload();
  await expect(pageHeading(page, 'Amul Taaza milk')).toBeVisible();
  await expect(page.getByLabel(/^Compare prices per/)).toHaveCount(0);

  // 2. A purchase above the usual price: the hint names the 5 prices it used.
  await page.getByRole('button', { name: 'Add price', exact: true }).first().click();
  const add = page.getByRole('dialog', { name: 'Add a price' });
  await add.getByLabel(/^Total paid/).fill('33');
  await add.getByLabel(/^Merchant/).fill('Corner Store');
  await add.getByRole('button', { name: 'Add price', exact: true }).click();
  const added = page.getByRole('dialog', { name: 'Price added' });
  await expect(added.getByText('That’s ₹66.00/L.')).toBeVisible();
  // Median of 50, 54, 56, 55 and 24.296296 per litre is ₹54.00; 66 ÷ 54 − 1 = 22.22 %.
  await expect(
    added.getByText('You usually pay ₹54.00/L. This is ₹66.00/L (+22.22%).'),
  ).toBeVisible();
  await expect(added.getByRole('listitem')).toHaveCount(5);
  await expect(added.getByText(/₹24\.30\/L$/)).toBeVisible();
  await added.getByRole('button', { name: 'Add another', exact: true }).click();

  // 3. A price check: seen, not bought.
  const check = page.getByRole('dialog', { name: 'Add a price' });
  await check.getByRole('radio', { name: /^Price check/ }).check();
  await check.getByLabel(/^Price seen/).fill('30');
  await check.getByLabel(/^Merchant/).fill('Big Bazaar');
  await check.getByRole('button', { name: 'Add price check', exact: true }).click();
  const seen = page.getByRole('dialog', { name: 'Price added' });
  await expect(seen.getByText(/never counts in My inflation/)).toBeVisible();
  await seen.getByRole('button', { name: 'Done', exact: true }).click();

  // 4. The product page's numbers can be reproduced from its table.
  const table = page.getByRole('table', { name: 'Every price of this product, newest first' });
  await expect(
    table.getByText('₹33.00 ÷ (1 × 500 ml × 1/1000) = ₹33.00 ÷ 0.5 L = ₹66.00'),
  ).toBeVisible();
  await expect(
    table.getByText('₹32.80 ÷ (3 × 450 ml × 1/1000) = ₹32.80 ÷ 1.35 L = ₹24.296296 → ₹24.30'),
  ).toBeVisible();
  await expect(table.getByText('Seen, not bought')).toBeVisible();
  const cheapest = page.getByRole('region', { name: 'Cheapest in the last 90 days' });
  await expect(cheapest.getByText('Fresh Mart')).toBeVisible();
  await expect(cheapest.getByText('rounded from ₹24.296296')).toBeVisible();
  const chart = page.getByRole('figure', { name: 'Per-unit price by store in INR' });
  await expect(chart.getByText(/7 prices at 3 store\(s\) in INR/)).toBeVisible();
  await expect(chart.getByText(/Hollow markers are price checks/)).toBeVisible();

  // 5. My inflation: the table, an official figure typed in, today's figure saved once.
  await page.getByRole('link', { name: 'Back to Price Book', exact: true }).click();
  await expect(pageHeading(page, 'My Price Book')).toBeVisible();
  await page.getByRole('link', { name: 'My inflation', exact: true }).click();
  await expect(pageHeading(page, 'My inflation')).toBeVisible();
  const inr = page.getByRole('region', { name: 'My inflation in INR' });
  await expect(
    inr.getByRole('table', { name: 'How My inflation in INR is worked out' }),
  ).toBeVisible();
  await expect(inr.getByRole('row', { name: /Amul Taaza milk/ })).toBeVisible();
  await expect(inr.getByText(/^Based on 1 product you track/)).toBeVisible();
  await inr.getByText('Compare with an official figure').click();
  await inr.getByLabel(/^Rate/).fill('5.4');
  await inr.getByRole('button', { name: 'Add figure', exact: true }).click();
  await expect(inr.getByText(/Official CPI \(typed in by you\): \+5\.40%/)).toBeVisible();
  await inr.getByRole('button', { name: 'Save today’s figure', exact: true }).click();
  await expect(
    page.getByRole('region', { name: 'Saved figures' }).getByText(/· INR:/),
  ).toBeVisible();
  await inr.getByRole('button', { name: 'Save today’s figure', exact: true }).click();
  await expect(
    inr.getByText('You already saved My inflation in this currency today.'),
  ).toBeVisible();

  // 6. Fuel mode: a vehicle in Things I Own measured in km (setup), a fuel product by hand.
  const car = await api<Created>(page, 'POST', '/owned-items', {
    name: 'Hatchback',
    price: '600000.00',
    currency: 'INR',
    purchased_on: daysAgo(400),
    usage_method: 'readings',
    usage_unit: 'km',
  });
  await page.goto('/price-book/new');
  await expect(pageHeading(page, 'Track a product')).toBeVisible();
  await page.getByLabel(/^Name/).fill('Petrol');
  await page.getByRole('checkbox', { name: /This is fuel for a vehicle/ }).check();
  await expect(page.getByRole('option', { name: 'Hatchback' })).toBeAttached();
  await page.getByLabel(/^Vehicle/).selectOption(car.id);
  await page.getByRole('button', { name: 'Save product', exact: true }).click();
  await expect(pageHeading(page, 'Petrol')).toBeVisible();

  const fills = [
    { litres: '30', price: '102.50', km: '10000', on: daysAgo(7) },
    { litres: '25', price: '102.50', km: '10450', on: daysAgo(0) },
  ];
  for (const fill of fills) {
    await page.getByRole('button', { name: 'Record a fill-up', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Record a fill-up' });
    await dialog.getByLabel(/^Litres/).fill(fill.litres);
    await dialog.getByLabel(/^Price per litre/).fill(fill.price);
    await dialog.getByLabel(/^Odometer/).fill(fill.km);
    await dialog.getByLabel(/^Date/).fill(fill.on);
    await dialog.getByRole('button', { name: 'Save fill-up', exact: true }).click();
    const recorded = page.getByRole('dialog', { name: 'Fill-up recorded' });
    await expect(recorded.getByText(/^A full tank/)).toBeVisible();
    await recorded.getByRole('button', { name: 'Done', exact: true }).click();
  }
  // A reading lower than an earlier one is refused, in words.
  await page.getByRole('button', { name: 'Record a fill-up', exact: true }).click();
  const wrong = page.getByRole('dialog', { name: 'Record a fill-up' });
  await wrong.getByLabel(/^Litres/).fill('5');
  await wrong.getByLabel(/^Price per litre/).fill('102.50');
  await wrong.getByLabel(/^Odometer/).fill('9000');
  await wrong.getByRole('button', { name: 'Save fill-up', exact: true }).click();
  await expect(wrong.getByText(/Odometer readings must increase with the date/)).toBeVisible();
  await wrong.getByRole('button', { name: 'Cancel', exact: true }).click();

  await page.getByRole('link', { name: 'Open the fuel page', exact: true }).click();
  await expect(pageHeading(page, 'Hatchback')).toBeVisible();
  // 450 km on the 25 L of the second full tank; ₹2,562.50 ÷ 450 km = ₹5.694444.
  await expect(page.getByText('Overall 18.00 km/L: 450 km ÷ 25 L.')).toBeVisible();
  const perKm = page.getByRole('region', { name: 'Cost per km' });
  await expect(perKm.getByText('₹5.69/km')).toBeVisible();
  await expect(perKm.getByText('rounded from ₹5.694444')).toBeVisible();
  await expect(page.getByRole('table', { name: 'Fill-ups' }).getByRole('row')).toHaveCount(3);

  // 7. "Add to Price Book" from an expense (a haircut, priced per visit).
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '10000.00',
  });
  await api(page, 'POST', '/price-book/products', {
    name: 'Haircut',
    group: 'Personal care',
    unit: 'visit',
    default_pack_size: '1',
  });
  const expense = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '350.00',
    merchant_name: 'Style Studio',
    description: 'Haircut',
    local_date: daysAgo(1),
  });
  await page.goto(`/transactions/${expense.transaction.id}`);
  await page.getByRole('link', { name: 'Add to Price Book', exact: true }).click();
  await expect(pageHeading(page, 'Add to Price Book')).toBeVisible();
  await expect(page.getByText('₹350.00')).toBeVisible();
  await page.getByLabel(/^Product/).selectOption({ label: 'Haircut' });
  await page.getByLabel(/^How much/).fill('1');
  await page.getByRole('button', { name: 'Add to Price Book', exact: true }).click();
  await expect(page.getByText('That’s ₹350.00/visit.')).toBeVisible();
  await page.getByRole('link', { name: 'Open Haircut', exact: true }).click();
  await expect(pageHeading(page, 'Haircut')).toBeVisible();
  await expect(
    page
      .getByRole('table', { name: 'Every price of this product, newest first' })
      .getByRole('link', { name: 'From an expense' }),
  ).toBeVisible();

  // 8. Search finds tracked products.
  await page.goto('/search?q=Amul');
  const section = page.getByRole('region', { name: /Price Book products/ });
  await expect(section.getByRole('link', { name: /Amul Taaza milk/ })).toBeVisible();
});

test('a smaller pack at the same price is flagged as shrinkflation', async ({ page }) => {
  test.setTimeout(180_000);
  await newUser(page, 'shrink', { name: 'E2E Shrink' });
  // Setup: the product and its first price (500 g for ₹100 at Daily Mart).
  const product = await api<Created>(page, 'POST', '/price-book/products', {
    name: 'Basmati rice',
    group: 'Rice',
    unit: 'kg',
    default_pack_size: '500',
    default_pack_unit: 'g',
  });
  await api(page, 'POST', `/price-book/products/${product.id}/points`, {
    paid: '100.00',
    observed_on: daysAgo(14),
    store: 'Daily Mart',
    pack_size: '500',
    pack_unit: 'g',
  });

  // The next purchase through the UI: 450 g for the same ₹100 at the same store.
  await page.goto(`/price-book/products/${product.id}`);
  await expect(pageHeading(page, 'Basmati rice')).toBeVisible();
  await expect(page.getByText('Pack got smaller', { exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: 'Add price', exact: true }).first().click();
  const add = page.getByRole('dialog', { name: 'Add a price' });
  await add.getByLabel(/^Total paid/).fill('100');
  await add.getByLabel(/^Pack size/).fill('450');
  await add.getByLabel(/^Merchant/).fill('Daily Mart');
  await add.getByRole('button', { name: 'Add price', exact: true }).click();
  const added = page.getByRole('dialog', { name: 'Price added' });
  // Pack sizes are shown in the product's unit (kg).
  await expect(
    added.getByText(
      'Pack got smaller: 0.5 kg → 0.45 kg at the same price. That’s a 11.11% per-unit increase.',
    ),
  ).toBeVisible();
  await added.getByRole('button', { name: 'Done', exact: true }).click();

  // The product page and the list both carry the flag.
  await expect(
    page.getByRole('list', { name: 'Status and flags' }).getByText('Pack got smaller', {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page
      .getByRole('region', { name: 'Pack-size changes' })
      .getByText(/^Pack got smaller: 0\.5 kg → 0\.45 kg/),
  ).toBeVisible();
  await page.goto('/price-book');
  await expect(pageHeading(page, 'My Price Book')).toBeVisible();
  const card = page.getByRole('article').filter({ hasText: 'Basmati rice' });
  await expect(card.getByText('Pack got smaller', { exact: true })).toBeVisible();
});

test('a reviewed receipt suggests its tracked products; fuel linked to a vehicle needs a fill-up', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'receiptprice', { name: 'E2E Receipt Prices' });
  // Setup through the API: a product with an auto-capture rule, and fuel linked to a car.
  await api(page, 'POST', '/price-book/products', {
    name: 'Amul Taaza milk',
    unit: 'L',
    default_pack_size: '500',
    default_pack_unit: 'ml',
    capture_rules: [{ match_type: 'contains', pattern: 'amul taaza' }],
  });
  const car = await api<Created>(page, 'POST', '/owned-items', {
    name: 'Hatchback',
    price: '600000.00',
    currency: 'INR',
    purchased_on: daysAgo(400),
    usage_method: 'readings',
    usage_unit: 'km',
  });
  const petrol = await api<Created>(page, 'POST', '/price-book/products', {
    name: 'Petrol',
    unit: 'L',
    default_pack_size: '1',
    default_pack_unit: 'L',
    is_fuel: true,
    vehicle_item_id: car.id,
    capture_rules: [{ match_type: 'contains', pattern: 'petrol' }],
  });

  // A receipt photo uploaded through the UI, its details entered through the API.
  await page.goto('/receipts');
  await expect(pageHeading(page, /^Receipts$/)).toBeVisible();
  await page.getByRole('button', { name: 'Add receipt' }).first().click();
  const upload = page.getByRole('dialog', { name: 'Add a receipt' });
  await upload.getByLabel('Choose files').setInputFiles(receiptPng('fresh-mart.png'));
  await expect(upload.getByText('fresh-mart.png')).toBeVisible();
  await upload.getByRole('button', { name: 'Add receipt' }).click();
  await expect(pageHeading(page, /^Receipt$/)).toBeVisible();
  const receiptId = page.url().split('/').pop() ?? '';
  expect(receiptId).toMatch(/^[0-9a-f-]{36}$/);
  const receipt = await api<{ version: number }>(page, 'GET', `/receipts/${receiptId}`);
  await api(page, 'PATCH', `/receipts/${receiptId}/review`, {
    version: receipt.version,
    merchant_name: 'Fresh Mart',
    receipt_date: daysAgo(1),
    currency: 'INR',
    total: '1346.00',
    line_items: [
      { description: 'AMUL TAAZA 500ML', quantity: '2', amount: '56.00' },
      { description: 'PETROL 12.5L', quantity: '12.5', amount: '1290.00' },
    ],
  });

  await page.goto(`/price-book/receipts/${receiptId}`);
  await expect(pageHeading(page, 'Add prices from a receipt')).toBeVisible();
  // Only the milk counts as found; the petrol line points at a fill-up instead.
  await expect(
    page.getByText('1 tracked product found on this receipt. Add its price?'),
  ).toBeVisible();
  await expect(page.getByRole('checkbox', { name: /Add to Petrol/ })).toHaveCount(0);
  await expect(page.getByText(/Fuel for a vehicle: record this as a fill-up/)).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'Record a fill-up for Petrol', exact: true }),
  ).toHaveAttribute('href', `/price-book/products/${petrol.id}?fill=1`);
  await page.getByRole('button', { name: 'Add 1 price', exact: true }).click();
  await expect(pageHeading(page, 'Prices added from the receipt')).toBeVisible();
  await expect(page.getByText('That’s ₹56.00/L.')).toBeVisible();

  // The receipt's page links the fuel line straight to the fill-up form (IDs only).
  await page.goto(`/receipts/${receiptId}`);
  const panel = page.getByRole('region', { name: 'My Price Book' });
  await panel.getByRole('link', { name: 'Record a fill-up for Petrol', exact: true }).click();
  await expect(page.getByRole('dialog', { name: 'Record a fill-up' })).toBeVisible();
  expect(page.url()).toContain(`/price-book/products/${petrol.id}?fill=1`);
  // By hand, this fuel takes a price check only; a purchase goes to the fill-up form.
  await page
    .getByRole('dialog', { name: 'Record a fill-up' })
    .getByRole('button', { name: 'Cancel' })
    .click();
  await page.getByRole('button', { name: 'Add a price check', exact: true }).first().click();
  const add = page.getByRole('dialog', { name: 'Add a price' });
  await expect(add.getByText('Bought fuel is a fill-up', { exact: true })).toBeVisible();
  await expect(add.getByRole('radio')).toHaveCount(0);
});
