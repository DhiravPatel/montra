import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { api, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Automation Rules (WAVE3 §5) against the local Go API and worker, driving
 * only the UI and the API: build a rule with its live preview, see it
 * change a new transaction ("Changed by rule …" on its page), apply it to a
 * transaction recorded before the rule, watch the run complete, then undo
 * the run and see the earlier value back.
 */

interface Created {
  id: string;
}

function daysAgo(today: string, days: number): string {
  const date = new Date(`${today}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() - days);
  return date.toISOString().slice(0, 10);
}

test('create a rule with a live preview, apply it to the past and undo the run', async ({
  page,
}) => {
  test.setTimeout(120_000);
  await newUser(page, 'automation', { name: 'E2E Automator' });
  const today = todayInKolkata();
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '10000.00',
  });
  await api<Created>(page, 'POST', '/categories', { name: 'Cafes', kind: 'expense' });
  // Recorded before the rule exists: only an apply-to-past run changes it.
  const past = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '240.00',
    description: 'Blue Tokai coffee',
    local_date: daysAgo(today, 10),
  });

  // Build the rule; the live preview already finds the earlier coffee.
  await page.goto('/automation');
  await expect(pageHeading(page, 'Automation rules')).toBeVisible();
  await page.getByRole('link', { name: 'New rule', exact: true }).first().click();
  await expect(pageHeading(page, 'New rule')).toBeVisible();
  await page.getByRole('textbox', { name: /^Name/ }).fill('Coffee to Cafes');
  const condition = page.getByRole('group', { name: 'Condition 1', exact: true });
  await condition.getByRole('textbox', { name: /^Text/ }).fill('coffee');
  const action = page.getByRole('group', { name: 'Action 1', exact: true });
  await action.getByRole('combobox', { name: 'Category', exact: true }).selectOption({
    label: 'Cafes',
  });
  const preview = page.getByRole('region', { name: 'Live preview', exact: true });
  await expect(preview.getByRole('link', { name: 'Blue Tokai coffee', exact: true })).toBeVisible();
  await expect(preview.getByText(/^category .+ → Cafes$/)).toBeVisible();
  await page.getByRole('button', { name: 'Create rule', exact: true }).click();
  await expect(pageHeading(page, 'Rule: Coffee to Cafes')).toBeVisible();
  const ruleUrl = page.url();

  // A new matching transaction is changed as it is added.
  const fresh = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '180.00',
    description: 'Third Wave coffee',
    local_date: today,
  });
  await page.goto(`/transactions/${fresh.transaction.id}`);
  const history = page.getByRole('region', { name: 'Automation', exact: true });
  await expect(history.getByText(/^Changed by rule/)).toBeVisible();
  await expect(history.getByRole('link', { name: 'Coffee to Cafes', exact: true })).toBeVisible();
  await expect(history.getByText(/^category .+ → Cafes$/)).toBeVisible();
  await expect(history.getByText('When it was added', { exact: false })).toBeVisible();

  // The earlier transaction is untouched until the rule is applied to the past.
  await page.goto(`/transactions/${past.transaction.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Automation', exact: true })).toHaveCount(0);

  await page.goto(ruleUrl);
  const apply = page.getByRole('region', { name: 'Apply to past transactions', exact: true });
  await apply.getByRole('button', { name: 'Preview this range', exact: true }).click();
  await apply.getByRole('button', { name: 'Apply to 1 transaction…', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: 'Apply this rule to past transactions?' });
  await expect(confirm.getByText(/this changes 1 transaction \(1 changes\)/)).toBeVisible();
  await confirm.getByRole('button', { name: 'Apply now', exact: true }).click();

  // The run page polls until the worker finishes.
  await expect(pageHeading(page, 'Applying “Coffee to Cafes”')).toBeVisible();
  await expect(page.getByRole('progressbar', { name: 'Transactions checked' })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Summary', exact: true })).toBeVisible({
    timeout: 60_000,
  });
  await expect(page.getByText('Completed', { exact: true })).toBeVisible();
  const runUrl = page.url();

  await page.goto(`/transactions/${past.transaction.id}`);
  const pastHistory = page.getByRole('region', { name: 'Automation', exact: true });
  await expect(pastHistory.getByText(/^category .+ → Cafes$/)).toBeVisible();
  await expect(
    pastHistory.getByText('Applied to past transactions', { exact: false }),
  ).toBeVisible();

  // Undo the whole run: the earlier category is back.
  await page.goto(runUrl);
  await page.getByRole('button', { name: 'Undo this run', exact: true }).click();
  const undo = page.getByRole('dialog', { name: 'Undo this run?' });
  await undo.getByRole('button', { name: 'Undo run', exact: true }).click();
  await expect(page.getByText('Undone: 1 change restored', { exact: true })).toBeVisible({
    timeout: 60_000,
  });

  await page.goto(`/transactions/${past.transaction.id}`);
  const undone = page.getByRole('region', { name: 'Automation', exact: true });
  await expect(undone.getByText('Undone', { exact: true })).toBeVisible();
  const after = await api<{ category?: { name?: string } }>(
    page,
    'GET',
    `/transactions/${past.transaction.id}`,
  );
  expect(after.category?.name).not.toBe('Cafes');
});

/*
 * The same screens against a mocked API (page.route): nothing reaches the
 * Go API or the database. Covers what a live stack cannot stage on demand:
 * a reorder announced to screen readers, a rule changed elsewhere while it
 * is being edited, and a range over the 50,000-transaction cap.
 */
test.describe('with a mocked API', () => {
  const RULE_A = '11111111-1111-4111-8111-111111111111';
  const RULE_B = '22222222-2222-4222-8222-222222222222';
  const meta = { request_id: 'e2e-mock', timestamp: '2026-11-05T06:00:00Z' };
  const json = (data: unknown, status = 200) => ({
    status,
    contentType: 'application/json',
    body: JSON.stringify(status < 400 ? { data, meta } : data),
  });
  const failure = (code: string, details: unknown[] = []) => ({
    error: { code, message: 'Request failed.', details, request_id: 'e2e-mock' },
  });
  const rule = (id: string, name: string, position: number, version = 2) => ({
    id,
    name,
    enabled: true,
    position,
    match_mode: 'all',
    conditions: [{ field: 'description', operator: 'contains', text: name.toLowerCase() }],
    actions: [{ kind: 'notify', tags: [], available: true }],
    sources: ['manual', 'import', 'receipt', 'recurring', 'integration'],
    run_on_edit: false,
    overwrite_manual: false,
    stats: { matches_30d: 3, last_matched_at: '2026-11-04T08:00:00Z' },
    version,
    created_at: '2026-11-01T08:00:00Z',
    updated_at: '2026-11-01T08:00:00Z',
  });

  interface Mock {
    rules: ReturnType<typeof rule>[];
    reorders: unknown[];
    patches: { version: number; name?: string }[];
  }

  async function mockApi(page: Page): Promise<Mock> {
    const mock: Mock = {
      rules: [rule(RULE_A, 'Coffee', 0), rule(RULE_B, 'Rent', 1)],
      reorders: [],
      patches: [],
    };
    const user = {
      id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
      email: 'mock@example.com',
      email_verified: true,
      display_name: 'E2E Mock',
      locale: 'en-IN',
      timezone: 'Asia/Kolkata',
      base_currency: 'INR',
      mfa_enabled: false,
      has_password: true,
      passkey_count: 0,
      onboarding_completed: true,
      platform_role: 'user',
      created_at: '2026-10-01T08:30:00Z',
    };
    const session = {
      id: '3f1c2d4e-5b6a-4c7d-8e9f-0a1b2c3d4e5f',
      client_kind: 'web',
      device_name: 'Chrome',
      created_at: '2026-11-01T09:00:00Z',
      last_seen_at: '2026-11-04T09:55:00Z',
    };
    // Registered after the fixture's read-retry route, so it answers first.
    await page.route('**/api/v1/**', async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname.replace(/^\/api\/v1/, '');
      const method = request.method();
      const body = request.postDataJSON() as Record<string, unknown> | null;
      if (path === '/auth/session') {
        await route.fulfill(json({ status: 'authenticated', user, session, csrf_token: 'mock' }));
      } else if (path === '/automation/rules' && method === 'GET') {
        await route.fulfill(json({ rules: mock.rules, max_rules: 100, unavailable_actions: [] }));
      } else if (path === '/automation/rules/reorder') {
        mock.reorders.push(body);
        const ids = (body?.rule_ids ?? []) as string[];
        const byId = new Map(mock.rules.map((r) => [r.id, r]));
        mock.rules = ids.flatMap((id, position) => {
          const found = byId.get(id);
          return found ? [{ ...found, position }] : [];
        });
        await route.fulfill(json({ rules: mock.rules, max_rules: 100, unavailable_actions: [] }));
      } else if (path === `/automation/rules/${RULE_A}` && method === 'GET') {
        await route.fulfill(json(mock.rules.find((r) => r.id === RULE_A)));
      } else if (path === `/automation/rules/${RULE_A}` && method === 'PATCH') {
        const patch = body as { version: number; name?: string };
        mock.patches.push(patch);
        // Someone else saved version 3 meanwhile.
        mock.rules = mock.rules.map((r) =>
          r.id === RULE_A ? rule(RULE_A, 'Coffee and tea', 0, 3) : r,
        );
        await route.fulfill(json(failure('VERSION_CONFLICT'), 409));
      } else if (path === '/automation/preview') {
        if (body?.rule_id) {
          await route.fulfill(
            json(
              failure('DOMAIN_RULE_VIOLATION', [
                {
                  code: 'apply_range_too_large',
                  message: 'Too many.',
                  params: { limit: '50000', count: '61234' },
                },
              ]),
              422,
            ),
          );
        } else {
          await route.fulfill(
            json({
              from: '2026-08-08',
              to: '2026-11-05',
              scanned: 0,
              matched: 0,
              changed: 0,
              changes: 0,
              proposals: 0,
              items: [],
              truncated: false,
            }),
          );
        }
      } else if (
        method === 'GET' &&
        /^\/(accounts|categories|tags|merchants|payment-methods|currencies|automation\/runs|automation\/suggestions|notifications)\b/.test(
          path,
        )
      ) {
        await route.fulfill(json([]));
      } else if (method === 'GET') {
        await route.fulfill(json(failure('NOT_FOUND'), 404));
      } else {
        // Nothing else may be written, even by accident.
        await route.fulfill(json(failure('FORBIDDEN'), 403));
      }
    });
    return mock;
  }

  test('reorders with buttons, announcing each move', async ({ page }) => {
    const mock = await mockApi(page);
    await page.goto('/automation');
    await expect(pageHeading(page, 'Automation rules')).toBeVisible();
    const order = page.getByRole('list', { name: 'Rules in the order they run', exact: true });
    await expect(order.getByRole('heading', { level: 3 })).toHaveText(['Coffee', 'Rent']);
    await page.getByRole('button', { name: 'Move Coffee down', exact: true }).click();
    await expect(
      page.getByRole('status').filter({ hasText: 'Coffee moved to position 2 of 2.' }),
    ).toHaveCount(1);
    await expect(order.getByRole('heading', { level: 3 })).toHaveText(['Rent', 'Coffee']);
    expect(mock.reorders).toEqual([{ rule_ids: [RULE_B, RULE_A] }]);
    // Focus stays on the moved rule (its Move down is now disabled).
    await expect(
      page.getByRole('button', { name: /^Reorder Coffee, position 2 of 2/ }),
    ).toBeFocused();
  });

  test('a rule changed elsewhere reloads instead of being overwritten', async ({ page }) => {
    const mock = await mockApi(page);
    await page.goto(`/automation/${RULE_A}`);
    await expect(pageHeading(page, 'Rule: Coffee')).toBeVisible();
    await page.getByRole('textbox', { name: /^Name/ }).fill('Coffee beans');
    await page.getByRole('button', { name: 'Save changes', exact: true }).click();
    await expect(
      page.getByText(
        'This rule changed somewhere else, so we reloaded it. Your last change was not saved.',
      ),
    ).toBeVisible();
    await expect(page.getByRole('textbox', { name: /^Name/ })).toHaveValue('Coffee and tea');
    expect(mock.patches[0]).toMatchObject({ version: 2, name: 'Coffee beans' });
  });

  test('a range over the cap asks to narrow it', async ({ page }) => {
    await mockApi(page);
    await page.goto(`/automation/${RULE_A}`);
    await expect(pageHeading(page, 'Rule: Coffee')).toBeVisible();
    const apply = page.getByRole('region', { name: 'Apply to past transactions', exact: true });
    await apply.getByRole('button', { name: 'Preview this range', exact: true }).click();
    await expect(
      apply.getByText(
        'This range has 61,234 transactions; a run covers at most 50,000. Narrow the range.',
      ),
    ).toBeVisible();
    await expect(apply.getByRole('button', { name: /^Apply to/ })).toHaveCount(0);
  });
});
