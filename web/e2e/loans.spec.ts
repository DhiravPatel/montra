import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Loans & EMI Planner (WAVE3 §1) against the local Go API, through the UI:
 * add a loan that started in the past (creating its liability account from
 * the form, with the live schedule preview), check the schedule, link the
 * first EMI to a payment Montra suggests, run a what-if and apply it as a
 * planned prepayment, then run the debt-free planner and read its chart as
 * a table. Setup that is not the subject (a bank account and the EMI
 * payment itself) goes through the API; nothing touches the database.
 * Run with: E2E_PORT=5208 PW_CHANNEL=chrome pnpm exec playwright test e2e/loans.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

interface ScheduleRow {
  number: number;
  due_on: string;
  installment: { amount: string };
  interest: { amount: string };
  principal: { amount: string };
}

/** "1234.50" ± a whole number of paise, as an exact 2-decimal string. */
function shift(amount: string, paise: number): string {
  const [whole = '0', fraction = '00'] = amount.split('.');
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, '0')) + paise;
  return `${Math.floor(minor / 100)}.${String(minor % 100).padStart(2, '0')}`;
}

/** A local date `days` from today in Asia/Kolkata (negative: in the past). */
function daysFromToday(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() + days);
  return today.toISOString().slice(0, 10);
}

test('add a loan, link an EMI, apply a what-if and plan to be debt-free', async ({ page }) => {
  test.setTimeout(240_000);
  await newUser(page, 'loans', { name: 'E2E Borrower' });
  const bank = await api<Created>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '500000.00',
  });
  const lender = `HDFC home loan ${Date.now().toString(36)}`;

  // 1. The list starts empty.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Loans & EMIs');
  await expect(pageHeading(page, 'Loans & EMIs')).toBeVisible();
  await expect(page.getByText('No loans yet')).toBeVisible();

  // 2. Add a loan that started ~75 days ago, creating its loan account here.
  await page.getByRole('link', { name: 'Add loan', exact: true }).first().click();
  await expect(pageHeading(page, 'Add a loan')).toBeVisible();
  await page.getByLabel('Loan type').selectOption('home');
  await page.getByLabel('Lender', { exact: true }).fill(lender);
  await page.getByRole('button', { name: 'Create a loan account', exact: true }).click();
  await page.getByLabel('Account name').fill('Home loan account');
  await page.getByLabel(/^Owed today/).fill('1000000');
  await page.getByRole('button', { name: 'Create account', exact: true }).click();
  const accountSelect = page.getByRole('combobox', { name: /Liability account/ });
  await expect(accountSelect.locator('option:checked')).toHaveText('Home loan account (INR)');
  await page.getByLabel(/^Amount borrowed/).fill('1000000');
  await page.getByLabel(/^Interest rate/).fill('8.5');
  await page.getByLabel('Start date', { exact: true }).fill(daysFromToday(-75));
  await page.getByLabel('EMI day', { exact: true }).fill('5');
  await page.getByLabel('Number of EMIs (months)').fill('240');

  // The live preview appears before saving and offers "EMIs already paid".
  const preview = page.getByRole('region', { name: /Schedule preview/ });
  await expect(
    preview.getByRole('table', { name: 'Schedule preview, one row per installment' }),
  ).toBeVisible();
  await expect(preview.getByText('240 months')).toBeVisible();
  await expect(
    page.getByText(/The loan started in the past: \d+ EMIs? (is|are) already due\./),
  ).toBeVisible();
  await preview.getByRole('button', { name: 'How is “EMI” calculated?' }).click();
  await expect(preview.getByText('Rounded up to the smallest unit of the currency.')).toBeVisible();
  await page.getByRole('button', { name: 'Save loan', exact: true }).click();

  // 3. The loan page: summary, warnings and the schedule.
  await expect(pageHeading(page, lender)).toBeVisible();
  const loanId = page.url().split('/loans/')[1] ?? '';
  expect(loanId).toMatch(/^[0-9a-f-]{36}$/);
  await expect(page.getByText('Past EMIs aren’t linked yet')).toBeVisible();
  const schedule = page.getByRole('table', { name: 'Loan schedule, one row per installment' });
  await expect(schedule).toBeVisible();
  await expect(
    schedule.getByRole('rowheader', { name: '240', exact: false }).first(),
  ).toBeVisible();
  await expect(schedule.getByText('Overdue').first()).toBeVisible();

  // 4. The first EMI is paid from the bank (set up through the API) and
  //    linked in the UI from Montra's suggestion.
  const rows = await api<{ rows: ScheduleRow[] }>(page, 'GET', `/loans/${loanId}/schedule`);
  const first = rows.rows[0];
  expect(first?.number).toBe(1);
  await api(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: bank.id,
    amount: first?.installment.amount,
    description: `${lender} EMI`,
    local_date: first?.due_on,
  });
  await page.reload();
  await expect(pageHeading(page, lender)).toBeVisible();
  const match = page.getByRole('button', { name: /^This is EMI #1:/ });
  await expect(match).toBeVisible();
  await expect(page.getByText(/Why: the payee or description names the lender/)).toBeVisible();
  await match.click();
  await expect(page.getByText('Payment linked', { exact: true })).toBeVisible();
  const firstRow = schedule.getByRole('row').nth(1);
  await expect(firstRow.getByText('Paid', { exact: true })).toBeVisible();
  await expect(firstRow.getByRole('button', { name: /^Unlink .* from EMI #1$/ })).toBeVisible();

  // 5. What if I prepay 1,00,000 in two months? Nothing is saved until Apply.
  const whatIf = page
    .getByRole('heading', { name: 'What if', exact: true })
    .locator('xpath=ancestor::section[1]');
  await whatIf.getByLabel(/^Amount prepaid/).fill('100000');
  await whatIf.getByLabel('Date', { exact: true }).fill(daysFromToday(60));
  const result = whatIf.getByRole('region', { name: 'What-if result' });
  await expect(result.getByText('Interest saved', { exact: true })).toBeVisible();
  await expect(result.getByText(/^\d+ months?$/).first()).toBeVisible();
  await expect(page.getByText('No events yet.')).toBeVisible();
  await whatIf.getByRole('button', { name: 'Apply as planned', exact: true }).click();
  await expect(page.getByText('Planned. The schedule shows it as a plan.')).toBeVisible();
  const events = page
    .getByRole('heading', { name: 'Prepayments, rate changes and more' })
    .locator('xpath=ancestor::section[1]');
  await expect(events.getByText('Prepayment', { exact: true })).toBeVisible();
  await expect(events.getByText('Planned', { exact: true })).toBeVisible();

  // 6. The debt-free planner across every debt.
  await page.getByRole('link', { name: 'Back to loans', exact: true }).click();
  await expect(pageHeading(page, 'Loans & EMIs')).toBeVisible();
  await expect(page.getByRole('link', { name: lender, exact: true })).toBeVisible();
  await page.getByRole('link', { name: 'Debt-free planner', exact: true }).click();
  await expect(pageHeading(page, 'Debt-free planner')).toBeVisible();
  await page.getByLabel(/^Extra each month/).fill('5000');
  await page.getByRole('button', { name: 'Run the plan', exact: true }).click();
  const compare = page.getByRole('table', { name: 'Strategies side by side' });
  await expect(compare).toBeVisible();
  await expect(compare.getByText('Minimum payments only')).toBeVisible();
  await expect(page.getByRole('img', { name: /debt falls to zero over \d+ months/ })).toBeVisible();
  await page.getByRole('button', { name: 'Show as table', exact: true }).click();
  await expect(
    page.getByRole('table', { name: 'Balance of each debt at the end of each month' }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Save settings', exact: true }).click();
  await expect(page.getByText('Planner settings saved')).toBeVisible();
});

test('rate change with the other mode, a foreclosure voided, and a lender table import', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'loans-events', { name: 'E2E Borrower' });
  // Setup through the API: two loan accounts and two loans (the subject is the loan page).
  const carAccount = await api<Created>(page, 'POST', '/accounts', {
    name: 'Car loan account',
    account_type: 'loan',
    currency: 'INR',
    opening_balance: '-500000.00',
  });
  const car = `SBI car loan ${Date.now().toString(36)}`;
  const carLoan = await api<Created>(page, 'POST', '/loans', {
    loan_type: 'car',
    lender_label: car,
    account_id: carAccount.id,
    principal: '500000.00',
    annual_rate: '9',
    start_on: daysFromToday(-75),
    emi_day: 5,
    tenure_months: 60,
    paid_through: 2,
  });

  // 1. A foreclosure closes the loan; voiding it reopens the loan.
  await page.goto(`/loans/${carLoan.id}`);
  await expect(pageHeading(page, car)).toBeVisible();
  const events = page
    .getByRole('heading', { name: 'Prepayments, rate changes and more' })
    .locator('xpath=ancestor::section[1]');
  await events.getByRole('button', { name: 'Record a foreclosure', exact: true }).click();
  const foreclose = page.getByRole('dialog', { name: 'Record a foreclosure' });
  await expect(
    foreclose.getByText('A foreclosure closes the loan. Voiding it reopens the loan.'),
  ).toBeVisible();
  await foreclose.getByLabel(/^Foreclosure charge/).fill('1000');
  await foreclose.getByLabel('Date', { exact: true }).fill(daysFromToday(0));
  await expect(
    foreclose.getByRole('table', { name: 'Before and after, side by side' }),
  ).toBeVisible();
  await foreclose.getByRole('button', { name: 'Confirm and record', exact: true }).click();
  await expect(page.getByText('Recorded. The schedule is updated.', { exact: true })).toBeVisible();
  await expect(foreclose).toBeHidden();
  await expect(page.getByText('Closed by foreclosure.', { exact: true })).toBeVisible();
  await expect(
    events.getByRole('button', { name: 'Record a rate change', exact: true }),
  ).toBeHidden();

  await events.getByRole('button', { name: 'Void', exact: true }).click();
  const voiding = page.getByRole('dialog', { name: 'Void this Foreclosure?' });
  await expect(voiding.getByText(/the loan reopens/)).toBeVisible();
  await voiding.getByLabel(/^Reason/).fill('Entered by mistake');
  await voiding.getByRole('button', { name: 'Void', exact: true }).click();
  await expect(page.getByText('Event voided', { exact: true })).toBeVisible();
  await expect(events.getByText('Voided: Entered by mistake', { exact: true })).toBeVisible();

  // 2. A rate change that keeping the EMI could never repay: Montra says so
  //    and offers changing the EMI instead, previewed before recording.
  await events.getByRole('button', { name: 'Record a rate change', exact: true }).click();
  const rate = page.getByRole('dialog', { name: 'Record a rate change' });
  await rate.getByLabel(/^New rate/).fill('30');
  await rate.getByLabel(/^From EMI number/).fill('5');
  await expect(rate.getByText(/the EMI doesn’t cover the interest/)).toBeVisible();
  await expect(
    rate.getByRole('button', { name: 'Confirm and record', exact: true }),
  ).toBeDisabled();
  await rate
    .getByRole('button', { name: 'Use “Change the EMI, keep the end date” instead', exact: true })
    .click();
  await expect(
    rate.getByRole('radio', { name: 'Change the EMI, keep the end date' }),
  ).toBeChecked();
  await expect(rate.getByRole('table', { name: 'Before and after, side by side' })).toBeVisible();
  await rate.getByRole('button', { name: 'Confirm and record', exact: true }).click();
  await expect(page.getByText('Recorded. The schedule is updated.', { exact: true })).toBeVisible();
  await expect(rate).toBeHidden();
  await expect(events.getByText('Rate change', { exact: true })).toBeVisible();

  // 3. A short loan switched to the lender's own table, imported in a dialog
  //    and compared row by row with Montra's schedule before saving.
  const gadgetAccount = await api<Created>(page, 'POST', '/accounts', {
    name: 'Consumer EMI account',
    account_type: 'loan',
    currency: 'INR',
    opening_balance: '-30000.00',
  });
  const gadget = `Bajaj EMI ${Date.now().toString(36)}`;
  const gadgetLoan = await api<Created>(page, 'POST', '/loans', {
    loan_type: 'consumer_durable',
    lender_label: gadget,
    account_id: gadgetAccount.id,
    principal: '30000.00',
    annual_rate: '12',
    start_on: daysFromToday(10),
    emi_day: 5,
    tenure_months: 3,
  });
  const { rows } = await api<{ rows: ScheduleRow[] }>(
    page,
    'GET',
    `/loans/${gadgetLoan.id}/schedule`,
  );
  expect(rows).toHaveLength(3);
  // The lender charged ₹1 more interest (and ₹1 less principal) in EMI #2.
  const csv = rows
    .map((row) => {
      const off = row.number === 2 ? 100 : 0;
      return [
        row.number,
        row.due_on,
        row.installment.amount,
        shift(row.interest.amount, off),
        shift(row.principal.amount, -off),
      ].join(',');
    })
    .join('\n');
  await page.goto(`/loans/${gadgetLoan.id}`);
  await expect(pageHeading(page, gadget)).toBeVisible();
  await page.getByRole('button', { name: 'Import the lender’s table', exact: true }).click();
  const lender = page.getByRole('dialog', { name: 'Import the lender’s table' });
  await lender.getByLabel('Paste the lender’s table').fill(csv);
  await lender.getByRole('button', { name: 'Read the table', exact: true }).click();
  const review = lender.getByRole('table', { name: 'Rows read from the lender’s table' });
  await expect(review).toBeVisible();
  await expect(lender.getByText('3 rows read.', { exact: true })).toBeVisible();
  await expect(review.getByRole('row').nth(1).getByText('Same', { exact: true })).toBeVisible();
  await expect(review.getByRole('row').nth(2).getByText('Differs', { exact: true })).toBeVisible();
  await lender.getByRole('button', { name: 'Use this table as the schedule', exact: true }).click();
  await expect(page.getByText('Lender’s table saved', { exact: true })).toBeVisible();
  await expect(lender).toBeHidden();
  await expect(
    page.getByText('This loan follows the lender’s table.', { exact: true }),
  ).toBeVisible();
  const schedule = page.getByRole('table', { name: 'Loan schedule, one row per installment' });
  await expect(
    schedule.getByRole('columnheader', { name: 'Interest difference', exact: true }),
  ).toBeVisible();
});
