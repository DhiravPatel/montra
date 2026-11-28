import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CARD, ACCOUNT_CASH, ACCOUNT_USD, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeSettings } from '@/tests/forecastFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import type { ForecastSettings, ForecastSettingsInput } from '../types';

const user = () => makeUser({ onboarding_completed: true });

/** The first lazy route load can be slow when many test files run at once. */
function pageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 10_000 });
}

const settings = makeSettings({
  spending_source: 'chosen',
  version: 4,
  accounts: [
    ...makeSettings().accounts,
    {
      account_id: ACCOUNT_USD,
      name: 'Travel card',
      account_type: 'bank',
      is_liability: false,
      currency: 'USD',
      spending: false,
      buffer: money('50.00', 'USD'),
      default_for_unassigned: true,
    },
  ],
});

function serveSettings(initial: ForecastSettings = settings) {
  const bodies: ForecastSettingsInput[] = [];
  server.use(
    http.get(`${API}/forecast/settings`, () => HttpResponse.json(envelope(initial))),
    http.put(`${API}/forecast/settings`, async ({ request }) => {
      const body = (await request.json()) as ForecastSettingsInput;
      bodies.push(body);
      return HttpResponse.json(envelope({ ...initial, version: initial.version + 1 }));
    }),
  );
  return bodies;
}

async function openSettings() {
  const result = renderRoute('/forecast/settings', { user: user() });
  await pageHeading('Forecast settings');
  await screen.findAllByTestId('settings-account');
  return { ...result, u: userEvent.setup() };
}

function accountGroup(name: string) {
  return screen.getByRole('group', { name: new RegExp(`^${name} ·`) });
}

describe('ForecastSettingsPage', () => {
  it('saves the whole accounts list with the version shown', async () => {
    const bodies = serveSettings();
    const { u, container } = await openSettings();
    const wallet = accountGroup('Wallet');
    expect(within(wallet).getByRole('checkbox', { name: /^Spending account/ })).toBeChecked();
    await u.type(within(wallet).getByRole('textbox', { name: /^Buffer for Wallet/ }), '2000');
    await u.click(within(wallet).getByRole('checkbox', { name: /^Default INR account/ }));
    await u.click(screen.getByRole('radio', { name: '60 days' }));
    await u.click(screen.getByRole('checkbox', { name: /^Tell me when a balance may run low/ }));
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('Forecast settings saved')).toBeVisible();
    expect(bodies).toEqual([
      {
        horizon_days: 60,
        include_pending: true,
        alert_low_balance: true,
        alert_planned_overdue: false,
        // Every spending, buffered or default account: the list replaces the saved one.
        accounts: [
          {
            account_id: ACCOUNT_CASH,
            spending: true,
            buffer: '2000.00',
            default_for_unassigned: true,
          },
          { account_id: ACCOUNT_USD, buffer: '50.00', default_for_unassigned: true },
        ],
        version: 4,
      },
    ]);
    await expectNoAxeViolations(container);
  });

  it('shows cards and loans but disables them, and never sends them', async () => {
    const bodies = serveSettings();
    const { u } = await openSettings();
    const card = accountGroup('HDFC Credit');
    expect(
      within(card).getByText(
        'Cards and loans are shown in the forecast, but they cannot be spending accounts and have no buffer.',
      ),
    ).toBeVisible();
    expect(within(card).getByRole('checkbox', { name: /^Spending account/ })).toBeDisabled();
    expect(within(card).getByRole('checkbox', { name: /^Default INR account/ })).toBeDisabled();
    expect(within(card).getByRole('textbox', { name: /^Buffer for HDFC Credit/ })).toBeDisabled();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]?.accounts.map((account) => account.account_id)).not.toContain(ACCOUNT_CARD);
  });

  it('keeps one default account per currency', async () => {
    const bodies = serveSettings(
      makeSettings({
        version: 1,
        accounts: [
          { ...makeSettings().accounts[0]!, default_for_unassigned: true },
          {
            account_id: ACCOUNT_USD,
            name: 'Savings',
            account_type: 'bank',
            is_liability: false,
            currency: 'INR',
            spending: false,
            buffer: money('0.00'),
            default_for_unassigned: false,
          },
        ],
      }),
    );
    const { u } = await openSettings();
    const savings = accountGroup('Savings');
    await u.click(within(savings).getByRole('checkbox', { name: /^Default INR account/ }));
    expect(
      within(accountGroup('Wallet')).getByRole('checkbox', { name: /^Default INR account/ }),
    ).not.toBeChecked();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]?.accounts).toEqual([
      { account_id: ACCOUNT_CASH, spending: true },
      { account_id: ACCOUNT_USD, default_for_unassigned: true },
    ]);
  });

  it('says what is ticked by default before the first save (version 0)', async () => {
    const bodies = serveSettings(makeSettings());
    const { u } = await openSettings();
    expect(screen.getByText(/You haven’t chosen spending accounts yet/)).toBeVisible();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]?.version).toBe(0);
  });

  it('shows a coded refusal on the account it names', async () => {
    serveSettings();
    server.use(
      http.put(`${API}/forecast/settings`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            message: 'SERVER TEXT',
            details: [
              {
                field: 'body.accounts[0].buffer',
                code: 'liability_account_no_buffer',
                message: 'SERVER TEXT',
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const { u } = await openSettings();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    const message = 'Cards and loans can’t be spending or default accounts and have no buffer.';
    expect((await screen.findAllByText(message)).length).toBeGreaterThan(0);
    expect(
      within(accountGroup('Wallet')).getByRole('textbox', { name: /^Buffer for Wallet/ }),
    ).toHaveAccessibleDescription(expect.stringContaining(message));
    expect(screen.queryByText('SERVER TEXT')).not.toBeInTheDocument();
  });

  it('checks a typed buffer before saving', async () => {
    const bodies = serveSettings();
    const { u } = await openSettings();
    await u.type(
      within(accountGroup('Wallet')).getByRole('textbox', { name: /^Buffer for Wallet/ }),
      'abc',
    );
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    await vi.waitFor(() => {
      expect(
        within(accountGroup('Wallet')).getByRole('textbox', { name: /^Buffer for Wallet/ }),
      ).toHaveAttribute('aria-invalid', 'true');
    });
    expect(bodies).toHaveLength(0);
  });

  it('reloads and says so when the settings were saved elsewhere', async () => {
    let gets = 0;
    server.use(
      http.get(`${API}/forecast/settings`, () => {
        gets += 1;
        return HttpResponse.json(envelope(settings));
      }),
      http.put(`${API}/forecast/settings`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'SERVER TEXT' }), {
          status: 409,
        }),
      ),
    );
    const { u } = await openSettings();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('This changed somewhere else')).toBeVisible();
    await vi.waitFor(() => {
      expect(gets).toBeGreaterThan(1);
    });
  });
});
