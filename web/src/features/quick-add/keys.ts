/**
 * Quick Add query keys. They start with `finance`: a template's state
 * ("needs fixing") depends on accounts, categories, payment methods and tags,
 * and suggestions on transactions, so any finance write refreshes them.
 */
export const quickAddKeys = {
  all: ['finance', 'quick-add'] as const,
  favourites: () => ['finance', 'quick-add', 'favourites'] as const,
  templates: (sort: string) => ['finance', 'quick-add', 'templates', sort] as const,
  template: (id: string) => ['finance', 'quick-add', 'template', id] as const,
};
