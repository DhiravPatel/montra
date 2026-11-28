import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { flagLook } from '../labels';
import type { TrackedProduct } from '../types';

/** Fuel, archived and the product's flags (shrinkflation, above your usual price). */
export function ProductFlags({ product }: { product: TrackedProduct }) {
  const t = useT();
  const badges = [
    product.archived ? (
      <StatusBadge key="archived" icon="archive">
        {t('priceBook.badge.archived')}
      </StatusBadge>
    ) : null,
    product.is_fuel ? (
      <StatusBadge key="fuel" tone="info" icon="wrench">
        {t('priceBook.badge.fuel')}
      </StatusBadge>
    ) : null,
    ...product.flags.map((flag) => {
      const look = flagLook[flag];
      return (
        <StatusBadge key={flag} tone={look.tone} icon={look.icon}>
          {t(look.label)}
        </StatusBadge>
      );
    }),
  ].filter(Boolean);
  if (badges.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-2" aria-label={t('priceBook.badge.label')}>
      {badges.map((badge, index) => (
        <li key={index}>{badge}</li>
      ))}
    </ul>
  );
}
