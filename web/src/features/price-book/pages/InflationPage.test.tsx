import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { makeInflation, makeInflationCurrency, ratio } from '@/tests/priceBookFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('InflationPage', () => {
  it('shows the rate per currency with the full table, coverage, the low-coverage note and products left out', async () => {
    server.use(
      http.get(`${API}/price-book/inflation`, () => HttpResponse.json(envelope(makeInflation()))),
      http.get(`${API}/price-book/inflation/snapshots`, () => HttpResponse.json(envelope([]))),
    );
    const { container } = renderRoute('/price-book/inflation', { user: signedIn() });
    await findPageHeading('My inflation');
    const card = await screen.findByRole('region', { name: 'My inflation in INR' });
    // The rate, and again as the sum of the contributions under the table.
    expect(within(card).getAllByText('+7.33%')).toHaveLength(2);
    expect(
      within(card).getByText('Based on 2 products you track, 2.75% of your spending last year.'),
    ).toBeInTheDocument();
    expect(within(card).getByText('Covers a small part of your spending')).toBeInTheDocument();
    const table = within(card).getByRole('table', {
      name: 'How My inflation in INR is worked out',
    });
    const milk = within(table).getByRole('row', { name: /Amul Taaza milk/ });
    expect(within(milk).getByText('₹2,000.00')).toBeInTheDocument();
    expect(within(milk).getByText('66.67%')).toBeInTheDocument();
    expect(within(milk).getByText('₹50.00/L')).toBeInTheDocument();
    expect(within(milk).getByText('rounded from ₹54.166667')).toBeInTheDocument();
    expect(within(milk).getByText('+8.33%')).toBeInTheDocument();
    expect(within(milk).getByText('+5.56%')).toBeInTheDocument();
    const total = within(table).getByRole('row', { name: /Total/ });
    expect(within(total).getByText('₹3,000.00')).toBeInTheDocument();
    expect(within(total).getByText('+7.33%')).toBeInTheDocument();

    const left = screen.getByRole('region', { name: 'Not in the basket' });
    expect(within(left).getByText('No bought price in the 12 months before')).toBeInTheDocument();
    expect(await screen.findByText('Nothing saved yet.')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('saves a typed-in official figure and today’s figure, and explains a second save the same day', async () => {
    let benchmark: Record<string, unknown> | null = null;
    let saves = 0;
    server.use(
      http.get(`${API}/price-book/inflation`, () => HttpResponse.json(envelope(makeInflation()))),
      http.get(`${API}/price-book/inflation/snapshots`, () => HttpResponse.json(envelope([]))),
      http.put(`${API}/price-book/inflation/benchmarks/INR`, async ({ request }) => {
        benchmark = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          envelope({ currency: 'INR', label: 'Official CPI', rate: ratio(540), version: 1 }),
        );
      }),
      http.post(`${API}/price-book/inflation/snapshots`, async ({ request }) => {
        saves += 1;
        expect(await request.json()).toEqual({ currency: 'INR' });
        if (saves > 1) {
          return HttpResponse.json(
            errorBody({ code: 'CONFLICT', details: [{ message: 'x', code: 'snapshot_exists' }] }),
            { status: 409 },
          );
        }
        return HttpResponse.json(
          envelope({
            id: 'snap-1',
            currency: 'INR',
            as_of: '2026-11-17',
            rate_basis_points: 733,
            coverage_basis_points: 275,
            product_count: 2,
            result: makeInflationCurrency(),
            created_at: '2026-11-17T06:00:00Z',
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/price-book/inflation', { user: signedIn() });
    const card = await screen.findByRole('region', { name: 'My inflation in INR' });
    await user.click(within(card).getByText('Compare with an official figure'));
    expect(within(card).getByText(/Montra never fetches one/)).toBeInTheDocument();
    await user.type(within(card).getByLabelText(/^Rate/), '5.4');
    await user.click(within(card).getByRole('button', { name: 'Add figure' }));
    expect(await screen.findByText('Official figure saved')).toBeInTheDocument();
    expect(benchmark).toEqual({ label: 'Official CPI', rate: '5.40', version: 0 });

    await user.click(within(card).getByRole('button', { name: 'Save today’s figure' }));
    expect(await screen.findByText('My inflation saved')).toBeInTheDocument();
    await user.click(within(card).getByRole('button', { name: 'Save today’s figure' }));
    expect(
      await within(card).findByText('You already saved My inflation in this currency today.'),
    ).toBeInTheDocument();
  });

  it('says honestly when there is no figure yet', async () => {
    server.use(
      http.get(`${API}/price-book/inflation`, () =>
        HttpResponse.json(
          envelope(
            makeInflation({
              currencies: [
                makeInflationCurrency({
                  rate: undefined,
                  coverage: undefined,
                  rows: [],
                  product_count: 0,
                  low_coverage: false,
                }),
              ],
            }),
          ),
        ),
      ),
      http.get(`${API}/price-book/inflation/snapshots`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute('/price-book/inflation', { user: signedIn() });
    const card = await screen.findByRole('region', { name: 'My inflation in INR' });
    expect(within(card).getByText(/No figure yet/)).toBeInTheDocument();
    expect(
      within(card).queryByRole('button', { name: 'Save today’s figure' }),
    ).not.toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    server.use(
      http.get(`${API}/price-book/inflation`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/price-book/inflation', { user: signedIn() });
    expect(await screen.findByText('We couldn’t work out your inflation')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Try again/ })).toBeInTheDocument();
  });

  it('says so when the account may not see My inflation, without a retry', async () => {
    server.use(
      http.get(`${API}/price-book/inflation`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    const { container } = renderRoute('/price-book/inflation', { user: signedIn() });
    await findPageHeading('My inflation');
    expect(
      await screen.findByRole('heading', { level: 2, name: 'You don’t have access to this' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('We couldn’t work out your inflation')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Try again/ })).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });
});
