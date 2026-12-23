/** Household Help and Daily Hisaab query keys. */
export const hisaabKeys = {
  all: ['hisaab'] as const,
  list: (show: string) => ['hisaab', 'list', show] as const,
  item: (id: string) => ['hisaab', 'item', id] as const,
  month: (id: string, month: string) => ['hisaab', 'month', id, month] as const,
  candidates: (id: string, on: string, amount: string) =>
    ['hisaab', 'candidates', id, on, amount] as const,
};
