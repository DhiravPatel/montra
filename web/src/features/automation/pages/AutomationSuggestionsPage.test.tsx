import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it } from 'vitest';
import type { AutomationSuggestion } from '@/features/automation/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeSuggestion } from '@/tests/automationFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });

function serve(pending: AutomationSuggestion[] = [makeSuggestion()]) {
  const seen = { confirms: [] as unknown[], dismisses: [] as unknown[], lists: [] as string[] };
  let current = pending;
  server.use(
    http.get(`${API}/automation/suggestions`, ({ request }) => {
      seen.lists.push(new URL(request.url).searchParams.get('status') ?? '');
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/automation/suggestions/:id/confirm`, async ({ request }) => {
      seen.confirms.push(await request.json());
      current = [];
      return HttpResponse.json(envelope(makeSuggestion({ status: 'confirmed', version: 2 })));
    }),
    http.post(`${API}/automation/suggestions/:id/dismiss`, async ({ request }) => {
      seen.dismisses.push(await request.json());
      current = [];
      return HttpResponse.json(envelope(makeSuggestion({ status: 'dismissed', version: 2 })));
    }),
  );
  return seen;
}

beforeAll(async () => {
  await import('./AutomationSuggestionsPage');
});

describe('AutomationSuggestionsPage', () => {
  it('confirms a proposal after saying exactly what will be shared', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute('/automation/suggestions', { user: user() });
    await findPageHeading('Suggestions');
    const item = await screen.findByRole('heading', { name: 'Add to Flatmates?' });
    expect(item).toBeInTheDocument();
    expect(screen.getByText('Dinner at Toit')).toBeInTheDocument();
    expect(screen.getByText('Split equally between 3 members')).toBeInTheDocument();
    expect(screen.getByText('Suggested by rule Dinners')).toBeInTheDocument();
    expect(seen.lists[0]).toBe('pending');
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Confirm adding to Flatmates' }));
    const dialog = await screen.findByRole('dialog', { name: 'Share with Flatmates?' });
    expect(
      within(dialog).getByText(
        '“Dinner at Toit”, ₹900.00 on Nov 3, 2026, will be added to Flatmates and split equally between 3 members. The group’s members will see it.',
      ),
    ).toBeInTheDocument();
    await u.click(within(dialog).getByRole('button', { name: 'Add to group' }));
    await waitFor(() => {
      expect(seen.confirms).toEqual([{ version: 1 }]);
    });
    expect(
      await screen.findByRole('heading', { name: 'No suggestions waiting' }),
    ).toBeInTheDocument();
  });

  it('dismisses with the version', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute('/automation/suggestions', { user: user() });
    await findPageHeading('Suggestions');
    await u.click(await screen.findByRole('button', { name: 'Dismiss adding to Flatmates' }));
    await waitFor(() => {
      expect(seen.dismisses).toEqual([{ version: 1 }]);
    });
  });

  it('reloads when the suggestion was already decided (409 suggestion_not_pending)', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/automation/suggestions/:id/dismiss`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ message: 'x', code: 'suggestion_not_pending' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/automation/suggestions', { user: user() });
    await findPageHeading('Suggestions');
    await u.click(await screen.findByRole('button', { name: 'Dismiss adding to Flatmates' }));
    expect(
      await screen.findByText(
        'This suggestion was already confirmed, dismissed or undone. We reloaded the list.',
      ),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.lists.length).toBeGreaterThan(1);
    });
  });

  it('reloads when the suggestion changed elsewhere (409 VERSION_CONFLICT)', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/automation/suggestions/:id/dismiss`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'Changed.' }), {
          status: 409,
        }),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/automation/suggestions', { user: user() });
    await findPageHeading('Suggestions');
    await u.click(await screen.findByRole('button', { name: 'Dismiss adding to Flatmates' }));
    expect(
      await screen.findByText(
        'This suggestion changed somewhere else. We reloaded the list: check it and try again.',
      ),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.lists.length).toBeGreaterThan(1);
    });
  });

  it('explains that nothing is shared until you confirm', async () => {
    serve([]);
    renderRoute('/automation/suggestions', { user: user() });
    expect(
      await screen.findByText(/Nothing is shared with anyone until you confirm it\./),
    ).toBeInTheDocument();
  });
});
