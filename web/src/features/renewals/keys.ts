/** Renewals and Documents query keys. */
export const renewalKeys = {
  all: ['renewals'] as const,
  list: (show: string) => ['renewals', 'list', show] as const,
  document: (id: string) => ['renewals', 'document', id] as const,
};
