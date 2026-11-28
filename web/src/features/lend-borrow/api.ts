import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { loadFilePreview } from '@/shared/files/preview';
import { invalidateFinance } from '@/shared/finance/keys';
import { lendBorrowKeys } from './keys';
import type {
  FriendProfile,
  GroupConversionInput,
  Iou,
  IouDetail,
  IouInput,
  IouPatch,
  IouProposalInput,
  IouRepaymentActionInput,
  IouRepaymentInput,
  IouTab,
  ItemLoan,
  ItemLoanCloseInput,
  ItemLoanInput,
  ItemLoanPatch,
  ItemLoanProposalInput,
  ItemLoanReturnInput,
  ItemTab,
  DeclinedTransferAction,
  LendBorrowPerson,
  LendBorrowSummary,
  LendingCandidate,
  LinkTarget,
  OwnedItemChoice,
  PersonQuery,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

function path(id: string) {
  return { params: { path: { id } } };
}

/** The request fields for where you record your side (account_id or transaction_id). */
export function linkBody(target: LinkTarget): { account_id?: string; transaction_id?: string } {
  switch (target.kind) {
    case 'account':
      return { account_id: target.accountId };
    case 'transaction':
      return { transaction_id: target.transactionId };
    case 'none':
      return {};
  }
}

function personQuery(person: PersonQuery) {
  return {
    ...(person.userId ? { person_user_id: person.userId } : {}),
    ...(person.name ? { person_name: person.name } : {}),
  };
}

/**
 * Lend & Borrow (spec §2): one-to-one IOUs for money and things. Montra
 * never moves money; everything here is recorded by the people involved.
 * Every change carries the version the screen showed, so a change made
 * elsewhere answers 409 VERSION_CONFLICT instead of acting on a record the
 * person has not seen. The server re-checks every action.
 */
export const lendBorrowApi = {
  summary: (signal?: AbortSignal): Promise<LendBorrowSummary> =>
    apiData(api.GET('/lend-borrow/summary', signalOption(signal))),
  ious: (tab: IouTab, person: PersonQuery, signal?: AbortSignal): Promise<Iou[]> =>
    apiData(
      api.GET('/lend-borrow/ious', {
        params: { query: { tab, ...personQuery(person) } },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first result instead of recording the loan twice. */
  createIou: (body: IouInput, key: string): Promise<IouDetail> =>
    apiData(api.POST('/lend-borrow/ious', { params: { header: idempotent(key) }, body })),
  iou: (id: string, signal?: AbortSignal): Promise<IouDetail> =>
    apiData(api.GET('/lend-borrow/ious/{id}', { ...path(id), ...signalOption(signal) })),
  updateIou: (id: string, body: IouPatch): Promise<IouDetail> =>
    apiData(api.PATCH('/lend-borrow/ious/{id}', { ...path(id), body })),
  send: (id: string, version: number): Promise<IouDetail> =>
    apiData(api.POST('/lend-borrow/ious/{id}/send', { ...path(id), body: { version } })),
  keepPrivate: (id: string, version: number): Promise<IouDetail> =>
    apiData(api.POST('/lend-borrow/ious/{id}/keep-private', { ...path(id), body: { version } })),
  confirm: (id: string, version: number, target: LinkTarget): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/confirm', {
        ...path(id),
        body: { version, ...linkBody(target) },
      }),
    ),
  /** The creator of a declined loan voids or keeps the lending transfer they recorded. */
  resolveDeclinedTransfer: (
    id: string,
    version: number,
    action: DeclinedTransferAction,
  ): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/declined-transfer', {
        ...path(id),
        body: { version, action },
      }),
    ),
  /** Your transactions of exactly this amount that could stand for your side (closest first). */
  linkCandidates: (
    id: string,
    repaymentId: string,
    signal?: AbortSignal,
  ): Promise<LendingCandidate[]> =>
    apiData(
      api.GET('/lend-borrow/ious/{id}/link-candidates', {
        params: { path: { id }, query: repaymentId ? { repayment_id: repaymentId } : {} },
        ...signalOption(signal),
      }),
    ),
  decline: (id: string, version: number, reason: string): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/decline', {
        ...path(id),
        body: { version, ...(reason ? { reason } : {}) },
      }),
    ),
  propose: (id: string, body: IouProposalInput): Promise<IouDetail> =>
    apiData(api.POST('/lend-borrow/ious/{id}/proposals', { ...path(id), body })),
  answerProposal: (
    id: string,
    proposalId: string,
    action: 'accept' | 'reject' | 'withdraw',
    version: number,
  ): Promise<IouDetail> => {
    const options = { params: { path: { id, proposalId } }, body: { version } };
    switch (action) {
      case 'accept':
        return apiData(api.POST('/lend-borrow/ious/{id}/proposals/{proposalId}/accept', options));
      case 'reject':
        return apiData(api.POST('/lend-borrow/ious/{id}/proposals/{proposalId}/reject', options));
      case 'withdraw':
        return apiData(api.POST('/lend-borrow/ious/{id}/proposals/{proposalId}/withdraw', options));
    }
  },
  /** A retry with the same key replays the first result instead of recording it twice. */
  recordRepayment: (id: string, body: IouRepaymentInput, key: string): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/repayments', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  answerRepayment: (
    id: string,
    repaymentId: string,
    action: 'confirm' | 'reject',
    body: IouRepaymentActionInput,
  ): Promise<IouDetail> => {
    const options = { params: { path: { id, repaymentId } }, body };
    return action === 'confirm'
      ? apiData(api.POST('/lend-borrow/ious/{id}/repayments/{repaymentId}/confirm', options))
      : apiData(api.POST('/lend-borrow/ious/{id}/repayments/{repaymentId}/reject', options));
  },
  linkRepaymentAccount: (id: string, repaymentId: string, target: LinkTarget): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/repayments/{repaymentId}/link-account', {
        params: { path: { id, repaymentId } },
        body: linkBody(target),
      }),
    ),
  linkAccount: (id: string, target: LinkTarget): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/link-account', {
        ...path(id),
        body: linkBody(target),
      }),
    ),
  /**
   * Without an amount, everything that remains today is forgiven. The
   * forgiven part is always a gift given in the loan's history;
   * recordAsGift also adds it to your Gift Register (spec §2.4 F).
   */
  forgive: (
    id: string,
    version: number,
    amount: string | null,
    recordAsGift: boolean,
  ): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/ious/{id}/forgive', {
        ...path(id),
        body: { version, record_as_gift: recordAsGift, ...(amount ? { amount } : {}) },
      }),
    ),
  remind: (id: string): Promise<IouDetail> =>
    apiData(api.POST('/lend-borrow/ious/{id}/reminders', path(id))),
  mute: (id: string, muted: boolean): Promise<IouDetail> =>
    apiData(api.PUT('/lend-borrow/ious/{id}/reminder-mute', { ...path(id), body: { muted } })),
  /** An empty body removes the note. */
  iouNote: (id: string, body: string): Promise<IouDetail> =>
    apiData(api.PUT('/lend-borrow/ious/{id}/note', { ...path(id), body: { body } })),
  /** A retry with the same key replays the first result. */
  convertGroupBalance: (body: GroupConversionInput, key: string): Promise<IouDetail> =>
    apiData(
      api.POST('/lend-borrow/group-conversions', { params: { header: idempotent(key) }, body }),
    ),
  person: (person: PersonQuery, signal?: AbortSignal): Promise<LendBorrowPerson> =>
    apiData(
      api.GET('/lend-borrow/person', {
        params: {
          query: {
            ...(person.userId ? { user_id: person.userId } : {}),
            ...(person.name ? { name: person.name } : {}),
          },
        },
        ...signalOption(signal),
      }),
    ),
  items: (tab: ItemTab, person: PersonQuery, signal?: AbortSignal): Promise<ItemLoan[]> =>
    apiData(
      api.GET('/lend-borrow/items', {
        params: { query: { tab, ...personQuery(person) } },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first result. */
  createItem: (body: ItemLoanInput, key: string): Promise<ItemLoan> =>
    apiData(api.POST('/lend-borrow/items', { params: { header: idempotent(key) }, body })),
  item: (id: string, signal?: AbortSignal): Promise<ItemLoan> =>
    apiData(api.GET('/lend-borrow/items/{id}', { ...path(id), ...signalOption(signal) })),
  updateItem: (id: string, body: ItemLoanPatch): Promise<ItemLoan> =>
    apiData(api.PATCH('/lend-borrow/items/{id}', { ...path(id), body })),
  acknowledge: (id: string, version: number, accept: boolean): Promise<ItemLoan> =>
    apiData(
      api.POST('/lend-borrow/items/{id}/acknowledge', { ...path(id), body: { version, accept } }),
    ),
  markReturned: (id: string, body: ItemLoanReturnInput): Promise<ItemLoan> =>
    apiData(api.POST('/lend-borrow/items/{id}/return', { ...path(id), body })),
  closeItem: (id: string, body: ItemLoanCloseInput): Promise<ItemLoan> =>
    apiData(api.POST('/lend-borrow/items/{id}/close', { ...path(id), body })),
  giveAway: (id: string, version: number, note: string): Promise<ItemLoan> =>
    apiData(
      api.POST('/lend-borrow/items/{id}/give-away', {
        ...path(id),
        body: { version, ...(note ? { note } : {}) },
      }),
    ),
  /** A change to a confirmed shared item loan; the other person accepts or rejects it. */
  proposeItemChange: (id: string, body: ItemLoanProposalInput): Promise<ItemLoan> =>
    apiData(api.POST('/lend-borrow/items/{id}/proposals', { ...path(id), body })),
  answerItemProposal: (
    id: string,
    proposalId: string,
    action: 'accept' | 'reject' | 'withdraw',
    version: number,
  ): Promise<ItemLoan> => {
    const options = { params: { path: { id, proposalId } }, body: { version } };
    switch (action) {
      case 'accept':
        return apiData(api.POST('/lend-borrow/items/{id}/proposals/{proposalId}/accept', options));
      case 'reject':
        return apiData(api.POST('/lend-borrow/items/{id}/proposals/{proposalId}/reject', options));
      case 'withdraw':
        return apiData(
          api.POST('/lend-borrow/items/{id}/proposals/{proposalId}/withdraw', options),
        );
    }
  },
  itemNote: (id: string, body: string): Promise<ItemLoan> =>
    apiData(api.PUT('/lend-borrow/items/{id}/note', { ...path(id), body: { body } })),
  /** Things I Own items that are owned now: lending one puts it in `lent` (spec §9). */
  ownedItems: (signal?: AbortSignal): Promise<OwnedItemChoice[]> =>
    apiData(
      api.GET('/owned-items', {
        params: { query: { status: 'owned', limit: 100 } },
        ...signalOption(signal),
      }),
    ),
  /** Your friends: the people a record can be shared with. */
  friends: (signal?: AbortSignal): Promise<FriendProfile[]> =>
    apiData(api.GET('/connections', signalOption(signal))),
};

/** After an IOU write: show the new record at once and refresh everything derived from it. */
export function afterIouWrite(queryClient: QueryClient, iou: IouDetail): void {
  queryClient.setQueryData(lendBorrowKeys.iou(iou.id), iou);
  void invalidateFinance(queryClient);
}

export function afterItemWrite(queryClient: QueryClient, item: ItemLoan): void {
  queryClient.setQueryData(lendBorrowKeys.item(item.id), item);
  void invalidateFinance(queryClient);
}

export function useLendBorrowSummary() {
  return useQuery({
    queryKey: lendBorrowKeys.summary(),
    queryFn: ({ signal }) => lendBorrowApi.summary(signal),
  });
}

export function useIous(tab: IouTab, person: PersonQuery = {}, enabled = true) {
  return useQuery({
    queryKey: lendBorrowKeys.ious(tab, person),
    queryFn: ({ signal }) => lendBorrowApi.ious(tab, person, signal),
    enabled,
  });
}

export function useIou(id: string) {
  return useQuery({
    queryKey: lendBorrowKeys.iou(id),
    queryFn: ({ signal }) => lendBorrowApi.iou(id, signal),
    enabled: Boolean(id),
  });
}

export function useItemLoans(tab: ItemTab, person: PersonQuery = {}, enabled = true) {
  return useQuery({
    queryKey: lendBorrowKeys.items(tab, person),
    queryFn: ({ signal }) => lendBorrowApi.items(tab, person, signal),
    enabled,
  });
}

export function useItemLoan(id: string) {
  return useQuery({
    queryKey: lendBorrowKeys.item(id),
    queryFn: ({ signal }) => lendBorrowApi.item(id, signal),
    enabled: Boolean(id),
  });
}

export function usePerson(person: PersonQuery) {
  return useQuery({
    queryKey: lendBorrowKeys.person(person),
    queryFn: ({ signal }) => lendBorrowApi.person(person, signal),
    enabled: Boolean(person.userId ?? person.name),
  });
}

/** Transactions that could be linked for the money given (no repayment) or one repayment. */
export function useLinkCandidates(iouId: string, repaymentId: string, enabled: boolean) {
  return useQuery({
    queryKey: lendBorrowKeys.linkCandidates(iouId, repaymentId),
    queryFn: ({ signal }) => lendBorrowApi.linkCandidates(iouId, repaymentId, signal),
    enabled: enabled && Boolean(iouId),
  });
}

export function useFriends(enabled = true) {
  return useQuery({
    queryKey: lendBorrowKeys.friends(),
    queryFn: ({ signal }) => lendBorrowApi.friends(signal),
    enabled,
    staleTime: 60_000,
  });
}

/** Things I Own items owned now, for the picker when lending a thing. */
export function useOwnedItemChoices(enabled: boolean) {
  return useQuery({
    queryKey: lendBorrowKeys.ownedItems(),
    queryFn: ({ signal }) => lendBorrowApi.ownedItems(signal),
    enabled,
    staleTime: 30_000,
  });
}

/** An item's photo through a short-lived signed link (kept in memory). */
export function useItemPhoto(fileId: string | undefined, variant: 'thumb' | 'preview') {
  return useQuery({
    queryKey: lendBorrowKeys.photo(fileId ?? '', variant),
    queryFn: ({ signal }) => loadFilePreview(fileId ?? '', signal, variant),
    enabled: Boolean(fileId),
    staleTime: 5 * 60_000,
  });
}
