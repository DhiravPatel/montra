import { expect, test } from './support/test';
import { api, newUser, pageHeading } from './support/session';

/**
 * Cash Drawer (PENDING_FEATURE §7) against the local Go API: count a cash
 * account by notes and coins, resolve the gap with a forgotten expense and
 * an unexplained remainder (the balance then equals the count, and the
 * unexplained cash is its own analytics line), fill an envelope, and record
 * an ATM withdrawal whose fee is the only spending. Then: extra cash
 * explained by a forgotten ATM withdrawal (a transfer, never income), an
 * envelope move that warns before going below zero, and a count resolved
 * later from its detail page.
 */

interface Account {
  id: string;
}

interface Money {
  amount: string;
}

interface CashFlow {
  totals: { income: Money; net_expense: Money; unexplained_cash?: Money }[];
}

interface AccountBalance {
  balance: Money;
}

interface Board {
  unassigned: Money;
  envelopes: { name: string; balance: Money }[];
}

interface CountSummary {
  status: string;
}

/** Today in the test users' time zone (the API dates entries there). */
function localToday(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date());
}

test('count cash, resolve the difference, fill an envelope and withdraw from an ATM', async ({
  page,
}) => {
  await newUser(page, 'cash', { name: 'E2E Counter' });
  const cash = await api<Account>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '1000.00',
  });
  await api(page, 'POST', '/accounts', {
    name: 'HDFC Bank',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000.00',
  });

  // From the account to its drawer and the counter.
  await page.goto(`/accounts/${cash.id}`);
  await page.getByRole('link', { name: 'Cash Drawer', exact: true }).click();
  await expect(pageHeading(page, 'Cash Drawer: Wallet')).toBeVisible();
  await page.getByRole('link', { name: 'Count cash', exact: true }).click();
  await expect(pageHeading(page, 'Count Wallet')).toBeVisible();

  // ₹660: one 500 note, one 100 note, three 20 notes.
  await page.getByRole('button', { name: 'One more ₹500.00 note', exact: true }).click();
  await page.getByRole('button', { name: 'One more ₹100.00 note', exact: true }).click();
  await page.getByRole('textbox', { name: 'How many ₹20.00 notes', exact: true }).fill('3');
  await expect(page.getByTestId('count-total')).toHaveText('₹660.00');
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await expect(page.getByText('₹340.00 less than Montra expects.')).toBeVisible();

  // A forgotten ₹120 expense; the remaining ₹220 is recorded as unexplained.
  await page.getByRole('button', { name: 'Add a forgotten expense', exact: true }).click();
  const item = page.getByRole('group', { name: 'Item 1' });
  await item.getByLabel(/^Amount/).fill('120');
  await item.getByLabel(/^Note/).fill('Chai and snacks');
  await expect(page.getByTestId('remaining')).toHaveText('-₹220.00');
  await page
    .getByRole('button', { name: 'Save and record ₹220.00 as unexplained', exact: true })
    .click();
  await expect(page.getByText('The tracked balance now equals what you counted.')).toBeVisible();

  const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date());
  const flow = await api<CashFlow>(
    page,
    'GET',
    `/analytics/cash-flow?from=${today}&to=${today}&currency=INR`,
  );
  expect(flow.totals[0]?.unexplained_cash?.amount).toBe('220.00');
  expect(flow.totals[0]?.net_expense.amount).toBe('120.00');

  // Back on the drawer: balance equals the count; fill an envelope.
  await page.getByRole('link', { name: 'Back to the drawer', exact: true }).click();
  await expect(pageHeading(page, 'Cash Drawer: Wallet')).toBeVisible();
  await expect(page.getByText('₹660.00').first()).toBeVisible();
  await page.getByRole('button', { name: 'Add envelope', exact: true }).click();
  const add = page.getByRole('dialog', { name: 'Add an envelope' });
  await add.getByLabel(/^Name/).fill('Groceries');
  await add.getByLabel(/^Monthly target/).fill('500');
  await add.getByRole('button', { name: 'Save envelope', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Groceries', exact: true })).toBeVisible();

  await page.getByRole('button', { name: 'Fill envelopes', exact: true }).click();
  const fill = page.getByRole('dialog', { name: 'Fill envelopes' });
  await fill.getByLabel(/^Groceries/).fill('400');
  await expect(fill.getByTestId('split-unassigned')).toHaveText('₹260.00');
  await fill.getByRole('button', { name: 'Save split', exact: true }).click();
  await expect(fill).toBeHidden();
  const envelopes = page.getByRole('region', { name: 'Envelopes' });
  await expect(envelopes.getByText('₹400.00').first()).toBeVisible();

  // ATM withdrawal with a fee: the cash grows by the amount, only the fee is spending.
  await page.getByRole('button', { name: 'Withdrew from ATM', exact: true }).click();
  const atm = page.getByRole('dialog', { name: 'Withdrew from an ATM' });
  await atm.getByLabel(/^From account/).selectOption({ label: 'HDFC Bank (INR)' });
  await atm.getByLabel(/^Amount/).fill('2000');
  await atm.getByLabel(/^ATM fee/).fill('21');
  await atm.getByRole('button', { name: 'Save withdrawal', exact: true }).click();
  await expect(atm).toBeHidden();
  await expect(page.getByText('₹2,660.00').first()).toBeVisible();
  const after = await api<CashFlow>(
    page,
    'GET',
    `/analytics/cash-flow?from=${today}&to=${today}&currency=INR`,
  );
  expect(after.totals[0]?.net_expense.amount).toBe('141.00');
  // Montra stores no English text for it: the name comes from its description code.
  await expect(
    page
      .getByRole('region', { name: 'Recent cash transactions' })
      .getByText('ATM withdrawal', { exact: true }),
  ).toBeVisible();

  // History lists the resolved count.
  await expect(
    page.getByRole('region', { name: 'Count history' }).getByText('Resolved'),
  ).toBeVisible();
});

test('extra cash explained by a forgotten ATM withdrawal: a transfer from the bank, never income', async ({
  page,
}) => {
  await newUser(page, 'cashatm', { name: 'E2E Withdrawer' });
  const cash = await api<Account>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '1000.00',
  });
  const bank = await api<Account>(page, 'POST', '/accounts', {
    name: 'HDFC Bank',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '50000.00',
  });

  // One tap from the account to the counter: ₹1,500 against ₹1,000 tracked.
  await page.goto(`/accounts/${cash.id}`);
  await page.getByRole('link', { name: 'Count cash', exact: true }).click();
  await expect(pageHeading(page, 'Count Wallet')).toBeVisible();
  await page.getByRole('textbox', { name: 'How many ₹500.00 notes', exact: true }).fill('3');
  await expect(page.getByTestId('count-total')).toHaveText('₹1,500.00');
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await expect(page.getByText('₹500.00 more than Montra expects.')).toBeVisible();

  // The ₹500 came from an ATM (₹20 fee charged to the bank).
  await page
    .getByRole('button', { name: 'Add forgotten income or ATM withdrawal', exact: true })
    .click();
  const item = page.getByRole('group', { name: 'Item 1' });
  await item.getByRole('radio', { name: 'ATM withdrawal', exact: true }).check();
  await item.getByLabel(/^From account/).selectOption({ label: 'HDFC Bank (INR)' });
  await item.getByLabel(/^Amount/).fill('500');
  await item.getByLabel(/^ATM fee/).fill('20');
  await expect(page.getByTestId('remaining')).toHaveText('₹0.00');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText('The tracked balance now equals what you counted.')).toBeVisible();
  await expect(
    page.getByRole('link', {
      name: 'Forgotten ATM withdrawal (a transfer from your bank)',
      exact: true,
    }),
  ).toBeVisible();

  // The cash equals the count; the bank paid the amount and the fee.
  const cashAfter = await api<AccountBalance>(page, 'GET', `/accounts/${cash.id}`);
  expect(cashAfter.balance.amount).toBe('1500.00');
  const bankAfter = await api<AccountBalance>(page, 'GET', `/accounts/${bank.id}`);
  expect(bankAfter.balance.amount).toBe('49480.00');
  // Not income; only the fee is spending.
  const flow = await api<CashFlow>(
    page,
    'GET',
    `/analytics/cash-flow?from=${localToday()}&to=${localToday()}&currency=INR`,
  );
  expect(flow.totals[0]?.income.amount).toBe('0.00');
  expect(flow.totals[0]?.net_expense.amount).toBe('20.00');
});

test('moving an expense into an envelope that cannot pay it warns, then takes the rest from another', async ({
  page,
}) => {
  await newUser(page, 'cashenvelope', { name: 'E2E Envelopes' });
  const cash = await api<Account>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '1000.00',
  });
  const envelopeUrl = `/cash-drawer/accounts/${cash.id}/envelopes`;
  const groceries = await api<Account>(page, 'POST', envelopeUrl, {
    name: 'Groceries',
    color: '#2E7D32',
    reset_leftover: 'keep',
  });
  const rent = await api<Account>(page, 'POST', envelopeUrl, {
    name: 'Rent',
    color: '#1565C0',
    reset_leftover: 'keep',
  });
  await api(page, 'POST', `${envelopeUrl}/split`, {
    balance: '1000.00',
    unassigned: '400.00',
    envelopes: [
      { envelope_id: groceries.id, amount: '100.00' },
      { envelope_id: rent.id, amount: '500.00' },
    ],
  });
  // A ₹300 expense paid from Unassigned.
  await api(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: cash.id,
    amount: '300.00',
    local_date: localToday(),
    description: 'Vegetables',
  });

  await page.goto(`/accounts/${cash.id}/cash`);
  await expect(pageHeading(page, 'Cash Drawer: Wallet')).toBeVisible();
  await page
    .getByRole('combobox', { name: 'Envelope for Vegetables', exact: true })
    .selectOption({ label: 'Groceries' });
  const warning = page.getByRole('dialog', { name: 'Groceries would go below zero' });
  await expect(warning.getByText('It holds ₹100.00; ₹200.00 is missing.')).toBeVisible();
  await warning
    .getByLabel(/^Take the missing amount from/)
    .selectOption({ label: 'Rent (holds ₹500.00)' });
  await warning.getByRole('button', { name: 'Take it and move', exact: true }).click();
  await expect(warning).toBeHidden();
  await expect(page.getByText('Envelope changed.')).toBeVisible();

  // ₹200 moved from Rent first, Groceries paid it; the drawer still adds up to ₹700.
  const board = await api<Board>(page, 'GET', envelopeUrl);
  const balanceOf = (name: string) => board.envelopes.find((e) => e.name === name)?.balance.amount;
  expect(balanceOf('Groceries')).toBe('0.00');
  expect(balanceOf('Rent')).toBe('300.00');
  expect(board.unassigned.amount).toBe('400.00');
});

test('a count left on the result screen is resolved later from its detail page', async ({
  page,
}) => {
  await newUser(page, 'cashdetail', { name: 'E2E Later' });
  const cash = await api<Account>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '1000.00',
  });

  // ₹800 counted against ₹1,000; leave the result screen without resolving.
  await page.goto(`/accounts/${cash.id}/cash/count`);
  await expect(pageHeading(page, 'Count Wallet')).toBeVisible();
  await page.getByRole('textbox', { name: 'How many ₹200.00 notes', exact: true }).fill('4');
  await expect(page.getByTestId('count-total')).toHaveText('₹800.00');
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await expect(page.getByText('₹200.00 less than Montra expects.')).toBeVisible();
  await page.getByRole('link', { name: 'Back to the drawer of Wallet', exact: true }).click();
  await expect(pageHeading(page, 'Cash Drawer: Wallet')).toBeVisible();

  // Open it from the history and resolve it there.
  const history = page.getByRole('region', { name: 'Count history' });
  await expect(history.getByText('Difference open', { exact: true })).toBeVisible();
  await history.getByRole('link', { name: /^Open the count of / }).click();
  await expect(pageHeading(page, 'Count of Wallet')).toBeVisible();
  await expect(
    page
      .getByRole('table', { name: 'Notes and coins counted' })
      .getByRole('row', { name: /₹200\.00 note/ }),
  ).toContainText('₹800.00');
  await page.getByRole('button', { name: 'Add a forgotten expense', exact: true }).click();
  await page
    .getByRole('group', { name: 'Item 1' })
    .getByLabel(/^Amount/)
    .fill('50');
  await expect(page.getByTestId('remaining')).toHaveText('-₹150.00');
  await page
    .getByRole('button', { name: 'Save and record ₹150.00 as unexplained', exact: true })
    .click();
  await expect(page.getByText('The tracked balance now equals what you counted.')).toBeVisible();

  const after = await api<AccountBalance>(page, 'GET', `/accounts/${cash.id}`);
  expect(after.balance.amount).toBe('800.00');
  const counts = await api<CountSummary[]>(page, 'GET', `/cash-drawer/accounts/${cash.id}/counts`);
  expect(counts[0]?.status).toBe('resolved');
});
