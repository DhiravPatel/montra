import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { healthKeys } from './keys';
import type {
  HealthCheck,
  HealthCheckSummary,
  HealthMeasureHistory,
  HealthSettings,
  HealthSettingsInput,
  HealthSnapshot,
  HealthSnapshotListItem,
  MeasureKey,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

/**
 * Money Health Check (WAVE4 §5). Every figure and band is the server's:
 * nothing is added up or judged here. Saving a snapshot carries an
 * Idempotency-Key; saving settings carries the version the screen showed
 * (409 VERSION_CONFLICT → reload).
 */
export const healthApi = {
  get: (signal?: AbortSignal): Promise<HealthCheck> =>
    apiData(api.GET('/health-check', signalOption(signal))),
  summary: (signal?: AbortSignal): Promise<HealthCheckSummary> =>
    apiData(api.GET('/health-check/summary', signalOption(signal))),
  history: (key: MeasureKey, signal?: AbortSignal): Promise<HealthMeasureHistory> =>
    apiData(
      api.GET('/health-check/measures/{key}/history', {
        params: { path: { key } },
        ...signalOption(signal),
      }),
    ),
  snapshots: (signal?: AbortSignal): Promise<HealthSnapshotListItem[]> =>
    apiData(api.GET('/health-check/snapshots', signalOption(signal))),
  saveSnapshot: (key: string): Promise<HealthSnapshot> =>
    apiData(
      api.POST('/health-check/snapshots', { params: { header: { 'Idempotency-Key': key } } }),
    ),
  settings: (signal?: AbortSignal): Promise<HealthSettings> =>
    apiData(api.GET('/health-check/settings', signalOption(signal))),
  saveSettings: (body: HealthSettingsInput): Promise<HealthSettings> =>
    apiData(api.PUT('/health-check/settings', { body })),
};

export function useHealthCheck() {
  return useQuery({
    queryKey: healthKeys.check(),
    queryFn: ({ signal }) => healthApi.get(signal),
  });
}

export function useHealthSummary() {
  return useQuery({
    queryKey: healthKeys.summary(),
    queryFn: ({ signal }) => healthApi.summary(signal),
  });
}

export function useHealthHistory(key: MeasureKey) {
  return useQuery({
    queryKey: healthKeys.history(key),
    queryFn: ({ signal }) => healthApi.history(key, signal),
  });
}

export function useHealthSnapshots() {
  return useQuery({
    queryKey: healthKeys.snapshots(),
    queryFn: ({ signal }) => healthApi.snapshots(signal),
  });
}

export function useHealthSettings() {
  return useQuery({
    queryKey: healthKeys.settings(),
    queryFn: ({ signal }) => healthApi.settings(signal),
  });
}
