import { Icon } from '@/shared/components/Icon';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { checkItemLabel } from '../labels';
import type { OwnedCheckItNow } from '../types';

/** Before the warranty ends (within 30 days): a short checklist (spec §5.4 B). */
export function CheckItNowCard({ check }: { check: OwnedCheckItNow }) {
  const { t, formatLocale } = useI18n();
  return (
    <section
      aria-labelledby="check-it-now"
      className="rounded-2xl border border-warning/25 bg-warning-soft p-5 text-fg sm:p-6"
    >
      <h2 id="check-it-now" className="flex items-center gap-2 text-lg font-bold tracking-tight">
        <Icon name="alert-triangle" className="size-5" />
        {t('thingsIOwn.checkItNow.title')}
      </h2>
      <p className="mt-1 text-sm">
        {t('thingsIOwn.checkItNow.body', { date: formatLocalDate(check.ends_on, formatLocale) })}
      </p>
      <ul className="mt-3 space-y-2">
        {check.items.map((code) => (
          <li key={code} className="flex items-start gap-2">
            <Icon name="check-circle" className="mt-0.5 size-4 shrink-0" />
            <span>{t(checkItemLabel[code])}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
