import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeAccount, makeSummary, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeSummary as makeThinkTwiceSummary } from '@/tests/thinkTwiceFixtures';

const returning = () => makeUser({ onboarding_completed: true });

function onlyThinkTwice() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'think_twice', position: 0, visible: true, settings: {} }];
}

describe('ThinkTwiceWidget', () => {
  it('shows items ready to decide and kept this month per currency', async () => {
    onlyThinkTwice();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/think-twice/summary`, () =>
        HttpResponse.json(
          envelope(
            makeThinkTwiceSummary({ kept_this_month: [money('4500.00'), money('12.00', 'USD')] }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Think Twice' });
    expect(await within(card).findByRole('link', { name: '1' })).toHaveAttribute(
      'href',
      '/think-twice?tab=decide',
    );
    expect(within(card).getByText('₹4,500.00')).toBeInTheDocument();
    expect(within(card).getByText('$12.00')).toBeInTheDocument();
    expect(
      within(card).getByText('Kept is money you decided not to spend on items you listed.'),
    ).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: /Open Think Twice/ })).toHaveAttribute(
      'href',
      '/think-twice',
    );
    await expectNoAxeViolations();
  });

  it('offers a first item, and explains a failed load', async () => {
    onlyThinkTwice();
    let calls = 0;
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/think-twice/summary`, () => {
        calls += 1;
        return calls === 1
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(
              envelope(
                makeThinkTwiceSummary({
                  ready_to_decide: 0,
                  waiting: 0,
                  next_decision_at: undefined,
                  kept_this_month: [],
                }),
              ),
            );
      }),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('We couldn’t load Think Twice')).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Nothing on your Think Twice list')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add an item' })).toHaveAttribute(
      'href',
      '/think-twice/new',
    );
  });

  it('counts possible purchases found and links to the bought items', async () => {
    onlyThinkTwice();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      // Nothing waiting or kept: the possible purchases alone keep the widget from looking empty.
      http.get(`${API}/think-twice/summary`, () =>
        HttpResponse.json(
          envelope(
            makeThinkTwiceSummary({
              ready_to_decide: 0,
              waiting: 0,
              next_decision_at: undefined,
              kept_this_month: [],
              possible_purchases: 2,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Think Twice' });
    expect(
      await within(card).findByRole('link', { name: '2 possible purchases found' }),
    ).toHaveAttribute('href', '/think-twice?tab=bought');
    expect(within(card).queryByText('Nothing on your Think Twice list')).not.toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('says nothing about possible purchases when none were found', async () => {
    onlyThinkTwice();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/think-twice/summary`, () =>
        HttpResponse.json(envelope(makeThinkTwiceSummary())),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Think Twice' });
    expect(await within(card).findByText('Ready to decide')).toBeInTheDocument();
    expect(within(card).queryByText(/possible purchase/)).not.toBeInTheDocument();
  });
});
