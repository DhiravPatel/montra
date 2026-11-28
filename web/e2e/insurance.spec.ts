import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Insurance Tracker (WAVE4 §2) against the local Go API, through the UI:
 * add a health policy whose first premium is already past due (in grace),
 * see that the full policy number is never kept, record the premium from
 * the due row so the policy is active again with nothing left to pay this
 * term (the next yearly date falls after its end), see "Add to Tax Saver" offered (nothing added), set a health cover
 * target and read "Below your target by", log a claim, renew for a new term
 * with the history kept, and delete the policy after confirming while its
 * transaction stays. Nothing is written to the database directly.
 * Run with: E2E_PORT=5202 PW_CHANNEL=chrome pnpm exec playwright test insurance.spec.ts
 */

function shift(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() + days);
  return today.toISOString().slice(0, 10);
}

function nextYear(date: string): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCFullYear(d.getUTCFullYear() + 1);
  return d.toISOString().slice(0, 10);
}

interface Detail {
  policy: { id: string; status: string; next_due_on?: string; version: number };
  payments: { transaction?: { id: string } }[];
  terms: unknown[];
  claims: unknown[];
}

test('add a policy, pay a premium, set a target, log a claim, renew and delete', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'ins', { name: 'E2E Insured' });
  await api(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '100000',
  });

  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Insurance');
  await expect(pageHeading(page, 'Insurance')).toBeVisible();
  await expect(page.getByText('No policies yet')).toBeVisible();

  // 1. A yearly health policy whose first premium was due 10 days ago.
  const firstDue = shift(-10);
  await page.getByRole('link', { name: 'Add policy', exact: true }).first().click();
  await expect(pageHeading(page, 'Add a policy')).toBeVisible();
  await page.getByLabel(/^Kind of policy/).selectOption('health');
  await page.getByLabel(/^Label/).fill('Family floater');
  await page.getByLabel(/^Insurer/).fill('Care Health');
  // Only the last 4 characters are ever kept.
  const ref = page.getByLabel(/^Last 4 characters of the policy number/);
  await ref.fill('AB-12345678');
  await expect(ref).toHaveValue(/^[A-Za-z0-9]{1,4}$/);
  await ref.fill('5678');
  await page.getByLabel(/^Start date/).fill(firstDue);
  await page.getByLabel(/^End date/).fill(shift(354));
  await page.getByLabel(/^Cover \(sum insured\)/).fill('500000');
  await page
    .getByLabel(/^Premium/)
    .first()
    .fill('18000');
  await page.getByLabel(/^How often/).selectOption('yearly');
  await page.getByLabel(/^First premium date/).fill(firstDue);
  await page.getByLabel(/^Grace days/).fill('30');
  await page.getByRole('button', { name: 'Add policy', exact: true }).click();
  await expect(pageHeading(page, 'Family floater')).toBeVisible();
  await expect(page.getByText('In its grace period')).toBeVisible();
  const policyId = page.url().split('/').pop() ?? '';
  expect(policyId).toMatch(/^[0-9a-f-]{36}$/);
  const created = await api<Detail>(page, 'GET', `/insurance/policies/${policyId}`);
  expect(created.policy.status).toBe('in_grace');
  expect(created.policy.next_due_on).toBe(firstDue);

  // 2. Record the premium from the due row: the next due date moves a year on.
  const schedule = page.getByRole('region', { name: 'Premium schedule' });
  // On a phone the row can sit under the fixed tab bar after scrolling; the
  // keyboard reaches the button the same way on every width.
  const payButton = schedule.getByRole('button', { name: /^Pay/ }).first();
  await payButton.focus();
  await page.keyboard.press('Enter');
  const pay = page.getByRole('dialog', { name: /^Pay the premium due/ });
  await pay.getByText('Record the expense now').click();
  await pay.getByLabel(/^Paid from/).selectOption({ label: 'Salary account' });
  await pay.getByRole('button', { name: 'Record and mark paid' }).click();
  await expect(pay).toBeHidden();
  await expect(page.getByText('In its grace period')).toBeHidden();
  const paid = await api<Detail>(page, 'GET', `/insurance/policies/${policyId}`);
  expect(paid.policy.status).toBe('active');
  // The next yearly date falls after the term's end, so nothing is waiting.
  expect(nextYear(firstDue) > shift(354)).toBe(true);
  expect(paid.policy.next_due_on).toBeUndefined();
  await expect(schedule.getByRole('row')).toHaveCount(2);
  await expect(schedule.getByRole('cell', { name: 'Paid', exact: true })).toBeVisible();
  await expect(schedule.getByRole('button', { name: /^Pay/ })).toHaveCount(0);
  const txId = paid.payments[0]?.transaction?.id ?? '';
  expect(txId).toMatch(/^[0-9a-f-]{36}$/);
  // A paid health premium offers the Tax Saver; nothing is added by itself.
  const taxLink = page.getByRole('link', { name: 'Add to Tax Saver' });
  await expect(taxLink).toBeVisible();
  await expect(taxLink).toHaveAttribute('href', new RegExp(`transaction_id=${txId}`));

  // 3. Cover on record against the person's own health target.
  await page.getByRole('link', { name: 'Back to insurance' }).first().click();
  await expect(pageHeading(page, 'Insurance')).toBeVisible();
  await page
    .getByRole('button', { name: /Set your own target.*Health cover/ })
    .first()
    .click();
  const target = page.getByRole('dialog', { name: /Your health cover target/ });
  await target.getByLabel(/^Target/).fill('1000000');
  await target.getByRole('button', { name: 'Save target' }).click();
  await expect(target).toBeHidden();
  await expect(page.getByText(/Below your target by/)).toBeVisible();

  // 4. Log a claim on the policy.
  await page.getByRole('link', { name: 'Family floater' }).first().click();
  await expect(pageHeading(page, 'Family floater')).toBeVisible();
  await page.getByRole('button', { name: 'Log a claim', exact: true }).click();
  const claim = page.getByRole('dialog', { name: 'Log a claim' });
  await claim.getByLabel(/^Claim date/).fill(shift(-2));
  await claim.getByLabel(/^What for/).fill('Knee surgery');
  await claim.getByLabel(/^Amount claimed/).fill('80000');
  await claim.getByRole('button', { name: 'Log claim' }).click();
  await expect(claim).toBeHidden();
  await expect(page.getByText('Knee surgery')).toBeVisible();

  // 5. Renew for a new term: the dates are prefilled, the old term is kept.
  await page.getByRole('button', { name: 'Renew for a new term', exact: true }).click();
  const renew = page.getByRole('dialog', { name: 'Renew for a new term' });
  await expect(renew.getByLabel(/^Start date/)).toHaveValue(shift(355));
  await renew.getByLabel(/^Cover \(sum insured\)/).fill('750000');
  await renew
    .getByLabel(/^Premium/)
    .first()
    .fill('21000');
  await renew.getByRole('button', { name: 'Renew', exact: true }).click();
  await expect(renew).toBeHidden();
  const renewed = await api<Detail>(page, 'GET', `/insurance/policies/${policyId}`);
  expect(renewed.terms).toHaveLength(2);
  expect(renewed.payments).toHaveLength(1);
  expect(renewed.claims).toHaveLength(1);
  await expect(page.getByRole('region', { name: 'Terms' }).getByText(/750,?000/)).toBeVisible();

  // 6. Delete after confirming: linked transactions stay untouched.
  await page.getByRole('button', { name: 'Delete policy', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: /Delete “Family floater”/ });
  await expect(confirm.getByText(/Linked transactions stay untouched/)).toBeVisible();
  await confirm.getByRole('button', { name: 'Delete policy', exact: true }).click();
  await expect(pageHeading(page, 'Insurance')).toBeVisible();
  await expect(page.getByText('No policies yet')).toBeVisible();
  const tx = await api<{ status: string }>(page, 'GET', `/transactions/${txId}`);
  expect(tx.status).toBe('posted');
});
