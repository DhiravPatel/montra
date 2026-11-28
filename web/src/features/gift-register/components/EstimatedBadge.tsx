import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';

/** An item's value is always labelled "estimated". */
export function EstimatedBadge() {
  const t = useT();
  return <StatusBadge tone="neutral">{t('gifts.estimated')}</StatusBadge>;
}
