/**
 * Tax Saver query keys. They start with `finance` so any finance write (a
 * loan, a holding, a transaction) refreshes the Tax Saver too: pulled
 * amounts come from Loans and Investments and entries can come from
 * transactions.
 */
export const taxKeys = {
  all: ['finance', 'tax-saver'] as const,
  years: () => ['finance', 'tax-saver', 'years'] as const,
  year: (year: number) => ['finance', 'tax-saver', 'year', year] as const,
  entries: (year: number, category: string, includeRemoved: boolean) =>
    ['finance', 'tax-saver', 'entries', year, { category, includeRemoved }] as const,
  entry: (id: string) => ['finance', 'tax-saver', 'entry', id] as const,
  documents: (year: number) => ['finance', 'tax-saver', 'documents', year] as const,
  settings: () => ['finance', 'tax-saver', 'settings'] as const,
  /** Same key as the dashboard widget's (widget key `tax_saver`). */
  summary: () => ['finance', 'tax-saver', 'summary'] as const,
};
