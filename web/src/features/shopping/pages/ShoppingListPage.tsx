import { useQueryClient } from '@tanstack/react-query';
import { useCallback, useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import {
  groupExpensePath,
  paths,
  shoppingFinishPath,
  shoppingListPath,
  transactionPath,
} from '@/shared/config/paths';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { shoppingApi, useListMutation, useShoppingList } from '../api';
import { AddItemForm } from '../components/AddItemForm';
import { ItemDialog } from '../components/ItemDialog';
import { ItemRow } from '../components/ItemRow';
import { ListFormDialog } from '../components/ListFormDialog';
import { PeoplePanel } from '../components/PeoplePanel';
import { TotalsBar } from '../components/TotalsBar';
import { isListGone, shoppingErrorMessage } from '../errors';
import { shoppingKeys } from '../keys';
import { statusIcon, statusLabel, statusTone } from '../labels';
import type { ShoppingItem, ShoppingListDetail, ShoppingTickResult, StatusAction } from '../types';

function BackLink() {
  const t = useT();
  return (
    <p className="mb-2">
      <TextLink to={paths.shopping}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('shopping.back')}
      </TextLink>
    </p>
  );
}

/** Merges one tick's answer into the list as cached: only that item, the totals and the list's status. */
function mergeTick(detail: ShoppingListDetail, result: ShoppingTickResult): ShoppingListDetail {
  const can =
    result.list_status === detail.list.status
      ? detail.can
      : { ...detail.can, start: result.list_status === 'open' };
  return {
    ...detail,
    can,
    list: {
      ...detail.list,
      status: result.list_status,
      version: result.list_version,
      totals: result.totals,
    },
    items: detail.items.map((item) => (item.id === result.item.id ? result.item : item)),
  };
}

/**
 * One list, made for the store (WAVE4 §4): large tick targets, who ticked
 * what, estimates with their label, and the totals pinned to the bottom.
 * Other people's changes arrive by a short poll while the list is open
 * (paused while the tab is hidden). A tick is optimistic and merged on its
 * own, so ticks made at the same time never overwrite each other.
 */
export function ShoppingListPage() {
  const t = useT();
  const { listId = '' } = useParams();
  const query = useShoppingList(listId);
  useDocumentTitle(query.data?.list.name ?? t('shopping.title'));
  if (query.isPending) {
    return (
      <>
        <BackLink />
        <LoadingState label={t('shopping.listLoading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        {isListGone(query.error) ? (
          <EmptyState
            titleAs="h2"
            icon="list"
            title={t('shopping.notFound.title')}
            description={t('shopping.notFound.body')}
          />
        ) : (
          <ErrorState
            titleAs="h2"
            title={t('shopping.listError')}
            error={query.error}
            retrying={query.isFetching}
            onRetry={() => {
              void query.refetch();
            }}
          />
        )}
      </>
    );
  }
  return (
    <ListView
      detail={query.data}
      updatedAt={query.dataUpdatedAt}
      fetching={query.isFetching}
      onRefresh={() => void query.refetch()}
    />
  );
}

function ListView({
  detail,
  updatedAt,
  fetching,
  onRefresh,
}: {
  detail: ShoppingListDetail;
  updatedAt: number;
  fetching: boolean;
  onRefresh: () => void;
}) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { list, items, can } = detail;
  const [pending, setPending] = useState<Record<string, boolean>>({});
  const [editing, setEditing] = useState<ShoppingItem | null>(null);
  const [settings, setSettings] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [actionError, setActionError] = useState<unknown>(null);

  const tick = useCallback(
    async (item: ShoppingItem, ticked: boolean) => {
      setPending((current) => ({ ...current, [item.id]: ticked }));
      try {
        const result = await shoppingApi.tick(list.id, item.id, ticked);
        queryClient.setQueryData<ShoppingListDetail>(shoppingKeys.list(list.id), (current) =>
          current ? mergeTick(current, result) : current,
        );
      } catch (error) {
        toast.show({
          tone: 'danger',
          title: t('shopping.actionFailed'),
          description: shoppingErrorMessage(error, t, formatLocale),
        });
        void queryClient.invalidateQueries({ queryKey: shoppingKeys.list(list.id) });
      } finally {
        setPending((current) =>
          Object.fromEntries(Object.entries(current).filter(([id]) => id !== item.id)),
        );
      }
    },
    [formatLocale, list.id, queryClient, t, toast],
  );

  const status = useListMutation((action: StatusAction) =>
    shoppingApi.status(list.id, action, list.version),
  );
  const copy = useListMutation((mode: 'duplicate' | 'carry_over') =>
    shoppingApi.create({ from_list_id: list.id, from_mode: mode }, newIdempotencyKey()),
  );
  const shown = (item: ShoppingItem) => pending[item.id] ?? item.ticked;
  const toGet = items.filter((item) => !shown(item));
  const got = items.filter((item) => shown(item));
  const unticked = items.filter((item) => !item.ticked).length;
  const error = actionError ?? status.error ?? copy.error;
  const updated = formatDateTime(new Date(updatedAt), formatLocale);
  const done = list.purchase;
  const finishedOn = list.done_at
    ? formatDateTime(parseTimestamp(list.done_at) ?? new Date(), formatLocale)
    : '';

  const doCopy = (mode: 'duplicate' | 'carry_over') => {
    copy.mutate(mode, {
      onSuccess: (created) => {
        toast.show({
          tone: 'success',
          title:
            mode === 'duplicate' ? t('shopping.actions.duplicated') : t('shopping.actions.carried'),
        });
        void navigate(shoppingListPath(created.list.id));
      },
    });
  };

  return (
    <>
      <BackLink />
      <PageHeader
        title={list.name}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <StatusBadge tone={statusTone[list.status]} icon={statusIcon[list.status]}>
              {statusLabel(t, list.status)}
            </StatusBadge>
            {list.is_usuals ? (
              <StatusBadge icon="repeat">{t('shopping.usuals')}</StatusBadge>
            ) : null}
            {list.role === 'member' ? (
              <StatusBadge tone="info" icon="share">
                {t('shopping.sharedBy', { name: list.owner.name })}
              </StatusBadge>
            ) : null}
            {list.store ? <span>{t('shopping.row.store', { store: list.store })}</span> : null}
            {list.planned_on ? (
              <span>
                {t('shopping.row.planned', {
                  date: formatLocalDate(list.planned_on, formatLocale),
                })}
              </span>
            ) : null}
          </span>
        }
        actions={
          <>
            {can.start ? (
              <Button
                variant="secondary"
                loading={status.isPending}
                onClick={() => {
                  status.mutate('start');
                }}
              >
                {t('shopping.actions.start')}
              </Button>
            ) : null}
            {can.finish ? (
              <ButtonLink to={shoppingFinishPath(list.id)}>
                {t('shopping.actions.record')}
              </ButtonLink>
            ) : null}
          </>
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-3 text-sm text-fg-muted">
        <span role="status" aria-live="polite">
          {t('shopping.actions.updated', { time: updated })}
        </span>
        <Button size="sm" variant="ghost" loading={fetching} onClick={onRefresh}>
          <Icon name="refresh" className="size-4" />
          {t('shopping.actions.refresh')}
        </Button>
      </div>
      {error ? (
        <Alert tone="danger" className="mb-4">
          {shoppingErrorMessage(error, t, formatLocale)}
        </Alert>
      ) : null}

      {list.status === 'done' && done ? (
        <Card title={t('shopping.finish.doneTitle')} className="mb-6">
          <div className="space-y-3 text-sm">
            {done.recorded_by ? (
              <p>
                {done.recorded_by.kind === 'you'
                  ? t('shopping.finish.finishedYou', { date: finishedOn })
                  : t('shopping.finish.finished', {
                      name: done.recorded_by.name,
                      date: finishedOn,
                    })}
              </p>
            ) : null}
            {!done.recorded ? (
              <p className="text-fg-muted">{t('shopping.finish.noPurchase')}</p>
            ) : null}
            <div className="flex flex-wrap gap-3">
              {done.transaction_id ? (
                <ButtonLink variant="secondary" to={transactionPath(done.transaction_id)}>
                  {t('shopping.finish.viewTransaction')}
                </ButtonLink>
              ) : null}
              {done.group_id && done.group_expense_id ? (
                <ButtonLink
                  variant="secondary"
                  to={groupExpensePath(done.group_id, done.group_expense_id)}
                >
                  {t('shopping.finish.viewGroupExpense')}
                </ButtonLink>
              ) : null}
              {can.carry_over ? (
                <Button
                  variant="secondary"
                  loading={copy.isPending}
                  onClick={() => {
                    doCopy('carry_over');
                  }}
                >
                  {t('shopping.actions.carry', { count: unticked })}
                </Button>
              ) : null}
            </div>
          </div>
        </Card>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <div className="space-y-6">
          <Card title={t('shopping.items.title')}>
            {items.length === 0 ? (
              <p className="text-sm text-fg-muted">{t('shopping.items.empty')}</p>
            ) : (
              <div className="space-y-5">
                {toGet.length > 0 ? (
                  <section aria-label={t('shopping.items.toGet')}>
                    <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
                      {t('shopping.items.toGet')}
                    </h3>
                    <ul className="divide-y divide-line">
                      {toGet.map((item) => (
                        <ItemRow
                          key={item.id}
                          item={item}
                          ticked={false}
                          pending={item.id in pending}
                          canEdit={can.edit_items}
                          onTick={(value) => void tick(item, value)}
                          onEdit={() => {
                            setEditing(item);
                          }}
                        />
                      ))}
                    </ul>
                  </section>
                ) : null}
                {got.length > 0 ? (
                  <section aria-label={t('shopping.items.got')}>
                    <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
                      {t('shopping.items.got')}
                    </h3>
                    <ul className="divide-y divide-line">
                      {got.map((item) => (
                        <ItemRow
                          key={item.id}
                          item={item}
                          ticked
                          pending={item.id in pending}
                          canEdit={can.edit_items}
                          onTick={(value) => void tick(item, value)}
                          onEdit={() => {
                            setEditing(item);
                          }}
                        />
                      ))}
                    </ul>
                  </section>
                ) : null}
              </div>
            )}
            {can.edit_items ? (
              <div className="mt-5 border-t border-line pt-5">
                <h3 className="mb-3 text-base font-semibold text-fg">{t('shopping.add.title')}</h3>
                <AddItemForm listId={list.id} currency={list.currency} />
              </div>
            ) : null}
          </Card>
        </div>
        <div className="space-y-6">
          <PeoplePanel detail={detail} />
          <Card title={t('shopping.actions.label')}>
            <div className="flex flex-wrap gap-3">
              {can.reopen ? (
                <Button
                  variant="secondary"
                  loading={status.isPending}
                  onClick={() => {
                    status.mutate('reopen');
                  }}
                >
                  {t('shopping.actions.reopen')}
                </Button>
              ) : null}
              {can.edit_list ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setSettings(true);
                  }}
                >
                  {t('shopping.actions.settings')}
                </Button>
              ) : null}
              <Button
                variant="secondary"
                loading={copy.isPending}
                onClick={() => {
                  doCopy('duplicate');
                }}
              >
                {t('shopping.actions.duplicate')}
              </Button>
              {list.role === 'owner' && list.status !== 'archived' ? (
                <Button
                  variant="secondary"
                  loading={status.isPending}
                  onClick={() => {
                    status.mutate('archive');
                  }}
                >
                  {t('shopping.actions.archive')}
                </Button>
              ) : null}
              {list.role === 'owner' && list.status === 'archived' ? (
                <Button
                  variant="secondary"
                  loading={status.isPending}
                  onClick={() => {
                    status.mutate('restore');
                  }}
                >
                  {t('shopping.actions.restore')}
                </Button>
              ) : null}
            </div>
            {list.role === 'owner' ? (
              <div className="mt-5 border-t border-line pt-5">
                <Button
                  variant="danger"
                  onClick={() => {
                    setDeleting(true);
                  }}
                >
                  {t('shopping.actions.delete')}
                </Button>
              </div>
            ) : null}
          </Card>
        </div>
      </div>

      <TotalsBar totals={list.totals} budget={detail.budget} />

      <ItemDialog
        listId={list.id}
        currency={list.currency}
        item={editing}
        onClose={() => {
          setEditing(null);
        }}
      />
      {can.edit_list ? (
        <ListFormDialog open={settings} onOpenChange={setSettings} list={list} />
      ) : null}
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={t('shopping.actions.deleteTitle')}
        description={t('shopping.actions.deleteBody')}
        confirmLabel={t('shopping.actions.delete')}
        onConfirm={() => {
          void (async () => {
            try {
              await shoppingApi.remove(list.id);
              queryClient.removeQueries({ queryKey: shoppingKeys.list(list.id) });
              void queryClient.invalidateQueries({ queryKey: shoppingKeys.all });
              toast.show({ tone: 'success', title: t('shopping.actions.deleted') });
              void navigate(paths.shopping);
            } catch (failure) {
              setActionError(failure);
              setDeleting(false);
            }
          })();
        }}
      />
    </>
  );
}
