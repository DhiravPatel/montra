import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { transactionPath } from '@/shared/config/paths';
import {
  formatLocalDate,
  parseTimestamp,
  formatDate,
  todayInTimeZone,
} from '@/shared/formatting/dates';
import { negateDecimal } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { forecastApi, usePlannedItems } from '../api';
import { ForecastNav } from '../components/ForecastNav';
import { LinkTransactionDialog } from '../components/LinkTransactionDialog';
import { PlannedItemDialog } from '../components/PlannedItemDialog';
import { forecastErrorMessage, isStalePlanned } from '../errors';
import { plannedStateLook } from '../labels';
import type { PlannedItem } from '../types';
import { usePlannedAction } from '../usePlannedAction';

type Tab = 'open' | 'done';
type Notice = { tone: 'warning' | 'danger'; title: string; message: string } | null;

function PlannedRow({
  item,
  busy,
  onEdit,
  onDone,
  onLink,
  onReopen,
  onRemove,
}: {
  item: PlannedItem;
  busy: boolean;
  onEdit: () => void;
  onDone: () => void;
  onLink: () => void;
  onReopen: () => void;
  onRemove: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const look = plannedStateLook[item.state];
  const signed =
    item.direction === 'expense'
      ? { amount: negateDecimal(item.amount.amount), currency: item.amount.currency }
      : item.amount;
  const doneAt = parseTimestamp(item.done_at);
  const label = <span className="sr-only">: {item.label}</span>;
  return (
    <li
      className="rounded-2xl border border-line bg-surface p-5 shadow-card"
      data-testid="planned-item"
    >
      <div className="flex flex-wrap items-start gap-3">
        <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
          <Icon
            name={item.direction === 'income' ? 'trending-up' : 'trending-down'}
            className="size-4"
          />
        </span>
        <div className="min-w-0 flex-1 space-y-1">
          <h3 className="font-semibold break-words text-fg">{item.label}</h3>
          <p className="text-sm text-fg-muted">
            {item.direction === 'income'
              ? t('forecast.planned.income')
              : t('forecast.planned.expense')}{' '}
            ·{' '}
            <time dateTime={item.planned_on}>{formatLocalDate(item.planned_on, formatLocale)}</time>{' '}
            · {item.account_name}
          </p>
          <div className="flex flex-wrap gap-2">
            <StatusBadge tone={look.tone} icon={look.icon}>
              {t(look.label)}
            </StatusBadge>
          </div>
          {item.notes ? <p className="text-sm break-words">{item.notes}</p> : null}
          {item.status === 'done' ? (
            <p className="text-sm text-fg-muted">
              {doneAt
                ? t('forecast.planned.doneOn', { date: formatDate(doneAt, formatLocale) })
                : null}
              {item.transaction_id ? (
                <>
                  {' '}
                  <TextLink to={transactionPath(item.transaction_id)}>
                    {t('forecast.planned.linkedTransaction')}
                  </TextLink>
                </>
              ) : null}
            </p>
          ) : null}
        </div>
        <MoneyText money={signed} signDisplay="exceptZero" className="shrink-0 font-semibold" />
      </div>
      {item.status === 'open' && !item.account_active ? (
        <div className="mt-3">
          <Alert tone="warning">{t('forecast.planned.accountInactive')}</Alert>
        </div>
      ) : null}
      {item.state === 'past_due' ? (
        <p className="mt-3 text-sm font-semibold">{t('forecast.planned.didThisHappen')}</p>
      ) : null}
      <div className="mt-3 flex flex-wrap gap-2">
        {item.status === 'open' ? (
          <>
            <Button
              variant={item.state === 'past_due' ? 'primary' : 'secondary'}
              disabled={busy}
              onClick={onDone}
            >
              {t('forecast.planned.markDone')}
              {label}
            </Button>
            <Button variant="secondary" disabled={busy} onClick={onLink}>
              {t('forecast.planned.link')}
              {label}
            </Button>
            <Button variant="secondary" disabled={busy} onClick={onEdit}>
              {t('forecast.planned.edit')}
              {label}
            </Button>
          </>
        ) : (
          <Button variant="secondary" disabled={busy} onClick={onReopen}>
            {t('forecast.planned.reopen')}
            {label}
          </Button>
        )}
        <Button variant="ghost" disabled={busy} onClick={onRemove}>
          <Icon name="trash" className="size-4" />
          {t('forecast.planned.remove')}
          {label}
        </Button>
      </div>
    </li>
  );
}

/**
 * Planned items (WAVE4 §1): one-off expected incomes and expenses. Open
 * items whose date has passed come first ("Did this happen?": mark done,
 * link the transaction, or remove); done items have their own tab.
 */
export function PlannedItemsPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('forecast.planned.title'));
  const user = useCurrentUser();
  const toast = useToast();
  const today = todayInTimeZone(user.timezone);
  const [tab, setTab] = useState<Tab>('open');
  const list = usePlannedItems(tab);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<PlannedItem | null>(null);
  const [linking, setLinking] = useState<PlannedItem | null>(null);
  const [removing, setRemoving] = useState<PlannedItem | null>(null);
  const [removeError, setRemoveError] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const action = usePlannedAction((fn: () => Promise<unknown>) => fn());

  function stale(message: string) {
    setNotice({ tone: 'warning', title: t('forecast.reloaded'), message });
  }

  function run(fn: () => Promise<unknown>, success: string) {
    setNotice(null);
    action.mutate(fn, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: success });
      },
      onError: (error) => {
        const message = forecastErrorMessage(error, t, formatLocale);
        if (isStalePlanned(error)) stale(message);
        else setNotice({ tone: 'danger', title: t('forecast.actionFailed'), message });
      },
    });
  }

  function remove() {
    if (!removing) return;
    const item = removing;
    setRemoveError(null);
    action.mutate(() => forecastApi.remove(item.id, item.version), {
      onSuccess: () => {
        setRemoving(null);
        toast.show({ tone: 'success', title: t('forecast.planned.removed') });
      },
      onError: (error) => {
        const message = forecastErrorMessage(error, t, formatLocale);
        if (isStalePlanned(error)) {
          setRemoving(null);
          stale(message);
        } else setRemoveError(message);
      },
    });
  }

  let body;
  if (list.isPending) body = <LoadingState label={t('forecast.planned.loading')} />;
  else if (list.isError) {
    body = hasErrorCode(list.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('forecast.planned.error')}
        error={list.error}
        retrying={list.isFetching}
        onRetry={() => {
          void list.refetch();
        }}
      />
    );
  } else if (list.data.length === 0) {
    body =
      tab === 'open' ? (
        <EmptyState
          titleAs="h2"
          icon="calendar"
          title={t('forecast.planned.empty')}
          description={t('forecast.planned.emptyBody')}
          action={
            <Button
              onClick={() => {
                setAdding(true);
              }}
            >
              {t('forecast.planned.add')}
            </Button>
          }
        />
      ) : (
        <EmptyState
          titleAs="h2"
          icon="check-circle"
          title={t('forecast.planned.emptyDone')}
          description={t('forecast.planned.emptyDoneBody')}
        />
      );
  } else {
    const pastDue = list.data.filter((item) => item.state === 'past_due');
    const rest = list.data.filter((item) => item.state !== 'past_due');
    const row = (item: PlannedItem) => (
      <PlannedRow
        key={item.id}
        item={item}
        busy={action.isPending}
        onEdit={() => {
          setEditing(item);
        }}
        onDone={() => {
          run(
            () => forecastApi.markDone(item.id, { version: item.version }),
            t('forecast.planned.markedDone'),
          );
        }}
        onLink={() => {
          setLinking(item);
        }}
        onReopen={() => {
          run(() => forecastApi.reopen(item.id, item.version), t('forecast.planned.reopened'));
        }}
        onRemove={() => {
          setRemoveError(null);
          setRemoving(item);
        }}
      />
    );
    body = (
      <div className="space-y-6">
        {pastDue.length > 0 ? (
          <section aria-labelledby="planned-past-due" className="space-y-3">
            <h2 id="planned-past-due" className="text-lg font-bold">
              {t('forecast.planned.pastDueTitle', { count: pastDue.length })}
            </h2>
            <p className="text-sm text-fg-muted">{t('forecast.planned.pastDueHelp')}</p>
            <ul className="space-y-3">{pastDue.map(row)}</ul>
          </section>
        ) : null}
        {rest.length > 0 ? (
          <section aria-labelledby="planned-rest" className="space-y-3">
            <h2 id="planned-rest" className="text-lg font-bold">
              {tab === 'open'
                ? t('forecast.planned.upcomingTitle')
                : t('forecast.planned.doneTitle')}
            </h2>
            <ul className="space-y-3">{rest.map(row)}</ul>
          </section>
        ) : null}
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('forecast.planned.title')}
        description={t('forecast.planned.description')}
        actions={
          <Button
            onClick={() => {
              setAdding(true);
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('forecast.planned.add')}
          </Button>
        }
      />
      <ForecastNav />
      <div
        className="mb-6 flex flex-wrap gap-2"
        role="group"
        aria-label={t('forecast.planned.show')}
      >
        {(['open', 'done'] as const).map((value) => (
          <Button
            key={value}
            variant={tab === value ? 'primary' : 'secondary'}
            aria-pressed={tab === value}
            onClick={() => {
              setTab(value);
            }}
          >
            {value === 'open' ? t('forecast.planned.tabOpen') : t('forecast.planned.tabDone')}
          </Button>
        ))}
      </div>
      {notice ? (
        <div className="mb-6">
          <Alert tone={notice.tone} live="assertive" title={notice.title}>
            {notice.message}
          </Alert>
        </div>
      ) : null}
      {body}
      {adding ? (
        <PlannedItemDialog
          open={adding}
          onOpenChange={setAdding}
          today={today}
          onSaved={() => {
            toast.show({ tone: 'success', title: t('forecast.planned.added') });
          }}
          onStale={stale}
        />
      ) : null}
      {editing ? (
        <PlannedItemDialog
          key={editing.id}
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null);
          }}
          item={editing}
          today={today}
          onSaved={() => {
            toast.show({ tone: 'success', title: t('forecast.planned.saved') });
          }}
          onStale={stale}
        />
      ) : null}
      {linking ? (
        <LinkTransactionDialog
          key={linking.id}
          open
          onOpenChange={(open) => {
            if (!open) setLinking(null);
          }}
          item={linking}
          onDone={() => {
            toast.show({ tone: 'success', title: t('forecast.planned.markedDone') });
          }}
          onStale={stale}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('forecast.planned.removeTitle')}
        description={t('forecast.planned.removeBody', { label: removing?.label ?? '' })}
        confirmLabel={t('forecast.planned.remove')}
        cancelLabel={t('forecast.cancel')}
        tone="danger"
        pending={action.isPending}
        error={removeError}
        onConfirm={remove}
      />
    </>
  );
}
