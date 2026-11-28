import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeAccount, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import {
  EVENT_OURS,
  FAMILY_SHARMA,
  FAMILY_VERMA,
  makeEntryResult,
  makeFamily,
  makeGift,
  makeRegister,
  makeSession,
} from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('EnvelopePage (keyboard-first envelope counting)', () => {
  it('enters envelopes with the keyboard only: family, Enter, amount, Enter, next', async () => {
    const posts: { body: Record<string, unknown>; key: string | null }[] = [];
    let total = 0;
    let session = makeSession();
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(envelope(session)),
      ),
      http.get(`${API}/gift-register/families`, ({ request }) => {
        const q = new URL(request.url).searchParams.get('q') ?? '';
        const all = [
          makeFamily(),
          makeFamily({ id: FAMILY_VERMA, name: 'Verma ji', relation: 'friend', city: 'Pune' }),
        ];
        return HttpResponse.json(
          envelope(all.filter((f) => f.name.toLowerCase().includes(q.toLowerCase()))),
        );
      }),
      http.post(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        posts.push({ body, key: request.headers.get('Idempotency-Key') });
        total += Number(String(body.amount).replace('.', ''));
        const amount = String(body.amount);
        const result = makeEntryResult(
          makeGift({
            id: `e4e4e4e4-0000-4000-8000-00000000010${posts.length}`,
            amount: money(amount),
            family: {
              id: typeof body.family_id === 'string' ? body.family_id : FAMILY_SHARMA,
              name: typeof body.family_name === 'string' ? body.family_name : 'Verma ji',
              status: 'active',
            },
            envelope_number: Number(body.envelope_number),
            source: 'envelope',
          }),
          posts.length,
          `${String(total).slice(0, -2)}.${String(total).slice(-2)}`,
        );
        session = {
          ...session,
          entries: [result.gift, ...session.entries],
          totals: result.totals,
          count: result.count,
          next_envelope_number: result.next_envelope_number,
        };
        return HttpResponse.json(envelope(result), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, {
      user: signedIn(),
    });
    await findPageHeading('Count envelopes: Our wedding');
    const family = await screen.findByRole('combobox', { name: 'Family or person' });
    await waitFor(() => {
      expect(family).toHaveFocus();
    });

    // Envelope 1: a new name (a card is created on the fly).
    await user.keyboard('Gupta parivar');
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText(/^Amount/)).toHaveFocus();
    await user.keyboard('1101{Enter}');
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]?.body).toEqual({
      family_name: 'Gupta parivar',
      amount: '1101.00',
      currency: 'INR',
      envelope_number: 1,
    });
    // The next envelope starts at once: family focused and empty, number advanced.
    await waitFor(() => {
      expect(family).toHaveFocus();
    });
    expect(family).toHaveValue('');
    expect(screen.getByLabelText(/^Envelope number/)).toHaveValue('2');
    const totals = screen.getByTestId('envelope-totals');
    expect(within(totals).getByText('1 entry')).toBeInTheDocument();
    expect(within(totals).getByText('₹1,101.00')).toBeInTheDocument();

    // Envelope 2: pick from autocomplete with the arrow keys.
    await user.keyboard('Verm');
    await screen.findByRole('option', { name: /Verma ji/ });
    await user.keyboard('{ArrowDown}{Enter}');
    expect(screen.getByLabelText(/^Amount/)).toHaveFocus();
    await user.keyboard('501{Enter}');
    await waitFor(() => {
      expect(posts).toHaveLength(2);
    });
    expect(posts[1]?.body).toEqual({
      family_id: FAMILY_VERMA,
      amount: '501.00',
      currency: 'INR',
      envelope_number: 2,
    });
    expect(posts[0]?.key).not.toBe(posts[1]?.key);
    await waitFor(() => {
      expect(within(totals).getByText('2 entries')).toBeInTheDocument();
    });
    expect(within(totals).getByText('₹1,602.00')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('finishes with the counted cash and shows the difference, then deposits', async () => {
    const counts: unknown[] = [];
    const deposits: unknown[] = [];
    const counted = {
      currency: 'INR',
      entries: money('1602.00'),
      entries_count: 2,
      counted: money('1102.00'),
      difference: money('-500.00'),
      status: 'difference' as const,
      lines: [],
      counted_at: '2026-11-17T10:00:00Z',
      counted_by: { kind: 'you' as const },
      deposited: false,
      deposit: [],
      version: 1,
    };
    const totals = [
      {
        currency: 'INR',
        cash: money('1602.00'),
        cash_count: 2,
        items_estimated: money('0.00'),
        item_count: 0,
      },
    ];
    let session = makeSession({ count: 2, totals, next_envelope_number: 3 });
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(envelope(session)),
      ),
      http.post(
        `${API}/gift-register/events/${EVENT_OURS}/envelopes/count`,
        async ({ request }) => {
          counts.push(await request.json());
          session = makeSession({ count: 2, totals, counts: [counted] });
          return HttpResponse.json(envelope(session));
        },
      ),
      http.post(
        `${API}/gift-register/events/${EVENT_OURS}/envelopes/deposit`,
        async ({ request }) => {
          deposits.push(await request.json());
          session = makeSession({
            count: 2,
            totals,
            counts: [{ ...counted, deposited: true, deposited_at: '2026-11-17T10:05:00Z' }],
          });
          return HttpResponse.json(envelope(session));
        },
      ),
    );
    testBackend.accounts = [makeAccount()];
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, { user: signedIn() });
    await findPageHeading('Count envelopes: Our wedding');
    await user.type(screen.getByLabelText(/^Cash counted/), '1102');
    await user.click(screen.getByRole('button', { name: 'Compare with entries' }));
    expect(
      await screen.findByText('Entries ₹1,602.00 · Counted ₹1,102.00 · ₹500.00 difference'),
    ).toBeInTheDocument();
    expect(counts).toEqual([{ currency: 'INR', counted: '1102.00' }]);
    expect(screen.getByText(/less cash than the entries/)).toBeInTheDocument();

    await user.selectOptions(await screen.findByLabelText(/^Account 1/), 'Wallet');
    await user.click(screen.getByRole('button', { name: 'Deposit' }));
    await waitFor(() => {
      expect(deposits).toHaveLength(1);
    });
    expect(deposits[0]).toMatchObject({ currency: 'INR', splits: [{ amount: '1102.00' }] });
    expect(await screen.findByText('Deposited')).toBeInTheDocument();
  });
  it('answers not found for an event outside your registers', async () => {
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, { user: signedIn() });
    expect(await screen.findByText('This event was not found')).toBeInTheDocument();
    expect(screen.getByText(/not in a register you can open/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to the gift register' })).toBeInTheDocument();
  });

  it('shows an error with a retry when the envelopes fail to load', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope(makeSession())),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, { user: signedIn() });
    expect(await screen.findByText('We couldn’t load the envelopes')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    await findPageHeading('Count envelopes: Our wedding');
  });

  it('explains when the register cannot be loaded (retry) instead of showing nothing', async () => {
    let answer: 'error' | 'ok' = 'error';
    server.use(
      http.get(`${API}/gift-register`, () =>
        answer === 'error'
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope(makeRegister())),
      ),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(envelope(makeSession())),
      ),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, {
      user: signedIn(),
    });
    await findPageHeading('Count envelopes: Our wedding');
    expect(await screen.findByText('We couldn’t load this event’s register')).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Family or person' })).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
    answer = 'ok';
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('combobox', { name: 'Family or person' })).toBeInTheDocument();
  });

  it('answers not found when the register is outside the ones you can open', async () => {
    server.use(
      http.get(`${API}/gift-register`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(envelope(makeSession())),
      ),
    );
    renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, { user: signedIn() });
    expect(await screen.findByText('This register was not found')).toBeInTheDocument();
  });

  it('recounts with the saved count’s version; a stale count reloads and says so', async () => {
    const totals = [
      {
        currency: 'INR',
        cash: money('1602.00'),
        cash_count: 2,
        items_estimated: money('0.00'),
        item_count: 0,
      },
    ];
    const count = (version: number, counted: string, difference: string) => ({
      currency: 'INR',
      entries: money('1602.00'),
      entries_count: 2,
      counted: money(counted),
      difference: money(difference),
      status: 'difference' as const,
      lines: [],
      counted_at: '2026-11-17T10:00:00Z',
      counted_by: { kind: 'you' as const },
      deposited: false,
      deposit: [],
      version,
    });
    let session = makeSession({ count: 2, totals, counts: [count(2, '1102.00', '-500.00')] });
    const posts: Record<string, unknown>[] = [];
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/events/${EVENT_OURS}/envelopes`, () =>
        HttpResponse.json(envelope(session)),
      ),
      http.post(
        `${API}/gift-register/events/${EVENT_OURS}/envelopes/count`,
        async ({ request }) => {
          const body = (await request.json()) as Record<string, unknown>;
          posts.push(body);
          const saved = session.counts[0]?.version ?? 0;
          if (body.version !== saved) {
            return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
          }
          session = makeSession({
            count: 2,
            totals,
            counts: [count(saved + 1, String(body.counted), '0.00')],
          });
          return HttpResponse.json(envelope(session));
        },
      ),
    );
    testBackend.accounts = [makeAccount()];
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_OURS}/envelopes`, { user: signedIn() });
    await findPageHeading('Count envelopes: Our wedding');
    // Someone else recounted meanwhile.
    session = makeSession({ count: 2, totals, counts: [count(3, '1302.00', '-300.00')] });
    await user.type(screen.getByLabelText(/^Cash counted/), '1602');
    await user.click(screen.getByRole('button', { name: 'Compare with entries' }));
    expect(await screen.findByText('The count changed')).toBeInTheDocument();
    expect(posts[0]).toEqual({ currency: 'INR', counted: '1602.00', version: 2 });
    // The latest count is on screen.
    expect(
      await screen.findByText('Entries ₹1,602.00 · Counted ₹1,302.00 · ₹300.00 difference'),
    ).toBeInTheDocument();

    await user.type(screen.getByLabelText(/^Cash counted/), '1602');
    await user.click(screen.getByRole('button', { name: 'Compare with entries' }));
    await waitFor(() => {
      expect(posts[1]).toEqual({ currency: 'INR', counted: '1602.00', version: 3 });
    });
    await waitFor(() => {
      expect(screen.queryByText('The count changed')).not.toBeInTheDocument();
    });
  });
});
