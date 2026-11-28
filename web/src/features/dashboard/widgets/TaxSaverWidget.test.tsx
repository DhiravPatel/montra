import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeTaxSummary } from '@/tests/taxSaverFixtures';

const returning = () => makeUser({ onboarding_completed: true });

function onlyTaxSaver() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [
    { key: 'tax_saver', position: 0, visible: true, settings: {} },
    { key: 'balances', position: 1, visible: true, settings: {} },
  ];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('TaxSaverWidget', () => {
  it('shows the FY, the Act, the disclaimer, the review badge and the sections in season', async () => {
    onlyTaxSaver();
    server.use(
      http.get(`${API}/tax-saver/summary`, () => HttpResponse.json(envelope(makeTaxSummary()))),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Tax Saver' });
    expect(await within(card).findByText('FY 2026-27')).toBeVisible();
    expect(within(card).getByText('Income-tax Act, 2025')).toBeVisible();
    expect(within(card).getByText('Pending review')).toBeVisible();
    expect(
      within(card).getByText(
        'Limits for FY 2026-27 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.',
      ),
    ).toBeVisible();
    expect(within(card).getByRole('meter', { name: 'Investments and insurance' })).toHaveAttribute(
      'aria-valuenow',
      '70',
    );
    // The bar stops at the limit; the excess is said in words.
    expect(
      within(card).getByRole('meter', { name: 'Health insurance: you and family' }),
    ).toHaveAttribute('aria-valuenow', '100');
    expect(within(card).getByText('₹5,000.00 over the limit, not counted')).toBeVisible();
    expect(within(card).getByRole('link', { name: '1 pulled amount to confirm' })).toHaveAttribute(
      'href',
      '/tax-saver',
    );
    expect(within(card).getByRole('link', { name: /Open Tax Saver/ })).toHaveAttribute(
      'href',
      '/tax-saver',
    );
    await expectNoAxeViolations();
  });

  it('draws nothing outside January–March unless pinned', async () => {
    onlyTaxSaver();
    let served = false;
    server.use(
      http.get(`${API}/tax-saver/summary`, () => {
        served = true;
        return HttpResponse.json(envelope(makeTaxSummary({ show: false, in_season: false })));
      }),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    await screen.findByRole('region', { name: 'Balances' });
    await vi.waitFor(() => {
      expect(served).toBe(true);
    });
    await vi.waitFor(() => {
      expect(screen.queryByRole('region', { name: 'Tax Saver' })).not.toBeInTheDocument();
    });
  });

  it('says when there is no limits table for this year (pinned)', async () => {
    onlyTaxSaver();
    server.use(
      http.get(`${API}/tax-saver/summary`, () =>
        HttpResponse.json(
          envelope(
            makeTaxSummary({
              in_season: false,
              pinned: true,
              supported: false,
              limits: undefined,
              categories: [],
              pending_sources: 0,
              entry_count: 0,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole('region', { name: 'Tax Saver' });
    expect(await within(card).findByText('No limits table for this year yet')).toBeVisible();
    expect(within(card).queryByRole('meter')).not.toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    onlyTaxSaver();
    server.use(
      http.get(`${API}/tax-saver/summary`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    expect(await screen.findByText('We couldn’t load your Tax Saver')).toBeVisible();
  });
});
