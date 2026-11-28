import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { makeHistory } from '@/tests/healthCheckFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import type { HealthMeasureHistory } from '../types';

const user = () => makeUser({ onboarding_completed: true });

function serve(history: HealthMeasureHistory) {
  server.use(
    http.get(`${API}/health-check/measures/:key/history`, () =>
      HttpResponse.json(envelope(history)),
    ),
  );
}

describe('HealthMeasurePage', () => {
  it('shows the measure today, a chart of every snapshot and the same data as a table', async () => {
    serve(makeHistory());
    const { container } = renderRoute('/health/measures/cushion', { user: user() });
    await screen.findByRole('heading', { level: 1, name: 'Cushion' }, { timeout: 10_000 });
    expect(await screen.findByRole('article', { name: 'Cushion' })).toHaveTextContent(
      '4.87 months',
    );
    const figure = screen.getByRole('figure', { name: 'Cushion over time' });
    expect(figure).toHaveTextContent('2 snapshots from');
    await userEvent.setup().click(within(figure).getByRole('button', { name: /table/i }));
    const table = within(figure).getByRole('table');
    expect(within(table).getByText('2.50 months')).toBeVisible();
    expect(within(table).getAllByText('Monthly')).toHaveLength(2);
    expect(within(table).getByText('Attention')).toBeVisible();
    const list = screen.getByRole('list', { name: 'Snapshots, newest first' });
    expect(within(list).getAllByRole('listitem')[0]).toHaveTextContent('4.87 months');
    await expectNoAxeViolations(container);
  });

  it('says when there are no snapshots yet', async () => {
    serve(makeHistory({ points: [] }));
    renderRoute('/health/measures/cushion', { user: user() });
    expect(await screen.findByText('No snapshots yet', {}, { timeout: 10_000 })).toBeVisible();
  });

  it('answers an unknown measure without asking the server', async () => {
    renderRoute('/health/measures/score', { user: user() });
    expect(
      await screen.findByText('There is no such measure', {}, { timeout: 10_000 }),
    ).toBeVisible();
  });
});
