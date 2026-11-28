/**
 * Automation query keys. They start with `finance`: rule stats, previews,
 * runs and transaction histories all change when transactions change, so
 * any finance write refreshes them too.
 */
export const automationKeys = {
  all: ['finance', 'automation'] as const,
  rules: () => ['finance', 'automation', 'rules'] as const,
  rule: (id: string) => ['finance', 'automation', 'rule', id] as const,
  preview: (input: string) => ['finance', 'automation', 'preview', input] as const,
  runs: () => ['finance', 'automation', 'runs'] as const,
  run: (id: string) => ['finance', 'automation', 'run', id] as const,
  suggestions: (filter: string) => ['finance', 'automation', 'suggestions', filter] as const,
  history: (transactionId: string) => ['finance', 'automation', 'history', transactionId] as const,
  /** Pickers that do not change with automation writes. */
  drawers: () => ['finance', 'automation', 'pickers', 'drawers'] as const,
  groups: () => ['finance', 'automation', 'pickers', 'groups'] as const,
};
