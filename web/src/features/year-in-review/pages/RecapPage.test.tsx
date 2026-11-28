import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makePreferences } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  makePeriod,
  makeRecap,
  PRIVATE_TEXT,
  serveYearInReview,
} from '@/tests/yearInReviewFixtures';

const signedIn = () => makeUser({ onboarding_completed: true });

/** jsdom draws nothing: a 2D context that records every string drawn. */
function fakeCanvas() {
  const drawn: string[] = [];
  const context = {
    fillText: vi.fn((text: string) => {
      drawn.push(text);
    }),
    fillRect: vi.fn(),
    measureText: vi.fn((text: string) => ({ width: text.length * 20 })),
    fillStyle: '',
    font: '',
    textBaseline: 'top',
    textAlign: 'start',
  };
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(
    () => context as unknown as CanvasRenderingContext2D,
  );
  return { drawn, context };
}

/**
 * The browser's saving and sharing, recorded (jsdom has none): the PNG
 * the canvas makes, the object URL, the download link and the share sheet.
 */
function fakeDevice() {
  const blob = new Blob(['png-bytes'], { type: 'image/png' });
  vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((callback) => {
    callback(blob);
  });
  const objectUrls: Blob[] = [];
  const createObjectURL = vi.fn((value: Blob) => {
    objectUrls.push(value);
    return 'blob:local-card';
  });
  Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true });
  Object.defineProperty(URL, 'revokeObjectURL', { value: vi.fn(), configurable: true });
  const downloads: { href: string; download: string }[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    downloads.push({ href: this.href, download: this.download });
  });
  const shared: ShareData[] = [];
  Object.defineProperty(navigator, 'canShare', { value: () => true, configurable: true });
  Object.defineProperty(navigator, 'share', {
    value: vi.fn((data: ShareData) => {
      shared.push(data);
      return Promise.resolve();
    }),
    configurable: true,
  });
  const stored: string[] = [];
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (this: Storage, key: string) {
    stored.push(key);
  });
  return { blob, objectUrls, downloads, shared, stored };
}

function forgetDevice() {
  for (const key of ['createObjectURL', 'revokeObjectURL'] as const) {
    Reflect.deleteProperty(URL, key);
  }
  for (const key of ['canShare', 'share'] as const) {
    Reflect.deleteProperty(navigator, key);
  }
}

function expectNoPrivateText(texts: readonly string[]) {
  for (const text of texts) {
    for (const secret of PRIVATE_TEXT) {
      expect(text, `"${text}" shows "${secret}"`).not.toContain(secret);
    }
  }
}

function reduceMotionOnDevice() {
  vi.spyOn(window, 'matchMedia').mockImplementation(
    (query: string) =>
      ({
        matches: query.includes('prefers-reduced-motion'),
        media: query,
        onchange: null,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
        dispatchEvent: () => false,
      }) as unknown as MediaQueryList,
  );
}

describe('RecapPage', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('tells the story one screen at a time with buttons and arrow keys, moving focus and announcing each screen', async () => {
    serveYearInReview();
    const user = userEvent.setup();
    const { container } = renderRoute('/year-in-review/2025', { user: signedIn() });
    await findPageHeading('Your 2025 in review');

    const intro = await screen.findByRole('region', { name: 'Your 2025' });
    expect(within(intro).getByText('Screen 1 of 10')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();
    await expectNoAxeViolations(container);

    // ArrowRight: the next screen, focus on its heading, announced politely.
    await user.keyboard('{ArrowRight}');
    const money = await screen.findByRole('heading', { level: 2, name: 'Money in and out' });
    expect(money).toHaveFocus();
    expect(screen.getByText('Screen 2 of 10: Money in and out')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Money in and out' })).toBeVisible();
    expect(screen.queryByRole('region', { name: 'Your 2025' })).not.toBeInTheDocument();

    // Next.
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(screen.getByRole('heading', { level: 2, name: 'Top categories' })).toHaveFocus();
    expect(screen.getByText('Screen 3 of 10: Top categories')).toBeInTheDocument();

    // ArrowLeft goes back.
    await user.keyboard('{ArrowLeft}');
    expect(screen.getByRole('heading', { level: 2, name: 'Money in and out' })).toHaveFocus();
    expect(screen.getByText('Screen 2 of 10: Money in and out')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    // The story ends with the outro; the order is the server's.
    const titles: string[] = [];
    for (let step = 0; step < 8; step += 1) {
      await user.click(screen.getByRole('button', { name: 'Next' }));
      titles.push(screen.getByRole('heading', { level: 2 }).textContent);
    }
    expect(titles).toEqual([
      'Top categories',
      'Top merchants',
      'Biggest and quietest months',
      'No-spend days',
      'Goals',
      'Think Twice',
      'Groups',
      'That was your 2025',
    ]);
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  });

  it('labels every screen and every "How we counted" control, and shows the localized rule', async () => {
    serveYearInReview();
    const user = userEvent.setup();
    renderRoute('/year-in-review/2025?view=summary', { user: signedIn() });
    await findPageHeading('Your 2025 in review');

    const money = await screen.findByRole('region', { name: 'Money in and out' });
    const how = within(money).getByRole('button', { name: 'How we counted: Money in' });
    expect(how).toHaveAttribute('aria-expanded', 'false');
    // One per currency: INR and USD are never added together.
    expect(
      within(money).getAllByRole('button', { name: 'How we counted: Money out' }),
    ).toHaveLength(2);
    expect(
      within(money).getByRole('button', { name: 'How we counted: Savings rate' }),
    ).toBeVisible();
    await user.click(how);
    expect(how).toHaveAttribute('aria-expanded', 'true');
    // The rule is localized by figure, not the server's English text.
    expect(within(money).getByText(/Income dated in the period, plus the part/)).toBeVisible();
    expect(within(money).queryByText('Server rule: income dated in the period.')).toBeNull();

    for (const name of [
      'Top categories',
      'Top merchants',
      'Biggest and quietest months',
      'No-spend days',
      'Goals',
      'Think Twice',
      'Groups',
    ]) {
      expect(screen.getByRole('region', { name })).toBeVisible();
    }
    for (const figure of [
      'Top categories',
      'Top merchants',
      'Biggest month',
      'Quietest month',
      'No-spend days',
      'Longest streak',
      'Goals reached',
      'Kept with Think Twice',
      'Group expenses split',
      'Settle-ups',
    ]) {
      expect(screen.getByRole('button', { name: `How we counted: ${figure}` })).toBeVisible();
    }
    // Currencies stay apart: USD shows only what it has (no zero money in, no savings rate).
    expect(within(money).getByRole('heading', { name: 'In USD' })).toBeVisible();
    expect(within(money).getAllByRole('button', { name: 'How we counted: Money in' })).toHaveLength(
      1,
    );
  });

  it('never renders a section the server did not list (no zeros, nothing hidden shown)', async () => {
    serveYearInReview();
    const { container } = renderRoute('/year-in-review/2025?view=summary', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    await screen.findByRole('region', { name: 'Money in and out' });
    // `subscriptions` has data in the response but is not in `sections`.
    expect(screen.queryByRole('region', { name: 'Subscriptions' })).toBeNull();
    expect(screen.queryByText(/subscriptions? cancelled/)).toBeNull();
    for (const hidden of [
      'Cash Drawer',
      'Loan interest',
      'Card interest',
      'Net worth',
      'Reimbursements',
    ]) {
      expect(screen.queryByRole('region', { name: hidden })).toBeNull();
    }
    await expectNoAxeViolations(container);
  });

  it('makes a share card on the device with counts only, and amounts only after the toggle', async () => {
    serveYearInReview();
    const { drawn } = fakeCanvas();
    const requests: string[] = [];
    server.events.on('request:start', ({ request }) => {
      requests.push(request.url);
    });
    const user = userEvent.setup();
    renderRoute('/year-in-review/2025?view=summary', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    const card = await screen.findByRole('region', { name: 'Share card' });
    const before = requests.length;
    await user.click(within(card).getByRole('button', { name: 'Make a share card' }));

    const image = within(card).getByRole('img', { name: 'Share card image' });
    const text = within(card).getByRole('list');
    expect(image).toHaveAttribute('aria-describedby', text.id);
    const lines = within(text)
      .getAllByRole('listitem')
      .map((item) => item.textContent);
    expect(lines).toEqual([
      'My 2025 with Montra',
      'Saved 23% of income',
      '41 no-spend days',
      'Longest streak: 12 days',
      '3 goals reached',
      '5 items skipped (Think Twice)',
      '14 group expenses split',
      '8 settle-ups',
      'Made on my device with Montra',
    ]);
    // Exactly the lines drawn, and nothing private in either.
    await waitFor(() => {
      expect(drawn).toEqual(lines);
    });
    expectNoPrivateText(lines);
    expectNoPrivateText(drawn);
    // Hidden sections are not on the card either (subscriptions were cancelled, but hidden).
    expect(lines.join(' ')).not.toMatch(/subscription/i);

    const toggle = within(card).getByRole('checkbox', { name: 'Show amounts on this card' });
    expect(toggle).not.toBeChecked();
    drawn.length = 0;
    await user.click(toggle);
    const withAmounts = within(text)
      .getAllByRole('listitem')
      .map((item) => item.textContent);
    expect(withAmounts.filter((line) => line.startsWith('Money in: '))).toHaveLength(1);
    expect(withAmounts.filter((line) => line.startsWith('Money out: '))).toHaveLength(2);
    expect(withAmounts.join(' ')).toContain('₹');
    expect(withAmounts.join(' ')).toContain('$');
    await waitFor(() => {
      expect(drawn).toEqual(withAmounts);
    });
    // Still no names on the card.
    expect(drawn.join(' ')).not.toMatch(/Groceries|Rent|Big Bazaar|Landlord/);

    // Off again: the amounts are gone.
    await user.click(toggle);
    expectNoPrivateText(
      within(text)
        .getAllByRole('listitem')
        .map((item) => item.textContent),
    );
    // Making and redrawing the card sent nothing anywhere.
    expect(requests.slice(before)).toEqual([]);
    server.events.removeAllListeners();
  });

  it('downloads and shares the card made on the device without sending anything, and never saves the amounts choice', async () => {
    serveYearInReview(undefined, {
      '2025': makeRecap(),
      '2026-10': makeRecap({
        period: makePeriod({
          key: '2026-10',
          kind: 'month',
          year: 2026,
          month: 10,
          label: 'October 2026',
          from: '2026-10-01',
          to: '2026-10-31',
          available_from: '2026-11-01',
        }),
      }),
    });
    const { drawn } = fakeCanvas();
    const device = fakeDevice();
    const requests: string[] = [];
    server.events.on('request:start', ({ request }) => {
      requests.push(`${request.method} ${request.url}`);
    });
    try {
      const user = userEvent.setup();
      const { router } = renderRoute('/year-in-review/2025?view=summary', { user: signedIn() });
      await findPageHeading('Your 2025 in review');
      let card = await screen.findByRole('region', { name: 'Share card' });
      const before = requests.length;
      device.stored.length = 0;
      await user.click(within(card).getByRole('button', { name: 'Make a share card' }));
      const toggle = within(card).getByRole('checkbox', { name: 'Show amounts on this card' });
      await user.click(toggle);
      expect(toggle).toBeChecked();
      await waitFor(() => {
        expect(drawn.some((line) => line.startsWith('Money in: '))).toBe(true);
      });

      await user.click(within(card).getByRole('button', { name: 'Download PNG' }));
      await waitFor(() => {
        expect(device.downloads).toEqual([
          { href: 'blob:local-card', download: 'montra-2025.png' },
        ]);
      });
      expect(device.objectUrls).toEqual([device.blob]);

      await user.click(within(card).getByRole('button', { name: 'Share' }));
      await waitFor(() => {
        expect(device.shared).toHaveLength(1);
      });
      const files = device.shared[0]?.files ?? [];
      expect(files.map((file) => [file.name, file.type])).toEqual([
        ['montra-2025.png', 'image/png'],
      ]);

      // Making, redrawing, downloading and sharing sent no request and stored nothing.
      expect(requests.slice(before)).toEqual([]);
      expect(device.stored).toEqual([]);

      // Leaving the card and coming back starts without amounts again.
      await user.click(screen.getByRole('button', { name: 'Story' }));
      await user.click(screen.getByRole('button', { name: 'Summary' }));
      card = await screen.findByRole('region', { name: 'Share card' });
      await user.click(within(card).getByRole('button', { name: 'Make a share card' }));
      expect(
        within(card).getByRole('checkbox', { name: 'Show amounts on this card' }),
      ).not.toBeChecked();
      await user.click(within(card).getByRole('checkbox', { name: 'Show amounts on this card' }));

      // Another period's card starts without amounts too.
      await act(() => router.navigate('/year-in-review/2026-10?view=summary'));
      await findPageHeading('Your October 2026 in review');
      card = await screen.findByRole('region', { name: 'Share card' });
      await user.click(within(card).getByRole('button', { name: 'Make a share card' }));
      expect(
        within(card).getByRole('checkbox', { name: 'Show amounts on this card' }),
      ).not.toBeChecked();
      const lines = within(within(card).getByRole('list'))
        .getAllByRole('listitem')
        .map((item) => item.textContent);
      expectNoPrivateText(lines);
      expect(device.stored).toEqual([]);
    } finally {
      server.events.removeAllListeners();
      forgetDevice();
    }
  });

  it('never draws a listed section that carries no data', async () => {
    serveYearInReview(undefined, {
      '2025': makeRecap({
        sections: ['money', 'net_worth', 'goals', 'reimbursements'],
        top_categories: [],
        top_merchants: [],
        months: [],
        groups: undefined,
        no_spend: undefined,
        think_twice: undefined,
      }),
    });
    const user = userEvent.setup();
    renderRoute('/year-in-review/2025', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    // Intro, Money, Goals, outro: net worth and reimbursements have nothing to show.
    expect(await screen.findByText('Screen 1 of 4')).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Summary' }));
    expect(screen.getByRole('region', { name: 'Goals' })).toBeVisible();
    expect(screen.queryByRole('region', { name: 'Net worth' })).toBeNull();
    expect(screen.queryByRole('region', { name: 'Reimbursements' })).toBeNull();
    const card = screen.getByRole('region', { name: 'Share card' });
    await user.click(within(card).getByRole('button', { name: 'Make a share card' }));
    const lines = within(within(card).getByRole('list'))
      .getAllByRole('listitem')
      .map((item) => item.textContent);
    expect(lines).toEqual([
      'My 2025 with Montra',
      'Saved 23% of income',
      '3 goals reached',
      'Made on my device with Montra',
    ]);
  });

  it('sends a signed-out visitor to sign in, then back to the recap', async () => {
    const { router } = renderRoute('/year-in-review/2026-10');
    await findPageHeading('Sign in');
    expect(router.state.location.state).toEqual({ from: '/year-in-review/2026-10' });
  });

  it('shows permission denied when the API refuses', async () => {
    server.use(
      http.get(`${API}/year-in-review/recaps/:period`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute('/year-in-review/2025', { user: signedIn() });
    expect(await screen.findByText('You don’t have access to this')).toBeVisible();
  });

  it('shows only the summary when the device asks for reduced motion', async () => {
    reduceMotionOnDevice();
    serveYearInReview();
    const { container } = renderRoute('/year-in-review/2025', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    expect(
      await screen.findByText(
        'Reduce motion is on, so the recap is shown on one page instead of as a story.',
      ),
    ).toBeVisible();
    expect(screen.getByRole('region', { name: 'Money in and out' })).toBeVisible();
    expect(screen.getByRole('region', { name: 'Groups' })).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Story' })).toBeNull();
    expect(screen.queryByText(/Screen \d+ of/)).toBeNull();
    await expectNoAxeViolations(container);
  });

  it('shows only the summary when the account turned on reduced motion', async () => {
    testBackend.preferences = { ...makePreferences(), reduced_motion: true };
    serveYearInReview();
    renderRoute('/year-in-review/2025', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    expect(await screen.findByRole('region', { name: 'Think Twice' })).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull();
  });

  it('switches between story and summary, and the story offers the summary at the end', async () => {
    serveYearInReview(undefined, {
      '2025': makeRecap({ sections: ['goals'], money: [], top_categories: [], top_merchants: [] }),
    });
    const user = userEvent.setup();
    const { router } = renderRoute('/year-in-review/2025', { user: signedIn() });
    await findPageHeading('Your 2025 in review');
    expect(await screen.findByText('Screen 1 of 3')).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Summary' }));
    expect(screen.getByRole('button', { name: 'Summary' })).toHaveAttribute('aria-pressed', 'true');
    expect(router.state.location.search).toBe('?view=summary');
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Story' }));
    await user.click(screen.getByRole('button', { name: 'Next' }));
    await user.click(screen.getByRole('button', { name: 'Next' }));
    await user.click(screen.getByRole('button', { name: 'See the summary' }));
    expect(screen.getByRole('heading', { level: 1 })).toHaveFocus();
    expect(screen.getByRole('region', { name: 'Goals' })).toBeVisible();
  });

  it('says when a recap that has not opened yet opens', async () => {
    serveYearInReview(undefined, {});
    renderRoute('/year-in-review/2026', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'This recap isn’t open yet' })).toBeVisible();
    expect(screen.getByText(/It opens on .*2026\. Until then/)).toBeVisible();
    expect(screen.getAllByRole('link', { name: 'Back to Year in Review' })[0]).toHaveAttribute(
      'href',
      '/year-in-review',
    );
  });

  it('says it does not know a malformed period', async () => {
    server.use(
      http.get(`${API}/year-in-review/recaps/:period`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [{ field: 'path.period', message: 'Use 2026, FY2026 or 2026-10.' }],
          }),
          { status: 422 },
        ),
      ),
    );
    renderRoute('/year-in-review/last-year', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'We don’t know that period' })).toBeVisible();
  });

  it('shows an error with a retry that loads the recap', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/year-in-review/recaps/:period`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope(makeRecap())),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/year-in-review/2025', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'We couldn’t load this recap' }),
    ).toBeVisible();
    fail = false;
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('region', { name: 'Your 2025' })).toBeVisible();
  });

  it('says when a period has nothing recorded', async () => {
    serveYearInReview(undefined, {
      '2025': makeRecap({
        sections: [],
        money: [],
        top_categories: [],
        top_merchants: [],
        months: [],
      }),
    });
    renderRoute('/year-in-review/2025', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'Nothing recorded in this period' }),
    ).toBeVisible();
  });
});
