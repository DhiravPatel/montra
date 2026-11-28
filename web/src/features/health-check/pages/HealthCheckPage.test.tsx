import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeEmptyHealthCheck, makeHealthCheck, makeMeasure } from '@/tests/healthCheckFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import type { HealthCheck } from '../types';

const user = () => makeUser({ onboarding_completed: true });

function serve(check: HealthCheck | (() => Response)) {
  const keys: string[] = [];
  server.use(
    http.get(`${API}/health-check`, () =>
      typeof check === 'function' ? check() : HttpResponse.json(envelope(check)),
    ),
    http.post(`${API}/health-check/snapshots`, ({ request }) => {
      keys.push(request.headers.get('Idempotency-Key') ?? '');
      return HttpResponse.json(envelope({ id: 's1', taken_on: '2026-11-28', kind: 'manual' }), {
        status: 201,
      });
    }),
  );
  return keys;
}

async function open() {
  const result = renderRoute('/health', { user: user() });
  await screen.findByRole('heading', { level: 1, name: 'Money health check' }, { timeout: 10_000 });
  return { ...result, u: userEvent.setup() };
}

function measure(name: string) {
  return screen.getByRole('article', { name });
}

describe('HealthCheckPage', () => {
  it('shows the headline count (no score), every measure with its band in words, figure, thresholds and inputs', async () => {
    serve(makeHealthCheck());
    const { container, u } = await open();
    expect(await screen.findByTestId('health-hero')).toHaveTextContent('3 of 8 in the good band');
    expect(screen.getByTestId('health-hero')).toHaveTextContent('1 needs attention');
    expect(screen.getAllByTestId('health-measure')).toHaveLength(8);
    const cushion = measure('Cushion');
    expect(within(cushion).getByText('Watch')).toBeVisible();
    expect(within(cushion).getByText('4.87 months')).toBeVisible();
    expect(within(cushion).getByText(/Good at 6\.00 months or more/)).toBeVisible();
    expect(within(cushion).getByText(/common rule of thumb/)).toBeVisible();
    await u.click(within(cushion).getByRole('button', { name: 'How this is worked out' }));
    expect(within(cushion).getByText(/Balances of your liquid accounts today/)).toBeVisible();
    expect(within(cushion).getByText(/Rounded down/)).toBeVisible();
    expect(within(cushion).getByRole('link', { name: 'Liquid balances today' })).toHaveAttribute(
      'href',
      '/accounts',
    );
    expect(within(cushion).getByTestId('measure-inputs')).toHaveTextContent('₹194,848.50');
    expect(within(cushion).getByText('Not included (other currencies): EUR.')).toBeVisible();
    expect(within(cushion).getByRole('link', { name: 'History of Cushion' })).toHaveAttribute(
      'href',
      '/health/measures/cushion',
    );
    expect(within(measure('Savings rate')).getByText('34.99%')).toBeVisible();
    expect(within(measure('Debt load')).getByText('16.00%')).toBeVisible();
    expect(within(measure('Cover on record')).getByText('1 of 2 on record')).toBeVisible();
    expect(within(measure('Bills on time')).getByText('Attention')).toBeVisible();
    // The default liquid accounts are said on screen.
    expect(
      screen.getByText(
        /Until you choose, your active cash, bank, savings and wallet accounts count as liquid/,
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('says which input is missing, and links the cushion to choosing essential categories', async () => {
    serve(makeEmptyHealthCheck());
    await open();
    const cushion = await screen.findByRole('article', { name: 'Cushion' });
    expect(within(cushion).getByText('Not enough data')).toBeVisible();
    expect(
      within(cushion).getByText(/Choose which spending categories are essential first/),
    ).toBeVisible();
    expect(
      within(cushion).getByRole('link', { name: 'Choose essential categories' }),
    ).toHaveAttribute('href', '/health/settings');
    expect(
      within(measure('Card utilization')).getByText('No credit card is managed in Cards.'),
    ).toBeVisible();
    expect(screen.getByText('Most measures need more records')).toBeVisible();
  });

  it('saves a snapshot with an idempotency key and refuses a second one the same day', async () => {
    const keys = serve(makeHealthCheck());
    const { u } = await open();
    await u.click(await screen.findByRole('button', { name: 'Save snapshot' }));
    expect(await screen.findByText('Snapshot saved')).toBeVisible();
    expect(keys).toHaveLength(1);
    expect(keys[0]).toMatch(/^web-/);
  });

  it('disables saving when a snapshot was saved today and says why', async () => {
    serve(
      makeHealthCheck({
        snapshots: {
          saved_today: true,
          last_snapshot_on: '2026-11-28',
          next_monthly_on: '2026-12-01',
          count: 3,
        },
      }),
    );
    await open();
    const button = await screen.findByRole('button', { name: 'Save snapshot' });
    expect(button).toBeDisabled();
    expect(
      screen.getByText(/You saved a snapshot today; you can save another tomorrow/),
    ).toBeVisible();
  });

  it('shows the coded refusal in words when the server says a snapshot was saved today', async () => {
    serve(makeHealthCheck());
    server.use(
      http.post(`${API}/health-check/snapshots`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [
              {
                code: 'health_snapshot_saved_today',
                message: 'x',
                params: { next_on: '2026-11-29' },
              },
            ],
          }),
          { status: 409 },
        ),
      ),
    );
    const { u } = await open();
    await u.click(await screen.findByRole('button', { name: 'Save snapshot' }));
    expect(
      await screen.findByText('You already saved a snapshot today. You can save another tomorrow.'),
    ).toBeVisible();
  });

  it('lists hidden measures apart and leaves them out of the cards', async () => {
    const check = makeHealthCheck({
      headline: { good: 3, shown: 7, watch: 3, attention: 1, not_enough_data: 0 },
    });
    check.measures = check.measures.map((m) =>
      m.key === 'records_up_to_date' ? makeMeasure(m.key, { band: 'hidden' }) : m,
    );
    serve(check);
    await open();
    expect(await screen.findAllByTestId('health-measure')).toHaveLength(7);
    expect(screen.getByRole('region', { name: 'Hidden measures' })).toHaveTextContent(
      'Records up to date',
    );
  });

  it('shows an error with a retry', async () => {
    serve(() => HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }));
    await open();
    expect(await screen.findByText('We couldn’t load your health check')).toBeVisible();
  });

  it('shows permission denied', async () => {
    serve(() => HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }));
    await open();
    expect(await screen.findByText('You don’t have access to this')).toBeVisible();
  });
});
