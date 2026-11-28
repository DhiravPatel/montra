import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { openPeerPage } from './support/community';
import { api, navigateTo, newUser, pageHeading } from './support/session';

/**
 * Think Twice (PENDING_FEATURE §4) against the local Go API: add an item
 * with the live wait preview, ask a friend (who answers 👎 seeing only the
 * shared fields), buy now anyway (confirmed, impulse), skip a second item
 * whose wait has ended (Kept) and read the stats.
 *
 * A wait lasts at least an hour, so the second item's wait is ended through
 * the API's development/test-only hook `POST
 * /test-hooks/think-twice/items/{id}/end-wait` (the caller's own waiting
 * items only). The hook exists only when the API runs with
 * TEST_HOOKS_ENABLED=true, which the API refuses outside APP_ENV
 * development or test; scripts/ci/e2e-stack.sh and backend/.env.local set
 * it. The journey never writes to the database.
 */

interface Item {
  id: string;
}

interface FriendRequest {
  id: string;
}

/** Ends one of the signed-in person's waits now (the decision is then due). */
async function endWait(page: Page, itemId: string): Promise<void> {
  try {
    const item = await api<{ status: string }>(
      page,
      'POST',
      `/test-hooks/think-twice/items/${encodeURIComponent(itemId)}/end-wait`,
    );
    expect(item.status, 'the wait ended').toBe('ready_to_decide');
  } catch (error) {
    throw new Error(
      'Ending a Think Twice wait needs the API test hooks: start the API with ' +
        'TEST_HOOKS_ENABLED=true (APP_ENV development or test). A 404 from ' +
        '/test-hooks/think-twice/items/{id}/end-wait means they are off.',
      { cause: error },
    );
  }
}

/** Two people who are friends (setup through the API). */
async function befriend(owner: Page, friend: Page, friendId: string): Promise<void> {
  await api(owner, 'POST', '/friend-requests', { user_id: friendId });
  const requests = await api<FriendRequest[]>(friend, 'GET', '/friend-requests');
  const request = requests[0];
  expect(request, 'friend request received').toBeTruthy();
  await api(friend, 'POST', `/friend-requests/${request?.id ?? ''}/accept`);
}

test('add with a live wait, ask a friend, buy now anyway, skip into Kept and read the stats', async ({
  page,
  browser,
}, testInfo) => {
  await newUser(page, 'wish', { name: 'E2E Wisher' });
  const peer = await openPeerPage(browser, testInfo);
  try {
    const buddy = await newUser(peer, 'wishbuddy', { name: 'E2E Buddy' });
    await befriend(page, peer, buddy.id);

    // Add: the rule's wait is shown live while typing (default tiers: ₹10,000+ waits 7 days).
    await page.goto('/dashboard');
    await expect(pageHeading(page, 'Home')).toBeVisible();
    await navigateTo(page, 'Think Twice');
    await expect(pageHeading(page, 'Think Twice')).toBeVisible();
    await page.getByRole('link', { name: 'Add an item', exact: true }).first().click();
    await expect(pageHeading(page, 'Add to Think Twice')).toBeVisible();
    await page.getByLabel('What do you want?').fill('Noise-cancelling headphones');
    await page.getByLabel(/^Price/).fill('20000');
    await page.getByLabel(/^Why I want it/).fill('My old pair broke');
    await expect(page.getByText('Your cooling-off rule: wait 7 days.')).toBeVisible();
    await expect(page.getByText(/^You’ll decide on /).first()).toBeVisible();
    await page.getByRole('button', { name: 'Add and start waiting', exact: true }).click();
    await expect(pageHeading(page, 'Noise-cancelling headphones')).toBeVisible();
    await expect(page.getByText(/^Decide in /)).toBeVisible();
    const itemUrl = page.url();

    // Ask the friend; they see only the shared fields and answer 👎.
    const opinion = page.getByRole('region', { name: 'A friend’s opinion' });
    await opinion.getByLabel('Friend').selectOption({ label: 'E2E Buddy' });
    await opinion.getByLabel(/Share why I want it/).check();
    await opinion.getByRole('button', { name: 'Ask for their opinion', exact: true }).click();
    await expect(opinion.getByText('You asked E2E Buddy. Waiting for their answer.')).toBeVisible();

    await peer.goto('/think-twice/buddy');
    await expect(pageHeading(peer, 'Asked for my opinion')).toBeVisible();
    await peer.getByRole('link', { name: 'Noise-cancelling headphones' }).click();
    await expect(pageHeading(peer, 'E2E Wisher wants your opinion')).toBeVisible();
    await expect(peer.getByText('My old pair broke')).toBeVisible();
    await peer.getByRole('radio', { name: '👎 No, skip it' }).check();
    await peer.getByLabel(/^Comment/).fill('Your old pair can be repaired');
    await peer.getByRole('button', { name: 'Send answer', exact: true }).click();
    await expect(peer.getByText('Answer sent')).toBeVisible();

    await page.goto(itemUrl);
    await expect(opinion.getByText('👎 No, skip it')).toBeVisible();
    await expect(opinion.getByText('Your old pair can be repaired')).toBeVisible();

    // Buy now anyway: confirmed first, then marked impulse.
    await page.getByRole('button', { name: 'Buy now anyway', exact: true }).click();
    const confirm = page.getByRole('dialog', { name: 'Buy before the wait ends?' });
    await expect(confirm.getByText('You set a 7-day wait. Buy now?')).toBeVisible();
    await confirm.getByRole('button', { name: 'Buy now', exact: true }).click();
    await expect(page.getByText('Marked as bought (impulse)')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Worth it?' })).toBeVisible();
    await expect(page.getByRole('region', { name: 'The purchase' })).toBeVisible();

    // A second item whose wait has ended: decide to skip it (Kept).
    const lamp = await api<Item>(page, 'POST', '/think-twice/items', {
      name: 'Desk lamp',
      price: '4500.00',
    });
    await endWait(page, lamp.id);
    await page.goto('/think-twice?tab=decide');
    await page.getByRole('link', { name: 'Decide now', exact: true }).click();
    await expect(pageHeading(page, 'Decide: Desk lamp')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Budget check' })).toBeVisible();
    await expect(page.getByRole('region', { name: 'Before your next income' })).toBeVisible();
    await page.getByRole('button', { name: 'Skip', exact: true }).click();
    const skip = page.getByRole('dialog', { name: 'Skip this purchase?' });
    await expect(skip.getByText('₹4,500.00 will be added to Kept.')).toBeVisible();
    await skip.getByRole('button', { name: 'Skip it', exact: true }).click();
    await expect(pageHeading(page, 'Desk lamp')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Kept' }).getByText('₹4,500.00')).toBeVisible();

    // Stats: Kept per currency, and the decisions counted.
    await page.getByRole('link', { name: 'Think Twice', exact: true }).first().click();
    await page
      .getByRole('navigation', { name: 'Think Twice' })
      .getByRole('link', { name: 'Stats' })
      .click();
    await expect(pageHeading(page, 'Think Twice stats')).toBeVisible();
    const kept = page.getByRole('table', { name: 'Kept per currency' });
    await expect(kept.getByRole('row', { name: /INR/ })).toContainText('₹4,500.00');
    const decisions = page.getByRole('region', { name: 'Decisions' });
    await expect(decisions.getByText('Bought before the wait ended')).toBeVisible();
    await expect(
      page.getByText('Kept is money you decided not to spend on items you listed.', {
        exact: false,
      }),
    ).toBeVisible();
  } finally {
    await peer.context().close();
  }
});
