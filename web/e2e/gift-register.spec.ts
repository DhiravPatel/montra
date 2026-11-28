import { readFile } from 'node:fs/promises';
import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { openPeerPage } from './support/community';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Shagun & Gift Register (PENDING_FEATURE §3) against the local Go API,
 * driven through the UI (history is set up through the API, never the
 * database): their event with a host family, the reciprocity card (a
 * record, never owe/due/debt) and "Why this number", Mark given pre-filled
 * with the planned amount, our own event with keyboard-only envelope entry,
 * the cash count with a difference and the deposit, a season budget and a
 * CSV export. A second journey shares the register: the owner invites a
 * friend as co-editor, the friend accepts in their inbox and edits a gift,
 * the owner removes them (access ends at once), then edits and voids a gift
 * (kept in the history, counted nowhere).
 *
 * Run with: E2E_PORT=5199 PW_CHANNEL=chrome pnpm exec playwright test e2e/gift-register.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

interface FriendRequest {
  id: string;
  from: { user_id: string };
}

interface ListedGift {
  id: string;
  voided: boolean;
  void_reason?: string;
  note?: string;
  amount: { amount: string };
}

/** Two people become friends (setup through the API): a request, accepted by the other. */
async function befriend(page: Page, peer: Page, fromId: string, toId: string): Promise<void> {
  await api(page, 'POST', '/friend-requests', { user_id: toId });
  const requests = await api<FriendRequest[]>(peer, 'GET', '/friend-requests');
  const request = requests.find((item) => item.from.user_id === fromId);
  expect(request, 'friend request received').toBeTruthy();
  await api(peer, 'POST', `/friend-requests/${request?.id ?? ''}/accept`);
}

function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

test('plan a gift from history, count envelopes with the keyboard, deposit, budget a season and export', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'gift', { name: 'Asha Gifts' });
  const today = todayInKolkata();
  const theirDate = addDays(today, 20);
  const ourDate = addDays(today, 5);
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Shagun cash',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '0.00',
  });

  // History (setup through the API): the Sharma family gave ₹2,101 at our wedding.
  const sharma = await api<Created>(page, 'POST', '/gift-register/families', {
    name: 'Sharma family',
    relation: 'relative',
    city: 'Jaipur',
  });
  const wedding = await api<Created>(page, 'POST', '/gift-register/events', {
    title: 'Our wedding',
    event_type: 'wedding',
    event_date: addDays(today, -400),
    side: 'ours',
  });
  await api(page, 'POST', '/gift-register/gifts', {
    direction: 'received',
    family_id: sharma.id,
    event_id: wedding.id,
    amount: '2101.00',
  });

  // Their event through the UI, with the host family picked from autocomplete.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Gift register');
  await expect(pageHeading(page, 'Gift register')).toBeVisible();
  await page.getByRole('link', { name: 'Add an event' }).first().click();
  await expect(pageHeading(page, 'Add an event')).toBeVisible();
  await page.getByLabel('Name of the event').fill('Neha’s wedding');
  await page.getByLabel('Date', { exact: true }).fill(theirDate);
  const host = page.getByRole('combobox', { name: /^Host family/ });
  await host.fill('Sharm');
  await page.getByRole('option', { name: /Sharma family/ }).click();
  await page.getByLabel(/^Planned amount/).fill('2301');
  await page.getByRole('button', { name: 'Save event' }).click();
  await expect(pageHeading(page, 'Neha’s wedding')).toBeVisible();

  // The reciprocity card: history both ways, a record, never a debt.
  const card = page.getByTestId('reciprocity-card');
  await expect(card.getByText('This is a record, not money owed.')).toBeVisible();
  await expect(card.getByRole('link', { name: 'Our wedding' })).toBeVisible();
  expect(await card.innerText()).not.toMatch(/\b(owe|due|debt)\b/i);

  // The suggestion (INR registers start with match-last and shagun rounding) and its working.
  await page.getByRole('button', { name: 'Why this number' }).click();
  const steps = page.getByRole('list', { name: 'Why this number' });
  await expect(steps.getByText(/They last gave ₹2,101.00 at Our wedding/)).toBeVisible();
  await expect(steps.getByText('Suggested: ₹2,101.00')).toBeVisible();

  // Mark given: pre-filled with the planned amount.
  await page.getByRole('button', { name: 'Mark given', exact: true }).click();
  const mark = page.getByRole('dialog', { name: 'Mark given' });
  await expect(mark.getByLabel(/^Amount given/)).toHaveValue('2301.00');
  await mark.getByRole('button', { name: 'Save as given' }).click();
  await expect(mark).toHaveCount(0);
  await expect(page.getByText('Given to').first()).toBeVisible();
  await expect(card.getByText('You gave them')).toBeVisible();

  // Our own event: count envelopes, keyboard only.
  await page.goto('/gifts/events/new');
  await expect(pageHeading(page, 'Add an event')).toBeVisible();
  await page.getByRole('radio', { name: /Our own event/ }).check();
  await page.getByLabel('Name of the event').fill('Our housewarming');
  await page.getByLabel('Type', { exact: true }).selectOption({ label: 'Housewarming' });
  await page.getByLabel('Date', { exact: true }).fill(ourDate);
  await page.getByRole('button', { name: 'Save event' }).click();
  await expect(pageHeading(page, 'Our housewarming')).toBeVisible();
  await page.getByRole('link', { name: 'Count envelopes' }).click();
  await expect(pageHeading(page, 'Count envelopes: Our housewarming')).toBeVisible();

  const family = page.getByRole('combobox', { name: 'Family or person' });
  await expect(family).toBeFocused();
  const entries: [string, string][] = [
    ['Verma ji', '1101'],
    ['Kapoor parivar', '501'],
    ['Sharma family', '2101'],
  ];
  const totals = page.getByTestId('envelope-totals');
  for (const [index, [name, amount]] of entries.entries()) {
    await page.keyboard.type(name);
    await page.keyboard.press('Enter');
    await expect(page.getByLabel(/^Amount/)).toBeFocused();
    await page.keyboard.type(amount);
    await page.keyboard.press('Enter');
    await expect(
      totals.getByText(`${index + 1} ${index === 0 ? 'entry' : 'entries'}`),
    ).toBeVisible();
    await expect(family).toBeFocused();
    await expect(family).toHaveValue('');
  }
  await expect(totals.getByText('₹3,703.00')).toBeVisible();
  await expect(page.getByLabel(/^Envelope number/)).toHaveValue('4');

  // Finish: ₹500 less cash than the entries.
  await page.getByLabel(/^Cash counted/).fill('3203');
  await page.getByRole('button', { name: 'Compare with entries' }).click();
  await expect(
    page.getByText('Entries ₹3,703.00 · Counted ₹3,203.00 · ₹500.00 difference'),
  ).toBeVisible();

  // Deposit the counted cash into one account.
  await page.getByLabel(/^Account 1/).selectOption({ label: 'Shagun cash' });
  await page.getByRole('button', { name: 'Deposit', exact: true }).click();
  await expect(page.getByText('Deposited', { exact: true })).toBeVisible();
  const accounts = await api<{ id: string; balance: { amount: string } }[]>(
    page,
    'GET',
    '/accounts',
  );
  expect(accounts.find((a) => a.id === account.id)?.balance.amount).toBe('3203.00');

  // A season budget: the gift given at Neha’s wedding counts against it.
  await page.goto('/gifts/seasons');
  await expect(pageHeading(page, 'Gifting seasons')).toBeVisible();
  await page.getByRole('button', { name: 'Add a season' }).click();
  const season = page.getByRole('dialog', { name: 'Add a season' });
  await season.getByLabel(/^Name/).fill('Wedding season');
  await season.getByLabel('Starts on').fill(today);
  await season.getByLabel('Ends on').fill(addDays(today, 60));
  await season.getByLabel(/^Budget amount 1/).fill('2500');
  await season.getByRole('button', { name: 'Save season' }).click();
  await expect(season).toHaveCount(0);
  await expect(page.getByText('₹2,301.00 of ₹2,500.00 used')).toBeVisible();
  await expect(page.getByText('80 % of the budget used')).toBeVisible();

  // Export the register as CSV (neutral file name, per-currency amounts).
  await page.goto('/gifts');
  await expect(pageHeading(page, 'Gift register')).toBeVisible();
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download register (CSV)' }).click(),
  ]);
  expect(download.suggestedFilename()).toMatch(/^gift-register-\d{4}-\d{2}-\d{2}\.csv$/);
  const file = await download.path();
  const csv = await readFile(file, 'utf8');
  expect(csv).toContain('Gift register');
  expect(csv).toContain('Sharma family');
  expect(csv).toContain('2301.00');
});

test('share the register with a co-editor who accepts and edits; edit, void and remove them', async ({
  page,
  browser,
}, testInfo) => {
  test.setTimeout(240_000);
  const owner = await newUser(page, 'giftowner', { name: 'Asha Owner' });
  const peer = await openPeerPage(browser, testInfo);
  try {
    const coEditor = await newUser(peer, 'giftco', { name: 'Ravi Coeditor' });
    await befriend(page, peer, owner.id, coEditor.id);
    const today = todayInKolkata();

    // History (setup through the API): a gift given at the Mehtas' engagement.
    const mehta = await api<Created>(page, 'POST', '/gift-register/families', {
      name: 'Mehta family',
      relation: 'friend',
    });
    const engagement = await api<Created>(page, 'POST', '/gift-register/events', {
      title: 'Riya’s engagement',
      event_type: 'engagement',
      event_date: addDays(today, -30),
      side: 'theirs',
      host_family_id: mehta.id,
    });
    const gift = await api<Created>(page, 'POST', '/gift-register/gifts', {
      direction: 'given',
      family_id: mehta.id,
      event_id: engagement.id,
      amount: '1101.00',
    });

    // The owner invites the friend: pending until they accept (no access yet).
    await page.goto('/gifts/settings');
    await expect(pageHeading(page, 'Gift register settings')).toBeVisible();
    await page.getByLabel(/^Friend/).selectOption({ label: 'Ravi Coeditor' });
    await page.getByRole('button', { name: 'Invite as co-editor', exact: true }).click();
    await expect(page.getByText('Invitation pending to Ravi Coeditor')).toBeVisible();
    await expect(page.getByText('Ravi Coeditor can see and edit this register.')).toHaveCount(0);

    // The friend sees the invitation on Gifts home and accepts it in the inbox.
    await peer.goto('/gifts');
    await expect(pageHeading(peer, 'Gift register')).toBeVisible();
    await expect(peer.getByText('You have 1 invitation to co-edit a gift register')).toBeVisible();
    await peer.getByRole('link', { name: 'Review invitations', exact: true }).click();
    await expect(pageHeading(peer, 'Co-editor invitations')).toBeVisible();
    await peer
      .getByRole('button', { name: 'Accept the invitation from Asha Owner', exact: true })
      .click();
    await expect(pageHeading(peer, 'Gift register')).toBeVisible();
    await expect(peer.getByText('You’re editing Asha Owner’s register')).toBeVisible();

    // The co-editor edits the owner's gift (a note).
    const original = 'Given to Mehta family, ₹1,101.00';
    await peer.getByRole('button', { name: `Edit: ${original}`, exact: true }).click();
    const peerEdit = peer.getByRole('dialog', { name: 'Edit gift' });
    await peerEdit.getByLabel(/^Note/).fill('From Ravi and Asha');
    await peerEdit.getByRole('button', { name: 'Save changes', exact: true }).click();
    await expect(peerEdit).toHaveCount(0);
    await expect(peer.getByText('From Ravi and Asha')).toBeVisible();

    // The owner now sees the co-editor and removes them: access ends at once.
    await page.reload();
    await expect(page.getByText('Ravi Coeditor can see and edit this register.')).toBeVisible();
    await page.getByRole('button', { name: 'Remove co-editor', exact: true }).click();
    const remove = page.getByRole('dialog', { name: 'Remove the co-editor?' });
    await expect(remove.getByText(/Their access ends at once/)).toBeVisible();
    await remove.getByRole('button', { name: 'Remove co-editor', exact: true }).click();
    await expect(remove).toHaveCount(0);
    await expect(
      page.getByRole('button', { name: 'Invite as co-editor', exact: true }),
    ).toBeVisible();
    await peer.reload();
    await expect(peer.getByText('Not found', { exact: true })).toBeVisible();

    // The owner edits the gift: the amount (the co-editor's note stays).
    await page.goto('/gifts');
    await expect(pageHeading(page, 'Gift register')).toBeVisible();
    await page.getByRole('button', { name: `Edit: ${original}`, exact: true }).click();
    const edit = page.getByRole('dialog', { name: 'Edit gift' });
    await expect(edit.getByLabel(/^Note/)).toHaveValue('From Ravi and Asha');
    await edit.getByLabel(/^Amount/).fill('1501');
    await edit.getByRole('button', { name: 'Save changes', exact: true }).click();
    await expect(edit).toHaveCount(0);
    const edited = 'Given to Mehta family, ₹1,501.00';
    await expect(page.getByRole('button', { name: `Edit: ${edited}`, exact: true })).toBeVisible();

    // The owner voids it: kept in the history, marked voided with the reason.
    await page.getByRole('button', { name: `Void: ${edited}`, exact: true }).click();
    const voiding = page.getByRole('dialog', { name: 'Void this gift?' });
    await voiding.getByLabel(/^Reason/).fill('Entered twice');
    await voiding.getByRole('button', { name: 'Void gift', exact: true }).click();
    await expect(voiding).toHaveCount(0);
    await expect(
      page.getByRole('button', { name: `Restore: ${edited}`, exact: true }),
    ).toBeVisible();
    await expect(page.getByText('Voided', { exact: true })).toBeVisible();
    await expect(page.getByText('Reason: Entered twice')).toBeVisible();
    const voided = await api<ListedGift[]>(page, 'GET', '/gift-register/gifts?status=voided');
    const kept = voided.find((item) => item.id === gift.id);
    expect(kept?.voided).toBe(true);
    expect(kept?.void_reason).toBe('Entered twice');
    expect(kept?.note).toBe('From Ravi and Asha');
    expect(kept?.amount.amount).toBe('1501.00');
    const event = await api<{ given_count: number }>(
      page,
      'GET',
      `/gift-register/events/${engagement.id}`,
    );
    expect(event.given_count).toBe(0);
  } finally {
    await peer.context().close();
  }
});
