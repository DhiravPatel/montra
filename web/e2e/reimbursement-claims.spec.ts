import { expect, test } from './support/test';
import { api, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Reimbursement Claims (WAVE3 §4) against the local Go API, through the UI:
 * mark two expenses reimbursable from the transactions list, build a claim,
 * export a claim pack and download it, submit, record an approval with one
 * expense rejected, link the payer's payment and close the claim. Setup that
 * is not the subject (the account, the expenses and the incoming payment)
 * goes through the API; nothing touches the database.
 * Run with: E2E_PORT=5209 PW_CHANNEL=chrome pnpm exec playwright test e2e/reimbursement-claims.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

test('mark expenses, build a claim, export, approve, link the payment and close', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'claims', { name: 'E2E Claimer' });
  const bank = await api<Created>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000.00',
  });
  const today = todayInKolkata();
  for (const [description, amount] of [
    ['Taxi to client', '1200.00'],
    ['Hotel stay', '4800.00'],
  ] as const) {
    await api(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: bank.id,
      amount,
      description,
      local_date: today,
    });
  }
  const payer = `Acme Corp ${Date.now().toString(36)}`;

  // 1. Mark both expenses reimbursable from the list, creating the payer.
  await page.goto('/transactions');
  await expect(pageHeading(page, 'Transactions')).toBeVisible();
  await page.getByRole('checkbox', { name: 'Select Taxi to client' }).check();
  await page.getByRole('checkbox', { name: 'Select Hotel stay' }).check();
  const bulk = page.getByRole('region', { name: 'Selected transactions' });
  await bulk.getByLabel('Change', { exact: true }).selectOption({ label: 'Mark reimbursable' });
  await bulk.getByRole('combobox', { name: /^Payer/ }).selectOption({ label: 'New payer name' });
  await bulk.getByRole('textbox', { name: 'New payer name' }).fill(payer);
  await bulk.getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.getByText('2 marked reimbursable.').first()).toBeVisible();
  await expect(page.getByText(`Reimbursable · ${payer}`).first()).toBeVisible();

  // 2. Build a claim from the payer's unclaimed reimbursable expenses.
  await page.goto('/claims');
  await expect(pageHeading(page, 'Reimbursement claims')).toBeVisible();
  await page.getByRole('link', { name: 'New claim' }).first().click();
  await expect(pageHeading(page, 'New reimbursement claim')).toBeVisible();
  await page.getByLabel('Title', { exact: true }).fill('November travel');
  await page.getByRole('combobox', { name: /^Payer/ }).selectOption({ label: payer });
  await page.getByRole('combobox', { name: /^Claim currency/ }).selectOption('INR');
  await page.getByRole('button', { name: 'Select all', exact: true }).click();
  await expect(page.getByText('2 selected')).toBeVisible();
  await page.getByRole('button', { name: 'Save claim', exact: true }).click();
  await expect(pageHeading(page, 'November travel')).toBeVisible();
  const totals = page.getByRole('region', { name: 'Totals' });
  await expect(totals.getByText(/6,000\.00/).first()).toBeVisible();

  // 3. Export a claim pack with only the categories, and download it.
  await page.getByRole('button', { name: 'Export claim pack' }).click();
  const packDialog = page.getByRole('dialog', { name: 'Export a claim pack' });
  await packDialog.getByRole('checkbox', { name: 'Each expense’s category' }).check();
  await packDialog.getByRole('button', { name: 'Create pack', exact: true }).click();
  await expect(page.getByText('Claim pack ready').first()).toBeVisible();
  const packs = page.getByRole('region', { name: 'Claim packs' });
  await expect(packs.getByText('Includes: Each expense’s category')).toBeVisible();
  const download = page.waitForEvent('download');
  await packs.getByRole('button', { name: 'Download PDF' }).first().click();
  expect((await download).suggestedFilename()).toMatch(/\.pdf$/);

  // 4. Submit.
  await page.getByRole('button', { name: 'Submit', exact: true }).click();
  const submit = page.getByRole('dialog', { name: 'Submit this claim?' });
  await submit.getByRole('button', { name: 'Submit', exact: true }).click();
  await expect(page.getByText('Claim submitted').first()).toBeVisible();

  // 5. The payer approves the hotel and rejects the taxi (back to not claimed).
  await page.getByRole('button', { name: 'Record approval' }).click();
  const approve = page.getByRole('dialog', { name: 'Record the payer’s approval' });
  const taxi = approve.getByRole('group', { name: 'Decision for Taxi to client' });
  await taxi.getByRole('radio', { name: 'Rejected', exact: true }).check();
  await approve
    .getByRole('group', { name: 'Rejected expense' })
    .getByRole('radio', { name: 'Back to not claimed' })
    .check();
  await approve.getByRole('button', { name: 'Save approval' }).click();
  await expect(page.getByText('Approval recorded').first()).toBeVisible();
  await expect(page.getByText('Rejected · back to not claimed')).toBeVisible();
  await expect(totals.getByText(/4,800\.00/).first()).toBeVisible();

  // 6. The money arrives (recorded through the API) and is linked in the UI.
  await api(page, 'POST', '/transactions', {
    type: 'income',
    account_id: bank.id,
    amount: '4800.00',
    description: `${payer} expenses`,
    local_date: today,
  });
  await page.getByRole('button', { name: 'Record a payment' }).first().click();
  const pay = page.getByRole('dialog', { name: 'Record a payment' });
  await pay.getByRole('radio', { name: 'Link a transaction I already have' }).check();
  const candidate = pay.getByRole('combobox', { name: /^Incoming transaction/ });
  await expect(candidate.locator('option', { hasText: '4,800.00' })).toHaveCount(1);
  const value = await candidate.locator('option', { hasText: '4,800.00' }).getAttribute('value');
  await candidate.selectOption(value ?? '');
  await pay.getByLabel(/^Amount received/).fill('4800');
  await pay.getByRole('button', { name: 'Record payment', exact: true }).click();
  await expect(page.getByText('Payment recorded').first()).toBeVisible();
  await expect(page.getByText('Paid', { exact: true }).first()).toBeVisible();

  // 7. Close the fully paid claim; it moves to the Paid tab.
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await page.getByRole('button', { name: 'Close claim', exact: true }).click();
  await expect(page.getByText('Claim closed').first()).toBeVisible();
  await expect(page.getByText('Closed', { exact: true }).first()).toBeVisible();
  await page.getByRole('link', { name: 'Back to claims' }).click();
  await page.getByRole('radio', { name: 'Paid' }).click();
  await expect(page.getByRole('link', { name: 'November travel' })).toBeVisible();
});

test('build a claim by date range with a per-currency rate, and reload on a stale version', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'claims-range', { name: 'E2E Range Claimer' });
  const inr = await api<Created>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000.00',
  });
  const usd = await api<Created>(page, 'POST', '/accounts', {
    name: 'Travel card',
    account_type: 'bank',
    currency: 'USD',
    opening_balance: '500.00',
  });
  const today = todayInKolkata();
  const { transaction: lunch } = await api<{ transaction: Created }>(
    page,
    'POST',
    '/transactions',
    {
      type: 'expense',
      account_id: inr.id,
      amount: '900.00',
      description: 'Lunch with client',
      local_date: today,
    },
  );
  const { transaction: software } = await api<{ transaction: Created }>(
    page,
    'POST',
    '/transactions',
    {
      type: 'expense',
      account_id: usd.id,
      amount: '50.00',
      description: 'Design software',
      local_date: today,
    },
  );
  const payer = `Client X ${Date.now().toString(36)}`;
  await api(page, 'POST', '/claims/reimbursables', {
    transaction_ids: [lunch.id, software.id],
    payer_name: payer,
  });

  // 1. Every unclaimed expense dated today, previewed from the server.
  await page.goto('/claims/new');
  await expect(pageHeading(page, 'New reimbursement claim')).toBeVisible();
  await page.getByLabel('Title', { exact: true }).fill('Range claim');
  await page.getByRole('combobox', { name: /^Payer/ }).selectOption({ label: payer });
  await page.getByRole('combobox', { name: /^Claim currency/ }).selectOption('INR');
  await page.getByRole('radio', { name: 'Every unclaimed expense in a date range' }).check();
  await page.getByLabel('Expenses from', { exact: true }).fill(today);
  await page.getByLabel('Expenses to', { exact: true }).fill(today);
  await expect(page.getByText('2 expenses will be added')).toBeVisible();

  // 2. One rate for USD: required on its field, then shown with the converted amount.
  const rate = page.getByRole('textbox', { name: /^Rate \(INR per 1 USD\)/ });
  await page.getByRole('button', { name: 'Save claim', exact: true }).click();
  await expect(page.getByText('Enter a rate above zero for USD.')).toBeVisible();
  await expect(rate).toHaveAttribute('aria-invalid', 'true');
  await rate.fill('83.25');
  await expect(page.getByText('4162.50 INR at 83.25 INR per 1 USD')).toBeVisible();
  await page.getByRole('button', { name: 'Save claim', exact: true }).click();
  await expect(pageHeading(page, 'Range claim')).toBeVisible();
  await expect(page.getByText('Rate 83.25', { exact: false })).toBeVisible();
  const totals = page.getByRole('region', { name: 'Totals' });
  await expect(totals.getByText(/5,062\.50/).first()).toBeVisible();

  // 3. The claim changes elsewhere (submitted through the API): a stale cancel
  //    is refused, the claim reloads and the page says so.
  const id = new URL(page.url()).pathname.split('/').at(-1) ?? '';
  const current = await api<{ version: number }>(page, 'GET', `/claims/${id}`);
  await api(page, 'POST', `/claims/${id}/submit`, { version: current.version });
  await page.getByRole('button', { name: 'Cancel claim', exact: true }).click();
  const cancel = page.getByRole('dialog', { name: 'Cancel this claim?' });
  await cancel.getByRole('button', { name: 'Cancel claim', exact: true }).click();
  await expect(
    page.getByText('This claim changed somewhere else. We reloaded it; check and try again.'),
  ).toBeVisible();
  await expect(page.getByText('Submitted', { exact: true }).first()).toBeVisible();
});

test('add expenses to a draft and edit its details, reloading on a stale version', async ({
  page,
}) => {
  test.setTimeout(180_000);
  await newUser(page, 'claims-edit', { name: 'E2E Claim Editor' });
  const bank = await api<Created>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000.00',
  });
  const today = todayInKolkata();
  const ids: string[] = [];
  for (const [description, amount] of [
    ['Airport taxi', '700.00'],
    ['Conference pass', '3000.00'],
  ] as const) {
    const { transaction } = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
      type: 'expense',
      account_id: bank.id,
      amount,
      description,
      local_date: today,
    });
    ids.push(transaction.id);
  }
  const payer = `Initech ${Date.now().toString(36)}`;
  await api(page, 'POST', '/claims/reimbursables', { transaction_ids: ids, payer_name: payer });
  const draft = await api<Created>(page, 'POST', '/claims', {
    title: 'Conference trip',
    payer_name: payer,
    currency: 'INR',
    items: [{ transaction_id: ids[0] }],
  });

  // 1. Add the payer's other unclaimed expense to the draft.
  await page.goto(`/claims/${draft.id}`);
  await expect(pageHeading(page, 'Conference trip')).toBeVisible();
  const expenses = page.getByRole('region', { name: 'Expenses' });
  await expenses.getByRole('button', { name: 'Add expenses' }).click();
  const add = page.getByRole('dialog', { name: 'Add expenses to this claim' });
  await add.getByRole('checkbox', { name: /^Conference pass/ }).check();
  await expect(add.getByText('1 selected')).toBeVisible();
  await add.getByRole('button', { name: 'Add expenses', exact: true }).click();
  await expect(page.getByText('Expenses added').first()).toBeVisible();
  await expect(add).toHaveCount(0);
  await expect(expenses.getByText('Conference pass')).toBeVisible();
  const totals = page.getByRole('region', { name: 'Totals' });
  await expect(totals.getByText(/3,700\.00/).first()).toBeVisible();

  // 2. Edit the title, period and notes (PATCH with the version shown).
  await page.getByRole('button', { name: 'Edit details' }).click();
  let edit = page.getByRole('dialog', { name: 'Edit claim details' });
  await expect(edit.getByRole('textbox', { name: /^Payer/ })).toHaveValue(payer);
  await edit.getByRole('textbox', { name: /^Title/ }).fill('DevConf trip');
  await edit.getByLabel(/^Period from/).fill(today);
  await edit.getByLabel(/^Period to/).fill(today);
  await edit.getByRole('textbox', { name: /^Notes/ }).fill('Booked by me');
  await edit.getByRole('button', { name: 'Save changes' }).click();
  await expect(page.getByText('Claim details saved').first()).toBeVisible();
  await expect(pageHeading(page, 'DevConf trip')).toBeVisible();
  await expect(page.getByText('Booked by me')).toBeVisible();

  // 3. Renamed elsewhere first: the stale save answers 409, the claim and the
  //    form reload, and saving again succeeds.
  const current = await api<{ version: number }>(page, 'GET', `/claims/${draft.id}`);
  await api(page, 'PATCH', `/claims/${draft.id}`, {
    version: current.version,
    title: 'Renamed elsewhere',
  });
  await page.getByRole('button', { name: 'Edit details' }).click();
  edit = page.getByRole('dialog', { name: 'Edit claim details' });
  await edit.getByRole('textbox', { name: /^Notes/ }).fill('Booked by me, paid by card');
  await edit.getByRole('button', { name: 'Save changes' }).click();
  await expect(
    edit.getByText('This claim changed somewhere else. We reloaded it; check and try again.'),
  ).toBeVisible();
  await expect(edit.getByRole('textbox', { name: /^Title/ })).toHaveValue('Renamed elsewhere');
  await edit.getByRole('textbox', { name: /^Notes/ }).fill('Booked by me, paid by card');
  await edit.getByRole('button', { name: 'Save changes' }).click();
  await expect(edit).toHaveCount(0);
  await expect(pageHeading(page, 'Renamed elsewhere')).toBeVisible();
  await expect(page.getByText('Booked by me, paid by card')).toBeVisible();
});
