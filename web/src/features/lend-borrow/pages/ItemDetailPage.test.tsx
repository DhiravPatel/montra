import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { IOU_2, ITEM_ID, PROPOSAL_ID, makeItem } from '@/tests/lendBorrowFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { ItemLoan, ItemLoanProposal } from '../types';

const PATH = `/lend-borrow/items/${ITEM_ID}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function serveItem(item: ItemLoan) {
  let current = item;
  server.use(http.get(`${API}/lend-borrow/items/:id`, () => HttpResponse.json(envelope(current))));
  return (next: ItemLoan) => {
    current = next;
    return HttpResponse.json(envelope(next));
  };
}

describe('ItemDetailPage', () => {
  it('shows a thing lent and marks it returned with its condition', async () => {
    const update = serveItem(
      makeItem({ my_note: 'Lent with two drill bits', condition_lent_note: 'Small scratch' }),
    );
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/return`, async ({ request }) => {
        bodies.push(await request.json());
        return update(
          makeItem({
            status: 'returned',
            returned_on: '2026-11-15',
            condition_returned: 'fair',
            actions: {
              edit: false,
              propose_change: false,
              acknowledge: false,
              mark_returned: false,
              close: false,
              give_away: false,
            },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.getByText('Lent to Rohan Mehta')).toBeInTheDocument();
    expect(screen.getByText('Good · Small scratch')).toBeInTheDocument();
    expect(screen.getByText('They confirmed they have it')).toBeInTheDocument();
    expect(screen.getByText('Lent with two drill bits')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Mark returned' }));
    const dialog = await screen.findByRole('dialog', { name: 'Mark it returned' });
    await user.click(within(dialog).getByRole('radio', { name: 'Fair' }));
    await user.clear(within(dialog).getByLabelText('Returned on'));
    await user.type(within(dialog).getByLabelText('Returned on'), '2026-11-15');
    await user.click(within(dialog).getByRole('button', { name: 'Mark returned' }));
    expect(await screen.findByText('Marked returned')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mark returned' })).not.toBeInTheDocument();
    expect(bodies).toEqual([{ version: 2, condition: 'fair', returned_on: '2026-11-15' }]);
  });

  it('lets the borrower confirm they have it', async () => {
    const update = serveItem(
      makeItem({
        my_role: 'borrower',
        owned: false,
        acknowledgement: 'pending',
        actions: {
          edit: false,
          propose_change: false,
          acknowledge: true,
          mark_returned: false,
          close: false,
          give_away: false,
        },
      }),
    );
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/acknowledge`, async ({ request }) => {
        bodies.push(await request.json());
        return update(
          makeItem({
            my_role: 'borrower',
            acknowledgement: 'confirmed',
            actions: {
              edit: false,
              propose_change: false,
              acknowledge: false,
              mark_returned: false,
              close: false,
              give_away: false,
            },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.getByText('Borrowed from Rohan Mehta')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Yes, I have it' }));
    expect(await screen.findByText('Thanks for confirming')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Yes, I have it' })).not.toBeInTheDocument();
    expect(bodies).toEqual([{ version: 2, accept: true }]);
  });

  it('closes a lost thing with a compensation loan', async () => {
    const update = serveItem(makeItem());
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/close`, async ({ request }) => {
        bodies.push(await request.json());
        return update(
          makeItem({
            status: 'closed_with_note',
            close_outcome: 'lost',
            compensation_iou_id: IOU_2,
            actions: {
              edit: false,
              propose_change: false,
              acknowledge: false,
              mark_returned: false,
              close: false,
              give_away: false,
            },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    await user.click(screen.getByRole('button', { name: 'Lost or damaged' }));
    const dialog = await screen.findByRole('dialog', { name: 'Lost or damaged' });
    await user.type(within(dialog).getByLabelText(/Note/), 'Left on a train');
    await user.click(within(dialog).getByRole('checkbox', { name: /Ask for compensation/ }));
    await user.type(within(dialog).getByLabelText('Compensation amount'), '3500');
    await user.click(within(dialog).getByRole('button', { name: 'Lost or damaged' }));
    expect(
      await screen.findByText('Record closed. The compensation loan waits for their confirmation.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the compensation loan' })).toHaveAttribute(
      'href',
      `/lend-borrow/ious/${IOU_2}`,
    );
    expect(bodies).toEqual([
      {
        version: 2,
        outcome: 'lost',
        note: 'Left on a train',
        compensation_amount: '3500.00',
        compensation_currency: 'INR',
      },
    ]);
  });

  it('reloads after a change made elsewhere and answers not found', async () => {
    let gets = 0;
    server.use(
      http.get(`${API}/lend-borrow/items/:id`, () => {
        gets += 1;
        return HttpResponse.json(envelope(makeItem()));
      }),
      http.post(`${API}/lend-borrow/items/:id/give-away`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    await user.click(screen.getByRole('button', { name: 'Give it away' }));
    const dialog = await screen.findByRole('dialog', { name: 'Give it away?' });
    await user.click(within(dialog).getByRole('button', { name: 'Give it away' }));
    expect(
      await within(dialog).findByText(
        'This changed elsewhere. We’ve reloaded it: check it and try again.',
      ),
    ).toBeInTheDocument();
    expect(gets).toBeGreaterThan(1);
  });

  it('asks the lender to confirm they lent it when the borrower recorded it (gap 8)', async () => {
    const update = serveItem(
      makeItem({
        my_role: 'lender',
        owned: false,
        acknowledgement: 'pending',
        actions: {
          edit: false,
          propose_change: false,
          acknowledge: true,
          mark_returned: true,
          close: true,
          give_away: true,
        },
      }),
    );
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/acknowledge`, async ({ request }) => {
        bodies.push(await request.json());
        return update(makeItem({ my_role: 'lender', owned: false, acknowledgement: 'declined' }));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.getByText('Did you lend it?')).toBeInTheDocument();
    expect(
      screen.getByText('Rohan Mehta recorded that they borrowed this from you. Please confirm.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Yes, I have it' })).not.toBeInTheDocument();
    expect(screen.getByText('Waiting for your answer')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'No, I didn’t lend this item' }));
    expect(await screen.findByText('Answer saved')).toBeInTheDocument();
    expect(screen.getByText('You said it isn’t right')).toBeInTheDocument();
    expect(bodies).toEqual([{ version: 2, accept: false }]);
  });

  it('tells the borrower who recorded it that the lender confirms, never themselves', async () => {
    serveItem(
      makeItem({
        my_role: 'borrower',
        owned: true,
        acknowledgement: 'pending',
        actions: {
          edit: true,
          propose_change: false,
          acknowledge: false,
          mark_returned: false,
          close: false,
          give_away: false,
        },
      }),
    );
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.getByText('Waiting for Rohan Mehta to confirm')).toBeInTheDocument();
    expect(
      screen.getByText('They confirm that they lent it to you. You can still edit it until then.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Waiting for them to confirm they lent it')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Yes, I/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument();
  });

  it('proposes a change to a confirmed shared loan instead of editing it (gap 27)', async () => {
    const proposal: ItemLoanProposal = {
      id: PROPOSAL_ID,
      proposed_by_me: true,
      status: 'pending',
      changes: {
        due_back_on: '2026-12-05',
        remove_photo: false,
        clear_condition_note: false,
        clear_due_back_on: false,
      },
      message: 'Need it a bit longer',
      created_at: '2026-11-16T09:00:00Z',
    };
    const update = serveItem(makeItem());
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/proposals`, async ({ request }) => {
        bodies.push(await request.json());
        return update(
          makeItem({
            version: 3,
            proposals: [proposal],
            actions: { ...makeItem().actions, propose_change: false },
          }),
        );
      }),
      http.post(`${API}/lend-borrow/items/:id/proposals/:pid/withdraw`, async ({ request }) => {
        bodies.push(await request.json());
        return update(
          makeItem({
            version: 4,
            proposals: [{ ...proposal, status: 'withdrawn' }],
            timeline: [
              {
                id: 9,
                kind: 'change_withdrawn',
                actor_is_me: true,
                actor_kind: 'named',
                params: {},
                at: '2026-11-16T10:00:00Z',
              },
            ],
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Propose a change' }));
    const dialog = await screen.findByRole('dialog', { name: 'Propose a change' });
    await user.clear(within(dialog).getByLabelText(/^Due back/));
    await user.type(within(dialog).getByLabelText(/^Due back/), '2026-12-05');
    await user.type(within(dialog).getByLabelText(/^Message to them/), 'Need it a bit longer');
    await user.click(within(dialog).getByRole('button', { name: 'Send the proposal' }));
    expect(await screen.findByText('Proposal sent')).toBeInTheDocument();
    expect(screen.getByText(/^Due back/, { selector: 'li' })).toBeInTheDocument();
    expect(screen.getByText('Message: Need it a bit longer')).toBeInTheDocument();
    await expectNoAxeViolations(container);
    await user.click(screen.getByRole('button', { name: 'Withdraw' }));
    expect(await screen.findByText('Withdrawn')).toBeInTheDocument();
    expect(screen.getAllByText('Suggestion withdrawn').length).toBeGreaterThan(0);
    expect(bodies).toEqual([
      { version: 2, due_back_on: '2026-12-05', message: 'Need it a bit longer' },
      { version: 3 },
    ]);
  });

  it('lets the other person accept a proposed change', async () => {
    const proposal: ItemLoanProposal = {
      id: PROPOSAL_ID,
      proposed_by_me: false,
      status: 'pending',
      changes: {
        item_name: 'Bosch drill',
        remove_photo: true,
        clear_condition_note: true,
        clear_due_back_on: true,
      },
      created_at: '2026-11-16T09:00:00Z',
    };
    const update = serveItem(
      makeItem({
        proposals: [proposal],
        actions: { ...makeItem().actions, propose_change: false },
      }),
    );
    const paths: string[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items/:id/proposals/:pid/:action`, ({ params }) => {
        paths.push(`${String(params.pid)}/${String(params.action)}`);
        return update(
          makeItem({
            item_name: 'Bosch drill',
            proposals: [{ ...proposal, status: 'accepted' }],
            timeline: [
              {
                id: 9,
                kind: 'change_accepted',
                actor_is_me: true,
                actor_kind: 'named',
                params: {},
                at: '2026-11-16T10:00:00Z',
              },
            ],
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    expect(screen.getByText('Rohan Mehta suggested')).toBeInTheDocument();
    for (const line of [
      'Name: Bosch drill',
      'Remove the photo',
      'Remove the condition note',
      'No due-back date',
    ]) {
      expect(screen.getByText(line)).toBeInTheDocument();
    }
    await user.click(screen.getByRole('button', { name: 'Accept' }));
    await findPageHeading('Bosch drill');
    expect(paths).toEqual([`${PROPOSAL_ID}/accept`]);
  });

  it('labels the give-away note as shared (gap 51)', async () => {
    serveItem(makeItem());
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Cordless drill');
    await user.click(screen.getByRole('button', { name: 'Give it away' }));
    const dialog = await screen.findByRole('dialog', { name: 'Give it away?' });
    expect(within(dialog).getByLabelText(/^Shared note/)).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        'Shared: Rohan Mehta sees it too. Keep private words in your own note.',
      ),
    ).toBeInTheDocument();
  });

  it('answers not found', async () => {
    server.use(
      http.get(`${API}/lend-borrow/items/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Thing lent or borrowed');
    expect(await screen.findByText('Record not found')).toBeInTheDocument();
  });
});
