import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { delay, http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeOverview, makePolicy, serveInsurance } from '@/tests/insuranceFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

/** Full route tree + axe at two viewports: generous when many test files run at once. */
const SLOW_PAGE_MS = 60_000;
const user = makeUser({ onboarding_completed: true });

/** The page's h1 (lazy routes can take a while to load when many test files run at once). */
function findPageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 30_000 });
}
const ENDED_ID = '12121212-1212-4121-8121-121212121212';

function region(name: string) {
  return screen.findByRole('region', { name });
}

describe('Insurance home', { timeout: SLOW_PAGE_MS }, () => {
  it('shows a loading state while the overview loads', async () => {
    serveInsurance();
    server.use(
      http.get(`${API}/insurance/overview`, async () => {
        await delay('infinite');
        return HttpResponse.json(envelope(makeOverview()));
      }),
    );
    renderRoute('/insurance', { user });
    await findPageHeading('Insurance');
    expect(await screen.findByText('Loading your insurance…')).toBeInTheDocument();
  });

  it('shows an error with a retry that loads the overview', async () => {
    serveInsurance();
    let reads = 0;
    server.use(
      http.get(`${API}/insurance/overview`, () => {
        reads += 1;
        if (reads === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(envelope(makeOverview()));
      }),
    );
    const u = userEvent.setup();
    renderRoute('/insurance', { user });
    expect(await screen.findByText('We couldn’t load your insurance')).toBeVisible();
    await u.click(screen.getByRole('button', { name: 'Try again' }));
    expect(
      await screen.findByText('1 premium waiting in the next 60 days or past due'),
    ).toBeVisible();
    expect(reads).toBe(2);
  });

  it('shows the empty state with an add link when there is no policy', async () => {
    serveInsurance({
      overview: makeOverview({
        counts: { active: 0, in_grace: 0, lapsed: 0, ended: 0 },
        cover: [],
        premiums_per_year: [],
        upcoming: [],
      }),
      policies: [],
    });
    const { container } = renderRoute('/insurance', { user });
    expect(await screen.findByRole('heading', { level: 2, name: 'No policies yet' })).toBeVisible();
    for (const link of screen.getAllByRole('link', { name: 'Add policy' })) {
      expect(link).toHaveAttribute('href', '/insurance/new');
    }
    expect(screen.queryByRole('region', { name: 'Your policies' })).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows the hero with the next premium, the waiting count and the status counts', async () => {
    serveInsurance();
    const { container } = renderRoute('/insurance', { user });
    await findPageHeading('Insurance');
    const hero = await screen.findByTestId('insurance-hero');
    expect(
      within(hero).getByRole('heading', { level: 2, name: 'Premiums coming up' }),
    ).toBeVisible();
    expect(hero).toHaveTextContent(/Family floater · 8 days past due · grace until/);
    expect(
      within(hero).getByText('1 premium waiting in the next 60 days or past due'),
    ).toBeVisible();
    expect(within(hero).getByText('1 active')).toBeVisible();
    expect(within(hero).getByText('1 in grace')).toBeVisible();
    expect(within(hero).getByText('0 lapsed')).toBeVisible();
    expect(within(hero).getByText(/18,000\.00/)).toBeVisible();
    // The list of premiums coming up is its own card.
    const upcoming = screen.getByRole('region', { name: 'Premiums coming up' });
    const row = within(upcoming).getByRole('link', { name: 'Family floater' }).closest('li')!;
    expect(within(row).getByText('In grace')).toBeVisible();
    expect(row).toHaveTextContent('Health · Care Health');
    // The disclaimer: Montra records what you enter and never recommends cover.
    expect(screen.getByText(/never recommends a product or an amount of cover/)).toBeVisible();
    await screen.findByRole('checkbox', { name: /^Premium due/ });
    await expectNoAxeViolations(container);
  });

  it('says no premium is waiting when nothing is coming up', async () => {
    serveInsurance({ overview: makeOverview({ upcoming: [] }) });
    renderRoute('/insurance', { user });
    expect(await screen.findByText('No premium is waiting.')).toBeVisible();
    expect(screen.getByText('Nothing is due in the next 60 days.')).toBeVisible();
  });

  it('shows cover on record against the person’s own targets, and no judgement without one', async () => {
    serveInsurance();
    renderRoute('/insurance', { user });
    const inr = await region('In INR');
    expect(within(inr).getByText(/^Below your target by .*10,000,000\.00$/)).toBeVisible();
    expect(within(inr).getByText('Target met')).toBeVisible();
    expect(within(inr).getAllByText(/^Your target: /)).toHaveLength(2);
    expect(
      within(inr).getAllByText(
        'Life cover on record = Σ cover of term life and savings-linked life policies.',
      ),
    ).toHaveLength(1);
    expect(
      within(inr).getByText('Health cover on record = Σ cover of health policies.'),
    ).toBeVisible();
    expect(within(inr).getByRole('link', { name: 'Term plan' })).toHaveAttribute(
      'href',
      '/insurance/policies/66666666-6666-4666-8666-666666666666',
    );
    const usd = await region('In USD');
    expect(within(usd).getAllByText('No target set, so no judgement is shown.')).toHaveLength(2);
    expect(within(usd).queryByText('Target met')).not.toBeInTheDocument();
    expect(within(usd).queryByText(/Below your target/)).not.toBeInTheDocument();
    expect(within(usd).getAllByText('No policy adds to this yet.')).toHaveLength(2);
    expect(
      screen.getByText('Currencies are shown separately and never added together.'),
    ).toBeVisible();
  });

  it('sets a target and removes one (PUT /insurance/cover-targets)', async () => {
    const calls = serveInsurance();
    const u = userEvent.setup();
    renderRoute('/insurance', { user });
    const usd = await region('In USD');
    await u.click(
      within(usd).getByRole('button', { name: /^Set your own target\s*· Life cover$/ }),
    );
    let dialog = await screen.findByRole('dialog', { name: 'Your life cover target in USD' });
    expect(
      within(dialog).getByText(
        'A number you choose. Montra only compares your cover with it and never suggests one.',
      ),
    ).toBeVisible();
    // No target yet: nothing to remove, and an empty save asks for a number.
    expect(within(dialog).queryByRole('button', { name: 'Remove target' })).not.toBeInTheDocument();
    await u.click(within(dialog).getByRole('button', { name: 'Save target' }));
    expect(await within(dialog).findByText('Enter your target, or remove it.')).toBeVisible();
    expect(calls.targets).toHaveLength(0);
    await u.type(within(dialog).getByRole('textbox', { name: /^Target/ }), '3,00,000');
    await u.click(within(dialog).getByRole('button', { name: 'Save target' }));
    await vi.waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(calls.targets).toEqual([{ cover_kind: 'life', currency: 'USD', target: '300000' }]);

    const inr = await region('In INR');
    await u.click(
      within(inr).getByRole('button', { name: /^Change your target\s*· Health cover$/ }),
    );
    dialog = await screen.findByRole('dialog', { name: 'Your health cover target in INR' });
    expect(within(dialog).getByRole('textbox', { name: /^Target/ })).toHaveValue('500000.00');
    await u.click(within(dialog).getByRole('button', { name: 'Remove target' }));
    await vi.waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(calls.targets.at(-1)).toEqual({ cover_kind: 'health', currency: 'INR', target: '' });
  });

  it('shows premiums per year with every part and the formula', async () => {
    serveInsurance({
      overview: makeOverview({
        premiums_per_year: [{ ...makeOverview().premiums_per_year[0]!, single_premiums: 1 }],
      }),
    });
    renderRoute('/insurance', { user });
    const card = await region('Premiums per year in INR');
    expect(within(card).getByText(/30,000\.00/)).toBeVisible();
    const term = within(card).getByRole('link', { name: 'Term plan' }).closest('li')!;
    expect(term).toHaveTextContent(/1,000\.00 × 12 \(Monthly\) = .*12,000\.00/);
    const floater = within(card).getByRole('link', { name: 'Family floater' }).closest('li')!;
    expect(floater).toHaveTextContent(/18,000\.00 × 1 \(Yearly\) = .*18,000\.00/);
    expect(
      within(card).getByText('Premiums per year = Σ (premium × premiums per year).'),
    ).toBeVisible();
    expect(
      within(card).getByText('1 single-premium policy is left out (not a yearly cost).'),
    ).toBeVisible();
  });

  it('filters policies by open, ended and all, with statuses in words', async () => {
    const calls = serveInsurance({
      policiesByStatus: {
        open: [makePolicy()],
        ended: [
          makePolicy({
            id: ENDED_ID,
            kind: 'motor',
            label: 'Old car',
            status: 'matured',
            ref_last4: undefined,
            next_due_on: undefined,
            ended_on: '2026-06-01',
          }),
        ],
        all: [],
      },
    });
    const u = userEvent.setup();
    renderRoute('/insurance', { user });
    const card = await region('Your policies');
    const open = await within(card).findByRole('link', { name: 'Family floater' });
    const row = open.closest('li')!;
    expect(within(row).getByText('In grace')).toBeVisible();
    expect(row).toHaveTextContent('Health · Care Health · ref ••••4321');
    expect(row).toHaveTextContent(/Next premium .* · ends /);
    expect(within(card).getByRole('radio', { name: 'Open' })).toBeChecked();

    await u.click(within(card).getByRole('radio', { name: 'Ended' }));
    const ended = await within(card).findByRole('link', { name: 'Old car' });
    expect(ended).toHaveAttribute('href', `/insurance/policies/${ENDED_ID}`);
    expect(within(ended.closest('li')!).getByText('Matured')).toBeVisible();
    expect(within(card).queryByRole('link', { name: 'Family floater' })).not.toBeInTheDocument();

    await u.click(within(card).getByRole('radio', { name: 'All' }));
    expect(await within(card).findByText('No policies.')).toBeVisible();
    expect(calls.listed).toEqual(['open', 'ended', 'all']);
  });

  it('shows "Term ended" and "Lapsed (as recorded)" in words, never colour alone', async () => {
    serveInsurance({
      policies: [makePolicy({ status: 'lapsed', term_ended: true, label: 'Lapsed floater' })],
    });
    renderRoute('/insurance', { user });
    const card = await region('Your policies');
    const row = (await within(card).findByRole('link', { name: 'Lapsed floater' })).closest('li')!;
    expect(within(row).getByText('Lapsed (as recorded)')).toBeVisible();
    expect(within(row).getByText('Term ended')).toBeVisible();
  });

  it('shows an error with a retry when the policies list fails', async () => {
    serveInsurance();
    let reads = 0;
    server.use(
      http.get(`${API}/insurance/policies`, () => {
        reads += 1;
        if (reads === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(envelope([makePolicy()]));
      }),
    );
    const u = userEvent.setup();
    renderRoute('/insurance', { user });
    const card = await region('Your policies');
    expect(await within(card).findByText('We couldn’t load your policies')).toBeVisible();
    await u.click(within(card).getByRole('button', { name: 'Try again' }));
    expect(await within(card).findByRole('link', { name: 'Family floater' })).toBeVisible();
  });

  it('saves a reminder setting with the version it showed', async () => {
    const calls = serveInsurance();
    const u = userEvent.setup();
    renderRoute('/insurance', { user });
    const card = await region('Reminders');
    expect(
      within(card).getByText('Each is sent once, and never names the insurer or an amount.'),
    ).toBeVisible();
    const due = await within(card).findByRole('checkbox', { name: /^Premium due/ });
    expect(due).toBeChecked();
    await u.click(due);
    await vi.waitFor(() => {
      expect(calls.settings).toHaveLength(1);
    });
    expect(calls.settings[0]).toEqual({
      remind_premium_due: false,
      remind_in_grace: true,
      remind_policy_ends: true,
      version: 0,
    });
    await vi.waitFor(() => {
      expect(within(card).getByRole('checkbox', { name: /^Premium due/ })).not.toBeChecked();
    });
    await vi.waitFor(() => {
      expect(within(card).getByRole('checkbox', { name: /^Policy ends/ })).toBeEnabled();
    });
    await u.click(within(card).getByRole('checkbox', { name: /^Policy ends/ }));
    await vi.waitFor(() => {
      expect(calls.settings).toHaveLength(2);
    });
    expect(calls.settings[1]).toEqual({
      remind_premium_due: false,
      remind_in_grace: true,
      remind_policy_ends: false,
      version: 1,
    });
  });

  it('shows policies ending soon with a renewable badge', async () => {
    serveInsurance({
      overview: makeOverview({
        ending_soon: [
          {
            policy_id: ENDED_ID,
            label: 'Car cover',
            kind: 'motor',
            end_on: '2026-12-01',
            days_left: 13,
            renewable: true,
          },
        ],
      }),
    });
    renderRoute('/insurance', { user });
    const card = await region('Policies ending soon');
    expect(within(card).getByRole('link', { name: 'Car cover' })).toBeVisible();
    expect(within(card).getByText(/^Ends in 13 days/)).toBeVisible();
    expect(within(card).getByText('Can be renewed')).toBeVisible();
  });
});
