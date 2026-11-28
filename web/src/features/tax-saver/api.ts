import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { FileAccess } from '@/shared/files/preview';
import { financeKeys } from '@/shared/finance/keys';
import type { Transaction } from '@/shared/finance/types';
import { taxKeys } from './keys';
import type {
  DocumentFile,
  TaxCategory,
  TaxDocument,
  TaxDocumentList,
  TaxEntryDetail,
  TaxEntryInput,
  TaxEntryList,
  TaxEntryUpdate,
  TaxRentReceiptsInput,
  TaxSaverSettings,
  TaxSaverSettingsInput,
  TaxSaverSummary,
  TaxSource,
  TaxSourceDecision,
  TaxYearOverview,
  TaxYears,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function yearPath(year: number) {
  return { params: { path: { year } } };
}

function entryPath(id: string) {
  return { params: { path: { id } } };
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

/**
 * Tax Saver Tracker (WAVE3 §6). A tracker, not tax advice: nothing here
 * computes a tax, a regime or an HRA exemption. Every response for a year
 * carries its limits table (FY, Act, disclaimer and review status). Every
 * change carries the version the screen showed, so a change made elsewhere
 * answers 409 VERSION_CONFLICT instead of acting on what was not seen.
 */
export const taxApi = {
  years: (signal?: AbortSignal): Promise<TaxYears> =>
    apiData(api.GET('/tax-saver/years', signalOption(signal))),
  year: (year: number, signal?: AbortSignal): Promise<TaxYearOverview> =>
    apiData(api.GET('/tax-saver/years/{year}', { ...yearPath(year), ...signalOption(signal) })),
  updateYear: (
    year: number,
    body: { version: number; self_senior: boolean; parents_senior: boolean },
  ): Promise<TaxYearOverview> =>
    apiData(api.PATCH('/tax-saver/years/{year}', { ...yearPath(year), body })),
  lock: (year: number, version: number): Promise<TaxYearOverview> =>
    apiData(api.POST('/tax-saver/years/{year}/lock', { ...yearPath(year), body: { version } })),
  /** Drops the snapshot: the person confirmed it in a dialog first. */
  unlock: (year: number, version: number): Promise<TaxYearOverview> =>
    apiData(
      api.POST('/tax-saver/years/{year}/unlock', {
        ...yearPath(year),
        body: { version, confirm: true },
      }),
    ),
  decideSource: (
    year: number,
    source: Pick<TaxSource, 'kind' | 'id'>,
    body: TaxSourceDecision,
  ): Promise<TaxYearOverview> =>
    apiData(
      api.PUT('/tax-saver/years/{year}/sources/{kind}/{id}', {
        params: { path: { year, kind: source.kind, id: source.id } },
        body,
      }),
    ),
  entries: (
    year: number,
    category: TaxCategory | '',
    includeRemoved: boolean,
    signal?: AbortSignal,
  ): Promise<TaxEntryList> =>
    apiData(
      api.GET('/tax-saver/years/{year}/entries', {
        params: {
          path: { year },
          query: {
            ...(category ? { category } : {}),
            ...(includeRemoved ? { include_removed: true } : {}),
          },
        },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first result instead of adding the entry twice. */
  createEntry: (year: number, body: TaxEntryInput, key: string): Promise<TaxEntryDetail> =>
    apiData(
      api.POST('/tax-saver/years/{year}/entries', {
        params: { path: { year }, header: idempotent(key) },
        body,
      }),
    ),
  entry: (id: string, signal?: AbortSignal): Promise<TaxEntryDetail> =>
    apiData(api.GET('/tax-saver/entries/{id}', { ...entryPath(id), ...signalOption(signal) })),
  updateEntry: (id: string, body: TaxEntryUpdate): Promise<TaxEntryDetail> =>
    apiData(api.PATCH('/tax-saver/entries/{id}', { ...entryPath(id), body })),
  /** Removed entries are kept as history and stop counting. */
  removeEntry: (id: string, version: number): Promise<TaxEntryDetail> =>
    apiData(api.POST('/tax-saver/entries/{id}/remove', { ...entryPath(id), body: { version } })),
  attachProof: (id: string, version: number, fileId: string): Promise<TaxEntryDetail> =>
    apiData(
      api.POST('/tax-saver/entries/{id}/proofs', {
        ...entryPath(id),
        body: { version, file_id: fileId },
      }),
    ),
  detachProof: (id: string, version: number, fileId: string): Promise<TaxEntryDetail> =>
    apiData(
      api.DELETE('/tax-saver/entries/{id}/proofs/{file_id}', {
        params: { path: { id, file_id: fileId }, query: { version } },
      }),
    ),
  /** A retry with the same key replays the first result instead of making another PDF. */
  rentReceipts: (year: number, body: TaxRentReceiptsInput, key: string): Promise<TaxDocument> =>
    apiData(
      api.POST('/tax-saver/years/{year}/rent-receipts', {
        params: { path: { year }, header: idempotent(key) },
        body,
      }),
    ),
  proofPack: (year: number, includeProofs: boolean, key: string): Promise<TaxDocument> =>
    apiData(
      api.POST('/tax-saver/years/{year}/proof-pack', {
        params: { path: { year }, header: idempotent(key) },
        body: { include_proofs: includeProofs },
      }),
    ),
  documents: (year: number, signal?: AbortSignal): Promise<TaxDocumentList> =>
    apiData(
      api.GET('/tax-saver/years/{year}/documents', { ...yearPath(year), ...signalOption(signal) }),
    ),
  /** A fresh short-lived signed link (documents have no public link). */
  documentAccess: (id: string, file: DocumentFile): Promise<FileAccess> =>
    apiData(api.POST('/tax-saver/documents/{id}/access', { ...entryPath(id), body: { file } })),
  /** A fresh short-lived signed link to a proof file. */
  fileAccess: (fileId: string): Promise<FileAccess> =>
    apiData(api.GET('/files/{fileId}/access', { params: { path: { fileId } } })),
  settings: (signal?: AbortSignal): Promise<TaxSaverSettings> =>
    apiData(api.GET('/tax-saver/settings', signalOption(signal))),
  updateSettings: (body: TaxSaverSettingsInput): Promise<TaxSaverSettings> =>
    apiData(api.PUT('/tax-saver/settings', { body })),
  summary: (signal?: AbortSignal): Promise<TaxSaverSummary> =>
    apiData(api.GET('/tax-saver/summary', signalOption(signal))),
  /** The transaction an entry comes from (amount, date and description default from it). */
  transaction: (id: string, signal?: AbortSignal): Promise<Transaction> =>
    apiData(api.GET('/transactions/{id}', { ...entryPath(id), ...signalOption(signal) })),
};

/** After a year write: show the new overview at once and refresh what derives from it. */
export function afterYearWrite(queryClient: QueryClient, overview: TaxYearOverview): void {
  queryClient.setQueryData(taxKeys.year(overview.limits.start_year), overview);
  void queryClient.invalidateQueries({ queryKey: taxKeys.all });
}

/** After an entry write: show the new entry at once and refresh the year's totals and lists. */
export function afterEntryWrite(queryClient: QueryClient, entry: TaxEntryDetail): void {
  queryClient.setQueryData(taxKeys.entry(entry.id), entry);
  void queryClient.invalidateQueries({ queryKey: taxKeys.all });
}

export function useTaxYears() {
  return useQuery({
    queryKey: taxKeys.years(),
    queryFn: ({ signal }) => taxApi.years(signal),
  });
}

export function useTaxYear(year: number | null) {
  return useQuery({
    queryKey: taxKeys.year(year ?? 0),
    queryFn: ({ signal }) => taxApi.year(year ?? 0, signal),
    enabled: year !== null,
  });
}

export function useTaxEntries(year: number, category: TaxCategory | '', includeRemoved: boolean) {
  return useQuery({
    queryKey: taxKeys.entries(year, category, includeRemoved),
    queryFn: ({ signal }) => taxApi.entries(year, category, includeRemoved, signal),
  });
}

export function useTaxEntry(id: string) {
  return useQuery({
    queryKey: taxKeys.entry(id),
    queryFn: ({ signal }) => taxApi.entry(id, signal),
    enabled: Boolean(id),
  });
}

export function useTaxDocuments(year: number | null) {
  return useQuery({
    queryKey: taxKeys.documents(year ?? 0),
    queryFn: ({ signal }) => taxApi.documents(year ?? 0, signal),
    enabled: year !== null,
  });
}

export function useTaxSettings() {
  return useQuery({
    queryKey: taxKeys.settings(),
    queryFn: ({ signal }) => taxApi.settings(signal),
  });
}

export function useTaxTransaction(id: string) {
  return useQuery({
    queryKey: financeKeys.transaction(id),
    queryFn: ({ signal }) => taxApi.transaction(id, signal),
    enabled: Boolean(id),
  });
}
