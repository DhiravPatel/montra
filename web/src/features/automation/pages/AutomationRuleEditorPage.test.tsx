import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  AutomationPreviewInput,
  AutomationRuleInput,
  AutomationRulePatch,
} from '@/features/automation/types';
import { automationKeys } from '@/features/automation/keys';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  RULE_COFFEE,
  RUN_ID,
  makePreview,
  makePreviewItem,
  makeRule,
  makeRules,
  makeRun,
} from '@/tests/automationFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  CATEGORY_GROCERIES,
  TAG_HOME,
  makeCategory,
  makeTag,
  starterCategories,
} from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });

function serve() {
  const seen = {
    previews: [] as AutomationPreviewInput[],
    creates: [] as { body: AutomationRuleInput; key: string | null }[],
    patches: [] as AutomationRulePatch[],
    runs: [] as { body: unknown; key: string | null }[],
  };
  testBackend.categories = [...starterCategories(), makeCategory({ id: 'food', name: 'Food' })];
  testBackend.tags = [makeTag({ id: TAG_HOME, name: 'Work' })];
  server.use(
    http.get(`${API}/automation/rules`, () =>
      HttpResponse.json(
        envelope(makeRules(undefined, { unavailable_actions: ['mark_reimbursable'] })),
      ),
    ),
    http.get(`${API}/automation/rules/:id`, () => HttpResponse.json(envelope(makeRule()))),
    http.post(`${API}/automation/preview`, async ({ request }) => {
      const body = (await request.json()) as AutomationPreviewInput;
      seen.previews.push(body);
      return HttpResponse.json(envelope(makePreview()));
    }),
    http.post(`${API}/automation/rules`, async ({ request }) => {
      const body = (await request.json()) as AutomationRuleInput;
      seen.creates.push({ body, key: request.headers.get('Idempotency-Key') });
      return HttpResponse.json(envelope(makeRule({ name: body.name })), { status: 201 });
    }),
    http.patch(`${API}/automation/rules/:id`, async ({ request }) => {
      seen.patches.push((await request.json()) as AutomationRulePatch);
      return HttpResponse.json(envelope(makeRule({ name: 'Coffee shops', version: 3 })));
    }),
    http.post(`${API}/automation/rules/:id/runs`, async ({ request }) => {
      seen.runs.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
      return HttpResponse.json(envelope(makeRun({ status: 'queued', processed: 0 })), {
        status: 202,
      });
    }),
    http.get(`${API}/automation/runs/:id`, () =>
      HttpResponse.json(envelope(makeRun({ status: 'queued', processed: 0 }))),
    ),
  );
  return seen;
}

beforeAll(async () => {
  await import('./AutomationRuleEditorPage');
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
});

describe('AutomationRuleEditorPage', () => {
  it('builds a rule, previews the draft live and creates it with an Idempotency-Key', async () => {
    const seen = serve();
    const u = userEvent.setup();
    const { router } = renderRoute('/automation/new', { user: user() });
    await findPageHeading('New rule');
    const preview = screen.getByRole('region', { name: 'Live preview' });
    expect(
      within(preview).getByText('Finish the conditions and actions to see the preview.'),
    ).toBeInTheDocument();

    await u.type(screen.getByRole('textbox', { name: /^Name/ }), 'Coffee shops');
    const condition = screen.getByRole('group', { name: 'Condition 1' });
    await u.type(within(condition).getByRole('textbox', { name: /^Text/ }), 'coffee');
    const action = screen.getByRole('group', { name: 'Action 1' });
    await u.selectOptions(
      await within(action).findByRole('combobox', { name: 'Category' }),
      CATEGORY_GROCERIES,
    );

    // A second action: add tags (multi-select).
    await u.click(screen.getByRole('button', { name: 'Add action' }));
    const second = screen.getByRole('group', { name: 'Action 2' });
    await u.selectOptions(within(second).getByRole('combobox', { name: 'Do' }), 'add_tags');
    await u.click(within(second).getByRole('checkbox', { name: 'Work' }));

    // The unavailable action is offered but marked.
    expect(
      within(second).getByRole('option', { name: 'Mark reimbursable (not available here)' }),
    ).toBeDisabled();

    expect(await within(preview).findByText('category Food → Groceries')).toBeInTheDocument();
    expect(within(preview).getByText('added tag Work')).toBeInTheDocument();
    expect(
      within(preview).getByText(
        'Set merchant skipped: you set this by hand, and the rule doesn’t change values you set',
      ),
    ).toBeInTheDocument();
    expect(within(preview).getByText('1 transaction (2 changes)')).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.previews.at(-1)).toMatchObject({
        rule: {
          match_mode: 'all',
          conditions: [{ field: 'description', operator: 'contains', text: 'coffee' }],
          actions: [
            { kind: 'set_category', ref_id: CATEGORY_GROCERIES },
            { kind: 'add_tags', tag_ids: [TAG_HOME] },
          ],
        },
      });
    });
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Create rule' }));
    await waitFor(() => {
      expect(seen.creates).toHaveLength(1);
    });
    expect(seen.creates[0]?.key).toMatch(/^web-/);
    expect(seen.creates[0]?.body).toEqual({
      name: 'Coffee shops',
      enabled: true,
      match_mode: 'all',
      conditions: [{ field: 'description', operator: 'contains', text: 'coffee' }],
      actions: [
        { kind: 'set_category', ref_id: CATEGORY_GROCERIES },
        { kind: 'add_tags', tag_ids: [TAG_HOME] },
      ],
      sources: ['manual', 'import', 'receipt', 'recurring', 'integration'],
      run_on_edit: false,
      overwrite_manual: false,
    });
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/automation/${RULE_COFFEE}`);
    });
  });

  it('switches a condition to amounts with a currency and validates before saving', async () => {
    serve();
    const u = userEvent.setup();
    renderRoute('/automation/new', { user: user() });
    await findPageHeading('New rule');
    const condition = screen.getByRole('group', { name: 'Condition 1' });
    await u.selectOptions(within(condition).getByRole('combobox', { name: 'Looks at' }), 'amount');
    expect(within(condition).getByRole('combobox', { name: 'Test' })).toHaveValue('between');
    expect(within(condition).getByRole('combobox', { name: 'Currency' })).toHaveValue('INR');
    await u.type(within(condition).getByRole('textbox', { name: /^From amount/ }), '500');
    await u.type(within(condition).getByRole('textbox', { name: /^To amount/ }), '100');

    await u.click(screen.getByRole('button', { name: 'Create rule' }));
    expect(await screen.findByText('Check the highlighted fields.')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveAccessibleDescription(
      /This is required\./,
    );
    expect(
      within(condition).getByText('The end must not be before the start.'),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveFocus();
    });
  });

  it('maps server field errors to their inputs', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/automation/rules`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.conditions[0].text',
                code: 'contains_secret',
                message: 'Do not store card numbers.',
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/automation/new', { user: user() });
    await findPageHeading('New rule');
    await u.type(screen.getByRole('textbox', { name: /^Name/ }), 'Card');
    const condition = screen.getByRole('group', { name: 'Condition 1' });
    await u.type(within(condition).getByRole('textbox', { name: /^Text/ }), '4111111111111111');
    await u.selectOptions(
      await within(screen.getByRole('group', { name: 'Action 1' })).findByRole('combobox', {
        name: 'Category',
      }),
      CATEGORY_GROCERIES,
    );
    await u.click(screen.getByRole('button', { name: 'Create rule' }));
    const text = within(condition).getByRole('textbox', { name: /^Text/ });
    await waitFor(() => {
      expect(text).toHaveAttribute('aria-invalid', 'true');
    });
    await waitFor(() => {
      expect(text).toHaveFocus();
    });
    expect(seen.creates).toHaveLength(0);
  });

  it('edits a saved rule with its version and applies it to the past after a confirmed preview', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/automation/preview`, async ({ request }) => {
        const body = (await request.json()) as AutomationPreviewInput;
        seen.previews.push(body);
        return HttpResponse.json(
          envelope(
            makePreview({
              changed: 4,
              changes: 6,
              items: [makePreviewItem()],
              from: body.from ?? '2026-08-08',
              to: body.to ?? '2026-11-05',
            }),
          ),
        );
      }),
    );
    const u = userEvent.setup();
    const { router } = renderRoute(`/automation/${RULE_COFFEE}`, { user: user() });
    await findPageHeading('Rule: Coffee');

    const apply = screen.getByRole('region', { name: 'Apply to past transactions' });
    expect(within(apply).getByLabelText(/^From/)).toHaveValue('2026-08-08');
    expect(within(apply).getByLabelText(/^To/)).toHaveValue('2026-11-05');
    await u.click(within(apply).getByRole('button', { name: 'Preview this range' }));
    await waitFor(() => {
      expect(seen.previews).toContainEqual({
        rule_id: RULE_COFFEE,
        from: '2026-08-08',
        to: '2026-11-05',
      });
    });
    await u.click(await within(apply).findByRole('button', { name: 'Apply to 4 transactions…' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Apply this rule to past transactions?',
    });
    expect(within(dialog).getByText(/this changes 4 transactions \(6 changes\)/)).toBeVisible();
    await u.click(within(dialog).getByRole('button', { name: 'Apply now' }));
    await waitFor(() => {
      expect(seen.runs[0]?.body).toEqual({ from: '2026-08-08', to: '2026-11-05', version: 2 });
    });
    expect(seen.runs[0]?.key).toMatch(/^web-/);
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/automation/runs/${RUN_ID}`);
    });
  });

  it('says when the date range is too large', async () => {
    serve();
    server.use(
      http.post(`${API}/automation/rules/:id/runs`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'x',
                code: 'apply_range_too_large',
                params: { limit: '50000', count: '61234' },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute(`/automation/${RULE_COFFEE}`, { user: user() });
    await findPageHeading('Rule: Coffee');
    const apply = screen.getByRole('region', { name: 'Apply to past transactions' });
    await u.click(within(apply).getByRole('button', { name: 'Preview this range' }));
    await u.click(await within(apply).findByRole('button', { name: 'Apply to 1 transaction…' }));
    const dialog = await screen.findByRole('dialog');
    await u.click(within(dialog).getByRole('button', { name: 'Apply now' }));
    expect(
      await within(dialog).findByText(
        'This range has 61,234 transactions; a run covers at most 50,000. Narrow the range.',
      ),
    ).toBeInTheDocument();
  });

  it('puts a row error without its own input on the row, and says day bounds', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/automation/rules`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.actions[0].split',
                code: 'invalid',
                message: 'Choose a split.',
              },
              {
                field: 'body.conditions[0].day',
                code: 'out_of_range',
                message: 'Choose a day from 1 to 31.',
                params: { min: '1', max: '31' },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/automation/new', { user: user() });
    await findPageHeading('New rule');
    await u.type(screen.getByRole('textbox', { name: /^Name/ }), 'Payday');
    const condition = screen.getByRole('group', { name: 'Condition 1' });
    await u.selectOptions(
      within(condition).getByRole('combobox', { name: 'Looks at' }),
      'day_of_month',
    );
    await u.type(within(condition).getByRole('textbox', { name: /^Day of the month/ }), '5');
    const action = screen.getByRole('group', { name: 'Action 1' });
    await u.selectOptions(
      await within(action).findByRole('combobox', { name: 'Category' }),
      CATEGORY_GROCERIES,
    );
    await u.click(screen.getByRole('button', { name: 'Create rule' }));

    const day = within(condition).getByRole('textbox', { name: /^Day of the month/ });
    await waitFor(() => {
      expect(day).toHaveAccessibleDescription(/Enter a day from 1 to 31\./);
    });
    const kind = within(action).getByRole('combobox', { name: 'Do' });
    expect(kind).toHaveAttribute('aria-invalid', 'true');
    expect(kind).toHaveAccessibleDescription(/Check this value\./);
    // Focus goes to the first invalid field in the form.
    await waitFor(() => {
      expect(day).toHaveFocus();
    });
    expect(seen.creates).toHaveLength(0);
  });

  it('reloads the latest rule when it changed elsewhere instead of overwriting it', async () => {
    const seen = serve();
    let changedElsewhere = false;
    server.use(
      http.get(`${API}/automation/rules/:id`, () =>
        HttpResponse.json(
          envelope(
            changedElsewhere ? makeRule({ name: 'Coffee and tea', version: 4 }) : makeRule(),
          ),
        ),
      ),
      http.patch(`${API}/automation/rules/:id`, async ({ request }) => {
        const body = (await request.json()) as AutomationRulePatch;
        seen.patches.push(body);
        if (body.version !== 4) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'Changed.' }), {
            status: 409,
          });
        }
        return HttpResponse.json(envelope(makeRule({ name: 'Coffee and tea!', version: 5 })));
      }),
    );
    const u = userEvent.setup();
    const { queryClient } = renderRoute(`/automation/${RULE_COFFEE}`, { user: user() });
    await findPageHeading('Rule: Coffee');
    const name = screen.getByRole('textbox', { name: /^Name/ });
    await u.type(name, ' beans');
    // A background refetch brings a newer version: the save must still name
    // the version being edited, never silently overwrite the newer one.
    changedElsewhere = true;
    await queryClient.invalidateQueries({ queryKey: automationKeys.rule(RULE_COFFEE) });
    await findPageHeading('Rule: Coffee and tea');
    expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveValue('Coffee beans');
    await u.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(
      await screen.findByText(
        'This rule changed somewhere else, so we reloaded it. Your last change was not saved.',
      ),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveValue('Coffee and tea');
    });
    expect(seen.patches[0]).toMatchObject({ version: 2, name: 'Coffee beans' });

    // The next save is of the version now shown.
    await u.type(screen.getByRole('textbox', { name: /^Name/ }), '!');
    await u.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(seen.patches[1]).toMatchObject({ version: 4, name: 'Coffee and tea!' });
    });
  });

  it('shows not found for a rule that is not yours', async () => {
    serve();
    server.use(
      http.get(`${API}/automation/rules/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
          status: 404,
        }),
      ),
    );
    renderRoute(`/automation/${RULE_COFFEE}`, { user: user() });
    expect(await screen.findByRole('heading', { name: 'Rule not found' })).toBeInTheDocument();
  });
});
