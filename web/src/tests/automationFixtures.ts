import type {
  AutomationHistoryEntry,
  AutomationPreview,
  AutomationPreviewItem,
  AutomationRule,
  AutomationRules,
  AutomationRun,
  AutomationSuggestion,
} from '@/features/automation/types';
import { ACCOUNT_CASH, CATEGORY_GROCERIES, TAG_HOME, money } from './financeFixtures';

export const RULE_COFFEE = 'aaaaaaaa-0000-4000-8000-000000000001';
export const RULE_RENT = 'aaaaaaaa-0000-4000-8000-000000000002';
export const RULE_SALARY = 'aaaaaaaa-0000-4000-8000-000000000003';
export const RUN_ID = 'bbbbbbbb-0000-4000-8000-000000000001';
export const SUGGESTION_ID = 'cccccccc-0000-4000-8000-000000000001';
export const APPLICATION_ID = 'dddddddd-0000-4000-8000-000000000001';
export const APPLICATION_ID_2 = 'dddddddd-0000-4000-8000-000000000002';
export const GROUP_FLAT = 'eeeeeeee-0000-4000-8000-000000000001';
export const TX_COFFEE = 'ffffffff-0000-4000-8000-000000000001';

export function makeRule(overrides: Partial<AutomationRule> = {}): AutomationRule {
  return {
    id: RULE_COFFEE,
    name: 'Coffee',
    enabled: true,
    position: 0,
    match_mode: 'all',
    conditions: [{ field: 'description', operator: 'contains', text: 'coffee' }],
    actions: [
      {
        kind: 'set_category',
        ref_id: CATEGORY_GROCERIES,
        ref_name: 'Groceries',
        tags: [],
        available: true,
      },
    ],
    sources: ['manual', 'import', 'receipt', 'recurring', 'integration'],
    run_on_edit: false,
    overwrite_manual: false,
    stats: { matches_30d: 3, last_matched_at: '2026-11-04T08:00:00Z' },
    version: 2,
    created_at: '2026-11-01T08:00:00Z',
    updated_at: '2026-11-01T08:00:00Z',
    ...overrides,
  };
}

export function makeRules(
  rules: AutomationRule[] = [
    makeRule(),
    makeRule({ id: RULE_RENT, name: 'Rent', position: 1, stats: { matches_30d: 0 } }),
    makeRule({ id: RULE_SALARY, name: 'Salary', position: 2, enabled: false }),
  ],
  overrides: Partial<AutomationRules> = {},
): AutomationRules {
  return { rules, max_rules: 100, unavailable_actions: [], ...overrides };
}

export function makePreviewItem(
  overrides: Partial<AutomationPreviewItem> = {},
): AutomationPreviewItem {
  return {
    transaction: {
      id: TX_COFFEE,
      type: 'expense',
      amount: money('250.00'),
      local_date: '2026-11-03',
      description: 'Blue Tokai coffee',
      account_id: ACCOUNT_CASH,
      account_name: 'Wallet',
    },
    changes: [
      {
        field: 'category',
        from: { id: 'old', name: 'Food' },
        to: { id: CATEGORY_GROCERIES, name: 'Groceries' },
      },
      {
        field: 'tag',
        tag_id: TAG_HOME,
        tag_name: 'Work',
        from: { present: false },
        to: { present: true },
      },
    ],
    effects: [],
    skipped: [{ action: 'set_merchant', reason: 'manual_value' }],
    ...overrides,
  };
}

export function makePreview(overrides: Partial<AutomationPreview> = {}): AutomationPreview {
  return {
    from: '2026-08-08',
    to: '2026-11-05',
    scanned: 120,
    matched: 1,
    changed: 1,
    changes: 2,
    proposals: 0,
    items: [makePreviewItem()],
    truncated: false,
    ...overrides,
  };
}

export function makeRun(overrides: Partial<AutomationRun> = {}): AutomationRun {
  return {
    id: RUN_ID,
    rule_id: RULE_COFFEE,
    rule_name: 'Coffee',
    rule_version: 2,
    from: '2026-08-08',
    to: '2026-11-05',
    status: 'running',
    total: 200,
    processed: 50,
    matched: 4,
    changed: 3,
    undo_status: 'none',
    undone: 0,
    undo_skipped: 0,
    created_at: '2026-11-05T06:00:00Z',
    started_at: '2026-11-05T06:00:01Z',
    version: 1,
    ...overrides,
  };
}

export function makeSuggestion(
  overrides: Partial<AutomationSuggestion> = {},
): AutomationSuggestion {
  return {
    id: SUGGESTION_ID,
    status: 'pending',
    transaction: {
      id: TX_COFFEE,
      type: 'expense',
      amount: money('900.00'),
      local_date: '2026-11-03',
      description: 'Dinner at Toit',
      account_id: ACCOUNT_CASH,
      account_name: 'Wallet',
    },
    group_id: GROUP_FLAT,
    group_name: 'Flatmates',
    group_currency: 'INR',
    member_count: 3,
    split: 'equal',
    converted: false,
    rule_id: RULE_COFFEE,
    rule_name: 'Dinners',
    created_at: '2026-11-03T20:00:00Z',
    version: 1,
    ...overrides,
  };
}

export function makeHistoryEntry(
  overrides: Partial<AutomationHistoryEntry> = {},
): AutomationHistoryEntry {
  return {
    application_id: APPLICATION_ID,
    rule_id: RULE_COFFEE,
    rule_name: 'Coffee',
    rule_version: 2,
    rule_deleted: false,
    trigger: 'created',
    changes: [
      {
        id: 1,
        field: 'category',
        from: { id: 'old', name: 'Food' },
        to: { id: CATEGORY_GROCERIES, name: 'Groceries' },
      },
    ],
    proposals: [],
    notified: false,
    stopped: false,
    undoable: true,
    created_at: '2026-11-03T08:00:00Z',
    ...overrides,
  };
}
