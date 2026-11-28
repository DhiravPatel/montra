import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { actText, disclaimerText, fyText } from '../limitsText';
import type { TaxLimitsInfo } from '../types';

export function PendingReviewBadge() {
  const t = useT();
  return (
    <StatusBadge tone="warning" icon="alert-triangle">
      {t('taxSaver.limits.pendingReview')}
    </StatusBadge>
  );
}

/**
 * What every Tax Saver screen shows (WAVE3 §6.3): the financial year of the
 * limits table, the Act it is recorded under, the disclaimer (a tracker,
 * not tax advice; old regime only) and a "Pending review" badge while the
 * table is not signed off.
 */
export function LimitsNotice({
  limits,
  compact = false,
}: {
  limits: TaxLimitsInfo;
  /** The dashboard widget: no details disclosure. */
  compact?: boolean;
}) {
  const t = useT();
  return (
    <section
      aria-label={t('taxSaver.limits.region', { fy: limits.fy })}
      className={cx(
        'space-y-2 text-sm text-fg',
        // A tile inside the dashboard card; a card of its own on the page canvas.
        compact
          ? 'rounded-lg bg-surface-muted p-4'
          : 'rounded-2xl border border-line bg-surface p-5 shadow-card',
      )}
    >
      <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Icon name="book-open" className="size-4 shrink-0 text-fg-muted" />
        <span className="font-semibold">{fyText(limits, t)}</span>
        <span aria-hidden="true">·</span>
        <span>{actText(limits, t)}</span>
        {limits.pending_review ? <PendingReviewBadge /> : null}
      </p>
      <p>{disclaimerText(limits, t)}</p>
      {!compact ? (
        <Disclosure summary={t('taxSaver.limits.about')}>
          <dl className="space-y-2">
            <div>
              <dt className="font-medium text-fg-muted">{t('taxSaver.limits.source')}</dt>
              <dd lang="en">{limits.source}</dd>
            </div>
            {limits.pending_review && limits.review_note ? (
              <div>
                <dt className="font-medium text-fg-muted">{t('taxSaver.limits.reviewNote')}</dt>
                <dd lang="en">{limits.review_note}</dd>
              </div>
            ) : null}
            <div>
              <dt className="font-medium text-fg-muted">{t('taxSaver.limits.notAdvice')}</dt>
              <dd>{t('taxSaver.limits.notAdviceBody')}</dd>
            </div>
          </dl>
        </Disclosure>
      ) : null}
    </section>
  );
}
