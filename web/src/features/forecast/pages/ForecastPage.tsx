import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { forecastApi, useForecast } from '../api';
import { BalanceChart } from '../components/BalanceChart';
import { ExcludedList } from '../components/ExcludedList';
import { ForecastNav } from '../components/ForecastNav';
import { ItemsByWeek } from '../components/ItemsByWeek';
import {
  SafeToSpendBreakdown,
  SafeToSpendFigure,
  SafeToSpendWindow,
} from '../components/SafeToSpendCard';
import { WhatIfDialog } from '../components/WhatIfDialog';
import { forecastErrorMessage } from '../errors';
import { forecastKeys } from '../keys';
import { noteLabel } from '../labels';
import { HORIZONS, type CashForecast, type HorizonDays, type WhatIfItem } from '../types';

/** A hypothetical item with a client-only id (for its Remove button). */
interface DraftItem extends WhatIfItem {
  id: number;
}

/**
 * What-if state lives in this component only (R6): switched-off keys and
 * hypothetical items. It is never written anywhere, not even browser storage.
 */
function useWhatIf(base: CashForecast | undefined) {
  const [off, setOff] = useState<readonly string[]>([]);
  const [added, setAdded] = useState<readonly DraftItem[]>([]);
  const [nextId, setNextId] = useState(1);
  const active = off.length > 0 || added.length > 0;
  const body = {
    ...(base ? { horizon_days: base.horizon_days, include_pending: base.include_pending } : {}),
    off: [...off],
    // The client-only id stays on this screen.
    add: added.map((item) => ({
      label: item.label,
      date: item.date,
      direction: item.direction,
      amount: item.amount,
      account_id: item.account_id,
    })),
  };
  const query = useQuery({
    queryKey: [...forecastKeys.all, 'what-if', body] as const,
    queryFn: () => forecastApi.whatIf(body),
    enabled: active && base !== undefined,
    placeholderData: keepPreviousData,
    retry: false,
  });
  return {
    active,
    off,
    added,
    query,
    switchOff: (key: string) => {
      setOff((list) => (list.includes(key) ? list : [...list, key]));
    },
    countAgain: (key: string) => {
      setOff((list) => list.filter((item) => item !== key));
    },
    add: (item: WhatIfItem) => {
      setAdded((list) => [...list, { ...item, id: nextId }]);
      setNextId((id) => id + 1);
    },
    remove: (id: number) => {
      setAdded((list) => list.filter((item) => item.id !== id));
    },
    reset: () => {
      setOff([]);
      setAdded([]);
    },
  };
}

function Controls({
  forecast,
  onHorizon,
  onPending,
}: {
  forecast: CashForecast;
  onHorizon: (value: HorizonDays) => void;
  onPending: (value: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Card className="mb-6">
      <div className="grid gap-4 sm:grid-cols-2 sm:items-end">
        <RadioGroup
          legend={t('forecast.horizon.label')}
          variant="segmented"
          value={String(forecast.horizon_days) as `${HorizonDays}`}
          onChange={(value) => {
            onHorizon(Number(value) as HorizonDays);
          }}
          options={HORIZONS.map((days) => ({
            value: String(days) as `${HorizonDays}`,
            label: t('forecast.horizon.days', { count: days }),
          }))}
        />
        <Checkbox
          label={t('forecast.pending.label')}
          description={t('forecast.pending.help', { count: forecast.pending_count })}
          checked={forecast.include_pending}
          onChange={(event) => {
            onPending(event.target.checked);
          }}
        />
      </div>
    </Card>
  );
}

function SafeToSpendHero({ forecast }: { forecast: CashForecast }) {
  const { t } = useI18n();
  if (forecast.safe_to_spend.length === 0) {
    return (
      <Card title={t('forecast.safe.title')}>
        <p className="text-sm text-fg-muted">{t('forecast.safe.noSpendingAccounts')}</p>
        <p className="mt-3">
          <TextLink to={paths.forecastSettings}>{t('forecast.safe.chooseAccounts')}</TextLink>
        </p>
      </Card>
    );
  }
  return (
    <section aria-labelledby="safe-to-spend-title">
      <h2 id="safe-to-spend-title" className="sr-only">
        {t('forecast.safe.title')}
      </h2>
      <ul className={cx('grid gap-4', forecast.safe_to_spend.length > 1 && 'lg:grid-cols-2')}>
        {forecast.safe_to_spend.map((safe) => (
          <li
            key={safe.currency}
            className="hero-surface rounded-2xl p-5 sm:p-7"
            data-testid={`safe-to-spend-${safe.currency}`}
          >
            <span className="block text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {t('forecast.safe.eyebrow', { currency: safe.currency })}
            </span>
            <SafeToSpendFigure
              safe={safe}
              className="mt-2 text-4xl font-extrabold tracking-tight break-words text-fg sm:text-5xl"
            />
            <p className="mt-3 text-sm text-fg-muted">
              <SafeToSpendWindow safe={safe} horizonDays={forecast.horizon_days} />
            </p>
            <SafeToSpendBreakdown safe={safe} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function LowDaysCard({ forecast }: { forecast: CashForecast }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const stretches = forecast.accounts.flatMap((account) =>
    account.low_stretches.map((stretch) => ({ account, stretch })),
  );
  return (
    <Card title={t('forecast.low.title')}>
      {forecast.low_days === 0 ? (
        <p className="flex flex-wrap items-center gap-2 text-sm">
          <StatusBadge tone="success" icon="check-circle">
            {t('forecast.low.noneBadge')}
          </StatusBadge>
          {t('forecast.low.none', { count: forecast.horizon_days })}
        </p>
      ) : (
        <div className="space-y-3">
          <p className="flex flex-wrap items-center gap-2 text-sm" data-testid="low-days">
            <StatusBadge tone="warning" icon="alert-triangle">
              {t('forecast.low.badge', { count: forecast.low_days })}
            </StatusBadge>
            {forecast.first_low_on
              ? t('forecast.low.first', {
                  date: formatLocalDate(forecast.first_low_on, formatLocale),
                })
              : null}
          </p>
          <ul className="divide-y divide-line text-sm">
            {stretches.map(({ account, stretch }) => (
              <li key={`${account.account_id}-${stretch.from}`} className="py-2.5">
                <span className="font-semibold">{account.name}</span>
                <span className="block text-fg-muted">
                  {t('forecast.low.stretch', {
                    from: formatLocalDate(stretch.from, formatLocale),
                    to: formatLocalDate(stretch.to, formatLocale),
                    count: stretch.days,
                    lowest: formatMoney(stretch.lowest),
                    on: formatLocalDate(stretch.lowest_on, formatLocale),
                  })}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Card>
  );
}

function NotesCard({ forecast }: { forecast: CashForecast }) {
  const { t } = useI18n();
  // only_scheduled_counted is always shown above, in plain words.
  const notes = forecast.note_codes.filter((code) => code !== 'only_scheduled_counted');
  return (
    <Card title={t('forecast.notes.title')}>
      <ul className="list-disc space-y-1.5 ps-5 text-sm">
        <li>{t('forecast.note.only_scheduled_counted')}</li>
        {notes.map((code) => (
          <li key={code}>
            {code === 'pending_included' || code === 'pending_excluded'
              ? t(noteLabel[code], { count: forecast.pending_count })
              : t(noteLabel[code])}
          </li>
        ))}
        {forecast.default_account_note ? <li>{t('forecast.notes.defaultAccount')}</li> : null}
      </ul>
    </Card>
  );
}

function WhatIfBanner({
  whatIf,
  loading,
}: {
  whatIf: ReturnType<typeof useWhatIf>;
  loading: boolean;
}) {
  const { t } = useI18n();
  return (
    <div className="mb-6" data-testid="what-if-banner">
      <Alert tone="warning" live="polite" title={t('forecast.whatIf.banner')}>
        <p>
          {t('forecast.whatIf.bannerBody', {
            off: whatIf.off.length,
            added: whatIf.added.length,
          })}
          {loading ? ` ${t('forecast.whatIf.updating')}` : ''}
        </p>
        <Button variant="secondary" onClick={whatIf.reset}>
          {t('forecast.whatIf.reset')}
        </Button>
      </Alert>
    </div>
  );
}

function ForecastBody({
  forecast,
  whatIf,
}: {
  forecast: CashForecast;
  whatIf: ReturnType<typeof useWhatIf>;
}) {
  const { t, formatLocale } = useI18n();
  const [adding, setAdding] = useState(false);
  const assetAccounts = forecast.accounts.filter((account) => !account.is_liability);
  return (
    <div className="space-y-6">
      {forecast.spending_source === 'default' ? (
        <Alert tone="info">
          <p>{t('forecast.spendingDefault')}</p>
          <TextLink to={paths.forecastSettings}>{t('forecast.safe.chooseAccounts')}</TextLink>
        </Alert>
      ) : null}
      <SafeToSpendHero forecast={forecast} />
      <p className="text-sm font-medium" data-testid="only-scheduled">
        {t('forecast.note.only_scheduled_counted')}
      </p>
      <LowDaysCard forecast={forecast} />
      <Card title={t('forecast.chart.cardTitle')}>
        <BalanceChart key={forecast.horizon_days} forecast={forecast} />
      </Card>
      <Card
        title={t('forecast.items.title', { count: forecast.items.length })}
        description={t('forecast.items.description', {
          from: formatLocalDate(forecast.today, formatLocale),
          to: formatLocalDate(forecast.to, formatLocale),
        })}
        actions={
          <ButtonLink to={paths.forecastPlanned} variant="secondary">
            {t('forecast.items.addPlanned')}
          </ButtonLink>
        }
      >
        {forecast.items.length === 0 ? (
          <p className="text-sm text-fg-muted">
            {t('forecast.items.none', { count: forecast.horizon_days })}
          </p>
        ) : (
          <ItemsByWeek items={forecast.items} onSwitchOff={whatIf.switchOff} />
        )}
      </Card>
      <Card
        title={t('forecast.whatIf.title')}
        description={t('forecast.whatIf.description')}
        actions={
          assetAccounts.length > 0 || forecast.accounts.length > 0 ? (
            <Button
              variant="secondary"
              onClick={() => {
                setAdding(true);
              }}
            >
              {t('forecast.whatIf.add')}
            </Button>
          ) : null
        }
      >
        {whatIf.added.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('forecast.whatIf.noneAdded')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {whatIf.added.map((item) => {
              const account = forecast.accounts.find((a) => a.account_id === item.account_id);
              return (
                <li
                  key={item.id}
                  className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3"
                >
                  <span className="min-w-0">
                    <span className="block font-semibold break-words">{item.label}</span>
                    <span className="block text-sm text-fg-muted">
                      {item.direction === 'in' ? t('forecast.items.in') : t('forecast.items.out')} ·{' '}
                      {formatLocalDate(item.date, formatLocale)}
                      {account ? ` · ${account.name}` : ''}
                    </span>
                  </span>
                  <span className="flex flex-wrap items-center gap-3">
                    {account ? (
                      <MoneyText
                        money={{ amount: item.amount, currency: account.currency }}
                        className="tabular-nums"
                      />
                    ) : null}
                    <Button
                      variant="secondary"
                      onClick={() => {
                        whatIf.remove(item.id);
                      }}
                    >
                      {t('forecast.whatIf.remove')}
                      <span className="sr-only">: {item.label}</span>
                    </Button>
                  </span>
                </li>
              );
            })}
          </ul>
        )}
        {adding ? (
          <WhatIfDialog
            open={adding}
            onOpenChange={setAdding}
            accounts={forecast.accounts}
            today={forecast.today}
            lastDay={forecast.to}
            onAdd={whatIf.add}
          />
        ) : null}
      </Card>
      <Card title={t('forecast.excluded.title', { count: forecast.excluded_counts.total })}>
        <ExcludedList
          items={forecast.excluded}
          counts={forecast.excluded_counts}
          onCountAgain={whatIf.countAgain}
        />
      </Card>
      <NotesCard forecast={forecast} />
    </div>
  );
}

/**
 * Cash-flow Forecast (WAVE4 §1): safe to spend per currency with its
 * formula, projected balances with the buffer line and a day-by-day table,
 * low days, counted items by week, excluded items and the notes. A what-if
 * (switch items off, add hypothetical ones) saves nothing.
 */
export function ForecastPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('forecast.title'));
  const [horizon, setHorizon] = useState<number>(0);
  const [pending, setPending] = useState<boolean | null>(null);
  const base = useForecast(horizon, pending);
  const whatIf = useWhatIf(base.data);
  let body;
  if (base.isPending) body = <LoadingState label={t('forecast.loading')} />;
  else if (base.isError) {
    body = hasErrorCode(base.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('forecast.error')}
        error={base.error}
        retrying={base.isFetching}
        onRetry={() => {
          void base.refetch();
        }}
      />
    );
  } else if (!base.data.has_accounts) {
    body = (
      <EmptyState
        titleAs="h2"
        icon="wallet"
        title={t('forecast.empty.title')}
        description={t('forecast.empty.body')}
        action={<ButtonLink to={paths.accounts}>{t('forecast.empty.action')}</ButtonLink>}
      />
    );
  } else {
    const shown = whatIf.active ? (whatIf.query.data ?? base.data) : base.data;
    body = (
      <>
        <Controls
          forecast={base.data}
          onHorizon={(value) => {
            setHorizon(value);
          }}
          onPending={(value) => {
            setPending(value);
          }}
        />
        {whatIf.active ? <WhatIfBanner whatIf={whatIf} loading={whatIf.query.isFetching} /> : null}
        {whatIf.active && whatIf.query.isError ? (
          <div className="mb-6">
            <Alert tone="danger" live="assertive" title={t('forecast.whatIf.failed')}>
              <p>{forecastErrorMessage(whatIf.query.error, t, formatLocale)}</p>
              <Button
                variant="secondary"
                onClick={() => {
                  void whatIf.query.refetch();
                }}
              >
                {t('forecast.retry')}
              </Button>
            </Alert>
          </div>
        ) : null}
        <ForecastBody forecast={shown} whatIf={whatIf} />
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('forecast.title')} description={t('forecast.description')} />
      <ForecastNav />
      {body}
    </>
  );
}
