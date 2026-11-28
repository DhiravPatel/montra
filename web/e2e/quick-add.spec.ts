import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Quick Add (WAVE4 §3) against the local Go API, through the UI: a
 * "Save as a favourite?" suggestion appears after the same merchant,
 * category and amount were recorded 3 times; saving it pins a favourite;
 * one tap records it dated today and Undo voids it; a transaction is saved
 * as an amount-less template and used from the add form; favourites are
 * reordered; a template whose payment method was removed says "Needs
 * fixing" and still opens the full form with its valid parts. On a phone
 * the row stays one row high under the page header.
 * Run with: E2E_PORT=5203 PW_CHANNEL=chrome pnpm exec playwright test e2e/quick-add.spec.ts
 */

// The local API is shared with other journeys; on a busy machine a first
// load can take several seconds, so UI waits get a longer budget here.
const expectUi = expect.configure({ timeout: 30_000 });

interface Category {
  id: string;
  system_key?: string;
}
interface Tx {
  id: string;
  status: string;
  local_date: string;
}

function daysAgo(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() - days);
  return today.toISOString().slice(0, 10);
}

test('suggestion, one tap with Undo, save from a transaction, reorder and needs fixing', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'qadd', { name: 'E2E Quick' });
  const account = await api<{ id: string }>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '5000',
    opening_date: daysAgo(90),
  });
  const categories = await api<Category[]>(page, 'GET', '/categories');
  const transport = categories.find((c) => c.system_key === 'transport')?.id ?? '';
  expect(transport).not.toBe('');
  // Three times in the last 60 days: the rule's threshold.
  let first: Tx | null = null;
  for (const days of [1, 5, 20]) {
    const created = await api<{ transaction: Tx }>(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: account.id,
      amount: '40',
      merchant_name: 'Metro',
      category_id: transport,
      local_date: daysAgo(days),
    });
    first ??= created.transaction;
  }

  // 1. The suggestion, saved as a pinned favourite.
  await page.goto('/dashboard');
  await expectUi(pageHeading(page, 'Home')).toBeVisible();
  const row = page.getByRole('region', { name: 'Quick add favourites' });
  await row.getByRole('button', { name: /^Save Metro, ₹40\.00, as a favourite/ }).click();
  await expectUi(page.getByText('Saved Metro', { exact: true })).toBeVisible();
  const favourite = row.getByRole('button', { name: /^Record Metro, ₹40\.00, dated today/ });
  await expectUi(favourite).toBeVisible();
  await expectUi(row.getByRole('button', { name: /as a favourite/ })).toHaveCount(0);

  // 2. One tap records it dated today; Undo is the void.
  await favourite.click();
  const notice = page.getByRole('status').filter({ hasText: 'Recorded Metro' });
  await expectUi(notice).toBeVisible();
  const today = todayInKolkata();
  let list = await api<Tx[]>(page, 'GET', `/transactions?type=expense&from=${today}&to=${today}`);
  expect(list).toHaveLength(1);
  await notice.getByRole('button', { name: 'Undo' }).click();
  await expectUi(page.getByText('Metro undone')).toBeVisible();
  list = await api<Tx[]>(
    page,
    'GET',
    `/transactions?type=expense&from=${today}&to=${today}&status=voided`,
  );
  expect(list.map((tx) => tx.status)).toEqual(['voided']);

  // 3. Save a transaction as an amount-less template, then use it from the add form.
  await page.goto(`/transactions/${first?.id ?? ''}`);
  await page.getByRole('button', { name: 'Save as template' }).click();
  const save = page.getByRole('dialog', { name: 'Save as template' });
  await save.getByLabel(/^Name/).fill('Metro ride');
  await save.getByLabel(/Keep the amount/).uncheck();
  await save.getByRole('button', { name: 'Save template' }).click();
  await expectUi(page.getByText('Saved Metro ride as a template')).toBeVisible();
  await page.goto('/transactions/new');
  await expectUi(pageHeading(page, 'Add a transaction')).toBeVisible();
  await page
    .getByRole('region', { name: 'Quick add favourites' })
    .getByRole('button', { name: 'Record Metro ride: enter the amount' })
    .click();
  const ask = page.getByRole('dialog', { name: 'Record Metro ride' });
  await ask.getByLabel(/^Amount/).fill('35');
  await ask.getByRole('button', { name: 'Record', exact: true }).click();
  await expectUi(page.getByRole('status').filter({ hasText: 'Recorded Metro ride' })).toBeVisible();

  // 4. Manage: reorder the favourites (versioned).
  await navigateTo(page, 'Quick Add');
  await expectUi(pageHeading(page, 'Quick Add')).toBeVisible();
  await expectUi(page.getByText('2 of 100 templates · 2 of 8 favourites')).toBeVisible();
  const favourites = page.getByRole('region', { name: 'Favourites' });
  await favourites.getByRole('button', { name: 'Move Metro ride up' }).click();
  await expectUi(favourites.getByRole('listitem').first()).toContainText('Metro ride');
  await expectUi(page.getByRole('region', { name: 'All templates' })).toContainText('Used once');

  // 5. A removed payment method: "Needs fixing", and the full form keeps the valid parts.
  const method = await api<{ id: string }>(page, 'POST', '/payment-methods', {
    kind: 'upi',
    label: 'Old UPI',
  });
  await api(page, 'POST', '/quick-add/templates', {
    name: 'Old UPI chai',
    type: 'expense',
    account_id: account.id,
    category_id: transport,
    merchant_name: 'Chai Stall',
    payment_method_id: method.id,
    amount: '25',
    pin: true,
  });
  await api(page, 'DELETE', `/payment-methods/${method.id}`);
  await page.goto('/dashboard');
  await row.getByRole('button', { name: 'Old UPI chai needs fixing' }).click();
  const fix = page.getByRole('dialog', { name: 'Old UPI chai needs fixing' });
  await expectUi(fix.getByText('Its payment method was removed.')).toBeVisible();
  await fix.getByRole('link', { name: 'Open in the full form' }).click();
  await expectUi(pageHeading(page, 'Add a transaction')).toBeVisible();
  await expectUi(
    page.getByText('Filled in from the template “Old UPI chai”. Check it, then save.'),
  ).toBeVisible();
  await expectUi(page.getByLabel(/^Merchant/)).toHaveValue('Chai Stall');
  await expectUi(page.getByLabel(/^Payment method/)).toHaveValue('');
  await page.goto('/quick-add');
  await expectUi(page.getByText('Needs fixing', { exact: true })).toBeVisible();
});

test('the favourites row stays one row high under the header', async ({ page }) => {
  await newUser(page, 'qaddrow', { name: 'E2E Row' });
  const account = await api<{ id: string }>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '1000',
  });
  for (let i = 0; i < 8; i += 1) {
    await api(page, 'POST', '/quick-add/templates', {
      name: `Favourite number ${i + 1}`,
      type: 'expense',
      account_id: account.id,
      amount: '10',
      pin: true,
    });
  }
  await page.goto('/dashboard');
  await expectUi(pageHeading(page, 'Home')).toBeVisible();
  const row = page.getByRole('region', { name: 'Quick add favourites' });
  await expectUi(row.getByRole('button', { name: /^Record Favourite number 8/ })).toBeAttached();
  const box = await row.boundingBox();
  expect(box?.height ?? 999).toBeLessThan(64);
  // Each pill is a 44 px target and the row scrolls sideways instead of the page.
  const pill = await row.getByRole('button', { name: /^Record Favourite number 1/ }).boundingBox();
  expect(pill?.height ?? 0).toBeGreaterThanOrEqual(44);
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
  const viewport = page.viewportSize();
  expect((box?.y ?? 9999) + (box?.height ?? 0)).toBeLessThan((viewport?.height ?? 0) / 2);
});
