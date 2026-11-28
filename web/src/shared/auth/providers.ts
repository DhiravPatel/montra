import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';

export type Providers = components['schemas']['ProvidersDTO'];

export const providersQueryKey = ['auth', 'providers'] as const;

/** GET /auth/providers: which optional sign-in methods this deployment offers. */
export function fetchProviders(signal?: AbortSignal): Promise<Providers> {
  return apiData(api.GET('/auth/providers', signal ? { signal } : {}));
}

/** The optional sign-in methods (Google is hidden until known). */
export function useProviders() {
  return useQuery({
    queryKey: providersQueryKey,
    queryFn: ({ signal }) => fetchProviders(signal),
    staleTime: 5 * 60_000,
  });
}
