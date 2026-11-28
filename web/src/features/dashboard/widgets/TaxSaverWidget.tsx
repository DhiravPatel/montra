import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import type { components } from '@/shared/api/schema';
import type { Money } from '@/shared/api/types';
import { Icon } from '@/shared/components/Icon';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useTaxSaverSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

type Summary = components['schemas']['TaxSaverSummary'];
type Row = Summary['categories'][number];
type Limits = NonNullable<Summary['limits']>;

/** Category names (typed against the contract: a new category fails compilation until named). */
const categoryLabel: Readonly<Record<Row['category'], MessageKey>> = {
  investments_and_insurance: 'dashboard.taxSaver.category.investments_and_insurance',
  home_loan_principal: 'dashboard.taxSaver.category.home_loan_principal',
  nps_additional: 'dashboard.taxSaver.category.nps_additional',
  health_insurance_self_family: 'dashboard.taxSaver.category.health_insurance_self_family',
  health_insurance_parents: 'dashboard.taxSaver.category.health_insurance_parents',
  preventive_health_checkup: 'dashboard.taxSaver.category.preventive_health_checkup',
  education_loan_interest: 'dashboard.taxSaver.category.education_loan_interest',
  home_loan_interest_self_occupied: 'dashboard.taxSaver.category.home_loan_interest_self_occupied',
  savings_interest: 'dashboard.taxSaver.category.savings_interest',
  donations: 'dashboard.taxSaver.category.donations',
  rent_paid: 'dashboard.taxSaver.category.rent_paid',
};

const actLabel: Readonly<Record<Limits['act'], MessageKey>> = {
  income_tax_act_1961: 'dashboard.taxSaver.act.income_tax_act_1961',
  income_tax_act_2025: 'dashboard.taxSaver.act.income_tax_act_2025',
};

const disclaimerLabel: Readonly<Record<Limits['disclaimer_code'], MessageKey>> = {
  limits_as_recorded_old_regime_check_professional: 'dashboard.taxSaver.disclaimer',
};

/** Basis points of the limit the bar fills (display only; `counted` is capped by the API). */
function shareBp(counted: Money, limit: Money): number {
  const of = BigInt(limit.amount_minor);
  if (of <= 0n) return 0;
  const bp = (BigInt(Math.max(0, counted.amount_minor)) * 10000n) / of;
  return Number(bp > 10000n ? 10000n : bp);
}

/** FY, Act, disclaimer and "Pending review": shown wherever the limits are. */
function LimitsLine({ limits }: { limits: Limits }) {
  const { t } = useI18n();
  return (
    <div className="space-y-1 rounded-lg bg-surface-muted p-4 text-sm text-fg">
      <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-semibold">{t('dashboard.taxSaver.fy', { fy: limits.fy })}</span>
        <span aria-hidden="true">·</span>
        <span>
          {Object.hasOwn(actLabel, limits.act) ? t(actLabel[limits.act]) : limits.act_label}
        </span>
        {limits.pending_review ? (
          <StatusBadge tone="warning" icon="alert-triangle">
            {t('dashboard.taxSaver.pendingReview')}
          </StatusBadge>
        ) : null}
      </p>
      <p>
        {Object.hasOwn(disclaimerLabel, limits.disclaimer_code)
          ? t(disclaimerLabel[limits.disclaimer_code], { year: limits.fy })
          : limits.disclaimer}
      </p>
    </div>
  );
}

/**
 * Tax Saver (WAVE3 §6.4 widget `tax_saver`): this financial year's
 * categories against their limits, sources waiting to be confirmed and the
 * limits table's FY, Act, disclaimer and review status. Drawn only when the
 * API says so (January–March, or pinned all year); a tracker, not tax
 * advice. Loads its own data.
 */
export function TaxSaverWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useTaxSaverSummary();
  const scope = t('dashboard.taxSaver.scope');
  const money = (value: Money) => formatMoney(value.amount, value.currency, formatLocale);
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.taxSaver.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (summary.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(summary.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.taxSaver.error')}
            error={summary.error}
            retrying={summary.isFetching}
            onRetry={() => {
              void summary.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  const data = summary.data;
  // Outside January–March and not pinned: the widget is not drawn at all.
  if (!data.show) return null;
  const drillDown = { to: paths.taxSaver, label: t('dashboard.taxSaver.open') };
  if (!data.supported || !data.limits) {
    return (
      <WidgetCard title={title} scopeLabel={scope} drillDown={drillDown}>
        <EmptyState
          titleAs="p"
          icon="calendar"
          title={t('dashboard.taxSaver.unsupported')}
          description={t('dashboard.taxSaver.unsupportedBody')}
        />
      </WidgetCard>
    );
  }
  const limited = data.categories.filter((row) => row.limit && !row.within);
  const tracked = data.categories.filter(
    (row) => !row.limit && !row.within && row.total.amount_minor > 0,
  );
  return (
    <WidgetCard title={title} scopeLabel={scope} drillDown={drillDown}>
      <div className="space-y-4">
        <LimitsLine limits={data.limits} />
        {data.entry_count === 0 && data.categories.every((row) => row.total.amount_minor === 0) ? (
          <p className="text-sm text-fg">{t('dashboard.taxSaver.empty')}</p>
        ) : null}
        <ul className="space-y-3">
          {limited.map((row) => {
            const name = t(categoryLabel[row.category]);
            const limit = row.limit;
            if (!limit) return null;
            const text = t('dashboard.taxSaver.countedOf', {
              counted: money(row.counted),
              limit: money(limit),
            });
            return (
              <li key={row.category} className="space-y-1">
                <p className="flex flex-wrap justify-between gap-x-3 text-sm">
                  <span className="font-semibold text-fg">{name}</span>
                  <span className="text-fg">{text}</span>
                </p>
                <ProgressMeter
                  size="sm"
                  percentBp={shareBp(row.counted, limit)}
                  label={name}
                  valueText={text}
                />
                {row.excess.amount_minor > 0 ? (
                  <p className="text-sm text-fg">
                    {t('dashboard.taxSaver.excess', { amount: money(row.excess) })}
                  </p>
                ) : null}
              </li>
            );
          })}
          {tracked.map((row) => (
            <li key={row.category} className="flex flex-wrap justify-between gap-x-3 text-sm">
              <span className="font-semibold text-fg">{t(categoryLabel[row.category])}</span>
              <span className="text-fg">
                {t('dashboard.taxSaver.tracked', { amount: money(row.total) })}
              </span>
            </li>
          ))}
        </ul>
        {data.pending_sources > 0 ? (
          <p className="flex items-start gap-2 text-sm text-fg">
            <Icon name="clock" className="mt-0.5 size-4 shrink-0 text-warning" />
            <Link to={paths.taxSaver} className="underline-offset-4 hover:underline">
              {t('dashboard.taxSaver.pendingSources', { count: data.pending_sources })}
            </Link>
          </p>
        ) : null}
        <p className="flex flex-wrap items-center gap-2 text-sm text-fg-muted">
          {data.locked ? (
            <StatusBadge tone="info" icon="lock">
              {t('dashboard.taxSaver.locked')}
            </StatusBadge>
          ) : null}
          {t('dashboard.taxSaver.entries', { count: data.entry_count })}
        </p>
      </div>
    </WidgetCard>
  );
}
