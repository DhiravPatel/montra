import { useState } from 'react';
import { Link } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState } from '@/shared/components/states';
import { claimPath, paths } from '@/shared/config/paths';
import type { Money } from '@/shared/api/types';
import { formatMoney } from '@/shared/formatting/money';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useClaims } from '../api';
import { ClaimQueryState } from '../components/ClaimStates';
import { OwedCard } from '../components/OwedCard';
import { SettingsCard } from '../components/SettingsCard';
import { statusLabel, statusTone, VIEW_INFO, VIEWS } from '../labels';
import type { ClaimSummary, ClaimView } from '../types';

function ClaimRow({ claim }: { claim: ClaimSummary }) {
  const { t, formatLocale } = useI18n();
  const owed = claim.status === 'approved' ? claim.totals.outstanding : null;
  const amount = (money: Money) => formatMoney(money.amount, money.currency, formatLocale);
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 border-b border-line py-3.5 first:pt-0 last:border-b-0 last:pb-0">
      <div className="min-w-0 space-y-1">
        <Link
          to={claimPath(claim.id)}
          className="font-semibold text-fg underline-offset-4 hover:underline"
        >
          {claim.title}
        </Link>
        <p className="text-sm text-fg-muted">
          {claim.payer_name} · {t('claims.row.items', { count: claim.item_count })}
          {claim.waiting_days !== undefined
            ? ` · ${t('claims.row.waiting', { count: claim.waiting_days })}`
            : ''}
        </p>
        <StatusBadge tone={statusTone[claim.status]}>{t(statusLabel[claim.status])}</StatusBadge>
      </div>
      <div className="text-end text-sm">
        <p className="text-fg">
          {t('claims.row.claimed', { amount: amount(claim.totals.claimed) })}
        </p>
        {owed && owed.amount_minor > 0 ? (
          <p className="font-semibold text-fg">
            {t('claims.row.outstanding', { amount: amount(owed) })}
          </p>
        ) : null}
      </div>
    </li>
  );
}

/** Claims by tab (open, submitted, paid, cancelled), what employers owe, and settings. */
export function ClaimsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('claims.documentTitle'));
  const [view, setView] = useState<Exclude<ClaimView, 'all'>>('open');
  const claims = useClaims(view);
  const tab = VIEW_INFO[view];
  let list;
  if (!claims.isSuccess) {
    list = (
      <ClaimQueryState
        isPending={claims.isPending}
        error={claims.error}
        retrying={claims.isFetching}
        onRetry={() => {
          void claims.refetch();
        }}
      />
    );
  } else if (claims.data.length === 0) {
    list = (
      <EmptyState
        titleAs="h3"
        icon="receipt"
        title={t(tab.empty)}
        description={t(tab.emptyBody)}
        action={
          view === 'open' ? (
            <ButtonLink to={paths.claimsNew}>{t('claims.new')}</ButtonLink>
          ) : undefined
        }
      />
    );
  } else {
    list = (
      <ul aria-label={t(tab.label)}>
        {claims.data.map((claim) => (
          <ClaimRow key={claim.id} claim={claim} />
        ))}
      </ul>
    );
  }
  return (
    <>
      <PageHeader
        title={t('claims.title')}
        description={t('claims.description')}
        actions={
          <ButtonLink to={paths.claimsNew} className="min-h-12">
            <Icon name="plus" className="size-4" />
            {t('claims.new')}
          </ButtonLink>
        }
      />
      <div className="space-y-6">
        <OwedCard />
        <Card>
          <RadioGroup
            legend={t('claims.tabs.label')}
            hideLegend
            value={view}
            onChange={setView}
            options={VIEWS.map((v) => ({ value: v, label: t(VIEW_INFO[v].label) }))}
          />
          <div className="mt-4">{list}</div>
        </Card>
        <SettingsCard />
      </div>
    </>
  );
}
