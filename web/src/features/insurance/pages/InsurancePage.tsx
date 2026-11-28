import { useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths, policyPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { type PolicyListStatus, useInsuranceOverview, usePolicies } from '../api';
import { CoverCard } from '../components/CoverCard';
import { PolicyList } from '../components/PolicyList';
import { PremiumsPerYearCard } from '../components/PremiumsPerYearCard';
import { SettingsCard } from '../components/SettingsCard';
import { UpcomingList } from '../components/UpcomingList';
import { dueLine } from '../dueLine';
import { policyKindLabel } from '../labels';
import type { Overview } from '../types';

/**
 * The one headline: the next premium and how many are waiting. Not a
 * landmark of its own: the "Premiums coming up" card below already is one
 * with the same name (two landmarks may not share a name).
 */
function Hero({ overview }: { overview: Overview }) {
  const { t, formatLocale } = useI18n();
  const next = overview.upcoming[0];
  return (
    <div className="hero-surface rounded-2xl p-5 sm:p-7" data-testid="insurance-hero">
      <h2 className="text-sm font-medium text-fg-muted">{t('insurance.hero.title')}</h2>
      {next ? (
        <>
          <p className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
            <MoneyText money={next.amount} />
          </p>
          <p className="mt-2 text-fg">
            {next.label} · {dueLine(next, t, formatLocale)}
          </p>
          <p className="mt-1 text-sm text-fg-muted">
            {t('insurance.hero.waiting', { count: overview.upcoming.length })}
          </p>
        </>
      ) : (
        <p className="mt-2 text-2xl font-bold text-fg">{t('insurance.hero.none')}</p>
      )}
      <p className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted">
        <span>{t('insurance.counts.active', { count: overview.counts.active })}</span>
        <span>{t('insurance.counts.inGrace', { count: overview.counts.in_grace })}</span>
        <span>{t('insurance.counts.lapsed', { count: overview.counts.lapsed })}</span>
      </p>
    </div>
  );
}

function PoliciesCard() {
  const { t } = useI18n();
  const [status, setStatus] = useState<PolicyListStatus>('open');
  const list = usePolicies(status);
  let body;
  if (list.isPending) body = <LoadingState label={t('insurance.loadingPolicies')} />;
  else if (list.isError) {
    body = (
      <ErrorState
        titleAs="p"
        title={t('insurance.errorPolicies')}
        error={list.error}
        retrying={list.isFetching}
        onRetry={() => {
          void list.refetch();
        }}
      />
    );
  } else if (list.data.length === 0) {
    body = <p className="text-sm text-fg-muted">{t(`insurance.list.empty.${status}`)}</p>;
  } else body = <PolicyList policies={list.data} />;
  return (
    <Card title={t('insurance.list.title')}>
      <RadioGroup
        legend={t('insurance.list.filter')}
        hideLegend
        className="mb-4"
        value={status}
        onChange={setStatus}
        options={[
          { value: 'open', label: t('insurance.list.open') },
          { value: 'ended', label: t('insurance.list.ended') },
          { value: 'all', label: t('insurance.list.all') },
        ]}
      />
      {body}
    </Card>
  );
}

function OverviewBody({ overview }: { overview: Overview }) {
  const { t, formatLocale } = useI18n();
  const total =
    overview.counts.active +
    overview.counts.in_grace +
    overview.counts.lapsed +
    overview.counts.ended;
  if (total === 0) {
    return (
      <EmptyState
        titleAs="h2"
        icon="shield"
        title={t('insurance.empty.title')}
        description={t('insurance.empty.body')}
        action={<ButtonLink to={paths.insuranceNew}>{t('insurance.add')}</ButtonLink>}
      />
    );
  }
  return (
    <div className="space-y-6">
      <Hero overview={overview} />
      <Card title={t('insurance.upcoming.title')} description={t('insurance.upcoming.description')}>
        {overview.upcoming.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('insurance.upcoming.none')}</p>
        ) : (
          <UpcomingList items={overview.upcoming} />
        )}
      </Card>
      <CoverCard cover={overview.cover} />
      <PremiumsPerYearCard totals={overview.premiums_per_year} />
      {overview.ending_soon.length > 0 ? (
        <Card title={t('insurance.ending.title')}>
          <ul className="divide-y divide-line">
            {overview.ending_soon.map((item) => (
              <li
                key={item.policy_id}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3.5 first:pt-0 last:pb-0"
              >
                <div>
                  <Link
                    to={policyPath(item.policy_id)}
                    className="font-semibold text-accent underline-offset-4 hover:underline"
                  >
                    {item.label}
                  </Link>
                  <p className="text-sm text-fg-muted">{t(policyKindLabel[item.kind])}</p>
                </div>
                <span className="flex flex-wrap items-center gap-2 text-sm text-fg">
                  {item.days_left >= 0
                    ? t('insurance.ending.inDays', {
                        count: item.days_left,
                        date: formatLocalDate(item.end_on, formatLocale),
                      })
                    : t('insurance.ending.ended', {
                        date: formatLocalDate(item.end_on, formatLocale),
                      })}
                  {item.renewable ? (
                    <StatusBadge tone="info" icon="refresh">
                      {t('insurance.ending.renewable')}
                    </StatusBadge>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      ) : null}
      <PoliciesCard />
      <SettingsCard />
    </div>
  );
}

/**
 * Insurance home (WAVE4 §2): premiums coming up, cover on record against
 * your own targets, premiums per year with their formula, policies ending
 * soon, every policy, and the reminder settings. Montra records what you
 * enter: it never contacts an insurer and never recommends cover.
 */
export function InsurancePage() {
  const { t } = useI18n();
  useDocumentTitle(t('insurance.title'));
  const overview = useInsuranceOverview();
  let body;
  if (overview.isPending) body = <LoadingState label={t('insurance.loading')} />;
  else if (overview.isError) {
    body = hasErrorCode(overview.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('insurance.error')}
        error={overview.error}
        retrying={overview.isFetching}
        onRetry={() => {
          void overview.refetch();
        }}
      />
    );
  } else body = <OverviewBody overview={overview.data} />;
  return (
    <>
      <PageHeader
        title={t('insurance.title')}
        description={t('insurance.description')}
        actions={<ButtonLink to={paths.insuranceNew}>{t('insurance.add')}</ButtonLink>}
      />
      {body}
      <p className="mt-6 text-sm text-fg-muted">{t('insurance.disclaimer')}</p>
    </>
  );
}
