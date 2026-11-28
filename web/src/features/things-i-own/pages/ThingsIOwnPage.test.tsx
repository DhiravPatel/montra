import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnedItem, OWNED_AC } from '@/tests/thingsIOwnFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThingsIOwnPage', () => {
  it('lists items with their badges and filters by Returnable now and room', async () => {
    const queries: Record<string, string>[] = [];
    server.use(
      http.get(`${API}/owned-items`, ({ request }) => {
        const query = Object.fromEntries(new URL(request.url).searchParams);
        queries.push(query);
        if (query.room) return HttpResponse.json(envelope([]));
        if (query.filter === 'returnable') {
          return HttpResponse.json(envelope([makeOwnedItem()]));
        }
        return HttpResponse.json(
          envelope([
            makeOwnedItem(),
            makeOwnedItem({
              id: OWNED_AC,
              name: 'Split AC',
              model: 'Cool 1.5T',
              room: 'Living room',
              badges: ['out_of_warranty'],
              service_due: true,
              status: 'in_repair',
              return_closes_on: undefined,
            }),
          ]),
        );
      }),
      http.get(`${API}/owned-items/rooms`, () =>
        HttpResponse.json(envelope(['Bedroom', 'Living room'])),
      ),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/things-i-own', { user: signedIn() });
    await findPageHeading('Things I own');

    const phone = (await screen.findByRole('link', { name: 'Pixel phone' })).closest('article');
    expect(phone).not.toBeNull();
    const phoneBadges = within(phone!).getByRole('list', {
      name: 'Status and cover',
    });
    expect(within(phoneBadges).getByText('Returnable')).toBeInTheDocument();
    expect(within(phoneBadges).getByText('In warranty')).toBeInTheDocument();
    expect(within(phone!).getByText(/Return by/)).toBeInTheDocument();

    const ac = screen.getByRole('link', { name: 'Split AC' }).closest('article')!;
    expect(within(ac).getByText('Out of warranty')).toBeInTheDocument();
    expect(within(ac).getByText('Service due')).toBeInTheDocument();
    expect(within(ac).getByText('In repair')).toBeInTheDocument();
    expect(queries[0]).toEqual({ filter: 'active' });
    await expectNoAxeViolations(container);

    const filters = screen.getByRole('navigation', { name: 'Show' });
    await user.click(within(filters).getByRole('link', { name: 'Returnable now' }));
    expect(within(filters).getByRole('link', { name: 'Returnable now' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    await screen.findByRole('link', { name: 'Pixel phone' });
    expect(screen.queryByRole('link', { name: 'Split AC' })).not.toBeInTheDocument();
    expect(queries.at(-1)).toEqual({ filter: 'returnable' });

    await screen.findByRole('option', { name: 'Living room' });
    await user.selectOptions(screen.getByLabelText(/^Room/), 'Living room');
    await screen.findByText('No items match');
    expect(queries.at(-1)).toEqual({ filter: 'returnable', room: 'Living room' });
  });

  it('shows the empty state with a way to track the first item', async () => {
    server.use(http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))));
    const { container } = renderRoute('/things-i-own', { user: signedIn() });
    expect(await screen.findByText('No items tracked yet')).toBeInTheDocument();
    const add = screen.getAllByRole('link', { name: 'Track an item' });
    expect(add.at(-1)).toHaveAttribute('href', '/things-i-own/new');
    await expectNoAxeViolations(container);
  });

  it('shows an error with a retry when the list cannot load', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/owned-items`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope([makeOwnedItem()])),
      ),
      http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))),
    );
    const user = userEvent.setup();
    renderRoute('/things-i-own?filter=warranty_ending', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your items')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: /Try again/ }));
    expect(await screen.findByRole('link', { name: 'Pixel phone' })).toBeInTheDocument();
  });
});
