import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, priceBookProductPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDateRange, todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi, useInflation, useSnapshots } from '../api';
import { BenchmarkForm } from '../components/BenchmarkForm';
import { InflationTable } from '../components/InflationTable';
import { PriceBookNav } from '../components/PriceBookNav';
import { priceBookErrorMessage } from '../errors';
import { usePriceFormat } from '../format';
import { priceBookKeys } from '../keys';
import { notInBasketLabel } from '../labels';
import type { InflationCurrency, MyInflation } from '../types';

/** "Based on 4 products you track, 12.5 % of your spending last year." */
function BasisSentence({ result }: { result: InflationCurrency }) {
  const { t } = useI18n();
  const format = usePriceFormat();
  return (
    <p className="text-fg">
      {result.coverage
        ? t('priceBook.inflation.basis', {
            count: result.product_count,
            coverage: format.percent(result.coverage, false),
          })
        : t('priceBook.inflation.basisNoSpending', { count: result.product_count })}
    </p>
  );
}

function CurrencyCard({ result, today }: { result: InflationCurrency; today: string }) {
  const { t } = useI18n();
  const format = usePriceFormat();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: () => priceBookApi.saveSnapshot(result.currency, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: priceBookKeys.snapshots() });
    },
  });
  const benchmark = result.benchmark;
  return (
    <Card
      title={t('priceBook.inflation.currencyTitle', { currency: result.currency })}
      actions={
        result.rate ? (
          <Button
            variant="secondary"
            size="sm"
            loading={save.isPending}
            onClick={() => {
              setError(null);
              save.mutate(undefined, {
                onSuccess: () => {
                  toast.show({ tone: 'success', title: t('priceBook.snapshot.saved') });
                },
                onError: (failure) => {
                  setError(priceBookErrorMessage(failure, t));
                },
              });
            }}
          >
            <Icon name="bookmark" className="size-4" />
            {t('priceBook.snapshot.save')}
          </Button>
        ) : undefined
      }
    >
      <div className="space-y-5">
        <FormAlert message={error} />
        {result.rate ? (
          <div className="hero-surface rounded-2xl p-5 sm:p-7">
            <p className="text-sm font-medium text-fg-muted">
              {t('priceBook.inflation.rateLabel')}
            </p>
            <p className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
              {format.percent(result.rate)}
            </p>
          </div>
        ) : (
          <p className="text-fg">{t('priceBook.inflation.noRate')}</p>
        )}
        <BasisSentence result={result} />
        {/* Without any spending there is no coverage to call low (the basis sentence says so). */}
        {result.low_coverage && result.coverage ? (
          <Alert tone="info" title={t('priceBook.inflation.lowCoverageTitle')}>
            {t('priceBook.inflation.lowCoverage')}
          </Alert>
        ) : null}
        <p className="text-sm text-fg-muted">
          {t('priceBook.inflation.totals', {
            earlier: format.money(result.earlier_total),
            recent: format.money(result.recent_total),
            spending: format.money(result.spending),
          })}
        </p>
        {benchmark ? (
          <p className="text-fg">
            {t('priceBook.benchmark.compare', {
              label: benchmark.label,
              rate: format.percent(benchmark.rate),
              mine: result.rate ? format.percent(result.rate) : '—',
            })}
            {benchmark.noted_on
              ? ` ${t('priceBook.benchmark.notedOnText', { date: format.date(benchmark.noted_on) })}`
              : ''}
          </p>
        ) : null}
        {result.rows.length > 0 ? (
          <InflationTable
            result={result}
            caption={t('priceBook.inflation.tableCaption', { currency: result.currency })}
          />
        ) : null}
        <Disclosure
          summary={benchmark ? t('priceBook.benchmark.editTitle') : t('priceBook.benchmark.title')}
        >
          <BenchmarkForm
            key={benchmark?.version ?? 0}
            currency={result.currency}
            benchmark={benchmark}
            today={today}
          />
        </Disclosure>
      </div>
    </Card>
  );
}

function NotInBasket({ data }: { data: MyInflation }) {
  const { t } = useI18n();
  if (data.not_in_basket.length === 0) return null;
  return (
    <Card
      title={t('priceBook.inflation.notInBasket')}
      description={t('priceBook.inflation.notInBasketHelp')}
    >
      <ul className="space-y-2 text-sm">
        {data.not_in_basket.map((item) => (
          <li key={item.product_id}>
            <Link
              to={priceBookProductPath(item.product_id)}
              className="font-medium text-fg underline-offset-4 hover:underline"
            >
              {item.name}
            </Link>
            <span className="block text-fg-muted">{t(notInBasketLabel[item.reason])}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function SnapshotHistory() {
  const { t } = useI18n();
  const format = usePriceFormat();
  const snapshots = useSnapshots();
  return (
    <Card title={t('priceBook.snapshot.title')} description={t('priceBook.snapshot.help')}>
      {snapshots.isPending ? (
        <LoadingState label={t('priceBook.snapshot.loading')} />
      ) : snapshots.isError ? (
        <ErrorState
          title={t('priceBook.snapshot.error')}
          error={snapshots.error}
          retrying={snapshots.isFetching}
          onRetry={() => {
            void snapshots.refetch();
          }}
        />
      ) : snapshots.data.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.snapshot.none')}</p>
      ) : (
        <ul className="space-y-4">
          {snapshots.data.map((snapshot) => (
            <li key={snapshot.id} className="space-y-1 border-b border-line pb-4 last:border-b-0">
              <p className="font-medium text-fg">
                {t('priceBook.snapshot.row', {
                  date: format.date(snapshot.as_of),
                  currency: snapshot.currency,
                  rate: snapshot.result.rate ? format.percent(snapshot.result.rate) : '—',
                })}
              </p>
              <p className="text-sm text-fg-muted">
                {snapshot.result.coverage
                  ? t('priceBook.inflation.basis', {
                      count: snapshot.product_count,
                      coverage: format.percent(snapshot.result.coverage, false),
                    })
                  : t('priceBook.inflation.basisNoSpending', { count: snapshot.product_count })}
              </p>
              {snapshot.result.rows.length > 0 ? (
                <Disclosure summary={t('priceBook.snapshot.showTable')}>
                  <InflationTable
                    result={snapshot.result}
                    linkProducts={false}
                    caption={t('priceBook.snapshot.tableCaption', {
                      date: format.date(snapshot.as_of),
                      currency: snapshot.currency,
                    })}
                  />
                </Disclosure>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/**
 * My inflation (spec §6.3 E): per currency, never mixed. The basket is
 * every product with a bought price in both the last 12 months and the 12
 * months before; weights are what you spent on each in the earlier period.
 * The full table makes the rate reproducible; coverage says how much of
 * your spending it covers. An official figure is only ever one you typed.
 */
export function InflationPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('priceBook.inflation.title'));
  const user = useCurrentUser();
  const today = todayInTimeZone(user.timezone);
  const inflation = useInflation();

  let body;
  if (inflation.isPending) {
    body = <LoadingState label={t('priceBook.inflation.loading')} />;
  } else if (inflation.isError) {
    body = hasErrorCode(inflation.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('priceBook.inflation.error')}
        error={inflation.error}
        retrying={inflation.isFetching}
        onRetry={() => {
          void inflation.refetch();
        }}
      />
    );
  } else if (inflation.data.currencies.length === 0 && inflation.data.not_in_basket.length === 0) {
    body = (
      <EmptyState
        titleAs="h2"
        icon="trending-up"
        title={t('priceBook.inflation.emptyTitle')}
        description={t('priceBook.inflation.emptyBody')}
        action={
          <ButtonLink to={paths.priceBookNew}>
            <Icon name="plus" className="size-4" />
            {t('priceBook.add')}
          </ButtonLink>
        }
      />
    );
  } else {
    const data = inflation.data;
    body = (
      <div className="space-y-6">
        <p className="text-sm text-fg-muted">
          {t('priceBook.inflation.periods', {
            recent: formatLocalDateRange(data.recent.from, data.recent.to, formatLocale),
            earlier: formatLocalDateRange(data.earlier.from, data.earlier.to, formatLocale),
          })}
        </p>
        {data.currencies.map((result) => (
          <CurrencyCard key={result.currency} result={result} today={today} />
        ))}
        <NotInBasket data={data} />
        <SnapshotHistory />
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('priceBook.inflation.title')}
        description={t('priceBook.inflation.description')}
      />
      <PriceBookNav />
      {body}
    </>
  );
}
