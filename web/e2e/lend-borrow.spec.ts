import type { Page } from '@playwright/test';
import { test as base, expect } from './support/test';
import { openPeerPage } from './support/community';
import { api, navigateTo, newUser, pageHeading, type TestUser } from './support/session';

/**
 * Lend & Borrow journey (PENDING_FEATURE §2) against the local Go API with
 * two people: A records a loan shared with friend B, B confirms it, B
 * reports a repayment, A confirms it and the remaining amount updates, A
 * sends a reminder, and A's private note is never shown to B. Montra never
 * moves money: everything here is recorded by the two people.
 *
 * `page` is the lender (A); `peer` is the borrower (B) in a separate
 * browser context with the same device settings.
 * Run with: E2E_PORT=5199 PW_CHANNEL=chrome pnpm exec playwright test e2e/lend-borrow.spec.ts --project=desktop-chromium
 */
const test = base.extend<{ peer: Page }>({
  peer: async ({ browser }, provide, testInfo) => {
    const peer = await openPeerPage(browser, testInfo);
    await provide(peer);
    await peer.context().close();
  },
});

/** A throwaway user (API sign-up, e2e.<timestamp>.iou<n>@example.com), signed in on Home. */
async function person(page: Page, name: string): Promise<TestUser> {
  const user = await newUser(page, 'iou', { name });
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  return user;
}

test('a shared loan: confirm, repay, confirm the repayment, remind, and keep the note private', async ({
  page,
  peer,
}) => {
  test.setTimeout(240_000);
  const lender = await person(page, 'Asha Lender');
  const borrower = await person(peer, 'Ravi Borrower');

  // Friends (setup, not the subject): A asks, B's own request accepts it.
  await api(page, 'POST', '/friend-requests', { user_id: borrower.id });
  await api(peer, 'POST', '/friend-requests', { user_id: lender.id });

  // A records money lent to friend B, with a private note and shared terms.
  await navigateTo(page, 'Lend & Borrow');
  await expect(pageHeading(page, 'Lend & Borrow')).toBeVisible();
  await page.getByRole('button', { name: 'New', exact: true }).first().click();
  await page.getByRole('menuitem', { name: 'I lent money' }).click();
  await expect(pageHeading(page, 'I lent money')).toBeVisible();
  await page.getByLabel('Friend', { exact: true }).selectOption({ label: 'Ravi Borrower' });
  await page.getByLabel('Amount', { exact: true }).fill('10000');
  await page.getByLabel(/^Shared terms/).fill('Back before Diwali.');
  await page.getByLabel(/^Private note/).fill('Secret note only Asha sees');
  await page.getByRole('button', { name: 'Send for confirmation' }).click();
  await expect(pageHeading(page, 'Money lent to Ravi Borrower')).toBeVisible();
  await expect(page.getByText('Waiting for Ravi Borrower to confirm')).toBeVisible();
  await expect(page.getByText('Secret note only Asha sees')).toBeVisible();
  const iouUrl = page.url();

  // B sees it waiting, opens it and confirms. A's private note is not there.
  await peer.goto('/lend-borrow');
  await expect(pageHeading(peer, 'Lend & Borrow')).toBeVisible();
  const row = peer.getByRole('listitem').filter({ hasText: 'Asha Lender' });
  await expect(row.getByText('Waiting for you: confirm the loan')).toBeVisible();
  await row.getByRole('link', { name: 'Asha Lender' }).click();
  await expect(pageHeading(peer, 'Money borrowed from Asha Lender')).toBeVisible();
  await expect(peer.getByText('Back before Diwali.')).toBeVisible();
  await expect(peer.getByText('Secret note only Asha sees')).toHaveCount(0);
  await peer.getByRole('button', { name: 'Confirm', exact: true }).click();
  const confirm = peer.getByRole('dialog', { name: 'Confirm the loan' });
  await confirm.getByRole('button', { name: 'Confirm', exact: true }).click();
  await expect(peer.getByText('Loan confirmed')).toBeVisible();

  // B reports a repayment: it waits for the lender.
  await peer.getByRole('button', { name: 'Record repayment' }).click();
  const repay = peer.getByRole('dialog', { name: 'Record a repayment' });
  await repay.getByLabel('Amount repaid').fill('2500');
  await repay.getByLabel(/^How it was paid/).fill('UPI');
  await repay.getByRole('button', { name: 'Record repayment' }).click();
  await expect(peer.getByText('Repayment recorded. It counts once they confirm it.')).toBeVisible();
  await expect(
    peer.getByText('Waiting for the lender to confirm. It doesn’t count until then.'),
  ).toBeVisible();

  // A confirms the repayment; what remains goes down to ₹7,500.00.
  await page.goto(iouUrl);
  await expect(pageHeading(page, 'Money lent to Ravi Borrower')).toBeVisible();
  await page.getByRole('button', { name: 'Confirm repayment' }).click();
  const confirmRepayment = page.getByRole('dialog', { name: 'Confirm this repayment' });
  await confirmRepayment.getByRole('button', { name: 'Confirm repayment' }).click();
  await expect(
    page.getByRole('region', { name: 'Notifications' }).getByText('Repayment confirmed'),
  ).toBeVisible();
  const details = page.getByRole('region', { name: 'Loan' });
  await expect(details.getByText('₹7,500.00')).toBeVisible();

  // A sends one reminder; the next one has to wait a week.
  await page.getByRole('button', { name: 'Send a reminder' }).click();
  await expect(
    page.getByRole('region', { name: 'Notifications' }).getByText('Reminder sent'),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Send a reminder' })).toBeDisabled();
  await expect(page.getByText(/^You can send the next reminder after/)).toBeVisible();

  // B sees the same remaining amount and the reminder, still without A's note.
  await peer.reload();
  await expect(pageHeading(peer, 'Money borrowed from Asha Lender')).toBeVisible();
  await expect(peer.getByRole('region', { name: 'Loan' }).getByText('₹7,500.00')).toBeVisible();
  await expect(
    peer.getByRole('region', { name: 'History' }).getByText('Reminder sent'),
  ).toBeVisible();
  await expect(peer.getByText('Secret note only Asha sees')).toHaveCount(0);
});

test('a shared item loan: the other person confirms it, details change only by proposal, and it comes back', async ({
  page,
  peer,
}) => {
  test.setTimeout(240_000);
  const lender = await person(page, 'Meera Lender');
  const borrower = await person(peer, 'Kabir Borrower');
  await api(page, 'POST', '/friend-requests', { user_id: borrower.id });
  await api(peer, 'POST', '/friend-requests', { user_id: lender.id });

  // A lends a ladder to friend B: shared, waiting for B to confirm.
  await page.goto('/lend-borrow?tab=things');
  await expect(pageHeading(page, 'Lend & Borrow')).toBeVisible();
  await page.getByRole('button', { name: 'New', exact: true }).first().click();
  await page.getByRole('menuitem', { name: 'I lent something' }).click();
  await page.getByLabel('Friend', { exact: true }).selectOption({ label: 'Kabir Borrower' });
  await page.getByLabel('What is it?', { exact: true }).fill('Garden ladder');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(pageHeading(page, 'Garden ladder')).toBeVisible();
  await expect(page.getByText('Waiting for Kabir Borrower to confirm')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
  const itemUrl = page.url();

  // B, the one who did not record it, confirms having it.
  await peer.goto('/lend-borrow?tab=things');
  const row = peer.getByRole('listitem').filter({ hasText: 'Garden ladder' });
  await expect(row.getByText('Waiting for you: confirm you have it')).toBeVisible();
  await row.getByRole('link', { name: 'Garden ladder' }).click();
  await expect(pageHeading(peer, 'Garden ladder')).toBeVisible();
  await expect(peer.getByText('Do you have it?')).toBeVisible();
  await peer.getByRole('button', { name: 'Yes, I have it' }).click();
  await expect(peer.getByText('Thanks for confirming')).toBeVisible();
  await expect(peer.getByText('You confirmed it')).toBeVisible();

  // Confirmed: A no longer edits the shared details directly; a change is proposed.
  await page.goto(itemUrl);
  await expect(page.getByText('They confirmed they have it')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Propose a change' })).toBeVisible();

  // A marks it returned in fair condition; B sees it returned.
  await page.getByRole('button', { name: 'Mark returned' }).click();
  const returned = page.getByRole('dialog', { name: 'Mark it returned' });
  await returned.getByRole('radio', { name: 'Fair', exact: true }).check();
  await returned.getByRole('button', { name: 'Mark returned' }).click();
  await expect(
    page.getByRole('region', { name: 'Notifications' }).getByText('Marked returned'),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Mark returned' })).toHaveCount(0);
  await peer.reload();
  await expect(pageHeading(peer, 'Garden ladder')).toBeVisible();
  await expect(peer.getByText('Returned', { exact: true }).first()).toBeVisible();
  await expect(
    peer.getByRole('region', { name: 'History' }).getByText('Confirmed they have it'),
  ).toBeVisible();

  // B records something borrowed from A: A (the lender) confirms they lent it, not B.
  await peer.goto('/lend-borrow?tab=things');
  await peer.getByRole('button', { name: 'New', exact: true }).first().click();
  await peer.getByRole('menuitem', { name: 'I borrowed something' }).click();
  await peer.getByLabel('Friend', { exact: true }).selectOption({ label: 'Meera Lender' });
  await peer.getByLabel('What is it?', { exact: true }).fill('Camping stove');
  await peer.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(pageHeading(peer, 'Camping stove')).toBeVisible();
  await expect(peer.getByRole('button', { name: /^Yes, I/ })).toHaveCount(0);
  await page.goto('/lend-borrow?tab=things');
  const lentRow = page.getByRole('listitem').filter({ hasText: 'Camping stove' });
  await expect(lentRow.getByText('Waiting for you: confirm you lent it')).toBeVisible();
  await lentRow.getByRole('link', { name: 'Camping stove' }).click();
  await page.getByRole('button', { name: 'Yes, I lent it' }).click();
  await expect(page.getByText('Thanks for confirming')).toBeVisible();
});
