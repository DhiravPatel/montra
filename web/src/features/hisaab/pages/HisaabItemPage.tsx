import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { hisaabEditPath, paths } from '@/shared/config/paths';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi, useHisaabItem, useHisaabMonth } from '../api';
import { BackLink } from '../components/BackLink';
import { DayDialog } from '../components/DayDialog';
import { EntryDialog } from '../components/EntryDialog';
import { EntryList } from '../components/EntryList';
import { MonthCalendar } from '../components/MonthCalendar';
import { MonthCounts, MonthSum } from '../components/MonthSum';
import { RateDialog } from '../components/RateDialog';
import { hisaabErrorMessage } from '../errors';
import { hisaabKeys } from '../keys';
import { roleLabel, unitLabel, weekdayShort } from '../labels';
import { isMonth, monthOf, monthTitle, shiftMonth } from '../month';
import type { EntryKind, HisaabDay, HisaabEntry, HisaabItem } from '../types';

type Action = 'archive' | 'restore' | 'delete';

/** One helper or supply: a month at a time, with its days, sum and money. */
export function HisaabItemPage() {
  const { itemId = '' } = useParams();
  const { t } = useI18n();
  const query = useHisaabItem(itemId);
  useDocumentTitle(query.data?.label ?? t('hisaab.title'));
  if (query.isPending) return <LoadingState label={t('hisaab.loadingOne')} />;
  if (query.isError) {
    return (
      <>
        <BackLink to={paths.hisaab} label={t('hisaab.back')} />
        <ErrorState
          title={
            hasErrorCode(query.error, 'NOT_FOUND') ? t('hisaab.errors.notFound') : t('hisaab.error')
          }
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  return <ItemDetail item={query.data} />;
}

function ItemDetail({ item }: { item: HisaabItem }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [params, setParams] = useSearchParams();
  const today = todayInTimeZone(user.timezone);
  const current = item.this_month.month;
  const asked = params.get('month');
  const month = isMonth(asked) ? asked : current;
  const first = shiftMonth(monthOf(item.start_on), -12);
  const last = shiftMonth(current, 1);
  const monthQuery = useHisaabMonth(item.id, month);
  const [day, setDay] = useState<HisaabDay | null>(null);
  const [entryKind, setEntryKind] = useState<EntryKind | null>(null);
  const [rateOpen, setRateOpen] = useState(false);
  const [removing, setRemoving] = useState<HisaabEntry | null>(null);
  const [open, setOpen] = useState<Action | null>(null);
  const [error, setError] = useState<string | null>(null);
  const readOnly = item.archived;
  const unit = item.unit ? t(unitLabel[item.unit]) : '';

  const refresh = (saved: HisaabItem | null) => {
    if (saved) queryClient.setQueryData(hisaabKeys.item(saved.id), saved);
    void queryClient.invalidateQueries({ queryKey: hisaabKeys.all });
  };
  const failed = (failure: unknown) => {
    setError(hisaabErrorMessage(failure, t, formatLocale));
    void queryClient.invalidateQueries({ queryKey: hisaabKeys.item(item.id) });
  };
  const action = useMutation({
    mutationFn: async (kind: Action) => {
      switch (kind) {
        case 'archive':
          return hisaabApi.archive(item.id, item.version);
        case 'restore':
          return hisaabApi.restore(item.id, item.version);
        case 'delete':
          await hisaabApi.remove(item.id, item.version);
          return null;
      }
    },
    onSuccess: (saved, kind) => {
      refresh(saved);
      setOpen(null);
      toast.show({ tone: 'success', title: t(`hisaab.done.${kind}`) });
      if (kind === 'delete') void navigate(paths.hisaab);
    },
    onError: failed,
  });
  const rate = useMutation({
    mutationFn: (input: { from: string; amount: string } | { removeId: string }) =>
      'removeId' in input
        ? hisaabApi.deleteRate(item.id, input.removeId, item.version)
        : hisaabApi.setRate(item.id, {
            effective_from: input.from,
            amount: input.amount,
            version: item.version,
          }),
    onSuccess: (saved) => {
      refresh(saved);
      setRateOpen(false);
      setError(null);
      toast.show({ tone: 'success', title: t('hisaab.rate.saved') });
    },
    onError: failed,
  });
  const removeEntry = useMutation({
    mutationFn: (entry: HisaabEntry) => hisaabApi.deleteEntry(item.id, entry.id),
    onSuccess: () => {
      refresh(null);
      setRemoving(null);
      toast.show({ tone: 'success', title: t('hisaab.money.removed') });
    },
    onError: (failure) => {
      setError(hisaabErrorMessage(failure, t, formatLocale));
    },
  });
  const goMonth = (next: string) => {
    setParams(next === current ? {} : { month: next }, { replace: true });
  };
  const entryKinds: EntryKind[] =
    item.kind === 'helper'
      ? ['payment', 'advance', 'bonus', 'deduction']
      : ['payment', 'advance', 'deduction'];

  let monthContent;
  if (monthQuery.isPending) {
    monthContent = (
      <Card>
        <LoadingState label={t('hisaab.month.loading')} />
      </Card>
    );
  } else if (monthQuery.isError) {
    monthContent = (
      <Card>
        <ErrorState
          titleAs="p"
          title={t('hisaab.month.error')}
          error={monthQuery.error}
          retrying={monthQuery.isFetching}
          onRetry={() => {
            void monthQuery.refetch();
          }}
        />
      </Card>
    );
  } else {
    const m = monthQuery.data;
    monthContent = (
      <div className="grid gap-6 lg:grid-cols-2">
        <Card title={t('hisaab.month.sumTitle')}>
          <MonthCounts item={item} month={m} />
          <div className="mt-4">
            <MonthSum item={item} month={m} />
          </div>
        </Card>
        <Card
          title={
            item.kind === 'helper' ? t('hisaab.month.attendance') : t('hisaab.month.deliveries')
          }
        >
          <p className="mb-3 text-sm text-fg-muted">{t('hisaab.month.tapDay')}</p>
          <MonthCalendar
            item={item}
            month={m}
            onPick={(picked) => {
              if (readOnly) return;
              setDay(picked);
            }}
          />
        </Card>
        <Card title={t('hisaab.money.title')} className="lg:col-span-2">
          {readOnly ? null : (
            <div className="mb-4 flex flex-wrap gap-2">
              {entryKinds.map((kind) => (
                <Button
                  key={kind}
                  variant={kind === 'payment' ? 'primary' : 'secondary'}
                  onClick={() => {
                    setEntryKind(kind);
                  }}
                >
                  <Icon
                    name={
                      kind === 'payment'
                        ? 'banknote'
                        : kind === 'advance'
                          ? 'wallet'
                          : kind === 'bonus'
                            ? 'gift'
                            : 'minus'
                    }
                    className="size-4"
                  />
                  {t(`hisaab.money.add.${kind}`)}
                </Button>
              ))}
            </div>
          )}
          {item.advance_outstanding.amount_minor > 0 ? (
            <p className="mb-3 text-sm text-fg">
              {t('hisaab.money.outstanding')} <MoneyText money={item.advance_outstanding} />
            </p>
          ) : null}
          <EntryList
            entries={m.entries}
            readOnly={readOnly}
            onRemove={(entry) => {
              setError(null);
              setRemoving(entry);
            }}
          />
        </Card>
      </div>
    );
  }

  return (
    <>
      <BackLink to={paths.hisaab} label={t('hisaab.back')} />
      <PageHeader
        title={item.label}
        description={t(roleLabel[item.role])}
        actions={
          <ButtonLink to={hisaabEditPath(item.id)} variant="secondary">
            <Icon name="pencil" className="size-4" />
            {t('hisaab.edit.open')}
          </ButtonLink>
        }
      />
      {readOnly ? (
        <Alert tone="info" className="mb-6" title={t('hisaab.archivedAlert')}>
          {t('hisaab.archivedAlertBody')}
        </Alert>
      ) : null}
      <nav
        aria-label={t('hisaab.month.nav')}
        className="mb-4 flex items-center justify-between gap-3"
      >
        <IconButton
          icon="chevron-left"
          label={t('hisaab.month.previous')}
          disabled={month <= first}
          onClick={() => {
            goMonth(shiftMonth(month, -1));
          }}
        />
        <h2 className="text-lg font-semibold text-fg" aria-live="polite">
          {monthTitle(month, formatLocale)}
        </h2>
        <IconButton
          icon="chevron-right"
          label={t('hisaab.month.next')}
          disabled={month >= last}
          onClick={() => {
            goMonth(shiftMonth(month, 1));
          }}
        />
      </nav>
      {monthContent}
      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card title={t('hisaab.rate.listTitle')}>
          <ul className="divide-y divide-line">
            {[...item.rates].reverse().map((r) => (
              <li key={r.id} className="flex items-center justify-between gap-3 py-2">
                <span className="text-fg">
                  {t('hisaab.rate.fromDate', {
                    date: formatLocalDate(r.effective_from, formatLocale, 'long'),
                  })}
                </span>
                <span className="flex items-center gap-1">
                  <span className="font-semibold tabular-nums text-fg">
                    <MoneyText money={r.amount} />
                    {item.kind === 'supply'
                      ? ` / ${unit}`
                      : item.pay_basis === 'per_day'
                        ? ` ${t('hisaab.rate.perDay')}`
                        : ` ${t('hisaab.rate.perMonth')}`}
                  </span>
                  {readOnly || item.rates.length === 1 ? null : (
                    <IconButton
                      icon="trash"
                      label={t('hisaab.rate.remove', {
                        date: formatLocalDate(r.effective_from, formatLocale),
                      })}
                      disabled={rate.isPending}
                      onClick={() => {
                        rate.mutate({ removeId: r.id });
                      }}
                    />
                  )}
                </span>
              </li>
            ))}
          </ul>
          {readOnly ? null : (
            <Button
              className="mt-3"
              variant="secondary"
              onClick={() => {
                setError(null);
                setRateOpen(true);
              }}
            >
              <Icon name="trending-up" className="size-4" />
              {item.kind === 'helper' ? t('hisaab.rate.openRaise') : t('hisaab.rate.openPrice')}
            </Button>
          )}
          {error && !rateOpen && !open && !removing ? (
            <p role="alert" className="mt-2 text-sm font-medium text-danger">
              {error}
            </p>
          ) : null}
        </Card>
        <Card title={t('hisaab.details')}>
          <Facts>
            <Fact
              label={
                item.kind === 'helper' ? t('hisaab.form.workDays') : t('hisaab.form.deliveryDays')
              }
            >
              {item.work_days.map((d) => t(weekdayShort[d] ?? 'hisaab.weekday.1')).join(', ')}
            </Fact>
            {item.kind === 'supply' ? (
              <Fact
                label={t('hisaab.form.defaultQuantity')}
              >{`${item.default_quantity ?? ''} ${unit}`}</Fact>
            ) : (
              <Fact label={t('hisaab.form.payBasis')}>
                {t(`hisaab.basis.${item.pay_basis === 'per_day' ? 'per_day' : 'monthly'}`)}
              </Fact>
            )}
            {item.pay_basis === 'monthly' ? (
              <Fact label={t('hisaab.form.deductAbsences')}>
                {item.deduct_absences
                  ? t('hisaab.fact.deductAfter', { count: item.paid_leaves_per_month })
                  : t('hisaab.fact.noDeduction')}
              </Fact>
            ) : null}
            <Fact label={t('hisaab.form.startOn')}>
              {formatLocalDate(item.start_on, formatLocale, 'long')}
            </Fact>
            {item.end_on ? (
              <Fact label={t('hisaab.form.endOn')}>
                {formatLocalDate(item.end_on, formatLocale, 'long')}
              </Fact>
            ) : null}
            {item.notes ? <Fact label={t('hisaab.form.notes')}>{item.notes}</Fact> : null}
          </Facts>
        </Card>
      </div>
      <div className="mt-6 flex flex-wrap gap-3">
        <Button
          variant="secondary"
          onClick={() => {
            setError(null);
            setOpen(item.archived ? 'restore' : 'archive');
          }}
        >
          <Icon name={item.archived ? 'archive-restore' : 'archive'} className="size-4" />
          {item.archived ? t('hisaab.restore.open') : t('hisaab.archive.open')}
        </Button>
        <Button
          variant="danger"
          onClick={() => {
            setError(null);
            setOpen('delete');
          }}
        >
          <Icon name="trash" className="size-4" />
          {t('hisaab.delete.open')}
        </Button>
      </div>

      {day ? (
        <DayDialog
          item={item}
          day={day}
          onOpenChange={(next) => {
            if (!next) setDay(null);
          }}
        />
      ) : null}
      {entryKind ? (
        <EntryDialog
          item={item}
          kind={entryKind}
          month={month}
          today={today}
          onOpenChange={(next) => {
            if (!next) setEntryKind(null);
          }}
        />
      ) : null}
      {rateOpen ? (
        <RateDialog
          item={item}
          today={today}
          pending={rate.isPending}
          error={error}
          onSave={(from, amount) => {
            rate.mutate({ from, amount });
          }}
          onOpenChange={(next) => {
            if (!next) setRateOpen(false);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(next) => {
          if (!next) setRemoving(null);
        }}
        tone="danger"
        title={t('hisaab.money.removeTitle')}
        description={t('hisaab.money.removeBody')}
        confirmLabel={t('hisaab.money.removeConfirm')}
        pending={removeEntry.isPending}
        error={error}
        onConfirm={() => {
          if (removing && !removeEntry.isPending) removeEntry.mutate(removing);
        }}
      />
      {(['archive', 'restore', 'delete'] as const).map((kind) => (
        <ConfirmDialog
          key={kind}
          open={open === kind}
          onOpenChange={(next) => {
            if (!next) setOpen(null);
          }}
          tone={kind === 'delete' ? 'danger' : 'primary'}
          title={t(`hisaab.${kind}.title`)}
          description={t(`hisaab.${kind}.body`)}
          confirmLabel={t(`hisaab.${kind}.confirm`)}
          pending={action.isPending}
          error={error}
          onConfirm={() => {
            if (!action.isPending) action.mutate(kind);
          }}
        />
      ))}
    </>
  );
}
