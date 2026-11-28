import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { makeAccount, makeSummary, money } from '@/tests/financeFixtures';
import { makeEvent } from '@/tests/giftRegisterFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyGiftEvents() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'gift_events', position: 0, visible: true, settings: {} }];
}

describe('GiftEventsWidget', () => {
  it('lists upcoming gift events with planned amounts per currency', async () => {
    onlyGiftEvents();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/gift-register/upcoming`, () =>
        HttpResponse.json(
          envelope({
            events: [
              makeEvent(),
              makeEvent({
                id: 'e3e3e3e3-0000-4000-8000-000000000009',
                title: 'Prayer meet',
                event_type: 'condolence',
                quiet: true,
                planned: undefined,
                days_from_today: 0,
              }),
            ],
            count: 3,
            planned: [money('2301.00')],
            through: '2026-12-17',
          }),
        ),
      ),
    );
    const { container } = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Gift events' });
    expect(await within(card).findByRole('link', { name: /Neha’s wedding/ })).toHaveAttribute(
      'href',
      '/gifts/events/e3e3e3e3-0000-4000-8000-000000000001',
    );
    expect(within(card).getByText(/In 25 days/)).toBeInTheDocument();
    expect(within(card).getByText('1 more event')).toBeInTheDocument();
    expect(within(card).getByText('Planned in the next 30 days')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows an empty state', async () => {
    onlyGiftEvents();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/gift-register/upcoming`, () =>
        HttpResponse.json(envelope({ events: [], count: 0, planned: [], through: '2026-12-17' })),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    expect(await screen.findByText('No gift events coming up')).toBeInTheDocument();
  });
});
