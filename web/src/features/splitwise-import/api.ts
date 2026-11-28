import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { splitwiseKeys } from './keys';
import type {
  GroupDetail,
  SplitwiseAction,
  SplitwiseBatch,
  SplitwiseBatchSummary,
  SplitwiseUpdate,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function batchPath(id: string, batchId: string) {
  return { params: { path: { id, batchId } } };
}

/**
 * Import from Splitwise (WAVE3_FEATURES §7). A group admin reads a Splitwise
 * group export into a draft, maps every Splitwise name to a member, enters a
 * rate per foreign currency and confirms: every row is imported in one
 * transaction, or nothing is. The server rebuilds every balance and checks
 * it against the file's Total balance row; the screen only shows its
 * answers. Every change carries the version the screen showed (409
 * VERSION_CONFLICT on a stale one). Non-members get 404; members who are not
 * admins may read the history and get 403 for changes.
 */
export const splitwiseApi = {
  /** The group itself (members, role, currency, status). */
  group: (groupId: string, signal?: AbortSignal): Promise<GroupDetail> =>
    apiData(
      api.GET('/groups/{id}', { params: { path: { id: groupId } }, ...signalOption(signal) }),
    ),
  list: (groupId: string, signal?: AbortSignal): Promise<SplitwiseBatchSummary[]> =>
    apiData(
      api.GET('/groups/{id}/splitwise-imports', {
        params: { path: { id: groupId } },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first draft instead of reading the file twice. */
  create: (groupId: string, fileId: string, key: string): Promise<SplitwiseBatch> =>
    apiData(
      api.POST('/groups/{id}/splitwise-imports', {
        params: { path: { id: groupId }, header: { 'Idempotency-Key': key } },
        body: { file_id: fileId },
      }),
    ),
  get: (groupId: string, batchId: string, signal?: AbortSignal): Promise<SplitwiseBatch> =>
    apiData(
      api.GET('/groups/{id}/splitwise-imports/{batchId}', {
        ...batchPath(groupId, batchId),
        ...signalOption(signal),
      }),
    ),
  update: (groupId: string, batchId: string, body: SplitwiseUpdate): Promise<SplitwiseBatch> =>
    apiData(
      api.PATCH('/groups/{id}/splitwise-imports/{batchId}', {
        ...batchPath(groupId, batchId),
        body,
      }),
    ),
  act: (
    groupId: string,
    batchId: string,
    action: SplitwiseAction,
    version: number,
  ): Promise<SplitwiseBatch> => {
    const options = { ...batchPath(groupId, batchId), body: { version } };
    switch (action) {
      case 'confirm':
        return apiData(api.POST('/groups/{id}/splitwise-imports/{batchId}/confirm', options));
      case 'undo':
        return apiData(api.POST('/groups/{id}/splitwise-imports/{batchId}/undo', options));
      case 'discard':
        return apiData(api.POST('/groups/{id}/splitwise-imports/{batchId}/discard', options));
    }
  },
};

export function useImportGroup(groupId: string) {
  return useQuery({
    queryKey: splitwiseKeys.group(groupId),
    queryFn: ({ signal }) => splitwiseApi.group(groupId, signal),
    enabled: Boolean(groupId),
  });
}

export function useSplitwiseImports(groupId: string) {
  return useQuery({
    queryKey: splitwiseKeys.list(groupId),
    queryFn: ({ signal }) => splitwiseApi.list(groupId, signal),
    enabled: Boolean(groupId),
  });
}

export function useSplitwiseImport(groupId: string, batchId: string) {
  return useQuery({
    queryKey: splitwiseKeys.batch(groupId, batchId),
    queryFn: ({ signal }) => splitwiseApi.get(groupId, batchId, signal),
    enabled: Boolean(groupId) && Boolean(batchId),
  });
}
