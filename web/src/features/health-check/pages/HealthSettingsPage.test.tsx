import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CASH } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { CAT_RENT, makeHealthSettings } from '@/tests/healthCheckFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import type { HealthSettings, HealthSettingsInput } from '../types';

const user = () => makeUser({ onboarding_completed: true });

function serve(initial: HealthSettings = makeHealthSettings(), answer?: () => Response) {
  const bodies: HealthSettingsInput[] = [];
  server.use(
    http.get(`${API}/health-check/settings`, () => HttpResponse.json(envelope(initial))),
    http.put(`${API}/health-check/settings`, async ({ request }) => {
      bodies.push((await request.json()) as HealthSettingsInput);
      return answer
        ? answer()
        : HttpResponse.json(envelope({ ...initial, version: initial.version + 1 }));
    }),
  );
  return bodies;
}

async function open() {
  const result = renderRoute('/health/settings', { user: user() });
  await screen.findByRole(
    'heading',
    { level: 1, name: 'Health check settings' },
    { timeout: 10_000 },
  );
  await screen.findAllByTestId('threshold-fields');
  return { ...result, u: userEvent.setup() };
}

describe('HealthSettingsPage', () => {
  it('sends only changed thresholds (percent typed as numbers), chosen liquid accounts, essentials, hidden measures and the notice', async () => {
    const bodies = serve();
    const { u, container } = await open();
    const debt = screen.getByRole('textbox', { name: 'Debt load: good at (%) or less' });
    await u.clear(debt);
    await u.type(debt, '35');
    const attention = screen.getByRole('textbox', { name: 'Debt load: attention above (%)' });
    await u.clear(attention);
    await u.type(attention, '45.5');
    const good = screen.getByRole('textbox', { name: 'Cushion: good at (months) or more' });
    await u.clear(good);
    await u.type(good, '4.5');
    await u.click(screen.getByRole('checkbox', { name: 'I want life cover on record' }));
    await u.click(screen.getByRole('radio', { name: /Accounts I choose/ }));
    await u.click(screen.getByRole('checkbox', { name: 'Travel · USD' }));
    await u.click(screen.getByRole('checkbox', { name: 'Rent' }));
    await u.click(screen.getByRole('checkbox', { name: 'Hide Records up to date' }));
    await u.click(
      screen.getByRole('checkbox', { name: /Tell me when my monthly health check is ready/ }),
    );
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('Health check settings saved')).toBeVisible();
    expect(bodies).toEqual([
      {
        thresholds: {
          cushion: { good_months: '4.50', attention_months: '3.00' },
          debt_load: { good_bp: 3500, attention_bp: 4550 },
          cover_on_record: { required: ['health'] },
        },
        liquid_source: 'chosen',
        liquid_account_ids: [ACCOUNT_CASH],
        essential_category_ids: [CAT_RENT],
        hidden_measures: ['records_up_to_date'],
        notify_monthly: true,
        version: 0,
      },
    ]);
    await expectNoAxeViolations(container);
  });

  it('never offers cards or loans as liquid, and a parent category includes its subcategories', async () => {
    serve(makeHealthSettings({ liquid_source: 'chosen' }));
    const { u } = await open();
    expect(screen.queryByRole('checkbox', { name: /Regalia/ })).toBeNull();
    expect(screen.getByText('Cards and loans are never liquid.')).toBeVisible();
    await u.click(screen.getByRole('checkbox', { name: 'Groceries' }));
    const child = screen.getByRole('checkbox', { name: /Movies/ });
    expect(child).toBeChecked();
    expect(child).toBeDisabled();
  });

  it('resets a measure to the rule of thumb, which is then left out of the body', async () => {
    const custom = makeHealthSettings({ version: 2 });
    custom.thresholds = {
      ...custom.thresholds,
      savings_rate: {
        ...custom.thresholds.savings_rate,
        good_bp: 2500,
        attention_bp: 1500,
        is_default: false,
      },
    };
    const bodies = serve(custom);
    const { u } = await open();
    expect(screen.getByRole('textbox', { name: 'Savings rate: good at (%) or more' })).toHaveValue(
      '25.00',
    );
    await u.click(screen.getByRole('button', { name: 'Use the rule of thumb for Savings rate' }));
    expect(screen.getByRole('textbox', { name: 'Savings rate: good at (%) or more' })).toHaveValue(
      '20.00',
    );
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]?.thresholds).toEqual({});
    expect(bodies[0]?.version).toBe(2);
  });

  it('checks typed numbers before sending, and shows a coded refusal in words', async () => {
    const bodies = serve(makeHealthSettings(), () =>
      HttpResponse.json(
        errorBody({
          code: 'VALIDATION_ERROR',
          details: [
            { field: 'body.thresholds.cushion.good_months', code: 'threshold_order', message: 'x' },
          ],
        }),
        { status: 422 },
      ),
    );
    const { u } = await open();
    const good = screen.getByRole('textbox', { name: 'Cushion: good at (months) or more' });
    await u.clear(good);
    await u.type(good, 'abc');
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('Enter a number with at most two decimals.')).toBeVisible();
    expect(bodies).toHaveLength(0);
    await u.clear(good);
    await u.type(good, '2');
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    const alerts = await screen.findAllByText(
      'The good boundary must be on the good side of the attention boundary.',
    );
    expect(alerts.length).toBeGreaterThan(0);
    expect(bodies).toHaveLength(1);
  });

  it('reloads and says so on a version conflict', async () => {
    serve(makeHealthSettings(), () =>
      HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
    );
    const { u } = await open();
    await u.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('This changed somewhere else')).toBeVisible();
    expect(screen.getByText(/Your settings were changed somewhere else/)).toBeVisible();
  });

  it('shows an error state when settings cannot load', async () => {
    server.use(
      http.get(`${API}/health-check/settings`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }),
      ),
    );
    renderRoute('/health/settings', { user: user() });
    expect(
      await screen.findByText('We couldn’t load your settings', {}, { timeout: 10_000 }),
    ).toBeVisible();
  });
});
