import { http, HttpResponse } from 'msw';
import type {
  SplitwiseBatch,
  SplitwiseBatchSummary,
  SplitwiseMemberCheck,
} from '@/features/splitwise-import/types';
import { money } from './financeFixtures';
import { API, envelope } from './fixtures';
import {
  ME,
  MEERA,
  MONEY_GROUP,
  RAVI,
  makeMoneyGroup,
  serveMoneyGroup,
} from './groupMoneyFixtures';
import { server } from './msw/server';

/** Import from Splitwise test data (shapes from the OpenAPI contract). Asha (ME) owns the group. */
export { ME, MEERA, MONEY_GROUP, RAVI, makeMoneyGroup, serveMoneyGroup };
export const BATCH_ID = '5a5a5a5a-0000-4000-8000-000000000001';
export const BATCH_2 = '5a5a5a5a-0000-4000-8000-000000000002';

function check(
  name: string,
  imported: string,
  fileTotal: string,
  userId?: string,
): SplitwiseMemberCheck {
  const difference = (Number(imported) - Number(fileTotal)).toFixed(2);
  return {
    name,
    ...(userId ? { user_id: userId } : {}),
    imported: money(imported),
    file_total: money(fileTotal),
    difference: money(difference === '-0.00' ? '0.00' : difference),
    equal: imported === fileTotal,
  };
}

/** A fresh draft: Asha and Ravi suggested by exact name, "Meera" not matched yet. */
export function makeDraft(overrides: Partial<SplitwiseBatch> = {}): SplitwiseBatch {
  return {
    id: BATCH_ID,
    group_id: MONEY_GROUP,
    status: 'draft',
    file_name: 'flat-4b_2026.csv',
    parser_version: 'splitwise-csv/1',
    created_at: '2026-11-10T09:00:00Z',
    created_by: ME,
    members: [
      { name: 'Asha Rao', user_id: ME, suggested: true },
      { name: 'Meera', suggested: false },
      { name: 'Ravi Kumar', user_id: RAVI, suggested: true },
    ],
    unmapped: ['Meera'],
    rates: [],
    preview: {
      group_currency: 'INR',
      expenses: 2,
      net_expenses: 0,
      payments: 1,
      already_imported: 0,
      date_from: '2026-01-02',
      date_to: '2026-01-20',
      currencies: ['INR'],
      checks: [
        {
          currency: 'INR',
          equal: true,
          missing_total: false,
          members: [
            check('Asha Rao', '600.00', '600.00', ME),
            check('Meera', '-300.00', '-300.00'),
            check('Ravi Kumar', '-300.00', '-300.00', RAVI),
          ],
        },
      ],
      group_change: [
        { name: 'Asha Rao', user_id: ME, change: money('600.00') },
        { name: 'Meera', change: money('-300.00') },
        { name: 'Ravi Kumar', user_id: RAVI, change: money('-300.00') },
      ],
      skipped: [{ line: 5, description: 'Nothing owed', reason: 'zero_row' }],
      skipped_count: 1,
      balanced: true,
    },
    blockers: ['members_unmapped'],
    imported_count: 0,
    can_undo: false,
    version: 1,
    ...overrides,
  };
}

/** The same draft once "Meera" is Meera Rao: nothing blocks it. */
export function makeMappedDraft(overrides: Partial<SplitwiseBatch> = {}): SplitwiseBatch {
  const draft = makeDraft();
  return makeDraft({
    members: draft.members.map((member) =>
      member.name === 'Meera' ? { ...member, user_id: MEERA } : member,
    ),
    unmapped: [],
    blockers: [],
    version: 2,
    ...overrides,
  });
}

/** A draft whose rows don't add up to the Total balance row for Ravi. */
export function makeMismatchedDraft(): SplitwiseBatch {
  const draft = makeMappedDraft();
  return {
    ...draft,
    preview: {
      ...draft.preview,
      balanced: false,
      checks: [
        {
          currency: 'INR',
          equal: false,
          missing_total: false,
          members: [
            check('Asha Rao', '600.00', '600.00', ME),
            check('Meera', '-300.00', '-300.00', MEERA),
            check('Ravi Kumar', '-300.00', '-250.00', RAVI),
          ],
        },
      ],
    },
    blockers: ['totals_mismatch'],
  };
}

export function makeImported(overrides: Partial<SplitwiseBatch> = {}): SplitwiseBatch {
  return makeMappedDraft({
    status: 'imported',
    imported_count: 3,
    imported_at: '2026-11-10T09:05:00Z',
    imported_by: ME,
    can_undo: true,
    version: 3,
    ...overrides,
  });
}

export function makeSummary(overrides: Partial<SplitwiseBatchSummary> = {}): SplitwiseBatchSummary {
  return {
    id: BATCH_ID,
    status: 'imported',
    file_name: 'flat-4b_2026.csv',
    created_by: ME,
    created_at: '2026-11-10T09:00:00Z',
    expenses: 2,
    payments: 1,
    skipped: 1,
    imported_count: 3,
    imported_at: '2026-11-10T09:05:00Z',
    can_undo: true,
    version: 3,
    ...overrides,
  };
}

/** Serves the group, its history and one import (GET only). */
export function serveSplitwise({
  history = [],
  batch,
  group = makeMoneyGroup(),
}: {
  history?: SplitwiseBatchSummary[];
  batch?: SplitwiseBatch;
  group?: ReturnType<typeof makeMoneyGroup>;
} = {}) {
  serveMoneyGroup(group);
  const state = { batch };
  server.use(
    http.get(`${API}/groups/:id/splitwise-imports`, () => HttpResponse.json(envelope(history))),
    http.get(`${API}/groups/:id/splitwise-imports/:batchId`, () =>
      state.batch
        ? HttpResponse.json(envelope(state.batch))
        : HttpResponse.json(
            { error: { code: 'NOT_FOUND', message: 'Not found.', details: [], request_id: 'r' } },
            { status: 404 },
          ),
    ),
  );
  return state;
}
