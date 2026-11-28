import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { yearInReviewPath } from '@/shared/config/paths';
import { financeKeys } from '@/shared/finance/keys';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';

type Period = components['schemas']['YearReviewPeriod'];

/** The period in the interface language (the server's label is English). */
function periodName(period: Period, t: Translate, locale: string): string {
  if (period.kind === 'calendar_year') {
    return t('yearInReview.period.calendarYear', { year: String(period.year) });
  }
  if (period.kind === 'financial_year') {
    return t('yearInReview.period.financialYear', {
      from: String(period.year),
      to: String((period.year + 1) % 100).padStart(2, '0'),
    });
  }
  if (!period.month) return period.label;
  return new Intl.DateTimeFormat(locale, {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(period.year, period.month - 1, 1)));
}

/**
 * Year in Review entry (WAVE3 §8): a small card leading to the featured
 * recap while the server says to show it (1 December–31 January, or all
 * year when pinned). Not a layout widget: it draws nothing otherwise, and
 * nothing when the overview cannot be read (the dashboard's own figures
 * are unaffected).
 */
export function YearInReviewCard() {
  const { t, formatLocale } = useI18n();
  const overview = useQuery({
    // Same key as the Year in Review overview (finance writes refresh it).
    queryKey: [...financeKeys.all, 'year-in-review', 'overview'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/year-in-review', { signal })),
  });
  const featured = overview.data?.featured;
  if (!overview.data?.dashboard_card || !featured) return null;
  const period = periodName(featured, t, formatLocale);
  return (
    <Card className="mb-6" title={t('yearInReview.dashboard.title')}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-fg">
          {featured.complete
            ? t('yearInReview.dashboard.body', { period })
            : t('yearInReview.dashboard.bodySoFar', { period })}
        </p>
        <ButtonLink to={yearInReviewPath(featured.key)} size="sm">
          <Icon name="history" className="size-4" />
          {t('yearInReview.dashboard.open', { period })}
        </ButtonLink>
      </div>
    </Card>
  );
}
