import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { holdingPath, paths } from '@/shared/config/paths';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi, useInvestmentSettings, usePortfolio } from '../api';
import { AllocationChart } from '../components/AllocationChart';
import { ConvertedNote } from '../components/ConvertedNote';
import { HoldingsTable } from '../components/HoldingsTable';
import { InvestmentsNav } from '../components/InvestmentsNav';
import { XirrSummary } from '../components/XirrSummary';
import { investmentErrorMessage } from '../errors';
import { investmentKeys } from '../keys';
import { holdingTypeLabel } from '../labels';
import type { InvestmentSettings, Portfolio } from '../types';

function ReminderSetting({ settings }: { settings: InvestmentSettings }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (value: boolean) =>
      investmentsApi.saveSettings({ value_reminder: value, version: settings.version }),
    onSuccess: (saved) => {
      setError(null);
      queryClient.setQueryData(investmentKeys.settings(), saved);
    },
    onError: (failure) => {
      setError(investmentErrorMessage(failure, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: investmentKeys.settings() });
    },
  });
  return (
    <div>
      <Checkbox
        label={t('investments.settings.reminder')}
        description={t('investments.settings.reminderHelp')}
        checked={settings.value_reminder}
        disabled={save.isPending}
        onChange={(event) => {
          save.mutate(event.target.checked);
        }}
      />
      {error ? (
        <p role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

function PortfolioBody({ portfolio, display }: { portfolio: Portfolio; display: string }) {
  const { t, formatLocale } = useI18n();
  if (portfolio.holdings.length === 0) {
    return (
      <EmptyState
        titleAs="h2"
        icon="pie-chart"
        title={t('investments.empty.title')}
        description={t('investments.empty.body')}
        action={<ButtonLink to={paths.investmentsNew}>{t('investments.add')}</ButtonLink>}
      />
    );
  }
  return (
    <div className="space-y-6">
      {portfolio.currencies.map((currency) => (
        <Card
          key={currency.currency}
          title={t('investments.portfolio.inCurrency', { currency: currency.currency })}
        >
          <dl className="hero-surface mb-5 flex flex-wrap gap-x-10 gap-y-5 rounded-2xl p-5 sm:p-7">
            <div className="w-full min-w-0">
              <dt className="text-sm font-medium text-fg-muted">
                {t('investments.portfolio.value')}
              </dt>
              <dd className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
                <MoneyText money={currency.value} />
              </dd>
            </div>
            <div className="min-w-0 text-sm">
              <dt className="text-fg-muted">{t('investments.portfolio.netInvested')}</dt>
              <dd className="mt-0.5 text-lg font-bold text-fg">
                <MoneyText money={currency.net_invested} />
              </dd>
            </div>
            <div className="min-w-0 text-sm">
              <dt className="text-fg-muted">{t('investments.portfolio.gain')}</dt>
              <dd className="mt-0.5 text-lg font-bold text-fg">
                <MoneyText money={currency.gain} emphasis="signed" />
              </dd>
            </div>
          </dl>
          <Facts>
            <Fact label={t('investments.portfolio.xirr')}>
              <XirrSummary xirr={currency.xirr} />
            </Fact>
          </Facts>
          {currency.xirr.holdings_without_value > 0 ? (
            <p className="mt-2 text-sm text-fg-muted">
              {t('investments.portfolio.withoutValue', {
                count: currency.xirr.holdings_without_value,
              })}
            </p>
          ) : null}
          <div className="mt-5">
            <AllocationChart currency={currency} />
          </div>
        </Card>
      ))}
      <Card title={t('investments.allocation.byCurrency')}>
        <ul className="divide-y divide-line">
          {portfolio.by_currency.map((share) => (
            <li
              key={share.currency}
              className="flex flex-wrap justify-between gap-4 py-3 first:pt-0 last:pb-0"
            >
              <span className="font-semibold text-fg">
                {t('investments.allocation.currencyCount', {
                  currency: share.currency,
                  count: share.holding_count,
                })}
              </span>
              <MoneyText money={share.value} className="font-semibold text-fg" />
            </li>
          ))}
        </ul>
        {display && portfolio.converted ? (
          <div className="mt-4">
            <ConvertedNote
              converted={portfolio.converted}
              label={t('investments.converted.total', { currency: display })}
            />
            <ul className="mt-2 space-y-1 text-sm">
              {(portfolio.converted.by_currency ?? []).map((share) => (
                <li key={share.currency}>
                  {t('investments.allocation.convertedShare', {
                    currency: share.currency,
                    share: share.share_percent,
                  })}
                </li>
              ))}
            </ul>
          </div>
        ) : (
          <p className="mt-3 text-sm text-fg-muted">{t('investments.currenciesSeparate')}</p>
        )}
      </Card>
      {portfolio.maturities.length > 0 ? (
        <Card title={t('investments.maturities.title')}>
          <ul className="divide-y divide-line">
            {portfolio.maturities.map((maturity) => (
              <li
                key={maturity.holding_id}
                className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0"
              >
                <Link
                  to={holdingPath(maturity.holding_id)}
                  className="font-semibold text-accent underline-offset-4 hover:underline"
                >
                  {maturity.label} · {t(holdingTypeLabel[maturity.holding_type])}
                </Link>
                <span className="text-sm text-fg-muted">
                  {maturity.days_left <= 0
                    ? t('investments.maturities.due', {
                        date: formatLocalDate(maturity.date, formatLocale),
                      })
                    : t('investments.maturities.inDays', {
                        count: maturity.days_left,
                        date: formatLocalDate(maturity.date, formatLocale),
                      })}
                  {maturity.value ? (
                    <>
                      {' '}
                      · <MoneyText money={maturity.value} />
                    </>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      ) : null}
      {portfolio.stale.length > 0 ? (
        <Card title={t('investments.stale.title')} description={t('investments.stale.help')}>
          <ul className="divide-y divide-line">
            {portfolio.stale.map((item) => (
              <li
                key={item.holding_id}
                className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0"
              >
                <Link
                  to={holdingPath(item.holding_id)}
                  className="font-semibold text-accent underline-offset-4 hover:underline"
                >
                  {item.label}
                </Link>
                <span className="text-sm text-fg-muted">
                  {t('investments.stale.line', {
                    date: formatLocalDate(item.as_of, formatLocale),
                    count: item.days_old,
                  })}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      ) : null}
      <Card title={t('investments.holdings.title')}>
        <HoldingsTable holdings={portfolio.holdings} caption={t('investments.holdings.title')} />
        <p className="mt-3 text-sm text-fg-muted">
          {t('investments.holdings.counts', {
            used: portfolio.used,
            limit: portfolio.limit,
            ended: portfolio.ended_count,
            archived: portfolio.archived_count,
          })}
        </p>
      </Card>
    </div>
  );
}

/**
 * Portfolio overview (WAVE3 §3.5): value, gain and XIRR per currency,
 * allocation by type and by currency (charts with tables), stale values and
 * upcoming maturities. Values are the ones you entered; there are no feeds.
 */
export function PortfolioPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('investments.title'));
  const currencies = useCurrencies();
  const [display, setDisplay] = useState('');
  const portfolio = usePortfolio(display);
  const settings = useInvestmentSettings();
  let body;
  if (portfolio.isPending) body = <LoadingState label={t('investments.loading')} />;
  else if (portfolio.isError) {
    body = hasErrorCode(portfolio.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('investments.error')}
        error={portfolio.error}
        retrying={portfolio.isFetching}
        onRetry={() => {
          void portfolio.refetch();
        }}
      />
    );
  } else body = <PortfolioBody portfolio={portfolio.data} display={display} />;
  return (
    <>
      <PageHeader
        title={t('investments.title')}
        description={t('investments.description')}
        actions={<ButtonLink to={paths.investmentsNew}>{t('investments.add')}</ButtonLink>}
      />
      <InvestmentsNav />
      <div className="mb-6 grid gap-4 sm:grid-cols-2">
        <Select
          label={t('investments.converted.display')}
          help={t('investments.converted.displayHelp')}
          value={display}
          onChange={(event) => {
            setDisplay(event.target.value);
          }}
          options={[
            { value: '', label: t('investments.converted.none') },
            ...currencyOptions(currencies.data, formatLocale),
          ]}
        />
        {settings.data ? <ReminderSetting settings={settings.data} /> : null}
      </div>
      {body}
      <p className="mt-6 text-sm text-fg-muted">{t('investments.notAdvice')}</p>
    </>
  );
}
