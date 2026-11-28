import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { API, envelope, errorBody } from '@/tests/fixtures';
import { makeLegal } from '@/tests/privacyFixtures';
import { findPageHeading } from '@/tests/render';
import {
  MEERA_ID,
  createSocialState,
  makeContactMatch,
  makeDiscovery,
  renderFriends,
  writes,
} from '@/tests/socialFixtures';

const findPath = '/friends?tab=find';

// SHA-256 of the normalized contacts, as the backend test vectors have them.
const ASHA_EMAIL_HASH = 'ea4e36a829983d27e865b649cd10fcb61f2f1bcd857b47ab709e7adbe941ab68';
const PHONE_HASH = 'f3a47ce5ce3d4ca8ad15225a245b2759022f79489f5c62719b8c9490f7aab90e';

const legal = http.get(`${API}/legal`, () => HttpResponse.json(envelope(makeLegal())));
const noConsents = http.get(`${API}/me/consents`, () => HttpResponse.json(envelope([])));

describe('FriendsPage: find friends from your contacts', () => {
  it('explains the scheme, needs the consent first, then grants it at the current version', async () => {
    const state = createSocialState();
    const user = userEvent.setup();
    renderFriends(state, { path: findPath, overrides: [legal, noConsents] });
    await findPageHeading('Friends');

    const card = await screen.findByRole('region', { name: 'Find friends from your contacts' });
    expect(
      within(card).getByText(
        'See which people in your address book are on Montra and have agreed to be found. Your contacts never leave this device.',
      ),
    ).toBeInTheDocument();
    for (const statement of [
      /turned into a fingerprint \(a SHA-256 hash\) here in your browser/,
      /Montra keeps only a keyed fingerprint of your own verified email and the phone number you entered/,
      /Matching works both ways and only between people who turned this on/,
      /Your fingerprints are deleted at once and you stop matching in both directions/,
    ]) {
      expect(within(card).getByText(statement)).toBeInTheDocument();
    }
    expect(within(card).getByText('Nobody can find you by contact right now.')).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: 'Find friends' })).toBeDisabled();
    expect(
      within(card).getByText('Turn on contact discovery above to search your contacts.'),
    ).toBeInTheDocument();
    // No contact picker in this browser: paste or CSV instead.
    expect(within(card).getByText(/Your browser has no contact picker/)).toBeInTheDocument();

    const consent = within(card).getByRole('checkbox', { name: /Turn on contact discovery/ });
    expect(consent).not.toBeChecked();
    await user.click(consent);
    expect(await screen.findByText('Contact discovery is on')).toBeInTheDocument();
    expect(writes(state)).toEqual([
      {
        method: 'POST',
        path: '/me/consents',
        body: { consent_type: 'contacts_discovery', version: '2026-11-16' },
      },
    ]);
    await waitFor(() => {
      expect(
        within(card).getByRole('checkbox', { name: /Turn on contact discovery/ }),
      ).toBeChecked();
    });
    expect(within(card).getByText('People can find you by: email.')).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: 'Find friends' })).toBeEnabled();
    expect(within(card).getByText('You can run this 5 more times today.')).toBeInTheDocument();
  });

  it('hashes pasted emails and numbers in the browser and sends only the hashes; shows matches with actions', async () => {
    const state = createSocialState({
      discovery: makeDiscovery({ consented: true, findable_by: ['email'] }),
      contactMatches: [makeContactMatch({ matched_by: 'phone' })],
    });
    const user = userEvent.setup();
    renderFriends(state, { path: findPath, overrides: [legal, noConsents] });
    const card = await screen.findByRole('region', { name: 'Find friends from your contacts' });

    await user.type(
      await within(card).findByRole('textbox', { name: 'Emails or phone numbers' }),
      'Asha@Example.com, 98765 43210{enter}asha@example.com{enter}not-a-contact',
    );
    await user.click(within(card).getByRole('button', { name: 'Find friends' }));

    const result = await within(card).findByRole('listitem', { name: 'Search result: Meera Shah' });
    expect(within(result).getByText('Matched by phone number')).toBeInTheDocument();
    expect(
      within(result).getByRole('button', { name: 'Send friend request to Meera Shah' }),
    ).toBeInTheDocument();
    // Exactly two distinct hashes, lowercase hex, and nothing else: no emails, no numbers.
    const match = writes(state).find((call) => call.path === '/social/contacts/match');
    expect(match?.body).toEqual({ hashes: [ASHA_EMAIL_HASH, PHONE_HASH] });
    expect(JSON.stringify(match?.body)).not.toMatch(/example\.com|98765/);
    expect(within(card).getByText('Compared 2 fingerprints.')).toBeInTheDocument();
    expect(
      within(card).getByText(
        '1 entry could not be read as an email or phone number and was left out.',
      ),
    ).toBeInTheDocument();
    expect(
      within(card).getByText('Nobody is told that they matched unless you send them a request.'),
    ).toBeInTheDocument();

    await user.click(
      within(result).getByRole('button', { name: 'Send friend request to Meera Shah' }),
    );
    expect(await screen.findByText('Friend request sent to Meera Shah')).toBeInTheDocument();
    expect(writes(state).at(-1)).toEqual({
      method: 'POST',
      path: '/friend-requests',
      body: { user_id: MEERA_ID },
    });
  });

  it('explains an empty result, the daily limit, and lets the person withdraw and add a phone number', async () => {
    const state = createSocialState({
      discovery: makeDiscovery({ consented: true, findable_by: ['email'], remaining_today: 1 }),
    });
    const user = userEvent.setup();
    renderFriends(state, {
      path: findPath,
      overrides: [
        legal,
        http.get(`${API}/me/consents`, () =>
          HttpResponse.json(
            envelope([
              {
                id: 'c1',
                consent_type: 'contacts_discovery',
                version: '2026-11-16',
                granted_at: '2026-11-16T09:00:00Z',
              },
            ]),
          ),
        ),
      ],
    });
    const card = await screen.findByRole('region', { name: 'Find friends from your contacts' });
    expect(await within(card).findByText(/On since .* \(version 2026-11-16\)/)).toBeInTheDocument();

    // Nothing to send yet.
    await user.click(await within(card).findByRole('button', { name: 'Find friends' }));
    expect(
      await within(card).findByText('Add at least one email address or phone number first.'),
    ).toBeInTheDocument();

    await user.type(
      await within(card).findByRole('textbox', { name: 'Emails or phone numbers' }),
      'ben@example.com',
    );
    await user.click(within(card).getByRole('button', { name: 'Find friends' }));
    expect(
      await within(card).findByText(
        'None of these contacts is on Montra with contact discovery on.',
      ),
    ).toBeInTheDocument();
    expect(within(card).getByText('You can run this 0 more times today.')).toBeInTheDocument();

    // The sixth run of the day is refused by the API.
    state.calls.length = 0;
    const limited = http.post(`${API}/social/contacts/match`, () =>
      HttpResponse.json(errorBody({ code: 'RATE_LIMITED', message: 'Too many.' }), {
        status: 429,
        headers: { 'Retry-After': '3600' },
      }),
    );
    renderFriends(state, { path: findPath, overrides: [legal, noConsents, limited] });
    const again = (
      await screen.findAllByRole('region', { name: 'Find friends from your contacts' })
    ).at(-1)!;
    await user.type(
      within(again).getByRole('textbox', { name: 'Emails or phone numbers' }),
      'ben@example.com',
    );
    await user.click(within(again).getByRole('button', { name: 'Find friends' }));
    expect(
      await within(again).findByText('You have used today’s 5 searches. Try again tomorrow.'),
    ).toBeInTheDocument();

    // A phone number is normalized by the API; an unreadable one is explained at the field.
    const phone = within(again).getByRole('textbox', { name: 'Phone number' });
    await user.type(phone, '12');
    await user.click(within(again).getByRole('button', { name: 'Save number' }));
    expect(
      await within(again).findByText(
        'Enter a phone number with its country code (+91 98765 43210), or a 10-digit Indian mobile number.',
      ),
    ).toBeInTheDocument();
    await user.clear(phone);
    await user.type(phone, '98765 43210');
    await user.click(within(again).getByRole('button', { name: 'Save number' }));
    expect(await screen.findByText('Phone number saved')).toBeInTheDocument();
    expect(await within(again).findByText('Your number is +919876543210.')).toBeInTheDocument();
    expect(
      within(again).getByText('People can find you by: email, phone number.'),
    ).toBeInTheDocument();

    // Withdrawing deletes the fingerprints and disables the search.
    await user.click(within(again).getByRole('checkbox', { name: /Turn on contact discovery/ }));
    expect(await screen.findByText('Contact discovery is off')).toBeInTheDocument();
    expect(writes(state).at(-1)).toEqual({
      method: 'DELETE',
      path: '/me/consents/contacts_discovery',
      body: null,
    });
    await waitFor(() => {
      expect(within(again).getByRole('button', { name: 'Find friends' })).toBeDisabled();
    });
  });

  it('says when the server has the feature off', async () => {
    const state = createSocialState({ discovery: makeDiscovery({ available: false }) });
    renderFriends(state, { path: findPath });
    const card = await screen.findByRole('region', { name: 'Find friends from your contacts' });
    expect(
      await within(card).findByText(
        'Contact discovery is not available on this Montra server. Being found by username still works.',
      ),
    ).toBeInTheDocument();
    expect(within(card).queryByRole('checkbox')).not.toBeInTheDocument();
  });
});
