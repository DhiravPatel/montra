import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { receiptPng } from './support/files';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Tax Saver Tracker (WAVE3 §6) against the local Go API, through the UI:
 * a home loan (added through the API: it is not the subject) is offered as
 * a source; confirm it and see its paid principal and interest in the
 * section bars; add a health insurance premium by hand with a proof;
 * generate rent receipts; export a proof pack and download it; and check
 * that every screen shows the FY, the Act, the disclaimer and the
 * "Pending review" badge. Nothing touches the database.
 * Run with: E2E_PORT=5213 PW_CHANNEL=chrome pnpm exec playwright test e2e/tax-saver.spec.ts --project=desktop-chromium
 */

interface Created {
  id: string;
}

interface Money {
  amount: string;
  amount_minor: number;
}

interface Overview {
  limits: { fy: string; start_year: number; pending_review: boolean };
  investments_connected: boolean;
  sources: { id: string; status: string; lines: { category: string; amount: Money }[] }[];
  categories: { category: string; pulled: Money; entered: Money; total: Money }[];
}

const DISCLAIMER =
  /Limits for FY \d{4}-\d{2} as recorded by Montra\. These deductions apply only under the old tax regime\. Check with a tax professional\./;

/** The limits notice every Tax Saver screen shows: FY, Act, disclaimer and the review badge. */
async function expectLimitsNotice(page: Page, fy: string) {
  const notice = page.getByRole('region', { name: `Limits for FY ${fy}` });
  await expect(notice).toBeVisible();
  await expect(notice.getByText(`FY ${fy}`, { exact: true })).toBeVisible();
  await expect(notice.getByText(/^Income-tax Act, (1961|2025)$/)).toBeVisible();
  await expect(notice.getByText(DISCLAIMER)).toBeVisible();
  await expect(notice.getByText('Pending review', { exact: true })).toBeVisible();
}

/** The financial year (April–March) a date is in, as its start year. */
function fyStart(date: string): number {
  const [year = 0, month = 0] = date.split('-').map(Number);
  return month >= 4 ? year : year - 1;
}

test('confirm a pulled home loan, add a premium with a proof, make rent receipts and a proof pack', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'taxsaver', { name: 'E2E Taxpayer' });
  const today = todayInKolkata();
  const start = fyStart(today);
  const fy = `${start}-${String((start + 1) % 100).padStart(2, '0')}`;

  // A home loan disbursed at the start of this financial year, with five EMIs
  // already paid (all inside the year): the setup, through the API.
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Home loan account',
    account_type: 'loan',
    currency: 'INR',
    opening_balance: '-3000000.00',
  });
  const lender = `HDFC home loan ${Date.now().toString(36)}`;
  await api<Created>(page, 'POST', '/loans', {
    loan_type: 'home',
    lender_label: lender,
    account_id: account.id,
    principal: '3000000.00',
    annual_rate: '8.5',
    start_on: `${start}-04-10`,
    emi_day: 5,
    tenure_months: 240,
    paid_through: 5,
  });

  // 1. The overview: the loan is offered as a source and waits to be confirmed.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Tax Saver');
  await expect(pageHeading(page, 'Tax Saver')).toBeVisible();
  await expectLimitsNotice(page, fy);
  const sources = page.getByRole('region', { name: 'Pulled from Loans and Investments' });
  await expect(sources.getByRole('heading', { name: lender })).toBeVisible();
  await expect(sources.getByText('Waiting for you', { exact: true })).toBeVisible();
  // Investments are wired in the API, so PPF, ELSS and NPS are pulled: no
  // "enter them by hand" notice. Without them wired, the notice says so.
  const before = await api<Overview>(page, 'GET', `/tax-saver/years/${start}`);
  const notPulled = page.getByText(/PPF, ELSS and NPS contributions are not pulled/);
  if (before.investments_connected) await expect(notPulled).toHaveCount(0);
  else await expect(notPulled).toBeVisible();

  // 2. Confirm it: its paid principal and interest now count in the bars.
  const [decided] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().includes('/sources/loan/') && response.request().method() === 'PUT',
    ),
    sources.getByRole('button', { name: `Confirm ${lender}`, exact: true }).click(),
  ]);
  expect(decided.ok()).toBe(true);
  await expect(sources.getByText('Counted', { exact: true })).toBeVisible();
  const overview = await api<Overview>(page, 'GET', `/tax-saver/years/${start}`);
  const source = overview.sources[0];
  expect(source?.status).toBe('confirmed');
  const interestLine = source?.lines.find(
    (line) => line.category === 'home_loan_interest_self_occupied',
  );
  const principalLine = source?.lines.find((line) => line.category === 'home_loan_principal');
  expect(interestLine?.amount.amount_minor ?? 0).toBeGreaterThan(0);
  expect(principalLine?.amount.amount_minor ?? 0).toBeGreaterThan(0);
  const interest = overview.categories.find(
    (row) => row.category === 'home_loan_interest_self_occupied',
  );
  expect(interest?.pulled.amount).toBe(interestLine?.amount.amount);
  const interestBar = page.getByRole('article', { name: 'Home-loan interest (self-occupied)' });
  const meter = interestBar.getByRole('meter');
  await expect(meter).not.toHaveAttribute('aria-valuenow', '0');
  await expect(interestBar.getByText('Pulled', { exact: true })).toBeVisible();
  const principalBar = page.getByRole('article', { name: 'Home-loan principal' });
  await expect(
    principalBar.getByText(/Counted inside the investments and insurance limit/).first(),
  ).toBeVisible();
  await expect(
    page.getByRole('article', { name: 'Investments and insurance' }).getByRole('meter'),
  ).not.toHaveAttribute('aria-valuenow', '0');

  // 3. A health insurance premium by hand, with a proof (a PNG without location).
  await page.getByRole('link', { name: 'Add entry', exact: true }).first().click();
  await expect(pageHeading(page, 'Add a Tax Saver entry')).toBeVisible();
  await expectLimitsNotice(page, fy);
  await page.getByLabel('Category', { exact: true }).selectOption('health_insurance_self_family');
  await page.getByLabel('Description', { exact: true }).fill('Family floater premium');
  await page.getByLabel(/^Amount/).fill('18500');
  await page.getByLabel('Date', { exact: true }).fill(today);
  await page.getByLabel(/^Reference/).fill('4821');
  const [uploaded] = await Promise.all([
    page.waitForResponse(
      (response) => response.url().includes('/complete') && response.request().method() === 'POST',
    ),
    page
      .getByLabel('Add a proof', { exact: true })
      .setInputFiles(receiptPng('premium-receipt.png')),
  ]);
  expect(uploaded.ok()).toBe(true);
  await expect(page.getByRole('button', { name: /^Don’t attach premium-receipt/ })).toBeVisible();
  await page.getByRole('button', { name: 'Add entry', exact: true }).click();
  await expect(pageHeading(page, 'Family floater premium')).toBeVisible();
  await expectLimitsNotice(page, fy);
  await expect(page.getByRole('button', { name: /^Open premium-receipt/ })).toBeVisible();
  await expect(page.getByText('Ref. ending 4821')).toBeVisible();

  // The section shows it with its proof.
  await page.getByRole('link', { name: /^Back to Health insurance: you and family/ }).click();
  await expect(pageHeading(page, 'Health insurance: you and family')).toBeVisible();
  await expectLimitsNotice(page, fy);
  const section = page.getByRole('article', { name: 'Health insurance: you and family' });
  await expect(section.getByRole('meter')).toHaveAttribute('aria-valuenow', '74');
  await expect(
    page.getByRole('link', { name: 'Family floater premium', exact: true }),
  ).toBeVisible();

  // 4. Rent receipts: no PAN field, a blank PAN line on the PDF.
  await page.getByRole('link', { name: `Back to FY ${fy}` }).click();
  await expect(pageHeading(page, 'Tax Saver')).toBeVisible();
  await page.getByRole('link', { name: 'Make rent receipts', exact: true }).click();
  await expect(pageHeading(page, 'Rent receipts')).toBeVisible();
  await expectLimitsNotice(page, fy);
  await expect(page.getByLabel(/PAN/)).toHaveCount(0);
  await expect(page.getByText('The landlord’s PAN line is left blank')).toBeVisible();
  await page.getByLabel('Tenant’s name', { exact: true }).fill('E2E Taxpayer');
  await page.getByLabel('Landlord’s name', { exact: true }).fill('R. Mehta');
  await page.getByLabel(/^Property address/).fill('Flat 4B, 12th Main, Indiranagar, Bengaluru');
  await page.getByLabel(/^Monthly rent/).fill('25000');
  await page.getByLabel('From month', { exact: true }).selectOption(`${start}-04`);
  await page.getByLabel('To month', { exact: true }).selectOption(`${start + 1}-03`);
  await page.getByRole('radio', { name: 'Quarter', exact: true }).check();
  await page.getByRole('button', { name: 'Make receipts', exact: true }).click();
  await expect(page.getByText('4 rent receipts are ready').first()).toBeVisible();
  const [rentAccess, rentDownload] = await Promise.all([
    page.waitForResponse((response) => response.url().endsWith('/access')),
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download receipts (PDF)', exact: true }).click(),
  ]);
  expect(rentAccess.ok()).toBe(true);
  expect(rentDownload.suggestedFilename()).toMatch(/\.pdf$/);

  // 5. The proof pack, with the proofs; the download link works.
  await page.getByRole('link', { name: `Back to FY ${fy}` }).click();
  await page.getByRole('link', { name: 'Export a proof pack', exact: true }).click();
  await expect(pageHeading(page, 'Proof pack')).toBeVisible();
  await expectLimitsNotice(page, fy);
  await expect(page.getByRole('checkbox', { name: /Include the proof files/ })).toBeChecked();
  const [packResponse] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().includes('/proof-pack') && response.request().method() === 'POST',
    ),
    page.getByRole('button', { name: 'Export proof pack', exact: true }).click(),
  ]);
  expect(packResponse.ok()).toBe(true);
  expect(JSON.stringify(await packResponse.json())).not.toContain('"url"');
  await expect(page.getByText('Your proof pack is ready').first()).toBeVisible();
  const [packAccess, packDownload] = await Promise.all([
    page.waitForResponse((response) => response.url().endsWith('/access')),
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download PDF', exact: true }).first().click(),
  ]);
  expect(packAccess.ok()).toBe(true);
  expect(packDownload.suggestedFilename()).toMatch(/\.pdf$/);
  const link = ((await packAccess.json()) as { data: { url: string } }).data.url;
  const fetched = await page.request.get(link);
  expect(fetched.ok()).toBe(true);
  expect(fetched.headers()['content-type']).toContain('application/pdf');
  // The CSV is there too.
  await expect(
    page.getByRole('button', { name: /^Download CSV: Proof pack, made/ }).first(),
  ).toBeVisible();

  // 6. The overview still shows the disclaimer and the review badge.
  await page.getByRole('link', { name: `Back to FY ${fy}` }).click();
  await expect(pageHeading(page, 'Tax Saver')).toBeVisible();
  await expectLimitsNotice(page, fy);
});
