import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AutomationRules } from '@/features/automation/types';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  RULE_COFFEE,
  RULE_RENT,
  RULE_SALARY,
  RUN_ID,
  makeRule,
  makeRules,
  makeRun,
  makeSuggestion,
} from '@/tests/automationFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });

function serve(list: AutomationRules = makeRules()) {
  const seen = { reorders: [] as unknown[], deletes: [] as string[], patches: [] as unknown[] };
  let current = list;
  server.use(
    http.get(`${API}/automation/rules`, () => HttpResponse.json(envelope(current))),
    http.get(`${API}/automation/suggestions`, () =>
      HttpResponse.json(envelope([makeSuggestion()])),
    ),
    http.get(`${API}/automation/runs`, () =>
      HttpResponse.json(envelope([makeRun({ status: 'completed', processed: 200 })])),
    ),
    http.post(`${API}/automation/rules/reorder`, async ({ request }) => {
      const body = (await request.json()) as { rule_ids: string[] };
      seen.reorders.push(body);
      const byId = new Map(current.rules.map((rule) => [rule.id, rule]));
      current = {
        ...current,
        rules: body.rule_ids.flatMap((id, position) => {
          const rule = byId.get(id);
          return rule ? [{ ...rule, position }] : [];
        }),
      };
      return HttpResponse.json(envelope(current));
    }),
    http.patch(`${API}/automation/rules/:id`, async ({ request }) => {
      seen.patches.push(await request.json());
      return HttpResponse.json(envelope(makeRule({ enabled: false, version: 3 })));
    }),
    http.delete(`${API}/automation/rules/:id`, ({ request, params }) => {
      seen.deletes.push(`${String(params.id)}?${new URL(request.url).searchParams.toString()}`);
      current = { ...current, rules: current.rules.filter((rule) => rule.id !== params.id) };
      return HttpResponse.json(envelope({}));
    }),
  );
  return seen;
}

function names() {
  const list = screen.getByRole('list', { name: 'Rules in the order they run' });
  return within(list)
    .getAllByRole('heading', { level: 3 })
    .map((heading) => heading.textContent);
}

beforeAll(async () => {
  await import('./AutomationRulesPage');
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
});

describe('AutomationRulesPage', () => {
  it('lists rules in order with stats, the suggestions inbox and recent runs', async () => {
    serve();
    renderRoute('/automation', { user: user() });
    await findPageHeading('Automation rules');
    expect(await screen.findByText('Rules run from top to bottom. 3 of 100 rules.')).toBeVisible();
    expect(names()).toEqual(['Coffee', 'Rent', 'Salary']);
    expect(screen.getAllByText(/3 matches in the last 30 days/)).toHaveLength(2);
    expect(screen.getAllByText(/not matched yet/).length).toBeGreaterThan(0);
    expect(await screen.findByText('1 suggestion is waiting for you')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Review suggestions' })).toHaveAttribute(
      'href',
      '/automation/suggestions',
    );
    const runs = screen.getByRole('region', { name: 'Recent runs' });
    expect(await within(runs).findByRole('link', { name: 'Coffee' })).toHaveAttribute(
      'href',
      `/automation/runs/${RUN_ID}`,
    );
    expect(screen.getByRole('checkbox', { name: 'Rule Salary is on' })).not.toBeChecked();
    await expectNoAxeViolations();
  });

  it('reorders by keyboard, announces the move and sends every rule id', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute('/automation', { user: user() });
    await findPageHeading('Automation rules');
    await screen.findByRole('list', { name: 'Rules in the order they run' });

    // The handle moves with the arrow keys.
    const handle = screen.getByRole('button', { name: 'Reorder Coffee, position 1 of 3' });
    handle.focus();
    await u.keyboard('{ArrowDown}');
    await waitFor(() => {
      expect(seen.reorders).toEqual([{ rule_ids: [RULE_RENT, RULE_COFFEE, RULE_SALARY] }]);
    });
    expect(names()).toEqual(['Rent', 'Coffee', 'Salary']);
    expect(await screen.findByText('Coffee moved to position 2 of 3.')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Reorder Coffee, position 2 of 3' })).toHaveFocus();
    });

    // The Move up button works with Enter too.
    screen.getByRole('button', { name: 'Move Salary up' }).focus();
    await u.keyboard('{Enter}');
    await waitFor(() => {
      expect(seen.reorders[1]).toEqual({ rule_ids: [RULE_RENT, RULE_SALARY, RULE_COFFEE] });
    });
    expect(names()).toEqual(['Rent', 'Salary', 'Coffee']);
  });

  it('reloads when the rules changed elsewhere (409 rules_changed)', async () => {
    serve();
    server.use(
      http.post(`${API}/automation/rules/reorder`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ message: 'x', code: 'rules_changed' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/automation', { user: user() });
    await findPageHeading('Automation rules');
    await u.click(await screen.findByRole('button', { name: 'Move Coffee down' }));
    expect(
      await screen.findByText('Your rules changed somewhere else, so we reloaded them. Try again.'),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(names()).toEqual(['Coffee', 'Rent', 'Salary']);
    });
  });

  it('turns a rule off and deletes one with its version', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute('/automation', { user: user() });
    await findPageHeading('Automation rules');
    await u.click(await screen.findByRole('checkbox', { name: 'Rule Coffee is on' }));
    await waitFor(() => {
      expect(seen.patches).toEqual([{ version: 2, enabled: false }]);
    });
    await u.click(screen.getByRole('button', { name: 'Delete Rent' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete “Rent”?' });
    await u.click(within(dialog).getByRole('button', { name: 'Delete rule' }));
    await waitFor(() => {
      expect(seen.deletes).toEqual([`${RULE_RENT}?version=2`]);
    });
  });

  it('shows the cap and disables new rules at the limit', async () => {
    serve(makeRules(undefined, { max_rules: 3, unavailable_actions: ['mark_reimbursable'] }));
    renderRoute('/automation', { user: user() });
    await findPageHeading('Automation rules');
    expect(
      await screen.findByText('You can have up to 3 rules. Delete one to add another.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New rule' })).toBeDisabled();
    expect(screen.getByText(/Not available here yet: Mark reimbursable/)).toBeInTheDocument();
  });

  it('explains the empty list', async () => {
    serve(makeRules([]));
    renderRoute('/automation', { user: user() });
    expect(await screen.findByRole('heading', { name: 'No rules yet' })).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'New rule' })[0]).toHaveAttribute(
      'href',
      '/automation/new',
    );
  });
});
