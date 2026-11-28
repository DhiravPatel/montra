import type { Page } from '@playwright/test';
import { expect } from './support/test';
import { csvFile } from './support/files';
import { groupWithMember, test } from './support/groups';
import { api, newUser, pageHeading, type TestUser } from './support/session';

/**
 * Import from Splitwise (WAVE3_FEATURES §7) against the local Go API with
 * two people. Asha (group owner) uploads a synthetic Splitwise group export
 * whose member columns are both people's display names: Montra suggests
 * both matches, the preview shows every balance equal to the file's Total
 * balance row, and the import gives Asha ₹50.00 owed and Riya ₹50.00 to
 * pay. Asha then undoes the import from the history and the group is
 * settled again.
 *
 * `page` is Asha; `secondPage` is Riya in her own browser context.
 * Run with: E2E_PORT=5212 PW_CHANNEL=chrome pnpm exec playwright test e2e/splitwise-import.spec.ts --project=desktop-chromium
 */

/** A throwaway user (API sign-up, e2e.<timestamp>.splitwise<n>@example.com), signed in on Home. */
async function person(page: Page, name: string): Promise<TestUser> {
  const user = await newUser(page, 'splitwise', { name });
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  return user;
}

function toast(page: Page, text: string) {
  return page.getByRole('region', { name: 'Notifications' }).getByText(text);
}

function yourBalance(page: Page) {
  return page.getByRole('region', { name: 'Your balance' });
}

test('import a Splitwise export with matching totals, see the balances, then undo it', async ({
  page,
  secondPage: riya,
}) => {
  test.setTimeout(300_000);
  const asha = 'Asha Splitter';
  const riyaName = 'Riya Splitter';
  await person(page, asha);
  await person(riya, riyaName);
  const groupId = await groupWithMember(page, riya, {
    name: 'Flat from Splitwise',
    group_type: 'roommates',
  });

  // Each member cell is that member's net for the row (paid − owed); the
  // Total balance row equals the column sums: Asha +50.00, Riya −50.00.
  const fileName = `splitwise-${Date.now()}.csv`;
  const file = csvFile(fileName, [
    ['Date', 'Description', 'Category', 'Cost', 'Currency', asha, riyaName],
    ['2026-01-05', 'Groceries', 'Groceries', '600.00', 'INR', '300.00', '-300.00'],
    ['2026-01-10', 'Dinner', 'Dining out', '400.00', 'INR', '-200.00', '200.00'],
    ['2026-01-15', 'Payment', 'Payment', '50.00', 'INR', '-50.00', '50.00'],
    ['2026-01-31', 'Total balance', ' ', ' ', 'INR', '50.00', '-50.00'],
  ]);

  // Asha opens the import from the group page and uploads the export.
  await page.goto(`/groups/${groupId}`);
  await page.getByRole('link', { name: 'Import from Splitwise', exact: true }).click();
  await expect(pageHeading(page, 'Import from Splitwise')).toBeVisible();
  await expect(page.getByText('No imports yet')).toBeVisible();
  await page.getByRole('button', { name: 'New import' }).first().click();
  await page.getByLabel('Splitwise export (CSV)', { exact: true }).setInputFiles(file);
  await page.getByRole('button', { name: 'Upload and read' }).click();

  // Both names are suggested (exact display names) and already chosen.
  await expect(
    page.getByRole('heading', { name: 'Match each Splitwise name to a member' }),
  ).toBeVisible({ timeout: 60_000 });
  await expect(page.getByText('Suggested', { exact: true })).toHaveCount(2);
  const ashaSelect = page.getByLabel(`Group member for “${asha}”`, { exact: true });
  const riyaSelect = page.getByLabel(`Group member for “${riyaName}”`, { exact: true });
  await expect(ashaSelect.locator('option:checked')).toHaveText(asha);
  await expect(riyaSelect.locator('option:checked')).toHaveText(riyaName);
  await page.getByRole('button', { name: 'Save and continue' }).click();

  // The preview: counts, and every member's rebuilt balance equals the file.
  await expect(page.getByRole('heading', { name: 'What will be imported' })).toBeVisible();
  await expect(page.getByTestId('count-expenses')).toHaveText('2');
  await expect(page.getByTestId('count-payments')).toHaveText('1');
  await expect(page.getByText('Every balance matches the file')).toBeVisible();
  const checks = page.getByRole('table', { name: 'Balances in INR' });
  await expect(checks.getByText('Matches', { exact: true })).toHaveCount(2);
  const ashaRow = checks.getByRole('row').filter({
    has: page.getByRole('rowheader', { name: new RegExp(`^${asha}`) }),
  });
  await expect(ashaRow).toContainText('₹50.00');

  await page.getByRole('button', { name: 'Import 3 records' }).click();
  await expect(page.getByRole('heading', { name: 'Imported 3 records' })).toBeVisible({
    timeout: 30_000,
  });
  await expect(toast(page, 'Imported 3 records from Splitwise')).toBeVisible();

  // The group's balances: Asha is owed ₹50.00 and Riya owes ₹50.00.
  await page.getByRole('link', { name: 'Open the group', exact: true }).click();
  await expect(yourBalance(page).getByText('You are owed')).toBeVisible();
  await expect(yourBalance(page).getByText('₹50.00')).toBeVisible();
  const feed = page.getByRole('region', { name: 'Recent activity' });
  await expect(feed.getByText('You imported 3 records from Splitwise')).toBeVisible();
  await riya.goto(`/groups/${groupId}`);
  await expect(yourBalance(riya).getByText('You owe', { exact: true })).toBeVisible();
  await expect(yourBalance(riya).getByText('₹50.00')).toBeVisible();

  // The imported expenses carry the badge.
  await page.goto(`/groups/${groupId}/expenses`);
  await expect(page.getByText('Imported from Splitwise').first()).toBeVisible();

  // Asha undoes the import from the history: the group is settled again.
  await page.goto(`/groups/${groupId}/splitwise-import`);
  await expect(pageHeading(page, 'Import from Splitwise')).toBeVisible();
  await page.getByRole('button', { name: `Undo the import of ${fileName}` }).click();
  const dialog = page.getByRole('dialog', { name: 'Undo this import?' });
  await dialog.getByRole('button', { name: 'Undo import' }).click();
  await expect(toast(page, 'Import undone (3 records)')).toBeVisible();
  await expect(
    page.getByRole('list', { name: 'Import history' }).getByText('Undone', { exact: true }),
  ).toBeVisible();

  await page.goto(`/groups/${groupId}`);
  await expect(yourBalance(page).getByText('You’re all settled up')).toBeVisible();
});

test('an unreadable file and an unmatched name are explained; members read only; non-members get not found', async ({
  page,
  secondPage: riya,
}) => {
  test.setTimeout(300_000);
  const asha = 'Asha Checker';
  const riyaName = 'Riya Checker';
  await person(page, asha);
  await person(riya, riyaName);
  const groupId = await groupWithMember(page, riya, {
    name: 'Flat with checks',
    group_type: 'roommates',
  });

  // Asha opens a new import by its link (group ID only) and uploads a bank
  // statement instead of a Splitwise export: the reason is explained.
  await page.goto(`/groups/${groupId}/splitwise-import?new=1`);
  await expect(page.getByRole('heading', { name: 'Upload the Splitwise export' })).toBeVisible();
  const input = page.getByLabel('Splitwise export (CSV)', { exact: true });
  await input.setInputFiles(
    csvFile(`statement-${Date.now()}.csv`, [
      ['Date', 'Narration', 'Amount'],
      ['2026-01-05', 'Coffee', '120.00'],
    ]),
  );
  await page.getByRole('button', { name: 'Upload and read' }).click();
  await expect(
    page.getByText(
      'This isn’t a Splitwise group export. The header must be Date, Description, Category, Cost, Currency and then one column per member.',
    ),
  ).toBeVisible({ timeout: 60_000 });

  // A real export with someone who isn't in the group: who to invite first.
  await input.setInputFiles(
    csvFile(`splitwise-${Date.now()}.csv`, [
      ['Date', 'Description', 'Category', 'Cost', 'Currency', asha, 'Kabir Outsider'],
      ['2026-02-01', 'Snacks', 'Groceries', '100.00', 'INR', '50.00', '-50.00'],
      ['2026-02-28', 'Total balance', ' ', ' ', 'INR', '50.00', '-50.00'],
    ]),
  );
  await page.getByRole('button', { name: 'Upload and read' }).click();
  await expect(
    page.getByRole('heading', { name: 'Match each Splitwise name to a member' }),
  ).toBeVisible({ timeout: 60_000 });
  await expect(page.getByText('Suggested', { exact: true })).toHaveCount(1);
  await expect(page.getByText('1 name isn’t matched yet')).toBeVisible();
  await expect(page.getByText('Not matched: Kabir Outsider.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Invite people to the group' })).toBeVisible();
  await page.getByRole('button', { name: 'Save and continue' }).click();
  await expect(page.getByText('Match every name to a member to continue.')).toBeVisible();

  // Asha discards the draft; it stays in the history as discarded.
  await page.getByRole('button', { name: 'Discard draft' }).click();
  const discard = page.getByRole('dialog', { name: 'Discard this draft?' });
  await discard.getByRole('button', { name: 'Discard draft' }).click();
  await expect(toast(page, 'Draft discarded')).toBeVisible();
  const history = page.getByRole('list', { name: 'Import history' });
  await expect(history.getByText('Discarded', { exact: true })).toBeVisible();

  // Riya (a member) reaches the history from the group and reads it only.
  await riya.goto(`/groups/${groupId}`);
  await riya.getByRole('link', { name: 'Import from Splitwise', exact: true }).click();
  await expect(pageHeading(riya, 'Import from Splitwise')).toBeVisible();
  await expect(
    riya.getByText('Imports from Splitwise into this group. Only group admins can import or undo.'),
  ).toBeVisible();
  await expect(
    riya.getByRole('list', { name: 'Import history' }).getByText('Discarded', { exact: true }),
  ).toBeVisible();
  await expect(riya.getByRole('button', { name: 'New import' })).toHaveCount(0);
  await expect(riya.getByRole('button', { name: /^Undo/ })).toHaveCount(0);
  await riya.goto(`/groups/${groupId}/splitwise-import?new=1`);
  await expect(riya.getByText('Only group admins can import from Splitwise.')).toBeVisible();
  await expect(riya.getByLabel('Splitwise export (CSV)', { exact: true })).toHaveCount(0);

  // A group Riya isn't in answers not found, without its name.
  const solo = await api<{ id: string }>(page, 'POST', '/groups', {
    name: 'Asha only',
    group_type: 'friends',
    base_currency: 'INR',
    timezone: 'Asia/Kolkata',
    default_split_method: 'equal',
    simplify_debts: true,
    allow_member_invites: false,
    require_join_approval: false,
  });
  await riya.goto(`/groups/${solo.id}/splitwise-import`);
  await expect(riya.getByRole('heading', { name: 'Group not found' })).toBeVisible();
  await expect(riya.getByText('Asha only')).toHaveCount(0);
});
