import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Credit Card Manager (WAVE3 §2) against the local Go API, through the UI:
 * manage a credit-card account (entering its statement and due days), see
 * the last closed cycle as Montra's estimate, record a statement that
 * differs from Montra's total and compare the two with the transactions
 * on each side, then record payments (transfers) and see the status move
 * from "Minimum paid" to "Paid in full". Setup that is not the subject
 * (the accounts and the card's spends and refund) goes through the API;
 * nothing touches the database.
 * Run with: E2E_PORT=5210 PW_CHANNEL=chrome pnpm exec playwright test e2e/credit-cards.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

/** A local date `days` from today in Asia/Kolkata (negative: in the past). */
function daysFromToday(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() + days);
  return today.toISOString().slice(0, 10);
}

function dayOf(date: string): string {
  return String(Number(date.slice(8, 10)));
}

test('manage a card, compare a statement with Montra and pay it off', async ({ page }) => {
  test.setTimeout(240_000);
  await newUser(page, 'cards', { name: 'E2E Card Holder' });
  // The latest closed cycle ended 10 days ago; its due date is 10 days ahead.
  const statementDate = daysFromToday(-10);
  const dueDate = daysFromToday(10);
  const bank = await api<Created>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '200000.00',
    opening_date: daysFromToday(-90),
  });
  const cardName = `Regalia ${Date.now().toString(36)}`;
  const card = await api<Created>(page, 'POST', '/accounts', {
    name: cardName,
    account_type: 'credit_card',
    currency: 'INR',
    opening_date: daysFromToday(-90),
  });
  // Spends and a refund in the closed cycle; one spend just after its end.
  const spend = (amount: string, description: string, localDate: string, type = 'expense') =>
    api(page, 'POST', '/transactions', {
      type,
      account_id: card.id,
      amount,
      description,
      local_date: localDate,
    });
  await spend('3000.00', 'Flight tickets', daysFromToday(-15));
  await spend('2000.00', 'Groceries run', daysFromToday(-13));
  await spend('500.00', 'Shoe refund', daysFromToday(-12), 'income');
  await spend('300.00', 'Late posting', daysFromToday(-8));

  // 1. Nothing is managed yet.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Credit cards');
  await expect(pageHeading(page, 'Credit cards')).toBeVisible();
  await expect(page.getByText('No cards managed yet')).toBeVisible();

  // 2. Manage the card, entering the days the account doesn't have.
  await page.getByRole('button', { name: 'Manage a card', exact: true }).first().click();
  const manage = page.getByRole('dialog', { name: 'Manage a card' });
  await expect(manage.getByLabel('Credit-card account')).toHaveValue(card.id);
  await manage.getByLabel(/^Statement day/).fill(dayOf(statementDate));
  await manage.getByLabel(/^Payment due day/).fill(dayOf(dueDate));
  await manage.getByLabel(/^Credit limit/).fill('100000');
  await manage.getByLabel(/^Last 4 digits/).fill('4242');
  await manage.getByRole('button', { name: 'Manage card', exact: true }).click();
  await expect(pageHeading(page, cardName)).toBeVisible();
  expect(page.url()).toContain(`/cards/${card.id}`);

  // 3. The closed cycle without a statement: Montra's estimate, no minimum due.
  const billed = page.getByRole('region', { name: 'Billed (last statement)' });
  await expect(billed.getByText('₹4,500.00')).toBeVisible();
  await expect(
    billed.getByText('Estimate — record your statement for exact figures.'),
  ).toBeVisible();
  await expect(billed.getByText('Minimum due', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('meter', { name: /^Credit limit used on/ })).toBeVisible();

  // 4. Record a statement that differs from Montra's total.
  await page.getByRole('button', { name: 'Record statement', exact: true }).click();
  const record = page.getByRole('dialog', { name: 'Record a statement' });
  await expect(record.getByLabel(/^Statement date/)).toHaveValue(statementDate);
  await expect(record.getByLabel(/^Due date/)).toHaveValue(dueDate);
  await record.getByLabel(/^Statement amount/).fill('4800');
  await record.getByLabel(/^Minimum due/).fill('240');
  await record.getByRole('button', { name: 'Record statement', exact: true }).click();
  await expect(page.getByText('Statement recorded.')).toBeVisible();
  await expect(billed.getByText('₹4,800.00').first()).toBeVisible();
  await expect(billed.getByText('Unpaid', { exact: true })).toBeVisible();
  await expect(billed.getByText('+₹300.00')).toBeVisible();

  // 5. The comparison: Montra's side adds up to its total; the late spend explains the rest.
  await billed.getByRole('link', { name: 'Compare this statement with Montra' }).click();
  await expect(pageHeading(page, /^Statement of .* vs Montra$/)).toBeVisible();
  const montra = page.getByRole('table', { name: 'Transactions counted in Montra’s cycle total' });
  await expect(montra.getByRole('rowheader', { name: 'Flight tickets' })).toBeVisible();
  await expect(montra.getByRole('rowheader', { name: 'Groceries run' })).toBeVisible();
  await expect(montra.getByRole('rowheader', { name: 'Shoe refund' })).toBeVisible();
  await expect(montra.getByRole('row').last()).toContainText('₹4,500.00');
  const after = page.getByRole('table', {
    name: 'Transactions in the 5 days after the statement date',
  });
  await expect(after.getByRole('rowheader', { name: /Late posting/ })).toBeVisible();
  await expect(after.getByText('Explains the difference')).toBeVisible();
  await expect(
    page.getByText(
      'A transaction just outside the cycle equals the difference: your bank may have billed it in this statement.',
    ),
  ).toBeVisible();
  await page.getByRole('link', { name: 'Back to the card', exact: true }).click();
  await expect(pageHeading(page, cardName)).toBeVisible();

  // 6. Pay at least the minimum but less than the statement: "Minimum paid".
  const pay = async (amount: string) => {
    await page.getByRole('button', { name: 'Record payment', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Record a card payment' });
    await expect(dialog.getByLabel(/^Paid from/)).toHaveValue(bank.id);
    await dialog.getByLabel(/^Amount paid/).fill(amount);
    await dialog.getByRole('button', { name: 'Record payment', exact: true }).click();
    await expect(dialog).toBeHidden();
  };
  await pay('1000');
  await expect(billed.getByText('Minimum paid', { exact: true })).toBeVisible();
  await expect(billed.getByText('₹3,800.00').first()).toBeVisible();

  // 7. Pay the rest: "Paid in full".
  await pay('3800');
  await expect(billed.getByText('Paid in full', { exact: true })).toBeVisible();
  const statements = page.getByRole('table', { name: 'Statements, newest first' });
  await expect(statements.getByText('Paid in full', { exact: true })).toBeVisible();
});

test('turn a card purchase into an EMI and open its loan', async ({ page }) => {
  test.setTimeout(180_000);
  await newUser(page, 'cardemi', { name: 'E2E Card EMI' });
  const cardName = `Ace ${Date.now().toString(36)}`;
  const card = await api<Created>(page, 'POST', '/accounts', {
    name: cardName,
    account_type: 'credit_card',
    currency: 'INR',
    opening_date: daysFromToday(-90),
  });
  await api(page, 'POST', '/cards', {
    account_id: card.id,
    statement_day: Number(dayOf(daysFromToday(-10))),
    payment_due_day: Number(dayOf(daysFromToday(10))),
  });
  // A purchase in the open cycle (after the last statement date).
  await api(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: card.id,
    amount: '60000.00',
    description: 'Laptop from Croma',
    local_date: daysFromToday(-3),
  });

  // 1. Turn it into a no-cost EMI; the first EMI date comes from the card's cycle.
  await page.goto(`/cards/${card.id}`);
  await expect(pageHeading(page, cardName)).toBeVisible();
  await page.getByRole('button', { name: 'Turn a purchase into an EMI', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Turn a purchase into an EMI' });
  await expect(dialog.getByLabel(/^Purchase/)).toContainText('Laptop from Croma');
  const firstDue = dialog.getByLabel(/^First EMI on/);
  await expect(firstDue).toHaveValue(/^\d{4}-\d{2}-\d{2}$/);
  const firstDueOn = await firstDue.inputValue();
  expect(firstDueOn > daysFromToday(-3)).toBe(true);
  await dialog.getByLabel(/^Number of EMIs/).fill('61');
  await dialog.getByRole('button', { name: 'Create EMI', exact: true }).click();
  await expect(dialog.getByText('Enter 1 to 60 months.')).toBeVisible();
  await dialog.getByLabel(/^Number of EMIs/).fill('6');
  await dialog.getByRole('button', { name: 'Create EMI', exact: true }).click();
  await expect(page.getByText('EMI created in Loans & EMIs.')).toBeVisible();
  await expect(dialog).toBeHidden();

  // 2. Listed on the card with a link to its loan.
  const emis = page.getByRole('region', { name: 'Card EMIs', exact: true });
  await expect(emis.getByText('Laptop from Croma', { exact: true })).toBeVisible();
  await expect(emis.getByText(/No-cost EMI · 6 months/)).toBeVisible();
  await emis.getByRole('link', { name: 'Open the loan', exact: true }).click();

  // 3. The loan says which card purchase it came from, and offers no balance adjustment.
  await expect(page).toHaveURL(/\/loans\/[0-9a-f-]+$/);
  const from = page.getByRole('region', { name: 'From card purchase', exact: true });
  await expect(from).toBeVisible();
  await expect(from.getByText('₹60,000.00')).toBeVisible();
  await expect(from.getByText('Laptop from Croma', { exact: true })).toBeVisible();
  await expect(from.getByText('No-cost EMI', { exact: true })).toBeVisible();
  await expect(
    page.getByText(/This card’s balance also holds your other spending on the card/),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Adjust the account balance' })).toHaveCount(0);

  // 4. Back to the card from the loan.
  await from.getByRole('link', { name: cardName, exact: true }).click();
  await expect(pageHeading(page, cardName)).toBeVisible();
});
