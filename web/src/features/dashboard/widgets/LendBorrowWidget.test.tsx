import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { IOU_ID, makeSummary } from '@/tests/lendBorrowFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyLendBorrow() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'lend_borrow', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('LendBorrowWidget', () => {
  it('shows owed to me and I owe per currency and the next promise date', async () => {
    onlyLendBorrow();
    server.use(
      http.get(`${API}/lend-borrow/summary`, () => HttpResponse.json(envelope(makeSummary()))),
    );
    const { container } = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const widget = await screen.findByRole('region', { name: 'Lend & Borrow' });
    const inr = await within(widget).findByLabelText('Lend & Borrow in INR');
    expect(within(inr).getByText('Owed to me')).toBeInTheDocument();
    expect(within(inr).getByText('₹10,147.95')).toBeInTheDocument();
    expect(within(inr).getByText('I owe')).toBeInTheDocument();
    expect(within(inr).getByText('₹2,000.00')).toBeInTheDocument();
    expect(
      within(widget).getByRole('link', { name: /^Next promise date .*2026$/ }),
    ).toHaveAttribute('href', `/lend-borrow/ious/${IOU_ID}`);
    expect(within(widget).getByText('1 record is waiting for you')).toBeInTheDocument();
    expect(within(widget).getByText('Recorded, not guaranteed.')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows an empty state', async () => {
    onlyLendBorrow();
    server.use(
      http.get(`${API}/lend-borrow/summary`, () =>
        HttpResponse.json(
          envelope(
            makeSummary({
              totals: [],
              next_promise: undefined,
              waiting_for_me: 0,
              items_lent_out: 0,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('Nothing lent or borrowed')).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    onlyLendBorrow();
    server.use(
      http.get(`${API}/lend-borrow/summary`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('We couldn’t load Lend & Borrow')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});
