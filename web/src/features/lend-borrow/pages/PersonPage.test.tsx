import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { ROHAN, makePersonView } from '@/tests/lendBorrowFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('PersonPage', () => {
  it('shows money and things with one person and the net per currency', async () => {
    const seen: string[] = [];
    server.use(
      http.get(`${API}/lend-borrow/person`, ({ request }) => {
        seen.push(new URL(request.url).search);
        return HttpResponse.json(envelope(makePersonView()));
      }),
    );
    const { container } = renderRoute(`/lend-borrow/person?user_id=${ROHAN}`, {
      user: signedIn(),
    });
    await findPageHeading('With Rohan Mehta');
    const totals = screen.getByRole('region', { name: 'Totals in INR' });
    expect(within(totals).getByText('Net')).toBeInTheDocument();
    expect(within(totals).getByText('+₹8,147.95')).toBeInTheDocument();
    const money = screen.getByRole('region', { name: 'Money' });
    expect(within(money).getByRole('link', { name: 'Rohan Mehta' })).toBeInTheDocument();
    const things = screen.getByRole('region', { name: 'Things' });
    expect(within(things).getByRole('link', { name: 'Cordless drill' })).toBeInTheDocument();
    expect(seen).toEqual([`?user_id=${ROHAN}`]);
    await expectNoAxeViolations(container);
  });

  it('offers to record something when nothing is recorded with a typed name', async () => {
    const seen: string[] = [];
    server.use(
      http.get(`${API}/lend-borrow/person`, ({ request }) => {
        seen.push(new URL(request.url).search);
        return HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/lend-borrow/person?name=Kiran', { user: signedIn() });
    expect(await screen.findByText('Nothing recorded with this person')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'New' }));
    expect(await screen.findByRole('menuitem', { name: 'I lent money' })).toHaveAttribute(
      'href',
      '/lend-borrow/new?type=lent_money&name=Kiran',
    );
    expect(seen).toEqual(['?name=Kiran']);
  });

  it('asks for a person when none is given', async () => {
    renderRoute('/lend-borrow/person', { user: signedIn() });
    await findPageHeading('Everything with one person');
    expect(screen.getByText('Choose a person')).toBeInTheDocument();
  });
});
