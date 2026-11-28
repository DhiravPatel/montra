import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { FileAccess } from '@/shared/files/preview';
import { insuranceKeys } from './keys';
import type { components } from '@/shared/api/schema';
import type {
  ClaimInput,
  ClaimPatch,
  CoverTargetInput,
  EndInput,
  InsuranceSettings,
  InsuranceSettingsInput,
  InsuranceSummary,
  Overview,
  Policy,
  PolicyDetail,
  PolicyInput,
  PolicyPatch,
  PremiumCandidate,
  PremiumPayInput,
  RenewInput,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

/** A Things I Own item offered as a motor policy's vehicle (only its id and name are shown). */
export type VehicleOption = components['schemas']['OwnedItem'];

export type PolicyListStatus = 'open' | 'ended' | 'all';

/**
 * Insurance Tracker (WAVE4 §2). Creates carry an Idempotency-Key so a
 * retry never adds a policy, a premium payment, a renewal or a claim twice;
 * edits and lifecycle actions carry the version the screen showed (409
 * VERSION_CONFLICT → reload). Statuses, due dates, cover totals and yearly
 * premiums come from the server exactly: nothing is computed here.
 */
export const insuranceApi = {
  overview: (signal?: AbortSignal): Promise<Overview> =>
    apiData(api.GET('/insurance/overview', signalOption(signal))),
  summary: (signal?: AbortSignal): Promise<InsuranceSummary> =>
    apiData(api.GET('/insurance/summary', signalOption(signal))),
  setTarget: (body: CoverTargetInput): Promise<Overview> =>
    apiData(api.PUT('/insurance/cover-targets', { body })),
  list: (status: PolicyListStatus, signal?: AbortSignal): Promise<Policy[]> =>
    apiData(
      api.GET('/insurance/policies', { params: { query: { status } }, ...signalOption(signal) }),
    ),
  create: (body: PolicyInput, key: string): Promise<PolicyDetail> =>
    apiData(api.POST('/insurance/policies', { params: { header: idempotent(key) }, body })),
  get: (id: string, signal?: AbortSignal): Promise<PolicyDetail> =>
    apiData(api.GET('/insurance/policies/{id}', { ...path(id), ...signalOption(signal) })),
  update: (id: string, body: PolicyPatch): Promise<PolicyDetail> =>
    apiData(api.PATCH('/insurance/policies/{id}', { ...path(id), body })),
  remove: async (id: string, version: number): Promise<void> => {
    await apiData(
      api.DELETE('/insurance/policies/{id}', { params: { path: { id }, query: { version } } }),
    );
  },
  reinstate: (id: string, version: number): Promise<PolicyDetail> =>
    apiData(api.POST('/insurance/policies/{id}/reinstate', { ...path(id), body: { version } })),
  end: (id: string, body: EndInput): Promise<PolicyDetail> =>
    apiData(api.POST('/insurance/policies/{id}/end', { ...path(id), body })),
  reopen: (id: string, version: number): Promise<PolicyDetail> =>
    apiData(api.POST('/insurance/policies/{id}/reopen', { ...path(id), body: { version } })),
  renew: (id: string, body: RenewInput, key: string): Promise<PolicyDetail> =>
    apiData(
      api.POST('/insurance/policies/{id}/renew', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  pay: (id: string, body: PremiumPayInput, key: string): Promise<PolicyDetail> =>
    apiData(
      api.POST('/insurance/policies/{id}/premiums', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  removePayment: (id: string, paymentId: string): Promise<PolicyDetail> =>
    apiData(
      api.DELETE('/insurance/policies/{id}/premiums/{paymentId}', {
        params: { path: { id, paymentId } },
      }),
    ),
  candidates: (id: string, due: string, signal?: AbortSignal): Promise<PremiumCandidate[]> =>
    apiData(
      api.GET('/insurance/policies/{id}/premium-candidates', {
        params: { path: { id }, query: { due_on: due } },
        ...signalOption(signal),
      }),
    ),
  attachDocument: (id: string, fileId: string): Promise<PolicyDetail> =>
    apiData(
      api.POST('/insurance/policies/{id}/documents', { ...path(id), body: { file_id: fileId } }),
    ),
  detachDocument: (id: string, fileId: string): Promise<PolicyDetail> =>
    apiData(
      api.DELETE('/insurance/policies/{id}/documents/{fileId}', {
        params: { path: { id, fileId } },
      }),
    ),
  addClaim: (id: string, body: ClaimInput, key: string): Promise<PolicyDetail> =>
    apiData(
      api.POST('/insurance/policies/{id}/claims', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  updateClaim: (claimId: string, body: ClaimPatch): Promise<PolicyDetail> =>
    apiData(api.PATCH('/insurance/claims/{claimId}', { params: { path: { claimId } }, body })),
  deleteClaim: (claimId: string, version: number): Promise<PolicyDetail> =>
    apiData(
      api.DELETE('/insurance/claims/{claimId}', {
        params: { path: { claimId }, query: { version } },
      }),
    ),
  attachClaimDocument: (claimId: string, fileId: string): Promise<PolicyDetail> =>
    apiData(
      api.POST('/insurance/claims/{claimId}/documents', {
        params: { path: { claimId } },
        body: { file_id: fileId },
      }),
    ),
  detachClaimDocument: (claimId: string, fileId: string): Promise<PolicyDetail> =>
    apiData(
      api.DELETE('/insurance/claims/{claimId}/documents/{fileId}', {
        params: { path: { claimId, fileId } },
      }),
    ),
  settings: (signal?: AbortSignal): Promise<InsuranceSettings> =>
    apiData(api.GET('/insurance/settings', signalOption(signal))),
  saveSettings: (body: InsuranceSettingsInput): Promise<InsuranceSettings> =>
    apiData(api.PUT('/insurance/settings', { body })),
  /** Things I Own items in their life (a motor policy's vehicle picker), at most 200. */
  vehicles: (signal?: AbortSignal): Promise<VehicleOption[]> =>
    apiData(
      api.GET('/owned-items', {
        params: { query: { filter: 'active', limit: 200 } },
        ...signalOption(signal),
      }),
    ),
  fileAccess: (fileId: string): Promise<FileAccess> =>
    apiData(api.GET('/files/{fileId}/access', { params: { path: { fileId } } })),
};

export function useInsuranceOverview() {
  return useQuery({
    queryKey: insuranceKeys.overview(),
    queryFn: ({ signal }) => insuranceApi.overview(signal),
  });
}

export function useInsuranceSummary() {
  return useQuery({
    queryKey: insuranceKeys.summary(),
    queryFn: ({ signal }) => insuranceApi.summary(signal),
  });
}

export function usePolicies(status: PolicyListStatus) {
  return useQuery({
    queryKey: insuranceKeys.list(status),
    queryFn: ({ signal }) => insuranceApi.list(status, signal),
  });
}

export function usePolicy(id: string) {
  return useQuery({
    queryKey: insuranceKeys.policy(id),
    queryFn: ({ signal }) => insuranceApi.get(id, signal),
  });
}

export function usePremiumCandidates(id: string, due: string, enabled: boolean) {
  return useQuery({
    queryKey: insuranceKeys.candidates(id, due),
    queryFn: ({ signal }) => insuranceApi.candidates(id, due, signal),
    enabled,
  });
}

export function useInsuranceSettings() {
  return useQuery({
    queryKey: insuranceKeys.settings(),
    queryFn: ({ signal }) => insuranceApi.settings(signal),
  });
}

export function useVehicles(enabled: boolean) {
  return useQuery({
    queryKey: [...insuranceKeys.all, 'vehicles'] as const,
    queryFn: ({ signal }) => insuranceApi.vehicles(signal),
    enabled,
  });
}
