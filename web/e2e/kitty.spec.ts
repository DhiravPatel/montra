import type { Page } from '@playwright/test';
import { expect } from './support/test';
import { groupWithMember, test } from './support/groups';
import { newUser, pageHeading, type TestUser } from './support/session';

/**
 * Kitty — Group Pool journey (PENDING_FEATURE §1) against the local Go API
 * with two people. Asha (group owner) starts a kitty that Riya is asked to
 * hold; Riya accepts; Asha reports ₹1,000 and Riya confirms it; Asha adds a
 * ₹400 kitty-paid expense; Riya adds a ₹1,100 one the kitty can't cover and
 * says she paid the extra ₹500 herself (an advance); Riya closes the kitty
 * by usage (she returns ₹250 to Asha), reports it paid, Asha confirms and
 * the kitty is closed. Montra never moves money: everything is recorded.
 *
 * `page` is Asha; `secondPage` is Riya in her own browser context.
 * Run with: E2E_PORT=5201 PW_CHANNEL=chrome pnpm exec playwright test e2e/kitty.spec.ts --project=desktop-chromium
 */

/** A throwaway user (API sign-up, e2e.<timestamp>.kitty<n>@example.com), signed in on Home. */
async function person(page: Page, name: string): Promise<TestUser> {
  const user = await newUser(page, 'kitty', { name });
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  return user;
}

function toast(page: Page, text: string) {
  return page.getByRole('region', { name: 'Notifications' }).getByText(text);
}

test('a kitty: holder accepts, contributions, kitty-paid expenses with an advance, close by usage and settle', async ({
  page,
  secondPage: riya,
}) => {
  test.setTimeout(300_000);
  await person(page, 'Asha Kitty');
  await person(riya, 'Riya Holder');
  const groupId = await groupWithMember(page, riya, { name: 'Goa friends', group_type: 'trip' });

  // Asha starts a kitty that Riya should hold: nothing starts until Riya agrees.
  await page.goto(`/groups/${groupId}/kitties`);
  await expect(pageHeading(page, 'Kitty')).toBeVisible();
  await expect(page.getByText('No kitties yet')).toBeVisible();
  await page.getByRole('link', { name: 'New kitty' }).first().click();
  await expect(pageHeading(page, 'New kitty')).toBeVisible();
  await page.getByLabel('Name', { exact: true }).fill('Goa fuel');
  await page.getByLabel('Holder', { exact: true }).selectOption({ label: 'Riya Holder' });
  await page.getByLabel('Each member puts in').fill('1000');
  await page.getByRole('button', { name: 'Create kitty' }).click();
  await expect(pageHeading(page, 'Goa fuel')).toBeVisible();
  await expect(page.getByText('Waiting for Riya Holder to accept')).toBeVisible();
  const kittyUrl = new URL(page.url()).pathname;

  // Riya sees the card, opens it and accepts holding: collecting starts.
  await riya.goto(`/groups/${groupId}/kitties`);
  await expect(pageHeading(riya, 'Kitty')).toBeVisible();
  await riya.getByRole('link', { name: 'Goa fuel' }).click();
  await expect(pageHeading(riya, 'Goa fuel')).toBeVisible();
  await expect(riya.getByText('You’ve been asked to hold this kitty')).toBeVisible();
  await riya.getByRole('button', { name: 'Accept holding' }).click();
  await expect(toast(riya, 'You’re holding this kitty')).toBeVisible();
  await expect(riya.getByText('Held by You')).toBeVisible();

  // Asha reports her ₹1,000; it doesn't count until Riya confirms it.
  await page.reload();
  await expect(pageHeading(page, 'Goa fuel')).toBeVisible();
  await page.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  const pay = page.getByRole('dialog', { name: 'I’ve paid' });
  await pay.getByLabel('Amount', { exact: true }).fill('1000');
  await pay.getByRole('button', { name: 'Report payment' }).click();
  await expect(toast(page, 'Payment reported. The holder will confirm it.')).toBeVisible();
  await expect(page.getByTestId('cash-on-hand')).toHaveText('₹0.00');

  // Riya confirms it from To confirm: cash on hand is ₹1,000.
  await riya.reload();
  await riya.getByRole('tab', { name: /^Contributions/ }).click();
  await riya.getByRole('button', { name: 'Confirm received', exact: true }).click();
  const confirm = riya.getByRole('dialog', { name: 'Confirm you received it' });
  await confirm.getByRole('button', { name: 'Confirm received', exact: true }).click();
  await expect(toast(riya, 'Contribution confirmed')).toBeVisible();
  await riya.getByRole('tab', { name: 'Overview' }).click();
  await expect(riya.getByTestId('cash-on-hand')).toHaveText('₹1,000.00');

  // Asha adds a ₹400 expense paid by the kitty (shared by both).
  await page.reload();
  await page.getByRole('link', { name: 'Add expense', exact: true }).click();
  await expect(pageHeading(page, 'Add a shared expense')).toBeVisible();
  await expect(page.getByLabel('Paid by', { exact: true })).toHaveValue(/^kitty:/);
  await page.getByLabel('Description', { exact: true }).fill('Fuel');
  await page.getByLabel('Amount', { exact: true }).fill('400');
  await page.getByRole('button', { name: 'Add expense', exact: true }).click();
  const details = page.getByRole('region', { name: 'Details' });
  await expect(details.getByRole('link', { name: 'Goa fuel' })).toBeVisible({ timeout: 15_000 });
  await expect(details.getByText('Kitty', { exact: true })).toBeVisible();
  await page.goto(kittyUrl);
  await expect(page.getByTestId('cash-on-hand')).toHaveText('₹600.00');

  // Riya adds ₹1,100: the kitty has ₹600, so she says she paid the extra ₹500 herself.
  await riya.reload();
  await riya.getByRole('link', { name: 'Add expense', exact: true }).click();
  await expect(pageHeading(riya, 'Add a shared expense')).toBeVisible();
  await expect(riya.getByLabel('Paid by', { exact: true })).toHaveValue(/^kitty:/);
  await riya.getByLabel('Description', { exact: true }).fill('Tolls and dinner');
  await riya.getByLabel('Amount', { exact: true }).fill('1100');
  await riya.getByRole('button', { name: 'Add expense', exact: true }).click();
  const short = riya.getByRole('dialog', {
    name: 'The kitty only has ₹600.00. Did you pay the extra ₹500.00 yourself?',
  });
  await short.getByRole('button', { name: 'Yes, I paid it' }).click();
  await expect(riya.getByText('The holder’s advance:')).toBeVisible({ timeout: 15_000 });
  await expect(riya.getByText('₹500.00').first()).toBeVisible();

  // The kitty: both expenses, no cash left, Riya's ₹500 advance counted.
  await riya.goto(kittyUrl);
  await expect(riya.getByTestId('cash-on-hand')).toHaveText('₹0.00');
  await riya.getByRole('tab', { name: 'Expenses' }).click();
  await expect(riya.getByText('Fuel', { exact: true })).toBeVisible();
  await expect(riya.getByText('Tolls and dinner')).toBeVisible();

  // Riya closes by usage: she returns ₹250 to Asha (Asha put in 1,000 and used 750).
  await riya.getByRole('tab', { name: 'Overview' }).click();
  await riya.getByRole('link', { name: 'Close kitty', exact: true }).click();
  await expect(pageHeading(riya, 'Close plan')).toBeVisible();
  const transfers = riya.getByRole('list').filter({ hasText: 'You return to Asha Kitty' });
  await expect(transfers.getByText('₹250.00')).toBeVisible();
  await expect(riya.getByTestId('plan-sum')).toContainText('₹0.00');
  await riya.getByRole('button', { name: 'How Asha Kitty’s amount was worked out' }).click();
  const working = riya.getByLabel('Arithmetic for Asha Kitty');
  await expect(working.getByText('Put in')).toBeVisible();
  await expect(working.getByText('₹1,000.00')).toBeVisible();
  await riya.getByRole('button', { name: 'Close kitty', exact: true }).click();
  const closeDialog = riya.getByRole('dialog', { name: 'Close this kitty?' });
  await closeDialog.getByRole('button', { name: 'Close kitty', exact: true }).click();
  await expect(toast(riya, 'Closing started. Everyone can see their settle-up.')).toBeVisible();

  // Riya reports the ₹250 paid.
  const riyaSettle = riya.getByRole('region', { name: 'Settle-ups' });
  await riyaSettle.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  const report = riya.getByRole('dialog', { name: 'Report this settle-up paid' });
  await report.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  await expect(toast(riya, 'Reported paid')).toBeVisible();

  // Asha confirms she received it: every settle-up is confirmed and the kitty closes.
  await page.goto(kittyUrl);
  await expect(page.getByText('This kitty is closing', { exact: true })).toBeVisible();
  const ashaSettle = page.getByRole('region', { name: 'Settle-ups' });
  await ashaSettle.getByRole('button', { name: 'Confirm received', exact: true }).click();
  const received = page.getByRole('dialog', { name: 'Confirm you received it' });
  await received.getByRole('button', { name: 'Confirm received', exact: true }).click();
  await expect(toast(page, 'Settle-up confirmed')).toBeVisible();
  await expect(page.getByText('This kitty is closed')).toBeVisible();

  // The group's feed carries the closed kitty's summary card (name and rule from the
  // event summary), linking to the kitty.
  await page.goto(`/groups/${groupId}`);
  const feed = page.getByRole('region', { name: 'Recent activity' });
  await expect(
    feed.getByRole('link', {
      name: 'The kitty “Goa fuel” closed · Returned by usage',
      exact: true,
    }),
  ).toHaveAttribute('href', kittyUrl);
});

/**
 * Beyond the happy path: a member who adds an expense the kitty can't cover
 * is refused, and the shortcut opens the top-up request directly; she pays
 * the top-up, spends, and on closing the holder refunds her and she confirms
 * the refund.
 */
test('a kitty: a refused expense requests a top-up, then a refund on close is confirmed', async ({
  page,
  secondPage: riya,
}) => {
  test.setTimeout(300_000);
  await person(page, 'Asha Pool');
  await person(riya, 'Riya Member');
  const groupId = await groupWithMember(page, riya, {
    name: 'Flat snacks',
    group_type: 'roommates',
  });

  // Asha starts a kitty she holds herself (it collects at once) and puts in ₹500.
  await page.goto(`/groups/${groupId}/kitties/new`);
  await expect(pageHeading(page, 'New kitty')).toBeVisible();
  await page.getByLabel('Name', { exact: true }).fill('Snacks');
  await page.getByLabel('Each member puts in').fill('500');
  await page.getByRole('button', { name: 'Create kitty' }).click();
  await expect(pageHeading(page, 'Snacks')).toBeVisible();
  const kittyUrl = new URL(page.url()).pathname;
  await page.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  const own = page.getByRole('dialog', { name: 'I’ve paid' });
  await own.getByLabel('Amount', { exact: true }).fill('500');
  await own.getByRole('button', { name: 'Report payment' }).click();
  await expect(page.getByTestId('cash-on-hand')).toHaveText('₹500.00');

  // Riya adds ₹800 paid by the kitty: refused, with a shortcut to request a top-up.
  await riya.goto(kittyUrl);
  await expect(pageHeading(riya, 'Snacks')).toBeVisible();
  await riya.getByRole('link', { name: 'Add expense', exact: true }).click();
  await expect(pageHeading(riya, 'Add a shared expense')).toBeVisible();
  await expect(riya.getByLabel('Paid by', { exact: true })).toHaveValue(/^kitty:/);
  await riya.getByLabel('Description', { exact: true }).fill('Biscuits');
  await riya.getByLabel('Amount', { exact: true }).fill('800');
  await riya.getByRole('button', { name: 'Add expense', exact: true }).click();
  const refused = riya.getByRole('dialog', { name: 'The kitty doesn’t have enough cash' });
  await expect(refused).toBeVisible();
  await refused.getByRole('link', { name: 'Request top-up', exact: true }).click();

  // The shortcut opens the top-up request on the kitty: preview, then send.
  const topUp = riya.getByRole('dialog', { name: 'Request a top-up' });
  await expect(topUp).toBeVisible();
  await expect(riya).toHaveURL(new RegExp(`${kittyUrl}$`));
  await topUp.getByLabel('Total to collect').fill('1000');
  await topUp.getByRole('button', { name: 'Preview shares', exact: true }).click();
  await expect(topUp.getByText('Each person’s share')).toBeVisible();
  await expect(topUp.getByText('₹500.00')).toHaveCount(2);
  await topUp.getByRole('button', { name: 'Send request', exact: true }).click();
  await expect(toast(riya, 'Top-up requested')).toBeVisible();

  // Riya reports ₹1,000 (her pledge and her top-up share); Asha confirms it.
  await riya.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  const pay = riya.getByRole('dialog', { name: 'I’ve paid' });
  await pay.getByLabel('Amount', { exact: true }).fill('1000');
  await pay.getByRole('button', { name: 'Report payment' }).click();
  await expect(toast(riya, 'Payment reported. The holder will confirm it.')).toBeVisible();
  await page.reload();
  await page.getByRole('tab', { name: /^Contributions/ }).click();
  await page.getByRole('button', { name: 'Confirm received', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: 'Confirm you received it' });
  await confirm.getByRole('button', { name: 'Confirm received', exact: true }).click();
  await expect(toast(page, 'Contribution confirmed')).toBeVisible();
  await page.getByRole('tab', { name: 'Overview' }).click();
  await expect(page.getByTestId('cash-on-hand')).toHaveText('₹1,500.00');

  // Now the kitty covers Riya's ₹800 (₹400 each).
  await riya.goto(kittyUrl);
  await riya.getByRole('link', { name: 'Add expense', exact: true }).click();
  await expect(pageHeading(riya, 'Add a shared expense')).toBeVisible();
  await riya.getByLabel('Description', { exact: true }).fill('Biscuits');
  await riya.getByLabel('Amount', { exact: true }).fill('800');
  await riya.getByRole('button', { name: 'Add expense', exact: true }).click();
  const details = riya.getByRole('region', { name: 'Details' });
  await expect(details.getByRole('link', { name: 'Snacks' })).toBeVisible({ timeout: 15_000 });

  // Asha closes by usage: she refunds ₹600 to Riya (put in 1,000, used 400).
  await page.goto(kittyUrl);
  await expect(page.getByTestId('cash-on-hand')).toHaveText('₹700.00');
  await page.getByRole('link', { name: 'Close kitty', exact: true }).click();
  await expect(pageHeading(page, 'Close plan')).toBeVisible();
  const transfers = page.getByRole('list').filter({ hasText: 'You return to Riya Member' });
  await expect(transfers.getByText('₹600.00')).toBeVisible();
  await expect(page.getByTestId('plan-sum')).toContainText('₹0.00');
  await page.getByRole('button', { name: 'Close kitty', exact: true }).click();
  const closeDialog = page.getByRole('dialog', { name: 'Close this kitty?' });
  await closeDialog.getByRole('button', { name: 'Close kitty', exact: true }).click();
  await expect(toast(page, 'Closing started. Everyone can see their settle-up.')).toBeVisible();
  const ashaSettle = page.getByRole('region', { name: 'Settle-ups' });
  await ashaSettle.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  const report = page.getByRole('dialog', { name: 'Report this settle-up paid' });
  await report.getByRole('button', { name: 'I’ve paid', exact: true }).click();
  await expect(toast(page, 'Reported paid')).toBeVisible();

  // Riya confirms the refund she received: the kitty closes.
  await riya.goto(kittyUrl);
  await expect(riya.getByText('This kitty is closing', { exact: true })).toBeVisible();
  const riyaSettle = riya.getByRole('region', { name: 'Settle-ups' });
  await riyaSettle.getByRole('button', { name: 'Confirm received', exact: true }).click();
  const received = riya.getByRole('dialog', { name: 'Confirm you received it' });
  await received.getByRole('button', { name: 'Confirm received', exact: true }).click();
  await expect(toast(riya, 'Settle-up confirmed')).toBeVisible();
  await expect(riya.getByText('This kitty is closed')).toBeVisible();
});
