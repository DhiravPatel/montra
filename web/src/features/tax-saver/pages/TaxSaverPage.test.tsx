import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { money } from '@/tests/financeFixtures';
import {
  LOAN_SOURCE,
  makeLimits,
  makeOverview,
  makeRow,
  makeSource,
  makeYears,
  NPS_SOURCE,
  serveOverview,
} from '@/tests/taxSaverFixtures';

const signedIn = () => makeUser({ onboarding_completed: true });

describe('TaxSaverPage', () => {
  it('shows the FY, the Act, the disclaimer, the review badge and each section against its limit', async () => {
    serveOverview();
    const user = userEvent.setup();
    const { container } = renderRoute('/tax-saver', { user: signedIn() });
    await findPageHeading('Tax Saver');

    const limits = await screen.findByRole('region', { name: 'Limits for FY 2026-27' });
    expect(within(limits).getByText('FY 2026-27')).toBeInTheDocument();
    expect(within(limits).getByText('Income-tax Act, 2025')).toBeInTheDocument();
    expect(within(limits).getByText('Pending review')).toBeInTheDocument();
    expect(
      within(limits).getByText(
        'Limits for FY 2026-27 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.',
      ),
    ).toBeInTheDocument();

    // The bar is capped at the limit; room left is shown, the excess separately.
    const investments = screen.getByRole('article', { name: 'Investments and insurance' });
    expect(within(investments).getAllByText(/formerly 80C/)[0]).toBeInTheDocument();
    expect(within(investments).getByRole('meter')).toHaveAttribute('aria-valuenow', '70');
    expect(within(investments).getByText('₹105,000.00 of ₹150,000.00 counted')).toBeVisible();
    expect(within(investments).getByText('₹45,000.00 room left')).toBeVisible();
    const health = screen.getByRole('article', { name: 'Health insurance: you and family' });
    expect(within(health).getByRole('meter')).toHaveAttribute('aria-valuenow', '100');
    expect(within(health).getByText('Limit reached')).toBeVisible();
    expect(within(health).getByText('₹5,000.00 over the limit, not counted')).toBeVisible();
    const principal = screen.getByRole('article', { name: 'Home-loan principal' });
    expect(within(principal).queryByRole('meter')).not.toBeInTheDocument();
    expect(
      within(principal).getByText('Counted inside the investments and insurance limit.', {
        selector: 'p:not([lang])',
      }),
    ).toBeVisible();
    const rent = screen.getByRole('article', { name: 'Rent paid' });
    expect(within(rent).getByText('₹0.00 tracked (no limit)')).toBeVisible();
    expect(screen.getByRole('link', { name: 'Investments and insurance' })).toHaveAttribute(
      'href',
      '/tax-saver/years/2026/categories/investments_and_insurance',
    );

    // How it is calculated.
    await user.click(
      within(investments).getByRole('button', {
        name: 'How is Investments and insurance calculated?',
      }),
    );
    expect(within(investments).getByText(/counted = min\(total, limit\)/)).toBeVisible();
    expect(within(investments).getByText('None (exact paise)')).toBeVisible();

    // Investments are not pulled yet: enter them by hand.
    expect(
      screen.getByText(
        'PPF, ELSS and NPS contributions are not pulled from Investments yet. Enter them by hand.',
      ),
    ).toBeVisible();
    expect(screen.getByRole('link', { name: 'Make rent receipts' })).toHaveAttribute(
      'href',
      '/tax-saver/years/2026/rent-receipts',
    );
    expect(screen.getByRole('link', { name: 'Export a proof pack' })).toHaveAttribute(
      'href',
      '/tax-saver/years/2026/proof-pack',
    );
    await expectNoAxeViolations(container);
  });

  it('confirms a pulled source the first time, and offers NPS its categories', async () => {
    const state = serveOverview(
      makeOverview({
        sources: [
          makeSource(),
          makeSource({
            kind: 'investment',
            id: NPS_SOURCE,
            label: 'NPS Tier I',
            detail: 'nps',
            category: 'nps_additional',
            category_options: ['investments_and_insurance', 'nps_additional'],
            lines: [
              {
                part: 'contribution',
                category: 'nps_additional',
                amount: { amount: '50000.00', amount_minor: 5000000, currency: 'INR' },
              },
            ],
          }),
        ],
      }),
    );
    const sent: { path: string; body: unknown }[] = [];
    server.use(
      http.put(`${API}/tax-saver/years/2026/sources/:kind/:id`, async ({ request, params }) => {
        sent.push({
          path: `${String(params.kind)}/${String(params.id)}`,
          body: await request.json(),
        });
        state.overview = makeOverview({
          pending_sources: 0,
          sources: [makeSource({ status: 'confirmed', counted: true, version: 1 })],
        });
        return HttpResponse.json(envelope(state.overview));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver', { user: signedIn() });
    await screen.findByRole('heading', { name: 'HDFC home loan' });
    expect(
      screen.getByText('1 pulled amount is waiting for you to confirm or ignore it.'),
    ).toBeVisible();

    await user.click(screen.getByRole('button', { name: 'Confirm HDFC home loan' }));
    expect(await screen.findByText('Counted', { selector: 'span' })).toBeVisible();
    expect(
      screen.queryByRole('button', { name: 'Confirm HDFC home loan' }),
    ).not.toBeInTheDocument();
    expect(sent[0]).toEqual({
      path: `loan/${LOAN_SOURCE}`,
      body: { version: 0, decision: 'confirm' },
    });
  });

  it('sends the NPS category chosen', async () => {
    serveOverview(
      makeOverview({
        sources: [
          makeSource({
            kind: 'investment',
            id: NPS_SOURCE,
            label: 'NPS Tier I',
            detail: 'nps',
            category: 'nps_additional',
            category_options: ['investments_and_insurance', 'nps_additional'],
            lines: [],
          }),
        ],
      }),
    );
    const bodies: unknown[] = [];
    server.use(
      http.put(
        `${API}/tax-saver/years/2026/sources/investment/${NPS_SOURCE}`,
        async ({ request }) => {
          bodies.push(await request.json());
          return HttpResponse.json(envelope(makeOverview()));
        },
      ),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver', { user: signedIn() });
    const where = await screen.findByLabelText('Where NPS Tier I counts');
    await user.selectOptions(where, 'investments_and_insurance');
    await user.click(screen.getByRole('button', { name: 'Confirm NPS Tier I' }));
    await vi.waitFor(() => {
      expect(bodies).toEqual([
        { version: 0, decision: 'confirm', category: 'investments_and_insurance' },
      ]);
    });
  });

  it('offers a mutual fund only with the ELSS caveat, never as plain ELSS', async () => {
    serveOverview(
      makeOverview({
        investments_connected: true,
        warnings: ['table_pending_review', 'pending_sources'],
        sources: [
          makeSource({
            kind: 'investment',
            id: NPS_SOURCE,
            label: 'Axis Long Term Equity',
            detail: 'elss',
            hint: 'confirm_only_if_elss',
            lines: [
              {
                part: 'contribution',
                category: 'investments_and_insurance',
                amount: { amount: '12000.00', amount_minor: 1200000, currency: 'INR' },
              },
            ],
          }),
        ],
      }),
    );
    const { container } = renderRoute('/tax-saver', { user: signedIn() });
    const heading = await screen.findByRole('heading', { name: 'Axis Long Term Equity' });
    const item = heading.closest('li')!;
    expect(
      within(item).getByText(
        'Mutual fund: confirm only if this is an ELSS (tax-saving) fund; otherwise ignore it.',
      ),
    ).toBeVisible();
    expect(within(item).getByText('Investment · Mutual fund')).toBeVisible();
    expect(within(item).queryByText(/· ELSS$/)).not.toBeInTheDocument();
    expect(
      within(item).getByRole('button', { name: 'Confirm Axis Long Term Equity' }),
    ).toBeVisible();
    expect(screen.queryByText(/are not pulled from Investments yet/)).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('locks the year, and asks before unlocking it', async () => {
    const state = serveOverview(makeOverview({ version: 3 }));
    const calls: { path: string; body: unknown }[] = [];
    server.use(
      http.post(`${API}/tax-saver/years/2026/lock`, async ({ request }) => {
        calls.push({ path: 'lock', body: await request.json() });
        state.overview = makeOverview({
          locked: true,
          locked_at: '2026-11-04T10:00:00Z',
          pulled_from: 'snapshot',
          version: 4,
        });
        return HttpResponse.json(envelope(state.overview));
      }),
      http.post(`${API}/tax-saver/years/2026/unlock`, async ({ request }) => {
        calls.push({ path: 'unlock', body: await request.json() });
        state.overview = makeOverview({ version: 5 });
        return HttpResponse.json(envelope(state.overview));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Lock this year' }));
    expect(await screen.findByText(/^Snapshot taken/)).toBeVisible();
    expect(screen.queryByRole('link', { name: 'Add entry' })).not.toBeInTheDocument();
    expect(calls).toEqual([{ path: 'lock', body: { version: 3 } }]);

    await user.click(screen.getByRole('button', { name: 'Unlock' }));
    const dialog = await screen.findByRole('dialog', { name: 'Unlock FY 2026-27?' });
    expect(calls).toHaveLength(1);
    await user.click(within(dialog).getByRole('button', { name: 'Unlock and drop the snapshot' }));
    expect(await screen.findByRole('button', { name: 'Lock this year' })).toBeVisible();
    expect(calls[1]).toEqual({ path: 'unlock', body: { version: 4, confirm: true } });
  });

  it('opens the year asked for in the address', async () => {
    serveOverview();
    const asked: string[] = [];
    server.use(
      http.get(`${API}/tax-saver/years/:year`, ({ params }) => {
        asked.push(String(params.year));
        return HttpResponse.json(envelope(makeOverview()));
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute('/tax-saver?year=2025', { user: signedIn() });
    const picker = await screen.findByLabelText('Financial year');
    expect(picker).toHaveValue('2025');
    await user.selectOptions(picker, '2026');
    expect(router.state.location.search).toBe('?year=2026');
    expect(asked).toEqual(expect.arrayContaining(['2025', '2026']));
  });

  it('says when a year has no limits table', async () => {
    server.use(
      http.get(`${API}/tax-saver/years`, () =>
        HttpResponse.json(envelope(makeYears({ years: [] }))),
      ),
    );
    renderRoute('/tax-saver', { user: signedIn() });
    expect(await screen.findByText('No limits table for this year')).toBeVisible();
  });

  it('shows an error with a retry when the year fails to load', async () => {
    serveOverview();
    server.use(
      http.get(`${API}/tax-saver/years/:year`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/tax-saver', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load this financial year')).toBeVisible();
    expect(screen.getByRole('button', { name: /try again/i })).toBeVisible();
    // The error still says which limits apply (from the list of years).
    const limits = screen.getByRole('region', { name: 'Limits for FY 2026-27' });
    expect(within(limits).getByText('Pending review')).toBeVisible();
    expect(
      within(limits).getByText(/^Limits for FY 2026-27 as recorded by Montra\./),
    ).toBeVisible();
  });

  it('labels FY 2025-26 with the 1961 Act sections from its table, with no "formerly" hint', async () => {
    const limits = makeLimits({
      fy: '2025-26',
      start_year: 2025,
      from: '2025-04-01',
      to: '2026-03-31',
      act: 'income_tax_act_1961',
      act_label: 'Income-tax Act, 1961',
      disclaimer:
        'Limits for FY 2025-26 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.',
    });
    serveOverview(
      makeOverview({
        limits,
        current: false,
        sources: [],
        pending_sources: 0,
        categories: [
          makeRow({ section_label: 'Section 80C', former_section: undefined }),
          makeRow({
            category: 'donations',
            section_label: 'Section 80G',
            former_section: undefined,
            limit: undefined,
            remaining: undefined,
            entered: money('7000.00'),
            included: money('0.00'),
            total: money('7000.00'),
            counted: money('7000.00'),
            donation_50: money('2000.00'),
            donation_100: money('5000.00'),
          }),
        ],
      }),
    );
    renderRoute('/tax-saver?year=2025', { user: signedIn() });
    const notice = await screen.findByRole('region', { name: 'Limits for FY 2025-26' });
    expect(within(notice).getByText('Income-tax Act, 1961')).toBeVisible();
    expect(within(notice).getByText('Pending review')).toBeVisible();
    const investments = screen.getByRole('article', { name: 'Investments and insurance' });
    expect(within(investments).getByText('Section 80C')).toBeVisible();
    expect(screen.queryByText(/formerly/)).not.toBeInTheDocument();
    // Donations: only the 50 % and 100 % totals the person chose, never a qualifying amount.
    const donations = screen.getByRole('article', { name: 'Donations' });
    expect(within(donations).getByText('Section 80G')).toBeVisible();
    expect(within(donations).getByText('₹2,000.00')).toBeVisible();
    expect(within(donations).getByText('₹5,000.00')).toBeVisible();
    expect(within(donations).getByText('50 % eligible')).toBeVisible();
    expect(within(donations).getByText('100 % eligible')).toBeVisible();
    expect(within(donations).queryByRole('meter')).not.toBeInTheDocument();
    expect(screen.queryByText(/qualifying amount is|exemption of|tax payable/i)).toBeNull();
  });

  it('shows a locked year’s snapshot, with no entry or source changes', async () => {
    serveOverview(
      makeOverview({
        locked: true,
        locked_at: '2026-11-04T10:00:00Z',
        pulled_from: 'snapshot',
        version: 4,
        sources: [makeSource({ status: 'confirmed', counted: true, version: 1 })],
        pending_sources: 0,
      }),
    );
    const { container } = renderRoute('/tax-saver', { user: signedIn() });
    expect(
      await screen.findByText(
        'The snapshot taken when this year was locked. Unlock the year to use live amounts again.',
      ),
    ).toBeVisible();
    expect(screen.getAllByText('Locked').length).toBeGreaterThan(0);
    expect(screen.queryByRole('link', { name: 'Add entry' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Ignore / })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Confirm / })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unlock' })).toBeVisible();
    expect(screen.getByRole('region', { name: 'Limits for FY 2026-27' })).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('says why a non-rupee source never counts, and offers no confirm', async () => {
    serveOverview(
      makeOverview({
        sources: [
          makeSource({
            label: 'Dubai flat loan',
            currency: 'AED',
            reason: 'currency_not_inr',
            lines: [],
          }),
        ],
        pending_sources: 0,
        warnings: ['table_pending_review', 'non_inr_sources_skipped'],
      }),
    );
    renderRoute('/tax-saver', { user: signedIn() });
    const heading = await screen.findByRole('heading', { name: 'Dubai flat loan' });
    const item = heading.closest('li')!;
    expect(
      within(item).getByText('Not counted: this is in AED, and the Tax Saver tracks rupees only.'),
    ).toBeVisible();
    expect(within(item).getByText('Not counted')).toBeVisible();
    expect(within(item).queryByText('Waiting for you')).not.toBeInTheDocument();
    expect(within(item).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByText('Some amounts are not counted')).toBeVisible();
  });

  it('shows permission denied for a forbidden answer', async () => {
    server.use(
      http.get(`${API}/tax-saver/years`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute('/tax-saver', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: /permission|access/i })).toBeVisible();
  });
});
