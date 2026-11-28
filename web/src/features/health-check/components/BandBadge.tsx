import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { bandInfo } from '../labels';
import type { Band } from '../types';

/** A measure's band in words with its icon (never colour alone). */
export function BandBadge({ band }: { band: Band }) {
  const t = useT();
  const info = bandInfo[band];
  return (
    <StatusBadge tone={info.tone} icon={info.icon}>
      {t(info.label)}
    </StatusBadge>
  );
}
