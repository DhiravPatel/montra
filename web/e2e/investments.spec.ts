import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Investments & Net Worth (WAVE3 §3) against the local Go API, through the
 * UI: add a fixed deposit and read its maturity "as per these terms" with
 * the calculation and rounding, then edit it (masked_only refused, the
 * bank's figure labelled "As per bank"); add a mutual fund, record a SIP flow and a
 * value, and read the XIRR the server computed from the listed flows; then
 * the net-worth timeline with its parts and the no-double-counting rule.
 * Nothing is written to the database directly.
 * Run with: E2E_PORT=5211 PW_CHANNEL=chrome pnpm exec playwright test e2e/investments.spec.ts --project=desktop-chromium
 */

function daysAgo(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() - days);
  return today.toISOString().slice(0, 10);
}

interface Detail {
  holding: { id: string };
  xirr: { available: boolean; rate_percent?: string };
}

test('add an FD and a mutual fund, read maturity and XIRR, then net worth', async ({ page }) => {
  test.setTimeout(180_000);
  await newUser(page, 'inv', { name: 'E2E Investor' });

  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Investments');
  await expect(pageHeading(page, 'Investments')).toBeVisible();
  await expect(page.getByText('No investments yet')).toBeVisible();

  // 1. A fixed deposit: ₹1,00,000 at 7 % for 60 months, compounded quarterly.
  await page.getByRole('link', { name: 'Add investment', exact: true }).first().click();
  await expect(pageHeading(page, 'Add an investment')).toBeVisible();
  await page.getByLabel(/^Label/).fill('SBI FD');
  await page.getByLabel(/^Principal/).fill('100000');
  await page.getByLabel(/^Annual rate/).fill('7');
  await page.getByLabel(/^Tenure in months/).fill('60');
  const preview = page.getByRole('region', { name: 'Maturity preview' });
  await expect(preview.getByText('As per these terms')).toBeVisible();
  await preview.getByRole('button', { name: 'Show the calculation' }).click();
  await expect(preview.getByTestId('maturity-exact')).toHaveText('141477.819576');
  await page.getByRole('button', { name: 'Add investment', exact: true }).click();
  await expect(pageHeading(page, 'SBI FD')).toBeVisible();
  await expect(page.getByText('As per these terms')).toBeVisible();
  await page.getByRole('button', { name: 'Show the calculation' }).click();
  await expect(page.getByTestId('maturity-exact')).toHaveText('141477.819576');
  await expect(page.getByText(/141477\.819576 → 141477\.82/)).toBeVisible();
  await expect(page.getByTestId('maturity-formula')).toContainText('P × (1 + r ÷ n)^q');

  // Edit: an account number in the label is refused (masked_only, in the
  // interface's words); the bank's figure relabels the maturity "As per bank".
  await page.getByRole('button', { name: 'Edit investment', exact: true }).click();
  const edit = page.getByRole('dialog', { name: 'Edit investment' });
  await edit.getByLabel(/^Label/).fill('SBI FD 12345678');
  await edit.getByRole('button', { name: 'Save changes' }).click();
  await expect(edit.getByText(/never stores account or folio numbers/).first()).toBeVisible();
  await edit.getByLabel(/^Label/).fill('SBI FD');
  await edit.getByLabel(/^Maturity amount as per bank/).fill('141480');
  await edit.getByRole('button', { name: 'Save changes' }).click();
  await expect(edit).toBeHidden();
  await expect(page.getByText('As per bank', { exact: true })).toBeVisible();

  // 2. A mutual fund started 400 days ago with ₹10,000.
  await page.getByRole('link', { name: 'Back to investments' }).click();
  await page.getByRole('link', { name: 'Add investment', exact: true }).first().click();
  await page.getByLabel(/^Type/).selectOption('mutual_fund');
  await page.getByLabel(/^Label/).fill('Index fund');
  await page.getByLabel(/^Started on/).fill(daysAgo(400));
  await page.getByLabel(/^Amount invested at the start/).fill('10000');
  await page.getByRole('button', { name: 'Add investment', exact: true }).click();
  await expect(pageHeading(page, 'Index fund')).toBeVisible();
  await expect(page.getByTestId('xirr-value')).toContainText('Not enough data');
  const holdingId = page.url().split('/').pop() ?? '';
  expect(holdingId).toMatch(/^[0-9a-f-]{36}$/);

  // A SIP installment 200 days ago, through the flow dialog.
  await page.getByRole('button', { name: 'Record a flow', exact: true }).click();
  const flow = page.getByRole('dialog', { name: 'Record a flow' });
  await flow.getByLabel(/^Kind/).selectOption('sip');
  await flow.getByLabel(/^Date/).fill(daysAgo(200));
  await flow.getByLabel(/^Amount/).fill('5000');
  await flow.getByRole('button', { name: 'Save flow' }).click();
  await expect(flow).toBeHidden();

  // Today's value: 1,000 units at NAV 16.5.
  await page.getByRole('button', { name: 'Update value', exact: true }).click();
  const value = page.getByRole('dialog', { name: 'Update value' });
  await value.getByText('Units × NAV or price').click();
  await value.getByRole('textbox', { name: 'Units', exact: true }).fill('1000');
  await value.getByLabel(/^NAV or price per unit/).fill('16.5');
  await value.getByRole('button', { name: 'Save value' }).click();
  await expect(value).toBeHidden();

  // The XIRR shown is the server's, computed from the listed flows.
  const detail = await api<Detail>(page, 'GET', `/investments/holdings/${holdingId}`);
  expect(detail.xirr.available).toBe(true);
  await expect(page.getByTestId('xirr-value')).toHaveText(
    `${detail.xirr.rate_percent ?? ''} % a year`,
  );
  await page.getByRole('button', { name: 'Show the flows used' }).first().click();
  await expect(
    page.getByRole('table', { name: 'Flows used for XIRR' }).getByRole('row'),
  ).toHaveCount(4);

  // 3. Net worth: today's parts per currency, with the rule shown.
  await page.getByRole('link', { name: 'Back to investments' }).click();
  await expect(page.getByRole('link', { name: 'Index fund' })).toBeVisible();
  await page
    .getByRole('navigation', { name: 'Investments' })
    .getByRole('link', { name: 'Net worth' })
    .click();
  await expect(pageHeading(page, 'Net worth')).toBeVisible();
  await expect(page.getByTestId('no-double-counting')).toContainText('counts its balance once');
  const breakdown = page.getByRole('table', { name: /Breakdown on/ });
  const holdingsRow = breakdown.getByRole('row', { name: /Investments \(not in an account\)/ });
  // FD at cost 1,00,000 + fund value 16,500.
  await expect(holdingsRow).toContainText(/1,?16,500\.00/);
  await expect(breakdown.getByRole('row', { name: /^Total/ })).toContainText(/1,?16,500\.00/);
  await expect(page.getByRole('figure', { name: /Net worth over time/ })).toBeVisible();
});
