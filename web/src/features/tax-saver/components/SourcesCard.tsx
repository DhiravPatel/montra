import { useState } from 'react';
import type { Money } from '@/shared/api/types';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi } from '../api';
import {
  categoryLabel,
  isTaxCategory,
  linePartLabel,
  sourceDetailLabel,
  sourceHintLabel,
  sourceKindLabel,
  sourceStatusLook,
} from '../labels';
import type { TaxSource, TaxSourceDecision, TaxYearOverview } from '../types';
import { useYearAction } from '../useTaxAction';

type NpsCategory = NonNullable<TaxSource['category']>;

function isNpsCategory(value: string): value is NpsCategory {
  return value === 'investments_and_insurance' || value === 'nps_additional';
}

const notCountedLook = {
  label: 'taxSaver.source.status.notCounted',
  tone: 'neutral',
  icon: 'ban',
} as const satisfies (typeof sourceStatusLook)[TaxSource['status']];

function SourceItem({
  source,
  year,
  locked,
}: {
  source: TaxSource;
  year: number;
  locked: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const money = (value: Money) => formatMoney(value.amount, value.currency, formatLocale);
  const blocked = source.reason === 'currency_not_inr';
  // A non-rupee source never counts, whatever its status: never "Waiting for you".
  const look = blocked ? notCountedLook : sourceStatusLook[source.status];
  const options = (source.category_options ?? []).filter(isNpsCategory);
  const [category, setCategory] = useState<NpsCategory | ''>(
    source.category ?? options.find((option) => option === 'nps_additional') ?? '',
  );
  const decide = useYearAction(
    (decision: TaxSourceDecision['decision']) =>
      taxApi.decideSource(year, source, {
        version: source.version,
        decision,
        ...(options.length > 0 && category ? { category } : {}),
      }),
    null,
  );
  const hint = source.hint ? sourceHintLabel[source.hint] : undefined;
  const name = source.label;
  return (
    <li className="space-y-3 py-4 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <h3 className="font-semibold text-fg">{name}</h3>
          <p className="text-sm text-fg-muted">
            {[
              t(sourceKindLabel[source.kind]),
              // A mutual fund that may or may not be ELSS is never labelled plain "ELSS".
              t(hint ? hint.detail : sourceDetailLabel[source.detail]),
            ].join(' · ')}
          </p>
        </div>
        <StatusBadge tone={look.tone} icon={look.icon}>
          {t(look.label)}
        </StatusBadge>
      </div>
      {source.lines.length > 0 ? (
        <ul className="space-y-1 text-sm" aria-label={t('taxSaver.sources.linesFor', { name })}>
          {source.lines.map((line) => (
            <li
              key={`${line.part}-${line.category}`}
              className="flex flex-wrap justify-between gap-x-4"
            >
              <span>
                {t('taxSaver.sources.line', {
                  part: t(linePartLabel[line.part]),
                  category: isTaxCategory(line.category)
                    ? t(categoryLabel[line.category])
                    : line.category,
                })}
              </span>
              <span className="font-medium tabular-nums">{money(line.amount)}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-fg-muted">{t('taxSaver.sources.noLines')}</p>
      )}
      {hint ? (
        <p className="flex items-start gap-2 text-sm text-fg">
          <Icon name="info" className="mt-0.5 size-4 shrink-0 text-info" />
          {t(hint.note)}
        </p>
      ) : null}
      {blocked ? (
        <p className="text-sm text-fg">
          {t('taxSaver.sources.notInr', { currency: source.currency })}
        </p>
      ) : null}
      {decide.error ? (
        <Alert tone="danger" live="assertive">
          {decide.error}
        </Alert>
      ) : null}
      {!blocked && !locked ? (
        <div className="flex flex-wrap items-end gap-3">
          {options.length > 0 && source.status !== 'ignored' ? (
            <Select
              label={t('taxSaver.sources.countIn', { name })}
              options={options.map((option) => ({
                value: option,
                label: t(categoryLabel[option]),
              }))}
              value={category}
              onChange={(event) => {
                const value = event.target.value;
                if (isNpsCategory(value)) setCategory(value);
              }}
            />
          ) : null}
          {source.status !== 'confirmed' ||
          (options.length > 0 && category !== (source.category ?? '')) ? (
            <Button
              size="sm"
              loading={decide.pending && decide.variables === 'confirm'}
              disabled={decide.pending}
              aria-label={t('taxSaver.sources.confirmNamed', { name })}
              onClick={() => {
                decide.run('confirm');
              }}
            >
              {t('taxSaver.sources.confirm')}
            </Button>
          ) : null}
          {source.status !== 'ignored' ? (
            <Button
              size="sm"
              variant="secondary"
              loading={decide.pending && decide.variables === 'ignore'}
              disabled={decide.pending}
              aria-label={t('taxSaver.sources.ignoreNamed', { name })}
              onClick={() => {
                decide.run('ignore');
              }}
            >
              {t('taxSaver.sources.ignore')}
            </Button>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

/**
 * Amounts pulled from Loans (home-loan principal and interest,
 * education-loan interest) and Investments (PPF, ELSS and NPS). Each counts
 * only once the person confirms it; NPS offers where it counts. A locked
 * year shows its snapshot and takes no decisions.
 */
export function SourcesCard({ overview }: { overview: TaxYearOverview }) {
  const { t } = useI18n();
  const year = overview.limits.start_year;
  return (
    <Card
      title={t('taxSaver.sources.title')}
      description={
        overview.pulled_from === 'snapshot'
          ? t('taxSaver.sources.snapshot')
          : t('taxSaver.sources.description')
      }
    >
      <div className="space-y-4">
        {overview.pending_sources > 0 && !overview.locked ? (
          <Alert tone="warning" title={t('taxSaver.sources.pendingTitle')}>
            {t('taxSaver.sources.pending', { count: overview.pending_sources })}
          </Alert>
        ) : null}
        {!overview.investments_connected ? (
          <Alert tone="info" title={t('taxSaver.warning.investments_not_connected')}>
            {t('taxSaver.warning.investments_not_connectedBody')}
          </Alert>
        ) : null}
        {overview.sources.length === 0 ? (
          <p className="text-fg-muted">
            {overview.loans_connected
              ? t('taxSaver.sources.empty')
              : t('taxSaver.sources.emptyNoLoans')}
          </p>
        ) : (
          <ul className="divide-y divide-line">
            {overview.sources.map((source) => (
              <SourceItem
                key={`${source.kind}-${source.id}`}
                source={source}
                year={year}
                locked={overview.locked}
              />
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}
