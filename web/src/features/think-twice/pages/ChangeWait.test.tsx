import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { thinkTwiceKeys } from '@/features/think-twice/keys';
import type { WishlistItemDetail } from '@/features/think-twice/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { fromNow, ITEM_HEADPHONES, makeItemDetail } from '@/tests/thinkTwiceFixtures';

/*
 * "Change the wait" (spec §4.5 A): a new wait counted from now. Longer is
 * saved at once; shorter than the rule needs an explicit confirmation (422
 * shorter_wait_needs_confirmation); a stale version reloads the item and
 * the next try carries the reloaded version.
 */

const ITEM_URL = `${API}/think-twice/items/${ITEM_HEADPHONES}`;
const HOUR = 3_600_000;
/** The item's rule: 7 days (makeWishlistItem). */
const RULE_HOURS = 168;

interface WaitBody {
  version: number;
  wait_hours: number;
  confirm_shorter_wait?: boolean;
}

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ChangeWaitDialog', () => {
  it('lengthens the wait, asks before a shorter one, and reloads when the item changed', async () => {
    let item = makeItemDetail();
    let reads = 0;
    const waits: WaitBody[] = [];
    server.use(
      http.get(ITEM_URL, () => {
        reads += 1;
        return HttpResponse.json(envelope(item));
      }),
      http.post(`${ITEM_URL}/wait`, async ({ request }) => {
        const body = (await request.json()) as WaitBody;
        waits.push(body);
        if (body.version !== item.version) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        if (body.wait_hours < RULE_HOURS && !body.confirm_shorter_wait) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [{ message: 'x', code: 'shorter_wait_needs_confirmation' }],
            }),
            { status: 422 },
          );
        }
        item = {
          ...item,
          version: item.version + 1,
          wait: { ...item.wait, hours: body.wait_hours },
          wait_ends_at: fromNow(body.wait_hours * HOUR),
        };
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    const { container, queryClient } = renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, {
      user: signedIn(),
    });
    await findPageHeading('Noise-cancelling headphones');

    // 1. Longer than the rule: saved straight away.
    await user.click(screen.getByRole('button', { name: 'Change the wait' }));
    let dialog = await screen.findByRole('dialog', { name: 'Change the wait' });
    expect(within(dialog).getByText('Your rule gave this item 7 days.')).toBeInTheDocument();
    await expectNoAxeViolations(container);
    await user.selectOptions(within(dialog).getByLabelText('Wait from now'), '14 days');
    await user.click(within(dialog).getByRole('button', { name: 'Save the wait' }));
    expect(await screen.findByText('Wait changed')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    // 2. Shorter than the rule: the API asks for a confirmation, given here.
    await user.click(screen.getByRole('button', { name: 'Change the wait' }));
    dialog = await screen.findByRole('dialog', { name: 'Change the wait' });
    await user.selectOptions(within(dialog).getByLabelText('Wait from now'), '3 days');
    await user.click(within(dialog).getByRole('button', { name: 'Save the wait' }));
    expect(await within(dialog).findByText('Wait less than your rule?')).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        'This ends before the wait your rule gave this item. Choose “Yes, wait less” to confirm.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Yes, wait less' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    // 3. Changed on another device: explained, reloaded, and the retry uses the new version.
    item = { ...item, version: 9 };
    const before = reads;
    await user.click(screen.getByRole('button', { name: 'Change the wait' }));
    dialog = await screen.findByRole('dialog', { name: 'Change the wait' });
    await user.selectOptions(within(dialog).getByLabelText('Wait from now'), '30 days');
    await user.click(within(dialog).getByRole('button', { name: 'Save the wait' }));
    expect(
      await within(dialog).findByText(
        'This item changed somewhere else. We’ve reloaded it; try again.',
      ),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(reads).toBeGreaterThan(before);
    });
    await waitFor(() => {
      expect(
        queryClient.getQueryData<WishlistItemDetail>(thinkTwiceKeys.item(ITEM_HEADPHONES))?.version,
      ).toBe(9);
    });
    // The choice and the explanation are kept while the item reloads.
    expect(within(dialog).getByLabelText('Wait from now')).toHaveValue('720');
    expect(
      within(dialog).getByText('This item changed somewhere else. We’ve reloaded it; try again.'),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Save the wait' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    expect(waits).toEqual([
      { version: 3, wait_hours: 336 },
      { version: 4, wait_hours: 72 },
      { version: 4, wait_hours: 72, confirm_shorter_wait: true },
      { version: 5, wait_hours: 720 },
      { version: 9, wait_hours: 720 },
    ]);
  });
});
