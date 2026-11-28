import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { FILE_ID, uploadHandlers } from '@/tests/importsFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  BATCH_ID,
  MEERA,
  MONEY_GROUP,
  makeDraft,
  makeImported,
  makeMappedDraft,
  makeMismatchedDraft,
  makeMoneyGroup,
  makeSummary,
  serveSplitwise,
} from '@/tests/splitwiseFixtures';

const PATH = `/groups/${MONEY_GROUP}/splitwise-import`;
const BATCH_PATH = `${PATH}?batch=${BATCH_ID}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function csv(name = 'export.csv') {
  return new File(
    [
      'Date,Description,Category,Cost,Currency,Asha Rao,Meera\n2026-01-02,Rent,General,600,INR,300,-300\n2026-01-31,Total balance, , ,INR,300,-300\n',
    ],
    name,
    { type: 'text/csv' },
  );
}

describe('SplitwiseImportPage — history', () => {
  it('lists imports with counts and undoes one with its version', async () => {
    serveSplitwise({
      history: [
        makeSummary(),
        makeSummary({
          id: 'aaaaaaaa-0000-4000-8000-000000000009',
          file_name: 'older.csv',
          can_undo: false,
          undo_blocked: 'commented',
          version: 4,
        }),
      ],
    });
    let body: unknown = null;
    server.use(
      http.post(`${API}/groups/:id/splitwise-imports/:batchId/undo`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(
          envelope(makeImported({ status: 'undone', can_undo: false, version: 4 })),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Import from Splitwise');
    const list = await screen.findByRole('list', { name: 'Import history' });
    expect(within(list).getByText('flat-4b_2026.csv')).toBeInTheDocument();
    expect(
      within(list).getAllByText('Expenses: 2 · Payments: 1 · Skipped rows: 1')[0],
    ).toBeInTheDocument();
    expect(
      within(list).getByText('Undo isn’t available: a member commented on an imported record.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New import' })).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Undo the import of flat-4b_2026.csv' }));
    const dialog = await screen.findByRole('dialog', { name: 'Undo this import?' });
    await user.click(within(dialog).getByRole('button', { name: 'Undo import' }));
    await waitFor(() => {
      expect(body).toEqual({ version: 3 });
    });
    expect((await screen.findAllByText('Import undone (3 records)')).length).toBeGreaterThan(0);
  });

  it('explains when the undo is refused because a member changed a record', async () => {
    serveSplitwise({ history: [makeSummary()] });
    server.use(
      http.post(`${API}/groups/:id/splitwise-imports/:batchId/undo`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [
              {
                message: 'changed',
                code: 'splitwise_import_changed',
                params: { reason: 'disputed' },
              },
            ],
          }),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'Undo the import of flat-4b_2026.csv' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Undo this import?' });
    await user.click(within(dialog).getByRole('button', { name: 'Undo import' }));
    expect(
      await within(dialog).findByText(
        'This import can no longer be undone: a member disputed an imported record. Edit or delete those records one by one instead.',
      ),
    ).toBeInTheDocument();
  });

  it('shows members the history read-only, and the empty state', async () => {
    serveSplitwise({ group: makeMoneyGroup({ my_role: 'member' }) });
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('No imports yet')).toBeInTheDocument();
    expect(
      screen.getByText('When a group admin imports from Splitwise, it shows here.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New import' })).not.toBeInTheDocument();
  });

  it('answers permission denied when the history is forbidden', async () => {
    serveSplitwise();
    server.use(
      http.get(`${API}/groups/:id/splitwise-imports`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByRole('heading', { name: /permission|access/i })).toBeInTheDocument();
  });
});

describe('SplitwiseImportPage — upload', () => {
  it('uploads the export, waits for the malware check and opens the draft', async () => {
    serveSplitwise({ batch: makeDraft() });
    let key: string | null = null;
    let body: unknown = null;
    let calls = 0;
    server.use(
      ...uploadHandlers(),
      http.post(`${API}/groups/:id/splitwise-imports`, async ({ request }) => {
        calls += 1;
        key = request.headers.get('Idempotency-Key');
        body = await request.json();
        if (calls === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'CONFLICT',
              details: [{ message: 'pending', code: 'file_scan_pending' }],
            }),
            { status: 409, headers: { 'Retry-After': '30' } },
          );
        }
        return HttpResponse.json(envelope(makeDraft()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`${PATH}?new=1`, { user: signedIn() });
    await screen.findByRole('heading', { name: 'Upload the Splitwise export' });
    await user.upload(screen.getByLabelText('Splitwise export (CSV)'), csv());
    await user.click(screen.getByRole('button', { name: 'Upload and read' }));
    expect(await screen.findByText('Still checking the file')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Check again' }));
    await waitFor(() => {
      expect(router.state.location.search).toBe(`?batch=${BATCH_ID}`);
    });
    expect(calls).toBe(2);
    expect(key).toMatch(/^web-/);
    expect(body).toEqual({ file_id: FILE_ID });
    expect(
      await screen.findByRole('heading', { name: 'Match each Splitwise name to a member' }),
    ).toBeInTheDocument();
  });

  it('localizes a file that is not a Splitwise export', async () => {
    serveSplitwise();
    server.use(
      ...uploadHandlers(),
      http.post(`${API}/groups/:id/splitwise-imports`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              { message: 'x', code: 'splitwise_file_invalid', params: { reason: 'no_total_row' } },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`${PATH}?new=1`, { user: signedIn() });
    await user.upload(await screen.findByLabelText('Splitwise export (CSV)'), csv());
    await user.click(screen.getByRole('button', { name: 'Upload and read' }));
    expect(
      await screen.findByText(
        'The file has no “Total balance” row. Export the whole group from Splitwise (Export as spreadsheet).',
      ),
    ).toBeInTheDocument();
  });

  it('refuses other file types before sending anything', async () => {
    serveSplitwise();
    const user = userEvent.setup({ applyAccept: false });
    renderRoute(`${PATH}?new=1`, { user: signedIn() });
    await user.upload(
      await screen.findByLabelText('Splitwise export (CSV)'),
      new File(['x'], 'export.xlsx', { type: 'application/vnd.ms-excel' }),
    );
    await user.click(screen.getByRole('button', { name: 'Upload and read' }));
    expect(
      await screen.findByText('Choose a .csv file exported from Splitwise.'),
    ).toBeInTheDocument();
  });
});

describe('SplitwiseImportPage — wizard', () => {
  it('maps an unmatched name, previews matching totals and imports', async () => {
    const state = serveSplitwise({ batch: makeDraft() });
    let patch: unknown = null;
    let confirm: unknown = null;
    server.use(
      http.patch(`${API}/groups/:id/splitwise-imports/:batchId`, async ({ request }) => {
        patch = await request.json();
        state.batch = makeMappedDraft();
        return HttpResponse.json(envelope(state.batch));
      }),
      http.post(`${API}/groups/:id/splitwise-imports/:batchId/confirm`, async ({ request }) => {
        confirm = await request.json();
        state.batch = makeImported();
        return HttpResponse.json(envelope(state.batch));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(BATCH_PATH, { user: signedIn() });
    await screen.findByRole('heading', { name: 'Match each Splitwise name to a member' });
    // Exact display-name matches are pre-selected and marked.
    expect(screen.getByLabelText('Group member for “Asha Rao”')).toHaveValue(
      makeDraft().members[0]?.user_id,
    );
    expect(screen.getAllByText('Suggested')).toHaveLength(2);
    expect(screen.getByText('1 name isn’t matched yet')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Invite people to the group' })).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.selectOptions(screen.getByLabelText('Group member for “Meera”'), MEERA);
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));
    await screen.findByRole('heading', { name: 'What will be imported' });
    expect(patch).toEqual({ members: { Meera: MEERA }, version: 1 });

    expect(screen.getByText('Every balance matches the file')).toBeInTheDocument();
    const table = screen.getByRole('table', { name: 'Balances in INR' });
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((cell) => cell.textContent),
    ).toEqual([
      'Splitwise name',
      'Rebuilt from rows',
      'File’s Total balance',
      'Difference',
      'Result',
    ]);
    expect(within(table).getAllByText('Matches')).toHaveLength(3);
    expect(screen.getByRole('table', { name: 'Skipped rows' })).toHaveTextContent(
      'Every amount is zero',
    );
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Import 3 records' }));
    expect(await screen.findByRole('heading', { name: 'Imported 3 records' })).toBeInTheDocument();
    expect(confirm).toEqual({ version: 2 });
    expect(screen.getByRole('link', { name: 'See balances' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/balances`,
    );
    expect(screen.getByRole('button', { name: 'Undo import' })).toBeInTheDocument();
  });

  it('blocks confirming while the totals don’t match the file', async () => {
    serveSplitwise({ batch: makeMismatchedDraft() });
    const user = userEvent.setup();
    const { container } = renderRoute(BATCH_PATH, { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Save and continue' }));
    await screen.findByRole('heading', { name: 'What will be imported' });
    expect(screen.getByText('Some balances don’t match the file')).toBeInTheDocument();
    const table = screen.getByRole('table', { name: 'Balances in INR' });
    const ravi = within(table).getByRole('row', { name: /Ravi Kumar/ });
    expect(ravi).toHaveTextContent('Doesn’t match');
    expect(ravi).toHaveTextContent('-₹50.00');
    expect(
      screen.getByText('The balances don’t match the file’s Total balance row.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Import 3 records' })).toBeDisabled();
    await expectNoAxeViolations(container);
  });

  it('reloads the draft after a version conflict', async () => {
    const state = serveSplitwise({ batch: makeDraft() });
    server.use(
      http.patch(`${API}/groups/:id/splitwise-imports/:batchId`, () => {
        state.batch = makeMappedDraft({ version: 5 });
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(BATCH_PATH, { user: signedIn() });
    await user.selectOptions(await screen.findByLabelText('Group member for “Meera”'), MEERA);
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));
    expect(await screen.findByText('We loaded the latest version')).toBeInTheDocument();
    // The form now shows what the server has (Meera matched by someone else).
    await waitFor(() => {
      expect(screen.getByLabelText('Group member for “Meera”')).toHaveValue(MEERA);
    });
    expect(screen.queryByText('1 name isn’t matched yet')).not.toBeInTheDocument();
  });

  it('asks for a rate per foreign currency and discloses how it is kept', async () => {
    const withRates = makeMappedDraft({
      rates: [{ currency: 'USD' }],
      blockers: ['rate_required'],
    });
    const state = serveSplitwise({ batch: withRates });
    let patch: unknown = null;
    server.use(
      http.patch(`${API}/groups/:id/splitwise-imports/:batchId`, async ({ request }) => {
        patch = await request.json();
        state.batch = makeMappedDraft({ rates: [{ currency: 'USD', rate: '83.5' }], version: 3 });
        return HttpResponse.json(envelope(state.batch));
      }),
    );
    const user = userEvent.setup();
    renderRoute(BATCH_PATH, { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Save and continue' }));
    await screen.findByRole('heading', { name: 'Exchange rates' });
    expect(screen.getByText(/shows the rate you enter here/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));
    expect(await screen.findByText('Enter a rate.')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Rate: 1 USD in INR'), '83.5');
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));
    await screen.findByRole('heading', { name: 'What will be imported' });
    expect(patch).toEqual({ rates: { USD: '83.5' }, version: 2 });
  });

  it('discards a draft and returns to the history', async () => {
    serveSplitwise({ batch: makeDraft() });
    let discarded = false;
    server.use(
      http.post(`${API}/groups/:id/splitwise-imports/:batchId/discard`, () => {
        discarded = true;
        return HttpResponse.json(envelope(makeDraft({ status: 'discarded' })));
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(BATCH_PATH, { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Discard draft' }));
    const dialog = await screen.findByRole('dialog', { name: 'Discard this draft?' });
    await user.click(within(dialog).getByRole('button', { name: 'Discard draft' }));
    await waitFor(() => {
      expect(router.state.location.search).toBe('');
    });
    expect(discarded).toBe(true);
  });

  it('shows a missing import as not found', async () => {
    serveSplitwise();
    renderRoute(BATCH_PATH, { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Import not found' })).toBeInTheDocument();
  });
});
