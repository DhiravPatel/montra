import type { Page } from '@playwright/test';
import { openPeerPage } from './support/community';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';
import { expect, test } from './support/test';

/**
 * Shopping Lists (WAVE4 §4) against the local Go API, through the UI. The
 * owner creates a list with an item linked to a Price Book product (its
 * estimate is the last price paid, labelled with its date) and shares it
 * with a friend. Both tick items in their own browser: the friend's tick
 * reaches the owner by the list's short poll, with the friend's name. The
 * owner records the purchase through the usual add-expense form, which
 * comes back to link it once and adds the price paid to the Price Book.
 * A person the list was never shared with gets "not found".
 * Setup (accounts, friendship, a price) goes through the API; nothing is
 * written to the database directly.
 * Run with: E2E_PORT=5204 PW_CHANNEL=chrome pnpm exec playwright test e2e/shopping.spec.ts
 */

interface Created {
  id: string;
}

interface FriendRequest {
  id: string;
  from: { user_id: string };
}

async function befriend(page: Page, peer: Page, fromId: string, toId: string): Promise<void> {
  await api(page, 'POST', '/friend-requests', { user_id: toId });
  const requests = await api<FriendRequest[]>(peer, 'GET', '/friend-requests');
  const request = requests.find((item) => item.from.user_id === fromId);
  expect(request, 'friend request received').toBeTruthy();
  await api(peer, 'POST', `/friend-requests/${request?.id ?? ''}/accept`);
}

function tickBox(page: Page, name: string, ticked: boolean) {
  return page.getByRole('checkbox', { name: `${ticked ? 'Untick' : 'Tick'} ${name}`, exact: true });
}

test('share a list with a friend, tick together, record the purchase once; a stranger gets not found', async ({
  page,
  browser,
}, testInfo) => {
  test.setTimeout(240_000);
  const owner = await newUser(page, 'shopowner', { name: 'Asha Shopper' });
  const friendPage = await openPeerPage(browser, testInfo);
  const strangerPage = await openPeerPage(browser, testInfo);
  try {
    const friend = await newUser(friendPage, 'shopfriend', { name: 'Ravi Friend' });
    await newUser(strangerPage, 'shopstranger', { name: 'Neha Stranger' });
    await befriend(page, friendPage, owner.id, friend.id);
    await api(page, 'POST', '/accounts', {
      name: 'Wallet',
      account_type: 'cash',
      currency: 'INR',
      opening_balance: '5000',
    });
    const milk = await api<Created>(page, 'POST', '/price-book/products', {
      name: 'Milk',
      unit: 'L',
      default_pack_size: '1',
    });
    await api(page, 'POST', `/price-book/products/${milk.id}/points`, {
      paid: '66',
      observed_on: todayInKolkata(),
    });

    // 1. The owner creates the list from the navigation.
    await page.goto('/dashboard');
    await expect(pageHeading(page, 'Home')).toBeVisible();
    await navigateTo(page, 'Shopping lists');
    await expect(pageHeading(page, 'Shopping lists')).toBeVisible();
    await expect(page.getByText('No shopping lists yet')).toBeVisible();
    await page.getByRole('button', { name: 'New list' }).first().click();
    const form = page.getByRole('dialog', { name: 'New shopping list' });
    await form.getByLabel('Name', { exact: true }).fill('Weekly shop');
    await form.getByLabel(/^Store/).fill('Fresh Mart');
    await form.getByRole('button', { name: 'Create list' }).click();
    await expect(pageHeading(page, 'Weekly shop')).toBeVisible();
    const listUrl = page.url();
    const listId = listUrl.split('/').pop() ?? '';
    expect(listId).toMatch(/^[0-9a-f-]{36}$/);

    // 2. Items: Milk from the Price Book suggestion (estimate, last price), Bread typed.
    const add = page.getByRole('form', { name: 'Add an item' });
    await add.getByLabel('Item', { exact: true }).fill('Mil');
    await add.getByRole('button', { name: 'Milk · your Price Book' }).click();
    await add.getByLabel('Quantity', { exact: true }).fill('2');
    await add.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(tickBox(page, 'Milk', false)).toBeVisible();
    await expect(page.getByText(/^estimate, last price · /)).toBeVisible();
    await add.getByLabel('Item', { exact: true }).fill('Bread');
    await add.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(tickBox(page, 'Bread', false)).toBeVisible();
    const totals = page.getByRole('region', { name: 'Totals' });
    await expect(totals).toContainText('132.00');
    await expect(totals).toContainText('1 item has no estimate');

    // 3. Share with the friend.
    await page.getByLabel('Share with a friend').selectOption({ label: 'Ravi Friend' });
    await page.getByRole('button', { name: 'Share', exact: true }).click();
    await expect(page.getByText('Shared with Ravi Friend')).toBeVisible();

    // 4. Both tick: the friend ticks Bread in their browser, the owner ticks Milk.
    await friendPage.goto(`/shopping/${listId}`);
    await expect(pageHeading(friendPage, 'Weekly shop')).toBeVisible();
    await expect(friendPage.getByText('Shared by Asha Shopper')).toBeVisible();
    await tickBox(friendPage, 'Bread', false).click();
    await expect(tickBox(friendPage, 'Bread', true)).toBeVisible();
    await tickBox(page, 'Milk', false).click();
    await expect(tickBox(page, 'Milk', true)).toBeVisible();
    // The friend's tick reaches the owner by the short poll, with the friend's name.
    await expect(page.getByText('Ticked by Ravi Friend')).toBeVisible({ timeout: 20_000 });
    await expect(tickBox(page, 'Bread', true)).toBeVisible();
    await expect(friendPage.getByText('Ticked by Asha Shopper')).toBeVisible({ timeout: 20_000 });

    // 5. A stranger the list was never shared with gets "not found".
    await strangerPage.goto(`/shopping/${listId}`);
    await expect(strangerPage.getByRole('heading', { name: 'List not found' })).toBeVisible();

    // 6. Record the purchase with the usual add-expense form, prefilled with the store.
    await page.getByRole('link', { name: 'Record the purchase' }).click();
    await expect(pageHeading(page, 'Record the purchase')).toBeVisible();
    await page.getByRole('link', { name: 'Record my expense' }).click();
    await expect(pageHeading(page, 'Add a transaction')).toBeVisible();
    await expect(page.getByLabel(/^Merchant or payee/)).toHaveValue('Fresh Mart');
    await page.getByLabel('Amount', { exact: true }).fill('181.50');
    await page.getByRole('button', { name: 'Save transaction' }).click();
    await expect(
      page.getByText('The expense is recorded. Mark the list done to link it.'),
    ).toBeVisible();
    expect(page.url()).toContain('transaction_id=');
    await page.getByLabel(/Price paid for 2 of Milk|Price paid for 2 L of Milk/).fill('136');
    await page.getByRole('button', { name: 'Mark done' }).click();
    await expect(pageHeading(page, 'Weekly shop')).toBeVisible();
    await expect(page.getByText(/^Finished by you on /)).toBeVisible();
    await expect(page.getByRole('link', { name: 'View the expense' })).toBeVisible();

    // The purchase is recorded exactly once, and the price paid is in the Price Book.
    const expenses = await api<{ amount: { amount: string } }[]>(
      page,
      'GET',
      '/transactions?type=expense',
    );
    expect(expenses.filter((tx) => tx.amount.amount === '181.50')).toHaveLength(1);
    const product = await api<{ points: { source: string; paid: { amount: string } }[] }>(
      page,
      'GET',
      `/price-book/products/${milk.id}`,
    );
    expect(
      product.points
        .filter((point) => point.source === 'shopping_list')
        .map((point) => point.paid.amount),
    ).toEqual(['136.00']);
    // The friend sees it done, without the owner's transaction.
    await friendPage.goto(`/shopping/${listId}`);
    await expect(friendPage.getByText(/^Finished by Asha Shopper on /)).toBeVisible();
    await expect(friendPage.getByRole('link', { name: 'View the expense' })).toHaveCount(0);
  } finally {
    await friendPage.context().close();
    await strangerPage.context().close();
  }
});
