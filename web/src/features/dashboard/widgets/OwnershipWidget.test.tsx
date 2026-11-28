import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeAccount, makeSummary } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnershipSummary, OWNED_AC, OWNED_PHONE } from '@/tests/thingsIOwnFixtures';

const returning = () => makeUser({ onboarding_completed: true });

function onlyOwnership() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'ownership', position: 0, visible: true, settings: {} }];
}

describe('OwnershipWidget', () => {
  it('shows cover ending soon and services due, each linking to its item', async () => {
    onlyOwnership();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/owned-items/summary`, () =>
        HttpResponse.json(envelope(makeOwnershipSummary())),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Things I own' });
    expect(await within(card).findByText(/3 items tracked/)).toBeInTheDocument();
    const cover = within(card).getByRole('region', { name: 'Cover ending soon' });
    expect(within(cover).getByRole('link', { name: /Pixel phone/ })).toHaveAttribute(
      'href',
      `/things-i-own/items/${OWNED_PHONE}`,
    );
    expect(within(cover).getByText(/Return window closes/)).toBeInTheDocument();
    const service = within(card).getByRole('region', { name: 'Service due' });
    expect(within(service).getByRole('link', { name: /Split AC/ })).toHaveAttribute(
      'href',
      `/things-i-own/items/${OWNED_AC}`,
    );
    expect(within(card).getByRole('link', { name: /Open Things I own/ })).toHaveAttribute(
      'href',
      '/things-i-own',
    );
    await expectNoAxeViolations();
  });

  it('explains a failed load, then offers tracking a first item', async () => {
    onlyOwnership();
    let calls = 0;
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/owned-items/summary`, () => {
        calls += 1;
        return calls === 1
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(
              envelope(
                makeOwnershipSummary({
                  active: 0,
                  returnable: 0,
                  coverage_ending: [],
                  service_due: [],
                }),
              ),
            );
      }),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('We couldn’t load the things you own')).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No items tracked yet')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Track an item' })).toHaveAttribute(
      'href',
      '/things-i-own/new',
    );
  });
});
