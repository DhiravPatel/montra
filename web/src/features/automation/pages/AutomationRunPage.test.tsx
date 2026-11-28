import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it } from 'vitest';
import type { AutomationRun } from '@/features/automation/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { RUN_ID, makeRun } from '@/tests/automationFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });
const path = `/automation/runs/${RUN_ID}`;

/** GET answers in turn (the last one repeats), as the page polls. */
function serveRuns(answers: AutomationRun[]) {
  const seen = { gets: 0, undos: [] as unknown[], cancels: [] as unknown[] };
  let queue = [...answers];
  server.use(
    http.get(`${API}/automation/runs/:id`, () => {
      seen.gets += 1;
      const next = queue.length > 1 ? queue.shift() : queue[0];
      return HttpResponse.json(envelope(next));
    }),
    http.post(`${API}/automation/runs/:id/undo`, async ({ request }) => {
      seen.undos.push(await request.json());
      const undoing = makeRun({ status: 'completed', processed: 200, undo_status: 'queued' });
      queue = [
        undoing,
        makeRun({
          status: 'completed',
          processed: 200,
          undo_status: 'completed',
          undone: 2,
          undo_skipped: 1,
          version: 3,
        }),
      ];
      return HttpResponse.json(envelope(undoing), { status: 202 });
    }),
    http.post(`${API}/automation/runs/:id/cancel`, async ({ request }) => {
      seen.cancels.push(await request.json());
      const cancelled = makeRun({ status: 'cancelled', version: 2 });
      queue = [cancelled];
      return HttpResponse.json(envelope(cancelled));
    }),
  );
  return seen;
}

beforeAll(async () => {
  await import('./AutomationRunPage');
});

describe('AutomationRunPage', () => {
  it('shows progress while running, polls until done, then undoes the run', async () => {
    const seen = serveRuns([
      makeRun({ status: 'running', processed: 50, total: 200 }),
      makeRun({
        status: 'completed',
        processed: 200,
        total: 200,
        finished_at: '2026-11-05T06:02:00Z',
        version: 2,
      }),
    ]);
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Applying “Coffee”');
    const bar = screen.getByRole('progressbar', { name: 'Transactions checked' });
    expect(bar).toHaveAttribute('aria-valuenow', '50');
    expect(bar).toHaveAttribute('aria-valuemax', '200');
    expect(bar).toHaveAttribute('aria-valuetext', '50 of 200 transactions checked');
    expect(screen.getByRole('button', { name: 'Cancel run' })).toBeInTheDocument();
    await expectNoAxeViolations();

    // The next poll (about 1.5 s later) finds it completed: polling stops.
    expect(
      await screen.findByRole('region', { name: 'Summary' }, { timeout: 4000 }),
    ).toBeInTheDocument();
    expect(bar).toHaveAttribute('aria-valuenow', '200');
    expect(screen.queryByRole('button', { name: 'Cancel run' })).not.toBeInTheDocument();
    const gets = seen.gets;

    await u.click(screen.getByRole('button', { name: 'Undo this run' }));
    const dialog = await screen.findByRole('dialog', { name: 'Undo this run?' });
    await u.click(within(dialog).getByRole('button', { name: 'Undo run' }));
    await waitFor(() => {
      expect(seen.undos).toEqual([{ version: 2 }]);
    });
    expect(
      await screen.findByText('Undone: 2 changes restored', undefined, { timeout: 4000 }),
    ).toBeInTheDocument();
    expect(
      screen.getByText('1 change was left because you edited it by hand or it changed since.'),
    ).toBeInTheDocument();
    expect(seen.gets).toBeGreaterThan(gets);
    expect(screen.queryByRole('button', { name: 'Undo this run' })).not.toBeInTheDocument();
  });

  it('cancels a running run with its version', async () => {
    const seen = serveRuns([makeRun({ status: 'running' })]);
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Applying “Coffee”');
    await u.click(screen.getByRole('button', { name: 'Cancel run' }));
    await waitFor(() => {
      expect(seen.cancels).toEqual([{ version: 1 }]);
    });
    expect(
      await screen.findByText('The run was cancelled. Changes made before that can be undone.'),
    ).toBeInTheDocument();
  });

  it('says when the run is not found', async () => {
    server.use(
      http.get(`${API}/automation/runs/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
          status: 404,
        }),
      ),
    );
    renderRoute(path, { user: user() });
    expect(await screen.findByRole('heading', { name: 'Run not found' })).toBeInTheDocument();
  });
});
