import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';

/** The "estimated" label every estimated figure carries (spec §5.8). */
export function Estimated({ onHero = false }: { onHero?: boolean }) {
  const t = useT();
  return (
    // On the hero surface only the neutral tone follows the re-pointed tokens.
    <StatusBadge tone={onHero ? 'neutral' : 'info'} icon="info">
      {t('thingsIOwn.estimated')}
    </StatusBadge>
  );
}
