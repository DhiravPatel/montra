import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { BUDDY_REQUEST, makeBuddyRequest } from '@/tests/thinkTwiceFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('Think Twice buddy pages', () => {
  it('lists the questions friends asked', async () => {
    server.use(
      http.get(`${API}/think-twice/buddy-requests`, () =>
        HttpResponse.json(
          envelope([
            makeBuddyRequest(),
            makeBuddyRequest({
              id: 'b2b2b2b2-0000-4000-8000-000000000002',
              status: 'answered',
              answer: 'yes',
            }),
          ]),
        ),
      ),
    );
    renderRoute('/think-twice/buddy', { user: signedIn() });
    await findPageHeading('Asked for my opinion');
    const links = await screen.findAllByRole('link', { name: 'Standing desk' });
    expect(links[0]).toHaveAttribute('href', `/think-twice/buddy/${BUDDY_REQUEST}`);
    expect(screen.getByText('Waiting for your answer')).toBeInTheDocument();
    expect(screen.getByText('You answered 👍 Yes, buy it')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('shows only the shared fields and sends a 👍 / 👎 answer', async () => {
    const answers: unknown[] = [];
    server.use(
      http.get(`${API}/think-twice/buddy-requests/${BUDDY_REQUEST}`, () =>
        HttpResponse.json(envelope(makeBuddyRequest())),
      ),
      http.post(
        `${API}/think-twice/buddy-requests/${BUDDY_REQUEST}/answer`,
        async ({ request }) => {
          answers.push(await request.json());
          return HttpResponse.json(
            envelope(
              makeBuddyRequest({
                status: 'answered',
                answer: 'no',
                comment: 'Wait for the sale',
                version: 2,
              }),
            ),
          );
        },
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/think-twice/buddy/${BUDDY_REQUEST}`, { user: signedIn() });
    await findPageHeading('Meera wants your opinion');
    const item = screen.getByRole('region', { name: 'Standing desk' });
    expect(within(item).getByText('₹32,000.00')).toBeInTheDocument();
    // No reason was shared, so none is shown.
    expect(within(item).queryByText('Why they want it')).toBeNull();
    const link = within(item).getByRole('link', { name: /desks\.example\.com/ });
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');

    await expectNoAxeViolations();

    await user.click(screen.getByRole('radio', { name: '👎 No, skip it' }));
    await user.type(screen.getByLabelText(/^Comment/), 'Wait for the sale');
    await user.click(screen.getByRole('button', { name: 'Send answer' }));
    expect(await screen.findByText('Answer sent')).toBeInTheDocument();
    expect(answers).toEqual([{ version: 1, answer: 'no', comment: 'Wait for the sale' }]);
    expect(await screen.findByRole('button', { name: 'Change answer' })).toBeInTheDocument();
  });

  it('says “not found” for a withdrawn question', async () => {
    server.use(
      http.get(`${API}/think-twice/buddy-requests/${BUDDY_REQUEST}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/think-twice/buddy/${BUDDY_REQUEST}`, { user: signedIn() });
    expect(await screen.findByText('Question not found')).toBeInTheDocument();
  });
});
