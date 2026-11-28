import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeHealthSummary } from '@/tests/healthCheckFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function only(answer: () => Response) {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [
    { key: 'health_check', position: 0, visible: true, settings: {} },
    { key: 'balances', position: 1, visible: true, settings: {} },
  ];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
    http.get(`${API}/health-check/summary`, answer),
  );
}

async function openCard() {
  const result = renderRoute('/dashboard', { user: returning() });
  await screen.findByRole('heading', { level: 1, name: 'Home' }, { timeout: 10_000 });
  const card = await screen.findByRole('region', { name: 'Money health check' });
  return { ...result, card };
}

describe('HealthCheckWidget', () => {
  it('shows x of y in the good band, the measures needing attention by name and a link to the screen', async () => {
    only(() => HttpResponse.json(envelope(makeHealthSummary())));
    const { card, container } = await openCard();
    expect(await within(card).findByText('3 of 8 in the good band')).toBeVisible();
    expect(within(card).getByText('Needs attention: Bills on time.')).toBeVisible();
    expect(within(card).getByRole('link', { name: /Open the health check/ })).toHaveAttribute(
      'href',
      '/health',
    );
    await expectNoAxeViolations(container);
  });

  it('says when nothing needs attention', async () => {
    only(() => HttpResponse.json(envelope(makeHealthSummary({ attention: [] }))));
    const { card } = await openCard();
    expect(await within(card).findByText('No measure is in the attention band.')).toBeVisible();
  });

  it('shows an error with retry', async () => {
    only(() => HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }));
    const { card } = await openCard();
    expect(await within(card).findByText('We couldn’t load your health check')).toBeVisible();
  });

  it('says when every measure is hidden', async () => {
    only(() =>
      HttpResponse.json(
        envelope(
          makeHealthSummary({
            headline: { good: 0, shown: 0, watch: 0, attention: 0, not_enough_data: 0 },
            attention: [],
          }),
        ),
      ),
    );
    const { card } = await openCard();
    expect(await within(card).findByText('Every measure is hidden.')).toBeVisible();
  });
});
