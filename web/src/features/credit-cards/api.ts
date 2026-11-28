import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { invalidateFinance } from '@/shared/finance/keys';
import { cardKeys } from './keys';
import type {
  CardCycleComparison,
  CardDetail,
  CardEMIInput,
  CardFeeInput,
  CardManageInput,
  CardSettingsInput,
  CardsOverview,
  CardStatementEdit,
  CardStatementHistory,
  CardStatementInput,
  TransferInput,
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

/**
 * Credit Card Manager (WAVE3 §2). Everything here is the person's own
 * record from their statement: Montra never moves money and never stores a
 * card number. Creates carry an Idempotency-Key (a retry replays the first
 * result); changes carry the version the screen showed, so a change made
 * elsewhere answers 409 VERSION_CONFLICT instead of acting on a card the
 * person has not seen.
 */
export const cardsApi = {
  overview: (signal?: AbortSignal): Promise<CardsOverview> =>
    apiData(api.GET('/cards', signalOption(signal))),
  /** Starts managing a credit-card account (a managed one is returned as it is). */
  manage: (body: CardManageInput, key: string): Promise<CardDetail> =>
    apiData(api.POST('/cards', { params: { header: idempotent(key) }, body })),
  get: (id: string, signal?: AbortSignal): Promise<CardDetail> =>
    apiData(api.GET('/cards/{id}', { ...path(id), ...signalOption(signal) })),
  update: (id: string, body: CardSettingsInput): Promise<CardDetail> =>
    apiData(api.PATCH('/cards/{id}', { ...path(id), body })),
  archive: (id: string, version: number): Promise<CardDetail> =>
    apiData(api.POST('/cards/{id}/archive', { ...path(id), body: { version } })),
  unarchive: (id: string, version: number): Promise<CardDetail> =>
    apiData(api.POST('/cards/{id}/unarchive', { ...path(id), body: { version } })),
  cycle: (id: string, statementDate: string, signal?: AbortSignal): Promise<CardCycleComparison> =>
    apiData(
      api.GET('/cards/{id}/cycles/{statement_date}', {
        params: { path: { id, statement_date: statementDate } },
        ...signalOption(signal),
      }),
    ),
  recordStatement: (id: string, body: CardStatementInput, key: string): Promise<CardDetail> =>
    apiData(
      api.POST('/cards/{id}/statements', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  editStatement: (id: string, statementId: string, body: CardStatementEdit): Promise<CardDetail> =>
    apiData(
      api.PATCH('/cards/{id}/statements/{statement_id}', {
        params: { path: { id, statement_id: statementId } },
        body,
      }),
    ),
  voidStatement: (id: string, statementId: string, version: number): Promise<CardDetail> =>
    apiData(
      api.POST('/cards/{id}/statements/{statement_id}/void', {
        params: { path: { id, statement_id: statementId } },
        body: { version },
      }),
    ),
  history: (id: string, statementId: string, signal?: AbortSignal): Promise<CardStatementHistory> =>
    apiData(
      api.GET('/cards/{id}/statements/{statement_id}/history', {
        params: { path: { id, statement_id: statementId } },
        ...signalOption(signal),
      }),
    ),
  recordFee: (id: string, body: CardFeeInput, key: string): Promise<CardDetail> =>
    apiData(
      api.POST('/cards/{id}/fees', { params: { path: { id }, header: idempotent(key) }, body }),
    ),
  removeFee: (id: string, feeId: string, version: number): Promise<CardDetail> =>
    apiData(
      api.DELETE('/cards/{id}/fees/{fee_id}', {
        params: { path: { id, fee_id: feeId }, query: { version } },
      }),
    ),
  createEmi: (id: string, body: CardEMIInput, key: string): Promise<CardDetail> =>
    apiData(
      api.POST('/cards/{id}/emis', { params: { path: { id }, header: idempotent(key) }, body }),
    ),
  /**
   * Records a card payment the person already made, as the existing
   * transfer from a bank account to the card. Montra moves no money.
   */
  recordPayment: (body: TransferInput, key: string) =>
    apiData(api.POST('/transactions/transfers', { params: { header: idempotent(key) }, body })),
};

/** After a card write: show the new card at once and refresh everything derived from it. */
export function afterCardWrite(queryClient: QueryClient, card: CardDetail): void {
  queryClient.setQueryData(cardKeys.detail(card.id), card);
  void invalidateFinance(queryClient);
}

export function useCardsOverview() {
  return useQuery({
    queryKey: cardKeys.overview(),
    queryFn: ({ signal }) => cardsApi.overview(signal),
  });
}

export function useCard(id: string) {
  return useQuery({
    queryKey: cardKeys.detail(id),
    queryFn: ({ signal }) => cardsApi.get(id, signal),
    enabled: Boolean(id),
  });
}

export function useCardCycle(id: string, statementDate: string, enabled = true) {
  return useQuery({
    queryKey: cardKeys.cycle(id, statementDate),
    queryFn: ({ signal }) => cardsApi.cycle(id, statementDate, signal),
    enabled: enabled && Boolean(id) && Boolean(statementDate),
  });
}

export function useStatementHistory(id: string, statementId: string | null) {
  return useQuery({
    queryKey: cardKeys.history(id, statementId ?? ''),
    queryFn: ({ signal }) => cardsApi.history(id, statementId ?? '', signal),
    enabled: Boolean(id) && Boolean(statementId),
  });
}
